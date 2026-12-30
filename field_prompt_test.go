package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestPromptLabelMatchesConfirmAction(t *testing.T) {
	for _, c := range []struct {
		name string
		s    FieldScene
		want string
	}{
		{"何もない", FieldScene{}, ""},
		{"調べる", FieldScene{nearExamineEvent: true}, "▼ 調べる"},
		{"ドアが優先", FieldScene{nearExamineEvent: true, nearDoorEvent: true}, "▼ 進む"},
		{"押している間は、はなすが優先", FieldScene{nearDoorEvent: true, pushingBlock: &FieldBlock{}}, "▼ はなす"},
		{"会話中は出さない", FieldScene{nearExamineEvent: true, isMsgActive: true}, ""},
		{"入手表示中は出さない", FieldScene{nearExamineEvent: true, isItemGetActive: true}, ""},
	} {
		if got := c.s.promptLabel(); got != c.want {
			t.Errorf("%s: %q(%qのはず)", c.name, got, c.want)
		}
	}
}

// 「調べる」などの文字は指だと少し外側でも反応するので、そこに移動スティックの
// 範囲が重なっていないこと。
func TestPromptIsOutsideStickZone(t *testing.T) {
	s := &FieldScene{game: &Game{ExamineIconImg: ebiten.NewImage(250, 53)}}
	if r := s.promptRect(); stickZone.contains(touchPoint{r.x - promptTapMargin, r.y + r.h/2}) {
		t.Error("移動スティックの範囲が文字に重なっている")
	}
}
