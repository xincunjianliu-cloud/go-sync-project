package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// お試しモードの「敵の技」: 敵の技が1回当たると味方のHPをどれだけ減らすかを、
// 戦わずに計算する。

// enemySkillRow は、敵の技1つの行。1行目はいつも通常攻撃。
type enemySkillRow struct {
	Name   string
	When   string // いつ使うか
	All    bool   // 味方全員に当たる
	Damage [partySize]int
	// ToOne はHPを1にする技、Harmless はダメージの無い技。
	ToOne, Harmless bool
}

// percentOfMax は、味方iの最大HPに対するダメージの割合(%)。
func (r enemySkillRow) percentOfMax(i int, st PlayerStats) int {
	return r.Damage[i] * 100 / max(st.HP, 1)
}

// enemySkillRows は、eの通常攻撃と技を、今の条件の味方に当てたときの行。
// 強化・弱体・ばらつき(±10%)は入れない。
func (b *balanceSetup) enemySkillRows(e EnemyStats) []enemySkillRow {
	var party [partySize]PlayerStats
	for i := range partySize {
		party[i] = b.partyStats(i)
	}
	row := func(name string, power int, element Element) enemySkillRow {
		r := enemySkillRow{Name: name, Harmless: power <= 0}
		for i, st := range party {
			atk, def := e.PhysAtk, st.PhysDef
			if element != ElemPhysicalNone {
				atk, def = e.MagicAtk, st.MagicDef
			}
			if power > 0 {
				r.Damage[i] = max(int(baseDamage(float64(atk), float64(power), float64(def), 1)+0.5), 1)
			}
		}
		return r
	}

	normal := row(tallyEnemyNormal, 100, ElemPhysicalNone)
	skills := enemySkillList(e.Skills)
	rest := 100
	for _, sk := range skills {
		if sk.random() && sk.usableAt(1, 1) {
			rest -= sk.Chance
		}
	}
	normal.When = fmt.Sprintf("%d％", max(rest, 0))
	rows := []enemySkillRow{normal}
	for _, sk := range skills {
		r := row(sk.Name, sk.Power, sk.Element)
		r.When, r.All, r.ToOne = skillWhen(sk), sk.Target == TargetAll, sk.HPToOne
		rows = append(rows, r)
	}
	return rows
}

// skillWhen は、その技をいつ使うか。
func skillWhen(sk EnemySkill) string {
	var parts []string
	switch {
	case sk.OnceBelow > 0:
		return fmt.Sprintf("HP%d％未満で1回", sk.OnceBelow)
	case sk.After != "":
		parts = append(parts, "前の技の次")
	default:
		parts = append(parts, fmt.Sprintf("%d％", sk.Chance))
	}
	switch {
	case sk.MinHP > 0 && sk.BelowHP > 0:
		parts = append(parts, fmt.Sprintf("HP%d〜%d％", sk.MinHP, sk.BelowHP))
	case sk.BelowHP > 0:
		parts = append(parts, fmt.Sprintf("HP%d％未満", sk.BelowHP))
	case sk.MinHP > 0:
		parts = append(parts, fmt.Sprintf("HP%d％以上", sk.MinHP))
	}
	if sk.Repeat {
		parts = append(parts, "2回")
	}
	return strings.Join(parts, " ")
}

// spNeeded は、覚えている技を全部SkillLvまで上げるのにいるSP(いちばん多い人の分)。
func (b *balanceSetup) spNeeded() int {
	most := 0
	for c := range partySize {
		levels, total := b.skillLevels(c), 0
		for i, sk := range characterSkillSets[c] {
			for lv := 2; i < len(levels) && lv <= levels[i]; lv++ {
				total += sk.Levels[lv-1].UpgradeSP
			}
		}
		most = max(most, total)
	}
	return most
}

// spLine は、技のレベルがこのレベルで届くものかの目安。技を上げていなければ空。
// shortは、ザコ戦だけではSPが足りないか。
func (b *balanceSetup) spLine() (line string, short bool) {
	need := b.spNeeded()
	if need == 0 {
		return "", false
	}
	lo, hi := b.spEarned()
	return fmt.Sprintf("技のレベル%dに必要なSP %d (Lv%dまでにザコから約%d〜%d)", b.SkillLv, need, b.Level, lo, hi), need > hi
}

// spEarned は、ザコ戦だけでこのレベルになるまでにもらえるSPの、少ない場合と
// 多い場合の目安。そのレベルまでのザコの、経験値1あたりのSPから出す。まだどの
// ザコよりもレベルが低ければ、いちばん低いザコで数える。
func (b *balanceSetup) spEarned() (lo, hi int) {
	exp := 0
	for _, n := range PlayerExpToNextByLevel[:b.Level-1] {
		exp += n
	}
	limit := b.Level
	if len(EnemyDatabase) > 0 {
		lowest := slices.MinFunc(EnemyDatabase, func(a, b EnemyStats) int { return cmp.Compare(a.Lv, b.Lv) })
		limit = max(limit, lowest.Lv)
	}
	first := true
	for _, e := range EnemyDatabase {
		if e.Lv > limit || e.Exp <= 0 {
			continue
		}
		sp := exp * e.SP / e.Exp
		if first {
			lo, hi, first = sp, sp, false
		}
		lo, hi = min(lo, sp), max(hi, sp)
	}
	return lo, hi
}
