package main

import (
	"math"
	"slices"
	"testing"
)

// useEnemySkill は、slot 0の敵に技を当てさせる(よけられた回はやり直す)。
func useEnemySkill(t *testing.T, name string, setup func(s *BattleScene)) *BattleScene {
	t.Helper()
	sk, ok := enemySkillTable[name]
	if !ok {
		t.Fatalf("技「%s」が無い", name)
	}
	for range 200 {
		s := newAutoTestBattle(t, "enemy")
		for i := range partySize {
			s.game.PlayerHP[i], s.game.PlayerMaxHP[i] = 100000, 100000
		}
		for i := range s.enemies {
			s.enemies[i].HP, s.enemies[i].MaxHP = 500, 1000
		}
		if setup != nil {
			setup(s)
		}
		s.actingEnemySlot = 0
		s.enemyIsActing = true
		s.rollEnemySkill(sk, s.alivePartyMembers())
		evaded := false
		for _, h := range s.pendingEnemyHits {
			evaded = evaded || h.evaded
		}
		if evaded {
			continue
		}
		if s.enemyHitStopTimer > 0 {
			s.applyEnemyPendingHits()
		}
		return s
	}
	t.Fatal("いつもよけられる")
	return nil
}

func totalPartyLoss(s *BattleScene) int {
	total := 0
	for i := range partySize {
		total += s.game.PlayerMaxHP[i] - s.game.PlayerHP[i]
	}
	return total
}

// 回復・自分のHPを減らす技。
func TestEnemySkillHP(t *testing.T) {
	for _, c := range []struct {
		name       string
		want0, all int // 使った敵ともう1体のHP
	}{
		{"書き起こす", 800, 800},
		{"修復", 570, 500},
		{"生命転換", 1000, 500},
		{"ボーリングアタック", 400, 500},
		{"骨々粉砕爆発", 0, 500},
		{"胃液生産", 500, 500},
	} {
		s := useEnemySkill(t, c.name, nil)
		if s.enemies[0].HP != c.want0 || s.enemies[1].HP != c.all {
			t.Errorf("%s: HP = %d / %d, want %d / %d", c.name, s.enemies[0].HP, s.enemies[1].HP, c.want0, c.all)
		}
		if s.battleLog != c.name {
			t.Errorf("%s: 技の名前が出ない(%q)", c.name, s.battleLog)
		}
	}
	// 足りなければ自分の技で倒れる。倒れた仲間は回復しない。
	s := useEnemySkill(t, "ボーリングアタック", func(s *BattleScene) { s.enemies[0].HP = 50 })
	if s.enemies[0].HP != 0 || s.enemies[0].DeathPhase != 1 {
		t.Errorf("ボーリングアタックの後のHP = %d, 倒れる段階 %d", s.enemies[0].HP, s.enemies[0].DeathPhase)
	}
	s = useEnemySkill(t, "書き起こす", func(s *BattleScene) { s.enemies[1].HP = 0 })
	if s.enemies[1].HP != 0 {
		t.Error("倒れた敵が回復した")
	}
	// 吸い取りは与えたダメージの半分で、100まで。ドレインアックスは1/3で上限なし。
	for _, c := range []struct {
		name     string
		div, cap int
	}{{"命運収奪", 2, 100}, {"ドレインアックス=Ω", 3, 1 << 30}} {
		for _, atk := range []int{5, 200} {
			s = useEnemySkill(t, c.name, func(s *BattleScene) {
				s.enemies[0].PhysAtk, s.enemies[0].MagicAtk = atk, atk
				s.enemies[0].HP, s.enemies[0].MaxHP = 500, 1000000
			})
			loss := totalPartyLoss(s)
			if want := min(max(loss/c.div, 1), c.cap); loss == 0 || s.enemies[0].HP != 500+want {
				t.Errorf("%s: ダメージ %d, 敵のHP %d", c.name, loss, s.enemies[0].HP)
			}
		}
	}
}

// 最後の敵が自爆したら、経験値をもらって勝ち。味方も全滅したら負け。
func TestEnemySelfDestructEndsBattle(t *testing.T) {
	for _, partyHP := range []int{100000, 1} {
		s := useEnemySkill(t, "骨々粉砕爆発", func(s *BattleScene) {
			s.enemies = s.enemies[:1]
			for i := range partySize {
				s.game.PlayerHP[i] = partyHP
			}
		})
		won := partyHP > 1
		if s.battlePhase != phaseBattleEnd || s.isWon != won || (s.game.PlayerEXP[0] > 0 || s.game.PlayerLv[0] > 1) != won {
			t.Errorf("味方のHP %d: 段階 %v, 勝ち %v, 経験値 %d", partyHP, s.battlePhase, s.isWon, s.game.PlayerEXP[0])
		}
		for range 60 {
			s.Update(1.0 / 60)
		}
		if s.battlePhase != phaseBattleEnd || s.isWon != won {
			t.Errorf("味方のHP %d: 少したつと 段階 %v, 勝ち %v", partyHP, s.battlePhase, s.isWon)
		}
	}
}

// 倍率0の技は「0」のダメージを出さない。味方を狙わない技はかばうも使わない。
func TestEnemySkillWithoutDamage(t *testing.T) {
	for _, name := range []string{"呪う", "力を弱らせる", "怪しい液体", "溶け込む", "一緒に休もうよ", "運命の宣告", "フィナーレソング=Ω", "5"} {
		s := useEnemySkill(t, name, nil)
		if totalPartyLoss(s) != 0 || len(s.damagePops) != 0 {
			t.Errorf("%s: ダメージ %d, 数字 %d個", name, totalPartyLoss(s), len(s.damagePops))
		}
	}
	s := useEnemySkill(t, "騎士道集中", func(s *BattleScene) { s.coverCount[0] = 2 })
	if s.coverCount[0] != 2 || totalPartyLoss(s) != 0 {
		t.Error("味方を狙わない技でかばうが減ったか、ダメージが出た")
	}
}

// 無敵の間は、ダメージも弱体もノックバックも効かない。切れたら効く。
func TestEnemyInvincible(t *testing.T) {
	s := useEnemySkill(t, "からっぽの身体", nil)
	attack := func() {
		s.waitingActor, s.targetIndex, s.pendingSkill = 0, 0, 0
		s.executeNormalAttack(0)
		for range 60 * 3 {
			s.Update(1.0 / 60)
			if s.activeAttacker < 0 && s.hitStopTimer <= 0 {
				break
			}
		}
		s.enemyActionWaitTimer = 0
	}
	s.enemyIsActing, s.enemyActionWaitTimer = false, 0
	attack()
	if s.enemies[0].HP != 500 || !slices.ContainsFunc(s.damagePops, func(p DamagePop) bool { return p.Label == "無敵" }) {
		t.Errorf("無敵なのにHP %d, 数字 %+v", s.enemies[0].HP, s.damagePops)
	}
	s.tickTimedStatus(20.1)
	attack()
	if s.enemies[0].HP >= 500 {
		t.Error("20秒たっても無敵のまま")
	}
}

// 柔らかくなると、防御が0になる(ダメージの計算では1とみなす)。
func TestEnemyLosesDefense(t *testing.T) {
	s := useEnemySkill(t, "柔らかくなる", func(s *BattleScene) { s.enemies[0].Def, s.enemies[0].MagicDef = 100, 100 })
	if s.effectiveEnemyDef(0, false) != 0 || s.effectiveEnemyDef(0, true) != 0 {
		t.Errorf("防御 %d / %d", s.effectiveEnemyDef(0, false), s.effectiveEnemyDef(0, true))
	}
	s.tickTimedStatus(20.1)
	if s.effectiveEnemyDef(0, false) != 100 || s.effectiveEnemyDef(0, true) != 100 {
		t.Error("20秒たっても戻らない")
	}
}

// 最大HPは何回下げても元の3/4。巻き戻しと、戦闘の終わりで元に戻る。
func TestEnemyLowersMaxHP(t *testing.T) {
	low := [partySize]int{75000, 75000, 75000, 75000}
	full := [partySize]int{100000, 100000, 100000, 100000}
	for name, end := range map[string]func(s *BattleScene){
		"巻き戻し": func(s *BattleScene) { s.waitingActor = 0; s.executeRewind() },
		"勝ち":   func(s *BattleScene) { s.enemies[0].HP, s.enemies[1].HP = 0, 0; s.checkBattleEnd() },
		"負け":   func(s *BattleScene) { s.game.PlayerHP = [partySize]int{}; s.checkBattleEnd() },
		"逃げる":  func(s *BattleScene) { s.completeFlee() },
	} {
		s := useEnemySkill(t, "運命の呪音", nil)
		if s.game.PlayerMaxHP != low || s.game.PlayerHP != low {
			t.Fatalf("最大HP = %v, HP = %v", s.game.PlayerMaxHP, s.game.PlayerHP)
		}
		if name != "巻き戻し" {
			for i := range partySize {
				s.lowerMaxHP(i, 75)
			}
			if s.game.PlayerMaxHP != low {
				t.Errorf("2回目で %v になった", s.game.PlayerMaxHP)
			}
		}
		lv := s.game.PlayerLv
		end(s)
		if s.game.PlayerLv == lv && s.game.PlayerMaxHP != full {
			t.Errorf("%sの後の最大HP = %v", name, s.game.PlayerMaxHP)
		}
	}
}

// 空白の時間は味方のTPを0にする。
func TestEnemyEmptiesGauge(t *testing.T) {
	s := useEnemySkill(t, "空白の時間", func(s *BattleScene) {
		s.gaugeUnlocked = true
		s.addGaugePoint(gaugePoolMax)
	})
	if s.gaugePoint != 0 || s.gaugeStage != 0 {
		t.Errorf("TP = %d, 段階 %d", s.gaugePoint, s.gaugeStage)
	}
}

func TestEnemySkillSetsHPToOne(t *testing.T) {
	s := useEnemySkill(t, "心を失った悪魔", func(s *BattleScene) { s.game.PlayerHP[1] = 1; s.game.PlayerHP[2] = 0 })
	if s.game.PlayerHP != [partySize]int{1, 1, 0, 1} {
		t.Errorf("HP = %v", s.game.PlayerHP)
	}
}

// 能力の上げ下げは敵に付き、時間で切れる。上限も下限も無い。
func TestEnemySkillStatEffects(t *testing.T) {
	setup := func(s *BattleScene) {
		for i := range s.enemies {
			e := &s.enemies[i]
			e.PhysAtk, e.MagicAtk, e.Def, e.MagicDef = 100, 100, 100, 100
		}
	}
	near := func(got, want int) bool { return math.Abs(float64(got-want)) <= 1 }

	s := useEnemySkill(t, "隊長の司令", setup)
	for i := range s.enemies {
		if !near(s.effectiveEnemyAtk(i, false), 130) || !near(s.effectiveEnemyAtk(i, true), 130) {
			t.Errorf("隊長の司令: %d体目の攻撃 %d / %d", i, s.effectiveEnemyAtk(i, false), s.effectiveEnemyAtk(i, true))
		}
	}
	s.tickTimedStatus(16)
	if s.effectiveEnemyAtk(0, false) != 100 {
		t.Error("15秒たっても切れない")
	}

	s = useEnemySkill(t, "鏡が割れた…！", setup)
	if !near(s.effectiveEnemyDef(0, false), 10) || !near(s.effectiveEnemyDef(0, true), 10) || s.effectiveEnemyDef(1, false) != 100 {
		t.Errorf("鏡が割れた…！: 防御 %d / %d", s.effectiveEnemyDef(0, false), s.effectiveEnemyDef(0, true))
	}

	// 味方の防御も100%下がれば0になる(ダメージの計算では1とみなす)。
	s = useEnemySkill(t, "超危険要注意物質", setup)
	for i := range partySize {
		if s.effectivePlayerDef(i, false) != 0 || s.effectivePlayerDef(i, true) != 0 {
			t.Errorf("超危険要注意物質: %d人目の防御 %d / %d", i, s.effectivePlayerDef(i, false), s.effectivePlayerDef(i, true))
		}
	}
}

// 同じ能力への効果は足さず、いちばん強いものだけが効く。かけ直すと時間が
// 延び、強いほうが先に切れたら残りの弱いほうになる。
func TestStatEffectsDoNotStack(t *testing.T) {
	debuffs := []Debuff{{Type: StatDef, Percent: 50, Seconds: 10}, {Type: StatDef, Percent: 30, Seconds: 30}, {Type: StatAtk, Percent: 20, Seconds: 30}}
	if got := DebuffPercent(debuffs, StatDef); got != 50 {
		t.Errorf("50%%と30%% = %d%%", got)
	}
	debuffs = TickDebuffSeconds(debuffs, 9)
	debuffs = append(debuffs, Debuff{Type: StatDef, Percent: 50, Seconds: 10})
	if debuffs = TickDebuffSeconds(debuffs, 9); DebuffPercent(debuffs, StatDef) != 50 {
		t.Error("かけ直しても時間が延びない")
	}
	if debuffs = TickDebuffSeconds(debuffs, 2); DebuffPercent(debuffs, StatDef) != 30 {
		t.Errorf("強いほうが切れた後 = %d%%", DebuffPercent(debuffs, StatDef))
	}

	buffs := []Buff{{Type: StatAtk, Percent: 50, Seconds: 10}, {Type: StatAtk, Percent: 35, Seconds: 10}}
	if got := BuffPercent(buffs, StatAtk); got != 50 {
		t.Errorf("50%%と35%% = %d%%", got)
	}
	if got := BuffPercent([]Buff{{Type: StatAtk, Percent: 150}}, StatAtk); got != 150 {
		t.Errorf("150%%アップ = %d%%", got)
	}
	if got := DebuffPercent([]Debuff{{Type: StatDef, Percent: 100}}, StatDef); got != 100 {
		t.Errorf("100%%ダウン = %d%%", got)
	}
}

// 金縛りの間は「たたかう」だけ選べて、60秒か弱体を治すアイテムで解ける。
func TestEnemySkillSeal(t *testing.T) {
	s := useEnemySkill(t, "能力封殺", nil)
	p := -1
	for i := range partySize {
		if s.sealTimer[i] > 0 {
			p = i
		}
	}
	if p < 0 {
		t.Fatal("誰も金縛りになっていない")
	}
	s.lastCommandIndex[p] = cmdSkill
	s.openPlayerMenu(p)
	if s.commandIndex != cmdNormalAttack {
		t.Error("カーソルが「たたかう」に無い")
	}
	for _, cmd := range s.battleCommandList() {
		if s.battleCommandEnabled(cmd) != (cmd == cmdNormalAttack) {
			t.Errorf("%s = %v", battleCommandLabel(cmd), s.battleCommandEnabled(cmd))
		}
	}
	seal := s.sealTimer
	s.applyItemToTargetInBattle(ItemDef{ID: "x", CureDebuff: true}, p)
	if s.sealTimer[p] != 0 {
		t.Error("弱体を治しても解けない")
	}
	s.sealTimer = seal
	s.tickTimedStatus(60.1)
	if !s.battleCommandEnabled(cmdSkill) {
		t.Error("60秒たっても解けない")
	}
}

// カウンター状態の敵は、攻撃した味方だけに1回反撃する。切れたら反撃しない。
func TestEnemyCounter(t *testing.T) {
	s := useEnemySkill(t, "見切りの構え", nil)
	e := &s.enemies[0]
	if e.CounterTimer != 20 || e.CounterBonus != 50 || e.CounterSkill != "百裂ソード" || totalPartyLoss(s) != 0 {
		t.Fatalf("カウンター状態 = %v秒 %q", e.CounterTimer, e.CounterSkill)
	}
	s.waitingActor = 2
	s.counterTimer[2] = 10 // 反撃への反撃はしない
	s.enemyCounterAttacks([]pendingPlayerHit{{slot: 1, dmg: 5}, {slot: 0, dmg: 0}})
	if totalPartyLoss(s) != 0 {
		t.Fatal("攻撃していない敵が反撃した")
	}
	for range 200 {
		s.enemyCounterAttacks([]pendingPlayerHit{{slot: 0, dmg: 5}})
		if totalPartyLoss(s) > 0 {
			break
		}
	}
	if s.game.PlayerHP[2] == s.game.PlayerMaxHP[2] || totalPartyLoss(s) != s.game.PlayerMaxHP[2]-s.game.PlayerHP[2] {
		t.Errorf("反撃の相手がちがう: %v", s.game.PlayerHP)
	}
	if s.battleLog != "百裂ソード" || e.HP != 500 || s.waitingActor != 2 {
		t.Errorf("反撃の後: %q, 敵のHP %d, 番 %d", s.battleLog, e.HP, s.waitingActor)
	}
	s.tickTimedStatus(20.1)
	loss := totalPartyLoss(s)
	for range 50 {
		s.enemyCounterAttacks([]pendingPlayerHit{{slot: 0, dmg: 5}})
	}
	if totalPartyLoss(s) != loss {
		t.Error("カウンター状態が切れたのに反撃した")
	}
}

// 最後の味方が反撃で倒れたら、固まらずに全滅になる。
func TestEnemyCounterWipesParty(t *testing.T) {
	for range 200 {
		s := newAutoTestBattle(t, "boss_test")
		s.enemies = s.enemies[:1]
		s.enemies[0].HP, s.enemies[0].MaxHP = 1000000, 1000000
		s.enemies[0].CounterTimer, s.enemies[0].CounterSkill = 15, "百裂ソード"
		s.game.PlayerHP = [partySize]int{1, 0, 0, 0}
		s.openPlayerMenu(0)
		s.targetIndex = 0
		s.executeNormalAttack(0)
		for range 60 * 3 {
			s.Update(1.0 / 60)
			if s.battlePhase != phaseATB {
				break
			}
		}
		if s.game.PlayerHP[0] > 0 {
			continue // よけた
		}
		if s.battlePhase != phaseBattleEnd || s.isWon {
			t.Fatalf("段階 = %v, 勝ち = %v", s.battlePhase, s.isWon)
		}
		return
	}
	t.Fatal("反撃が当たらない")
}

// 一覧の技を全部、実際の戦闘の流れで使っても止まらない。
func TestEveryEnemySkillRunsThroughBattle(t *testing.T) {
	for name, sk := range enemySkillTable {
		s := newAutoTestBattle(t, "enemy")
		for i := range partySize {
			s.game.PlayerHP[i], s.game.PlayerMaxHP[i] = 100000, 100000
		}
		sk.Chance = 100
		s.enemies[0].Skills = []EnemySkill{sk}
		s.actingEnemySlot = 0
		s.waitingActor = s.enemyActorIndex(0)
		s.enemyIsActing = true
		s.enemyWindupTimer = enemyWindupDuration
		s.chooseEnemyAction()
		for range 60 * 10 {
			s.Update(1.0 / 60)
			if !s.enemyIsActing {
				break
			}
		}
		if s.enemyIsActing || (s.enemies[0].HP <= 0) != (sk.SelfLoss > 0 || sk.SelfLossPercent >= 100) {
			t.Errorf("技「%s」の後に番が終わらない", name)
		}
	}
}

// 1人を攻撃する技でも、効果の対象が味方全員なら全員にかかる。よけた味方には
// かからず、巻き戻しで元に戻る。
func TestEnemySkillPartyEffects(t *testing.T) {
	enemySkillTable["試し"] = EnemySkill{Name: "試し", Target: TargetSingle, Power: 100,
		PartyEffects: []SkillEffect{{Type: EffectDebuffDefBoth, Percent: 30, Seconds: 10}}}
	enemySkillTable["試し2"] = EnemySkill{Name: "試し2", Target: TargetSingle, TeamHealPercent: 10,
		PartyEffects: []SkillEffect{{Type: EffectDebuffDefBoth, Percent: 30, Seconds: 10}}}
	defer func() { delete(enemySkillTable, "試し"); delete(enemySkillTable, "試し2") }()
	if enemySkillTable["試し2"].onlyHealsTeam() {
		t.Error("弱体もかける技が、回復だけの技になっている")
	}
	for _, name := range []string{"試し", "試し2"} {
		lowered, evaded := 0, 0
		for range 100 {
			s := useEnemySkill(t, name, func(s *BattleScene) { s.game.PlayerHP[3] = 0 })
			hit := 0
			for i := range partySize {
				if s.game.PlayerHP[i] > 0 && s.game.PlayerHP[i] < s.game.PlayerMaxHP[i] {
					hit++
				}
				switch down := DebuffPercent(s.PlayerDebuffs[i], StatMdf); {
				case i == 3 && down != 0:
					t.Fatalf("%s: 倒れた味方にかかった", name)
				case i < 3 && down == 30:
					lowered++
				case i < 3:
					evaded++
				}
			}
			if want := map[string]int{"試し": 1, "試し2": 0}[name]; hit != want {
				t.Fatalf("%s: ダメージを受けた味方が%d人", name, hit)
			}
			if lowered > 0 {
				s.waitingActor = 0
				s.executeRewind()
				if len(s.PlayerDebuffs[0])+len(s.PlayerDebuffs[1])+len(s.PlayerDebuffs[2]) > 0 {
					t.Fatalf("%s: 巻き戻しても弱体が残る", name)
				}
			}
		}
		if lowered <= evaded {
			t.Errorf("%s: かかった %d, よけた %d", name, lowered, evaded)
		}
	}
}
