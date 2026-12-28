package main

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"my-rpg/internal/statsheet"
)

// お試しモードの「変わった数値」: シートを読む前と後の数値の表を比べて、
// 「オーク1: HP 60→80」のような行にする。公開したシートは、直した後の数分は
// 新しい表と古い表がかわるがわる届くので、どちらで戦っているかをこれで見分ける。

// balanceTableFields は、今の数値の表を全部マスに分けたもの。0やなしのマスは
// 入れない(statsheet.Changes が「0」「なし」と書く)。
func balanceTableFields() []statsheet.Field {
	var out []statsheet.Field
	add := func(owner, name, value string) {
		if value != "" {
			out = append(out, statsheet.Field{Owner: owner, Name: name, Value: value})
		}
	}
	for slot, who := range statsheet.SlotNames {
		for lv := range PlayerStatsByLevel {
			addStructFields(add, fmt.Sprintf("%s Lv%d", who, lv+1), PlayerStatsByLevel[lv][slot])
		}
	}
	for i, n := range PlayerExpToNextByLevel {
		add(fmt.Sprintf("Lv%d", i+1), "次のレベルまで", fmt.Sprint(n))
	}
	for _, e := range EnemyDatabase {
		addStructFields(add, e.Name, e)
		add(e.Name, "ドロップ", dropsText(e.Drops))
	}
	for _, key := range slices.Sorted(maps.Keys(BossDatabase)) {
		owner := "ボス" + strings.TrimPrefix(key, "boss_")
		addStructFields(add, owner, BossDatabase[key])
		add(owner, "ドロップ", dropsText(BossDatabase[key].Drops))
	}
	for _, name := range slices.Sorted(maps.Keys(enemySkillTable)) {
		addStructFields(add, "敵の技「"+name+"」", enemySkillTable[name])
	}
	for slot, skills := range characterSkillSets {
		for _, sk := range skills {
			owner := statsheet.SlotNames[slot] + "の技「" + sk.Name + "」"
			add(owner, statsheet.FieldLabels["UnlockLevel"], fmt.Sprint(sk.UnlockLevel))
			for lv, data := range sk.Levels {
				addStructFields(add, fmt.Sprintf("%s Lv%d", owner, lv+1), data)
			}
		}
	}
	addStructFields(add, statsheet.WaitName, waitAttack)
	for _, it := range ItemDatabase {
		addStructFields(add, "アイテム「"+it.Name+"」", it)
	}
	return out
}

// addStructFields は、数値の表の1行 row の項目を、シートの列の名前で足す。
func addStructFields(add func(owner, name, value string), owner string, row any) {
	v := reflect.ValueOf(row)
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		if slices.Contains([]string{"Name", "ID", "Drops", "IsHeal", "Chance"}, name) {
			continue // 名前は持ち主の側に出る。IsHealは回復の倍率から決まる
		}
		label := name
		if l, ok := statsheet.FieldLabels[name]; ok {
			label = l
		}
		if name == "ReturnPosition" { // シートのCTは100−復帰位置
			add(owner, label, fmt.Sprint(atbMax-v.Field(i).Float()))
			continue
		}
		add(owner, label, fieldText(v.Field(i).Interface()))
	}
}

var (
	targetTexts = map[SkillTarget]string{TargetSingle: "1人", TargetAll: "全員", TargetBoth: "1人か全員", TargetSelf: "自分", TargetOther: "なし"}
	// effectTargetTexts は、技の対象とちがう相手にかかる効果の相手。
	effectTargetTexts = map[EffectTarget]string{EffectToSelf: "自分", EffectToAllies: "味方全員", EffectToEnemies: "敵全員"}
	elementTexts      = map[Element]string{ElemPhysicalNone: "物", ElemMagicNone: "魔", ElemFire: "火", ElemLightning: "雷", ElemIce: "氷", ElemWind: "風"}
)

// fieldText は1マスの中身。0やなしなら空。
func fieldText(value any) string {
	var parts []string
	switch v := value.(type) {
	case SkillTarget:
		return targetTexts[v]
	case Element:
		return elementTexts[v]
	case bool:
		if v {
			return "あり"
		}
		return ""
	case [elementalTypeCount]int:
		return strings.Trim(fmt.Sprint(v), "[]")
	case []EnemySkillUse:
		for _, u := range v {
			if u.Chance == 0 {
				parts = append(parts, u.Name)
			} else {
				parts = append(parts, fmt.Sprintf("%s %d％", u.Name, u.Chance))
			}
		}
		return strings.Join(parts, "、")
	case []SkillEffect:
		for _, e := range v {
			parts = append(parts, effectText(e))
		}
		return strings.Join(parts, "、")
	case PlayerStats:
		addStructFields(func(_, name, value string) { parts = append(parts, name+"+"+value) }, "", v)
		return strings.Join(parts, " ")
	}
	if reflect.ValueOf(value).IsZero() {
		return ""
	}
	return fmt.Sprint(value)
}

// effectStatName は、効果で変わる能力の、シートでの名前と、上げる効果か。
func effectStatName(t EffectType) (name string, up bool) {
	for stat, e := range sheetBuffs {
		if e == t {
			return statsheet.StatLabel(stat), true
		}
	}
	for stat, e := range sheetDebuffs {
		if e == t {
			return statsheet.StatLabel(stat), false
		}
	}
	return "", false
}

func effectText(e SkillEffect) string {
	name, up := effectStatName(e.Type)
	if to := effectTargetTexts[e.To]; to != "" {
		name = to + "の" + name
	}
	if up {
		name += "アップ"
	} else {
		name += "ダウン"
	}
	name += fmt.Sprintf(" %d％", e.Percent)
	if e.PercentAll > 0 {
		name += fmt.Sprintf("(全員%d％)", e.PercentAll)
	}
	switch {
	case e.Seconds >= statsheet.UntilBattleEnd:
		name += " 戦闘が終わるまで"
	case e.Seconds > 0:
		name += fmt.Sprintf(" %v秒", e.Seconds)
	}
	return name
}

func dropsText(drops []ItemDrop) string {
	var parts []string
	for _, d := range drops {
		name := d.ItemID
		if def, ok := GetItemDef(d.ItemID); ok {
			name = def.Name
		}
		part := fmt.Sprintf("%s %d％", name, d.Percent)
		if lo, hi := max(d.MinCount, 1), max(d.MaxCount, d.MinCount, 1); hi > 1 {
			if part += fmt.Sprintf(" %d", lo); hi > lo {
				part += fmt.Sprintf("〜%d", hi)
			}
			part += "個"
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "、")
}
