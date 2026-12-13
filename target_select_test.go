package main

import (
	"slices"
	"testing"
)

// 対象選択では、方向キーは1人ずつの対象だけを動き、「全体」には行かない。
// 「全体」はショートカットキーで選び、もう一度押すか方向キーで1人に戻る。
func TestTargetCursorArrowsSkipAll(t *testing.T) {
	singles := []int{0, 2, 3}
	const all = partySize

	cur := 0
	seen := []int{cur}
	for range 6 {
		moveTargetCursor(&cur, 1, false, singles, all)
		seen = append(seen, cur)
		moveTargetCursor(&cur, -1, false, singles, all)
		moveTargetCursor(&cur, 1, false, singles, all)
	}
	if slices.Contains(seen, all) {
		t.Errorf("方向キーで「全体」に行った: %v", seen)
	}
	if cur != 3 {
		t.Errorf("下を押し続けた先 = %d, want いちばん下の3", cur)
	}

	// ショートカットで「全体」へ、もう一度で最初の1人へ。
	cur = 2
	if !moveTargetCursor(&cur, 0, true, singles, all) || cur != all {
		t.Fatalf("ショートカットで「全体」にならない: %d", cur)
	}
	if !moveTargetCursor(&cur, 0, true, singles, all) || cur != 0 {
		t.Fatalf("もう一度押しても1人に戻らない: %d", cur)
	}

	// 「全体」から方向キーで、下なら最初、上なら最後の1人へ。
	cur = all
	if moveTargetCursor(&cur, 1, false, singles, all); cur != 0 {
		t.Errorf("「全体」から下 = %d, want 0", cur)
	}
	cur = all
	if moveTargetCursor(&cur, -1, false, singles, all); cur != 3 {
		t.Errorf("「全体」から上 = %d, want 3", cur)
	}

	// 全体を選べないときは、ショートカットを押しても動かない。
	cur = 2
	if moveTargetCursor(&cur, 0, true, singles, -1) || cur != 2 {
		t.Errorf("全体を選べないのに動いた: %d", cur)
	}

	// 全体しか選べないときは、何を押しても「全体」のまま。
	cur = all
	for _, step := range []int{1, -1, 0} {
		if moveTargetCursor(&cur, step, true, nil, all) || cur != all {
			t.Errorf("全体しか選べないのに動いた: %d", cur)
		}
	}
}

func TestSplitAllTarget(t *testing.T) {
	singles, all := splitAllTarget([]int{0, 2, partySize}, partySize)
	if !slices.Equal(singles, []int{0, 2}) || all != partySize {
		t.Errorf("splitAllTarget = %v, %d", singles, all)
	}
	if _, all := splitAllTarget([]int{1}, partySize); all != -1 {
		t.Errorf("全体が無いのに all = %d", all)
	}
}
