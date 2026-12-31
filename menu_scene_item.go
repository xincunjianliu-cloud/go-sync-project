package main

// menuScrollBar は、メニューの右側の一覧に付けるスクロールバー。枠の縦の真ん中に置く。
func menuScrollBar(x, visible float64) scrollBar {
	return newScrollBar(x, (menuFrameTop+menuFrameBottom-menuScrollBarH)/2, menuScrollBarH, visible)
}

func menuItemVisibleRowCount(itemCount int) int {
	rows := (menuFrameBottom - itemRowStartY + itemRowGapY/2) / itemRowGapY
	return min(int(rows), itemCount)
}

// showSelectedItem は、選んでいるアイテムが見える所までスクロールさせる。
func (m *MenuScene) showSelectedItem(itemCount int) {
	m.itemListScroll.showRow(m.itemListIndex, menuItemVisibleRowCount(itemCount), itemCount)
}

// selectItem は、一覧のidx番目を選ぶ。
func (m *MenuScene) selectItem(idx int) {
	m.itemListIndex = idx
	m.game.LastItemListIndex = idx
}

// itemListScrollArea は、一覧の範囲(wheel)と、スクロールの操作を受け付ける場所。
func (m *MenuScene) itemListScrollArea(itemCount int) scrollArea {
	visible := menuItemVisibleRowCount(itemCount)
	viewport := tapRect{x: skillNameX - 4, y: itemRowStartY - itemRowGapY/2, h: float64(visible) * itemRowGapY}
	area := scrollArea{maxOffset: float64(itemCount - visible), unitPx: itemRowGapY}
	right := itemCountX + 20.0
	if itemCount > visible {
		area.bar = menuScrollBar(itemScrollBarX, float64(visible)/float64(itemCount))
		right = area.bar.hitbox().x
	}
	viewport.w = right - viewport.x
	area.wheel, area.drag = viewport, viewport
	return area
}

func (m *MenuScene) hitTestItemList(itemCount int, p touchPoint) (int, bool) {
	viewport := m.itemListScrollArea(itemCount).wheel
	row := int((p.y-viewport.y)/itemRowGapY + m.itemListScroll.offset)
	return row, viewport.contains(p) && row < itemCount
}

func (m *MenuScene) menuItems() []InventorySlot {
	return filterInventory(m.game.Inventory, func(def ItemDef) bool {
		return def.UsableInField || def.UsableInBattle
	})
}

// selectedItem は、一覧で選んでいるアイテム。
func (m *MenuScene) selectedItem() ItemDef {
	def, _ := GetItemDef(m.menuItems()[m.itemListIndex].ItemID)
	return def
}

func itemUsableInField(slot InventorySlot) bool {
	def, ok := GetItemDef(slot.ItemID)
	return ok && def.UsableInField
}

func (m *MenuScene) updateItemList(dt float64) {
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.menuState = menuStateMain
		return
	}

	items := m.menuItems()
	if len(items) == 0 {
		if isConfirmKeyPressed() {
			m.game.Audio.PlaySEByKey("error")
		}
		return
	}
	if idx := m.itemListIndex; moveListIndex(&idx, menuStepY(), len(items)) {
		m.selectItem(idx)
		m.game.Audio.PlaySEByKey("cursor")
	}
	m.showSelectedItem(len(items))
	scroll := m.itemListScroll.update(dt, m.itemListScrollArea(len(items)))
	if scroll.moved {
		m.selectItem(m.itemListScroll.visibleRow(m.itemListIndex, menuItemVisibleRowCount(len(items)), len(items)))
	}
	if scroll.busy {
		return
	}

	tapped := false
	if idx, ok := m.hitTestItemList(len(items), scroll.tap); ok && scroll.tapped {
		tapped = true
		if idx != m.itemListIndex {
			m.game.Audio.PlaySEByKey("cursor")
		}
		m.selectItem(idx)
		m.showSelectedItem(len(items))
	}
	switch {
	case !tapped && !isConfirmKeyPressed():
	case itemUsableInField(items[m.itemListIndex]):
		m.beginItemTarget()
	case !tapped:
		m.game.Audio.PlaySEByKey("error")
	}
}

// beginItemTarget は、選んでいるアイテムを使う相手を選び始める。
func (m *MenuScene) beginItemTarget() {
	m.game.Audio.PlaySEByKey("decide")
	// 相手を選んでいる途中で別のアイテムに替えたときも、1回目のタップは選ぶだけ。
	m.tapArmed = false
	m.targetIndex = partySize
	if def := m.selectedItem(); def.Target != TargetAll {
		m.targetIndex = firstValidItemTarget(m.game, def, -1)
	}
	m.menuState = menuStateItemTarget
}

// switchTargetItem は、相手を選んでいる途中で、一覧のidx番目のアイテムに替える。
// 戦闘専用のアイテムは使う相手がいないので、一覧に戻って選ぶだけ。
func (m *MenuScene) switchTargetItem(idx int, items []InventorySlot) {
	if idx == m.itemListIndex {
		return
	}
	m.selectItem(idx)
	m.showSelectedItem(len(items))
	if itemUsableInField(items[idx]) {
		m.beginItemTarget()
		return
	}
	m.game.Audio.PlaySEByKey("cursor")
	m.menuState = menuStateItemList
}

func (m *MenuScene) updateItemTarget(dt float64) {
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.menuState = menuStateItemList
		return
	}

	def := m.selectedItem()
	def.CureDebuff = false // 能力ダウンを治すだけでは、戦闘の外では使ったことにしない
	allowSingle, allowAll := itemTargetModes(def)
	if m.targetIndex < partySize {
		m.targetIndex = firstValidItemTarget(m.game, def, m.targetIndex)
	}
	if singles, all := splitAllTarget(itemTargetOptions(m.game, def)); moveTargetCursor(&m.targetIndex, menuStepY(), menuPressX(), singles, all) {
		m.game.Audio.PlaySEByKey("cursor")
	}

	// 対象を選んでいる間は、一覧は見るためだけにスクロールする。
	items := m.menuItems()
	scroll := m.itemListScroll.update(dt, m.itemListScrollArea(len(items)))
	if scroll.busy {
		return
	}
	if idx, ok := m.hitTestItemList(len(items), scroll.tap); ok && scroll.tapped {
		m.switchTargetItem(idx, items)
		return
	}

	tappedIdx, tappedOk := m.hitTestPartyRows(allowAll)
	tappedOk = tappedOk && (allowSingle || tappedIdx == partySize)
	if !tapArmSelectOrConfirm(tappedIdx, tappedOk, &m.targetIndex, &m.tapArmed, m.game.Audio) && !isConfirmKeyPressed() {
		return
	}

	used, healedHP := false, false
	for i := range partySize {
		if i == m.targetIndex || m.targetIndex == partySize {
			hpHealed, _, applied := applyItemEffect(m.game, def, i)
			used = used || applied
			healedHP = healedHP || hpHealed > 0
		}
	}
	if !used {
		m.game.Audio.PlaySEByKey("error")
		return
	}
	m.game.Audio.PlaySEByKey("item_use")
	if healedHP {
		m.game.Audio.PlaySEByKey("menu_heal")
	}
	m.game.ConsumeItem(def.ID)
	if m.game.ItemCount(def.ID) == 0 {
		m.itemListIndex = max(0, min(m.itemListIndex, len(m.menuItems())-1))
		m.menuState = menuStateItemList
	}
}
