package statsheet

import (
	"fmt"
	"strconv"
	"strings"
)

// 変わった数値の表示。取り込み(tools/genstats)とお試しモードが、表を Field の
// 並びにして、前と後の違いを「オーク1: HP 60→80」のような行にする。

// Field は表の1マス。
type Field struct {
	Owner string // だれの・何の数値か
	Name  string // 列の名前
	Value string
}

// FieldLabels は、ゲームの項目の名前をシートの列の名前にする。
var FieldLabels = map[string]string{
	"Name": "名前", "Lv": "レベル", "Exp": "経験値", "HP": "HP", "MP": "MP",
	"PhysAtk": "物攻", "MagicAtk": "魔攻", "PhysDef": "物防", "MagicDef": "魔防", "Spd": "素早さ", "Luck": "運", "SP": "SP",
	"Element": "属性", "ElementResist": "耐性(火 雷 氷 風)", "Skills": "技",

	"Target": "対象", "Power": "倍率", "MPCost": "MP", "ReturnPosition": "CT", "Effects": "効果",
	"Knockback": "ノック", "Repeat": "2回", "SealSeconds": "金縛りの秒", "HPToOne": "HPを1に", "MaxHPPercent": "最大HPを下げる％",
	"DrainMax": "吸収の上限", "SelfHealPercent": "自分の回復％", "SelfLoss": "自分のHPを減らす", "SelfLossPercent": "自分のHPを減らす％",
	"SelfEffects": "自分への効果", "TeamHealPercent": "敵全体の回復％", "TeamEffects": "敵全体への効果",
	"CounterSeconds": "カウンターの秒", "CounterBonus": "カウンターの威力＋", "CounterSkill": "カウンターの技",
	"InvincibleSeconds": "無敵の秒", "MinHP": "HP以上", "BelowHP": "HP未満", "OnceBelow": "1回だけのHP未満", "After": "この技の次",

	"UnlockLevel": "習得", "Description": "説明", "PowerSingle": "1人の倍率", "PowerAll": "全員の倍率",
	"HealMultiplierSingle": "1人の回復の倍率", "HealMultiplierAll": "全員の回復の倍率",
	"GaugePoint": "ゲージ", "UpgradeSP": "SP", "StatBonus": "上がる能力",
	"ReviveHPPercent": "復活のHP％", "DrainPercent": "吸収％", "CoverCount": "かばう回数", "GuardHPPercent": "守りのHP％", "GuardCount": "守りの回数",

	"Physical": "物理", "Ally": "味方に使う", "Scan": "みやぶる", "NonLethal": "倒せない", "CritVsDefDown": "防御ダウン中は会心",
	"KnockbackPerTG": "ゲージLvごとのノック", "TGPowerLevel": "威力が上がるゲージLv", "TGPowerSingle": "ゲージで上がった1人の倍率",
	"TGPowerAll": "ゲージで上がった全員の倍率", "TGMPHealLevel": "MPも回復するゲージLv", "MPHealSingle": "1人のMP回復", "MPHealAll": "全員のMP回復",
	"DrainNum": "吸収の分子", "DrainDen": "吸収の分母", "WeakSeconds": "弱る秒", "DefToOne": "防御を1に", "DamagePercent": "受けるダメージ％",
	"GaugeToZero": "ゲージを0に",

	"Revive": "復活", "CureDebuff": "能力ダウンを治す", "DoubleEXP": "経験値2倍", "GuaranteedEscape": "必ず逃げる",
	"NextActionCTReduction": "CTが半分になる回数", "UsableInField": "フィールドで使える", "UsableInBattle": "戦闘で使える",

	"HealHP": "HP回復", "HealHPPercent": "HP回復％", "HealMP": "MP回復", "HealMPPercent": "MP回復％",
}

// Changes は、表の前(old)と後(now)で変わったところを、持ち主ごとに1行にする。
func Changes(old, now []Field) []string {
	index := func(fields []Field) (owners []string, values map[string]map[string]string) {
		values = map[string]map[string]string{}
		for _, f := range fields {
			if values[f.Owner] == nil {
				owners = append(owners, f.Owner)
				values[f.Owner] = map[string]string{}
			}
			values[f.Owner][f.Name] = f.Value
		}
		return owners, values
	}
	oldOwners, oldValues := index(old)
	owners, values := index(now)

	parts := map[string][]string{}
	note := func(owner, name, a, b string) {
		if a == b {
			return
		}
		parts[owner] = append(parts[owner], fmt.Sprintf("%s %s→%s", name, orNone(a, b), orNone(b, a)))
	}
	for _, f := range now {
		if prev, ok := oldValues[f.Owner]; ok {
			note(f.Owner, f.Name, prev[f.Name], f.Value)
		}
	}
	for _, f := range old {
		cur, ok := values[f.Owner]
		if _, has := cur[f.Name]; ok && !has {
			note(f.Owner, f.Name, f.Value, "")
		}
	}

	var out []string
	for _, owner := range owners {
		switch {
		case oldValues[owner] == nil:
			out = append(out, owner+": 新しく入りました")
		case len(parts[owner]) > 0:
			out = append(out, owner+": "+strings.Join(parts[owner], "、"))
		}
	}
	for _, owner := range oldOwners {
		if values[owner] == nil {
			out = append(out, owner+": なくなりました")
		}
	}
	return out
}

// orNone は、表に無い値vの書き方。もう片方が数なら0。
func orNone(v, other string) string {
	if v != "" {
		return v
	}
	if _, err := strconv.ParseFloat(other, 64); err == nil {
		return "0"
	}
	return "なし"
}
