package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	minimapX = 500.0
	minimapY = 70.0
	minimapW = 400.0
	minimapH = 430.0

	// 地名はマップの形に関係なく、ミニマップの場所の左上に出す。
	minimapNameFontSize = 32.0
	minimapNameGap      = 10.0
)

// Minimap colors: tiles the player can walk on, tiles they can't (walls,
// water, invisible walls, closed lever walls...), and doors to other maps.
var (
	minimapFloorColor = color.RGBA{120, 135, 165, 255}
	minimapWallColor  = color.RGBA{40, 46, 62, 255}
	minimapDoorColor  = color.RGBA{235, 190, 90, 255}
	minimapFrameColor = color.RGBA{80, 100, 140, 255}
)

// minimapCellInset shrinks each tile before the collision check, so a thin
// wall running along a tile's edge doesn't paint the walkable tile beside it.
const minimapCellInset = 8.0
const minimapWorkSlice = time.Millisecond

// buildMinimapPixels paints field's map at one pixel per tile, using the same
// collision check the player moves with (pushable blocks aside, since they
// move):
//   - floor: tiles the player can reach from where they stand, a door or a
//     landing point. Reaching treats every lever wall, key wall and block
//     door as open, so areas behind them still show.
//   - wall: blocked tiles that touch that floor, plus lever walls and doors
//     on the way that are still closed.
//   - door: door objects, painted on top.
//
// Everything else (blocked tiles deep inside walls or water, decoration
// outside the walkable area) stays transparent, so the map reads as rooms
// and corridors outlined by walls.
func buildMinimapPixels(field *FieldScene) []byte {
	tm := field.tileMap
	w, h := tm.Width, tm.Height
	tw, th := float64(tm.TileWidth), float64(tm.TileHeight)
	n := w * h

	// blocked: can't stand there right now. openable: could stand there once
	// every lever wall / key wall / block door is open.
	blocked := make([]bool, n)
	openable := make([]bool, n)
	lastYield := time.Now()
	yieldIfNeeded := func() {
		if time.Since(lastYield) < minimapWorkSlice {
			return
		}
		yieldToBrowser()
		lastYield = time.Now()
	}
	for i := range n {
		left := float64(i%w)*tw + minimapCellInset
		top := float64(i/w)*th + minimapCellInset
		right := left + tw - 2*minimapCellInset
		bottom := top + th - 2*minimapCellInset
		blocked[i] = field.rectHitsTerrain(left, top, right, bottom)
		openable[i] = minimapCellHasTile(field, i) && !field.rectHitsTerrainWith(left, top, right, bottom, true)
		yieldIfNeeded()
	}

	cellAt := func(x, y float64) int {
		cx, cy := int(math.Floor(x/tw)), int(math.Floor(y/th))
		if cx < 0 || cy < 0 || cx >= w || cy >= h {
			return -1
		}
		return cy*w + cx
	}
	var doorCells []int
	reached := make([]bool, n)
	var queue []int
	visit := func(i int) {
		if i >= 0 && !reached[i] {
			reached[i] = true
			queue = append(queue, i)
		}
	}

	pl, pt, pr, pb := field.collisionRectAt(field.px, field.py)
	visit(cellAt((pl+pr)/2, (pt+pb)/2))
	for _, layer := range tm.Layers {
		yieldIfNeeded()
		if !isEventsLayer(layer) {
			continue
		}
		for _, obj := range layer.Objects {
			yieldIfNeeded()
			if objProps(obj)["targetmap"] != "" {
				x0 := max(int(obj.X/tw), 0)
				y0 := max(int(obj.Y/th), 0)
				x1 := min(int(math.Ceil((obj.X+obj.Width)/tw)), w)
				y1 := min(int(math.Ceil((obj.Y+obj.Height)/th)), h)
				for y := y0; y < y1; y++ {
					for x := x0; x < x1; x++ {
						doorCells = append(doorCells, y*w+x)
						visit(y*w + x)
					}
				}
			} else if obj.Name != "" {
				// Landing points (and other named objects) stand on floor.
				visit(cellAt(obj.X+obj.Width/2, obj.Y+obj.Height/2))
			}
		}
	}
	for len(queue) > 0 {
		yieldIfNeeded()
		i := queue[0]
		queue = queue[1:]
		x, y := i%w, i/w
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+d[0], y+d[1]
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				continue
			}
			if j := ny*w + nx; openable[j] {
				visit(j)
			}
		}
	}

	isFloor := func(i int) bool { return reached[i] && openable[i] && !blocked[i] }
	touchesFloor := func(i int) bool {
		x, y := i%w, i/w
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				nx, ny := x+dx, y+dy
				if nx >= 0 && ny >= 0 && nx < w && ny < h && isFloor(ny*w+nx) {
					return true
				}
			}
		}
		return false
	}

	pix := make([]byte, n*4)
	set := func(i int, c color.RGBA) {
		pix[i*4], pix[i*4+1], pix[i*4+2], pix[i*4+3] = c.R, c.G, c.B, c.A
	}
	for i := range n {
		switch {
		case isFloor(i):
			set(i, minimapFloorColor)
		case blocked[i] && (reached[i] || touchesFloor(i)):
			set(i, minimapWallColor)
		}
		yieldIfNeeded()
	}
	for _, i := range doorCells {
		set(i, minimapDoorColor)
	}

	return pix
}

// minimapCellHasTile reports whether tile i shows anything in the game, or
// is on a blocking layer (hidden blocking layers still shape where you can
// walk). Hidden layers and lever tiles whose lever is still down don't count.
func minimapCellHasTile(field *FieldScene, i int) bool {
	for _, layer := range field.tileMap.Layers {
		if layer.Type != "tilelayer" || i >= len(layer.Data) || layer.Data[i] == 0 {
			continue
		}
		if isLeverOpenLayer(layer) && !field.leverTileShown(i) {
			continue
		}
		if layer.drawn() || isBlockingLayer(layer) {
			return true
		}
	}
	return false
}

const (
	menuDescOffsetX  float64 = 20
	menuDescOffsetY  float64 = 30
	menuDescFontSize float64 = 17.0
)

func (m *MenuScene) drawMinimap(screen *ebiten.Image) {
	field, ok := m.backScene.(*FieldScene)
	if !ok {
		return
	}

	tm := field.tileMap
	if tm.Width == 0 || tm.Height == 0 || tm.TileWidth == 0 || tm.TileHeight == 0 {
		return
	}

	mapPixW := float64(tm.Width * tm.TileWidth)
	mapPixH := float64(tm.Height * tm.TileHeight)

	scaleX := minimapW / mapPixW
	scaleY := minimapH / mapPixH
	scale := scaleX
	if scaleY < scaleX {
		scale = scaleY
	}

	drawW := mapPixW * scale
	drawH := mapPixH * scale

	offsetX := minimapX + (minimapW-drawW)/2
	offsetY := minimapY + (minimapH-drawH)/2

	if field.minimapImg != nil {
		mapOp := &ebiten.DrawImageOptions{}
		mapOp.GeoM.Scale(float64(tm.TileWidth)*scale, float64(tm.TileHeight)*scale)
		mapOp.GeoM.Translate(offsetX, offsetY)
		screen.DrawImage(field.minimapImg, mapOp)
	}

	fillRect(screen, offsetX, offsetY, drawW, 1, minimapFrameColor)
	fillRect(screen, offsetX, offsetY+drawH-1, drawW, 1, minimapFrameColor)
	fillRect(screen, offsetX, offsetY, 1, drawH, minimapFrameColor)
	fillRect(screen, offsetX+drawW-1, offsetY, 1, drawH, minimapFrameColor)

	if name, ok := tm.mapDisplayName(); ok {
		drawTextAligned(screen, name, m.game.FontFace(minimapNameFontSize), minimapX, minimapY-minimapNameGap, uiColorText, text.AlignStart, text.AlignEnd)
	}

	plx := offsetX + field.px*scale
	ply := offsetY + field.py*scale

	icon := m.game.MinimapPlayerIconImg
	iw := float64(icon.Bounds().Dx())
	ih := float64(icon.Bounds().Dy())

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-iw/2, -ih/2)
	op.GeoM.Rotate(dirToAngle(field.dir))
	op.GeoM.Translate(plx, ply)
	screen.DrawImage(icon, op)

	if loc, ok := m.game.CurrentObjectiveLocation(); ok {
		if loc.MapPath == field.currentMap {
			drawMinimapObjectiveIcon(screen, m.game, offsetX+loc.X*scale, offsetY+loc.Y*scale)
		} else if field.hasObjectiveDoor {
			drawMinimapObjectiveIcon(screen, m.game, offsetX+field.objectiveDoorX*scale, offsetY+field.objectiveDoorY*scale)
		}
	}
}

const (
	volumeGroupX float64 = optionBoxCenterX - volumeContentW/2
	volumePanelY float64 = 60

	volumeBarW float64 = optionControlWidth
	volumeBarH float64 = 30

	volumeRowGapY float64 = volumeBarH + 24

	volumeLabelBarGap   float64 = 210
	volumeBarPercentGap float64 = 30

	volumeTrackH   float64 = 6
	volumeKnobR    float64 = 6
	volumeKnobRSel float64 = 8

	// volumePercentColW は"100%"表示分の余白。区切り線やパネル枠の幅計算で
	// パーセント表示まで含めた実際のコンテンツ幅に合わせるために使う。
	volumePercentColW float64 = 70

	// volumeContentW は音量行の左端(ラベル)から右端(パーセント表示)までの
	// 実コンテンツ幅。区切り線・パネル当たり判定の両方をこれに合わせることで、
	// 見た目の枠とタップ領域がずれないようにする。
	volumeContentW float64 = volumeLabelBarGap + volumeBarW + volumeBarPercentGap + volumePercentColW

	// optionHeaderFontSize は「音量設定」「表示設定」見出しの文字サイズ。
	optionHeaderFontSize float64 = 23

	// optionItemFontSize は見出し以外（各行のラベル・値・矢印・パーセント表示・
	// プレビュー文・リセットボタン）すべてに共通で使う文字サイズ。
	optionItemFontSize float64 = 23
)

// drawOptionLabel はオプション1行の項目名を描く(選択中はカーソルも付ける)。
func (m *MenuScene) drawOptionLabel(screen *ebiten.Image, rowY float64, label string, selected bool) {
	x := m.optionLayoutX(optionCtrlLabelX)
	face := m.game.FontFace(optionItemFontSize)
	col := uiColorText
	if selected {
		col = uiColorSelect
		drawSelectCursorAligned(screen, face, x-text.Advance("▶ ", face), rowY, col, text.AlignStart, text.AlignCenter)
	}
	drawTextAligned(screen, label, face, x, rowY, col, text.AlignStart, text.AlignCenter)
}

// drawOptionSliderRow は項目名・スライダー(fillWまで塗る)・パーセントの行を描く。
func (m *MenuScene) drawOptionSliderRow(screen *ebiten.Image, rowY float64, label string, fillW, knobR float64, percent int, selected bool) {
	barX := m.optionVolumeBarX()
	trackY := rowY - volumeTrackH/2
	vector.FillRect(screen, float32(barX), float32(trackY), float32(volumeBarW), float32(volumeTrackH), color.RGBA{30, 30, 40, 255}, true)
	if fillW > 0 {
		vector.FillRect(screen, float32(barX), float32(trackY), float32(fillW), float32(volumeTrackH), uiColorText, true)
	}
	vector.FillCircle(screen, float32(barX+fillW), float32(rowY), float32(knobR), uiColorText, true)

	m.drawOptionLabel(screen, rowY, label, selected)
	drawTextAligned(screen, fmt.Sprintf("%d%%", percent), m.game.FontFace(optionItemFontSize), barX+volumeBarW+volumeBarPercentGap, rowY, uiColorText, text.AlignStart, text.AlignCenter)
}

func (m *MenuScene) drawVolumeRow(screen *ebiten.Image, rowY float64, label string, volume float64, selected bool) {
	knobR := volumeKnobR
	if selected {
		knobR = volumeKnobRSel
	}
	m.drawOptionSliderRow(screen, rowY, label, volumeBarW*volume, knobR, int(volume*100+0.5), selected)
}

// drawOptionChoiceRow は「項目名 ◀ 値 ▶」の行を描く。矢印は切り替えられる向きだけ出す。
func (m *MenuScene) drawOptionChoiceRow(screen *ebiten.Image, rowY float64, label, value string, selected, showLeft, showRight bool) {
	m.drawOptionLabel(screen, rowY, label, selected)

	face := m.game.FontFace(optionItemFontSize)
	drawTextAligned(screen, value, face, m.optionLayoutX(optionValueX), rowY, uiColorText, text.AlignCenter, text.AlignCenter)

	arrowCol := uiColorText
	if selected {
		arrowCol = uiColorSelect
	}
	if showLeft {
		drawTextAligned(screen, "◀", face, optionArrowCenterX(m.optionVolumeBarX(), "◀", face, false), rowY, arrowCol, text.AlignCenter, text.AlignCenter)
	}
	if showRight {
		drawTextAligned(screen, "▶", face, optionArrowCenterX(m.optionVolumeBarX(), "▶", face, true), rowY, arrowCol, text.AlignCenter, text.AlignCenter)
	}
}

func onOffLabel(on bool) string {
	if on {
		return "ON"
	}
	return "OFF"
}

func (m *MenuScene) drawVolumePanel(screen *ebiten.Image) {
	fullScreen := screen
	viewport := m.optionViewportRect()
	viewportRect := image.Rect(0, int(viewport.y), gameWidth, int(viewport.y+viewport.h))
	screen = screen.SubImage(viewportRect).(*ebiten.Image)

	var bgmVol, seVol, masterVol float64
	if m.game.Audio != nil {
		bgmVol = m.game.Audio.volume
		seVol = m.game.Audio.seVolume
		masterVol = m.game.Audio.masterVolume
	}

	onOptionRow := func(idx int) bool { return m.menuState == menuStateOption && m.optionIndex == idx }
	onSpeedRow := onOptionRow(optionIdxMessageSpeed)
	onResetRow := m.optionIndex == optionIdxReset && (m.menuState == menuStateOption ||
		m.menuState == menuStateOptionResetConfirm || m.menuState == menuStateOptionResetDone)
	labelX := m.optionLayoutX(volumeGroupX)
	lineW := volumeContentW
	lineCol := uiColorText

	headerY := m.optionScreenY(volumePanelY + m.optionPanelHeadingOffset() - 34)
	drawText(screen, "音量設定", m.game.FontFace(optionHeaderFontSize), labelX, headerY, uiColorText)

	lineY1 := headerY + 24
	fillRect(screen, labelX, lineY1, lineW, 1, lineCol)

	masterBarY, bgmBarY, seBarY, displayRowY, speedRowY, descRowY, sysHeaderY, cursorRowY, autoSaveRowY, brightnessRowY, resetDividerY, resetY := m.optionRowPositions()
	masterBarY = m.optionScreenY(masterBarY)
	bgmBarY = m.optionScreenY(bgmBarY)
	seBarY = m.optionScreenY(seBarY)
	displayRowY = m.optionScreenY(displayRowY)
	speedRowY = m.optionScreenY(speedRowY)
	descRowY = m.optionScreenY(descRowY)
	sysHeaderY = m.optionScreenY(sysHeaderY)
	cursorRowY = m.optionScreenY(cursorRowY)
	autoSaveRowY = m.optionScreenY(autoSaveRowY)
	brightnessRowY = m.optionScreenY(brightnessRowY)
	resetDividerY = m.optionScreenY(resetDividerY)
	resetY = m.optionScreenY(resetY)

	m.drawVolumeRow(screen, optionVolumeRowCenterY(masterBarY), "全体", masterVol, onOptionRow(optionIdxMaster))
	m.drawVolumeRow(screen, optionVolumeRowCenterY(bgmBarY), "BGM", bgmVol, onOptionRow(optionIdxBGM))
	m.drawVolumeRow(screen, optionVolumeRowCenterY(seBarY), "効果音", seVol, onOptionRow(optionIdxSE))

	dispHeaderY := seBarY + volumeBarH + 7 + optionSectionGapY
	drawText(screen, "表示設定", m.game.FontFace(optionHeaderFontSize), labelX, dispHeaderY, uiColorText)

	lineY2 := dispHeaderY + 24
	fillRect(screen, labelX, lineY2, lineW, 1, lineCol)

	if m.game.displayModeOptionVisible() {
		mode := "ウィンドウ"
		if m.game.Fullscreen {
			mode = "フルスクリーン"
		}
		m.drawOptionChoiceRow(screen, displayRowY, "画面モード", mode, onOptionRow(optionIdxDisplayMode), true, true)
	}

	speedLabels := [...]string{"遅い", "普通", "速い"}
	m.drawOptionChoiceRow(screen, speedRowY, "メッセージ速度", speedLabels[m.game.MessageSpeed], onSpeedRow, m.game.MessageSpeed > 0, m.game.MessageSpeed < 2)

	if onSpeedRow {
		previewFace := m.game.FontFace(optionItemFontSize)
		previewRunes := []rune(messageSpeedPreviewText)
		revealCount := m.previewRevealCount()
		visiblePreview := string(previewRunes[:revealCount])

		// 全文の幅で左端を決め、そこから通常のメッセージ表示と同じように
		// 左→右へ1文字ずつ流れる形にする（中央揃えは全文表示時の位置のみ）。
		fullWidth := text.Advance(messageSpeedPreviewText, previewFace)
		previewLeftX := m.optionLayoutX(optionRowContentCenterX) - fullWidth/2

		drawText(screen, visiblePreview, previewFace, previewLeftX, descRowY, uiColorText)
	}

	drawText(screen, "システム設定", m.game.FontFace(optionHeaderFontSize), labelX, sysHeaderY, uiColorText)

	lineY4 := sysHeaderY + 24
	fillRect(screen, labelX, lineY4, lineW, 1, lineCol)

	m.drawOptionChoiceRow(screen, cursorRowY, "カーソル記憶", onOffLabel(m.game.RememberCursor), onOptionRow(optionIdxCursorMemory), true, true)
	m.drawOptionChoiceRow(screen, autoSaveRowY, "オートセーブ", onOffLabel(m.game.AutoSaveEnabled), onOptionRow(optionIdxAutoSave), true, true)
	brightness := clampScreenBrightness(m.game.ScreenBrightness)
	m.drawOptionSliderRow(screen, brightnessRowY, "画面の明るさ", volumeBarW*float64(brightness)/100, volumeKnobR, brightness, onOptionRow(optionIdxBrightness))
	fillRect(screen, labelX, resetDividerY, lineW, 1, lineCol)

	resetCol := uiColorText
	if onResetRow {
		resetCol = uiColorSelect
	}
	resetFace := m.game.FontFace(optionItemFontSize)
	const resetLabel = "すべてを初期設定に戻す"
	resetCenterX := m.optionLayoutX(optionBoxCenterX)
	if onResetRow {
		labelW := text.Advance(resetLabel, resetFace)
		drawSelectCursor(screen, resetFace, resetCenterX-labelW/2-text.Advance("▶ ", resetFace), resetY, resetCol)
	}
	drawTextAligned(screen, resetLabel, resetFace, resetCenterX, resetY, resetCol, text.AlignCenter, text.AlignStart)

	if barX, trackY, trackHeight, thumbY, thumbH, ok := m.optionScrollBarGeometry(); ok {
		fillRect(fullScreen, barX, trackY, scrollBarTrackWidth, trackHeight, scrollBarTrackColor)
		fillRect(fullScreen, barX, thumbY, scrollBarCursorWidth, thumbH, scrollBarCursorColor)
	}
}

func (m *MenuScene) drawMenuDescription(screen *ebiten.Image) {
	var desc string

	if m.showReturnTitleConfirm {
		desc = menuCommandDescriptions["タイトルに戻る"]
		if desc == "" {
			return
		}
		x := float64(gameWidth) - menuDescOffsetX
		y := float64(gameHeight) - menuDescOffsetY
		drawTextAligned(screen, desc, m.game.FontFace(menuDescFontSize), x, y, uiColorText, text.AlignEnd, text.AlignStart)
		return
	}

	switch m.menuState {
	case menuStateMain:
		if m.menuIndex < 0 || m.menuIndex >= len(m.commands) {
			return
		}
		d, ok := menuCommandDescriptions[m.commands[m.menuIndex]]
		if !ok {
			return
		}
		desc = d

	case menuStateSaveSlot, menuStateSaveConfirm, menuStateSaveDone:
		desc = menuCommandDescriptions["セーブ"]

	case menuStateLoadSlot, menuStateLoadConfirm:
		desc = menuCommandDescriptions["ロード"]

	case menuStateOption, menuStateOptionResetConfirm, menuStateOptionResetDone:
		if m.optionIndex == optionIdxReset {
			return
		}
		d, ok := menuOptionDescriptions[m.optionIndex]
		if !ok {
			return
		}
		desc = d

	case menuStateSkillCharSel:
		desc = "スキルを使用・確認・強化するキャラクターを選択してください"
	case menuStateStatus:
		desc = "キャラクターの詳細なステータスを確認できます"

	case menuStateSkillSub, menuStateHealTarget:
		skills := m.game.CharacterSkills(m.skillCharIndex)
		if m.skillSubIndex < 0 || m.skillSubIndex >= len(skills) {
			return
		}
		sk := skills[m.skillSubIndex]
		if len(sk.Levels) == 0 {
			return
		}

		var descText string
		mpCost := -1

		lv := min(max(m.skillLevelCursor, 1), len(sk.Levels))

		curLv := max(m.game.PlayerSkillLv[m.skillCharIndex][m.skillSubIndex], 1)

		descText = sk.Levels[lv-1].Description
		mpCost = sk.Levels[lv-1].MPCost
		if lv > curLv {
			descText = descText + "　長押しで強化"
		}

		if mpCost >= 0 {
			desc = fmt.Sprintf("%s　MP:%d", descText, mpCost)
		} else {
			desc = descText
		}

	case menuStateItemList:
		items := m.menuItems()
		if len(items) == 0 {
			desc = "メニューから使えるアイテムを持っていません"
			break
		}
		if m.itemListIndex < 0 || m.itemListIndex >= len(items) {
			return
		}
		def, ok := GetItemDef(items[m.itemListIndex].ItemID)
		if !ok {
			return
		}
		desc = def.Description

	case menuStateItemTarget:
		def, ok := GetItemDef(m.pendingItemID)
		if !ok {
			return
		}
		desc = def.Description

	default:
		return
	}

	if desc == "" {
		return
	}

	x := float64(gameWidth) - menuDescOffsetX
	y := float64(gameHeight) - menuDescOffsetY
	drawTextAligned(screen, desc, m.game.FontFace(menuDescFontSize), x, y, uiColorText, text.AlignEnd, text.AlignStart)
}

func drawMinimapObjectiveIcon(screen *ebiten.Image, g *Game, ox, oy float64) {
	icon := g.MinimapObjectiveIconImg
	iw := float64(icon.Bounds().Dx())
	ih := float64(icon.Bounds().Dy())
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(ox-iw/2, oy-ih/2)
	screen.DrawImage(icon, op)
}

func dirToAngle(dir int) float64 {
	switch dir {
	case 0:
		return math.Pi
	case 1:
		return -math.Pi / 2
	case 2:
		return math.Pi / 2
	case 3:
		return 0
	}
	return 0
}
