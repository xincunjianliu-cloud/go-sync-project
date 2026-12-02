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
	minimapY = 40.0
	minimapW = 400.0
	minimapH = 460.0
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

// drawOptionSliderRow draws a labeled slider with a percentage value.
func (m *MenuScene) drawOptionSliderRow(screen *ebiten.Image, rowCenterY float64, label string, volume float64, selected bool) {
	labelX := m.optionLayoutX(optionCtrlLabelX)
	barX := m.optionVolumeBarX()

	knobCol := uiColorText

	trackY := rowCenterY - volumeTrackH/2
	vector.FillRect(screen, float32(barX), float32(trackY), float32(volumeBarW), float32(volumeTrackH), color.RGBA{30, 30, 40, 255}, true)
	fillW := volumeBarW * volume
	if fillW > 0 {
		vector.FillRect(screen, float32(barX), float32(trackY), float32(fillW), float32(volumeTrackH), knobCol, true)
	}

	knobR := volumeKnobR
	if selected {
		knobR = volumeKnobRSel
	}
	knobX := barX + fillW
	vector.FillCircle(screen, float32(knobX), float32(rowCenterY), float32(knobR), knobCol, true)

	labelCol := uiColorText
	if selected {
		labelCol = uiColorSelect
	}
	labelFace := m.game.FontFace(optionItemFontSize)
	if selected {
		arrowOp := &text.DrawOptions{}
		arrowOp.GeoM.Translate(labelX-text.Advance("▶ ", labelFace), rowCenterY)
		arrowOp.SecondaryAlign = text.AlignCenter
		arrowOp.ColorScale.ScaleWithColor(labelCol)
		text.Draw(screen, "▶", labelFace, arrowOp)
	}
	labelOp := &text.DrawOptions{}
	labelOp.GeoM.Translate(labelX, rowCenterY)
	labelOp.SecondaryAlign = text.AlignCenter
	labelOp.ColorScale.ScaleWithColor(labelCol)
	text.Draw(screen, label, labelFace, labelOp)

	percentOp := &text.DrawOptions{}
	percentOp.GeoM.Translate(barX+volumeBarW+volumeBarPercentGap, rowCenterY)
	percentOp.SecondaryAlign = text.AlignCenter
	percentOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, fmt.Sprintf("%d%%", int(volume*100+0.5)), labelFace, percentOp)
}

func (m *MenuScene) drawOptionToggleRow(screen *ebiten.Image, rowY float64, label string, value bool, selected bool) {
	labelX := m.optionLayoutX(optionCtrlLabelX)
	face := m.game.FontFace(optionItemFontSize)
	labelCol := uiColorText
	arrowCol := uiColorText
	if selected {
		labelCol = uiColorSelect
		arrowCol = uiColorSelect
		arrowOp := &text.DrawOptions{}
		arrowOp.GeoM.Translate(labelX-text.Advance("▶ ", face), rowY)
		arrowOp.SecondaryAlign = text.AlignCenter
		arrowOp.ColorScale.ScaleWithColor(labelCol)
		text.Draw(screen, "▶", face, arrowOp)
	}

	labelOp := &text.DrawOptions{}
	labelOp.GeoM.Translate(labelX, rowY)
	labelOp.SecondaryAlign = text.AlignCenter
	labelOp.ColorScale.ScaleWithColor(labelCol)
	text.Draw(screen, label, face, labelOp)

	valueX := m.optionLayoutX(optionValueX)
	valueLabel := "OFF"
	if value {
		valueLabel = "ON"
	}
	valueOp := &text.DrawOptions{}
	valueOp.GeoM.Translate(valueX, rowY)
	valueOp.PrimaryAlign = text.AlignCenter
	valueOp.SecondaryAlign = text.AlignCenter
	valueOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, valueLabel, face, valueOp)

	for dir, glyph := range []string{"◀", "▶"} {
		x := optionArrowCenterX(m.optionVolumeBarX(), glyph, face, dir == 1)
		arrowOp := &text.DrawOptions{}
		arrowOp.GeoM.Translate(x, rowY)
		arrowOp.PrimaryAlign = text.AlignCenter
		arrowOp.SecondaryAlign = text.AlignCenter
		arrowOp.ColorScale.ScaleWithColor(arrowCol)
		text.Draw(screen, glyph, face, arrowOp)
	}
}

func (m *MenuScene) drawBrightnessRow(screen *ebiten.Image, rowY float64, selected bool) {
	labelX := m.optionLayoutX(optionCtrlLabelX)
	face := m.game.FontFace(optionItemFontSize)
	labelCol := uiColorText
	if selected {
		labelCol = uiColorSelect
		arrowOp := &text.DrawOptions{}
		arrowOp.GeoM.Translate(labelX-text.Advance("▶ ", face), rowY)
		arrowOp.SecondaryAlign = text.AlignCenter
		arrowOp.ColorScale.ScaleWithColor(labelCol)
		text.Draw(screen, "▶", face, arrowOp)
	}

	labelOp := &text.DrawOptions{}
	labelOp.GeoM.Translate(labelX, rowY)
	labelOp.SecondaryAlign = text.AlignCenter
	labelOp.ColorScale.ScaleWithColor(labelCol)
	text.Draw(screen, "画面の明るさ", face, labelOp)

	value := clampScreenBrightness(m.game.ScreenBrightness)
	barX := m.optionVolumeBarX()
	trackY := rowY - volumeTrackH/2
	vector.FillRect(screen, float32(barX), float32(trackY), float32(volumeBarW), float32(volumeTrackH), color.RGBA{30, 30, 40, 255}, true)
	fillW := volumeBarW * float64(value) / 100
	if fillW > 0 {
		vector.FillRect(screen, float32(barX), float32(trackY), float32(fillW), float32(volumeTrackH), uiColorText, true)
	}
	vector.FillCircle(screen, float32(barX+fillW), float32(rowY), float32(volumeKnobR), uiColorText, true)

	percentOp := &text.DrawOptions{}
	percentOp.GeoM.Translate(barX+volumeBarW+volumeBarPercentGap, rowY)
	percentOp.SecondaryAlign = text.AlignCenter
	percentOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, fmt.Sprintf("%d%%", value), face, percentOp)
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
	headerOp := &text.DrawOptions{}
	headerOp.GeoM.Translate(labelX, headerY)
	headerOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, "音量設定", m.game.FontFace(optionHeaderFontSize), headerOp)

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

	m.drawOptionSliderRow(screen, optionVolumeRowCenterY(masterBarY), "全体", masterVol, onOptionRow(optionIdxMaster))
	m.drawOptionSliderRow(screen, optionVolumeRowCenterY(bgmBarY), "BGM", bgmVol, onOptionRow(optionIdxBGM))
	m.drawOptionSliderRow(screen, optionVolumeRowCenterY(seBarY), "効果音", seVol, onOptionRow(optionIdxSE))

	dispHeaderY := seBarY + volumeBarH + 7 + optionSectionGapY
	dispHeaderOp := &text.DrawOptions{}
	dispHeaderOp.GeoM.Translate(labelX, dispHeaderY)
	dispHeaderOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, "表示設定", m.game.FontFace(optionHeaderFontSize), dispHeaderOp)

	lineY2 := dispHeaderY + 24
	fillRect(screen, labelX, lineY2, lineW, 1, lineCol)

	if m.game.displayModeOptionVisible() {
		displayLabelCol := uiColorText
		onDisplayRow := onOptionRow(optionIdxDisplayMode)
		if onDisplayRow {
			displayLabelCol = uiColorSelect
		}
		displayLabelFace := m.game.FontFace(optionItemFontSize)
		if onDisplayRow {
			arrowOp := &text.DrawOptions{}
			arrowOp.GeoM.Translate(m.optionLayoutX(optionCtrlLabelX)-text.Advance("▶ ", displayLabelFace), displayRowY)
			arrowOp.SecondaryAlign = text.AlignCenter
			arrowOp.ColorScale.ScaleWithColor(displayLabelCol)
			text.Draw(screen, "▶", displayLabelFace, arrowOp)
		}
		displayLabelOp := &text.DrawOptions{}
		displayLabelOp.GeoM.Translate(m.optionLayoutX(optionCtrlLabelX), displayRowY)
		displayLabelOp.SecondaryAlign = text.AlignCenter
		displayLabelOp.ColorScale.ScaleWithColor(displayLabelCol)
		text.Draw(screen, "画面モード", displayLabelFace, displayLabelOp)

		displayValueX := m.optionLayoutX(optionValueX)
		displayArrowCol := uiColorText
		if onDisplayRow {
			displayArrowCol = uiColorSelect
		}
		displayValueOp := &text.DrawOptions{}
		displayValueOp.GeoM.Translate(displayValueX, displayRowY)
		displayValueOp.SecondaryAlign = text.AlignCenter
		displayValueOp.PrimaryAlign = text.AlignCenter
		displayValueOp.ColorScale.ScaleWithColor(uiColorText)
		displayModeLabel := "ウィンドウ"
		if m.game.Fullscreen {
			displayModeLabel = "フルスクリーン"
		}
		text.Draw(screen, displayModeLabel, m.game.FontFace(optionItemFontSize), displayValueOp)

		leftOp := &text.DrawOptions{}
		leftOp.GeoM.Translate(optionArrowCenterX(m.optionVolumeBarX(), "◀", displayLabelFace, false), displayRowY)
		leftOp.SecondaryAlign = text.AlignCenter
		leftOp.PrimaryAlign = text.AlignCenter
		leftOp.ColorScale.ScaleWithColor(displayArrowCol)
		text.Draw(screen, "◀", displayLabelFace, leftOp)

		rightOp := &text.DrawOptions{}
		rightOp.GeoM.Translate(optionArrowCenterX(m.optionVolumeBarX(), "▶", displayLabelFace, true), displayRowY)
		rightOp.SecondaryAlign = text.AlignCenter
		rightOp.PrimaryAlign = text.AlignCenter
		rightOp.ColorScale.ScaleWithColor(displayArrowCol)
		text.Draw(screen, "▶", displayLabelFace, rightOp)
	}

	speedLabelCol := uiColorText
	if onSpeedRow {
		speedLabelCol = uiColorSelect
	}
	speedLabelFace := m.game.FontFace(optionItemFontSize)
	if onSpeedRow {
		arrowOp := &text.DrawOptions{}
		arrowOp.GeoM.Translate(m.optionLayoutX(optionCtrlLabelX)-text.Advance("▶ ", speedLabelFace), speedRowY)
		arrowOp.SecondaryAlign = text.AlignCenter
		arrowOp.ColorScale.ScaleWithColor(speedLabelCol)
		text.Draw(screen, "▶", speedLabelFace, arrowOp)
	}
	speedLabelOp := &text.DrawOptions{}
	speedLabelOp.GeoM.Translate(m.optionLayoutX(optionCtrlLabelX), speedRowY)
	speedLabelOp.SecondaryAlign = text.AlignCenter
	speedLabelOp.ColorScale.ScaleWithColor(speedLabelCol)
	text.Draw(screen, "メッセージ速度", speedLabelFace, speedLabelOp)

	speedOptions := []string{"遅い", "普通", "速い"}
	currentSpeedLabel := speedOptions[m.game.MessageSpeed]

	speedValueX := m.optionLayoutX(optionValueX)

	arrowCol := uiColorText
	if onSpeedRow {
		arrowCol = uiColorSelect
	}

	valueOp := &text.DrawOptions{}
	valueOp.GeoM.Translate(speedValueX, speedRowY)
	valueOp.SecondaryAlign = text.AlignCenter
	valueOp.PrimaryAlign = text.AlignCenter
	valueOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, currentSpeedLabel, speedLabelFace, valueOp)

	if m.game.MessageSpeed > 0 {
		leftOp := &text.DrawOptions{}
		leftOp.GeoM.Translate(optionArrowCenterX(m.optionVolumeBarX(), "◀", speedLabelFace, false), speedRowY)
		leftOp.SecondaryAlign = text.AlignCenter
		leftOp.PrimaryAlign = text.AlignCenter
		leftOp.ColorScale.ScaleWithColor(arrowCol)
		text.Draw(screen, "◀", speedLabelFace, leftOp)
	}

	if m.game.MessageSpeed < 2 {
		rightOp := &text.DrawOptions{}
		rightOp.GeoM.Translate(optionArrowCenterX(m.optionVolumeBarX(), "▶", speedLabelFace, true), speedRowY)
		rightOp.SecondaryAlign = text.AlignCenter
		rightOp.PrimaryAlign = text.AlignCenter
		rightOp.ColorScale.ScaleWithColor(arrowCol)
		text.Draw(screen, "▶", speedLabelFace, rightOp)
	}

	if onSpeedRow {
		previewFace := m.game.FontFace(optionItemFontSize)
		previewRunes := []rune(messageSpeedPreviewText)
		revealCount := m.previewRevealCount()
		visiblePreview := string(previewRunes[:revealCount])

		// 全文の幅で左端を決め、そこから通常のメッセージ表示と同じように
		// 左→右へ1文字ずつ流れる形にする（中央揃えは全文表示時の位置のみ）。
		fullWidth := text.Advance(messageSpeedPreviewText, previewFace)
		previewLeftX := m.optionLayoutX(optionRowContentCenterX) - fullWidth/2

		descOp := &text.DrawOptions{}
		descOp.GeoM.Translate(previewLeftX, descRowY)
		descOp.ColorScale.ScaleWithColor(uiColorText)
		text.Draw(screen, visiblePreview, previewFace, descOp)
	}

	sysHeaderOp := &text.DrawOptions{}
	sysHeaderOp.GeoM.Translate(labelX, sysHeaderY)
	sysHeaderOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, "システム設定", m.game.FontFace(optionHeaderFontSize), sysHeaderOp)

	lineY4 := sysHeaderY + 24
	fillRect(screen, labelX, lineY4, lineW, 1, lineCol)

	m.drawOptionToggleRow(screen, cursorRowY, "カーソル記憶", m.game.RememberCursor, onOptionRow(optionIdxCursorMemory))
	m.drawOptionToggleRow(screen, autoSaveRowY, "オートセーブ", m.game.AutoSaveEnabled, onOptionRow(optionIdxAutoSave))
	m.drawBrightnessRow(screen, brightnessRowY, onOptionRow(optionIdxBrightness))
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
		arrowOp := &text.DrawOptions{}
		arrowOp.GeoM.Translate(resetCenterX-labelW/2-text.Advance("▶ ", resetFace), resetY)
		arrowOp.ColorScale.ScaleWithColor(resetCol)
		text.Draw(screen, "▶", resetFace, arrowOp)
	}
	resetOp := &text.DrawOptions{}
	resetOp.GeoM.Translate(resetCenterX, resetY)
	resetOp.PrimaryAlign = text.AlignCenter
	resetOp.ColorScale.ScaleWithColor(resetCol)
	text.Draw(screen, resetLabel, resetFace, resetOp)

	if barX, trackY, trackHeight, thumbY, thumbH, _, ok := m.optionScrollBarGeometry(); ok {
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
		descOp := &text.DrawOptions{}
		descOp.GeoM.Translate(x, y)
		descOp.PrimaryAlign = text.AlignEnd
		descOp.ColorScale.ScaleWithColor(uiColorText)
		text.Draw(screen, desc, m.game.FontFace(menuDescFontSize), descOp)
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
	descOp := &text.DrawOptions{}
	descOp.GeoM.Translate(x, y)
	descOp.PrimaryAlign = text.AlignEnd
	descOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, desc, m.game.FontFace(menuDescFontSize), descOp)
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
