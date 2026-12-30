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
	battleSubTextLocalX = 14.0 // マスの左端から名前・MPの左端まで
	battleSubUpperLineY = 24.0 // マスの上端から、上の段の文字の真ん中まで
	battleSubLowerLineY = 59.0 // マスの上端から、下の段の文字の真ん中まで
	// battleRowCountRightInset は、箱の右端からアイテムの個数の右端まで。
	battleRowCountRightInset = 10.0 // 名前の左の余白(battleSubTextLocalX-battleCellInset)とそろえる
	// battleListFontSize はスキル・アイテムの名前の文字の大きさ。
	// アイテムのいちばん長い名前(10文字)が箱に入る大きさ。
	battleListFontSize         = 24.0
	battleSubItemCountFontSize = 22.0

	// マスの右には、縦の真ん中に使うレベル「Lv2」を書き、選んでいるスキルが強化
	// してあれば、その上に▲(レベルを上げる)、下に▼(下げる)を置く。押すとレベルが
	// 1つ変わる(決定はしない)。選んでいないスキルには▲▼を出さず、同じ所を押しても
	// 選ぶだけ。いちばん上・下のレベルでは、その向きの三角は暗くして効かない。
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

// scrollBar は、枠の右端に置くスクロールバー。段が全部見えていれば空。
func (g battleGrid) scrollBar(count int) scrollBar {
	if !g.sideCol || !g.scrolls(count) {
		return scrollBar{}
	}
	vp := g.viewport(count)
	return newScrollBar(g.x+g.w-scrollBarW, vp.y, vp.h, float64(g.maxLines)/float64(g.lines(count)))
}

// maxScroll は、一番下まで動かしたときのスクロールの位置。
func (g battleGrid) maxScroll(count int) float64 {
	return float64(g.lines(count) - g.visibleLines(count))
}

// scrollArea は、count個の一覧をスクロールさせるときの操作範囲。
// ホイールはスクロールバーの列の上でも効く。
func (g battleGrid) scrollArea(count int) scrollArea {
	viewport := g.viewport(count)
	wheel := viewport
	wheel.w = g.w
	return scrollArea{
		maxOffset: g.maxScroll(count),
		unitPx:    g.rowH,
		wheel:     wheel,
		drag:      viewport,
		bar:       g.scrollBar(count),
	}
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
	g.scrollBar(count).draw(screen, offset, g.maxScroll(count), 1)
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
	return s.game.SkillDisplayRow(p, len(s.game.CharacterSkills(p)))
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

// setSkillLevelCursor は、選んでいるスキルを使うレベルをlvにする(変わったら音を出す)。
func (s *BattleScene) setSkillLevelCursor(p, lv int) {
	if max(s.skillLevelCursors[p][s.skillIndex], 1) == lv {
		return
	}
	s.skillLevelCursors[p][s.skillIndex] = lv
	s.playSkillLevelCursorSE(lv)
}

// skillLevelCursor は、味方pのi番目のスキルを使うレベル(1〜強化してあるレベル)。
func (s *BattleScene) skillLevelCursor(p, i int) int {
	return min(max(s.skillLevelCursors[p][i], 1), s.game.skillLevel(p, i))
}

// selectedSkillData は、一覧で選んでいるスキルの、使うレベルのデータ。
func (s *BattleScene) selectedSkillData() SkillLevelData {
	p := s.waitingActor
	return s.game.CharacterSkills(p)[s.skillIndex].Levels[s.skillLevelCursor(p, s.skillIndex)-1]
}

// skillLevelTapped は、一覧の上で押して離した点ptが、選んでいるスキルのLvの
// ▲・▼なら、1つ上げた・下げたレベル(端ではそのまま)。選んでいないスキルには
// ▲・▼が無いので、同じ所を押してもふつうにマスを押したことになる。
func (s *BattleScene) skillLevelTapped(p int, pt touchPoint) (lv int, ok bool) {
	if !battleSubGrid.viewport(s.battleSkillRowCount(p)).contains(pt) {
		return 0, false
	}
	curLv := s.game.skillLevel(p, s.skillIndex)
	if curLv <= 1 {
		return 0, false
	}
	lv = s.skillLevelCursor(p, s.skillIndex)
	_, _, up, down := s.skillLevelSpinner(s.game.SkillDisplayRow(p, s.skillIndex))
	switch {
	case up.contains(pt):
		return min(lv+1, curLv), true
	case down.contains(pt):
		return max(lv-1, 1), true
	}
	return 0, false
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
	drawUIBox(screen, r, selected)

	face := s.game.FontFace(allTargetLabelFontSize)
	centerY := r.y + r.h/2
	// 中身(→キーと「全体」)は、まとまりで箱の真ん中に置く(TestAllTargetBoxContentsFit)。
	drawAllTargetCenteredContents(screen, s.game, r, centerY, allTargetLabelFontSize, keyHintColor(selected, true), showKey)

	if selected {
		// 手は箱の左の外に、指先を箱の左端に向けて出す。
		arrowY := centerY - textInkCenterY("▶", face)
		drawSelectCursorAligned(screen, face, r.x-allTargetHandGapX, arrowY, uiColorSelect, text.AlignEnd, text.AlignStart)
	}
}

func (s *BattleScene) drawAllTargetRow(screen *ebiten.Image, selected, showKey bool) {
	s.drawAllTargetBox(screen, s.allTargetRowRect(), selected, showKey)
}

// silhouetteHit reports whether tap point p lands within the visible
// silhouette of the part src of img, drawn at scale with its top-left corner
// at (x, y).
//
// Rather than requiring the exact tapped pixel to be opaque, it checks
// whether the tap falls between the leftmost and rightmost drawn pixels on
// that row. This keeps clicks working in small internal gaps in the art
// (e.g. the transparent space between a character's legs) while still
// excluding the empty margin outside the actual silhouette.
func silhouetteHit(img *ebiten.Image, src image.Rectangle, x, y, scale float64, p touchPoint) bool {
	pt := image.Pt(int(math.Floor((p.x-x)/scale)), int(math.Floor((p.y-y)/scale))).Add(src.Min)
	if !pt.In(src) {
		return false
	}
	inked := func(fromX, toX int) bool {
		for px := fromX; px < toX; px++ {
			if _, _, _, a := img.At(px, pt.Y).RGBA(); a > 0 {
				return true
			}
		}
		return false
	}
	return inked(src.Min.X, pt.X+1) && inked(pt.X, src.Max.X)
}

// partyPortraitPixelHit reports whether tap point p lands on party member i's
// currently displayed sprite frame (see silhouetteHit). This is used (ahead of
// the padded bounding-box test) so that overlapping portraits in the diagonal
// party layout resolve to whichever character's visible art was actually
// tapped, not just whichever bounding box happens to be on top.
func (s *BattleScene) partyPortraitPixelHit(i int, p touchPoint) bool {
	spriteSheet, srcRect, ok := s.partySpriteSrcRect(i)
	if !ok {
		return false
	}
	x, y := s.partySpriteOrigin(i)
	return silhouetteHit(spriteSheet, srcRect, x, y, battleSpriteScale, p)
}

// hitTestPartyTargets resolves a tap/click against the party portraits. It
// first checks pixel-accurate hits front-to-back (so a rear character's
// visible feet win over a front character's mostly-transparent padding at
// that same point). Touch input then falls back to the padded bounding
// boxes for forgiving taps in the empty margin around a sprite; a mouse
// cursor is precise enough that clicks only register on the drawn art.
func (s *BattleScene) hitTestPartyTargets(allowAll bool) (int, bool) {
	touches, mouse := justPressedTouchAndMousePoints()

	for _, p := range touches {
		if i, ok := s.hitTestPartyTargetPoint(p, true, allowAll); ok {
			return i, true
		}
	}
	for _, p := range mouse {
		if i, ok := s.hitTestPartyTargetPoint(p, false, allowAll); ok {
			return i, true
		}
	}
	return -1, false
}

func (s *BattleScene) hitTestPartyTargetPoint(p touchPoint, allowPadded, allowAll bool) (int, bool) {
	for i := partySize - 1; i >= 0; i-- {
		if s.partyPortraitPixelHit(i, p) {
			return i, true
		}
	}
	if allowPadded {
		for i := partySize - 1; i >= 0; i-- {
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

func (s *BattleScene) enemyAllTargetRowRect() tapRect {
	// enemyDrawRect lays slots out by the total enemy count, so every slot
	// (alive or not) keeps its spot for the whole battle.
	right, top := 0.0, math.Inf(1)
	for i := range s.enemies {
		x, y, w, _ := s.enemyDrawRect(i)
		right = max(right, x+w)
		top = min(top, y)
	}
	r := allTargetBoxTopRight(right, top)
	// 大きいボスでも、味方にはかからないようにする。
	r.x = min(r.x, partyBaseX-allTargetGapX-r.w)
	return r
}

func (s *BattleScene) currentSkillTargetType() SkillTarget {
	if s.pendingSynergy {
		return waitAttack.Target
	}
	if data, ok := s.pendingSkillData(); ok {
		return data.Target
	}
	return TargetSingle
}

func (s *BattleScene) currentTargetAllowsAll() bool {
	t := s.currentSkillTargetType()
	return (t == TargetAll || t == TargetBoth) && len(s.aliveEnemyIndices()) > 1
}

func (s *BattleScene) currentTargetIsForcedAll() bool {
	return s.currentSkillTargetType() == TargetAll
}

func (s *BattleScene) currentAttackIsAllTarget() bool {
	t := s.currentSkillTargetType()
	return t == TargetAll || t == TargetBoth && s.targetIndex == maxEnemies
}

// enemyPortraitPixelHit mirrors partyPortraitPixelHit for enemies.
func (s *BattleScene) enemyPortraitPixelHit(slot int, p touchPoint) bool {
	img := s.enemies[slot].Image
	if img == nil {
		return false
	}
	x, y, _, _ := s.enemyDrawRect(slot)
	return silhouetteHit(img, img.Bounds(), x, y, float64(s.enemyImageScale()), p)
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
			if x, y, w, h := s.enemyDrawRect(i); s.enemies[i].Image != nil && (tapRect{x, y, w, h}).contains(p) {
				return slotFor(i), true
			}
		}
	}

	if s.currentTargetAllowsAll() && s.enemyAllTargetRowRect().contains(p) {
		return maxEnemies, true
	}

	return -1, false
}
