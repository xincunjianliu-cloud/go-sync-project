package main

import "testing"

func TestStepListIndexStopsAtEnds(t *testing.T) {
	tests := []struct {
		name      string
		index     int
		delta     int
		itemCount int
		want      int
	}{
		{name: "move upward", index: 3, delta: -1, itemCount: 5, want: 2},
		{name: "stay at top", index: 0, delta: -1, itemCount: 5, want: 0},
		{name: "move downward", index: 3, delta: 1, itemCount: 5, want: 4},
		{name: "stay at bottom", index: 4, delta: 1, itemCount: 5, want: 4},
		{name: "empty list", index: 3, delta: 1, itemCount: 0, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stepListIndex(tt.index, tt.delta, tt.itemCount); got != tt.want {
				t.Errorf("stepListIndex(%d, %d, %d) = %d, want %d",
					tt.index, tt.delta, tt.itemCount, got, tt.want)
			}
		})
	}
}

func TestScrollBar(t *testing.T) {
	bar := scrollBar{y: 10, h: 100, thumbH: 20}
	for _, tt := range []struct {
		name      string
		got, want float64
	}{
		{"tap top", bar.offsetAt(10, 8), 0},
		{"tap middle", bar.offsetAt(50, 8), 3},
		{"tap bottom", bar.offsetAt(110, 8), 8},

		{"thumb top", bar.thumbY(0, 8), 10},
		{"thumb middle", bar.thumbY(4, 8), 50},
		{"thumb bottom", bar.thumbY(8, 8), 90},
		{"thumb below bottom", bar.thumbY(10, 8), 90},
		{"thumb without scroll range", bar.thumbY(0, 0), 10},

		{"drag moves proportionally", bar.dragged(2, 20, 8), 4},
		{"drag clamps at start", bar.dragged(0, -20, 8), 0},
		{"drag clamps at end", bar.dragged(8, 20, 8), 8},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

func TestScrollViewEase(t *testing.T) {
	ease := func(dt float64) float64 {
		v := scrollView{offset: 2, target: 8}
		v.ease(dt, 10)
		return v.offset
	}
	if got := ease(0); got != 2 {
		t.Errorf("zero-dt position = %v, want 2", got)
	}
	if got := ease(1.0 / 60); got <= 2 || got >= 8 {
		t.Errorf("smoothed position = %v, want between 2 and 8", got)
	}
	if got := ease(1); got != 8 {
		t.Errorf("settled position = %v, want 8", got)
	}
}

func TestCapturedScrollDragContinuesOutsideStartBounds(t *testing.T) {
	drag := dragScrollState{}
	drag.capture(pointer{mouse: true}, touchPoint{x: 20, y: 30})

	if got := drag.follow(touchPoint{x: 24, y: 47}, true); got != 17 {
		t.Fatalf("captured drag delta = %v, want 17", got)
	}
	if !drag.active {
		t.Fatal("captured drag became inactive while pointer was held")
	}
	if got := drag.follow(touchPoint{}, false); got != 0 {
		t.Fatalf("release delta = %v, want 0", got)
	}
	if drag.active || drag.captured {
		t.Fatal("drag remained active after release")
	}
	if drag.justTapped {
		t.Fatal("drag over tap threshold was treated as a tap")
	}
}

func TestCapturedScrollTapEndsOnRelease(t *testing.T) {
	drag := dragScrollState{}
	drag.capture(pointer{touchID: 1}, touchPoint{x: 20, y: 30})

	drag.follow(touchPoint{x: 22, y: 34}, true)
	drag.follow(touchPoint{}, false)
	if !drag.justTapped {
		t.Fatal("short captured gesture was not recognized as a tap")
	}
	if drag.last != (touchPoint{22, 34}) {
		t.Errorf("tap point = %v, want (22, 34)", drag.last)
	}
}

// 取り消せない決定(相手選び・ゲームオーバー・タイトルなど)は、最初から
// カーソルが乗っているものでも、1回目のタップは選ぶだけで、2回目で決まる。
func TestTapArmFirstTapOnlySelects(t *testing.T) {
	cur, armed := 0, false
	if tapArmSelectOrConfirm(0, true, &cur, &armed, nil) {
		t.Fatal("カーソルが乗っているものへの1回目のタップで決まった")
	}
	if !tapArmSelectOrConfirm(0, true, &cur, &armed, nil) {
		t.Fatal("2回目のタップで決まらない")
	}

	// 1回目のあと別のものを押したら、そちらを選ぶだけ。
	cur, armed = 0, false
	tapArmSelectOrConfirm(0, true, &cur, &armed, nil)
	if tapArmSelectOrConfirm(1, true, &cur, &armed, nil) || cur != 1 {
		t.Fatalf("別のものへのタップで決まった(cur=%d)", cur)
	}
	if !tapArmSelectOrConfirm(1, true, &cur, &armed, nil) {
		t.Fatal("選び直したものへの2回目のタップで決まらない")
	}
}

// 戦闘で場面が変わったら(相手選びに入り直したら)、1回目のタップからやり直す。
func TestBattleTapArmResetsOnPhaseChange(t *testing.T) {
	s := &BattleScene{battlePhase: phaseTargetSelect}
	s.resetTapArmOnPhaseChange()
	s.tapArmed = true
	s.resetTapArmOnPhaseChange()
	if !s.tapArmed {
		t.Fatal("同じ場面のうちに印が消えた")
	}
	s.battlePhase = phasePlayerMenu
	s.resetTapArmOnPhaseChange()
	s.battlePhase = phaseTargetSelect
	s.resetTapArmOnPhaseChange()
	if s.tapArmed {
		t.Fatal("相手選びに入り直しても、前の1回目のタップが残っている")
	}
}
