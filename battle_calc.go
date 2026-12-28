package main

import (
	"image/color"
	"math"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"
)

func (s *BattleScene) addGaugePoint(pt int) {
	if !s.gaugeUnlocked {
		return
	}
	s.gaugePoint += pt
	if s.gaugePoint > gaugePoolMax {
		s.gaugePoint = gaugePoolMax
	}
	s.recomputeGaugeStage()
}

func (s *BattleScene) recomputeGaugeStage() {
	stage := 0
	for _, need := range gaugeCumThresholds {
		if s.gaugePoint >= need {
			stage++
		} else {
			break
		}
	}
	s.gaugeStage = stage
}

func (s *BattleScene) gaugeAtkBonus() int {
	return gaugeStageAtkBonus[s.gaugeStage]
}

func (s *BattleScene) hasFullPartyForSynergy() bool {
	for i := range partySize {
		if s.game.PlayerHP[i] <= 0 {
			return false
		}
	}
	return true
}

func (s *BattleScene) canUseRewind(actor int) bool {
	return s.gaugeUnlocked && actor >= 0 && actor < partySize && !s.rewindUsed && s.gaugePoint >= gaugePoolMax
}

func (s *BattleScene) consumeAllGaugePoints() {
	s.gaugePoint = 0
	s.gaugeStage = 0
}

func (s *BattleScene) effectiveMPCost(base int) int {
	if s.rewindActive {
		return (base + 1) / 2
	}
	return base
}

func (s *BattleScene) rollIsCrit(luck int) bool {
	chance := critChancePercent(luck)
	if chance <= 0 {
		return false
	}
	return rand.Intn(100) < chance
}

func (s *BattleScene) rollIsEvade(luck int) bool {
	chance := evadeChancePercent(luck)
	if chance <= 0 {
		return false
	}
	return rand.Intn(100) < chance
}

// loopFrame はn コマのくり返しアニメで、経過timer秒の時に表示するコマ。
func loopFrame(n int, timer float64) int {
	if n <= 0 {
		return 0
	}
	t := max(timer, 0)
	return int(t/battleSpriteFrameDur) % n
}

// actionFrame はnコマの1回きりのアニメで、経過timer秒の時に表示するコマ。
// 最後まで行ったら最後のコマで止まる。
func actionFrame(n int, timer float64) int {
	if n <= 0 {
		return 0
	}
	t := max(timer, 0)
	return min(int(t/battleActionFrameDur), n-1)
}

// actionAnimDuration はnコマの1回きりのアニメの長さ（秒）。
func actionAnimDuration(n int) float64 {
	return float64(n) * battleActionFrameDur
}

func glowFrameForLevel(level int, timer float64, commandFrames int) int {
	if level < 0 {
		level = 0
	}
	if level > 3 {
		level = 3
	}
	start, count := glowLevelRange[level][0], glowLevelRange[level][1]
	if count == 0 {
		count = max(commandFrames-start, 1)
	}
	if count <= 1 {
		return start
	}
	return start + loopFrame(count, timer)
}

var goalAnchorLayout = struct {
	X float64
	Y float64
}{
	X: 860.0,
	Y: 57.0,
}

var goalRelativeImgLayout = struct {
	TimelineHorizY float64
	TimelineVertX  float64
}{
	TimelineHorizY: -2.0,
	TimelineVertX:  0.0,
}

func (s *BattleScene) timelineDrawOrigin() (float64, float64) {
	imgW := float64(s.game.TimelineBarImg.Bounds().Dx())
	imgH := float64(s.game.TimelineBarImg.Bounds().Dy())
	x := float64(gameWidth)/2 - imgW/2
	cy := goalAnchorLayout.Y + goalRelativeImgLayout.TimelineHorizY
	return x, cy - imgH/2
}

func trackCenterY() float64 {
	return goalAnchorLayout.Y
}

func (s *BattleScene) goalScreenX() float64 {
	return goalAnchorLayout.X
}

func (s *BattleScene) timelineVertDrawOrigin() (float64, float64) {
	imgW := float64(s.game.TimelineBarVertImg.Bounds().Dx())
	imgH := float64(s.game.TimelineBarVertImg.Bounds().Dy())
	cx := goalAnchorLayout.X + goalRelativeImgLayout.TimelineVertX
	y := float64(gameHeight)/2 - imgH/2
	return cx - imgW/2, y
}

func (s *BattleScene) rollSkillDamage(actor int, skillIdx int, lv int, isAll bool, targetSlot int) int {
	if lv < 1 {
		lv = 1
	}
	skills := s.game.CharacterSkills(actor)
	if skillIdx < 0 || skillIdx >= len(skills) || lv > len(skills[skillIdx].Levels) {
		return 0
	}
	data := skills[skillIdx].Levels[lv-1]

	atk, power, def, mult := s.skillDamageInputs(actor, data, isAll, targetSlot)
	if power <= 0 {
		return 0
	}
	luck := 0
	if actor >= 0 && actor < partySize {
		luck = s.game.PlayerLuck[actor]
	}
	if targetSlot >= 0 && targetSlot < len(s.enemies) {
		s.forceCrit = data.CritVsDefDown && DebuffPercent(s.enemies[targetSlot].Debuffs, StatDef) > 0
	}
	return s.enemyDamageTaken(targetSlot, s.rollDamage(atk, power, def, mult, luck))
}

// skillDamageInputs は、味方actorの技dataがtargetSlotの敵に与えるダメージの元に
// なる、攻撃・倍率・防御・属性の倍率。
func (s *BattleScene) skillDamageInputs(actor int, data SkillLevelData, isAll bool, targetSlot int) (atk, power, def, mult float64) {
	power = float64(data.powerAt(s.tgLevel(), isAll))
	if data.usesPhysical() {
		atk = float64(s.effectiveAtk(actor))
		def = float64(s.effectiveEnemyDef(targetSlot, false))
	} else {
		atk = float64(s.effectiveMagicAtk(actor))
		def = float64(s.effectiveEnemyDef(targetSlot, true))
	}
	resist := [elementalTypeCount]int{}
	if targetSlot >= 0 && targetSlot < len(s.enemies) {
		resist = s.enemies[targetSlot].ElementResist
	}
	return atk, power, max(def, 1), elementalDamageMultiplier(data.Element, resist)
}

func (s *BattleScene) rollDamage(atk float64, power float64, def float64, elementMultiplier float64, luck int) int {
	return s.rollDamageWithCrit(atk, power, def, elementMultiplier, luck, true)
}

func (s *BattleScene) rollDamageNoCrit(atk float64, power float64, def float64, elementMultiplier float64, luck int) int {
	return s.rollDamageWithCrit(atk, power, def, elementMultiplier, luck, false)
}

func (s *BattleScene) rollDamageWithCrit(atk float64, power float64, def float64, elementMultiplier float64, luck int, allowCrit bool) int {
	damage := baseDamage(atk, power, def, elementMultiplier)
	damage *= float64(90+rand.Intn(21)) / 100.0
	s.lastRollWasCrit = false
	if allowCrit {
		forceCrit := s.forceCrit
		s.forceCrit = false
		if forceCrit || s.rollIsCrit(luck) {
			damage *= critDamageMultiply
			s.lastRollWasCrit = true
		}
	}
	result := max(int(math.Round(damage)), 1)
	return result
}

// baseDamage は、ばらつき(±10%)と会心を入れる前のダメージ。
func baseDamage(atk, power, def, elementMultiplier float64) float64 {
	return atk * power / max(def, 1) * elementMultiplier
}

func elementalDamageMultiplier(element Element, resistances [elementalTypeCount]int) float64 {
	index := int(element) - int(ElemFire)
	if index < 0 || index >= elementalTypeCount {
		return 1.0
	}

	multiplier := 1.0 - float64(resistances[index])/100.0
	if multiplier < 0 {
		return 0
	}
	return multiplier
}

func (s *BattleScene) rollEnemySkillDamage(power int, element Element, target int) int {
	return s.enemySkillDamageFrom(s.actingEnemySlot, power, element, target)
}

func (s *BattleScene) enemySkillDamageFrom(slot, power int, element Element, target int) int {
	if power <= 0 {
		return 0
	}
	magic := element != ElemPhysicalNone
	atkStat := float64(s.effectiveEnemyAtk(slot, magic))
	defStat := float64(s.effectivePlayerDef(target, magic))
	if defStat < 1 {
		defStat = 1
	}
	return s.rollDamageNoCrit(atkStat, float64(power), defStat, 1.0, 0)
}

func (s *BattleScene) rollSkillHeal(actor int, skillIdx int, lv int, isAll bool) int {
	if lv < 1 {
		lv = 1
	}
	skills := s.game.CharacterSkills(actor)
	if skillIdx < 0 || skillIdx >= len(skills) || lv > len(skills[skillIdx].Levels) {
		return 0
	}
	data := skills[skillIdx].Levels[lv-1]
	multiplier := data.HealMultiplierSingle
	if isAll {
		multiplier = data.HealMultiplierAll
	}
	magicAtk := float64(s.effectiveMagicAtk(actor))
	heal := max(int(magicAtk*multiplier), 1)
	return heal
}

func (s *BattleScene) effectiveAtk(actor int) int {
	return s.applyPlayerStatMods(actor, StatAtk, s.game.PlayerAtk[actor])
}

func (s *BattleScene) effectiveMagicAtk(actor int) int {
	return s.applyPlayerStatMods(actor, StatMat, s.game.PlayerMagicAtk[actor])
}

// applyPlayerStatMods applies party member actor's buffs and debuffs on
// stat to base.
func (s *BattleScene) applyPlayerStatMods(actor int, stat StatKind, base int) int {
	down := DebuffPercent(s.PlayerDebuffs[actor], stat)
	up := BuffPercent(s.PlayerBuffs[actor], stat)
	return modifiedStat(base, up, down)
}

// tgLevel is the synergy gauge level (1-5) as shown to the player.
func (s *BattleScene) tgLevel() int {
	return s.gaugeStage + 1
}

// reduceAtb は対象のATBゲージをamount減らす(0未満にはしない)。
// たいき中の味方は下げない(ゴールの下に並ぶアイコンが、列から外れてしまう)。
func (s *BattleScene) reduceAtb(targetIsEnemy bool, targetIdx int, amount float64) {
	actor := targetIdx
	if !targetIsEnemy && (s.waitStance[actor] || s.waitCancelHold[actor] > 0) {
		return
	}
	if targetIsEnemy {
		if targetIdx < 0 || targetIdx >= len(s.enemies) {
			return
		}
		actor = s.enemyActorIndex(targetIdx)
	}
	s.placeOnTimeline(actor, s.atbGauge[actor]-amount)
}

func (s *BattleScene) effectiveEnemyDef(slot int, magic bool) int {
	if slot < 0 || slot >= len(s.enemies) {
		return 0
	}
	e := &s.enemies[slot]
	var base int
	var t StatKind
	if magic {
		base = e.MagicDef
		t = StatMdf
	} else {
		base = e.Def
		t = StatDef
	}
	return e.applyStatMods(t, base)
}

// applyStatMods applies the enemy's buffs and debuffs on stat to base.
func (e *EnemyUnit) applyStatMods(stat StatKind, base int) int {
	down := DebuffPercent(e.Debuffs, stat)
	up := BuffPercent(e.Buffs, stat)
	return modifiedStat(base, up, down)
}

func (s *BattleScene) effectiveEnemyAtk(slot int, magic bool) int {
	if slot < 0 || slot >= len(s.enemies) {
		return 0
	}
	e := &s.enemies[slot]
	base, t := e.PhysAtk, StatAtk
	if magic {
		base, t = e.MagicAtk, StatMat
	}
	return e.applyStatMods(t, base)
}

func (s *BattleScene) effectivePlayerDef(target int, magic bool) int {
	if target < 0 || target >= partySize {
		return 0
	}
	if magic {
		return s.applyPlayerStatMods(target, StatMdf, s.game.PlayerMagicDef[target])
	}
	return s.applyPlayerStatMods(target, StatDef, s.game.PlayerDef[target])
}

// applySkillEffects applies the effects that follow the skill's own target to
// that target. applyExtraEffects does the rest.
func (s *BattleScene) applySkillEffects(effects []SkillEffect, targetIsEnemy bool, targetIdx int, isAll bool) {
	for _, e := range effects {
		stats, isBuff, ok := effectStats(e.Type)
		if !ok || e.To != EffectToTarget {
			continue
		}
		percent := e.Percent
		if isAll && e.PercentAll > 0 {
			percent = e.PercentAll
		}
		if targetIsEnemy {
			if targetIdx < 0 || targetIdx >= len(s.enemies) || isBuff {
				continue
			}
			for _, st := range stats {
				s.enemies[targetIdx].Debuffs = append(s.enemies[targetIdx].Debuffs,
					Debuff{Type: st, Percent: percent, Seconds: e.Seconds})
			}
			continue
		}
		if targetIdx < 0 || targetIdx >= partySize {
			continue
		}
		for _, st := range stats {
			if isBuff {
				s.PlayerBuffs[targetIdx] = append(s.PlayerBuffs[targetIdx],
					Buff{Type: st, Percent: percent, Seconds: e.Seconds})
			} else {
				s.PlayerDebuffs[targetIdx] = append(s.PlayerDebuffs[targetIdx],
					Debuff{Type: st, Percent: percent, Seconds: e.Seconds})
			}
		}
	}
}

// applyExtraEffects applies the effects of party member user's skill that have
// a target of their own (SkillEffect.To). Once per use, however many targets
// the skill hits. Invincible enemies are left alone, as with any attack.
func (s *BattleScene) applyExtraEffects(effects []SkillEffect, user int) {
	for _, e := range effects {
		to := e.To
		e.To = EffectToTarget
		one := []SkillEffect{e}
		switch to {
		case EffectToSelf:
			s.applySkillEffects(one, false, user, false)
		case EffectToAllies:
			for _, i := range s.alivePartyMembers() {
				s.applySkillEffects(one, false, i, false)
			}
		case EffectToEnemies:
			for _, slot := range s.aliveEnemyIndices() {
				if !s.enemyInvincible(slot) {
					s.applySkillEffects(one, true, slot, false)
				}
			}
		}
	}
}

// tickTimedStatus counts down everything that lasts a number of seconds
// (timed buffs/debuffs, counter stance). It runs only while the ATB
// timeline itself is moving.
func (s *BattleScene) tickTimedStatus(dt float64) {
	for i := range partySize {
		s.PlayerBuffs[i] = TickBuffSeconds(s.PlayerBuffs[i], dt)
		s.PlayerDebuffs[i] = TickDebuffSeconds(s.PlayerDebuffs[i], dt)
		if s.counterTimer[i] > 0 {
			s.counterTimer[i] = max(s.counterTimer[i]-dt, 0)
		}
		s.sealTimer[i] = max(s.sealTimer[i]-dt, 0)
	}
	for i := range s.enemies {
		e := &s.enemies[i]
		e.Buffs = TickBuffSeconds(e.Buffs, dt)
		e.Debuffs = TickDebuffSeconds(e.Debuffs, dt)
		e.CounterTimer = max(e.CounterTimer-dt, 0)
		e.InvincibleTimer = max(e.InvincibleTimer-dt, 0)
	}
}

func (s *BattleScene) anyActorHolding() bool {
	for i := range partySize {
		if s.readySlideX[i] < -0.5 {
			return true
		}
	}
	return false
}

func (s *BattleScene) gaugeSegmentColor(stage int) color.RGBA {
	if stage < 0 {
		stage = 0
	}
	if stage > gaugeMaxStage-1 {
		stage = gaugeMaxStage - 1
	}
	if s.gaugeStage >= gaugeMaxStage-1 {
		return s.gaugeRainbowColor()
	}
	return gaugeStageColors[stage]
}

func (s *BattleScene) gaugeRainbowColor() color.RGBA {
	n := len(gaugeStageColors)
	const secPerColor = 0.6
	t := s.gaugeColorAnimTimer / secPerColor
	idx := int(t) % n
	next := (idx + 1) % n
	frac := t - float64(int(t))
	c1, c2 := gaugeStageColors[idx], gaugeStageColors[next]
	return color.RGBA{
		R: lerpByte(c1.R, c2.R, frac),
		G: lerpByte(c1.G, c2.G, frac),
		B: lerpByte(c1.B, c2.B, frac),
		A: 255,
	}
}

func lerpByte(a, b uint8, t float64) uint8 {
	return uint8(float64(a) + (float64(b)-float64(a))*t)
}

func (s *BattleScene) fillGaugeTriSegment(screen *ebiten.Image, ix, iy, iw, ih int, hStart, hEnd float64, col color.RGBA) {
	if hEnd <= hStart {
		return
	}
	yBottom := float64(iy+ih) - hStart
	yTop := float64(iy+ih) - hEnd
	rightAtBottom := float64(ix) + float64(iw)*hStart/float64(ih)
	rightAtTop := float64(ix) + float64(iw)*hEnd/float64(ih) + 1

	left := float64(ix)
	fillQuad(screen, [4][2]float64{{left, yBottom}, {left, yTop}, {rightAtTop, yTop}, {rightAtBottom, yBottom}}, col)
}
