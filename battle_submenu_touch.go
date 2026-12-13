package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	battleSubCmdCenterY = 440.0

	// コマンド・スキル・アイテムの一覧は、どれも最大battleSubMaxRows行を見せ、
	// それより多いとスクロールする(スクロールバーは枠の右端)。
	// battleSubPanelTop はパネルの上端で、パネルはここから画面の下まで伸ばす。
	// battleSubMaxRows行のとき、いちばん下の行の下端が画面の下端から
	// battleSubBottomMarginだけ上に来る位置。行が少ない一覧も上端は同じ。
	battleSubMaxRows      = 4
	battleSubBottomMargin = 8.0
	battleSubPanelTop     = gameHeight - battleSubBottomMargin - battleSubMaxRows*battleSubRowHeight - battleSubListTopPad

	// コマンド・スキル・アイテムの箱は、全部同じ大きさ(幅battleRowBoxW、
	// 高さbattleSubRowHeight)。幅は、アイテムのいちばん長い名前(10文字)が入る幅。
	// スキルのレベル(「Lv3▼」)は下の段の右に置くので、名前の幅を狭めない。
	// 箱の右にはbattleSideColumnWの列をあけ、右端にスクロールバーを置く
	// (箱の右端の「Lv3▼」とスクロールバーがくっつかないよう、間を広めにとる)。
	// 枠(パネル)は箱と列を合わせた幅で、右端は画面の右端のすぐ手前。
	battleRowBoxW       = 150.0
	battleSideColumnW   = 14.0
	battleSubPanelW     = battleRowBoxW + battleSideColumnW
	battleSubPanelRight = gameWidth - 2.0

	// パネルの左上を (0, 0) とした配置座標。
	// 1行は2段で、上の段に名前、下の段にMP(名前の下)やアイテムの個数(右)を置く。
	battleSubTextLocalX   = 5.0  // 箱の左端から名前・MPの左端まで
	battleSubListTopPad   = 19.0 // パネルの上端から1行目の上端まで
	battleSubRowHeight    = 56.0
	battleSubUpperLineY   = 18.0 // 行の上端から、上の段の文字の真ん中まで
	battleSubLowerLineY   = 39.0 // 行の上端から、下の段の文字の真ん中まで
	battleSubItemCountGap = 2.0  // 戦闘後の獲得アイテムで、名前と個数の間
	// battleRowCountRightInset は、箱の右端からアイテムの個数の右端まで。
	battleRowCountRightInset = 7.0
	// battleListFontSize はコマンド・スキル・アイテムの名前の文字の大きさ。全部そろえる。
	// アイテムのいちばん長い名前(10文字)が箱に入る大きさ。
	battleListFontSize         = 18.0
	battleSubItemFontSize      = battleListFontSize
	battleSubItemCountFontSize = 18.0
	battleSubSkillFontSize     = battleListFontSize

	// スキルのレベルは下の段の右に「Lv3」と置き、その右に▼(選んでいる行で、
	// 強化してあるスキルだけ)。上の段は名前だけにして、名前が箱の幅いっぱいまで
	// 使えるようにする。▼の右端は、アイテムの個数の右端(battleRowCountRightInset)
	// にそろえる。選んでいる行の「Lv3▼」はスマホの指でも押しやすいよう、
	// battleSkillLvTapLocalXから箱の右端まで、行の高さいっぱいで押せる
	// (それより左を押すと決定)。押して離すとLv1から今のレベルまでの一覧が開き、
	// 押して離したレベルになる(skillLevelDropdownRects)。どちらも、指を
	// 動かした(フリック・ドラッグ)ときは反応しない。
	battleSkillLvArrowGap  = 3.0                  // 「Lv3」の右端から▼の左端まで
	battleSkillLvTapLocalX = battleRowBoxW - 80.0 // 「Lv3▼」を押せる範囲の左端(MPにはかからない)
	battleSubLevelFontSize = 18.0                 // 「Lv3」
	battleSkillLvArrowSize = 16.0                 // ▼

	// 開いた一覧の幅。右端は▼の右端にそろえる。指で押しやすいよう広めにとる。
	battleSkillLvDropdownW = 72.0

	// 一覧の1行の高さ。指で押しやすい高さにする。
	battleSkillLvDropdownRowH = 44.0
	// 一覧の「Lv3」の文字の大きさ。
	battleSkillLvDropdownFontSize = 22.0
	// 一覧は「Lv3▼」のすぐ下に開く(画面の下に入らなければすぐ上)。
	battleSkillLvDropdownGap = 12.0 // 「Lv3」の縦の真ん中から一覧の端まで

	battleSubMPFontSize = 16.0

	skillLvDropdownArrow = "▼"

	// battleSkillPanelScale enlarges the skill submenu in the skill-upgrade
	// tutorial's mockup only - see drawSkillSubMenuEnlarged
	// (battle_draw_hud.go). The panel now fills the screen height and its
	// level text is already large, so the mockup draws it at normal size.
	battleSkillPanelScale = 1.0
)

func skillLvText(lv int) string {
	return fmt.Sprintf("Lv%d", lv)
}

// battleSubRowTopPoint はrow行目の名前の左端と、その行の上端。
func battleSubRowTopPoint(windowX, windowY float64, row int) (x, y float64) {
	return windowX + battleSubTextLocalX,
		windowY + battleSubListTopPad + float64(row)*battleSubRowHeight
}

// battleListBoxAt はrow行目の箱(コマンド・スキル・アイテム共通)を描く範囲。
// 右の列は含まない。
func battleListBoxAt(row int) tapRect {
	windowX, windowY, _, _ := battleSubPanelGeometry()
	_, y := battleSubRowTopPoint(windowX, windowY, row)
	return tapRect{x: windowX, y: y, w: battleRowBoxW, h: battleSubRowHeight}
}

// battleListNamePoint は、箱rowに書く名前(コマンド・スキル・アイテム共通)の
// 左端と縦の真ん中。3つの一覧で、名前の大きさと位置を全部そろえる。
func battleListNamePoint(row tapRect) (x, y float64) {
	return row.x + battleSubTextLocalX, row.y + battleSubUpperLineY
}

// battleRowCountRight は、箱の右下に置くアイテムの個数の右端。
func battleRowCountRight(windowX float64) float64 {
	return windowX + battleRowBoxW - battleRowCountRightInset
}

// battleSkillPanelPivot is the point drawSkillSubMenuEnlarged scales the panel
// around: its right edge (windowX+windowW), which sits almost flush against
// the screen's right edge, paired with the command menu's vertical center,
// so a scaled panel only grows left and up/down, never past the screen edge.
func (s *BattleScene) battleSkillPanelPivot() (px, py float64) {
	windowX, _, windowW, _ := s.battleSubPanelOrigin()
	return windowX + windowW, battleSubCmdCenterY
}

// battleSubPanelGeometry はスキル・アイテム・コマンドの枠の位置と大きさ。
// 幅はbattleSubPanelW、高さはbattleSubPanelTopから画面の下まで。
func battleSubPanelGeometry() (windowX, windowY, windowW, windowH float64) {
	windowW = battleSubPanelW
	windowX = battleSubPanelRight - windowW
	windowY = battleSubPanelTop
	windowH = float64(gameHeight) - windowY
	return
}

func (s *BattleScene) battleSubPanelOrigin() (windowX, windowY, windowW, windowH float64) {
	return battleSubPanelGeometry()
}

func (s *BattleScene) battleSubPanelRect() tapRect {
	x, y, w, h := s.battleSubPanelOrigin()
	return tapRect{x: x, y: y, w: w, h: h}
}

func (s *BattleScene) isTapOutsideBattleSubPanel() bool {
	pts := justPressedTouchPoints()
	if len(pts) == 0 {
		return false
	}
	r := s.battleSubPanelRect()
	for _, p := range pts {
		if !r.contains(p) {
			return true
		}
	}
	return false
}

// ---- コマンド・スキル・アイテムの一覧のスクロール(3つとも同じ仕組み) ----

// visibleBattleItemRowCount は、一覧に見せる行の数。画面の下に丸ごと入り、
// battleSubMaxRows行まで(最低1行)。
func visibleBattleItemRowCount(itemCount int, panelTop, panelBottom float64) int {
	visibleRows := max(1, min(battleSubMaxRows, int((panelBottom-panelTop-battleSubListTopPad)/battleSubRowHeight)))
	return min(visibleRows, itemCount)
}

// battleListVisibleRows は、rowCount行の一覧で見せる行の数。
func battleListVisibleRows(rowCount int) int {
	_, top, _, h := battleSubPanelGeometry()
	return visibleBattleItemRowCount(rowCount, top, min(top+h, float64(gameHeight)))
}

// battleListBoxScrolled はrow行目の箱を、スクロールのoffset行ぶん上にずらしたもの。
func battleListBoxScrolled(row int, offset float64) tapRect {
	r := battleListBoxAt(row)
	r.y -= offset * battleSubRowHeight
	return r
}

// battleListViewport は、見えている行の箱の範囲(右の列は含まない)。行を押す・
// ドラッグでスクロールするのはここ。
func battleListViewport(rowCount int) tapRect {
	windowX, windowY, _, _ := battleSubPanelGeometry()
	return tapRect{
		x: windowX,
		y: windowY + battleSubListTopPad,
		w: battleRowBoxW,
		h: float64(battleListVisibleRows(rowCount)) * battleSubRowHeight,
	}
}

// battleListClip は一覧を描く範囲。スクロールで隠れる行を切るだけなので、
// 横は画面全体にする(箱の左に出る手と、右の列のレベルが切れないように)。
func battleListClip(rowCount int) tapRect {
	clip := battleListViewport(rowCount)
	clip.x, clip.w = 0, gameWidth
	return clip
}

// battleListRowAt は、点pにある行。見えている行の箱の上でなければok=false。
func battleListRowAt(rowCount int, offset float64, p touchPoint) (int, bool) {
	viewport := battleListViewport(rowCount)
	if !viewport.contains(p) {
		return -1, false
	}
	row := int(math.Floor((p.y-viewport.y)/battleSubRowHeight + offset))
	if row < 0 || row >= rowCount {
		return -1, false
	}
	return row, true
}

// battleListScrollBar は、スクロールバーの位置。行が全部見えていればok=false。
// バーは枠の右端で、見えている行の上端から下端まで。
func battleListScrollBar(rowCount int, offset float64) (barX, trackY, trackHeight, thumbY, thumbH float64, ok bool) {
	visibleRows := battleListVisibleRows(rowCount)
	if rowCount <= visibleRows || visibleRows <= 0 {
		return 0, 0, 0, 0, 0, false
	}
	windowX, windowY, windowW, _ := battleSubPanelGeometry()
	trackY = windowY + battleSubListTopPad
	trackHeight = float64(visibleRows) * battleSubRowHeight
	barX = windowX + windowW - scrollBarTrackWidth
	thumbH = min(trackHeight, max(24.0, trackHeight*(float64(visibleRows)/float64(rowCount))))
	thumbY = scrollBarThumbY(trackY, trackHeight, thumbH, offset, float64(rowCount-visibleRows))
	return barX, trackY, trackHeight, thumbY, thumbH, true
}

// battleListScrollArea は、rowCount行の一覧をvでスクロールさせるときの操作範囲。
// ホイールは右の列の上でも効く。
func battleListScrollArea(v *scrollView, rowCount int) scrollArea {
	viewport := battleListViewport(rowCount)
	wheel := viewport
	wheel.w = battleSubPanelW
	area := scrollArea{
		maxOffset: float64(rowCount - battleListVisibleRows(rowCount)),
		unitPx:    battleSubRowHeight,
		wheel:     wheel,
		drag:      viewport,
	}
	if barX, trackY, trackHeight, _, thumbH, ok := battleListScrollBar(rowCount, v.offset); ok {
		area.bar = scrollBarHitbox(barX, trackY, scrollBarCursorWidth, trackHeight, itemScrollBarTouchPadX)
		area.thumbH = thumbH
	}
	return area
}

// battleListScrollTo は、一覧を開いたときにrow行目が見える位置まで、
// なめらかに動かさずに一度でスクロールさせる。
func battleListScrollTo(v *scrollView, row, rowCount int) {
	*v = scrollView{}
	v.showRow(row, battleListVisibleRows(rowCount), rowCount)
	v.jumpTo(v.target)
}

// drawBattleList は、見えている行だけをdrawRow(row, 箱)で描き(はみ出す分は
// 切る)、スクロールバーも描く。
func drawBattleList(screen *ebiten.Image, rowCount int, offset float64, drawRow func(dst *ebiten.Image, row int, box tapRect)) {
	clip := battleListClip(rowCount)
	dst := screen.SubImage(image.Rect(int(clip.x), int(clip.y), int(clip.x+clip.w), int(clip.y+clip.h))).(*ebiten.Image)
	first := max(0, int(math.Floor(offset)))
	last := min(first+battleListVisibleRows(rowCount)+1, rowCount)
	for row := first; row < last; row++ {
		drawRow(dst, row, battleListBoxScrolled(row, offset))
	}
	if barX, trackY, trackHeight, thumbY, thumbH, ok := battleListScrollBar(rowCount, offset); ok {
		fillRect(screen, barX, trackY, scrollBarTrackWidth, trackHeight, scrollBarTrackColor)
		fillRect(screen, barX, thumbY, scrollBarCursorWidth, thumbH, scrollBarCursorColor)
	}
}

// ---- アイテム ----

func (s *BattleScene) battleItemListViewport(itemCount int) tapRect {
	return battleListViewport(itemCount)
}

func (s *BattleScene) battleItemListClip(itemCount int) tapRect {
	return battleListClip(itemCount)
}

func (s *BattleScene) hitTestBattleItemPoint(itemCount int, p touchPoint) (int, bool) {
	return battleListRowAt(itemCount, s.itemScroll.offset, p)
}

func (s *BattleScene) battleItemVisibleRange(itemCount int) (start, end int) {
	if itemCount <= 0 {
		return 0, 0
	}
	visibleRows := battleListVisibleRows(itemCount)
	start = max(0, min(s.itemFirstVisible, itemCount-visibleRows))
	return start, start + visibleRows
}

func (s *BattleScene) battleItemScrollBarGeometry(itemCount, firstVisible, _ int) (barX, trackY, trackHeight, thumbY, thumbH float64, ok bool) {
	return battleListScrollBar(itemCount, float64(firstVisible))
}

// ---- スキル ----

// battleSkillRowCount は、スキルの一覧の行の数(覚えているスキルの数)。
func (s *BattleScene) battleSkillRowCount(p int) int {
	n := 0
	for i := range s.game.CharacterSkills(p) {
		if s.game.IsSkillUnlocked(p, i) {
			n++
		}
	}
	return n
}

// skillLevelLayout は、スキルの行の下の段の右に並べる「Lv3」・▼の位置。
type skillLevelLayout struct {
	tap          tapRect // 選んでいる行で「Lv3▼」を押せる範囲(行の高さいっぱい)
	lvRight      float64 // 「Lv3」の右端
	arrowX       float64 // ▼の横の真ん中
	y            float64 // 縦の真ん中(下の段)
	dropdownLeft float64 // 開いた一覧の左端
}

// skillLevelControl はrow行目(スクロールした位置)の「Lv3」・▼。
// 「Lv3」の右端は、▼が無い行も▼がある行と同じ位置にそろえる。
func (s *BattleScene) skillLevelControl(row int) skillLevelLayout {
	box := battleListBoxScrolled(row, s.skillScroll.offset)
	boxRight := box.x + box.w
	arrowW := text.Advance(skillLvDropdownArrow, s.game.FontFace(battleSkillLvArrowSize))
	arrowRight := boxRight - battleRowCountRightInset
	l := skillLevelLayout{
		tap:          tapRect{x: box.x + battleSkillLvTapLocalX, y: box.y, w: boxRight - (box.x + battleSkillLvTapLocalX), h: battleSubRowHeight},
		arrowX:       arrowRight - arrowW/2,
		lvRight:      arrowRight - arrowW - battleSkillLvArrowGap,
		y:            box.y + battleSubLowerLineY,
		dropdownLeft: arrowRight - battleSkillLvDropdownW,
	}
	return l
}

// skillLevelDropdownRects は、row行目の「Lv3▼」から開くLv1〜levelsの一覧の
// 各行。上からLv1・Lv2…。「Lv3▼」のすぐ下に開き、画面の下に入らなければ
// すぐ上に開く。
func (s *BattleScene) skillLevelDropdownRects(row, levels int) []tapRect {
	ctl := s.skillLevelControl(row)
	h := float64(levels) * battleSkillLvDropdownRowH
	top := ctl.y + battleSkillLvDropdownGap
	if top+h > gameHeight-2 {
		top = ctl.y - battleSkillLvDropdownGap - h
	}
	rects := make([]tapRect, levels)
	for i := range rects {
		rects[i] = tapRect{x: ctl.dropdownLeft, y: top + float64(i)*battleSkillLvDropdownRowH, w: battleSkillLvDropdownW, h: battleSkillLvDropdownRowH}
	}
	return rects
}

// skillCurrentLevel は味方pのi番目のスキルの、強化してあるレベル(1以上)。
func (s *BattleScene) skillCurrentLevel(p, i int, skills []SkillDef) int {
	return min(max(s.game.PlayerSkillLv[p][i], 1), len(skills[i].Levels))
}

// setSkillLevelCursor は、選んでいるスキルを使うレベルをlvにする(変わったら音を出す)。
func (s *BattleScene) setSkillLevelCursor(p, lv int) {
	if s.skillLevelCursors[p][s.skillIndex] == lv {
		return
	}
	s.skillLevelCursors[p][s.skillIndex] = lv
	s.playSkillLevelCursorSE(lv)
}

// openSkillLevelDropdown はレベルの一覧を開く。開く前の押し始めは数えない。
func (s *BattleScene) openSkillLevelDropdown() {
	s.skillLvDropdownOpen = true
	s.skillLvDropdownTap.cancel()
	s.game.Audio.PlaySEByKey("cursor")
}

func (s *BattleScene) closeSkillLevelDropdown() {
	s.skillLvDropdownOpen = false
	s.skillLvDropdownTap.cancel()
}

// updateSkillLevelDropdown は、レベルの一覧が開いているときの操作。開いている
// 間はほかの操作を受けないのでtrueを返す。一覧のレベルを押して離すとそのレベルに
// して閉じる。ほかの所を押して離すと、何もせずに閉じる。指を動かした(フリック・
// ドラッグ)ときは何もしない。キーでは上下でレベルを変え、決定・キャンセルで閉じる。
func (s *BattleScene) updateSkillLevelDropdown(p int, skills []SkillDef) bool {
	if !s.skillLvDropdownOpen {
		return false
	}
	i := s.skillIndex
	if i < 0 || i >= len(skills) || s.skillCurrentLevel(p, i, skills) <= 1 {
		s.closeSkillLevelDropdown()
		return false
	}
	curLv := s.skillCurrentLevel(p, i, skills)
	levelIdx := min(max(s.skillLevelCursors[p][i], 1), curLv) - 1
	if moveListIndex(&levelIdx, menuStepY(), curLv) {
		s.setSkillLevelCursor(p, levelIdx+1)
	}
	if dg, ok := pressedDigitKey(); ok {
		if idx, ok := digitToIndex(dg, curLv, true); ok {
			s.setSkillLevelCursor(p, idx+1)
		}
	}
	if isConfirmKeyPressed() {
		s.game.Audio.PlaySEByKey("cursor")
		s.closeSkillLevelDropdown()
		return true
	}
	if isEscapePressed() {
		s.game.Audio.PlaySEByKey("cancel")
		s.closeSkillLevelDropdown()
		return true
	}
	s.skillLvDropdownTap.update(0, 0, gameWidth, gameHeight)
	if !s.skillLvDropdownTap.justTapped {
		return true
	}
	pt := touchPoint{s.skillLvDropdownTap.tapX, s.skillLvDropdownTap.tapY}
	rects := s.skillLevelDropdownRects(s.game.SkillDisplayRow(p, i), curLv)
	for k, r := range rects {
		if r.contains(pt) {
			s.setSkillLevelCursor(p, k+1)
			break
		}
	}
	s.closeSkillLevelDropdown()
	return true
}

// skillLevelColumnTapped は、一覧の上で押して離した点ptが、選んでいる行の
// 「Lv3▼」かどうか。▼は選んでいて強化してある行にだけあり、ほかの行の右側を
// 押したときは、ふつうにその行が選ばれる(falseを返す)。
func (s *BattleScene) skillLevelColumnTapped(p int, skills []SkillDef, pt touchPoint) bool {
	i := s.skillIndex
	if i < 0 || i >= len(skills) || !s.game.IsSkillUnlocked(p, i) || s.skillCurrentLevel(p, i, skills) <= 1 {
		return false
	}
	// スクロールで隠れている所の「Lv3▼」は押せない。
	if !battleListViewport(s.battleSkillRowCount(p)).contains(pt) {
		return false
	}
	return s.skillLevelControl(s.game.SkillDisplayRow(p, i)).tap.contains(pt)
}

const (
	// The "全体" boxes share a fixed size, and both sit at the top-right of the
	// group they target: the box's top edge lines up with the top of the group
	// and its left edge is allTargetGapX right of the group's right edge. The
	// ally box uses the party's fixed layout (not the sliding sprites); the
	// enemy box uses the battle's initial formation (dead enemies included),
	// so neither box moves mid-battle.
	allTargetRowW = 170.0
	allTargetRowH = 36.0
	allTargetGapX = 16.0

	// allTargetLabelFontSize sizes the "全体" label drawn inside the box by
	// drawAllTargetBox (shared by the ally and enemy rows).
	allTargetLabelFontSize = 26.0
)

// textInkCenterY returns the vertical center of str's actually drawn pixels,
// relative to the y passed to text.Draw with the default (top) alignment.
// text.AlignCenter centers the font's whole ascent+descent box instead, which
// leaves glyphs visibly off-center inside a tight box like the "全体" row.
func textInkCenterY(str string, face text.Face) float64 {
	top, bottom, ok := glyphsInkY(text.AppendGlyphs(nil, str, face, nil))
	if !ok {
		m := face.Metrics()
		return (m.HAscent + m.HDescent) / 2
	}
	return (top + bottom) / 2
}

// allTargetBoxTopRight は、右端right・上端topの集まりの右上に置く「全体」の箱。
func allTargetBoxTopRight(right, top float64) tapRect {
	return tapRect{x: right + allTargetGapX, y: top, w: allTargetRowW, h: allTargetRowH}
}

// allTargetRowRect は味方の「全体」の箱。いちばん上の人の右に、その人と同じ高さで
// 置く(敵の箱も、いちばん上の敵のすぐ右に来る)。
func (s *BattleScene) allTargetRowRect() tapRect {
	return allTargetBoxTopRight(partyBaseX+spriteFrameW, partyBaseY)
}

// drawAllTargetBox renders the "全体" selection box at rect r. Both the ally
// (heal) target UI and the enemy (attack) target UI call this same function
// so they always render identically. showKey: 1人と全体をキーで切り替えられる
// とき(PCなら文字の左に→キーを出す)。
func (s *BattleScene) drawAllTargetBox(screen *ebiten.Image, r tapRect, selected, showKey bool) {
	col := uiColorText
	boxFillCol := color.RGBA{45, 45, 55, 200}
	if selected {
		col = uiColorSelect
		boxFillCol = color.RGBA{41, 58, 94, 220}
	}

	fillRect(screen, r.x, r.y, r.w, r.h, boxFillCol)

	face := s.game.FontFace(allTargetLabelFontSize)
	centerY := r.y + r.h/2
	// 中身(→キーと「全体」)は、まとまりで箱の真ん中に置く。箱の幅は、選択中の
	// 手がその左に、箱からはみ出さずに入る幅(TestAllTargetBoxContentsFit)。
	left := drawAllTargetCenteredContents(screen, s.game, r, centerY, allTargetLabelFontSize, col, showKey)

	if selected {
		strokeRectInside(screen, r, 2, col)

		arrowX := left - text.Advance("▶ ", face)
		arrowY := centerY - textInkCenterY("▶", face)
		drawSelectCursor(screen, face, arrowX, arrowY, uiColorSelect)
	}
}

func (s *BattleScene) drawAllTargetRow(screen *ebiten.Image, selected, showKey bool) {
	s.drawAllTargetBox(screen, s.allTargetRowRect(), selected, showKey)
}

func partyPortraitHitOrder() [partySize]int {
	var order [partySize]int
	for i := range partySize {
		order[i] = partySize - 1 - i
	}
	return order
}

// partyPortraitRowSpan scans frame-local row ly of party member i's current
// sprite frame (in sheet pixels, before battleSpriteScale) and returns the
// leftmost/rightmost frame-local X holding a non-transparent pixel. ok is
// false if the row has no visible pixels.
func (s *BattleScene) partyPortraitRowSpan(i, ly int) (minX, maxX int, ok bool) {
	spriteSheet, srcRect, srcOk := s.partySpriteSrcRect(i)
	if !srcOk || ly < 0 || ly >= battleSpriteCellH {
		return 0, 0, false
	}
	minX, maxX = -1, -1
	for x := range battleSpriteCellW {
		_, _, _, a := spriteSheet.At(srcRect.Min.X+x, srcRect.Min.Y+ly).RGBA()
		if a > 0 {
			if minX == -1 {
				minX = x
			}
			maxX = x
		}
	}
	return minX, maxX, minX != -1
}

// partyPortraitPixelHit reports whether tap point p lands within party member
// i's visible silhouette on its currently displayed sprite frame. This is
// used (ahead of the padded bounding-box test) so that overlapping portraits
// in the diagonal party layout resolve to whichever character's visible art
// was actually tapped, not just whichever bounding box happens to be on top.
//
// Rather than requiring the exact tapped pixel to be opaque, it checks
// whether the tap falls between the leftmost and rightmost drawn pixels on
// that row. This keeps clicks working in small internal gaps in the art
// (e.g. the transparent space between a character's legs) while still
// excluding the empty margin outside the actual silhouette.
func (s *BattleScene) partyPortraitPixelHit(i int, p touchPoint) bool {
	originX, originY := s.partySpriteOrigin(i)
	fx := (p.x - originX) / battleSpriteScale
	fy := (p.y - originY) / battleSpriteScale
	if fx < 0 || fy < 0 {
		return false
	}
	lx, ly := int(fx), int(fy)
	if lx >= battleSpriteCellW || ly >= battleSpriteCellH {
		return false
	}
	minX, maxX, ok := s.partyPortraitRowSpan(i, ly)
	if !ok {
		return false
	}
	return lx >= minX && lx <= maxX
}

// hitTestPartyTargets resolves a tap/click against the party portraits. It
// first checks pixel-accurate hits front-to-back (so a rear character's
// visible feet win over a front character's mostly-transparent padding at
// that same point). Touch input then falls back to the padded bounding
// boxes for forgiving taps in the empty margin around a sprite; a mouse
// cursor is precise enough that clicks only register on the drawn art.
func (s *BattleScene) hitTestPartyTargets(allowAll bool) (int, bool) {
	order := partyPortraitHitOrder()
	touches, mouse := justPressedTouchAndMousePoints()

	for _, p := range touches {
		if i, ok := s.hitTestPartyTargetPoint(p, order, true, allowAll); ok {
			return i, true
		}
	}
	for _, p := range mouse {
		if i, ok := s.hitTestPartyTargetPoint(p, order, false, allowAll); ok {
			return i, true
		}
	}
	return -1, false
}

func (s *BattleScene) hitTestPartyTargetPoint(p touchPoint, order [partySize]int, allowPadded, allowAll bool) (int, bool) {
	for _, i := range order {
		if s.partyPortraitPixelHit(i, p) {
			return i, true
		}
	}
	if allowPadded {
		for _, i := range order {
			if s.partyPortraitRect(i).contains(p) {
				return i, true
			}
		}
	}
	if allowAll && s.allTargetRowRect().contains(p) {
		return partySize, true
	}
	return -1, false
}

func (s *BattleScene) partyPortraitRect(i int) tapRect {
	return tapRect{
		x: s.partyScreenX[i] - 8,
		y: s.partyScreenY[i] - 8,
		w: spriteFrameW + 16,
		h: spriteFrameH + 24,
	}
}

func (s *BattleScene) enemyTargetRect(slot int) (tapRect, bool) {
	if slot < 0 || slot >= len(s.enemies) {
		return tapRect{}, false
	}
	e := &s.enemies[slot]
	if e.Image == nil || e.HP <= 0 {
		return tapRect{}, false
	}
	x, y, w, h := s.enemyDrawRect(slot)
	return tapRect{x: x, y: y, w: w, h: h}, true
}

func (s *BattleScene) enemyAllTargetRowRect() tapRect {
	// enemyDrawRect lays slots out by the total enemy count, so every slot
	// (alive or not) keeps its spot for the whole battle.
	right, top := 0.0, math.Inf(1)
	for i := range s.enemies {
		x, y, w, _ := s.enemyDrawRect(i)
		right = max(right, x+w)
		top = min(top, y)
	}
	if math.IsInf(top, 1) {
		top = partyBaseY
	}
	r := allTargetBoxTopRight(right, top)
	// 大きいボスでも、味方にはかからないようにする。
	r.x = min(r.x, partyBaseX-allTargetGapX-r.w)
	return r
}

func (s *BattleScene) drawEnemyAllTargetRow(screen *ebiten.Image, selected, showKey bool) {
	s.drawAllTargetBox(screen, s.enemyAllTargetRowRect(), selected, showKey)
}

func (s *BattleScene) currentSkillTargetType() SkillTarget {
	data, ok := s.pendingSkillData()
	if !ok {
		return TargetSingle
	}
	return data.Target
}

func (s *BattleScene) currentTargetAllowsAll() bool {
	t := s.currentSkillTargetType()
	if t != TargetAll && t != TargetBoth {
		return false
	}
	return len(s.aliveEnemyIndices()) > 1
}

func (s *BattleScene) currentTargetIsForcedAll() bool {
	return s.currentSkillTargetType() == TargetAll
}

func (s *BattleScene) currentAttackIsAllTarget() bool {
	switch s.currentSkillTargetType() {
	case TargetAll:
		return true
	case TargetBoth:
		return s.targetIndex == maxEnemies
	default:
		return false
	}
}

// enemyPortraitRowSpan scans image-local row ly of the enemy in slot and
// returns the leftmost/rightmost image-local X holding a non-transparent
// pixel. ok is false if the row has no visible pixels.
func (s *BattleScene) enemyPortraitRowSpan(slot, ly int) (minX, maxX int, ok bool) {
	if slot < 0 || slot >= len(s.enemies) {
		return 0, 0, false
	}
	e := &s.enemies[slot]
	if e.Image == nil || e.HP <= 0 {
		return 0, 0, false
	}
	b := e.Image.Bounds()
	if ly < 0 || ly >= b.Dy() {
		return 0, 0, false
	}
	minX, maxX = -1, -1
	for x := 0; x < b.Dx(); x++ {
		_, _, _, a := e.Image.At(b.Min.X+x, b.Min.Y+ly).RGBA()
		if a > 0 {
			if minX == -1 {
				minX = x
			}
			maxX = x
		}
	}
	return minX, maxX, minX != -1
}

// enemyPortraitPixelHit mirrors partyPortraitPixelHit for enemies: it reports
// whether tap point p falls within the enemy's visible silhouette on that
// row (leftmost to rightmost drawn pixel), rather than requiring the exact
// tapped pixel to be opaque, so small internal gaps in the art don't create
// unclickable holes.
func (s *BattleScene) enemyPortraitPixelHit(slot int, p touchPoint) bool {
	if slot < 0 || slot >= len(s.enemies) {
		return false
	}
	e := &s.enemies[slot]
	if e.Image == nil || e.HP <= 0 {
		return false
	}
	x, y, w, h := s.enemyDrawRect(slot)
	lx := p.x - x
	ly := p.y - y
	if lx < 0 || ly < 0 || lx >= w || ly >= h {
		return false
	}
	minX, maxX, ok := s.enemyPortraitRowSpan(slot, int(ly))
	if !ok {
		return false
	}
	return int(lx) >= minX && int(lx) <= maxX
}

// hitTestEnemyTarget resolves a tap/click against the enemies, using the same
// two-tier approach as hitTestPartyTargets: pixel-accurate hits first, then
// (for touch only) a forgiving bounding-box fallback. Mouse clicks only
// register on the drawn art.
func (s *BattleScene) hitTestEnemyTarget() (int, bool) {
	alive := s.aliveEnemyIndices()
	forcedAll := s.currentTargetIsForcedAll()
	touches, mouse := justPressedTouchAndMousePoints()

	for _, p := range touches {
		if slot, ok := s.hitTestEnemyTargetPoint(p, alive, forcedAll, true); ok {
			return slot, true
		}
	}
	for _, p := range mouse {
		if slot, ok := s.hitTestEnemyTargetPoint(p, alive, forcedAll, false); ok {
			return slot, true
		}
	}
	return -1, false
}

func (s *BattleScene) hitTestEnemyTargetPoint(p touchPoint, alive []int, forcedAll, allowPadded bool) (int, bool) {
	slotFor := func(i int) int {
		if forcedAll {
			return maxEnemies
		}
		return i
	}

	for _, i := range slices.Backward(alive) {

		if s.enemyPortraitPixelHit(i, p) {
			return slotFor(i), true
		}
	}

	if allowPadded {
		for _, i := range slices.Backward(alive) {

			if r, ok := s.enemyTargetRect(i); ok && r.contains(p) {
				return slotFor(i), true
			}
		}
	}

	if s.currentTargetAllowsAll() && s.enemyAllTargetRowRect().contains(p) {
		return maxEnemies, true
	}

	return -1, false
}
