package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	optionIdxMaster = iota
	optionIdxBGM
	optionIdxSE
	optionIdxDisplayMode
	optionIdxMessageSpeed
	optionIdxCursorMemory
	optionIdxAutoSave
	optionIdxBrightness
	optionIdxReset
	optionCount
)

const optionBrightnessStep = 5
const optionControlRowGapY = 50.0
const optionSectionGapY = 30.0

// nextOptionIndex はカーソルをdir方向(+1/-1)に1行動かす。
// 表示していない「画面モード」行は飛ばし、一覧の端では止める。
func (m *MenuScene) nextOptionIndex(from, dir int) int {
	idx := stepListIndex(from, dir, optionCount)
	if idx == optionIdxDisplayMode && !m.game.displayModeOptionVisible() {
		idx = stepListIndex(idx, dir, optionCount)
	}
	return idx
}

func isSliderOptionRow(idx int) bool {
	return idx == optionIdxBGM || idx == optionIdxSE || idx == optionIdxMaster || idx == optionIdxBrightness
}

func (m *MenuScene) optionViewportRect() tapRect {
	top := volumePanelY + m.optionPanelHeadingOffset() - 40
	bottom := float64(gameHeight) - menuDescOffsetY - 24
	right := m.optionLayoutX(optionScrollBarMenuX) - itemScrollBarTouchPadX
	return tapRect{x: menuFrameDividerX, y: top, w: right - menuFrameDividerX, h: bottom - top}
}

func (m *MenuScene) maxOptionScrollOffset() float64 {
	_, _, _, _, _, _, _, _, _, _, _, resetY := m.optionRowPositions()
	contentBottom := resetY + optionItemFontSize + 4
	return max(contentBottom-m.optionViewportRect().y-m.optionViewportRect().h, 0)
}

func (m *MenuScene) optionScrollBarGeometry() (barX, trackY, trackHeight, thumbY, thumbH float64, ok bool) {
	viewport := m.optionViewportRect()
	_, _, _, _, _, _, _, _, _, _, _, resetY := m.optionRowPositions()
	contentBottom := resetY + optionItemFontSize + 4
	contentHeight := contentBottom - viewport.y
	if contentHeight <= 0 {
		return 0, 0, 0, 0, 0, false
	}

	barX = m.optionLayoutX(optionScrollBarMenuX)
	trackHeight = min(itemScrollBarTrackH, menuFrameBottom-menuFrameTop)
	trackY = menuFrameTop + (menuFrameBottom-menuFrameTop-trackHeight)/2 + m.optionPanelHeadingOffset()
	thumbH = min(trackHeight, max(itemScrollBarMinH, trackHeight*viewport.h/contentHeight))
	thumbY = scrollBarThumbY(trackY, trackHeight, thumbH, m.optionScrollOffset, m.maxOptionScrollOffset())
	return barX, trackY, trackHeight, thumbY, thumbH, true
}

func (m *MenuScene) clipOptionTapRect(rect tapRect) tapRect {
	viewport := m.optionViewportRect()
	left := max(rect.x, viewport.x)
	top := max(rect.y, viewport.y)
	right := min(rect.x+rect.w, viewport.x+viewport.w)
	bottom := min(rect.y+rect.h, viewport.y+viewport.h)
	if right <= left || bottom <= top {
		return tapRect{}
	}
	return tapRect{x: left, y: top, w: right - left, h: bottom - top}
}

func (m *MenuScene) updateOptionScrollBar() bool {
	barX, trackY, trackHeight, _, thumbH, ok := m.optionScrollBarGeometry()
	hitbox := tapRect{}
	if ok {
		hitbox = scrollBarHitbox(barX, trackY, scrollBarCursorWidth, trackHeight, itemScrollBarTouchPadX)
	}

	position, changed, handled := updateScrollBarPosition(
		&m.optionScrollBarDrag, hitbox, thumbH, m.optionScrollOffset, m.maxOptionScrollOffset(),
	)
	if changed {
		m.optionScrollOffset = position
		m.optionScrollTarget = m.optionScrollOffset
	}
	return handled
}

func (m *MenuScene) updateOptionScrollWheel() bool {
	wheelY := wheelDeltaInViewport(m.optionViewportRect())
	if wheelY == 0 {
		return false
	}
	before := m.optionScrollTarget
	m.optionScrollTarget = scrollPositionByWheel(m.optionScrollTarget, wheelY, m.maxOptionScrollOffset(), 1)
	return m.optionScrollTarget != before
}

func (m *MenuScene) updateOptionContentDrag() (touchPoint, bool, bool) {
	viewport := m.optionViewportRect()
	delta := m.optionContentDrag.step(viewport.x, viewport.y, viewport.w, viewport.h)
	if delta != 0 {
		m.optionScrollOffset = scrollPositionAfterDrag(m.optionScrollOffset, -delta, 0, m.maxOptionScrollOffset())
		m.optionScrollTarget = m.optionScrollOffset
	}
	if m.optionContentDrag.active || delta != 0 {
		return touchPoint{}, false, true
	}
	if m.optionContentDrag.justTapped {
		return touchPoint{m.optionContentDrag.tapX, m.optionContentDrag.tapY}, true, false
	}
	return touchPoint{}, false, false
}

func optionVolumeRowCenterY(rowTopY float64) float64 {
	return rowTopY + volumeBarH/2
}

func (m *MenuScene) optionRowY(idx int) float64 {
	masterY, bgmY, seY, displayY, speedY, _, _, cursorY, autoSaveY, brightnessY, _, resetY := m.optionRowPositions()
	switch idx {
	case optionIdxMaster:
		return optionVolumeRowCenterY(masterY)
	case optionIdxBGM:
		return optionVolumeRowCenterY(bgmY)
	case optionIdxSE:
		return optionVolumeRowCenterY(seY)
	case optionIdxDisplayMode:
		return displayY
	case optionIdxMessageSpeed:
		return speedY
	case optionIdxCursorMemory:
		return cursorY
	case optionIdxAutoSave:
		return autoSaveY
	case optionIdxBrightness:
		return brightnessY
	case optionIdxReset:
		return resetY
	}
	return 0
}

func (m *MenuScene) scrollOptionSelectionIntoView() {
	viewport := m.optionViewportRect()
	if m.optionIndex == optionIdxMaster {
		m.optionScrollTarget = 0
		return
	}
	if m.optionIndex == optionIdxReset {
		m.optionScrollTarget = m.maxOptionScrollOffset()
		return
	}

	rowY := m.optionRowY(m.optionIndex)
	margin := optionItemFontSize / 2
	screenY := rowY - m.optionScrollTarget
	if screenY < viewport.y+margin {
		m.optionScrollTarget = rowY - viewport.y - margin
	} else if screenY > viewport.y+viewport.h-margin {
		m.optionScrollTarget = rowY - (viewport.y + viewport.h - margin)
	}
	m.optionScrollTarget = max(0, min(m.optionScrollTarget, m.maxOptionScrollOffset()))
}

func (m *MenuScene) optionRowPositions() (masterBarY, bgmBarY, seBarY, displayRowY, speedRowY, descRowY, sysHeaderY, cursorRowY, autoSaveRowY, brightnessRowY, resetDividerY, resetY float64) {
	masterBarY = volumePanelY
	bgmBarY = masterBarY + volumeRowGapY
	seBarY = bgmBarY + volumeRowGapY
	dispHeaderY := seBarY + volumeBarH + 7 + optionSectionGapY
	lineY2 := dispHeaderY + 24
	displayRowY = lineY2 + 25
	speedRowY = displayRowY
	if m.game.displayModeOptionVisible() {
		speedRowY += optionControlRowGapY
	}
	descRowY = speedRowY + 30
	sysHeaderY = descRowY + 30 + optionSectionGapY
	lineY4 := sysHeaderY + 24
	cursorRowY = lineY4 + 22
	autoSaveRowY = cursorRowY + optionControlRowGapY
	brightnessRowY = autoSaveRowY + optionControlRowGapY
	resetDividerY = brightnessRowY + 32 + optionSectionGapY
	resetY = resetDividerY + 24
	if m.titleOptions {
		offset := m.optionPanelHeadingOffset()
		masterBarY += offset
		bgmBarY += offset
		seBarY += offset
		displayRowY += offset
		speedRowY += offset
		descRowY += offset
		sysHeaderY += offset
		cursorRowY += offset
		autoSaveRowY += offset
		brightnessRowY += offset
		resetDividerY += offset
		resetY += offset
	}
	return
}

func (m *MenuScene) optionPanelHeadingOffset() float64 {
	if !m.titleOptions {
		return 0
	}
	headerY := volumePanelY - 34
	return titleMenuHeadingY + titleMenuHeadingFontSize + 8 - headerY
}

// optionBoxCenterX はメニュー枠の縦区切り線から右端までの、右側ボックスの
// 水平中央。オプション画面の各項目はここを基準に中央揃えする。
const optionBoxCenterX = (menuFrameDividerX + menuFrameRight) / 2

const (
	optionControlWidth float64 = 245
)

const optionScrollBarMenuX = 920.0

const optionItemLabelIndent = 45.0

// 項目名の左端から操作欄の右端までを、区切り線の中央に合わせる。
const optionRowContentOffsetX = (volumeContentW - optionItemLabelIndent - volumeLabelBarGap - optionControlWidth) / 2
const optionCtrlLabelX = volumeGroupX + optionItemLabelIndent + optionRowContentOffsetX
const optionControlLeftX = volumeGroupX + volumeLabelBarGap + optionRowContentOffsetX
const optionValueX = optionControlLeftX + optionControlWidth/2
const optionRowContentCenterX = (optionCtrlLabelX + optionControlLeftX + optionControlWidth) / 2

func optionArrowCenterX(barX float64, glyph string, face text.Face, rightEdge bool) float64 {
	advance := text.Advance(glyph, face)
	glyphs := text.AppendGlyphs(nil, glyph, face, nil)
	glyphMinX := glyphs[0].X + float64(glyphs[0].Image.Bounds().Min.X)
	glyphMaxX := glyphs[0].X + float64(glyphs[0].Image.Bounds().Max.X)
	if rightEdge {
		return barX + optionControlWidth - glyphMaxX + advance/2
	}
	return barX - glyphMinX + advance/2
}

func (m *MenuScene) optionLayoutX(x float64) float64 {
	if !m.titleOptions {
		return x
	}
	return x + float64(gameWidth)/2 - optionBoxCenterX
}

func (m *MenuScene) optionVolumeBarX() float64 {
	return m.optionLayoutX(optionControlLeftX)
}

func (m *MenuScene) optionScreenY(y float64) float64 {
	return y - m.optionScrollOffset
}

func (m *MenuScene) hitTestOptionList() (int, bool) {
	return hitTestTapRects(m.optionListTapRects())
}

func (m *MenuScene) hitTestOptionListAt(p touchPoint) (int, bool) {
	for i, rect := range m.optionListTapRects() {
		if rect.contains(p) {
			return i, true
		}
	}
	return 0, false
}

func (m *MenuScene) optionListTapRects() []tapRect {
	masterBarY, bgmBarY, seBarY, displayRowY, speedRowY, _, _, cursorRowY, autoSaveRowY, brightnessRowY, _, resetY := m.optionRowPositions()
	volumeRects := []tapRect{
		m.clipOptionTapRect(tapRect{x: m.optionLayoutX(volumeGroupX - 4), y: optionVolumeRowCenterY(masterBarY) - m.optionScrollOffset - 16, w: volumeLabelBarGap + optionRowContentOffsetX + volumeBarW + 4, h: 32}),
		m.clipOptionTapRect(tapRect{x: m.optionLayoutX(volumeGroupX - 4), y: optionVolumeRowCenterY(bgmBarY) - m.optionScrollOffset - 16, w: volumeLabelBarGap + optionRowContentOffsetX + volumeBarW + 4, h: 32}),
		m.clipOptionTapRect(tapRect{x: m.optionLayoutX(volumeGroupX - 4), y: optionVolumeRowCenterY(seBarY) - m.optionScrollOffset - 16, w: volumeLabelBarGap + optionRowContentOffsetX + volumeBarW + 4, h: 32}),
	}
	ctrlYs := []float64{displayRowY, speedRowY, cursorRowY, autoSaveRowY}
	ctrlRects := make([]tapRect, len(ctrlYs))
	for i, y := range ctrlYs {
		ctrlRects[i] = m.clipOptionTapRect(tapRect{x: m.optionLayoutX(optionCtrlLabelX - 4), y: y - m.optionScrollOffset - 16, w: volumeLabelBarGap + volumeBarW + 4, h: 32})
	}
	if !m.game.displayModeOptionVisible() {
		// 行を出していないときは当たり判定を空にする（並び順=行番号は保つ）。
		ctrlRects[0] = tapRect{}
	}
	brightnessRect := m.clipOptionTapRect(tapRect{x: m.optionLayoutX(optionCtrlLabelX - 4), y: brightnessRowY - m.optionScrollOffset - 16, w: volumeLabelBarGap + volumeBarW + 4, h: 32})
	resetRect := m.clipOptionTapRect(tapRect{x: m.optionLayoutX(volumeGroupX - 4), y: resetY - m.optionScrollOffset + 10 - 16, w: volumeLabelBarGap + volumeBarW + 4, h: 32})

	rects := append(append(append(volumeRects, ctrlRects...), brightnessRect), resetRect)
	return rects
}

var uiMobileArrowsEnabled bool

func arrowHitRect(x, y float64) (rx, ry, rw, rh float64) {
	halfW, halfH := 14.0, 16.0
	if uiMobileArrowsEnabled {
		halfW, halfH = 22.0, 22.0
	}
	return x - halfW, y - halfH, halfW * 2, halfH * 2
}

func hitTestLeftRightArrow(x, y float64) bool {
	rx, ry, rw, rh := arrowHitRect(x, y)
	_, ok := hitTestTapRects([]tapRect{{x: rx, y: ry, w: rw, h: rh}})
	return ok
}

func (m *MenuScene) updateOption(dt float64) {
	if isEscapePressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.finishVolumeInput()
		if m.titleOptions {
			m.nextScene = m.backScene
		} else {
			m.menuState = menuStateMain
		}
		return
	}

	m.optionScrollOffset = approachScrollPosition(m.optionScrollOffset, m.optionScrollTarget, dt, m.maxOptionScrollOffset())
	if m.updateOptionScrollBar() {
		return
	}
	if m.updateOptionScrollWheel() {
		return
	}

	if m.updateVolumeBarDrag() {
		m.optionIndex = m.volumeDragRow
		return
	}

	tapPoint, tapped, handled := m.updateOptionContentDrag()
	if handled {
		return
	}
	if tapped {
		if idx, dir, ok := m.hitTestOptionArrowsAt(tapPoint); ok {
			m.optionIndex = idx
			m.changeOptionValue(idx, dir)
			m.game.Audio.PlaySEByKey("cursor")
			return
		}
	}

	if idx, dir, ok := m.hitTestOptionArrows(); ok {
		m.optionIndex = idx
		m.changeOptionValue(idx, dir)
		m.game.Audio.PlaySEByKey("cursor")
		return
	}

	selectionMoved := false
	if isMenuUpRepeat() {
		next := m.nextOptionIndex(m.optionIndex, -1)
		if next != m.optionIndex {
			m.optionIndex = next
			m.game.Audio.PlaySEByKey("cursor")
			selectionMoved = true
		} else if m.optionIndex == optionIdxMaster && m.optionScrollTarget != 0 {
			selectionMoved = true
		}
	}
	if isMenuDownRepeat() {
		next := m.nextOptionIndex(m.optionIndex, +1)
		if next != m.optionIndex {
			m.optionIndex = next
			m.game.Audio.PlaySEByKey("cursor")
			selectionMoved = true
		}
	}
	if m.optionIndex == optionIdxDisplayMode && !m.game.displayModeOptionVisible() {
		m.optionIndex = optionIdxMessageSpeed
		selectionMoved = true
	}
	if selectionMoved {
		m.scrollOptionSelectionIntoView()
	}
	tappedIdx, tappedOk := 0, false
	if tapped {
		tappedIdx, tappedOk = m.hitTestOptionListAt(tapPoint)
	}
	if tappedOk {
		if tappedIdx != m.optionIndex {
			m.game.Audio.PlaySEByKey("cursor")
		}
		m.optionIndex = tappedIdx
		if isSliderOptionRow(tappedIdx) {
			return
		}
		if m.activateOption(tappedIdx) {
			m.game.Audio.PlaySEByKey("decide")
			return
		}
		return
	}

	if isSliderOptionRow(m.optionIndex) {
		m.updateVolumeKeys()
	} else {
		m.finishVolumeInput()
		if isMenuRightPressed() {
			if m.changeOptionValue(m.optionIndex, +1) {
				m.game.Audio.PlaySEByKey("cursor")
			} else {
				m.game.Audio.PlaySEByKey("error")
			}
		}
		if isMenuLeftPressed() {
			if m.changeOptionValue(m.optionIndex, -1) {
				m.game.Audio.PlaySEByKey("cursor")
			} else {
				m.game.Audio.PlaySEByKey("error")
			}
		}
	}

	if isConfirmKeyPressed() {
		// 値は左右キー、矢印のタップ、またはスライダーの操作で変更する。
		// 項目行のタップは選択のみ。確定キーで実行するのは「リセット」だけ。
		if m.activateOption(m.optionIndex) {
			m.game.Audio.PlaySEByKey("decide")
		}
		return
	}
}

func (m *MenuScene) hitTestOptionArrows() (int, int, bool) {
	for _, p := range justPressedTouchPoints() {
		if idx, dir, ok := m.hitTestOptionArrowsAt(p); ok {
			return idx, dir, true
		}
	}
	return 0, 0, false
}

func (m *MenuScene) hitTestOptionArrowsAt(p touchPoint) (int, int, bool) {
	_, _, _, displayRowY, speedRowY, _, _, cursorRowY, autoSaveRowY, _, _, _ := m.optionRowPositions()
	face := m.game.FontFace(optionItemFontSize)
	barX := m.optionVolumeBarX()
	type arrow struct {
		idx, dir int
		x, y     float64
		visible  bool
	}
	arrows := []arrow{
		{optionIdxDisplayMode, -1, optionArrowCenterX(barX, "◀", face, false), displayRowY - m.optionScrollOffset, m.game.displayModeOptionVisible()},
		{optionIdxDisplayMode, +1, optionArrowCenterX(barX, "▶", face, true), displayRowY - m.optionScrollOffset, m.game.displayModeOptionVisible()},
		{optionIdxMessageSpeed, -1, optionArrowCenterX(barX, "◀", face, false), speedRowY - m.optionScrollOffset, m.game.MessageSpeed > 0},
		{optionIdxMessageSpeed, +1, optionArrowCenterX(barX, "▶", face, true), speedRowY - m.optionScrollOffset, m.game.MessageSpeed < 2},
		{optionIdxCursorMemory, -1, optionArrowCenterX(barX, "◀", face, false), cursorRowY - m.optionScrollOffset, true},
		{optionIdxCursorMemory, +1, optionArrowCenterX(barX, "▶", face, true), cursorRowY - m.optionScrollOffset, true},
		{optionIdxAutoSave, -1, optionArrowCenterX(barX, "◀", face, false), autoSaveRowY - m.optionScrollOffset, true},
		{optionIdxAutoSave, +1, optionArrowCenterX(barX, "▶", face, true), autoSaveRowY - m.optionScrollOffset, true},
	}
	for _, a := range arrows {
		rx, ry, rw, rh := arrowHitRect(a.x, a.y)
		if a.visible && m.clipOptionTapRect(tapRect{x: rx, y: ry, w: rw, h: rh}).contains(p) {
			return a.idx, a.dir, true
		}
	}
	return 0, 0, false
}

// changeOptionValue は各設定の値をdir方向に
// 1段階変える。値が実際に変化した場合はtrueを返す。メッセージ速度は上限・
// 下限で止まり(ループしない)、これは確定キーでの変更(activateOption)とも
// 挙動を揃えるためのもの。
func (m *MenuScene) changeOptionValue(idx, dir int) bool {
	switch idx {
	case optionIdxDisplayMode:
		m.toggleDisplayMode()
		return true
	case optionIdxMessageSpeed:
		next := m.game.MessageSpeed + dir
		if next < 0 || next > 2 {
			return false
		}
		m.game.MessageSpeed = next
		m.previewTicks = 0
		m.persistSettings()
		return true
	case optionIdxCursorMemory:
		m.game.RememberCursor = !m.game.RememberCursor
		m.persistSettings()
		return true
	case optionIdxAutoSave:
		m.game.AutoSaveEnabled = !m.game.AutoSaveEnabled
		m.persistSettings()
		return true
	case optionIdxBrightness:
		next := m.game.ScreenBrightness + dir*optionBrightnessStep
		if next < 0 || next > 100 {
			return false
		}
		m.game.ScreenBrightness = next
		m.persistSettings()
		return true
	}
	return false
}

// activateOption は確定キー(Enter/Z等)でoptionIndexの行を確定した時の処理。
// 値の変更は矢印(キー/タップ)とボリュームのドラッグのみで行うため、確定キーで
// 実際に何かが起こるのは「リセット」だけ。戻り値はSE切り替え(decide/無音)の
// 判定に使われる。
func (m *MenuScene) activateOption(idx int) bool {
	if idx != optionIdxReset {
		return false
	}
	m.finishVolumeInput()
	m.confirmIndex = 1
	m.menuState = menuStateOptionResetConfirm
	lockDialogInput(&m.inputLockTicks)
	return true
}

func (m *MenuScene) toggleDisplayMode() {
	m.game.setFullscreen(!m.game.Fullscreen)
	m.persistSettings()
}

func (m *MenuScene) performOptionReset() {
	if m.game.Audio != nil {
		m.game.Audio.SetVolume(defaultBGMVolume)
		m.game.Audio.SetSEVolume(defaultSEVolume)
		m.game.Audio.SetMasterVolume(defaultMasterVolume)
	}
	m.game.MessageSpeed = defaultMessageSpeed
	m.game.WindowWidth = defaultWindowWidth
	m.game.WindowHeight = defaultWindowHeight
	m.game.RememberCursor = defaultRememberCursor
	m.game.AutoSaveEnabled = defaultAutoSaveEnabled
	m.game.ScreenBrightness = defaultScreenBrightness
	m.game.LastMenuIndex = 0
	m.game.LastSkillCharIndex = 0
	m.game.LastSkillSubIndex = 0
	m.game.LastSkillLevelCursor = 0
	m.game.LastStatusCharIndex = 0
	m.game.LastItemListIndex = 0
	if m.game.displayModeOptionVisible() {
		m.game.setFullscreen(m.game.defaultFullscreenSetting())
	}
	m.persistSettings()
}

func (m *MenuScene) updateOptionResetConfirm() {
	switch m.pollConfirmDialog() {
	case confirmPending:
		return
	case confirmNo:
		m.menuState = menuStateOption
		return
	}
	m.performOptionReset()
	m.menuState = menuStateOptionResetDone
	lockDialogInput(&m.inputLockTicks)
}

func (m *MenuScene) updateOptionResetDone() {
	if m.pollMessageDialog() {
		m.menuState = menuStateOption
	}
}

// volumeRowSetter returns the setter for a volume or brightness slider.
func (m *MenuScene) volumeRowSetter(idx int) func(float64) {
	if idx == optionIdxBrightness {
		return func(value float64) {
			m.game.ScreenBrightness = clampScreenBrightness(int(value*100 + 0.5))
		}
	}
	if m.game.Audio == nil {
		return nil
	}
	switch idx {
	case optionIdxBGM:
		return m.game.Audio.SetVolume
	case optionIdxSE:
		return m.game.Audio.SetSEVolume
	case optionIdxMaster:
		return m.game.Audio.SetMasterVolume
	}
	return nil
}

// volumeRowValue returns the current normalized value of a volume or brightness slider.
func (m *MenuScene) volumeRowValue(idx int) float64 {
	if idx == optionIdxBrightness {
		return float64(clampScreenBrightness(m.game.ScreenBrightness)) / 100
	}
	if m.game.Audio == nil {
		return 0
	}
	switch idx {
	case optionIdxBGM:
		return m.game.Audio.volume
	case optionIdxSE:
		return m.game.Audio.seVolume
	case optionIdxMaster:
		return m.game.Audio.masterVolume
	}
	return 0
}

func (m *MenuScene) updateVolumeBarDrag() bool {
	masterBarY, bgmBarY, seBarY, _, _, _, _, _, _, brightnessRowY, _, _ := m.optionRowPositions()
	audioBarX := m.optionVolumeBarX()
	rows := []struct {
		idx     int
		centerY float64
		x       float64
		w       float64
	}{
		{optionIdxMaster, optionVolumeRowCenterY(masterBarY) - m.optionScrollOffset, audioBarX, volumeBarW},
		{optionIdxBGM, optionVolumeRowCenterY(bgmBarY) - m.optionScrollOffset, audioBarX, volumeBarW},
		{optionIdxSE, optionVolumeRowCenterY(seBarY) - m.optionScrollOffset, audioBarX, volumeBarW},
		{optionIdxBrightness, brightnessRowY - m.optionScrollOffset, audioBarX, volumeBarW},
	}

	var pt touchPoint
	found := false
	if m.volumeDragActive {
		if pts := activeTouchPoints(); len(pts) > 0 {
			pt, found = pts[0], true
		}
	} else {
		const hitHalfH = 16.0
		for _, p := range justPressedTouchPoints() {
			viewport := m.optionViewportRect()
			if !p.inRect(viewport.x, viewport.y, viewport.w, viewport.h) {
				continue
			}
			for _, row := range rows {
				if p.inRect(row.x-volumeKnobRSel, row.centerY-hitHalfH, row.w+volumeKnobRSel*2, hitHalfH*2) {
					pt, found = p, true
					m.volumeDragRow = row.idx
					break
				}
			}
			if found {
				break
			}
		}
	}

	if !found {
		if m.volumeDragActive {
			m.volumeDragActive = false
			m.persistSettings()
		}
		return false
	}

	m.volumeDragActive = true
	var rowX, rowW float64
	for _, row := range rows {
		if row.idx == m.volumeDragRow {
			rowX, rowW = row.x, row.w
			break
		}
	}
	ratio := (pt.x - rowX) / rowW
	if ratio < 0 {
		ratio = 0
	} else if ratio > 1 {
		ratio = 1
	}
	if set := m.volumeRowSetter(m.volumeDragRow); set != nil {
		set(ratio)
	}
	return true
}

func (m *MenuScene) updateVolumeKeys() {
	rightHeld := ebiten.IsKeyPressed(ebiten.KeyRight) || ebiten.IsKeyPressed(ebiten.KeyD)
	leftHeld := ebiten.IsKeyPressed(ebiten.KeyLeft) || ebiten.IsKeyPressed(ebiten.KeyA)
	wasHeld := m.volumeRightHoldTicks > 0 || m.volumeLeftHoldTicks > 0

	if rightHeld {
		m.volumeRightHoldTicks++
	} else {
		m.volumeRightHoldTicks = 0
	}
	if leftHeld {
		m.volumeLeftHoldTicks++
	} else {
		m.volumeLeftHoldTicks = 0
	}

	if repeatFires(m.volumeRightHoldTicks, bgmVolumeRepeatDelayTicks, bgmVolumeRepeatIntervalTicks) {
		m.changeRowVolume(m.optionIndex, bgmVolumeStep)
	}
	if repeatFires(m.volumeLeftHoldTicks, bgmVolumeRepeatDelayTicks, bgmVolumeRepeatIntervalTicks) {
		m.changeRowVolume(m.optionIndex, -bgmVolumeStep)
	}
	if wasHeld && !rightHeld && !leftHeld {
		m.persistSettings()
	}
}

func (m *MenuScene) finishVolumeInput() {
	if m.volumeDragActive || m.volumeRightHoldTicks > 0 || m.volumeLeftHoldTicks > 0 {
		m.persistSettings()
	}
	m.volumeDragActive = false
	m.volumeRightHoldTicks = 0
	m.volumeLeftHoldTicks = 0
}

func (m *MenuScene) changeRowVolume(idx int, delta float64) {
	set := m.volumeRowSetter(idx)
	if set == nil {
		return
	}
	set(clampVolume(m.volumeRowValue(idx) + delta))
}

var menuCommandDescriptions = map[string]string{
	"アイテム":    "所持しているアイテムを使用・確認できます",
	"スキル":     "スキルの使用・確認・強化ができます",
	"ステータス":   "キャラクターの詳細なステータスを確認できます",
	"セーブ":     "現在の状況をセーブします",
	"ロード":     "セーブデータをロードします",
	"オプション":   "ゲームを遊びやすいように設定できます",
	"タイトルに戻る": "タイトル画面に戻ります",
}

var menuOptionDescriptions = map[int]string{
	optionIdxBGM:          "BGMの音量を調整できます",
	optionIdxSE:           "効果音の音量を調整できます",
	optionIdxMaster:       "ゲーム全体の音量を調整できます",
	optionIdxDisplayMode:  "フルスクリーンとウィンドウを切り替えられます（F4・Alt+Enterでも切り替え可）",
	optionIdxMessageSpeed: "メッセージの表示速度を変更できます",
	optionIdxCursorMemory: "ONにすると直前に選択していたコマンドや項目の位置を記憶します",
	optionIdxAutoSave:     "自動でセーブするかどうかを切り替えます",
	optionIdxBrightness:   "画面の明るさを調整できます",
	optionIdxReset:        "設定をすべて初期値に戻します",
}

const messageSpeedPreviewText = "メッセージはこの速度で表示されます"

func (m *MenuScene) previewRevealCount() int {
	runes := []rune(messageSpeedPreviewText)
	speedTicks := m.game.MessageSpeedTicks()
	if speedTicks <= 0 {
		speedTicks = 1
	}
	holdTicks := 40
	cycleLen := len(runes)*speedTicks + holdTicks
	if cycleLen <= 0 {
		return 0
	}
	pos := m.previewTicks % cycleLen
	count := min(pos/speedTicks, len(runes))
	return count
}

func (m *MenuScene) persistSettings() {
	m.game.SaveGameSettings()
}
