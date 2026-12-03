package main

import "testing"

func TestMoveLogCursorScrollsToOldestEntry(t *testing.T) {
	scene := &FieldScene{
		msgLog:         make([]EventCommand, 14),
		logCursorIndex: 13,
	}
	scene.logScroll.jumpTo(scene.maxLogScroll())

	for ticks := 1; ticks <= 100; ticks++ {
		if repeatFires(ticks, menuRepeatDelayTicks, menuRepeatEvery) {
			scene.moveLogCursor(-1)
		}
	}

	if scene.logCursorIndex != 0 {
		t.Errorf("log cursor = %d, want oldest entry 0", scene.logCursorIndex)
	}
	if scene.logScroll.target != 0 {
		t.Errorf("log scroll target = %.1f, want the top (0)", scene.logScroll.target)
	}
	if scene.moveLogCursor(-1) {
		t.Error("cursor reported movement past the oldest log entry")
	}
}
