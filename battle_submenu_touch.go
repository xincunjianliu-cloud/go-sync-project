package main

import (
	"fmt"
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	// コマンドは画面の右下に、3列×2段のマス目で並べる(左にはステータスが
	// 並ぶ)。スマホの右手の親指が届く所に6つ全部が来る。右端は画面の右端の
	// すぐ手前、下の段の下端は画面の下端からbattleSubBottomMarginだけ上。
	battleSubPanelW       = 372.0
	battleSubPanelRight   = gameWidth - 2.0
	battleSubPanelX       = battleSubPanelRight - battleSubPanelW
	battleCommandLines    = 2
	battleSubBottomMargin = 4.0
	battleCommandPanelTop = gameHeight - battleSubBottomMargin - battleCommandLines*battleCommandRowHeight

	// スキル・アイテムは、画面の真ん中に開く大きな別の窓に、2列×3段で並べる
	// (技は1人6つまでなので全部見える。アイテムがそれより多いとスクロールし、
	// スクロールバーは窓の右端の列)。窓は横は画面の真ん中、下の端はコマンドの
	// すぐ上(battleSubWindowGap)。マスは窓の枠からbattleSubWindowPadだけ内側。
	// 窓を開いている間も右下のコマンドは見えていて、押すと切り替わる。
	battleSubWindowW      = 600.0
	battleSubWindowX      = (gameWidth - battleSubWindowW) / 2
	battleSubWindowLines  = 3
	battleSubWindowPad    = 8.0
	battleSubWindowGap    = 4.0
	battleSubWindowBottom = battleCommandPanelTop - battleSubWindowGap
	battleSubWindowTop    = battleSubWindowBottom - battleSubWindowLines*battleSubRowHeight - battleSubWindowPad*2

	// 1マスの高さ(コマンドとスキル・アイテム)。マスの中に、上下左右を
	// battleCellInsetずつあけて箱を描く(押せる範囲はマス全体なので、箱と箱の
	// 間を押しても外れない)。
	battleCommandRowHeight = 70.0
	battleSubRowHeight     = 86.0
	battleCellInset        = 4.0
	// battleSideColumnW は、スキル・アイテムの右にあけるスクロールバーの列の幅。
	battleSideColumnW = 14.0

	// マスの左上を (0, 0) とした配置座標。
	// スキル・アイテムの1マスは2段で、上の段に名前、下の段にMP(名前の下)と
	// アイテムの個数(右)を置く。スキルのLvの切り替えは右の縦の真ん中。
	battleSubTextLocalX   = 14.0 // マスの左端から名前・MPの左端まで
	battleSubUpperLineY   = 24.0 // マスの上端から、上の段の文字の真ん中まで
	battleSubLowerLineY   = 59.0 // マスの上端から、下の段の文字の真ん中まで
	battleSubItemCountGap = 2.0  // 戦闘後の獲得アイテムで、名前と個数の間
	// battleRowCountRightInset は、箱の右端からアイテムの個数の右端まで。
	battleRowCountRightInset = 10.0 // 名前の左の余白(battleSubTextLocalX-battleCellInset)とそろえる
	// battleListFontSize はスキル・アイテムの名前の文字の大きさ。
	// アイテムのいちばん長い名前(10文字)が箱に入る大きさ。
	battleListFontSize         = 24.0
	battleSubItemFontSize      = battleListFontSize
	battleSubItemCountFontSize = 22.0
	battleSubSkillFontSize     = battleListFontSize

	// マスの右には、縦の真ん中に使うレベル「Lv2」を書き、強化してあるスキルは
	// その上に▲(レベルを上げる)、下に▼(下げる)を置く(どのマスにも)。押すと
	// そのスキルのレベルが1つ変わる(選んでいないマスなら、そのスキルも選ぶ。
	// 決定はしない)。いちばん上・下のレベルでは、その向きの三角は暗くして効かない。
	// 「Lv2」の右端はアイテムの個数の右端(battleRowCountRight)にそろえる。
	// スマホの指でも押しやすいよう、押せる範囲は三角より広く、横は数字の左
	// battleSkillLvTapLeftからマスの右端まで、縦はマスの上半分が▲・下半分が▼。
	// 指を動かした(フリック・ドラッグ)ときは反応しない。
	// 強化していないスキルは「Lv1」と書くだけ。
	battleSubLevelFontSize = 20.0 // 「Lv3」
	battleSkillLvHalfW     = 20.0 // 「Lv3」の幅の半分(数字の真ん中から右端まで)
	battleSkillLvArrowDY   = 26.0 // 数字の真ん中から、三角の真ん中まで
	battleSkillLvArrowW    = 20.0 // 三角の底辺
	battleSkillLvArrowH    = 11.0 // 三角の高さ
	battleSkillLvTapLeft   = 38.0 // 数字の真ん中から、押せる範囲の左端まで

	battleSubMPFontSize = 20.0

	// battleSkillPanelScale enlarges the skill submenu in the skill-upgrade
	// tutorial's mockup only - see drawSkillSubMenuEnlarged
	// (battle_draw_hud.go). The level text is already large, so the mockup
	// draws it at normal size.
	battleSkillPanelScale = 1.0
)

func skillLvText(lv int) string {
	return fmt.Sprintf("Lv%d", lv)
}

// battleGrid は、一覧をマス目に並べる形。i番目は左上から右へ、段の終わりで
// 次の段へ並ぶ(i/cols段目のi%cols列目)。スクロールの位置の単位は段。
type battleGrid struct {
	cols     int
	maxLines int     // 見せる段の数(それより多いとスクロールする)
	rowH     float64 // 1段の高さ
	// x, y, w は、マスを並べる範囲の左上と幅(スクロールバーの列も含む)。
	x, y, w float64
	// sideCol は、右にスクロールバーの列をあけるか(スキル・アイテム)。
	sideCol bool
}

var (
	battleCommandGrid = battleGrid{cols: 3, maxLines: battleCommandLines, rowH: battleCommandRowHeight,
		x: battleSubPanelX, y: battleCommandPanelTop, w: battleSubPanelW}
	battleSubGrid = battleGrid{cols: 2, maxLines: battleSubWindowLines, rowH: battleSubRowHeight, sideCol: true,
		x: battleSubWindowX + battleSubWindowPad, y: battleSubWindowTop + battleSubWindowPad, w: battleSubWindowW - battleSubWindowPad*2}
)

// lines はcount個を並べた段の数(最低1段)。
func (g battleGrid) lines(count int) int {
	return max(1, (count+g.cols-1)/g.cols)
}

// visibleLines は見せる段の数。
func (g battleGrid) visibleLines(count int) int {
	return min(g.maxLines, g.lines(count))
}

// scrolls はcount個の一覧がスクロールするか(見える段より多いか)。
func (g battleGrid) scrolls(count int) bool {
	return g.lines(count) > g.maxLines
}

// cellW は1マスの幅。スクロールバーの列は、スクロールする一覧のときだけあける
// (しない一覧は、窓の左右の余白がそろう)。
func (g battleGrid) cellW(count int) float64 {
	w := g.w
	if g.sideCol && g.scrolls(count) {
		w -= battleSideColumnW
	}
	return w / float64(g.cols)
}

// panel はマスを並べる範囲(スクロールバーの列も含む。段の数はいつもmaxLines)。
func (g battleGrid) panel() tapRect {
	return tapRect{x: g.x, y: g.y, w: g.w, h: float64(g.maxLines) * g.rowH}
}

// battleSubWindowRect は、スキル・アイテムの窓の枠。
func battleSubWindowRect() tapRect {
	return tapRect{x: battleSubWindowX, y: battleSubWindowTop, w: battleSubWindowW, h: battleSubWindowBottom - battleSubWindowTop}
}

// viewport は見えているマスの範囲(スクロールバーの列は含まない)。マスを押す・
// ドラッグでスクロールするのはここ。
func (g battleGrid) viewport(count int) tapRect {
	return tapRect{x: g.x, y: g.y, w: g.cellW(count) * float64(g.cols), h: float64(g.visibleLines(count)) * g.rowH}
}

// clip は一覧を描く範囲。スクロールで隠れる段を切るだけなので、横は画面全体にする。
func (g battleGrid) clip(count int) tapRect {
	c := g.viewport(count)
	c.x, c.w = 0, gameWidth
	return c
}

// cellAt はi番目のマスを、スクロールのoffset段ぶん上にずらしたもの。
func (g battleGrid) cellAt(count, i int, offset float64) tapRect {
	vp := g.viewport(count)
	w := g.cellW(count)
	line, col := i/g.cols, i%g.cols
	return tapRect{x: vp.x + float64(col)*w, y: vp.y + (float64(line)-offset)*g.rowH, w: w, h: g.rowH}
}

// indexAt は、点pにあるマスの番号。見えているマスの上でなければok=false。
func (g battleGrid) indexAt(count int, offset float64, p touchPoint) (int, bool) {
	vp := g.viewport(count)
	if !vp.contains(p) {
		return -1, false
	}
	line := int(math.Floor((p.y-vp.y)/g.rowH + offset))
	col := min(int((p.x-vp.x)/g.cellW(count)), g.cols-1)
	i := line*g.cols + col
	if line < 0 || i < 0 || i >= count {
		return -1, false
	}
	return i, true
}

// scrollBar は、スクロールバーの位置。段が全部見えていればok=false。
// バーは枠の右端で、見えている段の上端から下端まで。
func (g battleGrid) scrollBar(count int, offset float64) (barX, trackY, trackHeight, thumbY, thumbH float64, ok bool) {
	lines, visible := g.lines(count), g.visibleLines(count)
	if lines <= visible || !g.sideCol {
		return 0, 0, 0, 0, 0, false
	}
	p, vp := g.panel(), g.viewport(count)
	trackY = vp.y
	trackHeight = vp.h
	barX = p.x + p.w - scrollBarTrackWidth
	thumbH = min(trackHeight, max(24.0, trackHeight*(float64(visible)/float64(lines))))
	thumbY = scrollBarThumbY(trackY, trackHeight, thumbH, offset, float64(lines-visible))
	return barX, trackY, trackHeight, thumbY, thumbH, true
}

// scrollArea は、count個の一覧をvでスクロールさせるときの操作範囲。
// ホイールはスクロールバーの列の上でも効く。
func (g battleGrid) scrollArea(v *scrollView, count int) scrollArea {
	viewport := g.viewport(count)
	wheel := viewport
	wheel.w = g.w
	area := scrollArea{
		maxOffset: float64(g.lines(count) - g.visibleLines(count)),
		unitPx:    g.rowH,
		wheel:     wheel,
		drag:      viewport,
	}
	if barX, trackY, trackHeight, _, thumbH, ok := g.scrollBar(count, v.offset); ok {
		area.bar = scrollBarHitbox(barX, trackY, scrollBarCursorWidth, trackHeight, itemScrollBarTouchPadX)
		area.thumbH = thumbH
	}
	return area
}

// showIndex は、i番目のマスの段が全部見える所までスクロールさせる。
func (g battleGrid) showIndex(v *scrollView, i, count int) {
	v.showRow(i/g.cols, g.visibleLines(count), g.lines(count))
}

// visibleIndex は、i番目のマスがスクロールで隠れたとき、いちばん近い見えている
// 段の同じ列のマスを返す(その段に同じ列が無ければ、その段の最後のマス)。
func (g battleGrid) visibleIndex(v *scrollView, i, count int) int {
	line := v.visibleRow(i/g.cols, g.visibleLines(count), g.lines(count))
	return max(0, min(line*g.cols+i%g.cols, count-1))
}

// scrollTo は、一覧を開いたときにi番目のマスが見える位置まで、
// なめらかに動かさずに一度でスクロールさせる。
func (g battleGrid) scrollTo(v *scrollView, i, count int) {
	*v = scrollView{}
	g.showIndex(v, i, count)
	v.jumpTo(v.target)
}

// move は、上下左右のキーで*iを動かす(端では止まる)。下の段の同じ列に
// マスが無ければ、下の段の最後のマスへ。動いたらtrue。
func (g battleGrid) move(i *int, count int) bool {
	if count <= 0 {
		return false
	}
	cur := max(0, min(*i, count-1))
	next := cur
	if dx := menuStepX(); dx != 0 {
		col := cur%g.cols + dx
		if col >= 0 && col < g.cols && cur+dx < count {
			next = cur + dx
		}
	}
	if dy := menuStepY(); dy != 0 {
		line := cur/g.cols + dy
		if line >= 0 && line < g.lines(count) {
			next = min(line*g.cols+cur%g.cols, count-1)
		}
	}
	if next == *i {
		return false
	}
	*i = next
	return true
}

// draw は、見えているマスだけをdrawCell(i, マス)で描き(はみ出す分は
// 切る)、スクロールバーも描く。
func (g battleGrid) draw(screen *ebiten.Image, count int, offset float64, drawCell func(dst *ebiten.Image, i int, cell tapRect)) {
	clip := g.clip(count)
	dst := clipRows(screen, clip.y, clip.y+clip.h)
	first := max(0, int(math.Floor(offset))) * g.cols
	last := min(first+(g.visibleLines(count)+1)*g.cols, count)
	for i := first; i < last; i++ {
		drawCell(dst, i, g.cellAt(count, i, offset))
	}
	if barX, trackY, trackHeight, thumbY, thumbH, ok := g.scrollBar(count, offset); ok {
		fillRect(screen, barX, trackY, scrollBarTrackWidth, trackHeight, scrollBarTrackColor)
		fillRect(screen, barX, thumbY, scrollBarCursorWidth, thumbH, scrollBarCursorColor)
	}
}

// battleListNamePoint は、マスcellに書く名前(スキル・アイテム共通)の
// 左端と縦の真ん中。
func battleListNamePoint(cell tapRect) (x, y float64) {
	return cell.x + battleSubTextLocalX, cell.y + battleSubUpperLineY
}

// battleRowCountRight は、マスcellの右下に置くアイテムの個数の右端。
func battleRowCountRight(cell tapRect) float64 {
	return cell.x + cell.w - battleCellInset - battleRowCountRightInset
}

// battleSkillPanelPivot is the point drawSkillSubMenuEnlarged scales the panel
// around: its right edge, paired with the panel's vertical center, so a
// scaled panel only grows left and up/down, never past the screen edge.
func (s *BattleScene) battleSkillPanelPivot() (px, py float64) {
	r := battleSubWindowRect()
	return r.x + r.w, r.y + r.h/2
}

// isTapOutsideBattleSubWindow は、スキル・アイテムの窓の外(下のコマンドの
// 枠も除く)を押したか。押したら窓を閉じてコマンドに戻る。
func isTapOutsideBattleSubWindow() bool {
	win, cmd := battleSubWindowRect(), battleCommandGrid.panel()
	for _, p := range justPressedTouchPoints() {
		if !win.contains(p) && !cmd.contains(p) {
			return true
		}
	}
	return false
}

// updateSubWindowCommandTap は、スキル・アイテムの窓を開いている間に、下の
// コマンドを押したときの切り替え。開いている窓のコマンド(openCmd)を押すと
// 窓を閉じ、スキル・アイテムのもう一方を押すとそちらの窓を開く。ほかの
// コマンドを押すと、窓を閉じてそのコマンドを選ぶ(もう一度押すと決定)。
// 切り替えたらtrue。
func (s *BattleScene) updateSubWindowCommandTap(openCmd int) bool {
	cmds := s.battleCommandList()
	for _, p := range justPressedTouchPoints() {
		row, ok := battleCommandGrid.indexAt(len(cmds), 0, p)
		if !ok {
			continue
		}
		cmd := cmds[row]
		s.battlePhase = phasePlayerMenu
		s.commandIndex = cmd
		s.commandTapArmed = true
		s.commandScroll = scrollView{}
		switch {
		case cmd == openCmd:
			s.game.Audio.PlaySEByKey("cancel")
		case cmd == cmdSkill || cmd == cmdItem:
			s.runPlayerCommand()
		default:
			s.game.Audio.PlaySEByKey("cursor")
		}
		return true
	}
	return false
}

// ---- スキル ----

// battleSkillRowCount は、スキルの一覧のマスの数(覚えているスキルの数)。
func (s *BattleScene) battleSkillRowCount(p int) int {
	n := 0
	for i := range s.game.CharacterSkills(p) {
		if s.game.IsSkillUnlocked(p, i) {
			n++
		}
	}
	return n
}

// skillLevelSpinner は、row番目のマス(スクロールした位置)のLvの切り替えの、
// 数字の真ん中(cx, cy)と、▲・▼を押せる範囲。
func (s *BattleScene) skillLevelSpinner(row int) (cx, cy float64, up, down tapRect) {
	cell := battleSubGrid.cellAt(s.battleSkillRowCount(s.waitingActor), row, s.skillScroll.offset)
	cx = battleRowCountRight(cell) - battleSkillLvHalfW
	cy = cell.y + cell.h/2
	left := cx - battleSkillLvTapLeft
	w := cell.x + cell.w - left
	up = tapRect{x: left, y: cell.y, w: w, h: cy - cell.y}
	down = tapRect{x: left, y: cy, w: w, h: cell.y + cell.h - cy}
	return cx, cy, up, down
}

// skillLevelSpinnerBox は、Lvの切り替え(▲・数字・▼)が描かれている範囲。
func (s *BattleScene) skillLevelSpinnerBox(row int) tapRect {
	cx, cy, _, _ := s.skillLevelSpinner(row)
	reach := battleSkillLvArrowDY + battleSkillLvArrowH/2
	return tapRect{x: cx - battleSkillLvHalfW, y: cy - reach, w: battleSkillLvHalfW * 2, h: reach * 2}
}

// drawSkillLevelArrow は、Lvの切り替えの三角を1つ描く(up: ▲、でなければ▼)。
func drawSkillLevelArrow(dst *ebiten.Image, cx, cy float64, up bool, col color.Color) {
	hw, hh := battleSkillLvArrowW/2, battleSkillLvArrowH/2
	tip, base := cy-hh, cy+hh
	if !up {
		tip, base = base, tip
	}
	fillTriPath(dst, col, [][2]float64{{cx, tip}, {cx + hw, base}, {cx - hw, base}})
}

// skillCurrentLevel は味方pのi番目のスキルの、強化してあるレベル(1以上)。
func (s *BattleScene) skillCurrentLevel(p, i int, skills []SkillDef) int {
	return min(max(s.game.PlayerSkillLv[p][i], 1), len(skills[i].Levels))
}

// setSkillLevelCursor は、選んでいるスキルを使うレベルをlvにする(変わったら音を出す)。
func (s *BattleScene) setSkillLevelCursor(p, lv int) bool {
	if s.skillLevelCursors[p][s.skillIndex] == lv {
		return false
	}
	s.skillLevelCursors[p][s.skillIndex] = lv
	s.playSkillLevelCursorSE(lv)
	return true
}

// skillLevelCursor は、味方pのi番目のスキルを使うレベル(1〜強化してあるレベル)。
func (s *BattleScene) skillLevelCursor(p, i int, skills []SkillDef) int {
	return min(max(s.skillLevelCursors[p][i], 1), s.skillCurrentLevel(p, i, skills))
}

// skillLevelTapped は、一覧の上で押して離した点ptが、見えているマスのLvの
// ▲・▼なら、そのスキルの番号と、1つ上げた・下げたレベル(端ではそのまま)。
func (s *BattleScene) skillLevelTapped(p int, skills []SkillDef, pt touchPoint) (idx, lv int, ok bool) {
	count := s.battleSkillRowCount(p)
	if !battleSubGrid.viewport(count).contains(pt) {
		return -1, 0, false
	}
	for row := range count {
		i, ok := s.game.SkillAtDisplayRow(p, row)
		if !ok {
			continue
		}
		curLv := s.skillCurrentLevel(p, i, skills)
		if curLv <= 1 {
			continue
		}
		lv := s.skillLevelCursor(p, i, skills)
		_, _, up, down := s.skillLevelSpinner(row)
		switch {
		case up.contains(pt):
			return i, min(lv+1, curLv), true
		case down.contains(pt):
			return i, max(lv-1, 1), true
		}
	}
	return -1, 0, false
}

const (
	// The "全体" boxes share a fixed size, and both sit at the top-right of the
	// group they target: the box's top edge lines up with the top of the group
	// and its left edge is allTargetGapX right of the group's right edge. The
	// ally box uses the party's fixed layout (not the sliding sprites); the
	// enemy box uses the battle's initial formation (dead enemies included),
	// so neither box moves mid-battle.
	// 選択中の手は箱の左の外、集まりとの間のすき間(allTargetGapX)に出す。
	// 箱は中身(PCの→キーと「全体」)に左右の余白を足しただけの幅。
	allTargetRowW = 100.0
	allTargetRowH = 36.0
	allTargetGapX = 30.0
	// allTargetHandGapX は、手の指先から箱の左端まで。
	allTargetHandGapX = 4.0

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
	// 中身(→キーと「全体」)は、まとまりで箱の真ん中に置く(TestAllTargetBoxContentsFit)。
	drawAllTargetCenteredContents(screen, s.game, r, centerY, allTargetLabelFontSize, col, showKey)

	if selected {
		strokeRectInside(screen, r, 2, col)

		// 手は箱の左の外に、指先を箱の左端に向けて出す。
		arrowY := centerY - textInkCenterY("▶", face)
		drawSelectCursorAligned(screen, face, r.x-allTargetHandGapX, arrowY, uiColorSelect, text.AlignEnd, text.AlignStart)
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
