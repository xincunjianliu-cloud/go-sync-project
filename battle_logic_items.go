package main

import (
	"math"
)

func (s *BattleScene) battleUsableItems() []InventorySlot {
	return filterInventory(s.game.Inventory, func(def ItemDef) bool {
		if !def.UsableInBattle {
			return false
		}
		return !s.isBossBattle() || (!def.DoubleEXP && !def.GuaranteedEscape)
	})
}

func (s *BattleScene) hasAnyBattleUsableItem() bool {
	return len(s.battleUsableItems()) > 0
}

func (s *BattleScene) updateItemMenu(dt float64) {
	p := s.waitingActor
	if p < 0 || p >= partySize {
		s.battlePhase = phasePlayerMenu
		return
	}
	if isEscapePressed() {
		s.game.Audio.PlaySEByKey("cancel")
		s.battlePhase = phasePlayerMenu
		return
	}

	items := s.battleUsableItems()
	if len(items) == 0 {
		s.battlePhase = phasePlayerMenu
		return
	}
	if s.itemIndex >= len(items) {
		s.itemIndex = len(items) - 1
	}
	if s.itemIndex < 0 {
		s.itemIndex = 0
	}

	if isMenuDownRepeat() {
		if moveListIndex(&s.itemIndex, 1, len(items)) {
			s.game.Audio.PlaySEByKey("cursor")
		}
	}
	if isMenuUpRepeat() {
		if moveListIndex(&s.itemIndex, -1, len(items)) {
			s.game.Audio.PlaySEByKey("cursor")
		}
	}
	s.syncBattleItemScrollTarget(len(items))
	tappedIdx, tappedOk, handled := s.updateBattleItemScroll(dt, len(items))
	if handled {
		return
	}
	tapped := tapSelectOrConfirm(tappedIdx, tappedOk, &s.itemIndex, s.game.Audio)
	s.itemFirstVisible, _ = s.battleItemVisibleRange(len(items))
	if !tappedOk && s.isTapOutsideBattleSubPanel() {
		s.game.Audio.PlaySEByKey("cancel")
		s.battlePhase = phasePlayerMenu
		return
	}
	if !isConfirmKeyPressed() && !tapped {
		return
	}

	def, ok := GetItemDef(items[s.itemIndex].ItemID)
	if !ok {
		return
	}
	s.game.Audio.PlaySEByKey("decide")
	s.pendingItemID = def.ID
	if def.Target == TargetOther {
		s.useBattleItemWithoutTarget(def)
		s.pendingItemID = ""
		return
	}
	if def.Target == TargetAll {
		s.itemTargetIndex = partySize
	} else {
		s.itemTargetIndex = firstValidTarget(s.lastItemTarget[s.waitingActor], partySize, func(i int) bool {
			if def.Revive {
				return s.game.PlayerHP[i] <= 0
			}
			return s.game.PlayerHP[i] > 0
		})
	}
	s.battlePhase = phaseItemTarget
}

func (s *BattleScene) syncBattleItemScrollTarget(itemCount int) {
	_, panelTop, _, panelHeight := s.battleSubPanelOrigin()
	panelBottom := min(panelTop+panelHeight, float64(gameHeight))
	visibleRows := visibleBattleItemRowCount(itemCount, panelTop, panelBottom)
	maxOffset := max(float64(itemCount-visibleRows), 0)
	s.itemScrollTarget = max(0, min(s.itemScrollTarget, maxOffset))
	first := int(math.Floor(s.itemScrollTarget))
	if s.itemIndex < first {
		s.itemScrollTarget = float64(s.itemIndex)
	} else if s.itemIndex >= first+visibleRows {
		s.itemScrollTarget = float64(s.itemIndex - visibleRows + 1)
	}
}

func (s *BattleScene) clampBattleItemSelectionToScroll(itemCount int) {
	_, panelTop, _, panelHeight := s.battleSubPanelOrigin()
	panelBottom := min(panelTop+panelHeight, float64(gameHeight))
	visibleRows := visibleBattleItemRowCount(itemCount, panelTop, panelBottom)
	first := int(math.Floor(s.itemScrollTarget))
	last := min(first+visibleRows, itemCount)
	s.itemIndex = max(first, min(s.itemIndex, last-1))
	s.itemFirstVisible = int(math.Floor(s.itemScrollOffset))
}

func (s *BattleScene) updateBattleItemScroll(dt float64, itemCount int) (int, bool, bool) {
	_, panelTop, _, panelHeight := s.battleSubPanelOrigin()
	panelBottom := min(panelTop+panelHeight, float64(gameHeight))
	visibleRows := visibleBattleItemRowCount(itemCount, panelTop, panelBottom)
	maxOffset := max(float64(itemCount-visibleRows), 0)
	s.itemScrollTarget = max(0, min(s.itemScrollTarget, maxOffset))
	s.itemScrollOffset = approachScrollPosition(s.itemScrollOffset, s.itemScrollTarget, dt, maxOffset)
	s.itemFirstVisible = int(math.Floor(s.itemScrollOffset))
	firstVisible, lastVisible := s.battleItemVisibleRange(itemCount)
	s.itemFirstVisible = firstVisible
	barX, trackY, trackHeight, _, thumbH, ok := s.battleItemScrollBarGeometryAtOffset(itemCount, firstVisible, lastVisible, s.itemScrollOffset)
	hitbox := tapRect{}
	if ok {
		hitbox = scrollBarHitbox(barX, trackY, scrollBarCursorWidth, trackHeight, itemScrollBarTouchPadX)
	}
	position, changed, handled := updateScrollBarPosition(
		&s.itemScrollBarDrag, hitbox, thumbH, s.itemScrollOffset, maxOffset,
	)
	if changed {
		s.itemScrollOffset = position
		s.itemScrollTarget = s.itemScrollOffset
		s.clampBattleItemSelectionToScroll(itemCount)
	}
	if handled {
		return -1, false, true
	}

	viewport := s.battleItemListViewport(itemCount)
	if wheelY := wheelDeltaInViewport(viewport); wheelY != 0 && maxOffset > 0 {
		s.itemScrollTarget = scrollPositionByWheel(s.itemScrollTarget, wheelY, maxOffset, battleSubRowHeight)
		s.clampBattleItemSelectionToScroll(itemCount)
		return -1, false, true
	}

	delta := s.itemListDrag.step(viewport.x, viewport.y, viewport.w, viewport.h)
	if delta != 0 {
		s.itemScrollOffset = scrollPositionAfterDrag(s.itemScrollOffset, -delta/battleSubRowHeight, 0, maxOffset)
		s.itemScrollTarget = s.itemScrollOffset
		s.clampBattleItemSelectionToScroll(itemCount)
	}
	if s.itemListDrag.active {
		return -1, false, true
	}
	if s.itemListDrag.justTapped {
		if idx, ok := s.hitTestBattleItemPoint(itemCount, touchPoint{s.itemListDrag.tapX, s.itemListDrag.tapY}); ok {
			return idx, true, false
		}
	}
	if delta != 0 {
		return -1, false, true
	}
	return -1, false, false
}

func (s *BattleScene) updateItemTargetSelect() {
	p := s.waitingActor
	if p < 0 || p >= partySize {
		s.battlePhase = phaseItemMenu
		return
	}

	def, ok := GetItemDef(s.pendingItemID)
	if !ok {
		s.pendingItemID = ""
		s.battlePhase = phaseItemMenu
		return
	}
	allowSingle, allowAll := itemTargetModes(def)
	if allowSingle && s.itemTargetIndex >= 0 && s.itemTargetIndex < partySize {
		s.itemTargetIndex = firstValidTarget(s.itemTargetIndex, partySize, func(i int) bool {
			if def.Revive {
				return s.game.PlayerHP[i] <= 0
			}
			return s.game.PlayerHP[i] > 0
		})
	}

	optionCount := partySize
	if allowSingle && allowAll {
		optionCount = partySize + 1
	} else if !allowSingle {
		optionCount = 1
		s.itemTargetIndex = partySize
	}
	if allowSingle && isMenuUpPressed() {
		if moveListIndex(&s.itemTargetIndex, -1, optionCount) {
			s.game.Audio.PlaySEByKey("cursor")
		}
	}
	if allowSingle && isMenuDownPressed() {
		if moveListIndex(&s.itemTargetIndex, 1, optionCount) {
			s.game.Audio.PlaySEByKey("cursor")
		}
	}

	tappedIdx, tappedOk := s.hitTestItemTargets(allowAll)
	if tappedOk && !allowSingle && tappedIdx != partySize {
		tappedOk = false
	}
	tapped := tapSelectOrConfirm(tappedIdx, tappedOk, &s.itemTargetIndex, s.game.Audio)

	hadTouch := len(justPressedTouchPoints()) > 0
	if isEscapePressed() || (hadTouch && !tappedOk) {
		s.game.Audio.PlaySEByKey("cancel")
		s.pendingItemID = ""
		s.battlePhase = phaseItemMenu
		return
	}
	if !isConfirmKeyPressed() && !tapped {
		return
	}
	s.lastItemTarget[p] = s.itemTargetIndex

	used := false
	ctReductionTarget := -1
	if s.itemTargetIndex == partySize {
		for i := range partySize {
			if s.applyItemToTargetInBattle(def, i) {
				used = true
			}
		}
	} else {
		target := s.itemTargetIndex
		if !def.Revive && s.game.PlayerHP[target] <= 0 {
			s.game.Audio.PlaySEByKey("error")
			return
		}
		if s.applyItemToTargetInBattle(def, target) {
			used = true
			if def.NextActionCTReduction > 0 {
				ctReductionTarget = target
			}
		}
	}

	if !used {
		s.game.Audio.PlaySEByKey("error")
		return
	}

	s.finishUsingBattleItem(def, ctReductionTarget)
	s.pendingItemID = ""
}

func (s *BattleScene) applyItemToTargetInBattle(def ItemDef, target int) bool {
	if target < 0 || target >= partySize {
		return false
	}
	if def.DoubleEXP {
		if s.isBossBattle() {
			return false
		}
		s.expBoostActive = true
		return true
	}
	if def.NextActionCTReduction > 0 {
		return s.game.PlayerHP[target] > 0
	}
	_, mpHealed, applied := applyItemEffect(s.game, def, target)
	if def.CureDebuff {
		s.PlayerDebuffs[target] = nil
	}
	if !applied {
		// In battle, an HP restorative can still be spent as an action even
		// when the target is already at full HP. Field use remains effect-only.
		if def.Revive || s.game.PlayerHP[target] <= 0 ||
			(def.HealHP <= 0 && def.HealHPPercent <= 0) {
			return false
		}
	}

	displayHPHeal := def.HealHP + s.game.PlayerMaxHP[target]*def.HealHPPercent/100
	if displayHPHeal > 0 {
		s.spawnDamagePop(DamagePop{
			Value:  displayHPHeal,
			X:      s.partyScreenX[target] + spriteFrameW/2,
			Y:      s.partyScreenY[target] - partyDamagePopOffsetY,
			Vy:     -45.0,
			Timer:  0.0,
			IsHeal: true,
		})
	}
	if mpHealed > 0 {
		s.spawnDamagePop(DamagePop{
			Value:  mpHealed,
			X:      s.partyScreenX[target] + spriteFrameW/2,
			Y:      s.partyScreenY[target] - partyDamagePopOffsetY - 15.0,
			Vy:     -45.0,
			Timer:  -0.1,
			IsHeal: true,
			IsMP:   true,
		})
	}
	return true
}

func (s *BattleScene) useBattleItemWithoutTarget(def ItemDef) {
	if def.GuaranteedEscape {
		if s.isBossBattle() {
			s.game.Audio.PlaySEByKey("error")
			s.battlePhase = phaseItemMenu
			return
		}
		s.game.ConsumeItem(def.ID, 1)
		p := s.waitingActor
		if p >= 0 && p < partySize {
			s.lastItemIndex[p] = s.itemIndex
		}
		s.game.Audio.PlaySEByKey("item_use")
		s.game.Audio.PlaySEByKeyRepeated("dash", 3)
		s.completeFlee()
		return
	}
	s.finishUsingBattleItem(def, -1)
}

func (s *BattleScene) finishUsingBattleItem(def ItemDef, ctReductionTarget int) {
	p := s.waitingActor
	if p >= 0 && p < partySize {
		s.lastItemIndex[p] = s.itemIndex
		s.lastCommandIndex[p] = cmdItem
	}
	s.game.Audio.PlaySEByKey("item_use")
	s.game.ConsumeItem(def.ID, 1)
	s.addGaugePoint(def.GaugePoint)
	s.battleLog = def.Name
	s.battleLogTimer = battleLogDuration
	s.finishPlayerTurn(def.ReturnPosition)
	if ctReductionTarget >= 0 && ctReductionTarget < partySize {
		s.nextActionCTReductions[ctReductionTarget] += def.NextActionCTReduction
	}
}
