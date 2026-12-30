package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"my-rpg/internal/statsheet"
)

// spriteRowEntryRe matches one `"技名": 7,` entry of partySkillSpriteRow.
var spriteRowEntryRe = regexp.MustCompile(`"([^"]+)":\s*\d+`)

// loadPartySkillNames reads each character's skill names from
// partySkillSpriteRow (battle_sprite_layout.go): the party skill sheet must
// list exactly those, since the art, sounds and saves use the names.
func loadPartySkillNames(path string) ([statsheet.PartySize][]string, error) {
	var out [statsheet.PartySize][]string
	data, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	src := strings.ReplaceAll(string(data), "\r\n", "\n")
	start := strings.Index(src, "var partySkillSpriteRow")
	if start < 0 {
		return out, fmt.Errorf("%s: partySkillSpriteRow not found", path)
	}
	end := strings.Index(src[start:], "\n}\n")
	blocks := strings.Split(src[start:start+end], "\n\t{")[1:]
	if len(blocks) != statsheet.PartySize {
		return out, fmt.Errorf("%s: partySkillSpriteRow has %d characters, want %d", path, len(blocks), statsheet.PartySize)
	}
	for i, b := range blocks {
		for _, m := range spriteRowEntryRe.FindAllStringSubmatch(b, -1) {
			out[i] = append(out[i], m[1])
		}
	}
	return out, nil
}

// generatePartySkills writes Player1Skills..Player4Skills. The conversion
// must match sheetPartySkillLevel in balance_mode.go (the game's tests check
// the two agree).
func generatePartySkills(party [][]statsheet.PartySkill) ([]byte, error) {
	var b strings.Builder
	for slot, skills := range party {
		fmt.Fprintf(&b, "\n// Player%dSkills is player_%d's (%s) skill set, in the sheet's order.\n", slot+1, slot+1, statsheet.SlotNames[slot])
		fmt.Fprintf(&b, "var Player%dSkills = []SkillDef{\n", slot+1)
		for _, sk := range skills {
			fmt.Fprintf(&b, "\t{Name: %q, UnlockLevel: %d, Levels: []SkillLevelData{\n", sk.Name, sk.UnlockLevel)
			for _, l := range sk.Levels {
				b.WriteString("\t\t" + partyLevelLiteral(l) + ",\n")
			}
			b.WriteString("\t}},\n")
		}
		b.WriteString("}\n")
	}
	return goSource("the 味方の技 sheet", b.String())
}

// generateWaitAttack writes waitAttack, the attack of the whole party waiting.
func generateWaitAttack(l statsheet.PartySkillLevel) ([]byte, error) {
	return goSource("the 味方の技 sheet", "// waitAttack is the attack once all four party members wait (たいき).\n"+
		"var waitAttack = SkillLevelData"+partyLevelLiteral(l)+"\n")
}

func partyLevelLiteral(l statsheet.PartySkillLevel) string {
	isHeal := l.HealSingle > 0 || l.HealAll > 0
	elem := elemConsts[l.Element]
	if l.Element == "none" && l.Magic {
		elem = "ElemMagicNone"
	}
	var bonus fields
	bonus.num("HP", l.StatBonus.HP)
	bonus.num("MP", l.StatBonus.MP)
	bonus.num("PhysAtk", l.StatBonus.PhysAtk)
	bonus.num("MagicAtk", l.StatBonus.MagicAtk)
	bonus.num("PhysDef", l.StatBonus.PhysDef)
	bonus.num("MagicDef", l.StatBonus.MagicDef)
	bonus.num("Spd", l.StatBonus.Spd)
	bonus.num("Luck", l.StatBonus.Luck)

	var f fields
	f.add("Description", strconv.Quote(l.Description))
	f.add("Target", targetConsts[l.Target])
	f.add("Element", elem)
	f.flag("Physical", l.Element != "none" && !l.Magic)
	f.num("PowerSingle", l.PowerSingle)
	f.num("PowerAll", l.PowerAll)
	f.float("HealMultiplierSingle", l.HealSingle)
	f.float("HealMultiplierAll", l.HealAll)
	f.add("MPCost", strconv.Itoa(l.MP))
	f.effects("Effects", l.Effects)
	f.flag("IsHeal", isHeal)
	f.flag("Ally", l.Ally && !isHeal && l.ReviveHPPercent == 0)
	f.add("ReturnPosition", strconv.Itoa(100-l.CT))
	f.add("GaugePoint", strconv.Itoa(l.TP))
	f.num("UpgradeSP", l.SP)
	if len(bonus) > 0 {
		f.add("StatBonus", "PlayerStats"+bonus.literal())
	}
	f.num("Knockback", l.Knockback)
	f.num("KnockbackPerTG", l.KnockbackPerTG)
	f.num("TGPowerLevel", l.TGPowerLevel)
	f.num("TGPowerSingle", l.TGPowerSingle)
	f.num("TGPowerAll", l.TGPowerAll)
	f.num("TGMPHealLevel", l.TGMPHealLevel)
	f.num("MPHealSingle", l.MPHealSingle)
	f.num("MPHealAll", l.MPHealAll)
	f.flag("Scan", l.Scan)
	f.flag("NonLethal", l.NonLethal)
	f.num("ReviveHPPercent", l.ReviveHPPercent)
	f.num("DrainPercent", l.DrainPercent)
	f.num("DrainMax", l.DrainMax)
	f.flag("CritVsDefDown", l.CritVsDefDown)
	f.num("CoverCount", l.CoverCount)
	f.num("CounterSeconds", l.CounterSeconds)
	f.num("CounterBonus", l.CounterBonus)
	f.num("GuardHPPercent", l.GuardHPPercent)
	f.num("GuardCount", l.GuardCount)
	return f.literal()
}
