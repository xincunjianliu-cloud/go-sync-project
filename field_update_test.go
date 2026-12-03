package main

import "testing"

func TestMoveLogCursorScrollsToOldestEntry(t *testing.T) {
	scene := &FieldScene{
		msgLog:         make([]EventCommand, 14),
		logCursorIndex: 13,
	}

	for ticks := 1; ticks <= 100; ticks++ {
		if repeatFires(ticks, menuCursorRepeatDelayTicks, menuCursorRepeatIntervalTicks) {
			scene.moveLogCursor(-1)
		}
	}

	if scene.logCursorIndex != 0 {
		t.Errorf("log cursor = %d, want oldest entry 0", scene.logCursorIndex)
	}
	wantOffset := float64(len(scene.msgLog) - logVisibleCount)
	if scene.logScrollOffset != wantOffset || scene.logScrollTarget != wantOffset {
		t.Errorf("log scroll offset/target = %.1f/%.1f, want %.1f",
			scene.logScrollOffset, scene.logScrollTarget, wantOffset)
	}
	if scene.moveLogCursor(-1) {
		t.Error("cursor reported movement past the oldest log entry")
	}
}
