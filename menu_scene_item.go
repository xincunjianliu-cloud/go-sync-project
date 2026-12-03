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

func (m *MenuScene) syncItemListFirstVisible(itemCount int) {
	visibleRows := menuItemVisibleRowCount(itemCount)
	maxOffset := max(float64(itemCount-visibleRows), 0)
	m.itemListScrollTarget = max(0, min(m.itemListScrollTarget, maxOffset))
	first := int(math.Floor(m.itemListScrollTarget))
	if m.itemListIndex < first {
		m.itemListScrollTarget = float64(m.itemListIndex)
	} else if m.itemListIndex >= first+visibleRows {
		m.itemListScrollTarget = float64(m.itemListIndex - visibleRows + 1)
	}
}

func (m *MenuScene) clampItemSelectionToScroll(itemCount int) {
	first := int(math.Floor(m.itemListScrollTarget))
	last := min(first+menuItemVisibleRowCount(itemCount), itemCount)
	m.itemListIndex = max(first, min(m.itemListIndex, last-1))
}

func (m *MenuScene) rememberItemListIndex() {
	m.game.LastItemListIndex = m.itemListIndex
}

func (m *MenuScene) updateItemListScrollBar(itemCount int) bool {
	visibleRows := menuItemVisibleRowCount(itemCount)
	maxOffset := max(float64(itemCount-visibleRows), 0)
	firstVisible := int(math.Floor(m.itemListScrollOffset))
	lastVisible := min(firstVisible+visibleRows, itemCount)
	barX, trackY, trackHeight, _, thumbH, ok := menuItemScrollBarGeometryAtOffset(itemCount, firstVisible, lastVisible, m.itemListScrollOffset)
	hitbox := tapRect{}
	if ok {
		hitbox = scrollBarHitbox(barX, trackY, scrollBarCursorWidth, trackHeight, itemScrollBarTouchPadX)
	}

	position, changed, handled := updateScrollBarPosition(
		&m.itemScrollBarDrag, hitbox, thumbH, m.itemListScrollOffset, maxOffset,
	)
	if changed {
		m.itemListScrollOffset = position
		m.itemListScrollTarget = m.itemListScrollOffset
		m.clampItemSelectionToScroll(itemCount)
		m.rememberItemListIndex()
	}
	return handled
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
	offsetPixels := m.itemListScrollOffset * itemRowGapY
	row := int(math.Round((p.y - itemRowStartY + offsetPixels) / itemRowGapY))
	if row < 0 || row >= itemCount {
		return -1, false
	}
	return row, true
}

func (m *MenuScene) updateItemListScroll(dt float64, itemCount int) (int, bool, bool) {
	visibleRows := menuItemVisibleRowCount(itemCount)
	maxOffset := max(float64(itemCount-visibleRows), 0)
	m.itemListScrollTarget = max(0, min(m.itemListScrollTarget, maxOffset))
	m.itemListScrollOffset = approachScrollPosition(m.itemListScrollOffset, m.itemListScrollTarget, dt, maxOffset)

	if m.updateItemListScrollBar(itemCount) {
		return -1, false, true
	}

	viewport := m.menuItemListViewport(itemCount)
	if wheelY := wheelDeltaInViewport(viewport); wheelY != 0 && maxOffset > 0 {
		m.itemListScrollTarget = scrollPositionByWheel(m.itemListScrollTarget, wheelY, maxOffset, itemRowGapY)
		m.clampItemSelectionToScroll(itemCount)
		m.rememberItemListIndex()
		return -1, false, true
	}

	delta := m.itemListDrag.step(viewport.x, viewport.y, viewport.w, viewport.h)
	if delta != 0 {
		m.itemListScrollOffset = scrollPositionAfterDrag(m.itemListScrollOffset, -delta/itemRowGapY, 0, maxOffset)
		m.itemListScrollTarget = m.itemListScrollOffset
		m.clampItemSelectionToScroll(itemCount)
		m.rememberItemListIndex()
	}
	if m.itemListDrag.active {
		return -1, false, true
	}
	if m.itemListDrag.justTapped {
		if idx, ok := m.hitTestItemListPoint(itemCount, touchPoint{m.itemListDrag.tapX, m.itemListDrag.tapY}); ok {
			return idx, true, false
		}
	}
	if delta != 0 {
		return -1, false, true
	}
	return -1, false, false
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
		m.itemListScrollOffset = 0
		m.itemListScrollTarget = 0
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
	if isEscapePressed() {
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

	if isMenuDownRepeat() {
		if moveListIndex(&m.itemListIndex, 1, len(items)) {
			m.rememberItemListIndex()
			m.game.Audio.PlaySEByKey("cursor")
		}
	}
	if isMenuUpRepeat() {
		if moveListIndex(&m.itemListIndex, -1, len(items)) {
			m.rememberItemListIndex()
			m.game.Audio.PlaySEByKey("cursor")
		}
	}
	m.syncItemListFirstVisible(len(items))
	idx, tapped, handled := m.updateItemListScroll(dt, len(items))
	if handled {
		return
	}

	if tapped {
		if idx != m.itemListIndex {
			m.game.Audio.PlaySEByKey("cursor")
		}
		m.itemListIndex = idx
		m.rememberItemListIndex()
		m.syncItemListFirstVisible(len(items))
		tapped = true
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
	if def, ok := GetItemDef(itemID); ok {
		m.itemTargetIndex = 0
		if def.Target == TargetAll {
			m.itemTargetIndex = partySize
		} else if def.Revive {
			for i := range partySize {
				if m.game.PlayerHP[i] <= 0 {
					m.itemTargetIndex = i
					break
				}
			}
		} else {
			for i := range partySize {
				if m.game.PlayerHP[i] > 0 {
					m.itemTargetIndex = i
					break
				}
			}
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
	if isEscapePressed() {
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
		m.itemTargetIndex = firstValidTarget(m.itemTargetIndex, partySize, func(i int) bool {
			if def.Revive {
				return m.game.PlayerHP[i] <= 0
			}
			return m.game.PlayerHP[i] > 0
		})
	}
	m.itemTargetIndex = clampMenuItemTargetIndex(m.itemTargetIndex, partySize, allowSingle, allowAll)

	items := m.menuItems()
	m.syncItemListFirstVisible(len(items))
	idx, tapped, handled := m.updateItemListScroll(dt, len(items))
	if handled {
		return
	}
	if tapped {
		if items[idx].ItemID != m.pendingItemID {
			if !itemUsableInField(items[idx]) {
				return
			}
			m.game.Audio.PlaySEByKey("decide")
			m.itemListIndex = idx
			m.rememberItemListIndex()
			m.syncItemListFirstVisible(len(items))
			m.beginItemTarget(items[idx].ItemID)
		}
		return
	}

	if allowSingle {
		optionCount := partySize
		if allowAll {
			optionCount = partySize + 1
		}
		if isMenuUpRepeat() {
			if moveListIndex(&m.itemTargetIndex, -1, optionCount) {
				m.game.Audio.PlaySEByKey("cursor")
			}
		}
		if isMenuDownRepeat() {
			if moveListIndex(&m.itemTargetIndex, 1, optionCount) {
				m.game.Audio.PlaySEByKey("cursor")
			}
		}
	}

	tappedIdx, tappedOk := m.hitTestPartyRowsWithAll(allowAll)
	if tappedOk && tappedIdx < partySize && !allowSingle {
		tappedOk = false
	}
	tapped = tapSelect(tappedIdx, tappedOk, &m.itemTargetIndex, m.game.Audio)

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
