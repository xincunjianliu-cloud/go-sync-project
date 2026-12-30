package main

// ApplyLevelUpGrowth は、actorの能力を今のレベルの値にする。最大HP・MPが増えた分は、
// 今のHP・MPも増える。
func (g *Game) ApplyLevelUpGrowth(actor int) {
	// Skill upgrades raise stats on top of the level table, so re-add them.
	st := PlayerStatsByLevel[g.PlayerLv[actor]-1][actor].add(g.SkillStatBonus(actor))

	g.PlayerHP[actor] = max(1, min(g.PlayerHP[actor]+st.HP-g.PlayerMaxHP[actor], st.HP))
	g.PlayerMP[actor] = max(0, min(g.PlayerMP[actor]+st.MP-g.PlayerMaxMP[actor], st.MP))
	g.PlayerMaxHP[actor] = st.HP
	g.PlayerMaxMP[actor] = st.MP
	g.PlayerAtk[actor] = st.PhysAtk
	g.PlayerMagicAtk[actor] = st.MagicAtk
	g.PlayerDef[actor] = st.PhysDef
	g.PlayerMagicDef[actor] = st.MagicDef
	g.PlayerSpd[actor] = st.Spd
	g.PlayerLuck[actor] = st.Luck
}

const critDamageMultiply = 1.5

// critChancePercent は会心、evadeChancePercent は回避の確率(%)。運5ごとに1上がる。
func critChancePercent(luck int) int  { return 5 + luck/5 }
func evadeChancePercent(luck int) int { return 1 + luck/5 }
