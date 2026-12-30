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
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"my-rpg/internal/sheetfile"
	"my-rpg/internal/statsheet"
)

const (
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
	data, err := statsheet.Load(cfg, sheetfile.Read, statsheet.Game{EnemySkills: gameSkills, PartySkills: partyNames, Items: gameItems})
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
		if !slices.ContainsFunc(list.rows, func(e statsheet.Enemy) bool { return len(e.Skills) > 0 }) {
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
	fmt.Printf("%d levels, %d enemies, %d bosses\n", statsheet.PlayerLevels, len(data.Enemies), len(data.Bosses))
	for _, out := range []struct {
		path string
		gen  func() ([]byte, error)
		skip bool   // シートに無いので、今のファイルのまま
		why  string // その理由
	}{
		{path: outputPath, gen: func() ([]byte, error) { return generate(data) }},
		{skillOutputPath, func() ([]byte, error) { return generateSkills(data.EnemySkills) },
			data.EnemySkills == nil, "enemySkillsURL is empty"},
		{partySkillOutputPath, func() ([]byte, error) { return generatePartySkills(data.PartySkills) },
			data.PartySkills == nil, "partySkillsURL is empty"},
		{waitAttackOutputPath, func() ([]byte, error) { return generateWaitAttack(*data.WaitAttack) },
			data.WaitAttack == nil, "no " + statsheet.WaitName + " row (キャラ " + statsheet.WaitWho + ") in the 味方の技 sheet"},
		{itemOutputPath, func() ([]byte, error) { return generateItems(data.Items) },
			data.Items == nil, "itemsURL is empty"},
		{dropOutputPath, func() ([]byte, error) { return generateDrops(data) },
			data.Drops == nil, "no ドロップ columns in the enemy and boss sheets"},
	} {
		if out.skip {
			fmt.Printf("%s: %s left as it is\n", out.why, out.path)
			continue
		}
		list, err := writeGenerated(out.path, out.gen)
		changes = append(changes, list...)
		if err != nil {
			return err
		}
	}
	for _, line := range itemChanges(gameItems, data.Items) {
		fmt.Println(line)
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

// generateSkills writes enemySkillTable, one entry per line
// (loadGameSkills reads it back that way).
func generateSkills(skills []statsheet.EnemySkill) ([]byte, error) {
	var b strings.Builder
	b.WriteString("var enemySkillTable = map[string]EnemySkill{\n")
	for _, sk := range skills {
		target, elem := "TargetSingle", "ElemPhysicalNone"
		if sk.All {
			target = "TargetAll"
		}
		if sk.Magic {
			elem = "ElemMagicNone"
		}
		var f fields
		f.text("Name", sk.Name)
		f.add("Target", target)
		f.add("Element", elem)
		f.add("Power", strconv.Itoa(sk.Power))
		f.add("ReturnPosition", strconv.Itoa(100-sk.CT))
		f.effects("Effects", sk.Debuffs)
		f.num("Knockback", sk.Knockback)
		f.flag("Repeat", sk.Repeat)
		f.effects("PartyEffects", sk.Party)
		f.num("SealSeconds", sk.SealSeconds)
		f.flag("HPToOne", sk.HPToOne)
		f.num("MaxHPPercent", sk.MaxHPPercent)
		f.num("DrainNum", sk.DrainNum)
		f.num("DrainDen", sk.DrainDen)
		f.num("DrainMax", sk.DrainMax)
		f.num("SelfHealPercent", sk.SelfHealPercent)
		f.num("SelfLoss", sk.SelfLoss)
		f.num("SelfLossPercent", sk.SelfLossPercent)
		f.effects("SelfEffects", sk.Self)
		f.num("TeamHealPercent", sk.TeamHealPercent)
		f.effects("TeamEffects", sk.Team)
		f.num("CounterSeconds", sk.CounterSeconds)
		f.num("CounterBonus", sk.CounterBonus)
		f.text("CounterSkill", sk.CounterSkill)
		f.num("InvincibleSeconds", sk.InvincibleSeconds)
		f.flag("GaugeToZero", sk.GaugeToZero)
		f.num("MinHP", sk.MinHP)
		f.num("BelowHP", sk.BelowHP)
		f.num("OnceBelow", sk.OnceBelow)
		f.text("After", sk.After)
		fmt.Fprintf(&b, "\t%q: %s,\n", sk.Name, f.literal())
	}
	b.WriteString("}\n")
	return goSource("the 敵の技 sheet", b.String())
}

func generate(data *statsheet.Data) ([]byte, error) {
	var b strings.Builder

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
		n, _ := strconv.Atoi(strings.TrimPrefix(boss.Name, "boss_"))
		writeEnemy(&b, strconv.Quote(boss.Name)+": ", fmt.Sprintf("BossNames[%d]", n-1), "bossDrops", boss)
	}
	b.WriteString("}\n")
	return goSource("spreadsheet data", b.String())
}

// writeEnemy writes one EnemyStats literal. key is the map key part (bosses
// only), name the Go expression for Name, and drops the drop table's name.
func writeEnemy(b *strings.Builder, key, name, drops string, e statsheet.Enemy) {
	fmt.Fprintf(b, "\t%s{Name: %s, Lv: %d, Exp: %d, HP: %d, PhysAtk: %d, MagicAtk: %d, PhysDef: %d, MagicDef: %d, Spd: %d, SP: %d, ElementResist: [%d]int{%d, %d, %d, %d},\n",
		key, name, e.Lv, e.Exp, e.HP, e.PhysAtk, e.MagicAtk, e.PhysDef, e.MagicDef, e.Spd, e.SP,
		len(e.Resist), e.Resist[0], e.Resist[1], e.Resist[2], e.Resist[3])
	fmt.Fprintf(b, "\t\tDrops: %s[%q]", drops, e.Name)
	if len(e.Skills) > 0 {
		fmt.Fprintf(b, ", Skills: %s", skillUsesLiteral(e.Skills))
	}
	b.WriteString("},\n")
}
