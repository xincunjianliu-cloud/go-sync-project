package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"my-rpg/internal/statsheet"
)

const (
	itemOutputPath = "items_generated.go"
	dropOutputPath = "drops_generated.go"
)

// itemEntryRe matches one generated ItemDatabase entry: generateItems
// writes each item on one line, starting with its ID and Name.
var itemEntryRe = regexp.MustCompile(`(?m)^\t\{ID: ("(?:[^"\\]|\\.)*"), Name: ("(?:[^"\\]|\\.)*"),`)

// loadGameItems reads the items already in items_generated.go (in order).
func loadGameItems(path string) ([]statsheet.GameItem, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var items []statsheet.GameItem
	for _, m := range itemEntryRe.FindAllSubmatch(data, -1) {
		id, err1 := strconv.Unquote(string(m[1]))
		name, err2 := strconv.Unquote(string(m[2]))
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("%s: bad item entry %s", path, m[0])
		}
		items = append(items, statsheet.GameItem{ID: id, Name: name})
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%s: no items found in ItemDatabase", path)
	}
	return items, nil
}

// itemChanges lists the items the sheet renamed or added. The sheet has no
// IDs, so this shows what a name the game did not know was taken for.
func itemChanges(before []statsheet.GameItem, after []statsheet.Item) []string {
	names := map[string]string{}
	for _, g := range before {
		names[g.ID] = g.Name
	}
	var out []string
	for _, it := range after {
		switch old, ok := names[it.ID]; {
		case !ok:
			out = append(out, fmt.Sprintf("新しいアイテム: 「%s」", it.Name))
		case old != it.Name:
			out = append(out, fmt.Sprintf("アイテムの名前を変えました: 「%s」→「%s」", old, it.Name))
		}
	}
	return out
}

// generateItems writes ItemDatabase, one item per line beginning with ID
// and Name (loadGameItems reads it back that way). It must match what
// sheetItems in balance_mode.go makes (TestItemSheetRoundTrip).
func generateItems(items []statsheet.Item) ([]byte, error) {
	var b strings.Builder
	b.WriteString("var ItemDatabase = []ItemDef{\n")
	for _, it := range items {
		var f fields
		f.text("ID", it.ID)
		f.text("Name", it.Name)
		f.add("Description", strconv.Quote(it.Description))
		f.add("Target", targetConsts[it.Target])
		f.num("HealHP", it.HealHP)
		f.num("HealHPPercent", it.HealHPPercent)
		f.num("HealMP", it.HealMP)
		f.num("HealMPPercent", it.HealMPPercent)
		f.flag("Revive", it.Revive)
		f.flag("CureDebuff", it.CureDebuff)
		f.num("GaugePoint", it.TP)
		f.num("ReturnPosition", 100-it.CT)
		f.flag("DoubleEXP", it.DoubleEXP)
		f.flag("GuaranteedEscape", it.Escape)
		f.num("NextActionCTReduction", it.CTHalf)
		f.flag("UsableInField", it.Field)
		f.flag("UsableInBattle", it.Battle)
		b.WriteString("\t" + f.literal() + ",\n")
	}
	b.WriteString("}\n")
	return goSource("the アイテム sheet", b.String())
}

// generateDrops writes enemyDrops and bossDrops from the ドロップ columns of
// the 敵 and ボス sheets, in their row order. It must match what sheetDrops in
// balance_mode.go makes.
func generateDrops(data *statsheet.Data) ([]byte, error) {
	var b strings.Builder
	for _, table := range []struct {
		name string
		rows []statsheet.Enemy
	}{{"enemyDrops", data.Enemies}, {"bossDrops", data.Bosses}} {
		fmt.Fprintf(&b, "var %s = map[string][]ItemDrop{\n", table.name)
		for _, e := range table.rows {
			var drops []string
			for _, d := range data.Drops[e.Name] {
				var f fields
				f.text("ItemID", d.ItemID)
				f.add("Percent", strconv.Itoa(d.Percent))
				f.num("MinCount", d.Min)
				f.num("MaxCount", d.Max)
				drops = append(drops, f.literal())
			}
			if len(drops) > 0 {
				fmt.Fprintf(&b, "\t%q: {%s},\n", e.Name, strings.Join(drops, ", "))
			}
		}
		b.WriteString("}\n\n")
	}
	return goSource("the ドロップ columns of the 敵 and ボス sheets", b.String())
}
