package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// holdKeys は、dirsを押しっぱなしにした1フレームの入力を作る。
func holdKeys(just bool, dirs ...menuDir) menuKeyInput {
	var in menuKeyInput
	for _, d := range dirs {
		in.held[d] = true
		in.just[d] = just
	}
	return in
}

// pressKey は選択画面でdirを押した最初のフレーム。
func pressKey(r *menuKeyRepeat, dir menuDir) {
	r.update(holdKeys(true, dir))
	r.fires(dir, menuRepeatEvery)
}

// countFires は押しっぱなしをframesフレーム続けて、動いた回数を数える。
func countFires(r *menuKeyRepeat, dir menuDir, frames int, in menuKeyInput) int {
	n := 0
	for range frames {
		r.update(in)
		if r.fires(dir, menuRepeatEvery) {
			n++
		}
	}
	return n
}

func TestHeldMenuKeyRepeatsInEveryDirection(t *testing.T) {
	for dir := range menuDirCount {
		var r menuKeyRepeat
		r.update(holdKeys(true, dir))
		if !r.fires(dir, menuRepeatEvery) || !r.pressed(dir) {
			t.Fatalf("dir %d did not move on the first frame", dir)
		}
		if n := countFires(&r, dir, menuRepeatDelayTicks-1, holdKeys(false, dir)); n != 0 {
			t.Errorf("dir %d repeated %d times before the delay", dir, n)
		}
		if n := countFires(&r, dir, menuRepeatEvery*4, holdKeys(false, dir)); n != 4 {
			t.Errorf("dir %d repeated %d times while held, want 4", dir, n)
		}
		if r.pressed(dir) {
			t.Errorf("dir %d: pressed is true while repeating", dir)
		}
	}
}

func TestKeyHeldBeforeTheScreenOpenedDoesNotMove(t *testing.T) {
	var r menuKeyRepeat
	// フィールドを歩いている間は、だれもカーソル用のキーを見ていない。
	r.update(holdKeys(true, menuDirDown))
	r.update(holdKeys(false, menuDirDown))
	if n := countFires(&r, menuDirDown, 200, holdKeys(false, menuDirDown)); n != 0 {
		t.Errorf("a key held since before the screen opened moved the cursor %d times", n)
	}
	r.update(holdKeys(true, menuDirDown))
	if !r.fires(menuDirDown, menuRepeatEvery) {
		t.Error("pressing the key again did not move the cursor")
	}
}

func TestConfirmStopsHeldKey(t *testing.T) {
	var r menuKeyRepeat
	pressKey(&r, menuDirDown)
	if countFires(&r, menuDirDown, 60, holdKeys(false, menuDirDown)) == 0 {
		t.Fatal("the held key did not repeat")
	}
	in := holdKeys(false, menuDirDown)
	in.other = true
	r.update(in)
	if n := countFires(&r, menuDirDown, 200, holdKeys(false, menuDirDown)); n != 0 {
		t.Errorf("the held key moved the next screen's cursor %d times", n)
	}
}

func TestKeyPressedWhileScreenOpensCountsAfterwards(t *testing.T) {
	var r menuKeyRepeat
	r.update(holdKeys(true, menuDirDown))
	r.wait()
	for range 10 {
		r.update(holdKeys(false, menuDirDown))
		r.wait()
	}
	r.update(holdKeys(false, menuDirDown))
	if !r.fires(menuDirDown, menuRepeatEvery) {
		t.Error("a key pressed while the screen was opening was lost")
	}
}

func TestLatestDirectionWins(t *testing.T) {
	var r menuKeyRepeat
	pressKey(&r, menuDirDown)
	countFires(&r, menuDirDown, 60, holdKeys(false, menuDirDown))
	in := holdKeys(false, menuDirDown, menuDirUp)
	in.just[menuDirUp] = true
	r.update(in)
	if r.fires(menuDirDown, menuRepeatEvery) || !r.fires(menuDirUp, menuRepeatEvery) {
		t.Error("the direction pressed last should win")
	}
	if n := countFires(&r, menuDirDown, 60, holdKeys(false, menuDirDown, menuDirUp)); n != 0 {
		t.Errorf("the older direction moved %d times while both were held", n)
	}
	// 後から押した方を離すと、まだ押している方がまた動く。
	if n := countFires(&r, menuDirDown, menuRepeatEvery*2, holdKeys(false, menuDirDown)); n != 2 {
		t.Errorf("the older direction resumed %d times, want 2", n)
	}
}

// スクロールした後の「見えている行」は、そのまま選んでもスクロールが動かない。
func TestScrollViewKeepsSelectionVisible(t *testing.T) {
	const rows, count = 4, 20
	for target := 0.0; target <= count-rows; target += 0.25 {
		for row := range count {
			v := scrollView{target: target}
			got := v.visibleRow(row, rows, count)
			v.showRow(got, rows, count)
			if v.target != target {
				t.Fatalf("target %v row %d: visible row %d moved the list to %v", target, row, got, v.target)
			}
			v.showRow(row, rows, count)
			if float64(row) < v.target || float64(row) > v.target+rows-1 {
				t.Fatalf("target %v: row %d is still hidden at %v", target, row, v.target)
			}
		}
	}
}

func TestOptionSelectionFollowsScroll(t *testing.T) {
	m := &MenuScene{game: &Game{}, optionIndex: optionIdxMaster}
	m.optionScroll.jumpTo(m.maxOptionScrollOffset())
	m.selectVisibleOption()
	if m.optionRowHiddenSide(m.optionIndex) != 0 {
		t.Errorf("option %d is hidden after scrolling to the bottom", m.optionIndex)
	}
	m.optionIndex = optionIdxReset
	m.optionScroll.jumpTo(0)
	m.selectVisibleOption()
	if m.optionRowHiddenSide(m.optionIndex) != 0 {
		t.Errorf("option %d is hidden after scrolling to the top", m.optionIndex)
	}
}

func TestWheelNotchIsTheSameOnWebAndDesktop(t *testing.T) {
	if web, desktop := wheelNotches(-100, true), wheelNotches(-1, false); web != desktop {
		t.Errorf("one notch = %v on web, %v on desktop", web, desktop)
	}
}

// 倒れた味方が間にいても、その先の味方まで動ける。
func TestItemTargetSkipsFallenMembers(t *testing.T) {
	g := &Game{}
	g.PlayerHP = [partySize]int{10, 0, 10, 10}
	options := itemTargetOptions(g, ItemDef{Target: TargetBoth})
	if want := []int{0, 2, 3, partySize}; !slices.Equal(options, want) {
		t.Fatalf("options = %v, want %v", options, want)
	}
	target := 0
	// 方向キーは1人ずつだけを動き、「全体」(partySize)には行かない。
	singles, all := splitAllTarget(options, partySize)
	for _, want := range []int{2, 3} {
		if !moveTargetCursor(&target, 1, false, singles, all) || target != want {
			t.Fatalf("target = %d, want %d", target, want)
		}
	}
	if moveTargetCursor(&target, 1, false, singles, all) {
		t.Error("moved past the last member")
	}
	if got := itemTargetOptions(g, ItemDef{Target: TargetSingle, Revive: true}); !slices.Equal(got, []int{1}) {
		t.Errorf("revive options = %v, want [1]", got)
	}
}

// 方向キーを直接見ると画面ごとに長押しの動きが変わってしまうので、
// カーソル操作は menu_keys.go だけを通す。
func TestDirectionKeysAreReadInOnePlace(t *testing.T) {
	allowed := map[string]bool{
		"menu_keys.go":    true,
		"field_update.go": true, // 主人公の移動
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if allowed[f] || strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"KeyUp)", "KeyDown)", "KeyLeft)", "KeyRight)", "KeyArrow"} {
			if strings.Contains(string(src), "ebiten."+key) {
				t.Errorf("%s が方向キー(%s)を直接見ている。menuStepY などを使う", f, strings.TrimSuffix(key, ")"))
			}
		}
	}
}
