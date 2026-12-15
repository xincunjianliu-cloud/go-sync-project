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

func TestScrollPositionFromTrackTap(t *testing.T) {
	tests := []struct {
		name string
		y    float64
		want float64
	}{
		{name: "top", y: 10, want: 0},
		{name: "middle", y: 50, want: 3},
		{name: "bottom", y: 110, want: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scrollPositionFromTrackTap(tt.y, 10, 100, 20, 8)
			if got != tt.want {
				t.Errorf("scrollPositionFromTrackTap(%v) = %v, want %v", tt.y, got, tt.want)
			}
		})
	}
}

func TestScrollBarThumbReachesTrackEnds(t *testing.T) {
	tests := []struct {
		name     string
		position float64
		max      float64
		want     float64
	}{
		{name: "top", position: 0, max: 8, want: 10},
		{name: "middle", position: 4, max: 8, want: 50},
		{name: "bottom", position: 8, max: 8, want: 90},
		{name: "clamp below bottom", position: 10, max: 8, want: 90},
		{name: "no scroll range", position: 0, max: 0, want: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scrollBarThumbY(10, 100, 20, tt.position, tt.max)
			if got != tt.want {
				t.Errorf("scrollBarThumbY(%v, %v) = %v, want %v",
					tt.position, tt.max, got, tt.want)
			}
		})
	}
}

func TestScrollPositionAfterTrackDrag(t *testing.T) {
	tests := []struct {
		name     string
		position float64
		delta    float64
		want     float64
	}{
		{name: "moves proportionally", position: 2, delta: 20, want: 4},
		{name: "clamps at start", position: 0, delta: -20, want: 0},
		{name: "clamps at end", position: 8, delta: 20, want: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scrollPositionAfterTrackDrag(tt.position, tt.delta, 100, 20, 8)
			if got != tt.want {
				t.Errorf("scrollPositionAfterTrackDrag(%v, %v) = %v, want %v", tt.position, tt.delta, got, tt.want)
			}
		})
	}
}

func TestApproachScrollPosition(t *testing.T) {
	if got := approachScrollPosition(2, 8, 0, 10); got != 2 {
		t.Errorf("zero-dt position = %v, want 2", got)
	}
	got := approachScrollPosition(2, 8, 1.0/60, 10)
	if got <= 2 || got >= 8 {
		t.Errorf("smoothed position = %v, want between 2 and 8", got)
	}
	if got := approachScrollPosition(2, 8, 1, 10); got != 8 {
		t.Errorf("settled position = %v, want 8", got)
	}
}

func TestScrollPositionAfterDragClamps(t *testing.T) {
	tests := []struct {
		name     string
		position float64
		delta    float64
		max      float64
		want     float64
	}{
		{name: "fractional move", position: 2, delta: 0.5, max: 8, want: 2.5},
		{name: "clamps at start", position: 0.25, delta: -1, max: 8, want: 0},
		{name: "clamps at end", position: 7.5, delta: 1, max: 8, want: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scrollPositionAfterDrag(tt.position, tt.delta, 0, tt.max)
			if got != tt.want {
				t.Errorf("scrollPositionAfterDrag(%v, %v) = %v, want %v", tt.position, tt.delta, got, tt.want)
			}
		})
	}
}

func TestCapturedScrollDragContinuesOutsideStartBounds(t *testing.T) {
	drag := dragScrollState{}
	drag.captureMouse(touchPoint{x: 20, y: 30})

	if got := drag.updateCapturedPointer(touchPoint{x: 24, y: 47}, true); got != 17 {
		t.Fatalf("captured drag delta = %v, want 17", got)
	}
	if !drag.active {
		t.Fatal("captured drag became inactive while pointer was held")
	}
	if got := drag.updateCapturedPointer(touchPoint{}, false); got != 0 {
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
	drag.captureTouch(1, touchPoint{x: 20, y: 30})

	drag.updateCapturedPointer(touchPoint{x: 22, y: 34}, true)
	drag.updateCapturedPointer(touchPoint{}, false)
	if !drag.justTapped {
		t.Fatal("short captured gesture was not recognized as a tap")
	}
	if drag.tapX != 22 || drag.tapY != 34 {
		t.Errorf("tap point = (%v, %v), want (22, 34)", drag.tapX, drag.tapY)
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

