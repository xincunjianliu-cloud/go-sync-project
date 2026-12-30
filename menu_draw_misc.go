package main

import (
	"fmt"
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
			if j := ny*w + nx; openable[j] && !reached[j] && !minimapSeamBlocked(field, x, y, d[0], d[1]) {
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

// minimapSeamBlocked は、マス(x, y)と、その(dx, dy)どなりのマスの境目が、線のように
// 薄い通れない所でふさがっているか。マスごとの判定は端を minimapCellInset ずつ
// 除くので、階段の先を止めている細い線はここで見つける。
func minimapSeamBlocked(field *FieldScene, x, y, dx, dy int) bool {
	tw, th := float64(field.tileMap.TileWidth), float64(field.tileMap.TileHeight)
	cx := (float64(x) + 0.5 + float64(dx)/2) * tw
	cy := (float64(y) + 0.5 + float64(dy)/2) * th
	halfW, halfH := minimapCellInset, th/2-minimapCellInset
	if dy != 0 {
		halfW, halfH = tw/2-minimapCellInset, minimapCellInset
	}
	return field.rectHitsTerrainWith(cx-halfW, cy-halfH, cx+halfW, cy+halfH, true)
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
	field := m.field()
	if field == nil {
		return
	}
	tm := field.tileMap
	mapW, mapH := float64(tm.Width*tm.TileWidth), float64(tm.Height*tm.TileHeight)
	scale := min(minimapW/mapW, minimapH/mapH)
	frame := tapRect{w: mapW * scale, h: mapH * scale}
	frame.x = minimapX + (minimapW-frame.w)/2
	frame.y = minimapY + (minimapH-frame.h)/2

	if field.minimapImg != nil {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(float64(tm.TileWidth)*scale, float64(tm.TileHeight)*scale)
		op.GeoM.Translate(frame.x, frame.y)
		screen.DrawImage(field.minimapImg, op)
	}
	strokeRectInside(screen, frame, 1, minimapFrameColor)

	if name, ok := tm.mapDisplayName(); ok {
		drawTextAligned(screen, name, m.game.FontFace(minimapNameFontSize), minimapX, minimapY-minimapNameGap, uiColorText, text.AlignStart, text.AlignEnd)
	}

	icon := m.game.MinimapPlayerIconImg
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-float64(icon.Bounds().Dx())/2, -float64(icon.Bounds().Dy())/2)
	op.GeoM.Rotate(minimapDirAngles[field.dir])
	op.GeoM.Translate(frame.x+field.feetX()*scale, frame.y+field.py*scale)
	screen.DrawImage(icon, op)

	// 目的地が別のマップなら、そこへ向かうドアに印を出す。
	loc, show := m.game.CurrentObjectiveLocation()
	x, y := loc.X, loc.Y
	if loc.MapPath != field.currentMap {
		x, y = field.objectiveDoorX, field.objectiveDoorY
		show = show && field.hasObjectiveDoor
	}
	if show {
		drawImageCentered(screen, m.game.MinimapObjectiveIconImg, frame.x+x*scale, frame.y+y*scale)
	}
}

// minimapDirAngles は、主人公の印を向き(下・左・右・上)ごとに回す角度。
var minimapDirAngles = [4]float64{math.Pi, -math.Pi / 2, math.Pi / 2, 0}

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

// drawOptionLabel は設定1行の項目名を描く(選択中はカーソルも付ける)。
func (m *MenuScene) drawOptionLabel(screen *ebiten.Image, idx int) {
	x, y := m.optionLayoutX(optionCtrlLabelX), m.optionRowScreenY(idx)
	face := m.game.FontFace(optionItemFontSize)
	col := keyHintColor(idx == m.optionIndex, true)
	if idx == m.optionIndex {
		drawSelectCursorAligned(screen, face, x-text.Advance("▶ ", face), y, col, text.AlignStart, text.AlignCenter)
	}
	drawTextAligned(screen, optionRows[idx].label, face, x, y, col, text.AlignStart, text.AlignCenter)
}

// drawOptionSlider は「項目名 スライダー パーセント」の行を描く。
func (m *MenuScene) drawOptionSlider(screen *ebiten.Image, idx int) {
	x, y := m.optionVolumeBarX(), m.optionRowScreenY(idx)
	value := m.sliderValue(idx)
	fillW := volumeBarW * value
	knobR := volumeKnobR
	if idx == m.optionIndex && idx != optionIdxBrightness {
		knobR = volumeKnobRSel
	}
	fillRect(screen, x, y-volumeTrackH/2, volumeBarW, volumeTrackH, uiColorBarEmpty)
	fillRect(screen, x, y-volumeTrackH/2, fillW, volumeTrackH, uiColorText)
	knob := tapRect{x: x + fillW - knobR, y: y - knobR, w: knobR * 2, h: knobR * 2}
	drawCached(screen, drawSlot{"スライダーのつまみ", idx}, knob, knob, func(dst *ebiten.Image) {
		vector.FillCircle(dst, float32(x+fillW), float32(y), float32(knobR), uiColorText, true)
	})

	m.drawOptionLabel(screen, idx)
	drawTextAligned(screen, fmt.Sprintf("%d%%", sliderPercent(value)), m.game.FontFace(optionItemFontSize), x+volumeBarW+volumeBarPercentGap, y, uiColorText, text.AlignStart, text.AlignCenter)
}

// drawOptionChoice は「項目名 ◀ 値 ▶」の行を描く。矢印は切り替えられる向きだけ出す。
func (m *MenuScene) drawOptionChoice(screen *ebiten.Image, idx int, value string) {
	m.drawOptionLabel(screen, idx)

	face, y := m.game.FontFace(optionItemFontSize), m.optionRowScreenY(idx)
	drawTextAligned(screen, value, face, m.optionLayoutX(optionValueX), y, uiColorText, text.AlignCenter, text.AlignCenter)

	arrowCol := uiColorText
	if idx == m.optionIndex {
		arrowCol = uiColorSelect
	}
	for _, dir := range optionDirs {
		if m.optionArrowShown(idx, dir) {
			drawTextAligned(screen, optionArrowGlyph(dir), face, m.optionArrowX(dir), y, arrowCol, text.AlignCenter, text.AlignCenter)
		}
	}
}

func onOffLabel(on bool) string {
	if on {
		return "ON"
	}
	return "OFF"
}

func (m *MenuScene) drawOptionPanel(fullScreen *ebiten.Image) {
	g := m.game
	viewport := m.optionViewportRect()
	screen := clipRows(fullScreen, viewport.y, viewport.y+viewport.h)
	layout := m.optionLayout()
	left := m.optionLayoutX(volumeGroupX)
	line := func(y float64) { fillRect(screen, left, y, volumeContentW, 1, uiColorText) }
	heading := func(y float64, label string) {
		y -= m.optionScroll.offset
		drawText(screen, label, g.FontFace(optionHeaderFontSize), left, y, uiColorText)
		line(y + 24)
	}

	heading(layout.volumeHeading, "音量設定")
	m.drawOptionSlider(screen, optionIdxMaster)
	m.drawOptionSlider(screen, optionIdxBGM)
	m.drawOptionSlider(screen, optionIdxSE)

	heading(layout.displayHeading, "表示設定")
	if g.displayModeOptionVisible() {
		mode := "ウィンドウ"
		if g.Fullscreen {
			mode = "フルスクリーン"
		}
		m.drawOptionChoice(screen, optionIdxDisplayMode, mode)
	}
	m.drawOptionChoice(screen, optionIdxMessageSpeed, [...]string{"遅い", "普通", "速い"}[g.MessageSpeed])

	face := g.FontFace(optionItemFontSize)
	if m.optionIndex == optionIdxMessageSpeed {
		// 全文の幅で左端を決め、そこから通常のメッセージ表示と同じように
		// 左→右へ1文字ずつ流れる形にする（中央揃えは全文表示時の位置のみ）。
		x := m.optionLayoutX(optionRowContentCenterX) - text.Advance(string(messageSpeedPreview), face)/2
		drawText(screen, string(messageSpeedPreview[:m.previewRevealCount()]), face, x, layout.preview-m.optionScroll.offset, uiColorText)
	}

	heading(layout.systemHeading, "システム設定")
	m.drawOptionChoice(screen, optionIdxCursorMemory, onOffLabel(g.RememberCursor))
	m.drawOptionChoice(screen, optionIdxAutoSave, onOffLabel(g.AutoSaveEnabled))
	m.drawOptionSlider(screen, optionIdxBrightness)

	line(layout.resetLine - m.optionScroll.offset)
	resetCol := uiColorText
	resetX, resetY := m.optionLayoutX(optionBoxCenterX), m.optionRowScreenY(optionIdxReset)
	resetLabel := optionRows[optionIdxReset].label
	if m.optionIndex == optionIdxReset {
		resetCol = uiColorSelect
		drawSelectCursor(screen, face, resetX-text.Advance(resetLabel, face)/2-text.Advance("▶ ", face), resetY, resetCol)
	}
	drawTextAligned(screen, resetLabel, face, resetX, resetY, resetCol, text.AlignCenter, text.AlignStart)

	m.optionScrollBar().draw(fullScreen, m.optionScroll.offset, m.maxOptionScrollOffset(), 1)
}

func (m *MenuScene) drawMenuDescription(screen *ebiten.Image) {
	drawTextAligned(screen, m.menuDescription(), m.game.FontFace(menuDescFontSize), gameWidth-menuDescOffsetX, gameHeight-menuDescOffsetY, uiColorText, text.AlignEnd, text.AlignStart)
}

// menuDescription は、選んでいる物の説明(画面の右下に出す)。
func (m *MenuScene) menuDescription() string {
	if m.showReturnTitleConfirm {
		return menuCommands[menuCmdTitle].description
	}
	switch m.menuState {
	case menuStateMain:
		return menuCommands[m.menuIndex].description
	case menuStateSaveSlot, menuStateSaveConfirm, menuStateSaveDone:
		return menuCommands[menuCmdSave].description
	case menuStateLoadSlot, menuStateLoadConfirm:
		return menuCommands[menuCmdLoad].description
	case menuStateOption, menuStateOptionResetConfirm, menuStateOptionResetDone:
		return optionRows[m.optionIndex].description
	case menuStateStatus:
		return menuCommands[menuCmdStatus].description
	case menuStateSkillCharSel:
		return "スキルを使用・確認・強化するキャラクターを選択してください"
	case menuStateSkillSub, menuStateHealTarget:
		data := m.selectedSkillLevel()
		desc := data.Description
		if m.skillLevelCursor > m.game.skillLevel(m.skillCharIndex, m.skillSubIndex) {
			desc += "　長押しで強化"
		}
		return fmt.Sprintf("%s　MP:%d", desc, data.MPCost)
	}
	if len(m.menuItems()) == 0 {
		return "メニューから使えるアイテムを持っていません"
	}
	return m.selectedItem().Description
}
