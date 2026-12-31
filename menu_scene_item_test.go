package main

import (
	"slices"
	"testing"
)

func TestMenuItemsIncludeBattleOnlyItems(t *testing.T) {
	scene := &MenuScene{game: &Game{Inventory: []InventorySlot{
		{ItemID: "timer_booster", Count: 1},
		{ItemID: "potion", Count: 2},
		{ItemID: "exp_booster", Count: 1},
		{ItemID: "smoke_bomb", Count: 0},
		{ItemID: "unknown", Count: 1},
	}}}

	got := scene.menuItems()
	if len(got) != 3 {
		t.Fatalf("menu item count = %d, want 3", len(got))
	}
	want := []string{"timer_booster", "potion", "exp_booster"}
	for i := range want {
		if got[i].ItemID != want[i] {
			t.Errorf("menu item %d = %q, want %q", i, got[i].ItemID, want[i])
		}
	}
	if itemUsableInField(got[0]) {
		t.Error("battle-only item is usable in the field")
	}
	if !itemUsableInField(got[1]) {
		t.Error("field-usable item is not usable in the field")
	}
}

func TestMenuItemScrollTargetTracksSelection(t *testing.T) {
	visibleRows := menuItemVisibleRowCount(100)
	tests := []struct {
		itemCount int
		selected  int
		requested int
		want      float64
	}{
		{itemCount: visibleRows / 2, selected: 0, requested: 0, want: 0},
		{itemCount: visibleRows + 3, selected: 0, requested: 0, want: 0},
		{itemCount: visibleRows + 3, selected: visibleRows + 2, requested: 0, want: 3},
		{itemCount: visibleRows + 3, selected: visibleRows + 1, requested: 2, want: 2},
	}

	for _, tt := range tests {
		scene := &MenuScene{
			itemListIndex:  tt.selected,
			itemListScroll: scrollView{target: float64(tt.requested)},
		}
		scene.showSelectedItem(tt.itemCount)
		if scene.itemListScroll.target != tt.want {
			t.Errorf("item scroll target = %v, want %v", scene.itemListScroll.target, tt.want)
		}
	}
}

func TestMenuItemHitTestMatchesFractionalScroll(t *testing.T) {
	scene := &MenuScene{itemListScroll: scrollView{offset: 1.5}}
	point := touchPoint{
		x: scene.itemListScrollArea(100).wheel.x + 10,
		y: itemRowStartY + 2*itemRowGapY - 1.5*itemRowGapY,
	}
	if got, ok := scene.hitTestItemList(100, point); !ok || got != 2 {
		t.Fatalf("fractional-scroll hit = (%d, %t), want (2, true)", got, ok)
	}
}

// 使う相手を選んでいる途中でも、一覧のどのアイテムにも替えられる。
func TestSwitchItemWhileChoosingTarget(t *testing.T) {
	for _, c := range []struct {
		name  string
		idx   int
		state string
	}{
		{"同じアイテム", 0, menuStateItemTarget},
		{"メニューで使えるアイテム", 1, menuStateItemTarget},
		{"戦闘専用のアイテム", 2, menuStateItemList},
	} {
		g := &Game{Inventory: []InventorySlot{
			{ItemID: "potion", Count: 1}, {ItemID: "ether", Count: 1}, {ItemID: "smoke_bomb", Count: 1}}}
		g.PlayerHP = [partySize]int{10, 10, 10, 10}
		m := &MenuScene{game: g, menuState: menuStateItemTarget}
		m.switchTargetItem(c.idx, m.menuItems())
		if m.itemListIndex != c.idx || m.menuState != c.state {
			t.Errorf("%s: 選んだ番号=%d 状態=%s, want %d %s", c.name, m.itemListIndex, m.menuState, c.idx, c.state)
		}
	}
}

// 覚えていた行のアイテムを使い切って一覧が短くなっていても、開いた画面が描けること。
func TestOpenItemListAfterUsingUpLastItem(t *testing.T) {
	for _, c := range []struct {
		items []InventorySlot
		want  int
	}{
		{[]InventorySlot{{ItemID: "potion", Count: 1}, {ItemID: "ether", Count: 1}}, 1},
		{nil, 0},
	} {
		g := &Game{Audio: NewAudioManager(&fakeSound{}), RememberCursor: true, LastItemListIndex: 7, Inventory: c.items}
		m := NewMenuScene(g, nil)
		m.enterCommand(menuCmdItem)
		if m.itemListIndex != c.want {
			t.Errorf("アイテム%d種類: 選んだ番号=%d, want %d", len(c.items), m.itemListIndex, c.want)
		}
		if m.menuDescription() == "" {
			t.Errorf("アイテム%d種類: 説明が出ない", len(c.items))
		}
	}
}

func TestMenuItemScrollBarGeometry(t *testing.T) {
	scene := &MenuScene{}
	visibleRows := menuItemVisibleRowCount(100)
	if scene.itemListScrollArea(visibleRows).bar != (scrollBar{}) {
		t.Fatal("scrollbar shown when every item fits")
	}

	bar := scene.itemListScrollArea(visibleRows + 3).bar
	if bar.h != menuScrollBarH || bar.thumbH <= 0 || bar.thumbH >= bar.h ||
		bar.y+bar.h/2 != (menuFrameTop+menuFrameBottom)/2 {
		t.Errorf("menu scrollbar = %+v, want height %.1f centered at y %.1f",
			bar, menuScrollBarH, (menuFrameTop+menuFrameBottom)/2)
	}
}

// メニューの「全体」の箱は、対象を選んでいるときだけ、それも全体を選べる
// スキル・アイテムのときだけ出る(スキルを選んでいる間は出ない)。
func TestMenuAllTargetRowOnlyWhenChoosingAll(t *testing.T) {
	saved := ItemDatabase
	t.Cleanup(func() { ItemDatabase = saved })
	ItemDatabase = append(slices.Clone(saved),
		ItemDef{ID: "zz_both", UsableInField: true, Target: TargetBoth},
		ItemDef{ID: "zz_single", UsableInField: true, Target: TargetSingle})

	g := &Game{Inventory: []InventorySlot{{ItemID: "zz_both", Count: 1}, {ItemID: "zz_single", Count: 1}}}
	g.PlayerHP = [partySize]int{10, 10, 10, 10}
	for _, c := range []struct {
		name    string
		m       MenuScene
		allowed bool
	}{
		{"スキルを選んでいる", MenuScene{game: g, menuState: menuStateSkillSub}, false},
		{"全体も選べるアイテムの対象", MenuScene{game: g, menuState: menuStateItemTarget, itemListIndex: 0}, true},
		{"1人だけのアイテムの対象", MenuScene{game: g, menuState: menuStateItemTarget, itemListIndex: 1}, false},
	} {
		if allowed := slices.Contains(c.m.menuTargetOptions(), partySize); allowed != c.allowed {
			t.Errorf("%s: 「全体」の箱を出す=%v, want %v", c.name, allowed, c.allowed)
		}
	}
}
