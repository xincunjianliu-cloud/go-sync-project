package main

import (
	"math"
	"math/rand"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// skillUnlockedByDrawLevel reports whether the level animation currently
// displayed for character i (s.drawPlayerLv[i]) has reached or passed a
// skill's UnlockLevel that wasn't already reached before this battle's
// level-up animation started (s.resultStartLevel[i]).
func (s *BattleScene) skillUnlockedByDrawLevel(i int) bool {
	for _, sk := range s.game.CharacterSkills(i) {
		if sk.UnlockLevel > s.resultStartLevel[i] && sk.UnlockLevel <= s.drawPlayerLv[i] {
			return true
		}
	}
	return false
}

// spawnDamagePop は数字を1つ出す。同じ相手に前の数字が出たばかりなら、
// damagePopGap秒だけ後にずらして同じ場所に出し、前の数字はそこで消す。
func (s *BattleScene) spawnDamagePop(pop DamagePop) {
	if pop.IsHeal {
		pop.Vy = healPopSpeed
	}
	last := -1
	for i, p := range s.damagePops {
		if p.SlideX == pop.SlideX && (last < 0 || p.Timer < s.damagePops[last].Timer) {
			last = i
		}
	}
	if last >= 0 {
		prev := &s.damagePops[last]
		pop.Timer = min(pop.Timer, prev.Timer-damagePopGap)
		prev.ReplacedAt = prev.Timer - pop.Timer
	}
	s.damagePops = append(s.damagePops, pop)
}

// updateDamagePops は数字の時間を進める。消えた数字を詰めながら同じ配列の上で
// 進める(毎フレーム作り直さない)。
func (s *BattleScene) updateDamagePops(dt float64) {
	activePops := s.damagePops[:0]
	for _, pop := range s.damagePops {
		pop.Timer += dt
		if pop.IsHeal && pop.Timer > 0 {
			pop.Vy *= math.Pow(0.05, dt)
			pop.Y += pop.Vy * dt
		}
		if pop.alpha() > 0 {
			activePops = append(activePops, pop)
		}
	}
	s.damagePops = activePops
}

// alpha は数字の濃さ(0〜1)。しばらくはっきり出てから消えていく。次の数字に
// 場所をゆずるときは、すぐに消える。まだ出ていない間(Timerが負)は1。
func (p DamagePop) alpha() float64 {
	a := 1.0
	if p.Timer > damagePopHoldTime {
		a = 1 - (p.Timer-damagePopHoldTime)/(damagePopLifetime-damagePopHoldTime)
	}
	if p.ReplacedAt > 0 && p.Timer > p.ReplacedAt {
		a = min(a, 1-(p.Timer-p.ReplacedAt)/damagePopReplaceFade)
	}
	return max(a, 0)
}

func (s *BattleScene) applyDebugCheats() {
	if !debugModeEnabled || s.balance.simulating() {
		return
	}
	if !ebiten.IsKeyPressed(ebiten.KeyShift) {
		return
	}

	switch {
	case inpututil.IsKeyJustPressed(ebiten.Key1):
		for i := range s.enemies {
			s.enemies[i].HP = 0
		}
		s.checkBattleEnd()

	case inpututil.IsKeyJustPressed(ebiten.Key2):
		s.game.PlayerHP, s.game.PlayerMP = s.game.PlayerMaxHP, s.game.PlayerMaxMP

	case inpututil.IsKeyJustPressed(ebiten.Key3):
		for i := range partySize {
			if s.game.PlayerHP[i] > 0 {
				s.game.PlayerHP[i] = 1
			}
		}

	case inpututil.IsKeyJustPressed(ebiten.Key4):
		for i := range s.enemies {
			s.enemies[i].Exp = 9999
		}

	case inpututil.IsKeyJustPressed(ebiten.Key5):
		s.game.PlayerMP = [partySize]int{}

	case inpututil.IsKeyJustPressed(ebiten.Key6):
		s.gaugeUnlocked = true
		s.addGaugePoint(gaugePoolMax)

	case inpututil.IsKeyJustPressed(ebiten.Key7):
		s.debugSetSkillLevels(MaxSkillLevel)
		s.showBattleLog("全スキルLv最大化（デバッグ）", battleLogDuration)

	case inpututil.IsKeyJustPressed(ebiten.Key8):
		for i := range partySize {
			s.game.PlayerSP[i] += 9999
		}
		s.showBattleLog("SP+9999（デバッグ）", battleLogDuration)

	case inpututil.IsKeyJustPressed(ebiten.Key9):
		for _, def := range ItemDatabase {
			s.game.AddItem(def.ID, 5)
		}
		s.showBattleLog("全アイテムを5個ずつ入手（デバッグ）", battleLogDuration)

	case inpututil.IsKeyJustPressed(ebiten.Key0):
		s.game.PlayerHP = [partySize]int{}
		s.checkBattleEnd()

	case inpututil.IsKeyJustPressed(ebiten.KeyB):
		if s.debugStatIconTest {
			s.PlayerBuffs, s.PlayerDebuffs = [partySize][]Buff{}, [partySize][]Debuff{}
			for i := range s.enemies {
				s.enemies[i].Buffs, s.enemies[i].Debuffs = nil, nil
			}
			s.debugStatIconTest = false
			s.showBattleLog("ステータスアイコンのテスト表示を解除（デバッグ）", battleLogDuration)
		} else {
			const testSeconds = 9999
			s.PlayerBuffs[0] = []Buff{{Type: StatAtk, Percent: 20, Seconds: testSeconds}}
			s.PlayerBuffs[1] = []Buff{
				{Type: StatAtk, Percent: 20, Seconds: testSeconds},
				{Type: StatDef, Percent: 20, Seconds: testSeconds},
			}
			s.PlayerDebuffs[1] = []Debuff{
				{Type: StatMat, Percent: 20, Seconds: testSeconds},
				{Type: StatMdf, Percent: 20, Seconds: testSeconds},
			}
			s.PlayerDebuffs[2] = []Debuff{{Type: StatDef, Percent: 20, Seconds: testSeconds}}
			s.PlayerBuffs[3] = []Buff{{Type: StatMdf, Percent: 20, Seconds: testSeconds}}
			s.PlayerDebuffs[3] = []Debuff{{Type: StatDef, Percent: 20, Seconds: testSeconds}}
			for i := range s.enemies {
				s.enemies[i].Buffs = slices.Clone(s.PlayerBuffs[i%partySize])
				s.enemies[i].Debuffs = slices.Clone(s.PlayerDebuffs[i%partySize])
			}
			s.debugStatIconTest = true
			s.showBattleLog("ステータスアイコンのテスト表示（デバッグ）", battleLogDuration)
		}

	case inpututil.IsKeyJustPressed(ebiten.KeyT):
		s.tutorialKind = battleTutorialKindBasics
		s.tutorialPage = 0
		s.tutorialActive = true

	case inpututil.IsKeyJustPressed(ebiten.KeyG):
		s.gaugeUnlocked = true
		s.tutorialKind = battleTutorialKindGauge
		s.tutorialPage = 0
		s.tutorialActive = true

	case inpututil.IsKeyJustPressed(ebiten.KeyK):
		s.debugSetSkillLevels(2)
		s.showBattleLog("全キャラのスキルLvを2に設定（デバッグ）", battleLogDuration)
	}
}

// debugSetSkillLevels は、全員の全部のスキルのレベルを lv にする(そこまで無い技は、いちばん上のレベル)。
func (s *BattleScene) debugSetSkillLevels(lv int) {
	for i := range partySize {
		for j, sk := range s.game.CharacterSkills(i) {
			s.game.PlayerSkillLv[i][j] = min(lv, len(sk.Levels))
		}
	}
}

// showBattleLog は、戦闘のメッセージの帯に text を seconds 秒出す。出ている間は、次の行動が始まらない。
func (s *BattleScene) showBattleLog(text string, seconds float64) {
	s.battleLog, s.battleLogTimer = text, seconds
}

// startPose は、味方iを姿poseにして、アニメを最初から流す。
func (s *BattleScene) startPose(i, pose int) {
	s.playerPose[i] = pose
	s.playerAnimTimer[i] = 0
}

// setPose は、味方iがまだ姿poseでなければ、その姿にする。
func (s *BattleScene) setPose(i, pose int) {
	if s.playerPose[i] != pose {
		s.startPose(i, pose)
	}
}

// standUpParty は、倒れていない味方を全員、ふつうに立っている姿に戻す。
func (s *BattleScene) standUpParty() {
	for i := range partySize {
		if s.playerPose[i] != poseDead {
			s.startPose(i, poseIdle)
		}
	}
}

// showResultLevelUp はリザルト画面の表示上のレベルを1つ上げ、経験値バーを空にする。
func (s *BattleScene) showResultLevelUp(i int) {
	s.drawPlayerLv[i]++
	s.game.Audio.PlaySEByKey("level_up")
	if s.drawPlayerLv[i] == s.game.PlayerLv[i] {
		s.drawPlayerMaxEXP[i] = s.game.PlayerNextEXP[i]
	} else {
		s.drawPlayerMaxEXP[i] = PlayerExpToNextByLevel[s.drawPlayerLv[i]-1]
	}
	s.drawPlayerEXP[i] = 0
	s.drawPlayerEXPF[i] = 0
}

func (s *BattleScene) triggerShake(tier hitTier) {
	switch tier {
	case hitTierNone:
		return
	case hitTierWeak:
		s.shakeType = 2
		s.shakeTimer = 0.2
		s.shakeMaxDur = 0.2
		s.shakePower = 5.0
	case hitTierStrong:
		s.shakeType = 3
		s.shakeTimer = 0.6
		s.shakeMaxDur = 0.6
		s.shakePower = 16.0
	case hitTierSynergy:
		s.shakeType = 3
		s.shakeTimer = 0.6
		s.shakeMaxDur = 0.8
		s.shakePower = 16.0
	}
}

func (s *BattleScene) Update(dt float64) Scene {
	if s.balance != nil {
		return s.balance.update(s, dt)
	}
	return s.step(dt)
}

// step は戦闘をdt秒進める。
func (s *BattleScene) step(dt float64) Scene {
	s.applyDebugCheats()
	s.balance.tick(s, dt)

	s.gaugeColorAnimTimer += dt
	s.updateEnemyDeath(dt)
	s.updateSkillSE(dt)
	for i := range s.enemies {
		targetOffset := 0.0
		if s.enemyIsActing && i == s.actingEnemySlot {
			targetOffset = actionStepX
		}
		s.enemies[i].AttackOffsetX += (targetOffset - s.enemies[i].AttackOffsetX) * (1.0 - math.Pow(0.001, dt))
	}

	if s.introActive {
		s.introPhaseTimer += dt
		switch s.introPhase {
		case 0:
			s.introOffsetX += (0.0 - s.introOffsetX) * (1.0 - math.Pow(introDecay, dt))
			if math.Abs(s.introOffsetX) < 0.5 {
				s.introOffsetX = 0
			}
			if s.introOffsetX == 0 && s.introPhaseTimer >= introHorizToVertWait {
				s.introPhase = 1
				s.introPhaseTimer = 0
			}

		case 1:
			s.introVertOffsetY += (0.0 - s.introVertOffsetY) * (1.0 - math.Pow(introDecay, dt))
			if math.Abs(s.introVertOffsetY) < 0.5 {
				s.introVertOffsetY = 0
				s.introPhase = 2
				s.introPhaseTimer = 0
			}

		case 2:
			if s.introPhaseTimer >= introGoalWait {
				s.introPhase = 3
				s.introPhaseTimer = 0
			}

		case 3:
			for i := range partySize {
				s.setPose(i, poseWalk)
				s.playerAnimTimer[i] += dt
			}
			s.introCharOffsetX += (0.0 - s.introCharOffsetX) * (1.0 - math.Pow(introDecay, dt))
			if math.Abs(s.introCharOffsetX) < 0.5 {
				s.introCharOffsetX = 0
				s.introPhase = 4
				s.introPhaseTimer = 0
			}

		case 4:
			if s.introPhaseTimer >= introATBWait {
				s.introActive = false
			}
		}
		return s
	}

	if s.tutorialActive {
		if isResultAdvancePressed() {
			s.game.Audio.PlaySEByKey("decide")
			s.tutorialPage++
			if s.tutorialPage >= battleTutorialPageCountFor(s.tutorialKind) {
				s.tutorialActive = false
			}
		}
		return s
	}

	// オートのボタン・キー。押したフレームは、ほかの操作に入力を回さない。
	if s.updateAutoBattleToggle() {
		return s
	}
	s.updateAutoBattleGuard()

	if s.shakeTimer > 0 {
		s.shakeTimer -= dt
		if s.shakeTimer <= 0 {
			s.shakeTimer = 0
			s.shakeX = 0
			s.shakeY = 0
		} else {
			progress := s.shakeTimer / s.shakeMaxDur
			currentPower := s.shakePower * progress

			switch s.shakeType {
			case 2:
				s.shakeY = 0
				s.shakeX = math.Sin(s.shakeTimer*90.0) * currentPower
			case 3:
				bellCurve := math.Sin(progress * math.Pi)
				bellPower := s.shakePower * bellCurve
				s.shakeX = (rand.Float64()*2.0 - 1.0) * bellPower
				s.shakeY = (rand.Float64()*2.0 - 1.0) * bellPower
			}
		}
	}

	if s.hitStopTimer > 0 {
		s.hitStopTimer -= dt
		if s.hitStopTimer <= 0 {
			s.hitStopTimer = 0

			maxDmg := 0
			totalDmg := 0
			anyCrit, anyInvincible := false, false
			for _, hit := range s.pendingPlayerHits {
				if s.enemies[hit.slot].HP > 0 {
					if hit.nonLethal {
						hit.dmg = min(hit.dmg, s.enemies[hit.slot].HP-1)
					}
					if hit.scan {
						s.enemies[hit.slot].Scanned = true
						s.enemies[hit.slot].ScanShowTimer = enemyScanShowTime
					}
					totalDmg += max(hit.dmg, 0)
					s.tallyPlayerHit(min(hit.dmg, s.enemies[hit.slot].HP))
				}
				s.applyDamageToEnemySlot(hit.slot, hit.dmg)
				maxDmg = max(maxDmg, hit.dmg)
				if hit.dmg <= 0 {
					if s.enemyInvincible(hit.slot) {
						s.showEnemyInvincible(hit.slot)
						anyInvincible = true
					}
					continue
				}
				anyCrit = anyCrit || hit.crit
				s.spawnEnemyPop(hit.slot, DamagePop{
					Value:  hit.dmg,
					IsCrit: hit.crit,
					IsWeak: hit.weak,
				})
			}

			if s.pendingDrainPercent > 0 && totalDmg > 0 {
				gain := min(max(totalDmg*s.pendingDrainPercent/100, 1), s.pendingDrainMax)
				s.applySkillMPHeal(s.pendingDrainActor, gain)
			}

			// 何体に当たっても音は1回だけ。会心なら会心の音、たたかうの
			// ふつうの当たりなら当たった音。技のふつうの当たりは
			// アニメーションのコマごとの音(skill_sound.go)に任せる。
			if anyCrit {
				s.game.Audio.PlaySEByKey("critical")
			} else if maxDmg > 0 && s.attackAnimType == animNormal {
				s.game.Audio.PlaySEByKey("attack_hit")
			} else if anyInvincible {
				s.game.Audio.PlaySEByKey("guard")
			}

			if maxDmg > 0 {
				tier := hitTierWeak
				if s.attackAnimType != animNormal {
					tier = hitTierStrong
				}
				s.triggerShake(tier)
			}

			if slices.ContainsFunc(s.pendingPlayerHits2, func(h pendingPlayerHit) bool { return h.dmg > 0 }) {
				s.pendingPlayerHits = s.pendingPlayerHits2
				s.pendingPlayerHits2 = nil
				s.activeAttacker = s.waitingActor
				s.attackPhaseTimer = 0.0
				if s.attackAnimType == animSkill {
					s.restartSkillSE()
				}
				return s
			}
			s.enemyCounterAttacks(s.pendingPlayerHits)
			s.pendingPlayerHits = nil
			s.pendingPlayerHits2 = nil

			s.enemyActionWaitTimer = 0.8
		}
		return s
	}

	if s.enemyHitStopTimer > 0 {
		s.enemyHitStopTimer -= dt
		if s.enemyHitStopTimer <= 0 {
			s.enemyHitStopTimer = 0
			s.applyEnemyPendingHits()
		}
		return s
	}

	for i := range s.enemies {
		s.enemies[i].HitFlashTimer = max(s.enemies[i].HitFlashTimer-dt, 0)
		s.enemies[i].ScanShowTimer = max(s.enemies[i].ScanShowTimer-dt, 0)
	}

	for i := range partySize {
		s.playerFlashTimer[i] = max(s.playerFlashTimer[i]-dt, 0)
	}

	if s.battlePhase == phaseBattleEnd && !s.isWon {
		// 最後の攻撃で倒れた味方も、倒れた姿にする。
		s.updateAllPoses(dt)
		if s.battleLogTimer > 0 {
			s.battleLogTimer = max(s.battleLogTimer-dt, 0)
			return s
		}
		if s.balance != nil {
			return s.balance.exit()
		}
		if moveListIndex(&s.gameOverIdx, menuStepY(), 2) {
			s.game.Audio.PlaySEByKey("cursor")
		}
		s.resetTapArmOnPhaseChange()
		tappedIdx, tappedOk := hitTestTapRects(gameOverChoiceRects())
		tapped := tapArmSelectOrConfirm(tappedIdx, tappedOk, &s.gameOverIdx, &s.tapArmed, s.game.Audio)
		if isConfirmKeyPressed() || tapped {
			s.game.Audio.PlaySEByKey("decide")
			if s.gameOverIdx == 0 {
				s.game.PlayerHP, s.game.PlayerMP = s.preBattlePlayerHP, s.preBattlePlayerMP
				retry := NewBattleScene(s.game, s.originMap, s.originX, s.originY, s.originDir, s.enemyType, s.enemyNames)
				retry.talk = s.talk
				return retry
			}
			return NewTitleScene(s.game)
		}
		return s
	}

	const returnDelayDuration = 0.4

	for i := range partySize {
		if s.waitCancelHold[i] > 0 {
			s.waitCancelHold[i] -= dt
			if s.waitCancelHold[i] <= 0 {
				s.waitCancelHold[i] = 0
				s.resetPlayerGaugeTo(i, waitCancelReturnPosition)
				s.readySlideX[i] = 0
			}
		}
		if s.activeAttacker == i || s.inCommandPose(i) {
			s.readySlideX[i] += (-actionStepX - s.readySlideX[i]) * (1.0 - math.Pow(0.001, dt))
			s.returnDelayTimer[i] = returnDelayDuration
		} else if s.returnDelayTimer[i] > 0 {
			s.returnDelayTimer[i] -= dt
		} else {
			s.readySlideX[i] += (0.0 - s.readySlideX[i]) * (1.0 - math.Pow(0.01, dt))
		}
	}

	if s.battleLogTimer > 0 {
		s.battleLogTimer -= dt
		if s.battleLogTimer <= 0 {
			s.battleLogTimer = 0
			s.battleLog = ""
		}
	}
	s.showWaitCancelNotice()

	if s.battlePhase == phaseATB && s.activeAttacker < 0 && s.enemyActionWaitTimer <= 0 {
		s.updateRewind(dt)
	}

	s.updateAllPoses(dt)
	s.updateDamagePops(dt)

	if s.activeAttacker >= 0 {
		s.attackPhaseTimer += dt
		p := s.activeAttacker

		switch s.attackAnimType {
		case animSkill:
			s.playerPose[p] = poseSkill
			if s.attackPhaseTimer >= actionAnimDuration(s.actionFrames[p]) {
				s.hitStopTimer = hitStopStrong
				s.activeAttacker = -1
			}

		default:
			s.playerPose[p] = poseAttack
			if s.attackPhaseTimer >= actionAnimDuration(partySpriteRowFrames[p][spriteRowAttack]) {
				s.hitStopTimer = hitStopWeak
				s.activeAttacker = -1
			}
		}
		return s
	}

	if s.enemyWindupTimer > 0 {
		s.enemyWindupTimer -= dt
		if s.enemyWindupTimer <= 0 {
			s.enemyWindupTimer = 0
			s.rollEnemyAction()
		}
		return s
	}

	if s.enemyActionWaitTimer > 0 {
		s.enemyActionWaitTimer -= dt
		if s.enemyActionWaitTimer <= 0 {
			s.enemyActionWaitTimer = 0
			if s.enemyIsActing {
				if s.startEnemyRepeat() {
					return s
				}
				s.enemyIsActing = false
				s.resetEnemyGaugeTo(s.actingEnemySlot, s.enemyActionReturnPosition)
			}

			s.standUpParty()
			s.battlePhase = phaseATB
			if s.checkBattleEnd() {
				return s
			}
			s.showWaitCancelNotice()
			s.finishPlayerTurn(s.pendingActionReturnPosition())
		}
		return s
	}

	s.resetTapArmOnPhaseChange()
	switch s.battlePhase {
	case phaseATB:
		if s.battleLogTimer <= 0 && !s.anyActorHolding() {
			s.tickATB(dt)
			s.tickTimedStatus(dt)
		}
		s.tryStartNextActor()

	case phasePlayerMenu:
		s.updatePlayerMenu(dt)

	case phaseMessage: // 逃げきれたメッセージが消えたら、フィールドに戻る。
		if s.battleLogTimer <= 0 {
			if s.balance != nil {
				return s.balance.exit()
			}
			s.restoreDefeatedPartyHP()
			return NewRoomSceneAfterBattle(s.game, s.originMap, s.originX, s.originY, s.originDir)
		}

	case phaseSkillMenu:
		s.updateSkillMenu(dt)

	case phaseTargetSelect:
		s.updateTargetSelect()

	case phaseHealSelect:
		s.updateHealTargetSelect()

	case phaseItemMenu:
		s.updateItemMenu(dt)

	case phaseItemTarget:
		s.updateItemTargetSelect()

	case phaseBattleEnd:
		if !s.allEnemyDeathAnimDone() {
			return s
		}
		if s.balance != nil {
			return s.balance.exit()
		}

		switch s.resultSubPhase {
		case resSubStillWait:
			s.resultAnimTimer += dt
			if s.resultAnimTimer >= 0.8 {
				s.resultAnimTimer = 0.0
				s.game.Audio.PlayBGMWithIntro(bgmVictoryIntro, bgmVictoryLoop)
				s.resultSubPhase = resSubWinWait
			}

		case resSubWinWait:
			s.resultAnimTimer += dt
			if s.resultAnimTimer >= 0.6 {
				s.resultAnimTimer = 0.0
				s.resultSubPhase = resSubResultFadeIn

				for i := range partySize {
					s.drawPlayerEXP[i] = s.expStartEXP[i]
					s.drawPlayerEXPF[i] = float64(s.expStartEXP[i])
					s.resultStartLevel[i] = s.drawPlayerLv[i]
				}
			}

		case resSubResultFadeIn:
			s.resultAnimTimer += dt
			if s.resultAnimTimer >= 0.5 {
				s.resultAnimTimer = 0.0
				s.resultSubPhase = resSubBarAnimate
			}

		case resSubBarAnimate:
			if isResultAdvancePressed() {
				for i := range partySize {
					s.levelUpPauseTimer[i] = 0
					if s.drawPlayerLv[i] < s.game.PlayerLv[i] {
						s.showResultLevelUp(i)
					} else {
						s.drawPlayerEXP[i] = s.game.PlayerEXP[i]
						s.drawPlayerEXPF[i] = float64(s.game.PlayerEXP[i])
						s.drawPlayerMaxEXP[i] = s.game.PlayerNextEXP[i]
						s.drawPlayerLv[i] = s.game.PlayerLv[i]
					}
				}

				allDone := true
				for i := range partySize {
					if s.drawPlayerLv[i] < s.game.PlayerLv[i] || s.drawPlayerEXP[i] < s.game.PlayerEXP[i] {
						allDone = false
						break
					}
				}
				if allDone {
					s.resultSubPhase = resSubDoneWait
				}
				return s
			}

			allFinished := true
			for i := range partySize {
				if s.levelUpPauseTimer[i] > 0 {
					allFinished = false
					s.levelUpPauseTimer[i] -= dt
					if s.levelUpPauseTimer[i] <= 0 {
						s.levelUpPauseTimer[i] = 0
						s.showResultLevelUp(i)
					}
					continue
				}

				var targetEXP int
				if s.drawPlayerLv[i] < s.game.PlayerLv[i] {
					targetEXP = s.drawPlayerMaxEXP[i]
				} else {
					targetEXP = s.game.PlayerEXP[i]
				}

				if s.drawPlayerEXP[i] < targetEXP {
					allFinished = false
				}

				s.drawPlayerEXPF[i] = min(s.drawPlayerEXPF[i]+float64(s.drawPlayerMaxEXP[i])*0.3*dt, float64(targetEXP))
				s.drawPlayerEXP[i] = int(s.drawPlayerEXPF[i])

				if s.drawPlayerEXP[i] >= targetEXP && s.drawPlayerLv[i] < s.game.PlayerLv[i] {
					s.levelUpPauseTimer[i] = levelUpPauseDuration
					allFinished = false
				}
			}
			if allFinished {
				s.resultSubPhase = resSubDoneWait
			}

		case resSubDoneWait:
			if isResultAdvancePressed() {
				s.game.Audio.PlaySEByKey("decide")
				s.exitBattleToField()
			}
		}
		return s
	}
	return s
}

func (s *BattleScene) updateEnemyDeath(dt float64) {
	for i := range s.enemies {
		e := &s.enemies[i]
		switch e.DeathPhase {
		case 1:
			e.DeathTimer += dt
			e.Alpha = 1.0 - (e.DeathTimer / 0.6)
			if e.DeathTimer >= 0.6 {
				e.Alpha = 0.0
				e.DeathPhase = 2
				e.DeathTimer = 0.0
				cx, cy := s.enemyCenter(i)
				_, _, w, h := s.enemyDrawRect(i)
				spreadX := w / 4
				spreadY := h / 8
				for range 50 {
					angle := rand.Float64() * math.Pi * 2
					speed := rand.Float64()*15 + 5
					s.deathParticles = append(s.deathParticles, DeathParticle{
						X:    cx + rand.Float64()*spreadX*2 - spreadX,
						Y:    cy + rand.Float64()*spreadY*2 - spreadY,
						Vx:   math.Cos(angle) * speed,
						Vy:   math.Sin(angle) * speed,
						Life: 1.0,
						Size: rand.Float64()*2.5 + 0.5,
					})
				}
			}
		case 2:
			e.DeathTimer += dt
			if e.DeathTimer >= 1.8 {
				e.DeathPhase = 3
			}
		}
	}

	if len(s.deathParticles) == 0 {
		return
	}
	alive := s.deathParticles[:0]
	for i := range s.deathParticles {
		p := &s.deathParticles[i]
		p.Vx += (rand.Float64()*40 - 20) * dt
		p.Vy += (rand.Float64()*40 - 20) * dt
		const maxSpeed = 30.0
		p.Vx = min(max(p.Vx, -maxSpeed), maxSpeed)
		p.Vy = min(max(p.Vy, -maxSpeed), maxSpeed)
		p.X += p.Vx * dt
		p.Y += p.Vy * dt
		p.Life -= dt / 1.8
		if p.Life > 0 {
			alive = append(alive, *p)
		}
	}
	s.deathParticles = alive
}

// inCommandPose は、味方iが前に出る姿(行動を選んでいるか、回復・補助の技を使っている)か。
func (s *BattleScene) inCommandPose(i int) bool {
	pose := s.playerPose[i]
	return pose == poseReady || pose == poseReadyGlow || pose == poseHealCast
}

func (s *BattleScene) updateAllPoses(dt float64) {
	for i := range partySize {
		s.evadeOffsetX[i] = max(s.evadeOffsetX[i]-evadeDodgeReturnSpeed*dt, 0)

		if s.playerPose[i] == poseHealCast && i != s.healingCaster {
			s.startPose(i, poseIdle)
		}
		s.playerAnimTimer[i] += dt
		if s.game.PlayerHP[i] <= 0 {
			s.setPose(i, poseDead)
			continue
		}
		if s.waitCancelHold[i] > 0 {
			s.playerPose[i] = poseIdle
			continue
		}

		if s.activeAttacker == i {
			continue
		}

		if s.playerPose[i] == poseDamage {
			if s.playerAnimTimer[i] >= hitFlashDuration {
				s.startPose(i, poseIdle)
			}
			continue
		}

		if s.recvTimer[i] > 0 {
			s.recvTimer[i] -= dt
			if s.recvTimer[i] > 0 {
				s.setPose(i, poseRecv)
				continue
			}
			s.recvTimer[i] = 0
			s.startPose(i, poseIdle)
		}

		if s.battlePhase == phaseBattleEnd {
			if s.isWon && s.resultSubPhase >= resSubWinWait {
				s.setPose(i, poseIdle)
			}
			continue
		}

		if !s.inCommandPose(i) && s.readySlideX[i] < -0.5 {
			s.setPose(i, poseIdle)
			continue
		}

		if s.waitingActor == i && s.choosingAction() {
			isSkillSelecting := s.battlePhase == phaseSkillMenu || s.battlePhase == phaseHealSelect ||
				(s.battlePhase == phaseTargetSelect && s.pendingSkill >= 1)
			if isSkillSelecting {
				s.skillGlowLevel = min(max(s.skillLevelCursors[i][s.skillIndex], 1), MaxSkillLevel)
				s.setPose(i, poseReadyGlow)
			} else {
				s.setPose(i, poseReady)
			}
			continue
		}

		if s.playerPose[i] == poseHealCast {
			s.healingAnimTimer[i] -= dt
			if s.healingAnimTimer[i] <= 0 {
				s.healingCaster = -1
				s.startPose(i, poseIdle)
			}
			continue
		}

		s.setPose(i, poseIdle)
	}
}
