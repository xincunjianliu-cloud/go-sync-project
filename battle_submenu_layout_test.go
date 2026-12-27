package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// skillTestScene は、味方0の技を全部覚えた戦闘(スキルの一覧が6マス)。
func skillTestScene(t *testing.T) *BattleScene {
	g := gameWithFont(t)
	for i := range g.PlayerLv {
		g.PlayerLv[i] = 99
	}
	return &BattleScene{game: g}
}

// 戦闘のスキル一覧では、上の段に名前、下の段の左にMP、右の縦の真ん中にLvと
// その上下の▲▼が並ぶ。いちばん長い技の名前もMPも▲▼の押せる範囲にかからず、
// ▲▼は指で押せる広さがあって、どの文字も三角もそのマスの箱に収まる。
func TestBattleSkillRowsFit(t *testing.T) {
	s := skillTestScene(t)
	g := s.game
	count := s.battleSkillRowCount(0)
	if count != 6 {
		t.Fatalf("技の数 = %d, want 6", count)
	}
	for i := range count {
		// 下の段より下のマスは、そこまでスクロールした所で確かめる。
		battleSubGrid.scrollTo(&s.skillScroll, i, count)
		cell := battleSubGrid.cellAt(count, i, s.skillScroll.offset)
		box := battleRowBoxRect(cell)
		inner := box.x + box.w - battleRowBoxBorderSel - 2 // 文字が来てよい右端

		cx, cy, up, down := s.skillLevelSpinner(i)
		spin := s.skillLevelSpinnerBox(i)
		innerTop, innerBottom := box.y+battleRowBoxBorderSel, box.y+box.h-battleRowBoxBorderSel

		// 名前は、いちばん長い技でも▲を押せる範囲の手前で終わる(箱の中にも収まる)。
		nameX, nameY := battleListNamePoint(cell)
		nameFace := g.FontFace(battleSubSkillFontSize)
		longest := 0.0
		for p := range partySize {
			for _, sk := range g.CharacterSkills(p) {
				right := nameX + text.Advance(sk.Name, nameFace)
				longest = max(longest, right-cell.x)
				if right > inner || right > up.x-2 {
					t.Errorf("「%s」の右端%.0fが▲の押せる範囲(%.0f)か箱(%.0f)にかかる", sk.Name, right, up.x, inner)
				}
			}
		}
		if i == 0 {
			t.Logf("いちばん長い名前の右端 %.0f、▲▼の押せる範囲の左端 %.0f(マスの左端から)", longest, up.x-cell.x)
		}

		// 下の段の左のMPは、▼を押せる範囲にかからない。
		lowerY := cell.y + battleSubLowerLineY
		mpRight := nameX + text.Advance("MP999", g.FontFace(battleSubMPFontSize))
		if mpRight+4 > down.x {
			t.Errorf("「MP999」(右端%.0f)が▼の押せる範囲(左端%.0f)にかかる", mpRight, down.x)
		}
		if top, bottom := lowerY-battleSubMPFontSize/2, lowerY+battleSubMPFontSize/2; top < box.y || bottom > box.y+box.h {
			t.Errorf("MP(%.0f〜%.0f)が箱(%.0f〜%.0f)から出る", top, bottom, box.y, box.y+box.h)
		}

		// 「Lv3」は数字の場所の幅に収まり、右端は箱の中。▲▼の三角は箱の枠の内側で、
		// 「Lv3」の文字にくっつかない。
		lvW := text.Advance(skillLvText(maxSkillLevel), g.FontFace(battleSubLevelFontSize))
		if lvW > battleSkillLvHalfW*2 || cx+lvW/2 > inner {
			t.Errorf("「%s」(幅%.0f)が数字の場所(幅%.0f)か箱(右端%.0f)からはみ出す", skillLvText(maxSkillLevel), lvW, battleSkillLvHalfW*2, inner)
		}
		if spin.y < innerTop+2 || spin.y+spin.h > innerBottom-2 {
			t.Errorf("▲▼(%.0f〜%.0f)が箱の枠(%.0f〜%.0f)にかかる", spin.y, spin.y+spin.h, innerTop, innerBottom)
		}
		if gap := battleSkillLvArrowDY - battleSkillLvArrowH/2 - battleSubLevelFontSize/2; gap < 3 {
			t.Errorf("▲▼と「Lv」の間が%.0fしかない", gap)
		}

		// ▲は上半分、▼は下半分で、三角を含み、指で押せる広さがあり、マスの中で重ならない。
		if !up.contains(touchPoint{cx, cy - battleSkillLvArrowDY}) || !down.contains(touchPoint{cx, cy + battleSkillLvArrowDY}) {
			t.Errorf("三角を押しても効かない(▲%v ▼%v)", up, down)
		}
		for _, r := range []tapRect{up, down} {
			if r.w < 58 || r.h < 40 {
				t.Errorf("▲▼の押せる範囲%vが狭い", r)
			}
			if r.x+r.w > cell.x+cell.w || r.y < cell.y || r.y+r.h > cell.y+cell.h {
				t.Errorf("▲▼の押せる範囲%vがマス%vから出る", r, cell)
			}
		}
		if up.y+up.h > down.y {
			t.Errorf("▲%vと▼%vの押せる範囲が重なる", up, down)
		}
		if top := nameY - battleSubSkillFontSize/2; top < box.y {
			t.Errorf("名前の上端%.0fが箱(%.0f)から出る", top, box.y)
		}
		if cell.y < 0 || cell.y+cell.h > gameHeight || cell.x+cell.w > gameWidth {
			t.Errorf("%d番目のマス%vが画面の外に出る", i, cell)
		}
	}
}

// スキル・アイテムの窓は2列×3段で、技6つは全部見える。それより多いとスクロールする。
func TestBattleSubListShowsSixCells(t *testing.T) {
	if got := battleSubGrid.visibleLines(6); got != 3 || battleSubGrid.lines(6) != 3 {
		t.Errorf("6個の一覧の見える段 = %d, want 3", got)
	}
	if _, _, _, _, _, ok := battleSubGrid.scrollBar(6, 0); ok {
		t.Error("6個の一覧にスクロールバーが出る")
	}
	if _, _, _, _, _, ok := battleSubGrid.scrollBar(7, 0); !ok {
		t.Error("7個の一覧にスクロールバーが出ない")
	}

	// スクロールした一覧で、見えている左上のマスを押すと、そのマスが選ばれる。
	var v scrollView
	battleSubGrid.scrollTo(&v, 11, 12)
	if v.offset != 3 {
		t.Fatalf("12番目を見せたときのスクロール = %v段, want 3", v.offset)
	}
	vp := battleSubGrid.viewport(12)
	if i, ok := battleSubGrid.indexAt(12, v.offset, touchPoint{vp.x + 10, vp.y + 10}); !ok || i != 6 {
		t.Errorf("見えている左上を押したマス = %d(%v), want 6", i, ok)
	}
	// スクロールでカーソルが隠れたら、見えている段の同じ列へ。
	if got := battleSubGrid.visibleIndex(&v, 1, 12); got != 7 {
		t.Errorf("隠れた1番目から移ったマス = %d, want 7", got)
	}
}

// 選んでいるスキルの▲・▼を押すと、レベルが1つ変わる。いちばん上・下ではそれ以上
// 変わらない。選んでいないスキルと、強化していないスキルには▲▼が無い。
func TestBattleSkillLevelSpinnerTap(t *testing.T) {
	s := skillTestScene(t)
	g := s.game
	skills := g.CharacterSkills(0)
	count := s.battleSkillRowCount(0)
	i3, _ := g.SkillAtDisplayRow(0, 3)
	g.PlayerSkillLv[0][i3] = maxSkillLevel
	s.skillIndex = i3
	_, _, up, down := s.skillLevelSpinner(3)
	mid := func(r tapRect) touchPoint { return touchPoint{r.x + r.w/2, r.y + r.h/2} }
	for _, c := range []struct {
		name   string
		cur    int
		pt     touchPoint
		wantLv int
	}{
		{"Lv1で▲", 1, mid(up), 2},
		{"Lv2で▲", 2, mid(up), 3},
		{"Lv2で▼", 2, mid(down), 1},
		{"いちばん上で▲", maxSkillLevel, mid(up), maxSkillLevel},
		{"Lv1で▼", 1, mid(down), 1},
	} {
		s.skillLevelCursors[0][i3] = c.cur
		if lv, ok := s.skillLevelTapped(0, skills, c.pt); !ok || lv != c.wantLv {
			t.Errorf("%s = Lv%d(%v), want Lv%d", c.name, lv, ok, c.wantLv)
		}
	}

	// 選んでいないときに同じ所を押しても、▲▼ではない(マスを押して選ぶだけ)。
	s.skillIndex, _ = g.SkillAtDisplayRow(0, 0)
	for _, pt := range []touchPoint{mid(up), mid(down)} {
		if _, ok := s.skillLevelTapped(0, skills, pt); ok {
			t.Error("選んでいないスキルに▲▼がある")
		}
		if row, ok := battleSubGrid.indexAt(count, 0, pt); !ok || row != 3 {
			t.Errorf("選んでいないマスを押したマス = %d(%v), want 3", row, ok)
		}
	}

	// 強化していないマスの同じ所は、▲▼ではない(ふつうにマスを押したことになる)。
	i4, _ := g.SkillAtDisplayRow(0, 4)
	g.PlayerSkillLv[0][i4] = 1
	s.skillIndex = i4
	_, _, up, _ = s.skillLevelSpinner(4)
	pt := mid(up)
	if _, ok := s.skillLevelTapped(0, skills, pt); ok {
		t.Error("強化していないスキルに▲▼がある")
	}
	if row, ok := battleSubGrid.indexAt(count, 0, pt); !ok || row != 4 {
		t.Errorf("強化していないマスを押したマス = %d(%v), want 4", row, ok)
	}
}

// コマンドの名前の左の数字キーは、名前より小さい(キーの印は添え物)。
func TestBattleCommandKeyHintSize(t *testing.T) {
	if battleCommandKeyFontSize >= battleCommandFontSize {
		t.Errorf("数字キーの大きさ%v、コマンド名%v", battleCommandKeyFontSize, battleCommandFontSize)
	}
}

// スクロールバーは窓の右端の列に出て、右の列のマスの個数や箱にくっつかない。
// スクロールしない一覧は、その列をあけない(窓の左右の余白がそろう)。
func TestBattleSubScrollBarInSideColumn(t *testing.T) {
	const count = 20
	barX, _, _, _, _, ok := battleSubGrid.scrollBar(count, 0)
	if !ok {
		t.Fatal("スクロールバーが出ない")
	}
	if countRight := battleRowCountRight(battleSubGrid.cellAt(count, 1, 0)); barX-countRight < 16 {
		t.Errorf("個数の右端%.0fとスクロールバー%.0fの間が狭い", countRight, barX)
	}
	win := battleSubWindowRect()
	vp := battleSubGrid.viewport(6)
	if left, right := vp.x-win.x, win.x+win.w-(vp.x+vp.w); left != right {
		t.Errorf("スクロールしない一覧の窓の余白が左%.0f・右%.0fでそろわない", left, right)
	}
	if box := battleRowBoxRect(battleSubGrid.cellAt(count, 1, 0)); barX-(box.x+box.w) < 8 {
		t.Errorf("箱の右端%.0fとスクロールバー%.0fの間が狭い", box.x+box.w, barX)
	}
	panel := battleSubWindowRect()
	if barX+scrollBarTrackWidth > panel.x+panel.w {
		t.Errorf("スクロールバー%.0fが枠の右端%.0fからはみ出す", barX+scrollBarTrackWidth, panel.x+panel.w)
	}
	if panel.x+panel.w > gameWidth {
		t.Errorf("枠の右端%.0fが画面から出る", panel.x+panel.w)
	}
}

// スキル・アイテムの窓は、横は画面の真ん中で、コマンドのすぐ上に開く
// (コマンドに重ならず、上の行動順の並びにもかからない)。見えるマスは窓の中。
func TestBattleSubWindowAboveCommands(t *testing.T) {
	win, cmd := battleSubWindowRect(), battleCommandGrid.panel()
	if mid := win.x + win.w/2; mid != gameWidth/2 {
		t.Errorf("窓%vの横の真ん中%.0fが画面の真ん中にない", win, mid)
	}
	if win.w <= cmd.w {
		t.Errorf("窓%vがコマンド%vより大きくない", win, cmd)
	}
	if win.y+win.h > cmd.y {
		t.Errorf("窓%vがコマンド%vに重なる", win, cmd)
	}
	if win.y < trackY+iconSize {
		t.Errorf("窓の上端%.0fが行動順の並び(%.0fまで)にかかる", win.y, trackY+iconSize)
	}
	if cmd.y+cmd.h > gameHeight || win.x+win.w > gameWidth {
		t.Errorf("コマンド%vか窓%vが画面から出る", cmd, win)
	}
	for _, count := range []int{1, 6, 20} {
		vp := battleSubGrid.viewport(count)
		if vp.x < win.x || vp.y < win.y || vp.x+vp.w > win.x+win.w || vp.y+vp.h > win.y+win.h {
			t.Errorf("%d個の一覧%vが窓%vから出る", count, vp, win)
		}
	}
}

// 戦闘のステータス4人は、右下の枠より左に収まる。説明の文も枠にかからない。
func TestBattleStatusLeftOfPanel(t *testing.T) {
	g := gameWithFont(t)
	x, _ := partyNamePosition(partySize - 1)
	if right := x + battleStatusBlockW; right > battleSubPanelX-8 {
		t.Errorf("4人目のステータスの右端%.0fが枠(%v)に近すぎる", right, battleSubPanelX)
	}
	w := text.Advance("9999", g.FontFace(battleStatusValueFontSizeLarge)) + text.Advance(" / 9999", g.FontFace(battleStatusValueFontSizeSmall))
	if right := statusValueOffsetX + w + 1; right > battleStatusBlockW {
		t.Errorf("4桁のHPの右端%.0fがバー(%v)からはみ出す", right, battleStatusBlockW)
	}
	// 名前の横の強化・弱体のアイコンは、5つ全部並んでも隣の人の名前にかからない。
	iconW := 24.0 * statIconH / 25.0
	if right := statIconOffsetX + float64(len(statIconOrder))*(iconW+statIconGapX); right > battleStatusBlockW+battleStatusBlockGap {
		t.Errorf("アイコン5つの右端%.0fが隣の名前(%v)にかかる", right, battleStatusBlockW+battleStatusBlockGap)
	}
	// アイコンは自分の名前(縁取り1px込み)にもかからない。
	for _, n := range PlayerNames {
		if w := text.Advance(n, g.FontFace(battlePartyNameFontSize)); partyNameOffsetX+w > statIconOffsetX {
			t.Errorf("名前「%s」の右端%.0fがアイコン(%v)にかかる", n, partyNameOffsetX+w, statIconOffsetX)
		}
	}

	face := g.FontFace(descFontSize)
	var descs []string
	descs = append(descs, commandDescriptions[:]...)
	descs = append(descs, itemButtonDescription, rewindDescription, waitAttack.Description)
	for _, set := range [][]SkillDef{Player1Skills, Player2Skills, Player3Skills, Player4Skills} {
		for _, sk := range set {
			for _, l := range sk.Levels {
				descs = append(descs, l.Description)
			}
		}
	}
	for _, it := range ItemDatabase {
		descs = append(descs, it.Description)
	}
	for _, d := range descs {
		if right := descX + text.Advance(d, face); right > battleSubPanelX-4 {
			t.Errorf("説明「%s」の右端%.0fが右下の枠(%v)にかかる", d, right, battleSubPanelX)
		}
	}
}

// 味方のいちばん下の人の足元は、コマンドの枠にかからない。
func TestPartySpritesAboveCommandPanel(t *testing.T) {
	feet := partyBaseY + float64(partySize-1)*partyStepY + spriteFrameH
	if top := battleRowBoxRect(battleCommandGrid.cellAt(6, 0, 0)).y; feet > top {
		t.Errorf("いちばん下の味方の足元%.0fがコマンドの箱(上端%.0f)にかかる", feet, top)
	}
}

// 左下の説明の文(下端を画面の下にそろえてある)は、すぐ上のMPのバーにかからない。
func TestBattleDescriptionBelowStatus(t *testing.T) {
	g := gameWithFont(t)
	glyphs := text.AppendGlyphs(nil, "敵に物理ダメージを与えます", g.FontFace(descFontSize), &text.LayoutOptions{SecondaryAlign: text.AlignEnd})
	top := float64(descBottomY)
	for _, gl := range glyphs {
		if gl.Image != nil {
			top = min(top, descBottomY+gl.Y)
		}
	}
	top-- // 縁取り
	barBottom := partyNameBaseY + battleStatusMPBarY + battleStatusBarH
	t.Logf("MPバーの下端%.0f 説明の文の上端%.0f", barBottom, top)
	if top-barBottom < 4 {
		t.Errorf("説明の文の上端%.0fがMPのバーの下端%.0fに近すぎる", top, barBottom)
	}
}
