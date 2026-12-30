package main

import (
	"image/color"
	"math"
	"math/rand"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
)

func (s *BattleScene) addGaugePoint(pt int) {
	if !s.gaugeUnlocked {
		return
	}
	s.gaugePoint = min(s.gaugePoint+pt, gaugePoolMax)
	s.gaugeStage = min(s.gaugePoint/gaugePointsPerStage, gaugeMaxStage-1)
}

func (s *BattleScene) gaugeAtkBonus() int {
	return gaugeStageAtkBonus[s.gaugeStage]
}

func (s *BattleScene) hasFullPartyForSynergy() bool {
	return len(s.alivePartyMembers()) == partySize
}

func (s *BattleScene) canUseRewind() bool {
	return s.gaugeUnlocked && !s.rewindUsed && s.gaugePoint >= gaugePoolMax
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

// rollPercent は、percent%の確率でtrue。
func rollPercent(percent int) bool {
	return rand.Intn(100) < percent
}

func (s *BattleScene) rollIsEvade(target int) bool {
	return rollPercent(evadeChancePercent(s.game.PlayerLuck[target]))
}

// loopFrame はn コマのくり返しアニメで、経過timer秒の時に表示するコマ。
func loopFrame(n int, timer float64) int {
	if n <= 0 {
		return 0
	}
	return int(timer/battleSpriteFrameDur) % n
}

// actionFrame はnコマの1回きりのアニメで、経過timer秒の時に表示するコマ。
// 最後まで行ったら最後のコマで止まる。
func actionFrame(n int, timer float64) int {
	return min(int(timer/battleActionFrameDur), n-1)
}

// actionAnimDuration はnコマの1回きりのアニメの長さ（秒）。
func actionAnimDuration(n int) float64 {
	return float64(n) * battleActionFrameDur
}

func glowFrameForLevel(level int, timer float64, commandFrames int) int {
	start, count := glowLevelRange[level][0], glowLevelRange[level][1]
	if count == 0 {
		count = commandFrames - start
	}
	return start + loopFrame(count, timer)
}

// rollSkillDamage は、味方actorの技dataがtargetSlotの敵に与えるダメージ(威力の無い技なら0)。
func (s *BattleScene) rollSkillDamage(actor int, data SkillLevelData, isAll bool, targetSlot int) int {
	atk, power, def, mult := s.skillDamageInputs(actor, data, isAll, targetSlot)
	if power <= 0 {
		return 0
	}
	s.forceCrit = data.CritVsDefDown && DebuffPercent(s.enemies[targetSlot].Debuffs, StatDef) > 0
	return s.enemyDamageTaken(targetSlot, s.rollDamage(atk, power, def, mult, s.game.PlayerLuck[actor]))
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
	return atk, power, def, elementalDamageMultiplier(data.Element, s.enemies[targetSlot].ElementResist)
}

// rollDamage は、ばらつき(±10%)と会心を入れた、味方の攻撃のダメージ。会心だったかは
// lastRollWasCrit に残す。
func (s *BattleScene) rollDamage(atk, power, def, elementMultiplier float64, luck int) int {
	s.lastRollWasCrit = s.forceCrit || rollPercent(critChancePercent(luck))
	s.forceCrit = false
	if s.lastRollWasCrit {
		elementMultiplier *= critDamageMultiply
	}
	return rollDamageNoCrit(atk, power, def, elementMultiplier)
}

// rollDamageNoCrit は、ばらつき(±10%)だけを入れたダメージ。敵の攻撃に会心はない。
func rollDamageNoCrit(atk, power, def, elementMultiplier float64) int {
	spread := float64(90+rand.Intn(21)) / 100.0
	return max(int(math.Round(baseDamage(atk, power, def, elementMultiplier)*spread)), 1)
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

// hitsWeakness は、属性elementが敵slotの弱点(マイナスの耐性)か。
func (s *BattleScene) hitsWeakness(slot int, element Element) bool {
	return elementalDamageMultiplier(element, s.enemies[slot].ElementResist) > 1
}

// rollEnemyDamage は、slotの敵の攻撃(威力powerと属性element)が味方targetに与えるダメージ。
func (s *BattleScene) rollEnemyDamage(slot, power int, element Element, target int) int {
	if power <= 0 {
		return 0
	}
	magic := element != ElemPhysicalNone
	return rollDamageNoCrit(float64(s.effectiveEnemyAtk(slot, magic)), float64(power), float64(s.effectivePlayerDef(target, magic)), 1)
}

// skillHealAmount は、味方actorの回復の技dataで、1人が回復する量。
func (s *BattleScene) skillHealAmount(actor int, data SkillLevelData, isAll bool) int {
	return data.healAmount(s.effectiveMagicAtk(actor), isAll)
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
		actor = s.enemyActorIndex(targetIdx)
	}
	s.placeOnTimeline(actor, s.atbGauge[actor]-amount)
}

func (s *BattleScene) effectiveEnemyDef(slot int, magic bool) int {
	e := &s.enemies[slot]
	if magic {
		return e.applyStatMods(StatMdf, e.MagicDef)
	}
	return e.applyStatMods(StatDef, e.Def)
}

// applyStatMods applies the enemy's buffs and debuffs on stat to base.
func (e *EnemyUnit) applyStatMods(stat StatKind, base int) int {
	down := DebuffPercent(e.Debuffs, stat)
	up := BuffPercent(e.Buffs, stat)
	return modifiedStat(base, up, down)
}

func (s *BattleScene) effectiveEnemyAtk(slot int, magic bool) int {
	e := &s.enemies[slot]
	if magic {
		return e.applyStatMods(StatMat, e.MagicAtk)
	}
	return e.applyStatMods(StatAtk, e.PhysAtk)
}

func (s *BattleScene) effectivePlayerDef(target int, magic bool) int {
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
			if isBuff {
				continue
			}
			for _, st := range stats {
				s.enemies[targetIdx].Debuffs = append(s.enemies[targetIdx].Debuffs,
					Debuff{Type: st, Percent: percent, Seconds: e.Seconds})
			}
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
		s.counterTimer[i] = max(s.counterTimer[i]-dt, 0)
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
	return slices.ContainsFunc(s.readySlideX[:], func(x float64) bool { return x < -0.5 })
}

func (s *BattleScene) gaugeSegmentColor(stage int) color.RGBA {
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

// fillGaugeTriSegment は、ゲージの三角の内側rの、下からhStart〜hEndの高さをcolで塗る。
func fillGaugeTriSegment(screen *ebiten.Image, r tapRect, hStart, hEnd float64, col color.RGBA) {
	hEnd = min(hEnd, r.h)
	bottom := r.y + r.h
	fillQuad(screen, [4][2]float64{
		{r.x, bottom - hStart},
		{r.x, bottom - hEnd},
		{r.x + r.w*hEnd/r.h + 1, bottom - hEnd},
		{r.x + r.w*hStart/r.h, bottom - hStart},
	}, col)
}
