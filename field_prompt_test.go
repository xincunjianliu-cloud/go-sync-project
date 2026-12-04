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
		{"押している間は、はなすが優先", FieldScene{nearDoorEvent: true, isPushingBlock: true}, "▼ はなす"},
		{"会話中は出さない", FieldScene{nearExamineEvent: true, isMsgActive: true}, ""},
		{"入手表示中は出さない", FieldScene{nearExamineEvent: true, isItemGetActive: true}, ""},
	} {
		if got := c.s.promptLabel(); got != c.want {
			t.Errorf("%s: %q(%qのはず)", c.name, got, c.want)
		}
	}
}

func TestPromptHit(t *testing.T) {
	s := &FieldScene{game: &Game{ExamineIconImg: ebiten.NewImage(250, 53)}, nearExamineEvent: true}
	r := s.promptRect()
	cx, cy := r.x+r.w/2, r.y+r.h/2
	if !s.promptHit(cx, cy, 0) {
		t.Error("文字の真ん中を押しても反応しない")
	}
	if s.promptHit(r.x-5, cy, 0) || !s.promptHit(r.x-5, cy, promptTapMargin) {
		t.Error("少し外側は、指のときだけ反応するはず")
	}
	if pointInStickZone(r.x-promptTapMargin, cy) {
		t.Error("移動スティックの範囲が文字に重なっている")
	}
	s.nearExamineEvent = false
	if s.promptHit(cx, cy, promptTapMargin) {
		t.Error("文字が出ていないのに反応する")
	}
}
