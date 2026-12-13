package main

import "testing"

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

func TestDigitToIndex(t *testing.T) {
	tests := []struct {
		name         string
		digit, count int
		clamp        bool
		want         int
		wantOk       bool
	}{
		{name: "first", digit: 1, count: 6, want: 0, wantOk: true},
		{name: "last", digit: 6, count: 6, want: 5, wantOk: true},
		{name: "past end no clamp", digit: 7, count: 6},
		{name: "past end clamp", digit: 3, count: 2, clamp: true, want: 1, wantOk: true},
		{name: "empty", digit: 1, count: 0, clamp: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := digitToIndex(tt.digit, tt.count, tt.clamp)
			if got != tt.want || ok != tt.wantOk {
				t.Errorf("digitToIndex(%d, %d, %t) = (%d, %t), want (%d, %t)",
					tt.digit, tt.count, tt.clamp, got, ok, tt.want, tt.wantOk)
			}
		})
	}
}
