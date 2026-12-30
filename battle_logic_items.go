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
	if isEscapePressed() {
		s.game.Audio.PlaySEByKey("cancel")
		s.battlePhase = phasePlayerMenu
		return
	}
	// 下のコマンドを押したら、そちらに切り替える。
	if s.updateSubWindowCommandTap(cmdItem) {
		return
	}

	items := s.battleUsableItems()
	n := len(items)
	s.itemIndex = min(s.itemIndex, n-1)
	if battleSubGrid.move(&s.itemIndex, n) {
		s.game.Audio.PlaySEByKey("cursor")
	}
	battleSubGrid.showIndex(&s.itemScroll, s.itemIndex, n)
	scroll := s.itemScroll.update(dt, battleSubGrid.scrollArea(n))
	if scroll.moved {
		s.itemIndex = battleSubGrid.visibleIndex(&s.itemScroll, s.itemIndex, n)
	}
	if scroll.busy {
		return
	}
	tappedIdx, tappedOk := -1, false
	if scroll.tapped {
		tappedIdx, tappedOk = battleSubGrid.indexAt(n, s.itemScroll.offset, scroll.tap)
	}
	tapped := tapSelectOrConfirm(tappedIdx, tappedOk, &s.itemIndex, s.game.Audio)
	if !tappedOk && isTapOutsideBattleSubWindow() {
		s.game.Audio.PlaySEByKey("cancel")
		s.battlePhase = phasePlayerMenu
		return
	}
	if !isConfirmKeyPressed() && !tapped {
		return
	}

	def, _ := GetItemDef(items[s.itemIndex].ItemID)
	s.game.Audio.PlaySEByKey("decide")
	if def.Target == TargetOther {
		s.useBattleItem(def, nil)
		return
	}
	s.pendingItemID = def.ID
	if def.Target == TargetAll {
		s.itemTargetIndex = partySize
	} else {
		s.itemTargetIndex = firstValidItemTarget(s.game, def, s.lastItemTarget[s.waitingActor])
	}
	s.battlePhase = phaseItemTarget
}

func (s *BattleScene) updateItemTargetSelect() {
	def, _ := GetItemDef(s.pendingItemID)
	allowSingle, allowAll := itemTargetModes(def)
	if singles, all := splitAllTarget(itemTargetOptions(s.game, def)); moveTargetCursor(&s.itemTargetIndex, menuStepY(), menuPressX(), singles, all) {
		s.game.Audio.PlaySEByKey("cursor")
	}

	tappedIdx, tappedOk := s.hitTestPartyTargets(allowAll)
	if tappedOk && !allowSingle && tappedIdx != partySize {
		tappedOk = false
	}
	tapped := tapArmSelectOrConfirm(tappedIdx, tappedOk, &s.itemTargetIndex, &s.tapArmed, s.game.Audio)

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
	rememberTarget(&s.lastItemTarget[s.waitingActor], s.itemTargetIndex, partySize)

	var targets []int
	for i := range partySize {
		if i == s.itemTargetIndex || s.itemTargetIndex == partySize {
			targets = append(targets, i)
		}
	}
	s.useBattleItem(def, targets)
}

// useBattleItem は、defをtargetsの味方に使う(使う人を選ばないアイテムなら空)。
// 何も効かないときは、使わずにエラーの音だけ鳴らす。
func (s *BattleScene) useBattleItem(def ItemDef, targets []int) {
	if def.GuaranteedEscape {
		s.game.ConsumeItem(def.ID)
		s.game.Audio.PlaySEByKey("item_use")
		s.game.Audio.PlaySEByKeyRepeated("dash", 3)
		s.completeFlee()
		return
	}
	used := def.Target == TargetOther // ゲージがたまるだけのアイテム
	if def.DoubleEXP {
		// もう効いているときに使っても、アイテムがむだに減るだけになる。
		used = !s.isBossBattle() && !s.expBoostActive
		s.expBoostActive = s.expBoostActive || used
	}
	var affected []int
	for _, i := range targets {
		if s.applyItemToTargetInBattle(def, i) {
			affected = append(affected, i)
		}
	}
	if !used && len(affected) == 0 {
		s.game.Audio.PlaySEByKey("error")
		return
	}
	s.pendingItemID = ""
	s.finishUsingBattleItem(def, affected)
}

// applyItemToTargetInBattle は、味方1人への効果を出し、効いたかを返す。CTが減る分は、
// 使った人の番が終わってから付ける(finishUsingBattleItem)。
func (s *BattleScene) applyItemToTargetInBattle(def ItemDef, target int) bool {
	// 倒れている味方には生き返らせるアイテムしか、生きている味方にはそれ以外しか効かない。
	if !itemTargetValid(s.game, def, target) {
		return false
	}
	_, _, applied := applyItemEffect(s.game, def, target)
	if def.Revive {
		s.returnRevivedToTimeline(target, s.atbGauge[target])
	}
	if def.CureDebuff {
		s.PlayerMods[target] = withoutLowered(s.PlayerMods[target])
		s.sealTimer[target] = 0
	}
	// 数字は、満タンで切り捨てた分も含めたアイテムの回復量を出す。
	displayHPHeal := def.HealHP + s.game.PlayerMaxHP[target]*def.HealHPPercent/100
	displayMPHeal := 0
	if !def.Revive {
		displayMPHeal = def.HealMP + s.game.PlayerMaxMP[target]*def.HealMPPercent/100
	}
	if displayHPHeal > 0 {
		s.spawnPartyPop(target, DamagePop{Value: displayHPHeal, IsHeal: true})
	}
	if displayMPHeal > 0 {
		s.spawnPartyPop(target, DamagePop{Value: displayMPHeal, Timer: -0.1, IsHeal: true, IsMP: true})
	}
	// In battle, an HP or MP restorative can still be spent as an action even
	// when the target is already full. Field use remains effect-only.
	return applied || displayHPHeal > 0 || displayMPHeal > 0 || def.NextActionCTReduction > 0
}

func (s *BattleScene) finishUsingBattleItem(def ItemDef, affected []int) {
	p := s.waitingActor
	s.lastItemIndex[p] = s.itemIndex
	s.lastCommandIndex[p] = cmdItem
	s.balance.use(tallyParty, PlayerNames[p], def.Name)
	s.game.Audio.PlaySEByKey("item_use")
	s.game.ConsumeItem(def.ID)
	s.addGaugePoint(def.GaugePoint)
	s.showBattleLog(def.Name, battleLogDuration)
	s.finishPlayerTurn(def.ReturnPosition)
	for _, i := range affected {
		s.nextActionCTReductions[i] += def.NextActionCTReduction
	}
}
