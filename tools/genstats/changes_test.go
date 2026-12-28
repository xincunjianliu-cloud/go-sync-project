package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"my-rpg/internal/statsheet"
)

// 今の表を書きかえて、変わったところだけが、シートの言葉で出ることを確かめる。
func TestTableChanges(t *testing.T) {
	tests := []struct {
		name, src, old, new string
		want                []string
	}{
		{"敵の数値", `package p
var EnemyDatabase = []EnemyStats{
	{Name: "オーク1", Lv: 3, HP: 60, PhysAtk: 9, Drops: enemyDrops["オーク1"], Skills: []EnemySkillUse{{Name: "粉砕撃", Chance: 30}, {Name: "突進", Chance: 10}}},
	{Name: "オーク2", Lv: 4, HP: 70},
}`, `HP: 60, PhysAtk: 9`, `HP: 80, PhysAtk: 12`, []string{"オーク1: HP 60→80、物攻 9→12"}},
		{"敵の技の列", `package p
var EnemyDatabase = []EnemyStats{{Name: "オーク1", Skills: []EnemySkillUse{{Name: "粉砕撃", Chance: 30}, {Name: "突進", Chance: 10}}}}`,
			`Chance: 30`, `Chance: 50`, []string{"オーク1: 技 粉砕撃 30％、突進 10％→粉砕撃 50％、突進 10％"}},
		{"ボス", `package p
var BossDatabase = map[string]EnemyStats{"boss_2": {Name: BossNames[1], HP: 500}}`, `500`, `450`, []string{"ボス2: HP 500→450"}},
		{"味方", `package p
var PlayerStatsByLevel = [2][4]PlayerStats{{{HP: 1}, {HP: 2}, {HP: 3}, {HP: 4}}, {{HP: 5}, {HP: 6}, {HP: 7}, {HP: 8}}}`,
			`HP: 6`, `HP: 60`, []string{statsheet.SlotNames[1] + " Lv2: HP 6→60"}},
		{"経験値", `package p
var PlayerExpToNextByLevel = [3]int{10, 20, 30}`, `20`, `25`, []string{"Lv2: 次のレベルまで 20→25"}},
		{"敵の技", `package p
var enemySkillTable = map[string]EnemySkill{"呪う": {Name: "呪う", Power: 0, ReturnPosition: 40, Effects: []SkillEffect{{Type: EffectDebuffPhysAtk, Percent: 30, Seconds: 15}}}}`,
			`ReturnPosition: 40, Effects: []SkillEffect{{Type: EffectDebuffPhysAtk, Percent: 30, Seconds: 15}}`, `ReturnPosition: 30, Repeat: true`,
			[]string{"敵の技「呪う」: CT 60→70、2回 なし→あり、効果 物攻ダウン 30％ 15秒→なし"}},
		{"味方の技", `package p
var Player1Skills = []SkillDef{{Name: "スマッシュ", UnlockLevel: 1, Levels: []SkillLevelData{{PowerSingle: 150}, {PowerSingle: 200, StatBonus: PlayerStats{PhysAtk: 20}}}}}`,
			`200, StatBonus: PlayerStats{PhysAtk: 20}`, `220, StatBonus: PlayerStats{PhysAtk: 30}, Knockback: 7`,
			[]string{statsheet.SlotNames[0] + "の技「スマッシュ」 Lv2: 1人の倍率 200→220、上がる能力 物攻+20→物攻+30、ノック 0→7"}},
		{"消えた技", `package p
var enemySkillTable = map[string]EnemySkill{"呪う": {Name: "呪う", Power: 1}}`, `"呪う": {Name: "呪う"`, `"祈る": {Name: "祈る"`,
			[]string{"敵の技「祈る」: 新しく入りました", "敵の技「呪う」: なくなりました"}},
		{"ドロップ", `package p
var enemyDrops = map[string][]ItemDrop{"スライム1": {{ItemID: "potion", Percent: 50}}}`, `50`, `70`, []string{"スライム1: ドロップ potion 50％→potion 70％"}},
	}
	for _, tt := range tests {
		if !strings.Contains(tt.src, tt.old) {
			t.Fatalf("%s: 置きかえる字がない", tt.name)
		}
		if got, err := tableChanges([]byte(tt.src), []byte(tt.src)); err != nil || len(got) != 0 {
			t.Errorf("%s: 同じ表なのに %q (%v)", tt.name, got, err)
		}
		got, err := tableChanges([]byte(tt.src), []byte(strings.Replace(tt.src, tt.old, tt.new, 1)))
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got %q\nwant %q (%v)", tt.name, got, tt.want, err)
		}
	}
}

// 本物の生成ファイルが全部読めて、どの列にもシートの言葉がある。
func TestTableFieldsOfGeneratedFiles(t *testing.T) {
	japanese := map[string]bool{"次のレベルまで": true, "ドロップ": true}
	for _, label := range statsheet.FieldLabels {
		japanese[label] = true
	}
	for _, path := range []string{outputPath, skillOutputPath, partySkillOutputPath, waitAttackOutputPath, itemOutputPath, dropOutputPath} {
		src, err := os.ReadFile("../../" + path)
		if err != nil {
			t.Fatal(err)
		}
		fields, err := tableFields(src)
		if err != nil || len(fields) == 0 {
			t.Errorf("%s: %d個 (%v)", path, len(fields), err)
		}
		for _, f := range fields {
			if f.Owner == "" || f.Value == "" && f.Name != "技" && f.Name != "ドロップ" {
				t.Errorf("%s: 読めていないマス %+v", path, f)
			}
			if !japanese[f.Name] {
				t.Errorf("%s: 「%s」の日本語が FieldLabels にない", path, f.Name)
			}
		}
	}
}

func TestChangeReport(t *testing.T) {
	if got := changeReport(nil); len(got) != 1 {
		t.Errorf("変わっていないとき = %q", got)
	}
	got := changeReport(make([]string, maxChangeLines+5))
	if len(got) != maxChangeLines+2 || !strings.Contains(got[len(got)-1], "ほか5件") {
		t.Errorf("多すぎるとき = %d行, 最後 %q", len(got), got[len(got)-1])
	}
}
