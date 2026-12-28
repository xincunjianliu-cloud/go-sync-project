package main

type SkillTarget int

const (
	TargetSingle SkillTarget = iota
	TargetAll
	TargetBoth
	// TargetSelf skills act on the user only and skip target selection.
	TargetSelf
	// TargetOther items do not select a party member.
	TargetOther
)

type Element int

const (
	ElemPhysicalNone Element = iota
	ElemMagicNone
	ElemFire
	ElemLightning
	ElemIce
	ElemWind
)

const elementalTypeCount = 4

type EffectType int

const (
	EffectDebuffPhysicalDef EffectType = iota
	EffectDebuffMagicDef
	// EffectDebuffAtk lowers both physical and magic attack.
	EffectDebuffAtk
	EffectDebuffDefBoth
	// EffectBuffAtkUp raises both physical and magic attack.
	EffectBuffAtkUp
	EffectDebuffPhysAtk
	EffectDebuffMagicAtk
	EffectBuffPhysAtkUp
	EffectBuffPhysDefUp
	EffectBuffDefBothUp
	EffectBuffMagicAtkUp
	EffectBuffMagicDefUp
)

// EffectTarget is who a party skill's effect lands on.
type EffectTarget int

const (
	// EffectToTarget: whoever the skill itself is aimed at.
	EffectToTarget EffectTarget = iota
	// The others ignore the skill's own target.
	EffectToSelf
	EffectToAllies
	EffectToEnemies
)

// SkillEffect is a buff/debuff applied by a skill. It lasts Seconds of
// running battle time. To is only used by party skills; EnemySkill keeps a
// list of effects per target instead.
type SkillEffect struct {
	Type       EffectType
	To         EffectTarget
	Percent    int
	PercentAll int
	Seconds    float64
}

type SkillLevelData struct {
	Description string
	Target      SkillTarget
	Element     Element
	// Physical makes an elemental skill (Element other than
	// ElemPhysicalNone/ElemMagicNone) hit with physical attack against
	// physical defense instead of magic.
	Physical    bool
	PowerSingle int
	PowerAll    int
	// Heal multipliers are applied to the caster's MagicAtk for HP recovery.
	HealMultiplierSingle float64
	HealMultiplierAll    float64
	MPCost               int
	Effects              []SkillEffect
	IsHeal               bool
	// Ally makes a non-heal skill (buffs, guards) target party members.
	Ally bool
	// ReturnPosition is where the actor's timeline icon reappears (0-100)
	// after this skill is used, independent of the Spd stat.
	ReturnPosition float64
	// GaugePoint is how many synergy gauge points using this skill adds.
	GaugePoint int

	// UpgradeSP is the SP needed to upgrade the skill into this level
	// (unused on Lv.1). StatBonus is permanently added to the user's stats
	// once the skill reaches this level.
	UpgradeSP int
	StatBonus PlayerStats

	// Knockback pushes each hit enemy's timeline icon back by this much
	// (0-100 units), plus KnockbackPerTG for every synergy gauge level
	// above 1.
	Knockback      float64
	KnockbackPerTG float64

	// While the synergy gauge level is at least TGPowerLevel, the
	// single/all power becomes TGPowerSingle/TGPowerAll (0 = unchanged).
	TGPowerLevel  int
	TGPowerSingle int
	TGPowerAll    int

	// While the synergy gauge level is at least TGMPHealLevel, a heal also
	// restores MPHealSingle/MPHealAll MP to each target.
	TGMPHealLevel int
	MPHealSingle  int
	MPHealAll     int

	// Scan reveals the targets' HP and elemental weaknesses. NonLethal
	// damage never takes an enemy below 1 HP.
	Scan      bool
	NonLethal bool

	// ReviveHPPercent > 0 makes the skill target fallen party members and
	// bring them back with that percentage of their max HP.
	ReviveHPPercent int

	// Drain restores DrainPercent% of the dealt damage as MP to the user (at
	// least 1, at most DrainMax).
	DrainPercent int
	DrainMax     int

	// CritVsDefDown makes hits always crit on targets with lowered
	// physical defense.
	CritVsDefDown bool

	// CoverCount > 0 makes the user take the next CoverCount single-target
	// enemy attacks aimed at an ally. The skill's Effects become buffs on
	// the user that last until the cover runs out.
	CoverCount int

	// CounterSeconds > 0 puts the user in counter stance for that long:
	// every enemy hit on them is answered with a normal attack dealing
	// CounterBonus% extra damage. Re-using it refreshes rather than stacks.
	CounterSeconds float64
	CounterBonus   int

	// GuardHPPercent > 0 grants the target GuardCount charges; a hit that
	// would leave them at or below that % of max HP is nullified instead.
	// Re-using it overwrites rather than stacks.
	GuardHPPercent int
	GuardCount     int
}

// usesPhysical reports whether the skill's damage uses physical attack and
// the target's physical defense.
func (d SkillLevelData) usesPhysical() bool {
	return d.Element == ElemPhysicalNone || d.Physical
}

// targetsAlly reports whether the skill is aimed at party members rather
// than enemies (self-target skills included).
func (d SkillLevelData) targetsAlly() bool {
	return d.IsHeal || d.Ally || d.ReviveHPPercent > 0 || d.Target == TargetSelf
}

// powerAt is the skill's power on one enemy or on all of them while the
// synergy gauge is at level tg.
func (d SkillLevelData) powerAt(tg int, isAll bool) int {
	power, atTG := d.PowerSingle, d.TGPowerSingle
	if isAll {
		power, atTG = d.PowerAll, d.TGPowerAll
	}
	if d.TGPowerLevel > 0 && tg >= d.TGPowerLevel && atTG > 0 {
		return atTG
	}
	return power
}

// knockbackAt is how far the skill pushes enemies back while the synergy
// gauge is at level tg.
func (d SkillLevelData) knockbackAt(tg int) float64 {
	if d.Knockback <= 0 {
		return 0
	}
	return d.Knockback + d.KnockbackPerTG*float64(tg-1)
}

type SkillDef struct {
	Name   string
	Levels []SkillLevelData
	// UnlockLevel is the character level required to use this skill.
	UnlockLevel int
}

// Each character's skill slice is in the design table's numbering order,
// not unlock order, so locked skills can sit between unlocked ones. Skill
// lists skip locked skills and pack the rest from the top: use
// SkillDisplayRow / SkillAtDisplayRow to convert between a skill index and
// its on-screen row.

// characterSkillSets is indexed by party slot: 0 = player_1, 1 = player_2
// (the white-haired girl), 2 = player_3, 3 = player_4 (the purple-haired
// girl).
var characterSkillSets = [partySize][]SkillDef{
	Player1Skills,
	Player2Skills,
	Player3Skills,
	Player4Skills,
}

// SkillDisplayRow は覚えているスキルだけを上から詰めて並べた一覧で、
// skillIdx番目のスキルが何行目に来るか。
func (g *Game) SkillDisplayRow(charIdx, skillIdx int) int {
	row := 0
	for j := range skillIdx {
		if g.IsSkillUnlocked(charIdx, j) {
			row++
		}
	}
	return row
}

// SkillAtDisplayRow は詰めて並べた一覧のrow行目にあるスキルの添字を返す。
func (g *Game) SkillAtDisplayRow(charIdx, row int) (int, bool) {
	if row < 0 {
		return 0, false
	}
	for j := range g.CharacterSkills(charIdx) {
		if !g.IsSkillUnlocked(charIdx, j) {
			continue
		}
		if row == 0 {
			return j, true
		}
		row--
	}
	return 0, false
}

// legacySkillOrder preserves the original positional order used by old saves.
var legacySkillOrder = [partySize][]string{
	{"スマッシュ", "みやぶる", "フレイム", "ヒールウィンド", "クラッシュサークル", "ブレイブアップ"},
	{"スーパーヒーリング", "妖艶の舞", "フィナーレソング", "ヒャッコルマジック", "聖攻魔攻", "再起の光"},
	{"かばう", "黒蹴爆裂", "エレクトロパンチ", "ビルドアップ", "カウンター", "守りの祈り"},
	{"フレイムアックス", "ドレインアックス", "ヒャッコルアックス", "エレクトロアックス", "ウィンガアックス", "アックスメテオ"},
}

var legacySkillNameAliases = [partySize]map[string]string{
	{"回復": "ヒールウィンド", "バフ": "ブレイブアップ"},
	{"氷のつぶて": "ヒャッコルマジック", "聖なる魔法": "聖攻魔攻", "レイズ": "再起の光"},
	{"ねこキック": "黒蹴爆裂", "防御バフ": "ビルドアップ"},
	nil,
}

// skillLevelsByName は位置で持っているスキルレベルを、order(キャラ)の並びに
// 従ってスキル名→レベルに直す。セーブデータはこの形でも保存し、スキルの
// 並び順を変えてもレベルが別のスキルに移らないようにする。
func skillLevelsByName(lv [partySize][8]int, order func(c int) []string) [partySize]map[string]int {
	var out [partySize]map[string]int
	for c := range partySize {
		out[c] = map[string]int{}
		for j, name := range order(c) {
			if j < len(lv[c]) {
				out[c][name] = lv[c][j]
			}
		}
	}
	return out
}

// skillLevelsFromNames はスキル名→レベルを今のスキルの並びの位置に戻す。
// 名前が見つからないスキルはLv1にする。
func skillLevelsFromNames(byName [partySize]map[string]int) [partySize][8]int {
	var out [partySize][8]int
	for c := range partySize {
		for j := range out[c] {
			out[c][j] = 1
		}
		for j, sk := range characterSkillSets[c] {
			lv, ok := byName[c][sk.Name]
			if !ok {
				for oldName, newName := range legacySkillNameAliases[c] {
					if newName == sk.Name {
						lv, ok = byName[c][oldName]
						break
					}
				}
			}
			if ok && lv >= 1 && j < len(out[c]) {
				out[c][j] = lv
			}
		}
	}
	return out
}

func currentSkillOrder(c int) []string {
	names := make([]string, len(characterSkillSets[c]))
	for j, sk := range characterSkillSets[c] {
		names[j] = sk.Name
	}
	return names
}

func legacySkillOrderOf(c int) []string {
	return legacySkillOrder[c]
}

func (g *Game) CharacterSkills(charIdx int) []SkillDef {
	if charIdx < 0 || charIdx >= len(characterSkillSets) {
		return nil
	}
	return characterSkillSets[charIdx]
}

func (g *Game) IsSkillUnlocked(charIdx, skillIdx int) bool {
	skills := g.CharacterSkills(charIdx)
	if skillIdx < 0 || skillIdx >= len(skills) {
		return false
	}
	if charIdx < 0 || charIdx >= len(g.PlayerLv) {
		return false
	}
	return g.PlayerLv[charIdx] >= skills[skillIdx].UnlockLevel
}

func nextUnlockedSkillIndex(g *Game, charIdx, from, direction, skillCount int) int {
	if direction == 0 {
		return from
	}
	for idx := from + direction; idx >= 0 && idx < skillCount; idx += direction {
		if g.IsSkillUnlocked(charIdx, idx) {
			return idx
		}
	}
	return from
}

// SkillUpgradeCost is the SP needed to upgrade sk from currentLv to
// currentLv+1, or -1 if it can't go higher.
func SkillUpgradeCost(sk SkillDef, currentLv int) int {
	if currentLv < 1 {
		currentLv = 1
	}
	if currentLv >= MaxSkillLevel || currentLv >= len(sk.Levels) {
		return -1
	}
	return sk.Levels[currentLv].UpgradeSP
}

const MaxSkillLevel = 3

func (g *Game) CanUpgradeSkill(charIdx, skillIdx int) bool {
	if charIdx < 0 || charIdx >= partySize {
		return false
	}
	skills := g.CharacterSkills(charIdx)
	if skillIdx < 0 || skillIdx >= len(skills) {
		return false
	}
	cost := SkillUpgradeCost(skills[skillIdx], g.PlayerSkillLv[charIdx][skillIdx])
	if cost < 0 {
		return false
	}
	return g.PlayerSP[charIdx] >= cost
}

func (g *Game) UpgradeSkill(charIdx, skillIdx int) bool {
	if !g.CanUpgradeSkill(charIdx, skillIdx) {
		return false
	}
	sk := g.CharacterSkills(charIdx)[skillIdx]
	currentLv := max(g.PlayerSkillLv[charIdx][skillIdx], 1)
	g.PlayerSP[charIdx] -= SkillUpgradeCost(sk, currentLv)
	g.PlayerSkillLv[charIdx][skillIdx] = currentLv + 1
	g.addPlayerStats(charIdx, sk.Levels[currentLv].StatBonus)
	return true
}

// SkillStatBonus totals the StatBonus of every skill level charIdx has
// upgraded into, i.e. how far their stats sit above the level-up table.
func (g *Game) SkillStatBonus(charIdx int) PlayerStats {
	return skillStatBonus(charIdx, g.PlayerSkillLv[charIdx])
}

func skillStatBonus(charIdx int, levels [8]int) PlayerStats {
	var total PlayerStats
	for i, sk := range characterSkillSets[charIdx] {
		if i >= len(levels) {
			break
		}
		for lv := 2; lv <= levels[i] && lv <= len(sk.Levels); lv++ {
			total = total.add(sk.Levels[lv-1].StatBonus)
		}
	}
	return total
}

func (a PlayerStats) add(b PlayerStats) PlayerStats {
	return PlayerStats{
		HP:       a.HP + b.HP,
		MP:       a.MP + b.MP,
		PhysAtk:  a.PhysAtk + b.PhysAtk,
		MagicAtk: a.MagicAtk + b.MagicAtk,
		PhysDef:  a.PhysDef + b.PhysDef,
		MagicDef: a.MagicDef + b.MagicDef,
		Spd:      a.Spd + b.Spd,
		Luck:     a.Luck + b.Luck,
	}
}

// addPlayerStats raises charIdx's stats by b; max HP/MP gains also raise
// current HP/MP by the same amount.
func (g *Game) addPlayerStats(charIdx int, b PlayerStats) {
	g.PlayerMaxHP[charIdx] += b.HP
	g.PlayerHP[charIdx] += b.HP
	g.PlayerMaxMP[charIdx] += b.MP
	g.PlayerMP[charIdx] += b.MP
	g.PlayerAtk[charIdx] += b.PhysAtk
	g.PlayerMagicAtk[charIdx] += b.MagicAtk
	g.PlayerDef[charIdx] += b.PhysDef
	g.PlayerMagicDef[charIdx] += b.MagicDef
	g.PlayerSpd[charIdx] += b.Spd
	g.PlayerLuck[charIdx] += b.Luck
}

func (g *Game) CurrentSkillLevelData(charIdx, skillIdx int) SkillLevelData {
	skills := g.CharacterSkills(charIdx)
	if skillIdx < 0 || skillIdx >= len(skills) {
		return SkillLevelData{}
	}
	levels := skills[skillIdx].Levels
	if len(levels) == 0 {
		return SkillLevelData{}
	}
	lv := min(max(g.PlayerSkillLv[charIdx][skillIdx], 1), len(levels))
	return levels[lv-1]
}

// StatKind identifies which stat a Buff or Debuff modifies. statIconOrder
// (battle_draw_status.go) draws the per-stat up/down icons in this same order.
type StatKind int

const (
	StatAtk StatKind = iota
	StatMat
	StatDef
	StatMdf
	statKindCount
)

// Debuff lasts Seconds of running battle time.
type Debuff struct {
	Type    StatKind
	Percent int
	Seconds float64
}

// effectStats returns the stats a buff/debuff EffectType changes and
// whether it raises them. ok is false for an unknown effect.
func effectStats(t EffectType) (stats []StatKind, isBuff bool, ok bool) {
	switch t {
	case EffectDebuffPhysicalDef:
		return []StatKind{StatDef}, false, true
	case EffectDebuffMagicDef:
		return []StatKind{StatMdf}, false, true
	case EffectDebuffAtk:
		return []StatKind{StatAtk, StatMat}, false, true
	case EffectDebuffDefBoth:
		return []StatKind{StatDef, StatMdf}, false, true
	case EffectDebuffPhysAtk:
		return []StatKind{StatAtk}, false, true
	case EffectDebuffMagicAtk:
		return []StatKind{StatMat}, false, true
	case EffectBuffAtkUp:
		return []StatKind{StatAtk, StatMat}, true, true
	case EffectBuffPhysAtkUp:
		return []StatKind{StatAtk}, true, true
	case EffectBuffPhysDefUp:
		return []StatKind{StatDef}, true, true
	case EffectBuffMagicAtkUp:
		return []StatKind{StatMat}, true, true
	case EffectBuffMagicDefUp:
		return []StatKind{StatMdf}, true, true
	case EffectBuffDefBothUp:
		return []StatKind{StatDef, StatMdf}, true, true
	}
	return nil, false, false
}

// Buffs and debuffs on the same stat do not add up: only the strongest one of
// each counts, so using one again just makes it last longer. There is no cap on
// either side; damage divides by defense, taken as at least 1, so lowering
// defense by 100% makes hits enormous.

// modifiedStat is base with up% and down% applied, never below 0.
func modifiedStat(base, up, down int) int {
	return max(int(float64(base)*(1.0+float64(up)/100.0-float64(down)/100.0)), 0)
}

// DebuffPercent is how much list lowers t: its strongest debuff.
func DebuffPercent(list []Debuff, t StatKind) int {
	strongest := 0
	for _, d := range list {
		if d.Type == t {
			strongest = max(strongest, d.Percent)
		}
	}
	return strongest
}

// TickDebuffSeconds counts down timed debuffs by dt seconds. It reuses list,
// so the caller must replace its slice with the result.
func TickDebuffSeconds(list []Debuff, dt float64) []Debuff {
	alive := list[:0]
	for _, d := range list {
		if d.Seconds > 0 {
			d.Seconds -= dt
			if d.Seconds <= 0 {
				continue
			}
		}
		alive = append(alive, d)
	}
	return alive
}

// Buff lasts Seconds of running battle time, or - when Cover is set -
// until that actor's cover (かばう) runs out.
type Buff struct {
	Type    StatKind
	Percent int
	Seconds float64
	Cover   bool
}

// BuffPercent is how much list raises t: its strongest buff.
func BuffPercent(list []Buff, t StatKind) int {
	strongest := 0
	for _, b := range list {
		if b.Type == t {
			strongest = max(strongest, b.Percent)
		}
	}
	return strongest
}

// TickBuffSeconds counts down timed buffs by dt seconds. Cover buffs have
// no Seconds and are left alone. Like TickDebuffSeconds, it reuses list.
func TickBuffSeconds(list []Buff, dt float64) []Buff {
	alive := list[:0]
	for _, b := range list {
		if b.Seconds > 0 {
			b.Seconds -= dt
			if b.Seconds <= 0 {
				continue
			}
		}
		alive = append(alive, b)
	}
	return alive
}

// withoutCoverBuffs drops the buffs granted by かばう.
func withoutCoverBuffs(list []Buff) []Buff {
	var kept []Buff
	for _, b := range list {
		if !b.Cover {
			kept = append(kept, b)
		}
	}
	return kept
}
