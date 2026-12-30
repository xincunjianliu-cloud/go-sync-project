package main

import (
	"math/rand"
	"slices"
)

// spawnPartyPop と spawnEnemyPop は、ダメージや回復の数字を、その味方・敵の体の
// 上に出す。前に出たり戻ったりする間も、数字は一緒に動く。
func (s *BattleScene) spawnPartyPop(i int, pop DamagePop) {
	pop.X = partyBaseX + float64(i)*partyStepX + spriteFrameW/2
	pop.Y = partyBaseY + float64(i)*partyStepY + spriteFrameH*damagePopBodyRatio
	pop.SlideX = &s.readySlideX[i]
	s.spawnDamagePop(pop)
}

func (s *BattleScene) spawnEnemyPop(slot int, pop DamagePop) {
	x, y, w, h := s.enemyDrawRect(slot)
	pop.X, pop.Y = x+w/2, y+h*damagePopBodyRatio
	pop.SlideX = &s.enemies[slot].AttackOffsetX
	s.spawnDamagePop(pop)
}

// dodge は、味方iが攻撃をよけた動きと「MISS」を出す。
func (s *BattleScene) dodge(i int) {
	s.evadeOffsetX[i] = evadeDodgeShiftX
	s.spawnPartyPop(i, DamagePop{IsMiss: true})
}

func (s *BattleScene) executeRewind() {
	p := s.waitingActor
	s.game.Audio.PlaySEByKey("rewind")
	if s.lastCommandIndex[p] == cmdItem {
		s.lastCommandIndex[p] = cmdNormalAttack
	}
	s.consumeAllGaugePoints()
	s.rewindActive = true
	s.rewindTimer = 15.0
	s.rewindUsed = true

	if s.rewindSnapshot.valid {
		s.restoreRewindSnapshot()
		s.leaveWaitStance(p)
		s.showBattleLog("巻き戻し：直前攻撃をなかったことにした", battleLogDuration)
	} else {
		s.showBattleLog("巻き戻しを発動した", battleLogDuration)
	}
	s.rewindSnapshot = rewindSnapshot{}
	s.finishPlayerTurn(rewindReturnPosition)
}

func (s *BattleScene) captureRewindSnapshot() {
	snapshot := rewindSnapshot{
		playerHP:        s.game.PlayerHP,
		playerMaxHP:     s.game.PlayerMaxHP,
		baseMaxHP:       s.baseMaxHP,
		coverCount:      s.coverCount,
		counterTimer:    s.counterTimer,
		counterBonus:    s.counterBonus,
		guardHPPercent:  s.guardHPPercent,
		guardCount:      s.guardCount,
		sealTimer:       s.sealTimer,
		waitStance:      s.waitStance,
		waitOrder:       slices.Clone(s.waitOrder),
		waitCancelOrder: slices.Clone(s.waitCancelOrder),
		waitCancelHold:  s.waitCancelHold,
		deadWaitStuck:   s.deadWaitStuck,
		playerPose:      s.playerPose,
		playerAnimTimer: s.playerAnimTimer,
		playerFlash:     s.playerFlashTimer,
		evadeOffsetX:    s.evadeOffsetX,
		readySlideX:     s.readySlideX,
		returnDelay:     s.returnDelayTimer,
	}
	copy(snapshot.partyATB[:], s.atbGauge[:partySize])
	for i := range partySize {
		snapshot.playerBuffs[i] = slices.Clone(s.PlayerBuffs[i])
		snapshot.playerDebuffs[i] = slices.Clone(s.PlayerDebuffs[i])
	}
	s.rewindSnapshot = snapshot
}

// restoreRewindSnapshot は、控えておいた時点に戻す。控えの中身をそのまま使うので、
// 控えは1回しか使えない(executeRewindが、戻したあとに捨てる)。
func (s *BattleScene) restoreRewindSnapshot() {
	snapshot := s.rewindSnapshot
	s.game.PlayerHP = snapshot.playerHP
	s.game.PlayerMaxHP = snapshot.playerMaxHP
	s.baseMaxHP = snapshot.baseMaxHP
	s.coverCount = snapshot.coverCount
	s.counterTimer = snapshot.counterTimer
	s.counterBonus = snapshot.counterBonus
	s.guardHPPercent = snapshot.guardHPPercent
	s.guardCount = snapshot.guardCount
	s.sealTimer = snapshot.sealTimer
	s.waitStance = snapshot.waitStance
	s.waitOrder = snapshot.waitOrder
	s.waitCancelOrder = snapshot.waitCancelOrder
	s.waitCancelHold = snapshot.waitCancelHold
	s.deadWaitStuck = snapshot.deadWaitStuck
	s.playerPose = snapshot.playerPose
	s.playerAnimTimer = snapshot.playerAnimTimer
	s.playerFlashTimer = snapshot.playerFlash
	s.evadeOffsetX = snapshot.evadeOffsetX
	s.readySlideX = snapshot.readySlideX
	s.returnDelayTimer = snapshot.returnDelay
	copy(s.atbGauge[:partySize], snapshot.partyATB[:])
	s.PlayerBuffs = snapshot.playerBuffs
	s.PlayerDebuffs = snapshot.playerDebuffs
}

// rollNormalDamage は、味方pの「たたかう」がtargetの敵に与えるダメージ。bonusは
// カウンターの反撃で上がる威力(%)。
func (s *BattleScene) rollNormalDamage(p, target, bonus int) int {
	power := float64(100+s.gaugeAtkBonus()) * (1 + float64(bonus)/100)
	def := float64(s.effectiveEnemyDef(target, false))
	return s.enemyDamageTaken(target, s.rollDamage(float64(s.effectiveAtk(p)), power, def, 1, s.game.PlayerLuck[p]))
}

func (s *BattleScene) finishPlayerTurn(returnPos float64) {
	if s.waitingActor >= 0 && s.waitingActor < partySize {
		s.resetPlayerGaugeTo(s.waitingActor, returnPos)
	}
	s.waitingActor = -1
	if s.checkBattleEnd() {
		return
	}
	s.battlePhase = phaseATB
	s.tryStartNextActor()
}

func (s *BattleScene) cancelWaitAfterDeath() {
	s.waitCancelOrder = s.waitOrder
	s.waitOrder = nil
	for i := range partySize {
		if !s.waitStance[i] {
			continue
		}
		s.waitStance[i] = false
		if s.game.PlayerHP[i] <= 0 {
			s.atbGauge[i] = 0
			s.deadWaitStuck[i] = true
			continue
		}
		s.waitCancelHold[i] = 2.0
		s.startPose(i, poseIdle)
	}
	s.waitCancelNotice = true
}

// showWaitCancelNotice は、たいきが解けた知らせがまだなら出す。技の名前などが
// 出ている間と、敵の行動の途中(もう1回やる技)は、上書きし合わないように待つ。
func (s *BattleScene) showWaitCancelNotice() {
	if !s.waitCancelNotice || s.battleLogTimer > 0 || s.enemyIsActing || s.battlePhase == phaseBattleEnd {
		return
	}
	s.waitCancelNotice = false
	s.showBattleLog("味方が倒れたため連携待機が解除された", battleLogDuration)
}

func (s *BattleScene) othersAllInWaitStance(actor int) bool {
	for i := range partySize {
		if i != actor && !s.waitStance[i] {
			return false
		}
	}
	return true
}

func (s *BattleScene) enterWaitStance(actor int) {
	s.waitStance[actor] = true
	s.atbGauge[actor] = atbMax
	if !slices.Contains(s.waitOrder, actor) {
		s.waitOrder = append(s.waitOrder, actor)
	}
}

// leaveWaitStance は actor のたいきだけを解く。巻き戻しで、たいきしていた時点に
// 戻った本人に使う。巻き戻しをした人はゴールから下がるので、たいきのままだと
// ゲージが進まず、番が回ってこなくなる。
func (s *BattleScene) leaveWaitStance(actor int) {
	s.waitStance[actor] = false
	s.waitCancelHold[actor] = 0
	s.waitOrder = slices.DeleteFunc(s.waitOrder, func(a int) bool { return a == actor })
}

// fireWaitSynergy fires the 4-person synergy attack (waitAttack) on
// s.targetIndex, or on every enemy, once every party member is in wait
// stance. Its power applies to the four members' attack added together.
func (s *BattleScene) fireWaitSynergy() {
	data := waitAttack
	isAll := data.Target == TargetAll
	magic := !data.usesPhysical()
	power := float64(data.powerAt(s.tgLevel(), isAll) + s.gaugeAtkBonus())
	knockback := data.knockbackAt(s.tgLevel())

	atk := 0
	luck := 0
	for i := range partySize {
		if magic {
			atk += s.effectiveMagicAtk(i)
		} else {
			atk += s.effectiveAtk(i)
		}
		luck += s.game.PlayerLuck[i]
	}

	s.pendingSynergy = false
	s.balance.use(tallyParty, tallyWholeParty, tallyWaitAttack)
	anyHit, anyCrit := false, false
	for _, slot := range s.enemyTargetsForAttack(isAll) {
		def := s.effectiveEnemyDef(slot, magic)
		mult := elementalDamageMultiplier(data.Element, s.enemies[slot].ElementResist)
		dmg := s.enemyDamageTaken(slot, s.rollDamage(float64(atk), power, float64(def), mult, luck))
		if dmg <= 0 {
			s.showEnemyInvincible(slot)
			s.game.Audio.PlaySEByKey("guard")
			continue
		}
		anyHit = true
		anyCrit = anyCrit || s.lastRollWasCrit
		s.balance.damage(tallyParty, tallyWholeParty, tallyWaitAttack, min(dmg, s.enemies[slot].HP))
		s.applyDamageToEnemySlot(slot, dmg)
		s.spawnEnemyPop(slot, DamagePop{
			Value:  dmg,
			IsCrit: s.lastRollWasCrit,
			IsWeak: mult > 1,
		})
		if s.enemies[slot].HP > 0 {
			s.applySkillEffects(data.Effects, true, slot, isAll)
			if knockback > 0 {
				s.reduceAtb(true, slot, knockback)
			}
		}
	}
	s.addGaugePoint(data.GaugePoint)
	// 何体に当たっても音は1回だけ。
	s.playAttackHitSE(anyHit, anyCrit)

	s.triggerShake(hitTierSynergy)
	if s.checkBattleEnd() {
		return
	}

	for i := range partySize {
		s.waitStance[i] = false
		s.resetPlayerGaugeTo(i, data.ReturnPosition)
	}
	s.waitOrder = nil
	s.battlePhase = phaseATB
	s.waitingActor = -1
	s.tryStartNextActor()
}

func (s *BattleScene) alivePartyMembers() []int {
	var alive []int
	for i := range partySize {
		if s.game.PlayerHP[i] > 0 {
			alive = append(alive, i)
		}
	}
	return alive
}

func (s *BattleScene) rollEnemyAction() {
	aliveList := s.alivePartyMembers()
	if len(aliveList) == 0 {
		return
	}

	e := &s.enemies[s.actingEnemySlot]
	e.HitFlashTimer = spriteFlashDuration
	chosen := s.enemyChosenSkill
	s.enemyChosenSkill = 0
	if chosen >= 1 {
		skill := e.Skills[chosen-1]
		if s.enemyRepeating {
			// 2回目からは、もう繰り返さない。
			s.enemyRepeating = false
		} else if skill.Repeat {
			s.enemyRepeatSkill = chosen
		}
		s.rollEnemySkill(skill, aliveList)
		return
	}

	s.rollEnemyNormalAttack(aliveList)
}

// chooseEnemyAction は構えに入った敵が技を使うか通常攻撃かを決める。
// 技なら構えの最初にため音を鳴らし、当たる音(構えの0.4秒あと)と離す。
func (s *BattleScene) chooseEnemyAction() {
	s.enemyChosenSkill = 0
	s.enemyRepeatSkill = 0
	s.enemyRepeating = false
	e := &s.enemies[s.actingEnemySlot]
	e.AllyHurt = slices.ContainsFunc(s.aliveEnemyIndices(), func(i int) bool {
		return i != s.actingEnemySlot && s.enemies[i].HP < s.enemies[i].MaxHP
	})
	s.enemyChosenSkill = pickEnemySkill(e, rand.Intn)
	e.LastSkill = s.enemyChosenSkill
	if s.enemyChosenSkill > 0 {
		s.game.Audio.PlaySEByKey("skill_charge")
	}
}

// startEnemyRepeat は「もう1回この技をやる」技の2回目の構えに入る。
// 入ったらtrue。敵が倒れた・味方が全滅したときは入らない。
func (s *BattleScene) startEnemyRepeat() bool {
	chosen := s.enemyRepeatSkill
	s.enemyRepeatSkill = 0
	if chosen == 0 || s.enemies[s.actingEnemySlot].HP <= 0 || len(s.alivePartyMembers()) == 0 {
		return false
	}
	s.standUpParty()
	s.enemyChosenSkill = chosen
	s.enemyRepeating = true
	s.enemyWindupTimer = enemyWindupDuration
	s.game.Audio.PlaySEByKey("skill_charge")
	return true
}

func (s *BattleScene) rollEnemyNormalAttack(aliveList []int) {
	s.captureRewindSnapshot()
	target := s.coverRedirect(aliveList[rand.Intn(len(aliveList))])

	s.pendingEnemySkill = EnemySkill{}
	s.pendingEnemySkillName = ""
	s.pendingEnemySkillEffects = nil
	s.pendingEnemyKnockback = 0
	s.pendingEnemyIsAll = false
	s.enemyActionReturnPosition = enemyNormalAttackReturnPosition

	if s.rollIsEvade(target) {
		s.pendingEnemyHits = []pendingEnemyHit{{target: target, evaded: true}}
		s.pendingEnemyHitTier = hitTierNone
	} else {
		dmg := s.rollEnemyDamage(s.actingEnemySlot, 100, ElemPhysicalNone, target)
		s.pendingEnemyHits = []pendingEnemyHit{{target: target, dmg: dmg}}
		s.pendingEnemyHitTier = hitTierWeak
	}
	s.beginEnemyHitStop()
}

func (s *BattleScene) rollEnemySkill(skill EnemySkill, aliveList []int) {
	s.captureRewindSnapshot()
	var targets []int
	switch {
	case !skill.touchesParty():
		// 自分や敵全体に使う技・何も起きない技は、誰も狙わない。
	case skill.Target == TargetAll:
		targets = aliveList
	default:
		targets = []int{s.coverRedirect(aliveList[rand.Intn(len(aliveList))])}
	}

	s.pendingEnemySkill = skill
	s.pendingEnemySkillName = skill.Name
	s.pendingEnemySkillEffects = skill.Effects
	s.pendingEnemyKnockback = skill.Knockback
	s.pendingEnemyIsAll = skill.Target == TargetAll
	s.enemyActionReturnPosition = skill.ReturnPosition

	s.pendingEnemyHits = nil
	s.pendingEnemyHitTier = hitTierNone
	for _, target := range targets {
		if s.rollIsEvade(target) {
			s.pendingEnemyHits = append(s.pendingEnemyHits, pendingEnemyHit{target: target, evaded: true})
			continue
		}
		dmg := s.rollEnemyDamage(s.actingEnemySlot, skill.Power, skill.Element, target)
		if skill.HPToOne {
			dmg = s.game.PlayerHP[target] - 1
		}
		s.pendingEnemyHits = append(s.pendingEnemyHits, pendingEnemyHit{target: target, dmg: dmg, noDamage: dmg <= 0})
		if dmg > 0 {
			s.pendingEnemyHitTier = hitTierStrong
		}
	}
	s.beginEnemyHitStop()
}

func (s *BattleScene) beginEnemyHitStop() {
	switch s.pendingEnemyHitTier {
	case hitTierNone:
		s.enemyHitStopTimer = 0
		s.applyEnemyPendingHits()
	case hitTierWeak:
		s.enemyHitStopTimer = hitStopWeak
	default:
		s.enemyHitStopTimer = hitStopStrong
	}
}

func (s *BattleScene) applyEnemyPendingHits() {
	s.rewindSnapshot.valid = false
	// 全体攻撃でも音はそれぞれ1回だけ鳴らす。
	sounds := enemyHitSounds{skill: s.pendingEnemySkillName != ""}
	enemyName, action := s.enemies[s.actingEnemySlot].Name, s.pendingEnemySkillName
	if action == "" {
		action = tallyEnemyNormal
	}
	s.balance.use(tallyEnemy, enemyName, action)
	dealt := 0
	for _, hit := range s.pendingEnemyHits {
		dmg := s.applyEnemyHit(hit, &sounds)
		dealt += dmg
		if dmg > 0 && s.game.PlayerHP[hit.target] > 0 && s.counterTimer[hit.target] > 0 {
			s.counterAttack(hit.target, s.actingEnemySlot)
		}
	}
	s.balance.damage(tallyEnemy, enemyName, action, dealt)
	s.applyEnemyPartyEffects(&sounds)
	s.applyEnemySkillToEnemies(s.pendingEnemySkill, s.actingEnemySlot, dealt)
	s.pendingEnemySkill = EnemySkill{}
	// かばう's buffs stay through the last covered hit, then go.
	for i := range partySize {
		if s.coverCount[i] <= 0 {
			s.PlayerBuffs[i] = withoutCoverBuffs(s.PlayerBuffs[i])
		}
	}

	s.triggerShake(s.pendingEnemyHitTier)
	s.playEnemyHitSE(sounds)

	if s.pendingEnemySkillName != "" {
		s.showBattleLog(s.pendingEnemySkillName, skillActionLogDuration)
	} else {
		s.showBattleLog("", silentActionLogDuration)
	}
	s.enemyActionWaitTimer = enemyActionDuration

	s.waitingActor = -1
	s.checkBattleEnd()
}

// applyEnemyHit は敵の攻撃1発を味方1人に当て、与えたダメージを返す(よけた・
// 無敵で防いだときは0)。起きたことを sounds に書き足す。弱体・ノックバック・
// 金縛りは、出している技(pendingEnemy...)のものを付ける。
func (s *BattleScene) applyEnemyHit(hit pendingEnemyHit, sounds *enemyHitSounds) int {
	target := hit.target

	if hit.evaded {
		sounds.evade = true
		s.dodge(target)
		return 0
	}
	if s.tryGuard(target, hit.dmg) {
		sounds.guard = true
		s.spawnPartyPop(target, DamagePop{IsMiss: true, Label: "無敵"})
		return 0
	}

	s.rewindSnapshot.valid = true

	dealt := 0
	if !hit.noDamage {
		dealt = min(hit.dmg, max(s.game.PlayerHP[target], 0))
		wasAlive := s.game.PlayerHP[target] > 0
		s.game.PlayerHP[target] -= hit.dmg
		sounds.hit = sounds.hit || hit.dmg > 0
		sounds.down = sounds.down || (wasAlive && s.game.PlayerHP[target] <= 0)

		s.spawnPartyPop(target, DamagePop{Value: hit.dmg})
		s.playerFlashTimer[target] = spriteFlashDuration
		if s.game.PlayerHP[target] > 0 {
			s.startPose(target, poseDamage)
		} else {
			s.game.PlayerHP[target] = 0
			s.coverCount[target] = 0
			s.counterTimer[target] = 0
			s.sealTimer[target] = 0

			if slices.Contains(s.waitStance[:], true) {
				s.cancelWaitAfterDeath()
			}
		}
	}

	// 倒れた味方には弱体もノックバックも付けない(生き返ったときに残らないように)。
	if s.game.PlayerHP[target] <= 0 {
		return dealt
	}
	if percent := s.pendingEnemySkill.MaxHPPercent; percent > 0 {
		s.lowerMaxHP(target, percent)
		s.spawnPartyPop(target, DamagePop{IsMiss: true, Label: "最大HP減"})
		sounds.debuff = true
	}
	if len(s.pendingEnemySkillEffects) > 0 || s.pendingEnemyKnockback > 0 {
		s.applySkillEffects(s.pendingEnemySkillEffects, false, target, s.pendingEnemyIsAll)
		if s.pendingEnemyKnockback > 0 {
			s.reduceAtb(false, target, s.pendingEnemyKnockback)
		}
		sounds.debuff = true
	}
	if sec := s.pendingEnemySkill.SealSeconds; sec > 0 {
		s.sealTimer[target] = sec
		s.spawnPartyPop(target, DamagePop{IsMiss: true, Label: "金縛り"})
		sounds.debuff = true
	}
	return dealt
}

func (s *BattleScene) checkBattleEnd() bool {
	// 敵の自爆で敵も味方も全滅したら、負けにする。
	if s.allEnemiesDead() && (s.isWon || len(s.alivePartyMembers()) > 0) {
		if !s.isWon {
			s.restoreMaxHP()
			s.balance.finish(s, balanceWon)
			if idx, ok := bossIndexFromEnemyType(s.enemyType); ok {
				s.game.BossDefeatedFlags[idx] = true
				s.game.UpdateObjective()
			}

			for i := range partySize {
				s.expStartEXP[i] = s.game.PlayerEXP[i]
				s.drawPlayerLv[i] = s.game.PlayerLv[i]
				s.drawPlayerMaxEXP[i] = s.game.PlayerNextEXP[i]
			}

			totalExp := s.totalBattleExp()
			for i := range partySize {
				if s.game.PlayerLv[i] < maxPlayerLevel {
					s.game.PlayerEXP[i] += totalExp
				}
				for s.game.PlayerLv[i] < maxPlayerLevel && s.game.PlayerEXP[i] >= s.game.PlayerNextEXP[i] {
					s.game.PlayerEXP[i] -= s.game.PlayerNextEXP[i]
					s.game.PlayerLv[i]++

					s.game.ApplyLevelUpGrowth(i)

					if s.game.PlayerLv[i] >= maxPlayerLevel {
						s.game.PlayerEXP[i] = 0
						s.game.PlayerNextEXP[i] = 0
					} else {
						s.game.PlayerNextEXP[i] = PlayerExpToNextByLevel[s.game.PlayerLv[i]-1]
					}
				}
			}

			totalSP := s.totalEnemySP()
			for i := range partySize {
				s.game.PlayerSP[i] += totalSP
			}

			s.earnedItems = nil
			for ei := range s.enemies {
				for _, drop := range s.enemies[ei].Drops {
					if !rollPercent(drop.Percent) {
						continue
					}
					qty := drop.rollCount()
					s.game.AddItem(drop.ItemID, qty)
					name := drop.ItemID
					if def, ok := GetItemDef(drop.ItemID); ok {
						name = def.Name
					}
					s.earnedItems = addEarnedItem(s.earnedItems, name, qty)
				}
			}

			for i := range s.enemies {
				if s.enemies[i].HP <= 0 && s.enemies[i].DeathPhase == 0 {
					s.enemies[i].DeathPhase = 1
					s.enemies[i].DeathTimer = 0.0
					s.enemies[i].Alpha = 1.0
				}
			}
			s.isWon = true
		}
		// 反撃で倒したときは、敵の行動の待ち時間が切れたところで段階が戻って
		// からもう一度ここに来るので、勝った後でも必ず終わりの段階にする。
		s.battlePhase = phaseBattleEnd
		return true
	}

	if len(s.alivePartyMembers()) == 0 {
		if s.battlePhase != phaseBattleEnd {
			// 全滅は効果音ではなく曲を切り替えて伝える。
			s.game.Audio.FadeOutThenPlay(bgmGameOver, gameOverBGMFadeOut, 0)
		}
		s.restoreMaxHP()
		s.balance.finish(s, balanceLost)
		s.gameOverIdx = 0
		s.isWon = false
		s.battlePhase = phaseBattleEnd
		s.showBattleLog("全滅した…", gameOverMessageDuration)
		s.damagePops = nil
		return true
	}
	return false
}

func (s *BattleScene) restoreDefeatedPartyHP() {
	for i := range partySize {
		if s.game.PlayerHP[i] <= 0 {
			s.game.PlayerHP[i] = 1
		}
	}
}

func (s *BattleScene) exitBattleToField() {
	s.restoreDefeatedPartyHP()
	field := NewRoomSceneAfterBattle(s.game, s.originMap, s.originX, s.originY, s.originDir)
	if idx, ok := bossIndexFromEnemyType(s.enemyType); ok {
		field.justDefeatedBoss = idx + 1
	}
	if !s.game.SeenSkillUpgradeTutorial && partyHasEnoughSPToUpgrade(s.game) {
		s.game.SeenSkillUpgradeTutorial = true
		field.skillUpgradeTutorialActive = true
	}
	if s.talk != nil {
		field.resumeTalk(s.talk)
	}
	s.game.ChangeSceneWithFade(field, 0.5)
}

// partyHasEnoughSPToUpgrade reports whether any party member can afford to
// upgrade one of their unlocked skills, i.e. whether skill enhancement in
// the menu has just become possible.
func partyHasEnoughSPToUpgrade(game *Game) bool {
	for i := range partySize {
		for j := range game.CharacterSkills(i) {
			if game.IsSkillUnlocked(i, j) && game.CanUpgradeSkill(i, j) {
				return true
			}
		}
	}
	return false
}

func (s *BattleScene) enemyTargetsForAttack(isAll bool) []int {
	if isAll {
		return s.aliveEnemyIndices()
	}
	return []int{s.livingEnemyTarget(s.targetIndex)}
}

// livingEnemyTarget は、lastの敵が生きていればその敵、そうでなければ、生きている
// 敵の中でいちばん前の敵。
func (s *BattleScene) livingEnemyTarget(last int) int {
	return firstValidTarget(last, len(s.enemies), func(i int) bool { return s.enemies[i].HP > 0 })
}

func (s *BattleScene) updateTargetSelect() {
	p := s.waitingActor

	// Up/down moves through the alive enemies only. For skills that can hit
	// everyone (and only while more than one enemy is alive), the shortcut
	// key switches to the "全体" box (targetIndex == maxEnemies) - the same
	// way heal/item target selection does. Forced-all skills stay on it.
	singles := s.aliveEnemyIndices()
	if s.currentTargetIsForcedAll() {
		singles = nil
	}
	allIdx := -1
	if s.currentTargetAllowsAll() {
		allIdx = maxEnemies
	}
	if moveTargetCursor(&s.targetIndex, menuStepY(), menuPressX(), singles, allIdx) {
		s.game.Audio.PlaySEByKey("cursor")
	}

	tappedIdx, tappedOk := s.hitTestEnemyTarget()
	tapped := tapArmSelectOrConfirm(tappedIdx, tappedOk, &s.targetIndex, &s.tapArmed, s.game.Audio)

	hadTouch := len(justPressedTouchPoints()) > 0
	if isEscapePressed() || (hadTouch && !tappedOk) {
		s.game.Audio.PlaySEByKey("cancel")
		s.pendingSynergy = false
		if s.pendingSkill >= 1 {
			s.battlePhase = phaseSkillMenu
		} else {
			s.battlePhase = phasePlayerMenu
		}
		return
	}

	if !isConfirmKeyPressed() && !tapped {
		return
	}
	rememberTarget(&s.lastEnemyTarget[p], s.targetIndex, maxEnemies)

	switch {
	case s.pendingSynergy:
		s.enterWaitStance(p)
		s.fireWaitSynergy()
	case s.pendingSkill >= 1:
		s.executeAttackSkill(p)
	default:
		s.executeNormalAttack(p)
	}
}

// executeAttackSkill は、pが選んでいる攻撃技(s.pendingSkill)を、
// s.targetIndexの敵(maxEnemiesなら全員)に出す。
func (s *BattleScene) executeAttackSkill(p int) {
	skillIdx := s.pendingSkill - 1
	name := s.game.CharacterSkills(p)[skillIdx].Name
	data, _ := s.pendingSkillData()
	isAll := s.currentAttackIsAllTarget()
	targets := s.enemyTargetsForAttack(isAll)

	s.attackAnimType = animSkill
	s.actionRow[p], s.actionFrames[p] = s.skillSpriteAnim(p, skillIdx)
	s.startSkillSE(p, skillIdx)

	rollHits := func(scan bool) []pendingPlayerHit {
		var hits []pendingPlayerHit
		for _, slot := range targets {
			dmg := s.rollSkillDamage(p, data, isAll, slot)
			hits = append(hits, pendingPlayerHit{slot: slot, dmg: dmg, crit: s.lastRollWasCrit, weak: s.hitsWeakness(slot, data.Element), nonLethal: data.NonLethal, scan: scan})
		}
		return hits
	}
	s.pendingPlayerHits, s.pendingPlayerHits2 = rollHits(data.Scan), nil
	if s.rewindActive {
		s.pendingPlayerHits2 = rollHits(false)
	}

	s.game.PlayerMP[p] -= s.effectiveMPCost(data.MPCost)
	s.balance.use(tallyParty, PlayerNames[p], name)
	s.showBattleLog(name, skillActionLogDuration)

	knockback := data.knockbackAt(s.tgLevel())
	for _, slot := range targets {
		if s.enemyInvincible(slot) {
			continue
		}
		s.applySkillEffects(data.Effects, true, slot, isAll)
		if s.rewindActive {
			s.applySkillEffects(data.Effects, true, slot, isAll)
		}
		if knockback > 0 {
			s.reduceAtb(true, slot, knockback)
		}
	}
	s.applyExtraEffects(data.Effects, p)
	s.pendingDrainPercent = data.DrainPercent
	s.pendingDrainMax = data.DrainMax
	s.pendingDrainActor = p
	s.addGaugePoint(data.GaugePoint)
	s.beginAttack(p)
}

// beginAttack は、pの攻撃のアニメを始める。終わると、決めておいたダメージ
// (pendingPlayerHits)が当たる。
func (s *BattleScene) beginAttack(p int) {
	s.activeAttacker = p
	s.attackPhaseTimer = 0.0
	s.hitStopTimer = 0.0
	s.battlePhase = phaseATB
}

// executeNormalAttack は、pの「たたかう」をs.targetIndexの敵に出す
// (その敵が倒れていれば、いちばん前の敵に)。
func (s *BattleScene) executeNormalAttack(p int) {
	s.attackAnimType = animNormal
	s.balance.use(tallyParty, PlayerNames[p], tallyNormalAttack)
	s.pendingDrainPercent = 0
	target := s.livingEnemyTarget(s.targetIndex)
	rollHits := func() []pendingPlayerHit {
		dmg := s.rollNormalDamage(p, target, 0)
		return []pendingPlayerHit{{slot: target, dmg: dmg, crit: s.lastRollWasCrit}}
	}
	s.pendingPlayerHits, s.pendingPlayerHits2 = rollHits(), nil
	if s.rewindActive {
		s.pendingPlayerHits2 = rollHits()
	}
	s.showBattleLog("", silentActionLogDuration)
	s.addGaugePoint(normalAttackGaugePoint)
	s.beginAttack(p)
}

// pendingSkillData is the level data of the skill s.pendingSkill at the
// level the acting party member picked for it.
func (s *BattleScene) pendingSkillData() (SkillLevelData, bool) {
	p := s.waitingActor
	if p < 0 || p >= partySize || s.pendingSkill < 1 {
		return SkillLevelData{}, false
	}
	skillIdx := s.pendingSkill - 1
	levels := s.game.CharacterSkills(p)[skillIdx].Levels
	return levels[max(s.lastSkillLevel[p][skillIdx], 1)-1], true
}

// allyTargetValid reports whether party member i can receive data: fallen
// members for revives, living ones for everything else.
func (s *BattleScene) allyTargetValid(data SkillLevelData, i int) bool {
	if data.ReviveHPPercent > 0 {
		return s.game.PlayerHP[i] <= 0
	}
	return s.game.PlayerHP[i] > 0
}

func (s *BattleScene) allyAllTargets(data SkillLevelData) []int {
	var targets []int
	for i := range partySize {
		if s.allyTargetValid(data, i) {
			targets = append(targets, i)
		}
	}
	return targets
}

// allyTargetOptions lists the healTargetIndex values the cursor can move
// between for data: the party members who can receive it unless the skill
// always hits everyone, plus the "全員" row (partySize) when the skill can.
func (s *BattleScene) allyTargetOptions(data SkillLevelData) []int {
	return partyTargetOptions(data.Target, func(i int) bool { return s.allyTargetValid(data, i) })
}

func (s *BattleScene) updateHealTargetSelect() {
	p := s.waitingActor
	data, ok := s.pendingSkillData()
	if !ok {
		s.battlePhase = phaseSkillMenu
		return
	}

	if singles, all := splitAllTarget(s.allyTargetOptions(data)); moveTargetCursor(&s.healTargetIndex, menuStepY(), menuPressX(), singles, all) {
		s.game.Audio.PlaySEByKey("cursor")
	}

	tappedIdx, tappedOk := s.hitTestPartyTargets(data.Target != TargetSingle)
	if tappedOk && data.Target == TargetAll {
		tappedIdx = partySize
	}
	tapped := tapArmSelectOrConfirm(tappedIdx, tappedOk, &s.healTargetIndex, &s.tapArmed, s.game.Audio)

	hadTouch := len(justPressedTouchPoints()) > 0
	if isEscapePressed() || (hadTouch && !tappedOk) {
		s.game.Audio.PlaySEByKey("cancel")
		s.battlePhase = phaseSkillMenu
		return
	}
	if !isConfirmKeyPressed() && !tapped {
		return
	}
	if !s.executeAllySkill(p, data) {
		s.game.Audio.PlaySEByKey("error")
	}
}

// executeAllySkill は、pが選んでいる回復・補助の技(s.pendingSkill。中身はdata)を、
// s.healTargetIndexの味方(partySizeなら全員)に使う。使えなければfalse。
func (s *BattleScene) executeAllySkill(p int, data SkillLevelData) bool {
	skillIdx := s.pendingSkill - 1
	name := s.game.CharacterSkills(p)[skillIdx].Name
	cost := s.effectiveMPCost(data.MPCost)

	isAll := s.healTargetIndex == partySize
	targets := []int{s.healTargetIndex}
	if isAll {
		targets = s.allyAllTargets(data)
	} else if !s.allyTargetValid(data, s.healTargetIndex) {
		targets = nil
	}
	if len(targets) == 0 || s.game.PlayerMP[p] < cost {
		return false
	}
	s.balance.use(tallyParty, PlayerNames[p], name)
	rememberTarget(&s.lastHealTarget[p], s.healTargetIndex, partySize)
	// 回復・補助のアニメは自分が効果を受ける部分まで描かれているので、
	// 自分が対象に入っていない（他の味方だけに使った）時は1コマ目で止める。
	// 蘇生（再起の光）は自分にかからないので、いつも最後まで再生する。
	castRow, castFrames := s.skillSpriteAnim(p, skillIdx)
	if !slices.Contains(targets, p) && data.ReviveHPPercent == 0 {
		castFrames = 1
	}
	s.startCast(p, castRow, castFrames)
	s.startSkillSE(p, skillIdx)
	s.game.PlayerMP[p] -= cost

	mpHeal := 0
	if data.TGMPHealLevel > 0 && s.tgLevel() >= data.TGMPHealLevel {
		mpHeal = data.MPHealSingle
		if isAll {
			mpHeal = data.MPHealAll
		}
	}

	healAmount := s.skillHealAmount(p, data, isAll)
	for _, target := range targets {
		before := s.game.PlayerHP[target]
		if data.ReviveHPPercent > 0 {
			s.revivePlayer(target, data.ReviveHPPercent)
		}
		if data.IsHeal {
			s.applySkillHeal(target, healAmount, false)
		}
		if mpHeal > 0 {
			s.applySkillMPHeal(target, mpHeal)
		}
		if data.GuardHPPercent > 0 {
			s.guardHPPercent[target] = data.GuardHPPercent
			s.guardCount[target] = data.GuardCount
		}
		s.applySkillEffects(data.Effects, false, target, isAll)
		if s.rewindActive {
			if data.IsHeal {
				s.applySkillHeal(target, s.skillHealAmount(p, data, isAll), true)
			}
			s.applySkillEffects(data.Effects, false, target, isAll)
		}
		s.balance.heal(tallyParty, PlayerNames[p], name, s.game.PlayerHP[target]-before)
		if target != p {
			recvRow := spriteRowBuffRecv
			if data.IsHeal || data.ReviveHPPercent > 0 || mpHeal > 0 {
				recvRow = spriteRowHealRecv
			}
			s.startRecv(target, recvRow)
		}
	}
	s.applyExtraEffects(data.Effects, p)
	if isAll {
		name += "（全体）"
	}
	s.showBattleLog(name, battleLogDuration)
	s.addGaugePoint(data.GaugePoint)

	s.finishPlayerTurn(s.pendingActionReturnPosition())
	return true
}

// executeSelfSkill uses the pending TargetSelf skill (かばう, カウンター)
// on the acting party member right away.
func (s *BattleScene) executeSelfSkill() {
	p := s.waitingActor
	data, ok := s.pendingSkillData()
	if !ok {
		return
	}
	skillIdx := s.pendingSkill - 1
	name := s.game.CharacterSkills(p)[skillIdx].Name
	castRow, castFrames := s.skillSpriteAnim(p, skillIdx)
	s.startCast(p, castRow, castFrames)
	s.startSkillSE(p, skillIdx)
	s.game.PlayerMP[p] -= s.effectiveMPCost(data.MPCost)
	s.balance.use(tallyParty, PlayerNames[p], name)

	if data.CoverCount > 0 {
		s.coverCount[p] = data.CoverCount
		s.PlayerBuffs[p] = withoutCoverBuffs(s.PlayerBuffs[p])
		for _, e := range data.Effects {
			stats, isBuff, ok := effectStats(e.Type)
			if !ok || !isBuff || e.To != EffectToTarget {
				continue
			}
			for _, st := range stats {
				s.PlayerBuffs[p] = append(s.PlayerBuffs[p], Buff{Type: st, Percent: e.Percent, Cover: true})
			}
		}
	} else {
		s.applySkillEffects(data.Effects, false, p, false)
	}
	s.applyExtraEffects(data.Effects, p)
	if data.CounterSeconds > 0 {
		s.counterTimer[p] = data.CounterSeconds
		s.counterBonus[p] = data.CounterBonus
	}

	s.showBattleLog(name, battleLogDuration)
	s.addGaugePoint(data.GaugePoint)

	s.finishPlayerTurn(s.pendingActionReturnPosition())
}

// revivePlayer brings fallen party member i back with percent% of max HP.
func (s *BattleScene) revivePlayer(i, percent int) {
	if s.game.PlayerHP[i] > 0 {
		return
	}
	hp := max(s.game.PlayerMaxHP[i]*percent/100, 1)
	s.game.PlayerHP[i] = hp
	s.returnRevivedToTimeline(i, 0)
	s.spawnPartyPop(i, DamagePop{Value: hp, IsHeal: true})
}

// returnRevivedToTimeline は、生き返った味方 i を立たせて、行動順の gauge の位置に
// 戻す(技とアイテムの両方から使う)。たいき中に倒れた味方は、これをしないと
// 行動順のアイコンが左端に止まったままになる。
func (s *BattleScene) returnRevivedToTimeline(i int, gauge float64) {
	s.deadWaitStuck[i] = false
	s.placeOnTimeline(i, gauge)
	s.startPose(i, poseIdle)
}

// applySkillMPHeal restores amount MP to target (capped at max MP) and
// shows it (after the HP heal popup, if there is one).
func (s *BattleScene) applySkillMPHeal(target, amount int) {
	s.game.PlayerMP[target] = min(s.game.PlayerMP[target]+amount, s.game.PlayerMaxMP[target])
	s.spawnPartyPop(target, DamagePop{Value: amount, Timer: -0.12, IsHeal: true, IsMP: true})
}

// coverRedirect returns the party member who takes a single-target enemy
// attack aimed at target: a living ally with かばう charges left (spending
// one), or target itself.
func (s *BattleScene) coverRedirect(target int) int {
	for c := range partySize {
		if c == target || s.coverCount[c] <= 0 || s.game.PlayerHP[c] <= 0 {
			continue
		}
		s.coverCount[c]--
		return c
	}
	return target
}

// tryGuard spends one 守りの祈り charge on target if dmg would leave them at
// or below the guard's HP threshold, reporting whether the hit is nullified.
func (s *BattleScene) tryGuard(target, dmg int) bool {
	if dmg <= 0 || s.guardCount[target] <= 0 {
		return false
	}
	threshold := s.game.PlayerMaxHP[target] * s.guardHPPercent[target] / 100
	if s.game.PlayerHP[target]-dmg > threshold {
		return false
	}
	s.guardCount[target]--
	return true
}

// playAttackHitSE はカウンター・合体攻撃が敵に当たった音を鳴らす。会心なら
// 当たった音の代わりに会心の音だけを鳴らす（重ねない）。スキルはアニメーションの
// コマごとの音（skill_sound.go）に任せるので、ここは通らない。
func (s *BattleScene) playAttackHitSE(hit, crit bool) {
	if crit {
		s.game.Audio.PlaySEByKey("critical")
	} else if hit {
		s.game.Audio.PlaySEByKey("attack_hit")
	}
}

// gameOverBGMFadeOut は全滅したとき、戦闘の曲を消していく秒数。消えきったら
// 全滅の曲(bgmGameOver)が始まる。
const gameOverBGMFadeOut = 1.0

// enemyHitSounds は敵の攻撃1回ぶんで起きたこと(全体攻撃なら誰か1人でも)。
type enemyHitSounds struct {
	hit, guard, down, evade, debuff bool
	// skill は通常攻撃ではなく技だったこと。当たった音に重い音を重ねる。
	skill bool
}

// playEnemyHitSE は敵の攻撃1回ぶんの音を鳴らす。当たった・ガード・よけた・
// 弱体の音はそれぞれ1回。誰かが倒れたら倒れた音も重ねるが、全滅したときは
// 曲の切り替え(checkBattleEnd)で伝えるので、倒れた音は鳴らさない。
func (s *BattleScene) playEnemyHitSE(e enemyHitSounds) {
	if e.hit {
		s.game.Audio.PlaySEByKey("party_hit")
		if e.skill {
			s.game.Audio.PlaySEByKey("skill_blast")
		}
	}
	if e.guard {
		s.game.Audio.PlaySEByKey("guard")
	}
	if e.evade {
		s.game.Audio.PlaySEByKey("evade")
	}
	if e.debuff {
		s.game.Audio.PlaySEByKey("debuff")
	}
	if e.down && len(s.alivePartyMembers()) > 0 {
		s.game.Audio.PlaySEByKey("party_down")
	}
}

// counterAttack answers an enemy hit on party member p (in カウンター stance)
// with a normal attack on the enemy in slot.
func (s *BattleScene) counterAttack(p, slot int) {
	if s.enemies[slot].HP <= 0 {
		return
	}
	dmg := s.rollNormalDamage(p, slot, s.counterBonus[p])
	if dmg <= 0 {
		s.showEnemyInvincible(slot)
		return
	}
	crit := s.lastRollWasCrit
	s.playAttackHitSE(true, crit)
	s.balance.use(tallyParty, PlayerNames[p], tallyCounter)
	s.balance.damage(tallyParty, PlayerNames[p], tallyCounter, min(dmg, s.enemies[slot].HP))
	s.applyDamageToEnemySlot(slot, dmg)
	s.spawnEnemyPop(slot, DamagePop{Value: dmg, Timer: -0.2, IsCrit: crit})
}

// applySkillHeal はtargetのHPを最大HPを上限にamount回復し、回復量を表示する。
// secondは巻き戻し中の2回目の回復で、少し遅れて出す。
func (s *BattleScene) applySkillHeal(target, amount int, second bool) {
	s.game.PlayerHP[target] = min(s.game.PlayerHP[target]+amount, s.game.PlayerMaxHP[target])
	pop := DamagePop{Value: amount, IsHeal: true}
	if second {
		pop.Timer = -0.18
	}
	s.spawnPartyPop(target, pop)
}
