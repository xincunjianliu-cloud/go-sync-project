package main

import (
	"math"
)

func menuItemVisibleRowCount(itemCount int) int {
	if itemCount <= 0 {
		return 0
	}

	availableHeight := menuFrameBottom - itemRowStartY - itemRowGapY/2
	visibleRows := max(1, int(availableHeight/itemRowGapY)+1)
	return min(visibleRows, itemCount)
}

// showSelectedItem は、選んでいるアイテムが見える所までスクロールさせる。
func (m *MenuScene) showSelectedItem(itemCount int) {
	m.itemListScroll.showRow(m.itemListIndex, menuItemVisibleRowCount(itemCount), itemCount)
}

func (m *MenuScene) rememberItemListIndex() {
	m.game.LastItemListIndex = m.itemListIndex
}

func (m *MenuScene) itemListScrollArea(itemCount int) scrollArea {
	visibleRows := menuItemVisibleRowCount(itemCount)
	first := int(m.itemListScroll.offset)
	last := min(first+visibleRows, itemCount)
	viewport := m.menuItemListViewport(itemCount)
	area := scrollArea{
		maxOffset: float64(itemCount - visibleRows),
		unitPx:    itemRowGapY,
		wheel:     viewport,
		drag:      viewport,
	}
	if barX, trackY, trackHeight, _, thumbH, ok := menuItemScrollBarGeometryAtOffset(itemCount, first, last, m.itemListScroll.offset); ok {
		area.bar = scrollBarHitbox(barX, trackY, scrollBarCursorWidth, trackHeight, itemScrollBarTouchPadX)
		area.thumbH = thumbH
	}
	return area
}

func (m *MenuScene) menuItemListViewport(itemCount int) tapRect {
	visibleRows := menuItemVisibleRowCount(itemCount)
	rowRight := itemCountX + 20
	if itemCount > visibleRows {
		barX := menuFrameRight - itemScrollBarRightGap - scrollBarTrackWidth
		rowRight = min(rowRight, barX-itemScrollBarTouchPadX)
	}
	left := skillNameX - 4
	top := itemRowStartY - itemRowGapY/2
	return tapRect{x: left, y: top, w: rowRight - left, h: float64(visibleRows) * itemRowGapY}
}

func (m *MenuScene) hitTestItemListPoint(itemCount int, p touchPoint) (int, bool) {
	viewport := m.menuItemListViewport(itemCount)
	if !viewport.contains(p) {
		return -1, false
	}
	offsetPixels := m.itemListScroll.offset * itemRowGapY
	row := int(math.Round((p.y - itemRowStartY + offsetPixels) / itemRowGapY))
	if row < 0 || row >= itemCount {
		return -1, false
	}
	return row, true
}

func menuItemScrollBarGeometryAtOffset(itemCount, firstVisible, lastVisible int, scrollOffset float64) (barX, trackY, trackHeight, thumbY, thumbH float64, ok bool) {
	visibleRows := lastVisible - firstVisible
	if itemCount <= visibleRows || visibleRows <= 0 {
		return 0, 0, 0, 0, 0, false
	}

	barX = menuFrameRight - itemScrollBarRightGap - scrollBarTrackWidth
	trackHeight = min(itemScrollBarTrackH, menuFrameBottom-menuFrameTop)
	trackY = menuFrameTop + (menuFrameBottom-menuFrameTop-trackHeight)/2
	thumbH = min(trackHeight, max(itemScrollBarMinH, trackHeight*float64(visibleRows)/float64(itemCount)))
	maxStart := itemCount - visibleRows
	thumbY = scrollBarThumbY(trackY, trackHeight, thumbH, scrollOffset, float64(maxStart))
	return barX, trackY, trackHeight, thumbY, thumbH, true
}

func (m *MenuScene) menuItems() []InventorySlot {
	return filterInventory(m.game.Inventory, func(def ItemDef) bool {
		return def.UsableInField || def.UsableInBattle
	})
}

func itemUsableInField(slot InventorySlot) bool {
	def, ok := GetItemDef(slot.ItemID)
	return ok && def.UsableInField
}

func (m *MenuScene) clampItemListIndex(itemCount int) {
	if itemCount <= 0 {
		m.itemListIndex = 0
		m.itemListScroll.jumpTo(0)
		return
	}
	if m.itemListIndex >= itemCount {
		m.itemListIndex = itemCount - 1
	}
	if m.itemListIndex < 0 {
		m.itemListIndex = 0
	}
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
	m.clampItemListIndex(len(items))

	if moveListIndex(&m.itemListIndex, menuStepY(), len(items)) {
		m.rememberItemListIndex()
		m.game.Audio.PlaySEByKey("cursor")
	}
	m.showSelectedItem(len(items))
	scroll := m.itemListScroll.update(dt, m.itemListScrollArea(len(items)))
	if scroll.moved {
		m.itemListIndex = m.itemListScroll.visibleRow(m.itemListIndex, menuItemVisibleRowCount(len(items)), len(items))
		m.rememberItemListIndex()
	}
	if scroll.busy {
		return
	}

	tapped := false
	if scroll.tapped {
		var idx int
		if idx, tapped = m.hitTestItemListPoint(len(items), scroll.tap); tapped {
			if idx != m.itemListIndex {
				m.game.Audio.PlaySEByKey("cursor")
			}
			m.itemListIndex = idx
			m.rememberItemListIndex()
			m.showSelectedItem(len(items))
		}
	}
	if !isConfirmKeyPressed() && !tapped {
		return
	}

	if !itemUsableInField(items[m.itemListIndex]) {
		if tapped && !isConfirmKeyPressed() {
			return
		}
		m.game.Audio.PlaySEByKey("error")
		return
	}
	m.game.Audio.PlaySEByKey("decide")
	m.beginItemTarget(items[m.itemListIndex].ItemID)
}

func (m *MenuScene) beginItemTarget(itemID string) {
	m.pendingItemID = itemID
	// 相手を選んでいる途中で別のアイテムに替えたときも、1回目のタップは選ぶだけ。
	m.tapArmed = false
	if def, ok := GetItemDef(itemID); ok {
		if def.Target == TargetAll {
			m.itemTargetIndex = partySize
		} else {
			m.itemTargetIndex = firstValidItemTarget(m.game, def, -1)
		}
	}
	m.menuState = menuStateItemTarget
}

func itemTargetModes(def ItemDef) (allowSingle, allowAll bool) {
	return def.Target != TargetAll, def.Target == TargetAll || def.Target == TargetBoth
}

func clampMenuItemTargetIndex(index, partyCount int, allowSingle, allowAll bool) int {
	if !allowSingle {
		return partyCount
	}
	optionCount := partyCount
	if allowAll {
		optionCount++
	}
	if optionCount <= 0 {
		return 0
	}
	return max(0, min(index, optionCount-1))
}

func (m *MenuScene) updateItemTarget(dt float64) {
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.pendingItemID = ""
		m.menuState = menuStateItemList
		return
	}

	def, ok := GetItemDef(m.pendingItemID)
	if !ok || m.game.ItemCount(m.pendingItemID) <= 0 {
		m.pendingItemID = ""
		m.menuState = menuStateItemList
		return
	}
	allowSingle, allowAll := itemTargetModes(def)
	def.CureDebuff = false
	if allowSingle && m.itemTargetIndex >= 0 && m.itemTargetIndex < partySize {
		m.itemTargetIndex = firstValidItemTarget(m.game, def, m.itemTargetIndex)
	}
	m.itemTargetIndex = clampMenuItemTargetIndex(m.itemTargetIndex, partySize, allowSingle, allowAll)
	if singles, all := splitAllTarget(itemTargetOptions(m.game, def), partySize); moveTargetCursor(&m.itemTargetIndex, menuStepY(), allTargetSide(), singles, all) {
		m.game.Audio.PlaySEByKey("cursor")
	}

	// 対象を選んでいる間は、左の一覧は見るためだけにスクロールする。
	items := m.menuItems()
	scroll := m.itemListScroll.update(dt, m.itemListScrollArea(len(items)))
	if scroll.busy {
		return
	}
	if idx, ok := m.hitTestItemListPoint(len(items), scroll.tap); ok && scroll.tapped {
		if items[idx].ItemID != m.pendingItemID {
			if !itemUsableInField(items[idx]) {
				return
			}
			m.game.Audio.PlaySEByKey("decide")
			m.itemListIndex = idx
			m.rememberItemListIndex()
			m.showSelectedItem(len(items))
			m.beginItemTarget(items[idx].ItemID)
		}
		return
	}

	tappedIdx, tappedOk := m.hitTestPartyRows(allowAll)
	if tappedOk && tappedIdx < partySize && !allowSingle {
		tappedOk = false
	}
	tapped := tapArmSelectOrConfirm(tappedIdx, tappedOk, &m.itemTargetIndex, &m.tapArmed, m.game.Audio)

	if !isConfirmKeyPressed() && !tapped {
		return
	}

	used := false
	healedHP := false
	if m.itemTargetIndex == partySize {
		for i := range partySize {
			hpHealed, _, ok := applyItemEffect(m.game, def, i)
			if ok {
				used = true
			}
			healedHP = healedHP || hpHealed > 0
		}
		if !used {
			m.game.Audio.PlaySEByKey("error")
			return
		}
	} else {
		target := m.itemTargetIndex
		hpHealed, _, ok := applyItemEffect(m.game, def, target)
		if !ok {
			m.game.Audio.PlaySEByKey("error")
			return
		}
		healedHP = hpHealed > 0
	}

	m.game.Audio.PlaySEByKey("item_use")
	if healedHP {
		m.game.Audio.PlaySEByKey("menu_heal")
	}
	m.game.ConsumeItem(m.pendingItemID, 1)

	if m.game.ItemCount(m.pendingItemID) <= 0 {
		m.pendingItemID = ""
		m.clampItemListIndex(len(m.menuItems()))
		m.menuState = menuStateItemList
	}
}
