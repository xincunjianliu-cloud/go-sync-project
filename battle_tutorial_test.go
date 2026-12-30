package main

import (
	"strings"
	"testing"
)

// コマンドのページはアイテムも含めた全部のコマンドを説明する。本文は
// ハイライト枠に重ならず、画面にも収まる。
func TestBattleTutorialCommandsPageFits(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	body := battleTutorialBodies[battleTutorialKindBasics][battleTutorialPageCommands]
	for _, label := range []string{"たたかう：", "スキル：", "アイテム：", "たいき：", "にげる："} {
		if !strings.Contains(body, label) {
			t.Errorf("コマンドの説明に %q が無い", label)
		}
	}

	box := s.battleTutorialBox(battleTutorialKindBasics, battleTutorialPageCommands)
	if box == nil {
		t.Fatal("コマンドのページに枠が無い")
	}
	face := gameWithFont(t).FontFace(24)
	spacing := textHeight(face) + tutorialBodyLineGap
	lines := strings.Split(body, "\n")
	x, y := tutorialBodyOrigin(box, lines, face, spacing)
	bottom := y + float64(len(lines))*spacing
	if top := tutorialInset(box).y; bottom > top {
		t.Errorf("本文の下端 %.0f が枠の上端 %.0f にかかっている", bottom, top)
	}
	if x < 0 {
		t.Errorf("本文が画面の左からはみ出している (x=%.0f)", x)
	}
}
