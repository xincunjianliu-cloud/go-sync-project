package main

import "github.com/hajimehoshi/ebiten/v2"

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

func (s *BattleScene) updateItemMenu() {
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

	if isMenuDownPressed() {
		s.itemIndex = (s.itemIndex + 1) % len(items)
		s.game.Audio.PlaySEByKey("cursor")
	}
	if isMenuUpPressed() {
		s.itemIndex = (s.itemIndex - 1 + len(items)) % len(items)
		s.game.Audio.PlaySEByKey("cursor")
	}
	firstVisible, lastVisible := s.battleItemVisibleRange(len(items))
	s.itemFirstVisible = firstVisible
	if s.updateBattleItemScrollBar(len(items), firstVisible, lastVisible) {
		return
	}
	_, wheelY := ebiten.Wheel()
	s.scrollBattleItemListByWheel(len(items), wheelY)
	firstVisible, lastVisible = s.battleItemVisibleRange(len(items))
	tappedIdx, tappedOk := s.hitTestBattleItemRowsFrom(len(items), firstVisible, lastVisible)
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
		s.itemTargetIndex = s.restoredBattleItemTarget(def)
	}
	s.battlePhase = phaseItemTarget
}

func (s *BattleScene) restoredBattleItemTarget(def ItemDef) int {
	if def.Target == TargetAll {
		return partySize
	}
	last := 0
	if s.waitingActor >= 0 && s.waitingActor < partySize {
		last = s.lastItemTarget[s.waitingActor]
	}
	if def.Target == TargetBoth && last == partySize {
		return partySize
	}
	return firstValidTarget(last, partySize, func(i int) bool {
		if def.Revive {
			return s.game.PlayerHP[i] <= 0
		}
		return s.game.PlayerHP[i] > 0
	})
}

func (s *BattleScene) updateBattleItemScrollBar(itemCount, firstVisible, lastVisible int) bool {
	barX, trackY, trackHeight, _, thumbH, ok := s.battleItemScrollBarGeometry(itemCount, firstVisible, lastVisible)
	if !ok {
		s.itemScrollBarDrag.step(float64(gameWidth)+1, 0, 0, 0)
		return false
	}

	dragRectX := barX - itemScrollBarTouchPadX
	dragRectW := scrollBarCursorWidth + itemScrollBarTouchPadX*2
	delta := s.itemScrollBarDrag.step(dragRectX, trackY, dragRectW, trackHeight)
	moveRange := max(trackHeight-thumbH, 0)
	if delta != 0 && moveRange > 0 {
		visibleRows := lastVisible - firstVisible
		maxFirst := itemCount - visibleRows
		s.itemScrollBarDrag.stepScrollTop(
			-delta/moveRange*float64(maxFirst),
			1,
			&s.itemFirstVisible,
			maxFirst,
			&s.itemScrollAccum,
		)
		s.itemFirstVisible = max(0, min(s.itemFirstVisible, maxFirst))
		last := s.itemFirstVisible + visibleRows
		s.itemIndex = max(s.itemFirstVisible, min(s.itemIndex, last-1))
	}
	return s.itemScrollBarDrag.active || s.itemScrollBarDrag.justTapped
}

func (s *BattleScene) scrollBattleItemListByWheel(itemCount int, wheelY float64) {
	firstVisible, lastVisible := s.battleItemVisibleRange(itemCount)
	visibleRows := lastVisible - firstVisible
	maxFirst := itemCount - visibleRows
	if maxFirst <= 0 || wheelY == 0 {
		return
	}

	stepScrollTopByWheel(
		wheelY,
		battleSubRowHeight,
		&s.itemFirstVisible,
		maxFirst,
		&s.itemScrollAccum,
	)
	s.itemFirstVisible = max(0, min(s.itemFirstVisible, maxFirst))
	if s.itemFirstVisible == 0 && s.itemScrollAccum > 0 ||
		s.itemFirstVisible == maxFirst && s.itemScrollAccum < 0 {
		s.itemScrollAccum = 0
	}
	last := s.itemFirstVisible + visibleRows
	s.itemIndex = max(s.itemFirstVisible, min(s.itemIndex, last-1))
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

	cycleLen := partySize
	if allowSingle && allowAll {
		cycleLen = partySize + 1
	} else if !allowSingle {
		cycleLen = 1
		s.itemTargetIndex = partySize
	}
	if allowSingle && isMenuUpPressed() {
		s.itemTargetIndex = (s.itemTargetIndex - 1 + cycleLen) % cycleLen
		s.game.Audio.PlaySEByKey("cursor")
	}
	if allowSingle && isMenuDownPressed() {
		s.itemTargetIndex = (s.itemTargetIndex + 1) % cycleLen
		s.game.Audio.PlaySEByKey("cursor")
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
		s.game.Audio.PlaySEByKey("item_use")
		s.game.Audio.PlaySEByKeyRepeated("dash", 3)
		s.completeFlee()
		return
	}
	s.finishUsingBattleItem(def, -1)
}

func (s *BattleScene) finishUsingBattleItem(def ItemDef, ctReductionTarget int) {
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
