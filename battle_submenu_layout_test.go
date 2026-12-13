package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func TestBattleSubRowTopPoint(t *testing.T) {
	x, y := battleSubRowTopPoint(800, 400, 2)
	if x != 800+battleSubTextLocalX {
		t.Fatalf("text x = %v, want %v", x, 800+battleSubTextLocalX)
	}
	if want := 400 + battleSubListTopPad + 2*battleSubRowHeight; y != want {
		t.Fatalf("row top y = %v, want %v", y, want)
	}
}

// 戦闘のスキル一覧では、上の段に名前、下の段の左にMP、右に「Lv3」と▼が並ぶ。
// いちばん長い技の名前は上の段の箱の中に収まり、MPは「Lv3▼」に重ならず、
// 選んでいる行の「Lv3▼」は行の右側の高さいっぱいで押せて、どの文字もその行に収まる。
func TestBattleSkillRowsFit(t *testing.T) {
	g := gameWithFont(t)
	s := &BattleScene{game: g}
	row := battleListBoxAt(0)
	box := battleRowBoxRect(row)
	inner := box.x + box.w - battleRowBoxBorderSel - 2 // 文字が来てよい右端

	// 名前は、いちばん長い技でも箱の中に収まる。
	nameX, nameY := battleListNamePoint(row)
	nameFace := g.FontFace(battleSubSkillFontSize)
	for p := range partySize {
		for _, sk := range g.CharacterSkills(p) {
			if right := nameX + text.Advance(sk.Name, nameFace); right > inner {
				t.Errorf("「%s」の右端%.0fが箱(%.0f)からはみ出す", sk.Name, right, inner)
			}
		}
	}

	// 下の段。MP・「Lv3」・▼が左から重ならずに並び、箱の中に収まる。
	ctl := s.skillLevelControl(0)
	mpRight := nameX + text.Advance("MP999", g.FontFace(battleSubMPFontSize))
	lvLeft := ctl.lvRight - text.Advance(skillLvText(maxSkillLevel), g.FontFace(battleSubLevelFontSize))
	arrowHalf := text.Advance(skillLvDropdownArrow, g.FontFace(battleSkillLvArrowSize)) / 2
	if lvLeft < mpRight+4 {
		t.Errorf("「Lv」(左端%.0f)が「MP999」(右端%.0f)に重なる", lvLeft, mpRight)
	}
	if ctl.arrowX-arrowHalf < ctl.lvRight+2 {
		t.Errorf("▼(左端%.0f)が「Lv」(右端%.0f)に重なる", ctl.arrowX-arrowHalf, ctl.lvRight)
	}
	if right := ctl.arrowX + arrowHalf; right > inner {
		t.Errorf("▼の右端%.0fが箱(%.0f)からはみ出す", right, inner)
	}
	for _, size := range []float64{battleSubLevelFontSize, battleSkillLvArrowSize, battleSubMPFontSize} {
		if top, bottom := ctl.y-size/2, ctl.y+size/2; top < row.y || bottom > row.y+row.h {
			t.Errorf("下の段(%.0f〜%.0f)が行(%.0f〜%.0f)から出る", top, bottom, row.y, row.y+row.h)
		}
	}

	// 名前の段と下の段が重ならない。
	if nameY+battleSubSkillFontSize/2 > ctl.y-battleSubLevelFontSize/2 {
		t.Error("名前の段が、下の段に重なる")
	}
	if top := nameY - battleSubSkillFontSize/2; top < row.y {
		t.Errorf("名前の上端%.0fが行(%.0f)から出る", top, row.y)
	}

	// 「Lv3▼」は、スマホの指でも押せるよう行の高さいっぱいで幅も広い。箱の中に
	// 収まり、MPより右にある(MPのあたりを押すと決定になるよう、左に決定の場所を残す)。
	if !ctl.tap.contains(touchPoint{ctl.arrowX, ctl.y}) || !ctl.tap.contains(touchPoint{lvLeft + 1, ctl.y}) || !ctl.tap.contains(touchPoint{ctl.arrowX, nameY}) {
		t.Error("「Lv3▼」やその少し上を押しても開かない")
	}
	if ctl.tap.y != row.y || ctl.tap.h != row.h || ctl.tap.w < 48 {
		t.Errorf("「Lv3▼」の押せる範囲%vが行の高さいっぱいでないか、狭い", ctl.tap)
	}
	if ctl.tap.x+ctl.tap.w > box.x+box.w {
		t.Error("「Lv3▼」の押せる範囲が箱からはみ出す")
	}
	if ctl.tap.x < mpRight+4 {
		t.Errorf("「Lv3▼」の押せる範囲の左端%.0fが、MPの右端%.0fにかかる", ctl.tap.x, mpRight)
	}

	if last := battleListBoxAt(battleSubMaxRows - 1); last.y+last.h > gameHeight {
		t.Errorf("見えるいちばん下の行の下端%.0fが画面の外に出る", last.y+last.h)
	}
}

// 「Lv3▼」から開くレベルの一覧は、どの行から開いても画面の中に収まり、
// 「Lv3▼」に重ならず、「Lv3」が入る大きさがある。
func TestBattleSkillLevelDropdownFits(t *testing.T) {
	g := gameWithFont(t)
	s := &BattleScene{game: g}
	lvW := text.Advance(skillLvText(maxSkillLevel), g.FontFace(battleSkillLvDropdownFontSize))
	for row := range battleSubMaxRows {
		ctl := s.skillLevelControl(row)
		rects := s.skillLevelDropdownRects(row, maxSkillLevel)
		first, last := rects[0], rects[len(rects)-1]
		if first.y < 0 || last.y+last.h > gameHeight || first.x < 0 || first.x+first.w > gameWidth {
			t.Errorf("%d行目の一覧(%.0f〜%.0f)が画面から出る", row, first.y, last.y+last.h)
		}
		if first.y < ctl.y+battleSubLevelFontSize/2 && last.y+last.h > ctl.y-battleSubLevelFontSize/2 {
			t.Errorf("%d行目の一覧が「Lv3▼」に重なる", row)
		}
		if first.w < lvW+16 || first.h < 40 {
			t.Errorf("一覧の1行%.0fx%.0fが小さい", first.w, first.h)
		}
	}
}

// コマンドの名前の左の数字キーは、スキル名と同じ大きさ。数字キーの分だけ右に
// ずらした名前は、どのコマンドも箱に収まる(TestBattleCommandRowsFitでも確かめる)。
func TestBattleCommandKeyHintFits(t *testing.T) {
	g := gameWithFont(t)
	if battleCommandKeyFontSize != battleSubSkillFontSize {
		t.Errorf("数字キーの大きさ%v、スキル名%v", battleCommandKeyFontSize, battleSubSkillFontSize)
	}
	row := battleListBoxAt(0)
	nameX, _ := battleListNamePoint(row)
	keyW, _ := keyCapSize(g, "9", battleCommandKeyFontSize)
	nameX += keyW + battleCommandKeyGapX
	for _, label := range []string{"たたかう", "スキル", "アイテム", "たいき", "巻き戻し", "にげる"} {
		if right := nameX + text.Advance(label, g.FontFace(battleCommandFontSize)); right > row.x+battleRowBoxW-battleRowCountRightInset {
			t.Errorf("「%s」の右端%.0fが箱からはみ出す", label, right)
		}
	}
}

// 箱の右端の「Lv3▼」とスクロールバーは、くっつかずに間があく。
func TestBattleSkillLevelAwayFromScrollBar(t *testing.T) {
	g := gameWithFont(t)
	s := &BattleScene{game: g}
	barX, _, _, _, _, ok := battleListScrollBar(battleSubMaxRows+2, 0)
	if !ok {
		t.Fatal("スクロールバーが出ない")
	}
	ctl := s.skillLevelControl(0)
	arrowRight := ctl.arrowX + text.Advance(skillLvDropdownArrow, g.FontFace(battleSkillLvArrowSize))/2
	if gap := barX - arrowRight; gap < 16 {
		t.Errorf("▼の右端%.0fとスクロールバー%.0fの間%.0fが狭い", arrowRight, barX, gap)
	}
	if box := battleListBoxAt(0); barX-(box.x+box.w) < 10 {
		t.Errorf("箱の右端%.0fとスクロールバー%.0fの間が狭い", box.x+box.w, barX)
	}
}

// コマンド・スキル・アイテムの箱は、全部同じ大きさ。アイテムのいちばん長い
// 名前と個数が箱に入り、スクロールバーは箱の右の列に出る。
func TestBattleListBoxesSameSize(t *testing.T) {
	g := gameWithFont(t)
	s := &BattleScene{game: g, gaugeUnlocked: true}
	box := battleListBoxAt(0)
	if cmd := battleCommandRowAt(0); cmd != box {
		t.Errorf("コマンドの箱%vが、スキル・アイテムの箱%vと違う", cmd, box)
	}
	if box.h != battleSubRowHeight || box.w != battleRowBoxW {
		t.Errorf("箱の大きさ%vx%v、want %vx%v", box.w, box.h, battleRowBoxW, battleSubRowHeight)
	}
	barX, _, _, _, _, ok := s.battleItemScrollBarGeometry(20, 0, s.battleItemVisibleRows(20))
	if !ok {
		t.Fatal("アイテム20種類でスクロールバーが出ない")
	}
	if barX < box.x+box.w+2 {
		t.Errorf("スクロールバー%.0fが箱の右端%.0fに重なる", barX, box.x+box.w)
	}
	windowX, _, windowW, _ := s.battleSubPanelOrigin()
	if barX+scrollBarTrackWidth > windowX+windowW {
		t.Errorf("スクロールバー%.0fが枠の右端%.0fからはみ出す", barX+scrollBarTrackWidth, windowX+windowW)
	}
	if windowX+windowW > gameWidth {
		t.Errorf("枠の右端%.0fが画面から出る", windowX+windowW)
	}
}
