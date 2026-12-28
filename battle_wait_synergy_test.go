package main

import "testing"

func TestTryWaitSynergyLethalKeepsBattleEndPhase(t *testing.T) {
	g := &Game{}
	for i := range partySize {
		g.PlayerHP[i] = 100
		g.PlayerMaxHP[i] = 100
		g.PlayerAtk[i] = 999
		g.PlayerNextEXP[i] = 999999
	}

	s := &BattleScene{
		game:         g,
		enemyType:    "normal",
		enemies:      []EnemyUnit{{HP: 1, MaxHP: 1}},
		gaugePoint:   gaugePoolMax,
		waitingActor: -1,
		battlePhase:  phasePlayerMenu,
	}
	for i := range partySize {
		s.waitStance[i] = true
	}

	fired := s.tryWaitSynergy()
	if !fired {
		t.Fatalf("tryWaitSynergy() = false, want true when all party members are in wait stance")
	}
	if s.enemies[0].HP != 0 {
		t.Fatalf("enemies[0].HP = %d, want 0 after lethal synergy attack", s.enemies[0].HP)
	}
	if s.battlePhase != phaseBattleEnd {
		t.Fatalf("battlePhase = %d, want phaseBattleEnd (%d) after synergy attack defeats the enemy", s.battlePhase, phaseBattleEnd)
	}

	if !fired {
		s.waitingActor = -1
		s.battlePhase = phaseATB
	}
	if s.battlePhase != phaseBattleEnd {
		t.Fatalf("caller incorrectly reverted battlePhase to %d", s.battlePhase)
	}
}

// たいきの攻撃は waitAttack(味方の技のシートの「全員」の行)のとおりになる。
func TestWaitAttackFollowsSheet(t *testing.T) {
	keepStatTables(t)
	fire := func(w SkillLevelData, target int) *BattleScene {
		waitAttack = w
		name := EnemyDatabase[0].Name
		s, _ := newBalanceTestBattle(balanceSetup{Level: 50, SkillLv: 1, Enemies: []string{name, name}})
		for i := range partySize {
			s.game.PlayerAtk[i], s.game.PlayerMagicAtk[i], s.game.PlayerLuck[i] = 100, 10, 0
			s.waitStance[i] = true
		}
		for i := range s.enemies {
			e := &s.enemies[i]
			e.HP, e.MaxHP, e.Def, e.MagicDef = 100000, 100000, 100, 100
			e.ElementResist = [elementalTypeCount]int{}
			s.atbGauge[s.enemyActorIndex(i)] = 50 + 30*float64(i)
		}
		s.gaugeUnlocked, s.gaugePoint, s.gaugeStage = true, 0, 0
		s.pendingSynergy, s.targetIndex = true, target
		if got, want := s.currentTargetIsForcedAll(), w.Target == TargetAll; got != want {
			t.Errorf("全員を狙う = %v, want %v", got, want)
		}
		if !s.tryWaitSynergy() {
			t.Fatal("全員が待機しているのに出ない")
		}
		return s
	}
	// 乱数は±10%、会心は運0でも出ることがあるので、上は会心の倍まで見る。
	check := func(name string, s *BattleScene, slot int, base float64) {
		t.Helper()
		got := float64(s.enemies[slot].MaxHP - s.enemies[slot].HP)
		if got < base*0.9-1 || got > base*1.1*critDamageMultiply+1 {
			t.Errorf("%s: 敵%dへのダメージ = %v, want %v くらい", name, slot, got, base)
		}
	}
	bonus := float64(gaugeStageAtkBonus[0])

	s := fire(SkillLevelData{Target: TargetSingle, PowerSingle: 200, ReturnPosition: 5}, 1)
	check("物理1人", s, 1, 400*(200+bonus)/100)
	check("物理1人のもう1体", s, 0, 0)

	s = fire(SkillLevelData{Target: TargetAll, Element: ElemMagicNone, PowerAll: 500, ReturnPosition: 40, GaugePoint: 2, Knockback: 10,
		Effects: []SkillEffect{{Type: EffectDebuffDefBoth, Percent: 20, Seconds: 15}}}, maxEnemies)
	for i := range s.enemies {
		check("魔法全員", s, i, 40*(500+bonus)/100)
		if DebuffPercent(s.enemies[i].Debuffs, StatDef) != 20 {
			t.Errorf("敵%dの防御が下がらない", i)
		}
		if got, want := s.atbGauge[s.enemyActorIndex(i)], 40+30*float64(i); got != want {
			t.Errorf("敵%dの位置 = %v, want %v", i, got, want)
		}
	}
	if s.gaugePoint != 2 {
		t.Errorf("ゲージ = %d, want 2", s.gaugePoint)
	}
	if s.countWaitStance() != 0 {
		t.Error("攻撃のあとも待機のまま")
	}
}

// たいき中の味方は、敵のノックバックを受けてもゴールの列から動かない。
// たいきしていない味方は、今までどおり下がる。
func TestKnockbackKeepsWaitingIconsInPlace(t *testing.T) {
	s, _ := newBalanceTestBattle(balanceSetup{Level: 50, SkillLv: 1, Enemies: []string{EnemyDatabase[0].Name}})
	s.enterWaitStance(0)
	s.atbGauge[1], s.waitCancelHold[1] = atbMax, 1
	s.atbGauge[2] = 90
	s.pendingEnemyKnockback = 60
	for i := range 3 {
		s.applyEnemyHit(pendingEnemyHit{target: i, noDamage: true}, &enemyHitSounds{})
	}
	for i := range 2 {
		if got, want := s.actorPosX(i), s.goalScreenX()-iconSize/2; got != want {
			t.Errorf("味方%dのアイコンの横 = %v, want %v", i, got, want)
		}
	}
	if s.atbGauge[2] >= 90 {
		t.Errorf("たいきしていない味方が下がらない: %v", s.atbGauge[2])
	}
}

func TestSkillPowerAndKnockbackByGauge(t *testing.T) {
	d := SkillLevelData{PowerSingle: 100, PowerAll: 50, TGPowerLevel: 3, TGPowerAll: 80, Knockback: 7, KnockbackPerTG: 2}
	if a, b, c := d.powerAt(2, true), d.powerAt(3, true), d.powerAt(3, false); a != 50 || b != 80 || c != 100 {
		t.Errorf("倍率 = %d, %d, %d", a, b, c)
	}
	if a, b := d.knockbackAt(1), d.knockbackAt(4); a != 7 || b != 13 {
		t.Errorf("ノックバック = %v, %v", a, b)
	}
}
