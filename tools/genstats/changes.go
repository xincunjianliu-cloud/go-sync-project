package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"my-rpg/internal/statsheet"
)

// 取り込みで変わった数値の表示。書き直す前と後の *_generated.go を読み比べて、
// 「オーク1: HP 60→80」のような行にする。

// valueLabels は、ゲームの定数の名前をシートの言葉にする。
var valueLabels = func() map[string]string {
	m := map[string]string{
		"true": "あり", "false": "なし",
		"TargetSingle": "1人", "TargetAll": "全員", "TargetBoth": "1人か全員", "TargetSelf": "自分", "TargetOther": "なし",
		"ElemPhysicalNone": "物", "ElemMagicNone": "魔", "ElemFire": "火", "ElemLightning": "雷", "ElemIce": "氷", "ElemWind": "風",
		"EffectToSelf": "自分に", "EffectToAllies": "味方全員に", "EffectToEnemies": "敵全員に",
	}
	for stat, c := range debuffConsts {
		m[c] = stat + "ダウン"
	}
	for stat, c := range buffConsts {
		m[c] = stat + "アップ"
	}
	return m
}()

var partySkillVarRe = regexp.MustCompile(`^Player(\d)Skills$`)

// tableFields は、genstatsが書いたGoのソースの表を、上から順にマスに分ける。
func tableFields(src []byte) ([]statsheet.Field, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "generated.go", src, 0)
	if err != nil {
		return nil, err
	}
	var out []statsheet.Field
	add := func(owner, name, value string) {
		out = append(out, statsheet.Field{Owner: owner, Name: name, Value: value})
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			v, ok := spec.(*ast.ValueSpec)
			if !ok || len(v.Names) != 1 || len(v.Values) != 1 {
				continue
			}
			table, ok := v.Values[0].(*ast.CompositeLit)
			if !ok {
				continue
			}
			name := v.Names[0].Name
			party := partySkillVarRe.FindStringSubmatch(name)
			for i, elt := range table.Elts {
				key, value := "", elt
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					key, value = renderValue(kv.Key), kv.Value
				}
				row, _ := value.(*ast.CompositeLit)
				switch {
				case name == "PlayerStatsByLevel" && row != nil:
					for who, stats := range row.Elts {
						structFields(add, fmt.Sprintf("%s Lv%d", statsheet.SlotNames[who], i+1), stats)
					}
				case name == "PlayerExpToNextByLevel":
					add(fmt.Sprintf("Lv%d", i+1), "次のレベルまで", renderValue(value))
				case name == "EnemyDatabase":
					structFields(add, stringField(row, "Name"), value)
				case name == "BossDatabase":
					structFields(add, bossLabel(key), value)
				case name == "enemySkillTable":
					structFields(add, "敵の技「"+key+"」", value)
				case party != nil:
					slot, _ := strconv.Atoi(party[1])
					partySkillFields(add, statsheet.SlotNames[slot-1]+"の技「"+stringField(row, "Name")+"」", row)
				case name == "ItemDatabase":
					structFields(add, "アイテム「"+stringField(row, "Name")+"」", value)
				case name == "enemyDrops":
					add(key, "ドロップ", renderValue(value))
				case name == "bossDrops":
					add(bossLabel(key), "ドロップ", renderValue(value))
				}
			}
			if name == "waitAttack" {
				structFields(add, statsheet.WaitName, table)
			}
		}
	}
	return out, nil
}

func bossLabel(key string) string { return "ボス" + strings.TrimPrefix(key, "boss_") }

func structFields(add func(owner, name, value string), owner string, expr ast.Expr) {
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		name, value := renderValue(kv.Key), renderValue(kv.Value)
		if name == "Name" || name == "ID" || name == "Drops" || name == "IsHeal" {
			continue // 名前は持ち主の側に出る。ドロップは別の表、IsHealは回復の倍率から決まる
		}
		if name == "ReturnPosition" { // シートのCTは100−復帰位置
			if n, err := strconv.ParseFloat(value, 64); err == nil {
				value = strconv.FormatFloat(100-n, 'f', -1, 64)
			}
		}
		if label, ok := statsheet.FieldLabels[name]; ok {
			name = label
		}
		add(owner, name, value)
	}
}

func partySkillFields(add func(owner, name, value string), owner string, skill *ast.CompositeLit) {
	if skill == nil {
		return
	}
	for _, elt := range skill.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch name := renderValue(kv.Key); name {
		case "Levels":
			if levels, ok := kv.Value.(*ast.CompositeLit); ok {
				for i, lv := range levels.Elts {
					structFields(add, fmt.Sprintf("%s Lv%d", owner, i+1), lv)
				}
			}
		case "UnlockLevel":
			add(owner, statsheet.FieldLabels[name], renderValue(kv.Value))
		}
	}
}

func stringField(lit *ast.CompositeLit, name string) string {
	if lit != nil {
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok && renderValue(kv.Key) == name {
				return renderValue(kv.Value)
			}
		}
	}
	return ""
}

// renderValue は値を短い言葉にする。技の一覧や効果のような入れ子は、1つ分を
// 空白で、いくつかあれば「、」でつなぐ。
func renderValue(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(e.Value); err == nil && e.Kind == token.STRING {
			return s
		}
		return e.Value
	case *ast.Ident:
		if label, ok := valueLabels[e.Name]; ok {
			return label
		}
		return e.Name
	case *ast.CompositeLit:
		sep := " "
		var parts []string
		for _, elt := range e.Elts {
			switch v := elt.(type) {
			case *ast.KeyValueExpr:
				part := renderValue(v.Value)
				// 能力の足し算と個数は、どの項目の数かも書く。
				if name := renderValue(v.Key); slices.Contains([]string{"HP", "MP", "PhysAtk", "MagicAtk", "PhysDef", "MagicDef", "Spd", "Luck"}, name) {
					part = statsheet.FieldLabels[name] + "+" + part
				}
				switch renderValue(v.Key) {
				case "Percent", "PercentAll", "Chance":
					part += "％"
				case "Seconds":
					part += "秒"
				}
				parts = append(parts, part)
			case *ast.CompositeLit:
				sep = "、"
				parts = append(parts, renderValue(v))
			default:
				parts = append(parts, renderValue(v))
			}
		}
		return strings.Join(parts, sep)
	}
	return ""
}

// tableChanges は、表の前と後で変わったところを、持ち主ごとに1行にする。
func tableChanges(before, after []byte) ([]string, error) {
	old, err := tableFields(before)
	if err != nil {
		return nil, err
	}
	now, err := tableFields(after)
	if err != nil {
		return nil, err
	}
	return statsheet.Changes(old, now), nil
}

// maxChangeLines は表示する行の上限。レベルの表を丸ごと直すと何百行にもなる。
const maxChangeLines = 60

// changeReport は、画面に出す行。
func changeReport(changes []string) []string {
	if len(changes) == 0 {
		return []string{"数値は前と同じでした"}
	}
	out := []string{fmt.Sprintf("==== 変わった数値(%d件) ====", len(changes))}
	for _, c := range changes[:min(len(changes), maxChangeLines)] {
		out = append(out, "  "+c)
	}
	if rest := len(changes) - maxChangeLines; rest > 0 {
		out = append(out, fmt.Sprintf("  ほか%d件(全部見るには GitHub Desktop で *_generated.go を開く)", rest))
	}
	return out
}
