package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"my-rpg/internal/statsheet"
)

// tweakButton は「細かい条件」の、上からrow番目の行の、左からcol番目のボタン。
// どの行も6つの増減と、元に戻すボタンの7つ。
func tweakButton(s *BalanceScene, row, col int) balanceButton {
	first := 2 + len(uniqueNames(s.setup.Enemies)) // 条件の画面へ・全部もとに戻す・敵
	return s.tweakButtons()[first+row*(len(balTweakSteps)+1)+col]
}

// ボタンを押すと、選んだ敵のその数字だけが、書いてある分だけ変わる。
func TestTweakButtons(t *testing.T) {
	a, b := EnemyDatabase[0], EnemyDatabase[1]
	s := &BalanceScene{setup: testSetup(5, 1, a.Name, b.Name)}
	if s.setup.tweaked() || s.setup.tweakLabel() != "" {
		t.Error("何も変えていないのに、変えたことになっている")
	}
	s.tweakEnemy = b.Name
	for i, step := range balTweakSteps {
		s.setup.Tweaks = map[string]enemyTweak{b.Name: {HP: 500}}
		tweakButton(s, 0, i).action()
		if got, _ := s.setup.enemyStats(b.Name); got.HP != 500+step {
			t.Errorf("%+d を押すと %d", step, got.HP)
		}
	}
	for row := range tweakStats {
		s.setup.Tweaks = nil
		tweakButton(s, row, 3).action() // +1
		got, _ := s.setup.enemyStats(b.Name)
		for i, st := range tweakStats {
			want := *st.stat(&b)
			if i == row {
				want++
			}
			if n := *st.stat(&got); n != want {
				t.Errorf("%sを+1したとき、%s = %d, want %d", tweakStats[row].label, st.label, n, want)
			}
		}
		if other, _ := s.setup.enemyStats(a.Name); other.HP != a.HP || other.PhysAtk != a.PhysAtk {
			t.Errorf("選んでいない敵まで変わった: %+v", other)
		}
		if l := s.setup.tweakLabel(); !s.setup.tweaked() || !strings.HasPrefix(l, b.Name+"の ") {
			t.Errorf("まとめの行 = %q", l)
		}
		// 戻すボタンでも、-1でも元に戻る。
		if tweakButton(s, row, 6).action(); s.setup.tweaked() || len(s.setup.Tweaks) != 0 {
			t.Errorf("%sが元に戻らない: %+v", tweakStats[row].label, s.setup.Tweaks)
		}
		tweakButton(s, row, 3).action()
		if tweakButton(s, row, 2).action(); len(s.setup.Tweaks) != 0 {
			t.Errorf("%sを+1して-1しても残る: %+v", tweakStats[row].label, s.setup.Tweaks)
		}
	}

	// 1より小さくはならない。最初のHPは最大HPを超えない。
	for range 3 {
		tweakButton(s, 0, 0).action()
	}
	if got, _ := s.setup.enemyStats(b.Name); got.HP != 1 && b.HP < 300 {
		t.Errorf("最大HP = %d, want 1", got.HP)
	}
	s.setup.Tweaks = nil
	start := len(tweakStats)
	if !tweakButton(s, start, 3).disabled {
		t.Error("満タンなのに、最初のHPを増やせる")
	}
	tweakButton(s, start, 1).action()
	if got := s.setup.startHP(b.Name); got != max(b.HP-10, 1) {
		t.Errorf("最初のHP = %d", got)
	}
	s.setup.setTweak(b.Name, s.setup.tweakRows(b.Name)[0], 5)
	if got := s.setup.startHP(b.Name); got != 5 {
		t.Errorf("最大HPを5にしたのに、最初のHP = %d", got)
	}
}

// 戦った後で画面の数字を変えても、結果に残った条件は変わらない。
func TestSetupSnapshot(t *testing.T) {
	a, b := EnemyDatabase[0].Name, EnemyDatabase[1].Name
	setup := testSetup(5, 1, a)
	setup.Tweaks = map[string]enemyTweak{a: {HP: 77}, b: {HP: 88}}
	m := newBalanceSim(setup)
	setup.setTweak(a, setup.tweakRows(a)[0], 99)
	if got, _ := m.setup.enemyStats(a); got.HP != 77 {
		t.Errorf("自動の途中で条件が変わった: HP %d", got.HP)
	}
	if len(m.setup.Tweaks) != 1 {
		t.Errorf("戦わない敵の分が残っている: %+v", m.setup.Tweaks)
	}
	if plain := testSetup(5, 1, a).snapshot(); plain.Tweaks != nil {
		t.Error("何も変えていなければ空のはず")
	}
}

// 仮の数字をシートに書き写して読み直すと、仮の数字は消える。ほかの数字は残る。
func TestTweakDroppedAfterReload(t *testing.T) {
	keepStatTables(t)
	name := EnemyDatabase[0].Name
	s := &BalanceScene{game: gameWithFont(t), setup: testSetup(5, 1, name)}
	hp := EnemyDatabase[0].HP + 30
	s.setup.Tweaks = map[string]enemyTweak{name: {HP: hp, PhysDef: 321}}
	reload := func(d *statsheet.Data) { s.finishReload(balanceLoad{data: d}) }
	reload(builtinSheet())
	if s.setup.Tweaks[name] != (enemyTweak{HP: hp, PhysDef: 321}) {
		t.Errorf("読み直しただけで変わった: %+v", s.setup.Tweaks)
	}
	d := builtinSheet()
	d.Enemies[0].HP = hp
	reload(d)
	if s.setup.Tweaks[name] != (enemyTweak{PhysDef: 321}) {
		t.Errorf("シートに書き写した後 = %+v", s.setup.Tweaks)
	}
}

// 敵を4種類選んで4桁の数字にしても、字がボタンや隣にかからない。
func TestTweakViewFits(t *testing.T) {
	g := gameWithFont(t)
	s := &BalanceScene{game: g, view: balViewTweak, setup: testSetup(5, 1)}
	checkBalanceButtons(t, "細かい条件(敵なし)", s)
	for page := 0; page < len(EnemyDatabase); page += maxEnemies {
		s.setup.Enemies = nil
		for _, e := range EnemyDatabase[page:min(page+maxEnemies, len(EnemyDatabase))] {
			s.setup.addEnemy(e.Name)
		}
		checkBalanceButtons(t, "細かい条件", s)
	}
	for i := range BossNames {
		key := fmt.Sprintf("boss_%d", i+1)
		s.setup.addEnemy(key)
		checkBalanceButtons(t, "細かい条件("+key+")", s)
		s.setup.Tweaks = map[string]enemyTweak{key: {9999, 9999, 9999, 9999, 9999, 9999, 9998}}
		checkBalanceButtons(t, "細かい条件("+key+"・4桁)", s)
	}
	if w := text.Advance("9999", g.FontFace(balFontBig)); w > balTweakStepW-balGridGap {
		t.Errorf("4桁の数字(%.0f)が増減のボタンにかかる", w)
	}
	for _, r := range s.setup.tweakRows("boss_1") {
		if end := balLeftX + text.Advance(r.label, g.FontFace(balFont)); end > balTweakX-4 {
			t.Errorf("「%s」がボタンにかかる(%.0f)", r.label, end)
		}
	}
	if last := tweakRowRect(len(tweakStats), 0, 1); last.y+last.h > balFightY {
		t.Error("最後の行が下のボタンにかかる")
	}
}

// 技のダメージと細かい条件の画面からは、戦いを始められない(Enterでも)。
func TestNoFightFromSubViews(t *testing.T) {
	s := &BalanceScene{game: gameWithFont(t), setup: testSetup(5, 1, EnemyDatabase[0].Name)}
	for _, v := range []balView{balViewTweak, balViewSkills, balViewParty} {
		s.view = v
		back := false
		for _, b := range s.buttons() {
			if b.strong || strings.Contains(b.label, "戦う") {
				t.Errorf("画面%dに「%s」がある", v, b.label)
			}
			back = back || b.label == "条件の画面へ"
		}
		if !back {
			t.Errorf("画面%dから条件の画面へ戻れない", v)
		}
	}
}
