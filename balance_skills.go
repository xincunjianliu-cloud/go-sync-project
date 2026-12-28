package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// お試しモードの「敵の技」: 敵の技が1回当たると味方のHPをどれだけ減らすかを、
// 戦わずに計算する。

// enemySkillRow は、敵の技1つの行。1行目はいつも通常攻撃。
type enemySkillRow struct {
	Name   string
	All    bool // 味方全員に当たる
	Twice  bool // 続けてもう1回使う。Damageは1回分
	Damage [partySize]int
	// ToOne はHPを1にする技、Harmless はダメージの無い技。
	ToOne, Harmless bool
}

// target は、だれに当たるか。ダメージの無い技は空。
func (r enemySkillRow) target() string {
	out := "1人"
	switch {
	case r.Harmless && !r.ToOne:
		return ""
	case r.All:
		out = "全員"
	}
	if r.Twice {
		out += " ×2回"
	}
	return out
}

// percentOfMax は、味方iの最大HPに対するダメージの割合(%)。当たれば必ず減るので、
// 1%より小さくても1にする。
func (r enemySkillRow) percentOfMax(i int, st PlayerStats) int {
	return max(r.Damage[i]*100/max(st.HP, 1), 1)
}

// damageText は味方iの1マス。減るHPの数と、かっこの中に最大HPの何%か。
func (r enemySkillRow) damageText(i int, st PlayerStats) string {
	return fmt.Sprintf("%d (%d％)", r.Damage[i], r.percentOfMax(i, st))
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

	rows := []enemySkillRow{row(tallyEnemyNormal, 100, ElemPhysicalNone)}
	for _, sk := range enemySkillList(e.Skills) {
		r := row(sk.Name, sk.Power, sk.Element)
		r.All, r.ToOne, r.Twice = sk.Target == TargetAll, sk.HPToOne, sk.Repeat
		rows = append(rows, r)
	}
	return rows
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

// expNeeded は、Lv1からこのレベルになるまでにいる経験値。
func (b *balanceSetup) expNeeded() int {
	exp := 0
	for _, n := range PlayerExpToNextByLevel[:b.Level-1] {
		exp += n
	}
	return exp
}

// zakoUpToLevel は、このレベルまでの、経験値をくれるザコ。まだどのザコよりも
// レベルが低ければ、いちばん低いザコ。
func (b *balanceSetup) zakoUpToLevel() []EnemyStats {
	if len(EnemyDatabase) == 0 {
		return nil
	}
	lowest := slices.MinFunc(EnemyDatabase, func(a, b EnemyStats) int { return cmp.Compare(a.Lv, b.Lv) })
	limit := max(b.Level, lowest.Lv)
	var out []EnemyStats
	for _, e := range EnemyDatabase {
		if e.Lv <= limit && e.Exp > 0 {
			out = append(out, e)
		}
	}
	return out
}

// zakoNeeded は、このレベルになるまでに倒すザコの数の目安。zakoUpToLevelを
// 同じ数ずつ倒したとして数える。ボスの経験値は入れない。100体からは10体きざみ。
func (b *balanceSetup) zakoNeeded() int {
	zako, sum := b.zakoUpToLevel(), 0
	for _, e := range zako {
		sum += e.Exp
	}
	if sum == 0 {
		return 0
	}
	n := float64(b.expNeeded()*len(zako)) / float64(sum)
	if n >= 100 {
		return int(math.Round(n/10)) * 10
	}
	return int(math.Ceil(n))
}

// zakoLine は、レベルの横に出す目安。Lv1なら空。
func (b *balanceSetup) zakoLine() string {
	if n := b.zakoNeeded(); n > 0 {
		return fmt.Sprintf("ザコ約%d体", n)
	}
	return ""
}

// spEarned は、ザコ戦だけでこのレベルになるまでにもらえるSPの、少ない場合と
// 多い場合の目安。そのレベルまでのザコの、経験値1あたりのSPから出す。
func (b *balanceSetup) spEarned() (lo, hi int) {
	exp, first := b.expNeeded(), true
	for _, e := range b.zakoUpToLevel() {
		sp := exp * e.SP / e.Exp
		if first {
			lo, hi, first = sp, sp, false
		}
		lo, hi = min(lo, sp), max(hi, sp)
	}
	return lo, hi
}
