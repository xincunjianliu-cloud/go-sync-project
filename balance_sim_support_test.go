package main

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// 自動の味方は、補助の技を得なときだけ使う。シートの数値に左右されないように、
// 味方1人に技を1つだけ持たせ、敵の数値も決めて試す。
func TestSimSupportChoices(t *testing.T) {
	const p, ally = 2, 0
	atkUp := []SkillEffect{{Type: EffectBuffAtkUp, Percent: 50, Seconds: 30}}
	defDown := []SkillEffect{{Type: EffectDebuffDefBoth, Percent: 50, Seconds: 30}}
	defUp := []SkillEffect{{Type: EffectBuffDefBothUp, Percent: 100, Seconds: 60}}
	buff := SkillLevelData{Target: TargetAll, Ally: true, Effects: atkUp}
	weaken := SkillLevelData{Target: TargetAll, Effects: defDown}
	harden := SkillLevelData{Target: TargetAll, Ally: true, Effects: defUp}
	guard := SkillLevelData{Target: TargetSingle, Ally: true, GuardHPPercent: 10, GuardCount: 1}
	cover := SkillLevelData{Target: TargetSelf, CoverCount: 3}
	counter := SkillLevelData{Target: TargetSelf, CounterSeconds: 60, CounterBonus: 900}
	hitHard := func(s *BattleScene) { s.enemies[0].PhysAtk = 60 }

	for _, c := range []struct {
		name    string
		data    SkillLevelData
		prepare func(s *BattleScene)
		want    bool
	}{
		{"長い戦いの攻撃アップ", buff, nil, true},
		{"もう倒せる敵への攻撃アップ", buff, func(s *BattleScene) { s.enemies[0].HP = 1 }, false},
		{"攻撃アップの重ねがけ", buff, func(s *BattleScene) {
			for i := range partySize {
				s.applySkillEffects(atkUp, false, i, true)
			}
		}, false},
		{"MPが足りない", buff, func(s *BattleScene) { s.game.PlayerMP[p] = 0 }, false},
		{"金縛り", buff, func(s *BattleScene) { s.sealTimer[p] = 10 }, false},
		{"防御ダウン", weaken, nil, true},
		{"無敵の敵への防御ダウン", weaken, func(s *BattleScene) { s.enemies[0].InvincibleTimer = 10 }, false},
		{"楽な戦いの防御アップ", harden, nil, false},
		{"危ない戦いの防御アップ", harden, func(s *BattleScene) { s.enemies[0].PhysAtk = 300 }, true},
		{"楽な戦いの守り", guard, nil, false},
		{"倒れそうな味方の守り", guard, func(s *BattleScene) { hitHard(s); s.game.PlayerHP[ally] = 30 }, true},
		{"もう守っている", guard, func(s *BattleScene) {
			hitHard(s)
			s.game.PlayerHP[ally], s.guardCount[ally] = 30, 1
		}, false},
		{"楽な戦いのかばう", cover, nil, false},
		{"倒れそうな味方をかばう", cover, func(s *BattleScene) { hitHard(s); s.game.PlayerHP[ally] = 30 }, true},
		{"自分が倒れるかばう", cover, func(s *BattleScene) {
			hitHard(s)
			s.game.PlayerHP[ally], s.game.PlayerHP[p] = 30, 60
		}, false},
		{"カウンター", counter, func(s *BattleScene) { hitHard(s) }, true},
		{"もうカウンター中", counter, func(s *BattleScene) { hitHard(s); s.counterTimer[p] = 10 }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			keepStatTables(t)
			c.data.MPCost, c.data.ReturnPosition = 1, 50
			characterSkillSets = [partySize][]SkillDef{}
			characterSkillSets[p] = []SkillDef{{Name: "試し", UnlockLevel: 1, Levels: []SkillLevelData{c.data}}}
			s, _ := newBalanceTestBattle(testSetup(10, 1, "boss_1"))
			g := s.game
			for i := range partySize {
				g.PlayerHP[i], g.PlayerMaxHP[i], g.PlayerMP[i] = 1000, 1000, 10
				g.PlayerAtk[i], g.PlayerDef[i], g.PlayerMagicDef[i] = 100, 100, 100
			}
			e := &s.enemies[0]
			e.HP, e.MaxHP, e.PhysAtk, e.MagicAtk, e.Def, e.MagicDef = 6000, 6000, 10, 10, 100, 100
			e.Skills = nil
			if c.prepare != nil {
				c.prepare(s)
			}
			s.waitingActor, s.battlePhase = p, phasePlayerMenu
			buffs, debuffs, covers := s.PlayerBuffs, e.Debuffs, s.coverCount
			s.simForecast()
			f := s.simForecast()
			s.simSupport(p, simMove{target: s.simTargets(p, c.data)[0], data: c.data}, &f)
			if !reflect.DeepEqual(buffs, s.PlayerBuffs) || !reflect.DeepEqual(debuffs, e.Debuffs) || covers != s.coverCount {
				t.Error("見こみを計算しただけで、能力が変わったままになる")
			}
			if got := s.simUseSkill(); got != c.want {
				t.Errorf("使った = %v, want %v", got, c.want)
			}
		})
	}
}

// 数値が同じなら色はほとんど付かず、本当に変わったときは向きも合う。
func TestSimChanges(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	sim := func(n int, win, hp, sec float64) *balanceSim {
		m := &balanceSim{}
		for range n {
			m.done++
			if rng.Float64() < win {
				m.wins++
			}
			h, s := hp+0.1*rng.NormFloat64(), sec+10*rng.NormFloat64()
			m.hpSum, m.hpSq = m.hpSum+h, m.hpSq+h*h
			m.seconds, m.secSq = m.seconds+s, m.secSq+s*s
		}
		return m
	}
	colored := 0
	for range 1000 {
		for _, c := range sim(100, 0.5, 0.5, 100).simChanges(sim(100, 0.5, 0.5, 100)) {
			if c != simSame {
				colored++
			}
		}
	}
	if colored > 30 { // 3000個のうち1%。ねらいは0.3%
		t.Errorf("同じ数値なのに%d個に色が付く", colored)
	}
	a, b := sim(100, 0.2, 0.3, 60), sim(100, 0.8, 0.7, 120)
	if got := b.simChanges(a); got != [3]simChange{simUp, simUp, simUp} {
		t.Errorf("全部上がったとき = %v", got)
	}
	if got := a.simChanges(b); got != [3]simChange{simDown, simDown, simDown} {
		t.Errorf("全部下がったとき = %v", got)
	}
	var none *balanceSim
	for name, got := range map[string][3]simChange{
		"前回が無い": b.simChanges(none), "今回が無い": none.simChanges(a), "回数が少ない": sim(10, 1, 1, 9).simChanges(sim(10, 0, 0, 99)),
	} {
		if got != [3]simChange{} {
			t.Errorf("%s = %v", name, got)
		}
	}
	// 全勝と全敗のように、ばらつきが無くても分かる。
	if got := sim(100, 1, 0.5, 100).simChanges(sim(100, 0, 0.5, 100)); got[0] != simUp {
		t.Errorf("全敗→全勝 = %v", got)
	}
}

// 色の説明と注意書きは、ほかの字やボタンに重ならない。
func TestSimNotesFit(t *testing.T) {
	face := gameWithFont(t).FontFace(balFont)
	s := &BalanceScene{game: gameWithFont(t), setup: testSetup(1, 1, "boss_1")}
	right := 0.0
	for _, b := range s.simOptionButtons(balanceSimCounts, &s.setup.SimCount) {
		right = max(right, b.rect.x+b.rect.w)
	}
	for _, l := range []string{balLegendUp, balLegendDown} {
		if left := gameWidth - balLeftX - text.Advance(l, face); left < right+6 {
			t.Errorf("「%s」が回数のボタンにかかる(%.0f)", l, left-right)
		}
	}
	lines := len(wrapByWidth(balSimNote, face, 460))
	if bottom := balSimTextY + balSimRowH*float64(len(balSimLabels)+1) + 8 + float64(lines)*24; bottom > balFightY {
		t.Errorf("説明が%d行で、下のボタンにかかる(%.0f)", lines, bottom)
	}
}

// 自動の味方の動き方が古い版の結果は、比べられないので捨てる。戦った結果は残す。
func TestBalanceHistoryDropsOldSims(t *testing.T) {
	setup := testSetup(10, 1, EnemyDatabase[0].Name)
	battle, _ := newBalanceTestBattle(setup)
	run := &balanceRun{setup: setup, round: 1}
	run.finish(battle, balanceWon)
	s := &BalanceScene{setup: setup, result: run.result, sim: runSim(t, setup)}
	s.saveHistory()
	data, err := readRuntimeFile(balanceHistoryPath)
	if err != nil {
		t.Fatal(err)
	}
	old := []byte(`{` + string(data[len(`{"sim_version":2,`):]))
	if err := writeRuntimeFile(balanceHistoryPath, old); err != nil {
		t.Fatal(err)
	}
	var got BalanceScene
	if got.loadHistory(); got.sim != nil || got.result == nil {
		t.Errorf("自動 %v, 戦った結果 %v", got.sim, got.result)
	}
}
