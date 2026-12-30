package main

import (
	"slices"
	"strconv"
	"testing"
)

// 巻き戻しは、ゲージの仕組みが解禁されてからコマンドの枠に並ぶ。
func TestBattleCommandListRewindOnlyWhenUnlocked(t *testing.T) {
	s := &BattleScene{game: &Game{}}
	if slices.Contains(s.battleCommandList(), cmdRewind) {
		t.Error("ゲージの解禁前なのに巻き戻しが並んでいる")
	}
	s.gaugeUnlocked = true
	want := []int{cmdNormalAttack, cmdSkill, cmdItem, cmdWait, cmdRewind, cmdFlee}
	if got := s.battleCommandList(); !slices.Equal(got, want) {
		t.Errorf("コマンド = %v, want %v", got, want)
	}
}

// コマンドは3列×2段で、6つ全部がスクロールせずに見える。どのマスも画面の中で、
// PCで名前の左に出す数字キー(キーの形)と名前が、箱の中に収まる。
func TestBattleCommandCellsFit(t *testing.T) {
	g := gameWithFont(t)
	for _, unlocked := range []bool{false, true} {
		s := &BattleScene{game: g, gaugeUnlocked: unlocked}
		cmds := s.battleCommandList()
		if lines := battleCommandGrid.lines(len(cmds)); lines != 2 || battleCommandGrid.visibleLines(len(cmds)) != lines {
			t.Errorf("コマンド%d個が%d段で、全部見えていない", len(cmds), lines)
		}
		if battleCommandGrid.scrollBar(len(cmds)) != (scrollBar{}) {
			t.Error("コマンドにスクロールバーが出る")
		}
		for row, cmd := range cmds {
			cell := battleCommandGrid.cellAt(len(cmds), row, 0)
			if cell.x < 0 || cell.y < 0 || cell.x+cell.w > gameWidth || cell.y+cell.h > gameHeight {
				t.Errorf("「%s」のマス%vが画面から出る", battleCommandLabel(cmd), cell)
			}
			box := battleRowBoxRect(cell)
			w := keyedLabelWidth(g, strconv.Itoa(row+1), battleCommandKeyFontSize, battleCommandLabel(cmd), battleCommandFontSize, true)
			if w > box.w-battleRowBoxBorderSel*2-8 {
				t.Errorf("「%s」の幅%.0fが箱(%.0f)に入らない", battleCommandLabel(cmd), w, box.w)
			}
		}
	}
}

// スマホでも押しやすいよう、コマンドのマスは大きい。横向きのスマホでは画面が
// 0.72倍ほどに縮むので、高さ62以上で約44pt(押しやすいとされる大きさ)になる。
func TestBattleCommandCellsLargeEnoughForFingers(t *testing.T) {
	s := &BattleScene{game: &Game{}, gaugeUnlocked: true}
	cell := battleCommandGrid.cellAt(len(s.battleCommandList()), 0, 0)
	if cell.h < 62 || cell.w < 100 {
		t.Errorf("コマンドのマス%.0fx%.0fが小さい", cell.w, cell.h)
	}
}

// 上下左右のキーでマス目の中を動く。端では止まり、下の段の同じ列にマスが
// 無ければ、下の段の最後のマスへ。
func TestBattleGridMove(t *testing.T) {
	g := battleCommandGrid
	cases := []struct {
		from, count int
		dir         menuDir
		want        int
	}{
		{0, 6, menuDirRight, 1},
		{2, 6, menuDirRight, 2}, // 右端
		{3, 6, menuDirLeft, 3},  // 左端
		{1, 6, menuDirDown, 4},
		{4, 6, menuDirUp, 1},
		{1, 6, menuDirUp, 1},    // 上端
		{4, 6, menuDirDown, 4},  // 下端
		{2, 5, menuDirDown, 4},  // 下の段の同じ列が無い
		{4, 5, menuDirRight, 4}, // 右にマスが無い
	}
	for _, c := range cases {
		menuKeys = menuKeyRepeat{}
		menuKeys.ticks[c.dir] = 1
		i := c.from
		g.move(&i, c.count)
		if i != c.want {
			t.Errorf("%d個の%d番目から%vへ = %d, want %d", c.count, c.from, c.dir, i, c.want)
		}
	}
	menuKeys = menuKeyRepeat{}
}

// 押した所のマスが選ばれる。マスとマスの間(箱の外)を押しても外れない。
func TestBattleGridIndexAt(t *testing.T) {
	g := battleCommandGrid
	for i := range 6 {
		cell := g.cellAt(6, i, 0)
		for _, p := range []touchPoint{{cell.x + 1, cell.y + 1}, {cell.x + cell.w/2, cell.y + cell.h/2}, {cell.x + cell.w - 1, cell.y + cell.h - 1}} {
			if got, ok := g.indexAt(6, 0, p); !ok || got != i {
				t.Errorf("%d番目のマスの%vを押した = %d(%v)", i, p, got, ok)
			}
		}
	}
	// 5個のときの右下の空いたマスは、どれでもない。
	empty := g.cellAt(6, 5, 0)
	if _, ok := g.indexAt(5, 0, touchPoint{empty.x + 10, empty.y + 10}); ok {
		t.Error("空いたマスを押してもコマンドが選ばれる")
	}
}
