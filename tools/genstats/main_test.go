package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"my-rpg/internal/statsheet"
)

func seedConfig() statsheet.Config {
	return statsheet.Config{
		PlayerStatsURL: "seed/player_stats.csv",
		PlayerExpURL:   "seed/player_exp.csv",
		EnemiesURL:     "seed/enemies.csv",
		BossesURL:      "seed/bosses.csv",
		EnemySkillsURL: "seed/enemy_skills.csv",
		ItemsURL:       "seed/items.csv", // the 敵・ボス seeds have ドロップ columns naming these items
	}
}

// The seed CSVs (same layout as the published sheets) parse, 技 column
// included, and the generated code carries the skill names.
func TestSeedSkillsColumn(t *testing.T) {
	data, err := statsheet.Load(seedConfig(), os.ReadFile, statsheet.Game{})
	if err != nil {
		t.Fatal(err)
	}
	if got := data.Enemies[0].Skills; len(got) != 2 || got[0] != (statsheet.SkillUse{Name: "たいあたり", Chance: 30}) {
		t.Errorf("%s skills = %v, want たいあたり and 一緒に休もうよ", data.Enemies[0].Name, got)
	}
	if got := data.Bosses[0].Skills; len(got) != 6 {
		t.Errorf("%s skills = %v, want 6 skills", data.Bosses[0].Name, got)
	}
	if len(data.Unsupported) > 0 {
		t.Errorf("unsupported = %q", data.Unsupported)
	}
	src, err := generate(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `Skills: []EnemySkillUse{{Name: "一度目のノック", Chance: 30}, {Name: "二度目のノック", Chance: 0}`) {
		t.Error("generated code is missing boss_1's Skills")
	}
}

// generateSkills writes every effect, and loadGameSkills reads the names and
// rules back from what it wrote.
func TestGenerateSkillsRoundTrip(t *testing.T) {
	data, err := statsheet.Load(seedConfig(), os.ReadFile, statsheet.Game{})
	if err != nil {
		t.Fatal(err)
	}
	// 吸収の上限は、今どの技も使っていないので、ここで足して書き出しを確かめる。
	for _, sk := range data.EnemySkills {
		if sk.Name == "命運収奪" {
			sk.Name, sk.DrainMax = "上限つき", 100
			data.EnemySkills = append(data.EnemySkills, sk)
			break
		}
	}
	src, err := generateSkills(data.EnemySkills)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`DrainNum: 1, DrainDen: 2},`,
		`"怪しい液体": {Name: "怪しい液体", Target: TargetSingle, Element: ElemPhysicalNone, Power: 0, MPCost: 0, ReturnPosition: 30, Effects: []SkillEffect{{Type: EffectDebuffDefBoth, Percent: 10, Seconds: 15}}},`,
		`SealSeconds: 60},`,
		`HPToOne: true},`,
		`DrainNum: 1, DrainDen: 2, DrainMax: 100},`,
		`SelfLossPercent: 100},`,
		`SelfLossPercent: 10},`,
		`TeamHealPercent: 30},`,
		`TeamEffects: []SkillEffect{{Type: EffectBuffAtkUp, Percent: 60, Seconds: 15}}},`,
		`CounterSeconds: 20, CounterBonus: 25, CounterSkill: "スマッシュ=Ω", MinHP: 40, BelowHP: 60},`,
		`WeakSeconds: 20, DefToOne: true, DamagePercent: 1000},`,
		`InvincibleSeconds: 20},`,
		`MaxHPPercent: 75, After: "運命の宣告"},`,
		`SelfEffects: []SkillEffect{{Type: EffectBuffDefBothUp, Percent: 30, Seconds: 180}}, GaugeToZero: true, OnceBelow: 20},`,
		`"溶ける": {Name: "溶ける", Target: TargetAll, Element: ElemPhysicalNone, Power: 0, MPCost: 0, ReturnPosition: 20, Knockback: 30},`,
		`Repeat: true},`,
	} {
		if !strings.Contains(strings.Join(strings.Fields(string(src)), " "), want) {
			t.Errorf("generated skills missing %s\n%s", want, src)
		}
	}
	path := t.TempDir() + "/skills.go"
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadGameSkills(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]statsheet.SkillRule{}
	for _, sk := range data.EnemySkills {
		want[sk.Name] = statsheet.SkillRule{MinHP: sk.MinHP, BelowHP: sk.BelowHP, OnceBelow: sk.OnceBelow, After: sk.After}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("loadGameSkills = %v, want %v", got, want)
	}
}

// Every stat the 効果 column can lower has an EffectType.
func TestDebuffConstsComplete(t *testing.T) {
	for _, s := range statsheet.DebuffStats {
		if _, ok := debuffConsts[s]; !ok {
			t.Errorf("debuffConsts has no %q", s)
		}
	}
}

// The committed table can be read back (the game's skills are used while
// enemySkillsURL is empty).
func TestLoadCommittedSkills(t *testing.T) {
	if _, err := loadGameSkills("../../" + skillOutputPath); err != nil {
		t.Fatal(err)
	}
}

// The party skill names come from the game's sprite table, and the seed
// party skill sheet generates code with every kind of field.
func TestGeneratePartySkills(t *testing.T) {
	names, err := loadPartySkillNames("../../" + spriteLayoutPath)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		if len(n) != 6 {
			t.Errorf("%s: %d skill names %v", statsheet.SlotNames[i], len(n), n)
		}
	}
	cfg := seedConfig()
	cfg.PartySkillsURL = "seed/party_skills.csv"
	data, err := statsheet.Load(cfg, os.ReadFile, statsheet.Game{PartySkills: names})
	if err != nil {
		t.Fatal(err)
	}
	src, err := generatePartySkills(data.PartySkills)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"var Player4Skills = []SkillDef{",
		`Element: ElemFire, Physical: true, PowerSingle: 200`,
		`Effects: []SkillEffect{{Type: EffectDebuffMagicDef, Percent: 10, PercentAll: 5, Seconds: 10}}`,
		`Effects: []SkillEffect{{Type: EffectBuffPhysDefUp, Percent: 20}}`,
		`IsHeal: true, ReturnPosition: 50`,
		`CounterSeconds: 30, CounterBonus: 50`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("generated party skills missing %s", want)
		}
	}
	if data.WaitAttack == nil {
		t.Fatal("the seed has no たいき row")
	}
	wait, err := generateWaitAttack(*data.WaitAttack)
	if err != nil {
		t.Fatal(err)
	}
	if want := "var waitAttack = SkillLevelData{Description: \"味方全員と連携して大ダメージを与える\", Target: TargetSingle, Element: ElemPhysicalNone, PowerSingle: 200, MPCost: 0, ReturnPosition: 5, GaugePoint: 0}\n"; !strings.HasSuffix(string(wait), want) {
		t.Errorf("generated wait attack:\n%s", wait)
	}
	for _, s := range statsheet.BuffStats {
		if _, ok := buffConsts[s]; !ok {
			t.Errorf("buffConsts has no %q", s)
		}
	}
}

// The アイテム and ドロップ seeds generate Go that loadGameItems reads back,
// and the committed items_generated.go can be read too.
func TestGenerateItemsAndDrops(t *testing.T) {
	if _, err := loadGameItems("../../" + itemOutputPath); err != nil {
		t.Fatal(err)
	}
	gameItems := []statsheet.GameItem{{ID: "phoenix_down", Name: "不死鳥の息吹缶"}}
	cfg := seedConfig()
	data, err := statsheet.Load(cfg, os.ReadFile, statsheet.Game{Items: gameItems})
	if err != nil {
		t.Fatal(err)
	}
	src, err := generateItems(data.Items)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "items.go")
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	back, err := loadGameItems(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != len(data.Items) {
		t.Fatalf("read back %d items, want %d", len(back), len(data.Items))
	}
	for i, it := range data.Items {
		if back[i] != (statsheet.GameItem{ID: it.ID, Name: it.Name}) {
			t.Errorf("item %d read back as %+v, want %s %s", i, back[i], it.ID, it.Name)
		}
	}
	for _, want := range []string{
		`{ID: "phoenix_down", Name: "不死鳥の息吹缶"`,
		`HealHPPercent: 25, Revive: true, GaugePoint: 1, ReturnPosition: 50`,
		`Target: TargetOther, GuaranteedEscape: true, UsableInBattle: true}`,
		`NextActionCTReduction: 2, UsableInBattle: true}`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("generated items missing %s", want)
		}
	}
	src, err = generateDrops(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"var enemyDrops = map[string][]ItemDrop{",
		`"boss_3": {{ItemID: "phoenix_down", Percent: 100}},`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("generated drops missing %s", want)
		}
	}
}

// itemChanges names the renamed and the new items, and nothing else.
func TestItemChanges(t *testing.T) {
	before := []statsheet.GameItem{{ID: "potion", Name: "絆創膏"}, {ID: "ether", Name: "エナドリ"}}
	after := []statsheet.Item{{ID: "potion", Name: "ばんそうこう"}, {ID: "ether", Name: "エナドリ"}, {ID: "item_3", Name: "メガばんそう"}}
	want := []string{"アイテムの名前を変えました: 「絆創膏」→「ばんそうこう」", "新しいアイテム: 「メガばんそう」"}
	if got := itemChanges(before, after); !reflect.DeepEqual(got, want) {
		t.Errorf("itemChanges = %q, want %q", got, want)
	}
}
