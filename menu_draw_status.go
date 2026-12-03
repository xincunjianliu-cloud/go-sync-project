package main

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	slotCardStartX = 300.0
	slotCardStartY = 55.0
	slotCardGapY   = 0.0

	slotNumOffsetX = 53.0
	slotNumYRatio  = 0.5
	slotNumSize    = 30.0

	slotThumbOffsetX = 323.5
	slotThumbYRatio  = 0.5
	slotThumbW       = 113.0
	slotThumbAspect  = 16.0 / 9.0
	slotThumbH       = slotThumbW / slotThumbAspect

	slotTextOffsetX  = 95.0
	slotTextStartY   = 18.0
	slotTextLineGap  = 27.0
	slotTextFontSize = 20.0
	slotTextThumbGap = 20.0

	slotsPerPageView = 4

	scrollBarX    = 800.0
	scrollBarTopY = (float64(gameHeight) - scrollBarTrackHeight) / 2
)

const (
	statusFontSize = 30.0

	statusContentCenterX = 370.0
	statusPortraitY      = 117.0
	statusNameY          = 239.0
	statusNameFontSize   = 30.0

	statusLeftLabelX = 220.0
	statusLeftValueX = 500.0
	statusLeftLineX  = 220.0
	statusLeftLineW  = 300.0
	statusLevelX     = statusLeftLabelX

	statusLvY  = 280.0
	statusExpY = 330.0
	statusHpY  = 390.0
	statusMpY  = 440.0

	statusRightLabelX = 570.0
	statusRightValueX = 900.0
	statusRightLineX  = 570.0
	statusRightLineW  = 350.0

	statusRightBoxY = 50.0
	statusRightRowH = 55.0

	statusPartyIconY         = 440.0
	statusPartyIconGap       = 90.0
	statusPartyIconStartX    = 610.0
	statusPartyIconFallbackR = 30.0

	statusLeftLineOffsetY  = statusFontSize + 4.0
	statusRightLineOffsetY = statusFontSize + 4.0
)

var statusLineColor = uiColorText

type statusStatRow struct {
	label string
	y     float64
}

var statusStatRows = []statusStatRow{
	{"物理攻撃力", statusRightBoxY + 0*statusRightRowH},
	{"魔法攻撃力", statusRightBoxY + 1*statusRightRowH},
	{"物理防御力", statusRightBoxY + 2*statusRightRowH},
	{"魔法防御力", statusRightBoxY + 3*statusRightRowH},
	{"すばやさ", statusRightBoxY + 4*statusRightRowH},
	{"運", statusRightBoxY + 5*statusRightRowH},
}

// drawStatusRow draws a label/value pair for the status screen. label may be
// Japanese ("物理攻撃力") or Latin ("Lv", "EXP", ...); value is always a
// number.
func drawStatusRow(screen *ebiten.Image, g *Game, label, value string, labelX, valueX, y, lineX, lineW, fontSize, lineOffsetY float64) {
	face := g.FontFace(fontSize)

	labelOp := &text.DrawOptions{}
	labelOp.GeoM.Translate(labelX, y)
	labelOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, label, face, labelOp)

	valueOp := &text.DrawOptions{}
	valueOp.GeoM.Translate(valueX, y)
	valueOp.PrimaryAlign = text.AlignEnd
	valueOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, value, face, valueOp)

	fillRect(screen, lineX, y+lineOffsetY, lineW, 1, statusLineColor)
}

func (m *MenuScene) drawStatusScreen(screen *ebiten.Image) {
	g := m.game
	i := m.statusCharIndex

	img := g.StatusPortraitImgs[i]
	iw := float64(img.Bounds().Dx())
	ih := float64(img.Bounds().Dy())
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(statusContentCenterX-iw/2, statusPortraitY-ih/2)
	screen.DrawImage(img, op)

	nameOp := &text.DrawOptions{}
	nameOp.GeoM.Translate(statusContentCenterX, statusNameY)
	nameOp.PrimaryAlign = text.AlignCenter
	nameOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, PlayerNames[i], g.FontFace(statusNameFontSize), nameOp)

	drawStatusRow(screen, g, "Lv", fmt.Sprintf("%d/%d", g.PlayerLv[i], maxPlayerLevel),
		statusLevelX, statusLeftValueX, statusLvY, statusLeftLineX, statusLeftLineW,
		statusFontSize, statusLeftLineOffsetY)

	drawStatusRow(screen, g, "EXP", fmt.Sprintf("%d/%d", g.PlayerEXP[i], g.PlayerNextEXP[i]),
		statusLeftLabelX, statusLeftValueX, statusExpY, statusLeftLineX, statusLeftLineW,
		statusFontSize, statusLeftLineOffsetY)

	drawStatusRow(screen, g, "HP", fmt.Sprintf("%d", g.PlayerMaxHP[i]),
		statusLeftLabelX, statusLeftValueX, statusHpY, statusLeftLineX, statusLeftLineW,
		statusFontSize, statusLeftLineOffsetY)

	drawStatusRow(screen, g, "MP", fmt.Sprintf("%d", g.PlayerMaxMP[i]),
		statusLeftLabelX, statusLeftValueX, statusMpY, statusLeftLineX, statusLeftLineW,
		statusFontSize, statusLeftLineOffsetY)

	statusValues := []int{
		g.PlayerAtk[i],
		g.PlayerMagicAtk[i],
		g.PlayerDef[i],
		g.PlayerMagicDef[i],
		g.PlayerSpd[i],
		g.PlayerLuck[i],
	}
	for idx, row := range statusStatRows {
		drawStatusRow(screen, g, row.label, fmt.Sprintf("%d", statusValues[idx]),
			statusRightLabelX, statusRightValueX, row.y, statusRightLineX, statusRightLineW,
			statusFontSize, statusRightLineOffsetY)
	}

	for idx := range partySize {
		cx := statusPartyIconStartX + float64(idx)*statusPartyIconGap
		cy := statusPartyIconY

		isSelected := idx == m.statusCharIndex

		img := g.PartyIconImgs[idx]
		iw := float64(img.Bounds().Dx())
		ih := float64(img.Bounds().Dy())
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(cx-iw/2, cy-ih/2)
		if !isSelected {
			op.ColorScale.Scale(0.45, 0.45, 0.45, 1.0)
		}
		screen.DrawImage(img, op)
	}

	leftArrowX, rightArrowX := statusPartyArrowX(g)

	leftOp := &text.DrawOptions{}
	leftOp.GeoM.Translate(leftArrowX, statusPartyIconY)
	leftOp.SecondaryAlign = text.AlignCenter
	leftOp.PrimaryAlign = text.AlignEnd
	leftOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, "◀", g.FontFace(18), leftOp)

	rightOp := &text.DrawOptions{}
	rightOp.GeoM.Translate(rightArrowX, statusPartyIconY)
	rightOp.SecondaryAlign = text.AlignCenter
	rightOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, "▶", g.FontFace(18), rightOp)
}

func statusPartyArrowX(g *Game) (leftX, rightX float64) {
	const arrowGap = 5.0

	firstHalfW := float64(g.PartyIconImgs[0].Bounds().Dx()) / 2
	leftX = statusPartyIconStartX - firstHalfW - arrowGap

	lastIdx := partySize - 1
	lastCX := statusPartyIconStartX + float64(lastIdx)*statusPartyIconGap
	lastHalfW := float64(g.PartyIconImgs[lastIdx].Bounds().Dx()) / 2
	rightX = lastCX + lastHalfW + arrowGap
	return
}

func slotListFirstIndex(saveMode bool) int {
	if saveMode {
		return 1
	}
	return 0
}

func slotListItemCount(saveMode bool) int {
	if saveMode {
		return maxSaveSlots
	}
	return saveSlotCount
}

func slotListMaxScrollTop(saveMode bool) int {
	return slotListItemCount(saveMode) - slotsPerPageView
}

func slotIndexAtListPosition(saveMode bool, position int) int {
	return slotListFirstIndex(saveMode) + position
}

func stepSlotIndex(currentIndex, direction int, saveMode bool) int {
	firstIndex := slotListFirstIndex(saveMode)
	itemCount := slotListItemCount(saveMode)
	position := stepListIndex(currentIndex-firstIndex, direction, itemCount)
	return firstIndex + position
}

func clampSlotScrollTop(scrollTop, selectedIndex int) int {
	return clampSlotScrollTopForMode(scrollTop, selectedIndex, false)
}

func clampSlotScrollTopForMode(scrollTop, selectedIndex int, saveMode bool) int {
	selectedPosition := selectedIndex - slotListFirstIndex(saveMode)
	if selectedPosition < scrollTop {
		scrollTop = selectedPosition
	} else if selectedPosition > scrollTop+slotsPerPageView-1 {
		scrollTop = selectedPosition - slotsPerPageView + 1
	}
	if scrollTop < 0 {
		scrollTop = 0
	} else if maxScrollTop := slotListMaxScrollTop(saveMode); scrollTop > maxScrollTop {
		scrollTop = maxScrollTop
	}
	return scrollTop
}

func drawSlotList(screen *ebiten.Image, g *Game, selectedIndex int, slotData [saveSlotCount]*SaveData, slotThumbs [saveSlotCount]*ebiten.Image, scrollTop int, cardStartX, cardStartY, dragOffsetY float64, saveMode bool) {

	cardH := float64(g.SaveThumbFrameImg.Bounds().Dy())
	cardW := float64(g.SaveThumbFrameImg.Bounds().Dx())
	itemCount := slotListItemCount(saveMode)

	listRect := image.Rect(int(cardStartX), int(cardStartY), int(cardStartX+cardW), int(cardStartY+cardH*slotsPerPageView))
	dst := screen.SubImage(listRect).(*ebiten.Image)

	for dispIdx := -1; dispIdx <= slotsPerPageView; dispIdx++ {
		position := scrollTop + dispIdx
		if position < 0 || position >= itemCount {
			continue
		}
		i := slotIndexAtListPosition(saveMode, position)

		isSelected := i == selectedIndex

		cardX := cardStartX
		cardY := cardStartY + dragOffsetY + float64(dispIdx)*(cardH+slotCardGapY)

		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(cardX, cardY)
		dst.DrawImage(g.SaveThumbFrameImg, op)
		if isSelected {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(cardX, cardY)
			dst.DrawImage(g.SaveThumbFrameSelImg, op)
		}

		numOp := &text.DrawOptions{}
		numOp.GeoM.Translate(cardX+slotNumOffsetX, cardY+cardH*slotNumYRatio)
		numOp.PrimaryAlign = text.AlignCenter
		numOp.SecondaryAlign = text.AlignCenter
		numOp.ColorScale.ScaleWithColor(uiColorText)
		slotLabel := fmt.Sprintf("%02d", i)
		if i == 0 {
			slotLabel = "AUTO"
		}
		text.Draw(dst, slotLabel, g.FontFace(slotNumSize), numOp)

		thumbX := cardX + slotThumbOffsetX
		thumbY := cardY + cardH*slotThumbYRatio - slotThumbH/2
		if slotThumbs[i] != nil {
			drawImageFitAspect(dst, slotThumbs[i], thumbX, thumbY, slotThumbW, slotThumbH)
		}

		d := slotData[i]
		tx := cardX + slotTextOffsetX
		ty := cardY + slotTextStartY
		slotTextFace := g.FontFace(slotTextFontSize)

		if d != nil {
			locOp := &text.DrawOptions{}
			locOp.GeoM.Translate(tx, ty)
			locOp.ColorScale.ScaleWithColor(uiColorText)
			text.Draw(dst, d.LocationName, slotTextFace, locOp)

			lvOp := &text.DrawOptions{}
			lvOp.GeoM.Translate(tx, ty+slotTextLineGap)
			lvOp.ColorScale.ScaleWithColor(uiColorText)
			text.Draw(dst, fmt.Sprintf("Lv %d", d.PlayerLv[0]), slotTextFace, lvOp)

			dateOp := &text.DrawOptions{}
			dateOp.GeoM.Translate(tx, ty+slotTextLineGap*2)
			dateOp.ColorScale.ScaleWithColor(uiColorText)
			text.Draw(dst, d.SavedAt, slotTextFace, dateOp)

			playTime := FormatPlayTime(d.PlayTime)
			timeOp := &text.DrawOptions{}
			timeOp.GeoM.Translate(thumbX-text.Advance(playTime, slotTextFace)-slotTextThumbGap, ty+slotTextLineGap*2)
			timeOp.ColorScale.ScaleWithColor(uiColorText)
			text.Draw(dst, playTime, slotTextFace, timeOp)
		}
	}

	barX := scrollBarX + (cardStartX - slotCardStartX)
	barTop := slotScrollBarTop(cardStartY)
	drawSaveScrollBar(screen, float64(scrollTop)-dragOffsetY/cardH, barX, barTop, slotListMaxScrollTop(saveMode))
}

func hitTestSlotList(g *Game, tapX, tapY float64, scrollTop int, dragOffsetY, cardStartX, cardStartY float64, saveMode bool) (int, bool) {
	cardW := float64(g.SaveThumbFrameImg.Bounds().Dx())
	cardH := float64(g.SaveThumbFrameImg.Bounds().Dy())
	itemCount := slotListItemCount(saveMode)

	var rects []tapRect
	var absIdx []int
	for dispIdx := range slotsPerPageView {
		position := scrollTop + dispIdx
		if position >= itemCount {
			break
		}
		i := slotIndexAtListPosition(saveMode, position)
		cardY := cardStartY + dragOffsetY + float64(dispIdx)*(cardH+slotCardGapY)
		rects = append(rects, tapRect{x: cardStartX, y: cardY, w: cardW, h: cardH})
		absIdx = append(absIdx, i)
	}
	p := touchPoint{tapX, tapY}
	for i, r := range rects {
		if r.contains(p) {
			return absIdx[i], true
		}
	}
	return -1, false
}

func drawConfirmDialog(screen *ebiten.Image, game *Game, message string, selectedIndex int, horizontalOffset float64, showChoices ...bool) {
	displayChoices := true
	if len(showChoices) > 0 {
		displayChoices = showChoices[0]
	}

	winW := confirmPanelW
	winH := confirmPanelH

	winX := float64(gameWidth)/2 - winW/2 + horizontalOffset
	winY := float64(gameHeight)/2 - winH/2 + confirmImageOffsetY

	fillRect(screen, winX, winY, winW, winH, uiColorText)
	fillRect(screen, winX+confirmPanelBorderWidth, winY+confirmPanelBorderWidth, winW-confirmPanelBorderWidth*2, winH-confirmPanelBorderWidth*2, uiColorConfirmBg)

	face := game.FontFace(confirmFontSize)
	lineOp := &text.DrawOptions{}
	lineOp.PrimaryAlign = text.AlignCenter
	lineOp.LineSpacing = face.Metrics().HAscent + face.Metrics().HDescent + 4
	lineOp.ColorScale.ScaleWithColor(uiColorText)
	if displayChoices {
		lineOp.GeoM.Translate(winX+winW/2+confirmTextOffsetX, winY+confirmTextOffsetY)
	} else {
		lineOp.GeoM.Translate(winX+winW/2+confirmTextOffsetX, winY+winH/2)
		lineOp.SecondaryAlign = text.AlignCenter
	}
	text.Draw(screen, message, face, lineOp)

	if displayChoices {
		choices := []string{"はい", "いいえ"}
		choiceFace := game.FontFace(confirmFontSize)
		for j, choice := range choices {
			centerX := winX + winW/2 + confirmChoiceOffsetX
			centerY := winY + confirmChoiceStartY + float64(j)*confirmChoiceGap
			col := uiColorText
			if j == selectedIndex {
				col = uiColorSelect
				labelW := text.Advance(choice, choiceFace)
				arrowOp := &text.DrawOptions{}
				arrowOp.GeoM.Translate(centerX-labelW/2-text.Advance("▶ ", choiceFace), centerY)
				arrowOp.ColorScale.ScaleWithColor(col)
				text.Draw(screen, "▶", choiceFace, arrowOp)
			}
			choiceOp := &text.DrawOptions{}
			choiceOp.GeoM.Translate(centerX, centerY)
			choiceOp.PrimaryAlign = text.AlignCenter
			choiceOp.ColorScale.ScaleWithColor(col)
			text.Draw(screen, choice, choiceFace, choiceOp)
		}
	}
}

func hitTestConfirmDialog(horizontalOffset float64) (int, bool) {
	winW := confirmPanelW
	winH := confirmPanelH
	winX := float64(gameWidth)/2 - winW/2 + horizontalOffset
	winY := float64(gameHeight)/2 - winH/2 + confirmImageOffsetY

	choices := []string{"はい", "いいえ"}
	rects := make([]tapRect, len(choices))
	const choiceHitW = 240.0
	for j := range choices {
		centerX := winX + winW/2 + confirmChoiceOffsetX
		centerY := winY + confirmChoiceStartY + float64(j)*confirmChoiceGap
		rects[j] = tapRect{x: centerX - choiceHitW/2, y: centerY - 6, w: choiceHitW, h: confirmChoiceGap}
	}
	return hitTestTapRects(rects)
}

const (
	scrollBarTrackWidth  = 3.0
	scrollBarTrackHeight = 456.0
	scrollBarCursorWidth = 3.0
	scrollBarCursorH     = 129.0
)

var (
	scrollBarTrackColor  = color.NRGBA{255, 255, 255, 120}
	scrollBarCursorColor = color.NRGBA{255, 0, 12, 235}
)

const (
	scrollBarTouchPad      = 16.0
	itemScrollBarTouchPadX = 16.0
)

func slotScrollBarX(cardStartX float64) float64 {
	return scrollBarX + (cardStartX - slotCardStartX)
}

func slotScrollBarTop(cardStartY float64) float64 {
	return scrollBarTopY + (cardStartY - slotCardStartY)
}

func slotScrollBarRect(cardStartX, cardStartY float64) (x, y, w, h float64) {
	x = slotScrollBarX(cardStartX) - scrollBarTouchPad
	y = slotScrollBarTop(cardStartY)
	w = scrollBarCursorWidth + scrollBarTouchPad*2
	h = scrollBarTrackHeight
	return
}

func updateSlotListScroll(dt float64, game *Game, scrollBarDrag, listDrag *dragScrollState, scrollTop *int, dragAccum, scrollTarget *float64, cardStartX, cardStartY, dragLeft float64, saveMode bool) (int, bool) {
	cardHeight := float64(game.SaveThumbFrameImg.Bounds().Dy())
	maxScrollTop := slotListMaxScrollTop(saveMode)
	if cardHeight <= 0 {
		return -1, false
	}
	maxOffset := float64(maxScrollTop)
	*scrollTarget = max(0, min(*scrollTarget, maxOffset))
	position := float64(*scrollTop) - *dragAccum/cardHeight
	position = approachScrollPosition(position, *scrollTarget, dt, maxOffset)
	setSlotScrollPosition(position, scrollTop, dragAccum, cardHeight, maxOffset)

	barX, barY, barW, barH := slotScrollBarRect(cardStartX, cardStartY)
	scrollBarHandled := updateSlotScrollBar(
		scrollBarDrag, scrollTop, dragAccum, scrollTarget, maxScrollTop, cardHeight,
		tapRect{x: barX, y: barY, w: barW, h: barH},
	)
	cardWidth := float64(game.SaveThumbFrameImg.Bounds().Dx())
	viewport := tapRect{x: cardStartX, y: cardStartY, w: cardWidth, h: cardHeight * slotsPerPageView}
	if wheelY := wheelDeltaInViewport(viewport); wheelY != 0 && !scrollBarHandled {
		*scrollTarget = scrollPositionByWheel(*scrollTarget, wheelY, maxOffset, cardHeight)
	}

	dragRight := slotScrollBarX(cardStartX) - scrollBarTouchPad
	moveAmt := listDrag.step(dragLeft, cardStartY, dragRight-dragLeft, cardHeight*slotsPerPageView)
	tappedIndex, tapped := -1, false
	if listDrag.justTapped {
		tappedIndex, tapped = hitTestSlotList(
			game, listDrag.tapX, listDrag.tapY, *scrollTop, *dragAccum, cardStartX, cardStartY, saveMode,
		)
	}
	if !scrollBarHandled && moveAmt != 0 {
		position = scrollPositionAfterDrag(float64(*scrollTop)-*dragAccum/cardHeight, -moveAmt/cardHeight, 0, maxOffset)
		setSlotScrollPosition(position, scrollTop, dragAccum, cardHeight, maxOffset)
		*scrollTarget = position
	}
	return tappedIndex, tapped
}

func updateSlotScrollBar(drag *dragScrollState, scrollTop *int, dragAccum, scrollTarget *float64, maxScrollTop int, cardHeight float64, hitbox tapRect) bool {
	if cardHeight <= 0 {
		return false
	}
	position := float64(*scrollTop) - *dragAccum/cardHeight
	position, changed, handled := updateScrollBarPosition(
		drag, hitbox, scrollBarCursorH, position, float64(maxScrollTop),
	)
	if changed {
		setSlotScrollPosition(position, scrollTop, dragAccum, cardHeight, float64(maxScrollTop))
		*scrollTarget = position
	}
	return handled
}

func setSlotScrollPosition(position float64, scrollTop *int, dragAccum *float64, cardHeight, maxPosition float64) {
	position = max(0, min(position, maxPosition))
	*scrollTop = int(position)
	*dragAccum = -(position - float64(*scrollTop)) * cardHeight
}

func drawSaveScrollBar(screen *ebiten.Image, scrollTop float64, scrollBarX, barTop float64, maxScrollTop int) {
	fillRect(screen, scrollBarX, barTop, scrollBarTrackWidth, scrollBarTrackHeight, scrollBarTrackColor)

	cursorY := scrollBarThumbY(barTop, scrollBarTrackHeight, scrollBarCursorH, scrollTop, float64(maxScrollTop))

	fillRect(screen, scrollBarX, cursorY, scrollBarCursorWidth, scrollBarCursorH, scrollBarCursorColor)
}

func drawImageFitAspect(screen *ebiten.Image, img *ebiten.Image, x, y, w, h float64) {
	if img == nil {
		return
	}
	iw := float64(img.Bounds().Dx())
	ih := float64(img.Bounds().Dy())
	if iw == 0 || ih == 0 {
		return
	}
	scale := w / iw
	if sh := h / ih; sh < scale {
		scale = sh
	}
	drawW := iw * scale
	drawH := ih * scale
	offsetX := x + (w-drawW)/2
	offsetY := y + (h-drawH)/2

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(offsetX, offsetY)
	screen.DrawImage(img, op)
}
