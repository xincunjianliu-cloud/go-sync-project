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

// 戦闘のスキル一覧では、上の段に名前、下の段の左にMP、右に◀・「Lv3」・▶が並ぶ。
// いちばん長い技の名前は上の段の箱の中に収まり、MPはレベルの並びに重ならず、
// ◀▶は行の右側の高さいっぱいで押せて、どの文字もその行に収まる。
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

	// 下の段。◀・「Lv3」・▶が左から重ならずに並び、箱の中に収まる。
	ctl := s.skillLevelControl(0)
	lvFace := g.FontFace(battleSubLevelFontSize)
	arrowFace := g.FontFace(battleSkillLvArrowSize)
	parts := []struct {
		str  string
		face text.Face
		x    float64
		size float64
	}{
		{skillLvDownArrow, arrowFace, ctl.downX, battleSkillLvArrowSize},
		{skillLvText(maxSkillLevel), lvFace, ctl.lvX, battleSubLevelFontSize},
		{skillLvUpArrow, arrowFace, ctl.upX, battleSkillLvArrowSize},
	}
	prevRight := nameX + text.Advance("MP999", g.FontFace(battleSubMPFontSize))
	prevName := "MP999"
	for _, c := range parts {
		half := text.Advance(c.str, c.face) / 2
		if c.x-half < prevRight+2 {
			t.Errorf("「%s」(左端%.0f)が「%s」(右端%.0f)に重なる", c.str, c.x-half, prevName, prevRight)
		}
		prevRight, prevName = c.x+half, c.str
		if top, bottom := ctl.y-c.size/2, ctl.y+c.size/2; top < row.y || bottom > row.y+row.h {
			t.Errorf("「%s」(%.0f〜%.0f)が行(%.0f〜%.0f)から出る", c.str, top, bottom, row.y, row.y+row.h)
		}
	}
	if prevRight > inner {
		t.Errorf("▶の右端%.0fが箱(%.0f)からはみ出す", prevRight, inner)
	}

	// 名前の段と下の段が重ならない。
	if nameY+battleSubSkillFontSize/2 > ctl.y-battleSubLevelFontSize/2 {
		t.Error("名前の段が、下の段に重なる")
	}
	if top := nameY - battleSubSkillFontSize/2; top < row.y {
		t.Errorf("名前の上端%.0fが行(%.0f)から出る", top, row.y)
	}

	// ◀は左、▶は右で押せる。スマホの指でも押せるよう、どちらも行の高さいっぱいで
	// 幅も広い。箱の中に収まり、お互いに重ならず、MPより右にある
	// (MPのあたりを押すと決定になるよう、左に決定の場所を残す)。
	if !ctl.downRect.contains(touchPoint{ctl.downX, ctl.y}) || !ctl.upRect.contains(touchPoint{ctl.upX, ctl.y}) {
		t.Error("◀・▶の上を押しても切り替わらない")
	}
	if !ctl.downRect.contains(touchPoint{ctl.downX, nameY}) || !ctl.upRect.contains(touchPoint{ctl.upX, nameY}) {
		t.Error("◀・▶の少し上(名前の段)を押しても切り替わらない")
	}
	for name, r := range map[string]tapRect{"◀": ctl.downRect, "▶": ctl.upRect} {
		if r.y != row.y || r.h != row.h {
			t.Errorf("%sの押せる範囲(%.0f〜%.0f)が行の高さ(%.0f〜%.0f)いっぱいでない", name, r.y, r.y+r.h, row.y, row.y+row.h)
		}
		if r.w < 36 {
			t.Errorf("%sの押せる範囲の幅%.0fが狭い", name, r.w)
		}
	}
	if ctl.upRect.x+ctl.upRect.w > box.x+box.w || ctl.downRect.x+ctl.downRect.w > ctl.upRect.x {
		t.Error("◀・▶の押せる範囲が、箱からはみ出すか、お互いに重なる")
	}
	mpRight := nameX + text.Advance("MP999", g.FontFace(battleSubMPFontSize))
	if ctl.downRect.x < mpRight+4 {
		t.Errorf("◀の押せる範囲の左端%.0fが、MPの右端%.0fにかかる", ctl.downRect.x, mpRight)
	}

	if last := battleListBoxAt(battleSubMaxRows - 1); last.y+last.h > gameHeight {
		t.Errorf("見えるいちばん下の行の下端%.0fが画面の外に出る", last.y+last.h)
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
