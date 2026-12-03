package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func TestBattleSubPanelTextPoint(t *testing.T) {
	x, y := battleSubPanelTextPoint(800, 400, 2)
	if x != 807 {
		t.Fatalf("text x = %v, want 807", x)
	}
	if y != 488 {
		t.Fatalf("text y = %v, want 488", y)
	}
}

// 戦闘のスキル一覧では、いちばん長い技の名前も「◀Lv3▶」に重ならず、どの文字も
// パネルと、その行の押せる範囲に収まる。
func TestBattleSkillRowsFit(t *testing.T) {
	const panelW, panelH = 190, 253 // assets/images/battle/skill_panel.png
	g := gameWithFont(t)
	g.SkillPanelImg = ebiten.NewImage(panelW, panelH)
	s := &BattleScene{game: g}
	windowX, windowY, windowW, _ := s.battleSubPanelOrigin()

	_, rightArrow, leftX, _, rightX, lvY := s.skillLevelArrowRects(0, maxSkillLevel, g.FontFace(battleSubLevelFontSize))
	if right := rightX + text.Advance(skillLvRightArrow, g.FontFace(battleSubLevelFontSize)); right > windowX+windowW-4 {
		t.Errorf("「▶」の右端%.0fがパネル(%.0f)からはみ出す", right, windowX+windowW)
	}

	nameX, textY := battleSubPanelTextPoint(windowX, windowY, 0)
	nameFace := g.FontFace(battleSubSkillFontSize)
	mpX, mpY := battleSubPanelMPPoint(windowX, windowY, 0)
	for p := range partySize {
		for _, sk := range g.CharacterSkills(p) {
			if right := nameX + text.Advance(sk.Name, nameFace); right > leftX {
				t.Errorf("「%s」の右端%.0fが「◀」(%.0f)に重なる", sk.Name, right, leftX)
			}
		}
	}
	if right := mpX + text.Advance("MP999", g.FontFace(battleSubMPFontSize)); right > leftX {
		t.Errorf("MPの右端%.0fが「◀」(%.0f)に重なる", right, leftX)
	}

	row := s.battleSubRowRect(0)
	for name, y := range map[string][2]float64{
		"名前": {textY + battleSubSkillNameY, battleSubSkillFontSize},
		"MP": {mpY, battleSubMPFontSize},
		"Lv": {lvY, battleSubLevelFontSize},
	} {
		if y[0] < row.y || y[0]+y[1] > row.y+row.h {
			t.Errorf("%s(%.0f〜%.0f)が押せる範囲(%.0f〜%.0f)から出る", name, y[0], y[0]+y[1], row.y, row.y+row.h)
		}
	}
	if rightArrow.y != row.y || rightArrow.h != row.h {
		t.Error("「▶」を押せる高さが行とそろっていない")
	}
	if last := s.battleSubRowRect(5); last.y+last.h > gameHeight {
		t.Errorf("6行目の下端%.0fが画面の外に出る", last.y+last.h)
	}
}
