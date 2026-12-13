package main

import (
	"slices"
	"strconv"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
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

// 全部のコマンドが枠の中に収まり、いちばん下の行も画面から出ない。
func TestBattleCommandRowsFit(t *testing.T) {
	g := gameWithFont(t)
	s := &BattleScene{game: g, gaugeUnlocked: true}
	cmds := s.battleCommandList()
	for row, cmd := range cmds {
		box := battleRowBoxRect(battleCommandRowAt(row))
		x, _ := battleListNamePoint(battleCommandRowAt(row))
		// PCでは名前の左に数字キー(キーの形)が入り、名前はその分右にずれる。
		keyW, _ := keyCapSize(g, strconv.Itoa(row+1), battleCommandKeyFontSize)
		x += keyW + battleCommandKeyGapX
		if right := x + text.Advance(battleCommandLabel(cmd), g.FontFace(battleCommandFontSize)); right > box.x+box.w-battleRowCountRightInset {
			t.Errorf("「%s」の右端%.0fが箱からはみ出す", battleCommandLabel(cmd), right)
		}
	}
	if last := battleCommandRowAt(battleListVisibleRows(len(cmds)) - 1); last.y+last.h > gameHeight {
		t.Errorf("見えるいちばん下のコマンドの下端%.0fが画面の外に出る", last.y+last.h)
	}
}

// コマンド・スキル・アイテムの名前は、全部同じ文字の大きさで、箱の中の同じ位置。
func TestBattleListNamesSameFontSize(t *testing.T) {
	if battleCommandFontSize != battleSubSkillFontSize || battleSubSkillFontSize != battleSubItemFontSize {
		t.Errorf("名前の大きさがそろっていない(コマンド%v、スキル%v、アイテム%v)", battleCommandFontSize, battleSubSkillFontSize, battleSubItemFontSize)
	}
	row := battleListBoxAt(1)
	x, y := battleListNamePoint(row)
	if x-row.x != battleSubTextLocalX || y-row.y != battleSubUpperLineY {
		t.Errorf("名前の位置(%.0f, %.0f)が、箱の左上から(%v, %v)になっていない", x-row.x, y-row.y, battleSubTextLocalX, battleSubUpperLineY)
	}
}

// コマンド・スキル・アイテムの一覧は4行まで見せ、それより多いとスクロールバーが出る。
func TestBattleListsShowAtMostFourRows(t *testing.T) {
	if got := battleListVisibleRows(6); got != 4 {
		t.Errorf("6行の一覧で見える行 = %d, want 4", got)
	}
	if got := battleListVisibleRows(3); got != 3 {
		t.Errorf("3行の一覧で見える行 = %d, want 3", got)
	}
	if _, _, _, _, _, ok := battleListScrollBar(5, 0); !ok {
		t.Error("5行の一覧にスクロールバーが出ない")
	}
	if _, _, _, _, _, ok := battleListScrollBar(4, 0); ok {
		t.Error("4行の一覧にスクロールバーが出る")
	}

	// スクロールした一覧で、見えている一番上の行を押すと、その行が選ばれる。
	var v scrollView
	battleListScrollTo(&v, 5, 6)
	if v.offset != 2 {
		t.Fatalf("6行目を見せたときのスクロール = %v, want 2", v.offset)
	}
	top := battleListViewport(6)
	if row, ok := battleListRowAt(6, v.offset, touchPoint{top.x + 10, top.y + 10}); !ok || row != 2 {
		t.Errorf("見えている一番上を押した行 = %d(%v), want 2", row, ok)
	}

	// コマンドを開くと、選んでいるコマンド(にげる)が見える所までスクロールしている。
	s := &BattleScene{game: &Game{}, gaugeUnlocked: true}
	s.lastCommandIndex[0] = cmdFlee
	s.openPlayerMenu(0)
	if s.commandScroll.offset != 2 {
		t.Errorf("にげるを選んで開いたときのスクロール = %v, want 2", s.commandScroll.offset)
	}
}
