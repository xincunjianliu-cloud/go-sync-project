package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"my-rpg/internal/statsheet"
)

// tweakButton は「能力を変える」の、上からrow番目の行の、左からcol番目のボタン。
// どの行も6つの増減と、元に戻すボタンの7つ。
func tweakButton(s *BalanceScene, row, col int) balanceButton {
	first := 4 + len(uniqueNames(s.setup.Enemies)) // 条件の画面へ・全部もとに戻す・敵・味方・敵の名前
	if s.tweakParty {
		first = 4 + partySize
	}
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

	// 1より小さくはならない。
	for range 3 {
		tweakButton(s, 0, 0).action()
	}
	if got, _ := s.setup.enemyStats(b.Name); got.HP != 1 && b.HP < 300 {
		t.Errorf("最大HP = %d, want 1", got.HP)
	}
}

// 味方は、選んだ1人のその能力だけが、どのレベルでも同じだけ変わり、戦闘にも届く。
func TestPartyTweak(t *testing.T) {
	keepStatTables(t)
	const who = 1
	// 引いても1より小さくならないように、大きめの数字にしておく。
	for lv := range PlayerStatsByLevel {
		for i := range partySize {
			n := 200 + lv*10 + i
			PlayerStatsByLevel[lv][i] = PlayerStats{n, n, n, n, n, n, n, n}
		}
	}
	s := &BalanceScene{setup: testSetup(5, 3, EnemyDatabase[0].Name), tweakParty: true, tweakWho: who}
	plain := s.setup
	for row, st := range partyTweakStats {
		for col, step := range balTweakSteps {
			s.setup = plain
			tweakButton(s, row, col).action()
			if want := fmt.Sprintf("%sの %s%+d", PlayerNames[who], st.label, step); s.setup.tweakLabel() != want || !s.setup.tweaked() {
				t.Errorf("まとめの行 = %q, want %q", s.setup.tweakLabel(), want)
			}
			for _, lv := range []int{1, 5, 50} {
				a, b := plain, s.setup
				a.Level, b.Level = lv, lv
				g := &Game{}
				g.applyBalanceParty(b)
				for i := range partySize {
					want := a.partyStats(i)
					if i == who {
						*st.field(&want) += step
					}
					got := PlayerStats{g.PlayerMaxHP[i], g.PlayerMaxMP[i], g.PlayerAtk[i], g.PlayerMagicAtk[i],
						g.PlayerDef[i], g.PlayerMagicDef[i], g.PlayerSpd[i], g.PlayerLuck[i]}
					if got != want || b.partyStats(i) != want {
						t.Errorf("%s%+d Lv%d %s: 戦闘 %+v, 画面 %+v, want %+v", st.label, step, lv, PlayerNames[i], got, b.partyStats(i), want)
					}
					if g.PlayerHP[i] != g.PlayerMaxHP[i] || g.PlayerMP[i] != g.PlayerMaxMP[i] {
						t.Errorf("%s が全回復していない", PlayerNames[i])
					}
				}
			}
			// 右端のボタンで元に戻る。
			if tweakButton(s, row, len(balTweakSteps)).action(); s.setup.tweaked() || !s.setup.sameFight(plain) {
				t.Errorf("%sが元に戻らない: %+v", st.label, s.setup.PartyAdd)
			}
		}
	}

	// 引きすぎても1で止まる。足し引きの違う結果は、同じ条件とは見なさない。
	PlayerStatsByLevel[0][who].HP = 30
	s.setup = plain
	s.setup.PartyAdd[who].HP = -100
	s.setup.Level = 1
	if got := s.setup.partyStats(who).HP; got != 1 {
		t.Errorf("引きすぎたHP = %d, want 1", got)
	}
	if s.setup.sameFight(plain) {
		t.Error("味方の数字を変えたのに、同じ条件になっている")
	}
	s.setup.Tweaks = map[string]enemyTweak{EnemyDatabase[0].Name: {HP: 5}}
	if s.setup.resetTweaks(); s.setup.tweaked() || len(s.setup.Tweaks) != 0 {
		t.Error("全部もとに戻す で戻らない")
	}
}

// 足した分をシートに書き写して読み直すと、その足し算は消える(二重にかからない)。
// 途中でページが読み直されても同じ。
func TestPartyTweakDroppedAfterReload(t *testing.T) {
	keepStatTables(t)
	s := &BalanceScene{game: gameWithFont(t), setup: testSetup(5, 1, EnemyDatabase[0].Name)}
	rows := s.setup.partyTweakRows(2)
	s.setup.setPartyTweak(2, rows[0], rows[0].base+30)
	s.setup.setPartyTweak(2, rows[2], rows[2].base+7)
	want := s.setup.PartyAdd
	data, err := json.Marshal(s.setup)
	if err != nil {
		t.Fatal(err)
	}
	s.setup = balanceSetup{}
	if err := json.Unmarshal(data, &s.setup); err != nil {
		t.Fatal(err)
	}
	reload := func(d *statsheet.Data) { s.finishReload(balanceLoad{data: d}) }
	if reload(builtinSheet()); s.setup.PartyAdd != want {
		t.Errorf("読み直しただけで変わった: %+v", s.setup.PartyAdd)
	}
	d := builtinSheet()
	d.Players[4][2].HP += 30
	want[2].HP = 0
	s.setup.Level = 20 // 決めたときと違うレベルを見ていても気づく
	if reload(d); s.setup.PartyAdd != want {
		t.Errorf("シートに書き写した後 = %+v, want %+v", s.setup.PartyAdd, want)
	}
}

// 味方の画面も、字がボタンや隣にかからない。
func TestPartyTweakViewFits(t *testing.T) {
	keepStatTables(t)
	g := gameWithFont(t)
	s := &BalanceScene{game: g, view: balViewTweak, tweakParty: true, setup: testSetup(50, 1)}
	checkBalanceButtons(t, "能力を変える(味方)", s)
	for i := range partySize {
		s.setup.PartyAdd[i] = PlayerStats{9999, 9999, 9999, 9999, 9999, 9999, 9999, 9999}
	}
	checkBalanceButtons(t, "能力を変える(味方・4桁)", s)
	for _, r := range s.setup.partyTweakRows(0) {
		for label, size := range map[string]float64{r.label: balFont, "+9999": balTweakAddFont} {
			if end := balLeftX + text.Advance(label, g.FontFace(size)); end > balTweakX-4 {
				t.Errorf("「%s」がボタンにかかる(%.0f)", label, end)
			}
		}
	}
	if last := tweakRowRect(len(partyTweakStats)-1, 0, 1); last.y+last.h > balFightY-4 {
		t.Error("最後の行が下のボタンにかかる")
	}
	if end := balSPX + text.Advance(s.tweakHint(), g.FontFace(balFont)); end > s.buttons()[0].rect.x-8 {
		t.Errorf("数字の見方が右上のボタンにかかる(%.0f)", end)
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
	checkBalanceButtons(t, "能力を変える(敵なし)", s)
	for page := 0; page < len(EnemyDatabase); page += maxEnemies {
		s.setup.Enemies = nil
		for _, e := range EnemyDatabase[page:min(page+maxEnemies, len(EnemyDatabase))] {
			s.setup.addEnemy(e.Name)
		}
		checkBalanceButtons(t, "能力を変える", s)
	}
	for i := range BossNames {
		key := fmt.Sprintf("boss_%d", i+1)
		s.setup.addEnemy(key)
		checkBalanceButtons(t, "能力を変える("+key+")", s)
		s.setup.Tweaks = map[string]enemyTweak{key: {9999, 9999, 9999, 9999, 9999, 9999}}
		checkBalanceButtons(t, "能力を変える("+key+"・4桁)", s)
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

// 「技のダメージ」と「能力を変える」の画面からは、戦いを始められない(Enterでも)。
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
