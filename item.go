package main

import (
	"math/rand"
	"slices"
)

type ItemDef struct {
	ID          string
	Name        string
	Description string

	Target SkillTarget

	HealHP        int
	HealHPPercent int
	HealMP        int
	HealMPPercent int

	Revive                bool
	CureDebuff            bool
	GaugePoint            int
	ReturnPosition        float64
	DoubleEXP             bool
	GuaranteedEscape      bool
	NextActionCTReduction int

	UsableInField  bool
	UsableInBattle bool
}

// ItemDatabase(アイテムの一覧)は items_generated.go(スプレッドシートの
// アイテムのタブから tools/genstats で作る)。敵が落とすものは drops_generated.go。

func GetItemDef(id string) (ItemDef, bool) {
	for _, it := range ItemDatabase {
		if it.ID == id {
			return it, true
		}
	}
	return ItemDef{}, false
}

// filterInventory は所持数が1以上で、定義がkeepを満たすスロットだけを返す。
func filterInventory(inv []InventorySlot, keep func(ItemDef) bool) []InventorySlot {
	var list []InventorySlot
	for _, slot := range inv {
		if slot.Count <= 0 {
			continue
		}
		if def, ok := GetItemDef(slot.ItemID); ok && keep(def) {
			list = append(list, slot)
		}
	}
	return list
}

type ItemDrop struct {
	ItemID   string
	Percent  int
	MinCount int
	MaxCount int
}

func (d ItemDrop) rollCount() int {
	low := max(d.MinCount, 1)
	return low + rand.Intn(max(d.MaxCount-low, 0)+1)
}

type InventorySlot struct {
	ItemID string `json:"item_id"`
	Count  int    `json:"count"`
}

type EarnedItemEntry struct {
	Name  string
	Count int
}

func addEarnedItem(list []EarnedItemEntry, name string, qty int) []EarnedItemEntry {
	for i := range list {
		if list[i].Name == name {
			list[i].Count += qty
			return list
		}
	}
	return append(list, EarnedItemEntry{Name: name, Count: qty})
}

func (g *Game) AddItem(itemID string, qty int) {
	if qty <= 0 {
		return
	}
	for i := range g.Inventory {
		if g.Inventory[i].ItemID == itemID {
			g.Inventory[i].Count += qty
			return
		}
	}
	g.Inventory = append(g.Inventory, InventorySlot{ItemID: itemID, Count: qty})
}

// ConsumeItem は、アイテムを1つ減らす(最後の1つなら持ち物から消す)。
func (g *Game) ConsumeItem(itemID string) {
	i := slices.IndexFunc(g.Inventory, func(slot InventorySlot) bool { return slot.ItemID == itemID })
	if i < 0 {
		return
	}
	g.Inventory[i].Count--
	if g.Inventory[i].Count <= 0 {
		g.Inventory = slices.Delete(g.Inventory, i, i+1)
	}
}

func (g *Game) ItemCount(itemID string) int {
	for _, slot := range g.Inventory {
		if slot.ItemID == itemID {
			return slot.Count
		}
	}
	return 0
}

// firstValidItemTarget はdefを使える味方を返す(使えるならlastのまま、だめなら先頭から探す)。
// 復活アイテムは倒れている味方、それ以外は生きている味方に使える。
func firstValidItemTarget(g *Game, def ItemDef, last int) int {
	return firstValidTarget(last, partySize, func(i int) bool { return itemTargetValid(g, def, i) })
}

func itemTargetValid(g *Game, def ItemDef, i int) bool {
	return (g.PlayerHP[i] <= 0) == def.Revive
}

// itemTargetModes は、アイテムを1人に使えるかと、全体に使えるか。
func itemTargetModes(def ItemDef) (allowSingle, allowAll bool) {
	return def.Target != TargetAll, def.Target == TargetAll || def.Target == TargetBoth
}

// itemTargetOptions は、アイテムの対象として選べる味方と「全体」(partySize)。
func itemTargetOptions(g *Game, def ItemDef) []int {
	return partyTargetOptions(def.Target, func(i int) bool { return itemTargetValid(g, def, i) })
}

func applyItemEffect(g *Game, def ItemDef, target int) (hpHealed int, mpHealed int, applied bool) {
	if !itemTargetValid(g, def, target) {
		return 0, 0, false
	}
	hp := def.HealHP + g.PlayerMaxHP[target]*def.HealHPPercent/100
	if def.Revive {
		g.PlayerHP[target] = min(max(hp, 1), g.PlayerMaxHP[target])
		return g.PlayerHP[target], 0, true
	}
	mp := def.HealMP + g.PlayerMaxMP[target]*def.HealMPPercent/100

	hpHealed = min(hp, g.PlayerMaxHP[target]-g.PlayerHP[target])
	mpHealed = min(mp, g.PlayerMaxMP[target]-g.PlayerMP[target])
	g.PlayerHP[target] += hpHealed
	g.PlayerMP[target] += mpHealed
	return hpHealed, mpHealed, hpHealed > 0 || mpHealed > 0 || def.CureDebuff
}
