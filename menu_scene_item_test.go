package main

import "testing"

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

func TestMenuItemPointHitTestMatchesFractionalScroll(t *testing.T) {
	scene := &MenuScene{itemListScroll: scrollView{offset: 1.5}}
	viewport := scene.menuItemListViewport(100)
	point := touchPoint{
		x: viewport.x + 10,
		y: itemRowStartY + 2*itemRowGapY - 1.5*itemRowGapY,
	}
	if got, ok := scene.hitTestItemListPoint(100, point); !ok || got != 2 {
		t.Fatalf("fractional-scroll hit = (%d, %t), want (2, true)", got, ok)
	}
}

func TestMenuItemScrollBarGeometry(t *testing.T) {
	visibleRows := menuItemVisibleRowCount(100)
	if _, _, _, _, _, ok := menuItemScrollBarGeometryAtOffset(visibleRows, 0, visibleRows, 0); ok {
		t.Fatal("scrollbar shown when every item fits")
	}

	itemCount := visibleRows + 3
	_, trackY, trackHeight, topThumbY, thumbH, ok := menuItemScrollBarGeometryAtOffset(itemCount, 0, visibleRows, 0)
	if !ok {
		t.Fatal("scrollbar hidden when items overflow")
	}
	_, _, _, bottomThumbY, _, _ := menuItemScrollBarGeometryAtOffset(itemCount, 3, itemCount, 3)
	if trackHeight <= 0 || thumbH <= 0 || topThumbY >= bottomThumbY || topThumbY != trackY {
		t.Errorf("scrollbar geometry = track y %.1f h %.1f; thumb y %.1f..%.1f h %.1f",
			trackY, trackHeight, topThumbY, bottomThumbY, thumbH)
	}
	if trackHeight != itemScrollBarTrackH ||
		trackY+trackHeight/2 != (menuFrameTop+menuFrameBottom)/2 {
		t.Errorf("menu scrollbar track = y %.1f h %.1f, want height %.1f centered at y %.1f",
			trackY, trackHeight, itemScrollBarTrackH, (menuFrameTop+menuFrameBottom)/2)
	}
}
