package main

func (s *BattleScene) battleUsableItems() []InventorySlot {
	return filterInventory(s.game.Inventory, func(def ItemDef) bool {
		if !def.UsableInBattle {
			return false
		}
		return !(def.DoubleEXP && s.isBossBattle()) && !(def.GuaranteedEscape && s.fleeForbidden())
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

	if moveListIndex(&s.itemIndex, menuStepY(), len(items)) {
		s.game.Audio.PlaySEByKey("cursor")
	}
	visibleRows := s.battleItemVisibleRows(len(items))
	s.itemScroll.showRow(s.itemIndex, visibleRows, len(items))
	scroll := s.itemScroll.update(dt, s.battleItemScrollArea(len(items)))
	s.itemFirstVisible = int(s.itemScroll.offset)
	if scroll.moved {
		s.itemIndex = s.itemScroll.visibleRow(s.itemIndex, visibleRows, len(items))
	}
	if scroll.busy {
		return
	}
	tappedIdx, tappedOk := -1, false
	if scroll.tapped {
		tappedIdx, tappedOk = s.hitTestBattleItemPoint(len(items), scroll.tap)
	}
	tapped := tapSelectOrConfirm(tappedIdx, tappedOk, &s.itemIndex, s.game.Audio)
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
		s.itemTargetIndex = firstValidItemTarget(s.game, def, s.lastItemTarget[s.waitingActor])
	}
	s.battlePhase = phaseItemTarget
}

func (s *BattleScene) battleItemVisibleRows(itemCount int) int {
	_, panelTop, _, panelHeight := s.battleSubPanelOrigin()
	return visibleBattleItemRowCount(itemCount, panelTop, min(panelTop+panelHeight, float64(gameHeight)))
}

func (s *BattleScene) battleItemScrollArea(itemCount int) scrollArea {
	s.itemFirstVisible = int(s.itemScroll.offset)
	firstVisible, lastVisible := s.battleItemVisibleRange(itemCount)
	viewport := s.battleItemListViewport(itemCount)
	area := scrollArea{
		maxOffset: float64(itemCount - s.battleItemVisibleRows(itemCount)),
		unitPx:    battleSubRowHeight,
		wheel:     viewport,
		drag:      viewport,
	}
	if barX, trackY, trackHeight, _, thumbH, ok := s.battleItemScrollBarGeometryAtOffset(itemCount, firstVisible, lastVisible, s.itemScroll.offset); ok {
		area.bar = scrollBarHitbox(barX, trackY, scrollBarCursorWidth, trackHeight, itemScrollBarTouchPadX)
		area.thumbH = thumbH
	}
	return area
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
		s.itemTargetIndex = firstValidItemTarget(s.game, def, s.itemTargetIndex)
	}

	if !allowSingle {
		s.itemTargetIndex = partySize
	}
	if moveAmongOptions(&s.itemTargetIndex, menuStepY(), itemTargetOptions(s.game, def)) {
		s.game.Audio.PlaySEByKey("cursor")
	}

	tappedIdx, tappedOk := s.hitTestPartyTargets(allowAll)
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
	x, y := s.partyPopPosition(target)
	if displayHPHeal > 0 {
		s.spawnDamagePop(DamagePop{
			Value:  displayHPHeal,
			X:      x,
			Y:      y,
			Vy:     -45.0,
			IsHeal: true,
		})
	}
	if mpHealed > 0 {
		s.spawnDamagePop(DamagePop{
			Value:  mpHealed,
			X:      x,
			Y:      y - 15.0,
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
		if s.fleeForbidden() {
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
