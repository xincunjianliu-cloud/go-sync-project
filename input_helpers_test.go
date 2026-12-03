package main

import "testing"

func TestMoveBinaryChoiceIndexStopsAtEnds(t *testing.T) {
	tests := []struct {
		name        string
		index       int
		up, down    bool
		want        int
		wantChanged bool
	}{
		{name: "up from first stays", index: 0, up: true, want: 0},
		{name: "down from last stays", index: 1, down: true, want: 1},
		{name: "down selects last", index: 0, down: true, want: 1, wantChanged: true},
		{name: "up selects first", index: 1, up: true, want: 0, wantChanged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.index
			changed := moveBinaryChoiceIndex(&got, tt.up, tt.down)
			if got != tt.want || changed != tt.wantChanged {
				t.Errorf("moveBinaryChoiceIndex(%d, %t, %t) = (%d, %t), want (%d, %t)",
					tt.index, tt.up, tt.down, got, changed, tt.want, tt.wantChanged)
			}
		})
	}
}

func TestMoveListIndexStopsAtEnds(t *testing.T) {
	tests := []struct {
		name        string
		index       int
		delta       int
		count       int
		want        int
		wantChanged bool
	}{
		{name: "move", index: 1, delta: 1, count: 3, want: 2, wantChanged: true},
		{name: "top", index: 0, delta: -1, count: 3, want: 0},
		{name: "bottom", index: 2, delta: 1, count: 3, want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.index
			changed := moveListIndex(&got, tt.delta, tt.count)
			if got != tt.want || changed != tt.wantChanged {
				t.Errorf("moveListIndex(%d, %d, %d) = (%d, %t), want (%d, %t)",
					tt.index, tt.delta, tt.count, got, changed, tt.want, tt.wantChanged)
			}
		})
	}
}
