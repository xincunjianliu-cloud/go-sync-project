package main

import (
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

var optionRows = [optionCount]struct{ label, description string }{
	optionIdxMaster:       {"全体", "ゲーム全体の音量を調整できます"},
	optionIdxBGM:          {"BGM", "BGMの音量を調整できます"},
	optionIdxSE:           {"効果音", "効果音の音量を調整できます"},
	optionIdxDisplayMode:  {"画面モード", "フルスクリーンとウィンドウを切り替えられます（F4・Alt+Enterでも切り替え可）"},
	optionIdxMessageSpeed: {"メッセージ速度", "メッセージの表示速度を変更できます"},
	optionIdxCursorMemory: {"カーソル記憶", "ONにすると直前に選択していたコマンドや項目の位置を記憶します"},
	optionIdxAutoSave:     {"オートセーブ", "自動でセーブするかどうかを切り替えます"},
	optionIdxBrightness:   {"画面の明るさ", "画面の明るさを調整できます"},
	optionIdxReset:        {"すべてを初期設定に戻す", ""},
}

const (
	optionControlRowGapY = 50.0
	optionSectionGapY    = 30.0
	optionRowTapH        = 32.0

	volumeStep = 0.01 // 左右キー1回で変わる量
)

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
	return idx <= optionIdxSE || idx == optionIdxBrightness
}

// optionLayout は、オプション画面の行と見出しの高さ(スクロールする前)。
type optionLayout struct {
	row [optionCount]float64 // 行の真ん中(「初期設定に戻す」だけは文字の上端)

	volumeHeading, displayHeading, systemHeading float64 // 文字の上端

	preview   float64 // メッセージ速度の見本
	resetLine float64
}

func (m *MenuScene) optionLayout() optionLayout {
	var l optionLayout
	top := volumePanelY + m.optionPanelHeadingOffset()
	l.volumeHeading = top - 34
	for i := optionIdxMaster; i <= optionIdxSE; i++ {
		l.row[i] = top + volumeBarH/2 + float64(i)*volumeRowGapY
	}

	l.displayHeading = l.row[optionIdxSE] + volumeBarH/2 + 7 + optionSectionGapY
	l.row[optionIdxDisplayMode] = l.displayHeading + 49
	l.row[optionIdxMessageSpeed] = l.row[optionIdxDisplayMode]
	if m.game.displayModeOptionVisible() {
		l.row[optionIdxMessageSpeed] += optionControlRowGapY
	}
	l.preview = l.row[optionIdxMessageSpeed] + 30

	l.systemHeading = l.preview + 30 + optionSectionGapY
	l.row[optionIdxCursorMemory] = l.systemHeading + 46
	l.row[optionIdxAutoSave] = l.row[optionIdxCursorMemory] + optionControlRowGapY
	l.row[optionIdxBrightness] = l.row[optionIdxAutoSave] + optionControlRowGapY

	l.resetLine = l.row[optionIdxBrightness] + 32 + optionSectionGapY
	l.row[optionIdxReset] = l.resetLine + 24
	return l
}

// contentBottom は、一番下の行の下端。
func (l optionLayout) contentBottom() float64 {
	return l.row[optionIdxReset] + optionItemFontSize + 4
}

// optionRowScreenY は、idx番目の行を今描いている高さ。
func (m *MenuScene) optionRowScreenY(idx int) float64 {
	return m.optionLayout().row[idx] - m.optionScroll.offset
}

func (m *MenuScene) optionViewportRect() tapRect {
	top := volumePanelY + m.optionPanelHeadingOffset() - 40
	bottom := gameHeight - menuDescOffsetY - 24
	right := m.optionLayoutX(optionScrollBarMenuX) - scrollBarTouchPad
	return tapRect{x: menuFrameDividerX, y: top, w: right - menuFrameDividerX, h: bottom - top}
}

func (m *MenuScene) maxOptionScrollOffset() float64 {
	viewport := m.optionViewportRect()
	return max(m.optionLayout().contentBottom()-viewport.y-viewport.h, 0)
}

func (m *MenuScene) optionScrollBar() scrollBar {
	viewport := m.optionViewportRect()
	bar := menuScrollBar(m.optionLayoutX(optionScrollBarMenuX), viewport.h/(m.optionLayout().contentBottom()-viewport.y))
	bar.y += m.optionPanelHeadingOffset()
	return bar
}

func (m *MenuScene) optionScrollArea() scrollArea {
	viewport := m.optionViewportRect()
	return scrollArea{
		maxOffset: m.maxOptionScrollOffset(),
		unitPx:    1,
		wheel:     viewport,
		drag:      viewport,
		bar:       m.optionScrollBar(),
	}
}

func (m *MenuScene) scrollOptionSelectionIntoView() {
	maxOffset := m.maxOptionScrollOffset()
	switch m.optionIndex {
	case optionIdxMaster:
		m.optionScroll.target = 0
		return
	case optionIdxReset:
		m.optionScroll.target = maxOffset
		return
	}

	viewport := m.optionViewportRect()
	rowY := m.optionLayout().row[m.optionIndex]
	margin := optionItemFontSize / 2
	switch m.optionRowHiddenSide(m.optionIndex) {
	case -1:
		m.optionScroll.target = rowY - viewport.y - margin
	case 1:
		m.optionScroll.target = rowY - (viewport.y + viewport.h - margin)
	}
	m.optionScroll.target = max(0, min(m.optionScroll.target, maxOffset))
}

// optionRowHiddenSide は、行が上に隠れていれば-1、下に隠れていれば1、
// 見えていれば0を返す。
func (m *MenuScene) optionRowHiddenSide(idx int) int {
	viewport := m.optionViewportRect()
	margin := optionItemFontSize / 2
	screenY := m.optionLayout().row[idx] - m.optionScroll.target
	switch {
	case screenY < viewport.y+margin-scrollRowEpsilon:
		return -1
	case screenY > viewport.y+viewport.h-margin+scrollRowEpsilon:
		return 1
	}
	return 0
}

// selectVisibleOption は、選んでいる行がスクロールで隠れたら、
// いちばん近い見えている行を選ぶ。
func (m *MenuScene) selectVisibleOption() {
	for range optionCount {
		side := m.optionRowHiddenSide(m.optionIndex)
		if side == 0 {
			return
		}
		m.optionIndex = m.nextOptionIndex(m.optionIndex, -side)
	}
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
	optionControlWidth    = 245.0
	optionScrollBarMenuX  = 920.0
	optionItemLabelIndent = 45.0
)

// 項目名の左端から操作欄の右端までを、区切り線の中央に合わせる。
const (
	optionRowContentOffsetX = (volumeContentW - optionItemLabelIndent - volumeLabelBarGap - optionControlWidth) / 2
	optionCtrlLabelX        = volumeGroupX + optionItemLabelIndent + optionRowContentOffsetX
	optionControlLeftX      = volumeGroupX + volumeLabelBarGap + optionRowContentOffsetX
	optionValueX            = optionControlLeftX + optionControlWidth/2
	optionRowContentCenterX = (optionCtrlLabelX + optionControlLeftX + optionControlWidth) / 2
)

func (m *MenuScene) optionLayoutX(x float64) float64 {
	if !m.titleOptions {
		return x
	}
	return x + gameWidth/2 - optionBoxCenterX
}

func (m *MenuScene) optionVolumeBarX() float64 {
	return m.optionLayoutX(optionControlLeftX)
}

// optionDirs は、値を切り替える向き(◀が-1、▶が1)。
var optionDirs = [...]int{-1, 1}

func optionArrowGlyph(dir int) string {
	if dir < 0 {
		return "◀"
	}
	return "▶"
}

// optionArrowShown は、行idxにdirの向きの矢印を出すか(その向きに切り替えられるか)。
func (m *MenuScene) optionArrowShown(idx, dir int) bool {
	switch idx {
	case optionIdxDisplayMode:
		return m.game.displayModeOptionVisible()
	case optionIdxMessageSpeed:
		next := m.game.MessageSpeed + dir
		return next >= 0 && next <= 2
	case optionIdxCursorMemory, optionIdxAutoSave:
		return true
	}
	return false
}

func (m *MenuScene) optionArrowX(dir int) float64 {
	return m.optionVolumeBarX() + optionArrowOffsetX(m.game.FontFace(optionItemFontSize), dir)
}

// optionArrowOffsetX は、スライダーの左端から矢印の真ん中まで。見えている部分の
// 外側の端を、スライダーの端にそろえる。
func optionArrowOffsetX(face text.Face, dir int) float64 {
	glyph := optionArrowGlyph(dir)
	g := text.AppendGlyphs(nil, glyph, face, nil)[0]
	center := text.Advance(glyph, face) / 2
	if dir < 0 {
		return center - (g.X + float64(g.Image.Bounds().Min.X))
	}
	return optionControlWidth + center - (g.X + float64(g.Image.Bounds().Max.X))
}

// optionRowAt は、pの所にある行の番号。
func (m *MenuScene) optionRowAt(p touchPoint) (int, bool) {
	if !m.optionViewportRect().contains(p) {
		return 0, false
	}
	for idx := range optionCount {
		if idx == optionIdxDisplayMode && !m.game.displayModeOptionVisible() {
			continue
		}
		r := tapRect{x: optionCtrlLabelX, y: m.optionRowScreenY(idx) - optionRowTapH/2, w: volumeLabelBarGap + volumeBarW, h: optionRowTapH}
		switch {
		case idx <= optionIdxSE:
			r.x = volumeGroupX
			r.w += optionRowContentOffsetX
		case idx == optionIdxReset:
			r.x = volumeGroupX
			r.y += 10
		}
		r.x = m.optionLayoutX(r.x - 4)
		r.w += 4
		if r.contains(p) {
			return idx, true
		}
	}
	return 0, false
}

// optionArrowAt は、pの所にある矢印の行と向き。
func (m *MenuScene) optionArrowAt(p touchPoint) (idx, dir int, ok bool) {
	if !m.optionViewportRect().contains(p) {
		return 0, 0, false
	}
	for idx := range optionCount {
		for _, dir := range optionDirs {
			if m.optionArrowShown(idx, dir) && arrowTapRect(m.optionArrowX(dir), m.optionRowScreenY(idx)).contains(p) {
				return idx, dir, true
			}
		}
	}
	return 0, 0, false
}

// sliderAt は、pの所にあるスライダーの行。
func (m *MenuScene) sliderAt(p touchPoint) (int, bool) {
	if !m.optionViewportRect().contains(p) {
		return 0, false
	}
	for idx := range optionCount {
		r := tapRect{x: m.optionVolumeBarX() - volumeKnobRSel, y: m.optionRowScreenY(idx) - optionRowTapH/2, w: volumeBarW + volumeKnobRSel*2, h: optionRowTapH}
		if isSliderOptionRow(idx) && r.contains(p) {
			return idx, true
		}
	}
	return 0, false
}

var uiMobileArrowsEnabled bool

// arrowTapRect は、真ん中が(x, y)の矢印を押せる範囲。スマホでは広くする。
func arrowTapRect(x, y float64) tapRect {
	halfW, halfH := 14.0, 16.0
	if uiMobileArrowsEnabled {
		halfW, halfH = 22.0, 22.0
	}
	return tapRect{x: x - halfW, y: y - halfH, w: halfW * 2, h: halfH * 2}
}

func arrowTapped(x, y float64) bool {
	return arrowTapRect(x, y).justPressed(0)
}

func (m *MenuScene) updateOption(dt float64) {
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.finishVolumeInput()
		if m.titleOptions {
			m.nextScene = m.backScene
		} else {
			m.menuState = menuStateMain
		}
		return
	}

	if m.updateVolumeBarDrag() {
		m.optionScroll.ease(dt, m.maxOptionScrollOffset())
		m.optionIndex = m.volumeDragRow
		return
	}

	if step := menuStepY(); step != 0 {
		if next := m.nextOptionIndex(m.optionIndex, step); next != m.optionIndex {
			m.optionIndex = next
			m.game.Audio.PlaySEByKey("cursor")
		}
		m.optionScroll.list.velocity = 0
		m.scrollOptionSelectionIntoView()
	}

	scroll := m.optionScroll.update(dt, m.optionScrollArea())
	if scroll.moved {
		m.selectVisibleOption()
	}
	if scroll.busy {
		return
	}
	if scroll.tapped {
		if idx, dir, ok := m.optionArrowAt(scroll.tap); ok {
			m.optionIndex = idx
			m.changeOptionValue(idx, dir)
			return
		}
		if idx, ok := m.optionRowAt(scroll.tap); ok {
			if idx != m.optionIndex {
				m.game.Audio.PlaySEByKey("cursor")
			}
			m.optionIndex = idx
			m.confirmOption()
			return
		}
	}

	if isSliderOptionRow(m.optionIndex) {
		m.updateVolumeKeys()
	} else {
		m.finishVolumeInput()
		dir := menuStepX()
		if m.optionIndex != optionIdxMessageSpeed {
			// 2つの値を切り替えるだけの行は、押し続けても1回しか変えない。
			dir = menuPressX()
		}
		if m.optionArrowShown(m.optionIndex, dir) && dir != 0 {
			m.changeOptionValue(m.optionIndex, dir)
		}
	}
	if isConfirmKeyPressed() {
		m.confirmOption()
	}
}

// changeOptionValue は、矢印のある行の値をdirの向きに1つ変える。
func (m *MenuScene) changeOptionValue(idx, dir int) {
	g := m.game
	switch idx {
	case optionIdxDisplayMode:
		g.setFullscreen(!g.Fullscreen)
	case optionIdxMessageSpeed:
		g.MessageSpeed += dir
		m.previewTicks = 0
	case optionIdxCursorMemory:
		g.RememberCursor = !g.RememberCursor
	case optionIdxAutoSave:
		g.AutoSaveEnabled = !g.AutoSaveEnabled
	}
	g.SaveGameSettings()
	g.Audio.PlaySEByKey("cursor")
}

// confirmOption は、行を押すか確定キー(Enter/Z等)を押したとき。値は左右キー・矢印・
// スライダーで変えるので、ここで何か起こるのは「初期設定に戻す」だけ。
func (m *MenuScene) confirmOption() {
	if m.optionIndex != optionIdxReset {
		return
	}
	m.finishVolumeInput()
	m.openDialog(menuStateOptionResetConfirm)
	m.game.Audio.PlaySEByKey("decide")
}

func (m *MenuScene) performOptionReset() {
	g := m.game
	g.Audio.SetVolume(defaultBGMVolume)
	g.Audio.SetSEVolume(defaultSEVolume)
	g.Audio.SetMasterVolume(defaultMasterVolume)
	g.MessageSpeed = defaultMessageSpeed
	g.WindowWidth = defaultWindowWidth
	g.WindowHeight = defaultWindowHeight
	g.RememberCursor = defaultRememberCursor
	g.AutoSaveEnabled = defaultAutoSaveEnabled
	g.ScreenBrightness = defaultScreenBrightness
	g.LastMenuIndex = 0
	g.LastSkillCharIndex = 0
	g.LastSkillSubIndex = 0
	g.LastSkillLevelCursor = 0
	g.LastStatusCharIndex = 0
	g.LastItemListIndex = 0
	if g.displayModeOptionVisible() {
		g.setFullscreen(g.defaultFullscreenSetting())
	}
	g.SaveGameSettings()
}

func (m *MenuScene) updateOptionResetConfirm() {
	switch m.pollConfirmDialog() {
	case confirmNo:
		m.menuState = menuStateOption
	case confirmYes:
		m.performOptionReset()
		m.openDialog(menuStateOptionResetDone)
	}
}

func (m *MenuScene) updateOptionResetDone() {
	if pollMessageDialog(m.game, &m.inputLockTicks) {
		m.menuState = menuStateOption
	}
}

// sliderValue は、スライダーの行の値(0〜1)。
func (m *MenuScene) sliderValue(idx int) float64 {
	switch idx {
	case optionIdxMaster:
		return m.game.Audio.masterVolume
	case optionIdxBGM:
		return m.game.Audio.volume
	case optionIdxSE:
		return m.game.Audio.seVolume
	}
	return float64(m.game.ScreenBrightness) / 100
}

func (m *MenuScene) setSlider(idx int, value float64) {
	value = clampVolume(value)
	switch idx {
	case optionIdxMaster:
		m.game.Audio.SetMasterVolume(value)
	case optionIdxBGM:
		m.game.Audio.SetVolume(value)
	case optionIdxSE:
		m.game.Audio.SetSEVolume(value)
	default:
		m.game.ScreenBrightness = sliderPercent(value)
	}
}

func sliderPercent(value float64) int { return int(value*100 + 0.5) }

// updateVolumeBarDrag は、スライダーを指やマウスで動かす操作。動かしている間はtrue。
func (m *MenuScene) updateVolumeBarDrag() bool {
	if !m.volumeDragActive {
		for _, p := range justPressedTouchPoints() {
			if idx, ok := m.sliderAt(p); ok {
				m.volumeDragActive, m.volumeDragRow = true, idx
			}
		}
	}
	if !m.volumeDragActive {
		return false
	}
	pts := activeTouchPoints()
	if len(pts) == 0 {
		m.volumeDragActive = false
		m.game.SaveGameSettings()
		return false
	}
	m.setSlider(m.volumeDragRow, (pts[0].x-m.optionVolumeBarX())/volumeBarW)
	return true
}

func (m *MenuScene) updateVolumeKeys() {
	if step := menuStep(menuDirLeft, menuDirRight, menuSliderRepeatEvery); step != 0 {
		m.setSlider(m.optionIndex, m.sliderValue(m.optionIndex)+float64(step)*volumeStep)
		m.volumeKeysChanged = true
	}
	// 設定ファイルは、キーを離してから1回だけ書く。
	if m.volumeKeysChanged && menuKeys.ticks[menuDirLeft] == 0 && menuKeys.ticks[menuDirRight] == 0 {
		m.volumeKeysChanged = false
		m.game.SaveGameSettings()
	}
}

func (m *MenuScene) finishVolumeInput() {
	if m.volumeDragActive || m.volumeKeysChanged {
		m.game.SaveGameSettings()
	}
	m.volumeDragActive = false
	m.volumeKeysChanged = false
}

var messageSpeedPreview = []rune("メッセージはこの速度で表示されます")

// previewRevealCount は、メッセージ速度の見本を何文字まで出すか。全部出たら、
// 少し待ってからくり返す。
func (m *MenuScene) previewRevealCount() int {
	const holdTicks = 40
	speed, n := m.game.MessageSpeedTicks(), len(messageSpeedPreview)
	return min(m.previewTicks%(n*speed+holdTicks)/speed, n)
}
