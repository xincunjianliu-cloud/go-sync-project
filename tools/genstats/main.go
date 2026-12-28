// Command genstats regenerates ../../stats_generated.go (and the skill
// tables enemy_skills_generated.go, party_skills_generated.go and
// wait_attack_generated.go, the items in items_generated.go and the drops in
// drops_generated.go) from CSV data.
//
// The CSV sources are either local file paths or http(s) URLs (e.g. a
// Google Sheets tab published to the web as CSV: File > Share > Publish to
// web, choose the tab, format CSV). Configure the sources in config.json,
// then run:
//
//	go run ./tools/genstats
//
// The sheets are read and checked by internal/statsheet, which the game's
// balance test mode (balance_mode.go) uses as well. The enemy and boss
// sheets have a 技 column listing skill names from the 敵の技 sheet, e.g.
// "体当たり、噛みつき". While enemySkillsURL is empty the 敵の技 sheet is not
// read: the names are checked against the skills already in
// enemy_skills_generated.go, which is left as it is. Any mistake stops
// generation and all of them are listed.
package main

import (
	"fmt"
	"go/format"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"my-rpg/internal/statsheet"
)

const (
	elementalTypeCount = 4 // must match elementalTypeCount in skill.go

	outputPath           = "stats_generated.go"
	skillOutputPath      = "enemy_skills_generated.go"
	partySkillOutputPath = "party_skills_generated.go"
	waitAttackOutputPath = "wait_attack_generated.go"
	spriteLayoutPath     = "battle_sprite_layout.go"
	configPath           = "tools/genstats/config.json"
)

var (
	// skillEntryRe matches one generated enemySkillTable entry, which
	// generateSkills always writes on one line.
	skillEntryRe = regexp.MustCompile(`(?m)^\t"([^"]+)":\s*\{Name: .*\},$`)
	// skillRuleRe matches the fields of an entry that say when it is used.
	skillRuleRe  = regexp.MustCompile(`, (MinHP|BelowHP|OnceBelow): (\d+)`)
	skillAfterRe = regexp.MustCompile(`, After: "([^"]+)"`)
)

// loadGameSkills reads the skills already in enemy_skills_generated.go as
// name → when it is used.
func loadGameSkills(path string) (map[string]statsheet.SkillRule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	skills := map[string]statsheet.SkillRule{}
	for _, m := range skillEntryRe.FindAllStringSubmatch(string(data), -1) {
		var rule statsheet.SkillRule
		for _, f := range skillRuleRe.FindAllStringSubmatch(m[0], -1) {
			v, _ := strconv.Atoi(f[2])
			switch f[1] {
			case "MinHP":
				rule.MinHP = v
			case "BelowHP":
				rule.BelowHP = v
			case "OnceBelow":
				rule.OnceBelow = v
			}
		}
		if after := skillAfterRe.FindStringSubmatch(m[0]); after != nil {
			rule.After = after[1]
		}
		skills[m[1]] = rule
	}
	if len(skills) == 0 {
		return nil, fmt.Errorf("%s: no skills found in enemySkillTable", path)
	}
	return skills, nil
}

// skillUsesLiteral writes an enemy's 技 column as a []EnemySkillUse literal.
func skillUsesLiteral(list []statsheet.SkillUse) string {
	q := make([]string, len(list))
	for i, s := range list {
		q[i] = fmt.Sprintf("{Name: %q, Chance: %d}", s.Name, s.Chance)
	}
	return "[]EnemySkillUse{" + strings.Join(q, ", ") + "}"
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "genstats:", err)
		os.Exit(1)
	}
}

func run() error {
	cfgData, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	cfg, err := statsheet.LoadConfig(cfgData)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	gameSkills, err := loadGameSkills(skillOutputPath)
	if err != nil {
		return fmt.Errorf("skill table: %w", err)
	}
	partyNames, err := loadPartySkillNames(spriteLayoutPath)
	if err != nil {
		return fmt.Errorf("party skill names: %w", err)
	}
	gameItems, err := loadGameItems(itemOutputPath)
	if err != nil {
		return fmt.Errorf("item table: %w", err)
	}
	data, err := statsheet.Load(cfg, fetch, statsheet.Game{EnemySkills: gameSkills, PartySkills: partyNames, Items: gameItems})
	if err != nil {
		return err
	}
	if len(data.Unsupported) > 0 {
		// お試しモードでは無いものとして戦えるが、本番には入れない。
		return fmt.Errorf("効果の列に、ゲームがまだできない書き方があります(先にプログラムで足してもらうか、消してください):\n%s",
			strings.Join(data.Unsupported, "\n"))
	}
	for _, list := range []struct {
		name string
		rows []statsheet.Enemy
	}{{"enemies", data.Enemies}, {"bosses", data.Bosses}} {
		if !anySkills(list.rows) {
			fmt.Fprintf(os.Stderr, "genstats: warning: the %s sheet lists no skills (技 column); all of them will use only their normal attack\n", list.name)
		}
	}

	// 途中で失敗しても、そこまでに書いた分の変わったところは出す。
	var changes []string
	defer func() {
		for _, line := range changeReport(changes) {
			fmt.Println(line)
		}
	}()
	writeGenerated := func(path string, gen func() ([]byte, error)) error {
		list, err := writeGenerated(path, gen)
		changes = append(changes, list...)
		return err
	}

	if err := writeGenerated(outputPath, func() ([]byte, error) { return generate(data) }); err != nil {
		return err
	}
	fmt.Printf("  (%d levels, %d enemies, %d bosses)\n", statsheet.PlayerLevels, len(data.Enemies), len(data.Bosses))

	if data.EnemySkills == nil {
		fmt.Printf("enemySkillsURL is empty: %s left as it is\n", skillOutputPath)
	} else if err := writeGenerated(skillOutputPath, func() ([]byte, error) { return generateSkills(data.EnemySkills) }); err != nil {
		return err
	}
	if data.PartySkills == nil {
		fmt.Printf("partySkillsURL is empty: %s left as it is\n", partySkillOutputPath)
	} else if err := writeGenerated(partySkillOutputPath, func() ([]byte, error) { return generatePartySkills(data.PartySkills) }); err != nil {
		return err
	}
	if data.WaitAttack == nil {
		fmt.Printf("no %s row (キャラ %s) in the 味方の技 sheet: %s left as it is\n", statsheet.WaitName, statsheet.WaitWho, waitAttackOutputPath)
	} else if err := writeGenerated(waitAttackOutputPath, func() ([]byte, error) { return generateWaitAttack(*data.WaitAttack) }); err != nil {
		return err
	}
	if data.Items == nil {
		fmt.Printf("itemsURL is empty: %s left as it is\n", itemOutputPath)
	} else if err := writeGenerated(itemOutputPath, func() ([]byte, error) { return generateItems(data.Items) }); err != nil {
		return err
	} else {
		for _, line := range itemChanges(gameItems, data.Items) {
			fmt.Println(line)
		}
	}
	if data.Drops == nil {
		fmt.Printf("no ドロップ columns in the enemy and boss sheets: %s left as it is\n", dropOutputPath)
	} else if err := writeGenerated(dropOutputPath, func() ([]byte, error) { return generateDrops(data) }); err != nil {
		return err
	}
	return nil
}

// writeGenerated writes a generated file and returns what changed in it
// (changes.go).
func writeGenerated(path string, gen func() ([]byte, error)) (changes []string, err error) {
	src, err := gen()
	if err != nil {
		return nil, fmt.Errorf("generate %s: %w", path, err)
	}
	if before, err := os.ReadFile(path); err == nil {
		if changes, err = tableChanges(before, src); err != nil {
			fmt.Fprintf(os.Stderr, "genstats: warning: %s の前の中身を読めないので、変わった数値は出せません: %v\n", path, err)
		}
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	fmt.Printf("wrote %s\n", path)
	return changes, nil
}

// debuffConsts maps statsheet.DebuffStats to the game's EffectType names.
var debuffConsts = map[string]string{
	"物攻": "EffectDebuffPhysAtk",
	"魔攻": "EffectDebuffMagicAtk",
	"攻撃": "EffectDebuffAtk",
	"物防": "EffectDebuffPhysicalDef",
	"魔防": "EffectDebuffMagicDef",
	"防御": "EffectDebuffDefBoth",
}

// generateSkills writes enemySkillTable, one entry per line
// (loadGameSkills reads it back that way).
func generateSkills(skills []statsheet.EnemySkill) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// Code generated by tools/genstats from the 敵の技 sheet. DO NOT EDIT.\n")
	b.WriteString("// Regenerate with: go run ./tools/genstats\n\n")
	b.WriteString("package main\n\n")
	b.WriteString("var enemySkillTable = map[string]EnemySkill{\n")
	for _, sk := range skills {
		target, elem := "TargetSingle", "ElemPhysicalNone"
		if sk.All {
			target = "TargetAll"
		}
		if sk.Magic {
			elem = "ElemMagicNone"
		}
		fmt.Fprintf(&b, "\t%q: {Name: %q, Target: %s, Element: %s, Power: %d, ReturnPosition: %d",
			sk.Name, sk.Name, target, elem, sk.Power, 100-sk.CT)
		if len(sk.Debuffs) > 0 {
			b.WriteString(", Effects: []SkillEffect{")
			for i, d := range sk.Debuffs {
				c, ok := debuffConsts[d.Stat]
				if !ok {
					return nil, fmt.Errorf("no EffectType for %q (add it to debuffConsts)", d.Stat)
				}
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "{Type: %s, Percent: %d, Seconds: %d}", c, d.Percent, d.Seconds)
			}
			b.WriteString("}")
		}
		if sk.Knockback > 0 {
			fmt.Fprintf(&b, ", Knockback: %d", sk.Knockback)
		}
		if sk.Repeat {
			b.WriteString(", Repeat: true")
		}
		if err := writeEnemySkillExtras(&b, sk); err != nil {
			return nil, err
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n")
	out, err := format.Source([]byte(b.String()))
	if err != nil {
		return nil, fmt.Errorf("gofmt: %w (this is a bug in genstats)", err)
	}
	return out, nil
}

// writeEnemySkillExtras writes the fields only some skills have, in
// EnemySkill's order, leaving out the ones that are not set.
func writeEnemySkillExtras(b *strings.Builder, sk statsheet.EnemySkill) error {
	num := func(field string, v int) {
		if v != 0 {
			fmt.Fprintf(b, ", %s: %d", field, v)
		}
	}
	stats := func(field string, list []statsheet.StatEffect) error {
		if len(list) == 0 {
			return nil
		}
		fmt.Fprintf(b, ", %s: []SkillEffect{", field)
		for i, e := range list {
			consts := debuffConsts
			if e.Up {
				consts = buffConsts
			}
			c, ok := consts[e.Stat]
			if !ok {
				return fmt.Errorf("no EffectType for %q (up: %v)", e.Stat, e.Up)
			}
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "{Type: %s, Percent: %d, Seconds: %d}", c, e.Percent, e.Seconds)
		}
		b.WriteString("}")
		return nil
	}
	num("SealSeconds", sk.SealSeconds)
	if sk.HPToOne {
		b.WriteString(", HPToOne: true")
	}
	num("MaxHPPercent", sk.MaxHPPercent)
	num("DrainNum", sk.DrainNum)
	num("DrainDen", sk.DrainDen)
	num("DrainMax", sk.DrainMax)
	num("SelfHealPercent", sk.SelfHealPercent)
	num("SelfLoss", sk.SelfLoss)
	num("SelfLossPercent", sk.SelfLossPercent)
	if err := stats("SelfEffects", sk.Self); err != nil {
		return err
	}
	num("TeamHealPercent", sk.TeamHealPercent)
	if err := stats("TeamEffects", sk.Team); err != nil {
		return err
	}
	num("CounterSeconds", sk.CounterSeconds)
	num("CounterBonus", sk.CounterBonus)
	if sk.CounterSkill != "" {
		fmt.Fprintf(b, ", CounterSkill: %q", sk.CounterSkill)
	}
	num("InvincibleSeconds", sk.InvincibleSeconds)
	num("WeakSeconds", sk.WeakSeconds)
	if sk.DefToOne {
		b.WriteString(", DefToOne: true")
	}
	num("DamagePercent", sk.DamagePercent)
	if sk.GaugeToZero {
		b.WriteString(", GaugeToZero: true")
	}
	num("MinHP", sk.MinHP)
	num("BelowHP", sk.BelowHP)
	num("OnceBelow", sk.OnceBelow)
	if sk.After != "" {
		fmt.Fprintf(b, ", After: %q", sk.After)
	}
	return nil
}

func anySkills(rows []statsheet.Enemy) bool {
	for _, r := range rows {
		if len(r.Skills) > 0 {
			return true
		}
	}
	return false
}

// fetch reads a local path or an http(s) URL.
func fetch(source string) ([]byte, error) {
	if !strings.HasPrefix(source, "http://") && !strings.HasPrefix(source, "https://") {
		return os.ReadFile(source)
	}
	resp, err := http.Get(source)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %s", source, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

var elemConsts = map[string]string{
	"none":      "ElemPhysicalNone",
	"fire":      "ElemFire",
	"lightning": "ElemLightning",
	"ice":       "ElemIce",
	"wind":      "ElemWind",
}

// bossIndex extracts N from a "boss_N" key, returning a 0-based index.
func bossIndex(key string) (int, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(key, "boss_"))
	if err != nil {
		return 0, fmt.Errorf("boss key %q: %w", key, err)
	}
	return n - 1, nil
}

func generate(data *statsheet.Data) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// Code generated by tools/genstats from spreadsheet data. DO NOT EDIT.\n")
	b.WriteString("// Regenerate with: go run ./tools/genstats\n")
	b.WriteString("// Drop tables live in drops_generated.go; skills in enemy_skills_generated.go.\n\n")
	b.WriteString("package main\n\n")

	fmt.Fprintf(&b, "var PlayerStatsByLevel = [%d][%d]PlayerStats{\n", statsheet.PlayerLevels, statsheet.PartySize)
	for _, party := range data.Players {
		b.WriteString("\t{\n")
		for _, r := range party {
			fmt.Fprintf(&b, "\t\t{HP: %d, MP: %d, PhysAtk: %d, MagicAtk: %d, PhysDef: %d, MagicDef: %d, Spd: %d, Luck: %d},\n",
				r.HP, r.MP, r.PhysAtk, r.MagicAtk, r.PhysDef, r.MagicDef, r.Spd, r.Luck)
		}
		b.WriteString("\t},\n")
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "var PlayerExpToNextByLevel = [%d]int{\n", statsheet.PlayerLevels)
	for _, v := range data.ExpToNext {
		fmt.Fprintf(&b, "\t%d,\n", v)
	}
	b.WriteString("}\n\n")

	b.WriteString("var EnemyDatabase = []EnemyStats{\n")
	for _, e := range data.Enemies {
		writeEnemy(&b, "", strconv.Quote(e.Name), "enemyDrops", e)
	}
	b.WriteString("}\n\n")

	b.WriteString("var BossDatabase = map[string]EnemyStats{\n")
	for _, boss := range data.Bosses {
		idx, err := bossIndex(boss.Name)
		if err != nil {
			return nil, err
		}
		writeEnemy(&b, strconv.Quote(boss.Name)+": ", fmt.Sprintf("BossNames[%d]", idx), "bossDrops", boss)
	}
	b.WriteString("}\n")

	out, err := format.Source([]byte(b.String()))
	if err != nil {
		return nil, fmt.Errorf("gofmt: %w (this is a bug in genstats)", err)
	}
	return out, nil
}

// writeEnemy writes one EnemyStats literal. key is the map key part (bosses
// only), name the Go expression for Name, and drops the drop table's name.
func writeEnemy(b *strings.Builder, key, name, drops string, e statsheet.Enemy) {
	fmt.Fprintf(b, "\t%s{Name: %s, Lv: %d, Exp: %d, HP: %d, PhysAtk: %d, MagicAtk: %d, PhysDef: %d, MagicDef: %d, Spd: %d, SP: %d, ElementResist: [%d]int{%d, %d, %d, %d},\n",
		key, name, e.Lv, e.Exp, e.HP, e.PhysAtk, e.MagicAtk, e.PhysDef, e.MagicDef, e.Spd, e.SP,
		elementalTypeCount, e.Resist[0], e.Resist[1], e.Resist[2], e.Resist[3])
	fmt.Fprintf(b, "\t\tDrops: %s[%q]", drops, e.Name)
	if len(e.Skills) > 0 {
		fmt.Fprintf(b, ", Skills: %s", skillUsesLiteral(e.Skills))
	}
	b.WriteString("},\n")
}
