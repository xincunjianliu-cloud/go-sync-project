package main

import "slices"

// 敵の技のうち、使った敵や敵全体に効く部分と、敵のカウンター状態。

// applyEnemySkillToEnemies は、slotの敵が使ったskillの、敵の側に起きることを
// 全部やる。dealtは味方に与えたダメージの合計(吸い取りの元になる)。使った敵が
// 味方の反撃で倒れていれば何もしない。
func (s *BattleScene) applyEnemySkillToEnemies(skill EnemySkill, slot, dealt int) {
	if slot < 0 || slot >= len(s.enemies) || s.enemies[slot].HP <= 0 {
		return
	}
	e := &s.enemies[slot]
	healed := false
	heal := func(i, amount int) {
		if amount > 0 {
			s.balance.heal(tallyEnemy, e.Name, skill.Name, min(amount, s.enemies[i].MaxHP-s.enemies[i].HP))
			s.healEnemy(i, amount)
			healed = true
		}
	}
	if skill.DrainNum > 0 && dealt > 0 {
		amount := max(dealt*skill.DrainNum/max(skill.DrainDen, 1), 1)
		if skill.DrainMax > 0 {
			amount = min(amount, skill.DrainMax)
		}
		heal(slot, amount)
	}
	heal(slot, e.MaxHP*skill.SelfHealPercent/100)
	for _, i := range s.aliveEnemyIndices() {
		heal(i, s.enemies[i].MaxHP*skill.TeamHealPercent/100)
		s.applyEnemyStatEffects(i, skill.TeamEffects)
	}
	s.applyEnemyStatEffects(slot, skill.SelfEffects)
	if skill.CounterSeconds > 0 {
		e.CounterTimer = skill.CounterSeconds
		e.CounterBonus = skill.CounterBonus
		e.CounterSkill = skill.CounterSkill
	}
	if skill.InvincibleSeconds > 0 {
		e.InvincibleTimer = skill.InvincibleSeconds
	}
	if skill.GaugeToZero {
		s.consumeAllGaugePoints()
	}
	s.enemyLoseHP(slot, skill.SelfLoss+e.MaxHP*skill.SelfLossPercent/100)
	if healed && s.game.Audio != nil {
		s.game.Audio.PlaySEByKey("skill_heal")
	}
}

// applyEnemyPartyEffects は、出している敵の技の、技の対象とは別に味方全員に
// かかる効果(PartyEffects)を付ける。よけたかどうかは、技に狙われた味方なら
// その結果のまま、ほかの味方はここで決める。
func (s *BattleScene) applyEnemyPartyEffects(sounds *enemyHitSounds) {
	effects := s.pendingEnemySkill.PartyEffects
	if len(effects) == 0 {
		return
	}
	for _, i := range s.alivePartyMembers() {
		evaded := false
		if n := slices.IndexFunc(s.pendingEnemyHits, func(h pendingEnemyHit) bool { return h.target == i }); n >= 0 {
			evaded = s.pendingEnemyHits[n].evaded
		} else if evaded = s.rollIsEvade(s.game.PlayerLuck[i]); evaded {
			sounds.evade = true
			s.evadeOffsetX[i] = evadeDodgeShiftX
			x, y := s.partyPopPosition(i)
			s.spawnDamagePop(DamagePop{X: x, Y: y, Vy: -180.0, IsMiss: true})
		}
		if !evaded {
			s.applySkillEffects(effects, false, i, false)
			s.rewindSnapshot.valid = true
			sounds.debuff = true
		}
	}
}

func (s *BattleScene) healEnemy(slot, amount int) {
	e := &s.enemies[slot]
	e.HP = min(e.HP+amount, e.MaxHP)
	x, y := s.enemyPopPosition(slot)
	s.spawnDamagePop(DamagePop{Value: amount, X: x, Y: y, Vy: -45.0, IsHeal: true})
}

// enemyLoseHP は、敵が自分の技でHPを減らす。足りなければ倒れる(経験値や
// ドロップは、味方が倒したときと同じ)。
func (s *BattleScene) enemyLoseHP(slot, amount int) {
	if amount <= 0 {
		return
	}
	x, y := s.enemyPopPosition(slot)
	s.applyDamageToEnemySlot(slot, amount)
	s.spawnDamagePop(DamagePop{Value: amount, X: x, Y: y, Vy: -180.0})
}

func (s *BattleScene) enemyInvincible(slot int) bool {
	return slot >= 0 && slot < len(s.enemies) && s.enemies[slot].InvincibleTimer > 0
}

// enemyDamageTaken は、slotの敵が味方の攻撃dmgで実際に受けるダメージ。無敵なら0。
func (s *BattleScene) enemyDamageTaken(slot, dmg int) int {
	if s.enemyInvincible(slot) {
		return 0
	}
	return dmg
}

// showEnemyInvincible は、無敵の敵に攻撃が当たったことを見せる。
func (s *BattleScene) showEnemyInvincible(slot int) {
	x, y := s.enemyPopPosition(slot)
	s.spawnDamagePop(DamagePop{X: x, Y: y, Vy: -180.0, IsMiss: true, Label: "無敵"})
}

// lowerMaxHP は、味方targetの最大HPを、この戦闘の間だけ元のpercent%にする。
// 何回受けても、元の最大HPから数える(重ならない)。
func (s *BattleScene) lowerMaxHP(target, percent int) {
	g := s.game
	if s.baseMaxHP[target] == 0 {
		s.baseMaxHP[target] = g.PlayerMaxHP[target]
	}
	g.PlayerMaxHP[target] = min(g.PlayerMaxHP[target], max(s.baseMaxHP[target]*percent/100, 1))
	g.PlayerHP[target] = min(g.PlayerHP[target], g.PlayerMaxHP[target])
}

// restoreMaxHP は、lowerMaxHP で下げた最大HPを元に戻す。戦闘が終わったら
// (勝ち・負け・逃げた)、経験値やセーブより先に必ず呼ぶ。
func (s *BattleScene) restoreMaxHP() {
	for i, base := range s.baseMaxHP {
		if base > 0 {
			s.game.PlayerMaxHP[i] = base
		}
	}
	s.baseMaxHP = [partySize]int{}
}

// applyEnemyStatEffects は、敵の技による敵の側の能力の上げ下げ。
func (s *BattleScene) applyEnemyStatEffects(slot int, effects []SkillEffect) {
	e := &s.enemies[slot]
	for _, ef := range effects {
		stats, isBuff, ok := effectStats(ef.Type)
		if !ok {
			continue
		}
		for _, st := range stats {
			if isBuff {
				e.Buffs = append(e.Buffs, Buff{Type: st, Percent: ef.Percent, Seconds: ef.Seconds})
			} else {
				e.Debuffs = append(e.Debuffs, Debuff{Type: st, Percent: ef.Percent, Seconds: ef.Seconds})
			}
		}
	}
}

// enemyCounterAttacks は、味方の攻撃(hits)を受けたカウンター状態の敵が、
// 攻撃した味方に反撃する。1回の行動につき1体1回。4人の合体攻撃と、味方の
// カウンターには反撃しない。
func (s *BattleScene) enemyCounterAttacks(hits []pendingPlayerHit) {
	p := s.waitingActor
	if p < 0 || p >= partySize {
		return
	}
	for _, hit := range hits {
		if hit.slot < 0 || hit.slot >= len(s.enemies) || hit.dmg <= 0 || s.game.PlayerHP[p] <= 0 {
			continue
		}
		if e := &s.enemies[hit.slot]; e.HP > 0 && e.CounterTimer > 0 {
			s.enemyCounterAttack(hit.slot, p)
		}
	}
}

// enemyCounterAttack は反撃の1発。技の威力と物・魔だけを使い、技の効果は付けない。
func (s *BattleScene) enemyCounterAttack(slot, p int) {
	power, element, name := 100, ElemPhysicalNone, "カウンター"
	if sk, ok := enemySkillTable[s.enemies[slot].CounterSkill]; ok {
		power, element, name = sk.Power, sk.Element, sk.Name
	}
	power = power * (100 + s.enemies[slot].CounterBonus) / 100

	// 前の敵の行動の効果が残っていても、反撃には付けない。
	s.pendingEnemySkill = EnemySkill{}
	s.pendingEnemySkillEffects = nil
	s.pendingEnemyKnockback = 0

	hit := pendingEnemyHit{target: p}
	if s.rollIsEvade(s.game.PlayerLuck[p]) {
		hit.evaded = true
	} else {
		hit.dmg = s.enemySkillDamageFrom(slot, power, element, p)
		hit.noDamage = hit.dmg <= 0
	}
	valid := s.rewindSnapshot.valid
	sounds := enemyHitSounds{skill: true}
	s.balance.use(tallyEnemy, s.enemies[slot].Name, tallyCounter)
	s.balance.damage(tallyEnemy, s.enemies[slot].Name, tallyCounter, s.applyEnemyHit(hit, &sounds))
	// 巻き戻しで戻すのは、敵の番の攻撃のまま。
	s.rewindSnapshot.valid = valid
	s.playEnemyHitSE(sounds)
	s.battleLog = name
	s.battleLogTimer = skillActionLogDuration
}
