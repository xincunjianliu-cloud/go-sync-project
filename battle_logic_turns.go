package main

import (
	"math"
	"sort"
	"strings"
)

// skillSpriteAnim は味方pのskillIdx番目のスキルで再生するスプライトシートの行と
// コマ数を返す。表はスキル名で引く。表にないスキルは通常攻撃のアニメにする。
func (s *BattleScene) skillSpriteAnim(p, skillIdx int) (row, frames int) {
	row = spriteRowAttack
	skills := s.game.CharacterSkills(p)
	if r, ok := partySkillSpriteRow[p][skills[skillIdx].Name]; ok {
		row = r
	}
	return row, partySpriteRowFrames[p][row]
}

// startCast は回復・補助スキルを使ったアニメ（スプライトシートのrow行の
// 先頭framesコマ）をactorに再生させる。
func (s *BattleScene) startCast(actor, row, frames int) {
	s.healingCaster = actor
	s.startPose(actor, poseHealCast)
	s.actionRow[actor] = row
	s.actionFrames[actor] = frames
	s.healingAnimTimer[actor] = actionAnimDuration(frames)
}

// startRecv は回復・補助スキルを受けたアニメ（スプライトシートのrow行）を
// targetに再生させる。
func (s *BattleScene) startRecv(target, row int) {
	s.recvRow[target] = row
	s.recvTimer[target] = actionAnimDuration(partySpriteRowFrames[target][row])
	s.startPose(target, poseRecv)
}

func (s *BattleScene) tickATB(dt float64) {
	for i := range partySize {
		if s.waitStance[i] || s.waitCancelHold[i] > 0 || s.game.PlayerHP[i] <= 0 {
			continue
		}
		speed := atbBaseSpeed
		if s.rewindActive {
			speed *= 1.5
		}
		s.atbGauge[i] = min(s.atbGauge[i]+speed*dt, atbMax)
	}
	for _, i := range s.aliveEnemyIndices() {
		actor := s.enemyActorIndex(i)
		s.atbGauge[actor] = min(s.atbGauge[actor]+atbBaseSpeed*dt, atbMax)
	}
}

func (s *BattleScene) updateRewind(dt float64) {
	if !s.rewindActive {
		return
	}
	s.rewindTimer -= dt
	if s.rewindTimer <= 0 {
		s.rewindTimer = 0
		s.rewindActive = false
		s.showBattleLog("巻き戻し効果が切れた", battleLogDuration)
	}
}

func (s *BattleScene) fleeSuccessRate() int {
	if s.fleeForbidden() {
		return 0
	}
	alive := s.aliveEnemyIndices()
	if len(alive) == 0 {
		return 100
	}
	totalLv := 0
	for _, i := range alive {
		totalLv += s.enemies[i].Lv
	}
	avgLv := float64(totalLv) / float64(len(alive))
	rate := 70 + int((float64(s.game.PlayerLv[0])-avgLv)*10)
	return min(max(rate, 10), 100)
}

func (s *BattleScene) isBossBattle() bool {
	return strings.HasPrefix(s.enemyType, "boss_")
}

// fleeForbidden は逃げられない戦闘(ボス戦・会話の途中の戦闘)か。
func (s *BattleScene) fleeForbidden() bool {
	return s.isBossBattle() || s.talk != nil
}

const atbBaseSpeed = 25.0

const (
	// Return-to-timeline position (0-100) after each non-skill action.
	// Each of these is individually configurable; all default to 5 for now.
	normalAttackReturnPosition      = 5.0
	enemyNormalAttackReturnPosition = 5.0
	rewindReturnPosition            = 5.0
	waitCancelReturnPosition        = 5.0
	fleeFailReturnPosition          = 5.0
)

// fleeMessageDuration は、逃げられたか・逃げられなかったかを知らせる秒数。
const fleeMessageDuration = 1.5

// normalAttackGaugePoint is how many synergy gauge points a normal attack
// adds. Skill uses instead add their own SkillLevelData.GaugePoint.
const normalAttackGaugePoint = 1

// spdReturnBonusMax is the extra return position (0-100 units) the fastest
// actor in a battle gets on top of every return position; the slowest gets
// 0 and everyone else is interpolated linearly by Spd. Since every gauge
// fills at the same atbBaseSpeed, this is what makes Spd matter each turn.
const spdReturnBonusMax = 10.0

// spdStartBonusMax is the same idea for the battle-start position: the
// fastest actor starts this far along, the slowest at 0. It is much wider
// than spdReturnBonusMax so Spd gaps stay visible at the start instead of
// being swallowed by the atbIconSpacing push-apart (~7 units per icon).
const spdStartBonusMax = 40.0

// atbIconSpacing is the minimum gap, in the same 0-100 units as atbGauge,
// between two icons on the timeline so they don't overlap.
const atbIconSpacing = iconSize / (goalCenterX - timelineStartX) * atbMax

// spdBonus maps spd linearly onto 0..bonusMax across [minSpd, maxSpd].
func spdBonus(spd, minSpd, maxSpd, bonusMax float64) float64 {
	if maxSpd <= minSpd {
		return 0
	}
	r := (spd - minSpd) / (maxSpd - minSpd)
	return bonusMax * min(max(r, 0), 1)
}

// timelineOccupant is another actor's icon already sitting on the track.
type timelineOccupant struct {
	pos, spd float64
}

// resolveTimelinePos returns where an actor with the given spd should land
// when placed at pos, so its icon doesn't overlap any occupant. If pos is
// taken, the newcomer slots in front (right) of the occupant when it is
// strictly faster and behind (left) otherwise, continuing in that direction
// past any further occupants until it finds a free spot. If that runs off
// the track it tries the opposite direction, and failing both keeps pos.
// Landing at atbMax is never resolved: the goal is a queue, not the track.
func resolveTimelinePos(pos, spd float64, others []timelineOccupant, spacing float64) float64 {
	pos = min(max(pos, 0), atbMax)
	if pos >= atbMax {
		return pos
	}
	const eps = 1e-6
	blocker := func(p float64) (timelineOccupant, bool) {
		for _, o := range others {
			if math.Abs(o.pos-p) < spacing-eps {
				return o, true
			}
		}
		return timelineOccupant{}, false
	}
	first, hit := blocker(pos)
	if !hit {
		return pos
	}
	dir := -1.0
	if spd > first.spd {
		dir = 1.0
	}
	for _, d := range []float64{dir, -dir} {
		o := first
		for range len(others) + 1 {
			p := o.pos + d*spacing
			if p < 0 || p >= atbMax {
				break
			}
			var blocked bool
			if o, blocked = blocker(p); !blocked {
				return p
			}
		}
	}
	return pos
}

// actorOnTrack reports whether actor's icon is currently drawn on the
// timeline track (as opposed to dead, at the goal, or in the wait rows).
func (s *BattleScene) actorOnTrack(actor int) bool {
	if actor < partySize {
		if s.game.PlayerHP[actor] <= 0 || s.deadWaitStuck[actor] ||
			s.waitStance[actor] || s.waitCancelHold[actor] > 0 {
			return false
		}
	} else if s.enemies[enemySlotFromActor(actor)].HP <= 0 {
		return false
	}
	return s.atbGauge[actor] < atbMax
}

// placeOnTimeline sets actor's gauge to pos, nudged by resolveTimelinePos
// so it doesn't land on top of another icon already on the track.
func (s *BattleScene) placeOnTimeline(actor int, pos float64) {
	s.atbGauge[actor] = s.timelineLanding(actor, pos)
}

// timelineLanding は、actor を pos に置くと実際に止まる位置。
func (s *BattleScene) timelineLanding(actor int, pos float64) float64 {
	var others []timelineOccupant
	for a := 0; a < partySize+len(s.enemies); a++ {
		if a != actor && s.actorOnTrack(a) {
			others = append(others, timelineOccupant{s.atbGauge[a], s.actorSpd(a)})
		}
	}
	return resolveTimelinePos(pos, s.actorSpd(actor), others, atbIconSpacing)
}

// actorReturnBonus is actor's Spd-based bonus added to return positions.
func (s *BattleScene) actorReturnBonus(actor int) float64 {
	return spdBonus(s.actorSpd(actor), s.minActorSpd, s.maxActorSpd, spdReturnBonusMax)
}

func (s *BattleScene) resetPlayerGaugeTo(actor int, pos float64) {
	s.atbGauge[actor] = s.playerReturnLanding(actor, pos)
	s.nextActionCTReductions[actor] = max(s.nextActionCTReductions[actor]-1, 0)
}

// playerReturnLanding は、復帰位置 pos の行動をした味方 actor が戻る位置。
func (s *BattleScene) playerReturnLanding(actor int, pos float64) float64 {
	if s.nextActionCTReductions[actor] > 0 {
		pos = atbMax - (atbMax-pos)*0.5 // CT(ゴールまでの残り)を半分にする
	}
	return s.timelineLanding(actor, pos+s.actorReturnBonus(actor))
}

// nextTurnPreview は、いま選んでいる行動をした後に、番の来ている味方が行動順の
// どこへ戻るか。戻る位置が決まらない行動(たいき・巻き戻し・にげる)は false。
func (s *BattleScene) nextTurnPreview() (pos float64, ok bool) {
	p := s.waitingActor
	if p < 0 || s.autoBattleOn() {
		return 0, false
	}
	switch s.battlePhase {
	case phasePlayerMenu:
		if s.commandIndex != cmdNormalAttack {
			return 0, false
		}
		pos = normalAttackReturnPosition
	case phaseSkillMenu:
		if !s.game.IsSkillUnlocked(p, s.skillIndex) {
			return 0, false
		}
		pos = s.selectedSkillData().ReturnPosition
	case phaseTargetSelect, phaseHealSelect:
		if s.pendingSynergy {
			return 0, false
		}
		pos = s.pendingActionReturnPosition()
	case phaseItemMenu, phaseItemTarget:
		id := s.pendingItemID
		if s.battlePhase == phaseItemMenu {
			items := s.battleUsableItems()
			if s.itemIndex >= len(items) {
				return 0, false
			}
			id = items[s.itemIndex].ItemID
		}
		def, found := GetItemDef(id)
		if !found || def.GuaranteedEscape {
			return 0, false
		}
		pos = def.ReturnPosition
	default:
		return 0, false
	}
	return s.playerReturnLanding(p, pos), true
}

func (s *BattleScene) resetEnemyGaugeTo(slot int, pos float64) {
	actor := s.enemyActorIndex(slot)
	s.placeOnTimeline(actor, pos+s.actorReturnBonus(actor))
}

// initTimelinePositions sets every actor's starting gauge to their
// spdStartBonusMax-scaled Spd bonus, placing slowest first so faster actors
// slot in front on ties.
func (s *BattleScene) initTimelinePositions() {
	n := partySize + len(s.enemies)
	s.minActorSpd, s.maxActorSpd = math.Inf(1), math.Inf(-1)
	order := make([]int, n)
	for a := range order {
		order[a] = a
		spd := s.actorSpd(a)
		s.minActorSpd = min(s.minActorSpd, spd)
		s.maxActorSpd = max(s.maxActorSpd, spd)
		// Park everyone at the goal so unplaced actors don't count as
		// occupants while the others are being placed.
		s.atbGauge[a] = atbMax
	}
	sort.SliceStable(order, func(i, j int) bool {
		return s.actorSpd(order[i]) < s.actorSpd(order[j])
	})
	for _, a := range order {
		s.placeOnTimeline(a, spdBonus(s.actorSpd(a), s.minActorSpd, s.maxActorSpd, spdStartBonusMax))
	}
}

// pendingActionReturnPosition resolves the return position for whatever
// player action is currently recorded in s.pendingSkill.
func (s *BattleScene) pendingActionReturnPosition() float64 {
	if data, ok := s.pendingSkillData(); ok {
		return data.ReturnPosition
	}
	return normalAttackReturnPosition
}

func (s *BattleScene) actorPosX(actor int) float64 {
	return s.timelineIconX(s.atbGauge[actor])
}

// timelineIconX は、行動順の pos の位置にあるアイコンの左端。
func (s *BattleScene) timelineIconX(pos float64) float64 {
	return timelineStartX + min(pos/atbMax, 1)*(goalCenterX-timelineStartX) - iconSize/2
}

func (s *BattleScene) isActorReady(actor int) bool {
	if actor < partySize && s.waitCancelHold[actor] > 0 {
		return false
	}
	return s.atbGauge[actor] >= atbMax
}

func (s *BattleScene) tryStartNextActor() {
	if s.battleLogTimer > 0 {
		return
	}
	best := -1
	for i := range partySize {
		if !s.isActorReady(i) || s.waitStance[i] {
			continue
		}
		if best < 0 || s.actsBefore(i, best) {
			best = i
		}
	}
	if best >= 0 {
		s.openPlayerMenu(best)
		return
	}
	bestEnemy := -1
	for _, i := range s.aliveEnemyIndices() {
		actor := s.enemyActorIndex(i)
		if s.isActorReady(actor) && (bestEnemy < 0 || s.actsBefore(actor, s.enemyActorIndex(bestEnemy))) {
			bestEnemy = i
		}
	}
	if bestEnemy >= 0 {
		s.actingEnemySlot = bestEnemy
		s.waitingActor = s.enemyActorIndex(bestEnemy)
		s.enemyIsActing = true
		s.enemyWindupTimer = enemyWindupDuration
		s.chooseEnemyAction()
	}
}

// actorSpd returns the Spd stat of a party member or enemy actor index.
func (s *BattleScene) actorSpd(actor int) float64 {
	if actor < partySize {
		return float64(s.game.PlayerSpd[actor])
	}
	return s.enemies[enemySlotFromActor(actor)].Speed
}

// actsBefore reports whether actor a should take its turn before b: the
// higher gauge wins, and on a tie (e.g. both capped at atbMax) the higher
// Spd goes first. Remaining ties keep the existing index order.
func (s *BattleScene) actsBefore(a, b int) bool {
	if s.atbGauge[a] != s.atbGauge[b] {
		return s.atbGauge[a] > s.atbGauge[b]
	}
	return s.actorSpd(a) > s.actorSpd(b)
}

func (s *BattleScene) openPlayerMenu(actor int) {
	s.waitingActor = actor
	s.pendingSynergy = false
	s.commandTapArmed = false
	s.commandIndex = s.lastCommandIndex[actor]
	if s.sealTimer[actor] > 0 || s.commandIndex == cmdItem && !s.hasAnyBattleUsableItem() {
		s.commandIndex = cmdNormalAttack
	}
	s.battlePhase = phasePlayerMenu
	s.commandScroll = scrollView{}
	s.startPose(actor, poseReady)
	s.readySlideX[actor] = 0.0
	s.game.Audio.PlaySEByKey("action_start")
}

func (s *BattleScene) updatePlayerMenu(dt float64) {
	if s.autoBattleOn() {
		s.runAutoAttack()
		return
	}
	cmds := s.battleCommandList()
	row := s.battleCommandRow(cmds)
	// 上下左右のキーでマス目の中を動く。
	if battleCommandGrid.move(&row, len(cmds)) {
		s.game.Audio.PlaySEByKey("cursor")
	}
	// 数字キーで左上からN番目のコマンドにカーソルを移す(決定は別に押す)。
	if dg, ok := pressedDigitKey(); ok {
		if r, ok := digitToIndex(dg, len(cmds), false); ok && r != row {
			row = r
			s.game.Audio.PlaySEByKey("cursor")
		}
	}
	// コマンドは全部見えているのでスクロールしない。押した所を知るのに使う。
	scroll := s.commandScroll.update(dt, battleCommandGrid.scrollArea(len(cmds)))
	if scroll.busy {
		s.commandIndex = cmds[row]
		return
	}
	tappedRow, tappedOk := -1, false
	if scroll.tapped {
		tappedRow, tappedOk = battleCommandGrid.indexAt(len(cmds), 0, scroll.tap)
	}
	tapped := tapArmSelectOrConfirm(tappedRow, tappedOk, &row, &s.commandTapArmed, s.game.Audio)
	s.commandIndex = cmds[row]
	if isConfirmKeyPressed() || tapped {
		s.runPlayerCommand()
	}
}

// runPlayerCommand は、選んでいるコマンド(commandIndex)を決定する。
func (s *BattleScene) runPlayerCommand() {
	p, cmd := s.waitingActor, s.commandIndex
	if !s.battleCommandEnabled(cmd) {
		s.game.Audio.PlaySEByKey("error")
		return
	}
	s.game.Audio.PlaySEByKey("decide")
	if cmd != cmdItem && cmd != cmdRewind {
		s.lastCommandIndex[p] = cmd
	}

	switch cmd {
	case cmdItem:
		s.itemIndex = s.lastItemIndex[p]
		s.itemScroll = scrollView{}
		s.battlePhase = phaseItemMenu
	case cmdRewind:
		s.executeRewind()
	case cmdNormalAttack:
		s.pendingSkill = 0
		s.pendingSynergy = false
		s.openEnemyTargetSelect(TargetSingle)
	case cmdSkill:
		s.skillIndex = s.lastSkillIndex[p]
		if !s.game.IsSkillUnlocked(p, s.skillIndex) {
			s.skillIndex, _ = s.game.SkillAtDisplayRow(p, 0)
		}
		s.skillMenuOpenTimer = 0.1
		s.battlePhase = phaseSkillMenu
		battleSubGrid.scrollTo(&s.skillScroll, s.game.SkillDisplayRow(p, s.skillIndex), s.battleSkillRowCount(p))
	case cmdWait:
		// The member completing the 4-person wait picks the synergy target.
		if s.othersAllInWaitStance(p) {
			s.pendingSkill = 0
			s.pendingSynergy = true
			s.openEnemyTargetSelect(waitAttack.Target)
			return
		}
		s.enterWaitStance(p)
		s.waitingActor = -1
		s.battlePhase = phaseATB
		s.tryStartNextActor()
	case cmdFlee:
		s.game.Audio.PlaySEByKeyRepeated("dash", 3)
		if rollPercent(s.fleeSuccessRate()) {
			s.completeFlee()
			return
		}
		s.game.Audio.PlaySEByKey("error")
		s.showBattleLog("逃げられなかった", fleeMessageDuration)
		s.finishPlayerTurn(fleeFailReturnPosition)
	}
}

// openEnemyTargetSelect は、敵を選ぶところに進む。最初に選ばれているのは、全体に出す
// 行動なら全員、そうでなければ前に狙った敵(倒れていれば、いちばん前の敵)。
func (s *BattleScene) openEnemyTargetSelect(target SkillTarget) {
	if target == TargetAll {
		s.targetIndex = maxEnemies
	} else {
		s.targetIndex = s.livingEnemyTarget(s.lastEnemyTarget[s.waitingActor])
	}
	s.battlePhase = phaseTargetSelect
}

func (s *BattleScene) completeFlee() {
	s.fleeSucceeded = true
	s.restoreMaxHP()
	s.balance.finish(s, balanceFled)
	s.showBattleLog("逃げきれた！", fleeMessageDuration)
	s.battlePhase = phaseMessage
}

func (s *BattleScene) playSkillLevelCursorSE(level int) {
	switch level {
	case 2:
		s.game.Audio.PlaySEByKey("skill_level_2")
	case 3:
		s.game.Audio.PlaySEByKey("skill_level_3")
	default:
		s.game.Audio.PlaySEByKey("cursor")
	}
}

func (s *BattleScene) updateSkillMenu(dt float64) {
	if s.skillMenuOpenTimer > 0 {
		s.skillMenuOpenTimer -= dt
		menuKeys.wait()
		return
	}
	p := s.waitingActor
	skills := s.game.CharacterSkills(p)

	// 下のコマンドを押したら、そちらに切り替える。
	if s.updateSubWindowCommandTap(cmdSkill) {
		return
	}

	// 一覧は覚えているスキルだけを詰めて並べているので、マスの番号とスキルを
	// 直しながら動かす・スクロールする(アイテムの一覧と同じ動き)。
	rowCount := s.battleSkillRowCount(p)
	if row := s.game.SkillDisplayRow(p, s.skillIndex); battleSubGrid.move(&row, rowCount) {
		if idx, ok := s.game.SkillAtDisplayRow(p, row); ok {
			s.skillIndex = idx
			s.game.Audio.PlaySEByKey("cursor")
		}
	}

	tappedIdx, tappedOk := -1, false
	battleSubGrid.showIndex(&s.skillScroll, s.game.SkillDisplayRow(p, s.skillIndex), rowCount)
	scroll := s.skillScroll.update(dt, battleSubGrid.scrollArea(rowCount))
	if scroll.moved {
		row := battleSubGrid.visibleIndex(&s.skillScroll, s.game.SkillDisplayRow(p, s.skillIndex), rowCount)
		if idx, ok := s.game.SkillAtDisplayRow(p, row); ok {
			s.skillIndex = idx
		}
	}
	if scroll.busy {
		return
	}
	if scroll.tapped {
		// 選んでいるスキルのLvの▲・▼を押して離したら、レベルを1つ変える
		// (決定はしない)。フリックでは変わらない。
		if lv, ok := s.skillLevelTapped(p, scroll.tap); ok {
			s.setSkillLevelCursor(p, lv)
			return
		}
		if row, ok := battleSubGrid.indexAt(rowCount, s.skillScroll.offset, scroll.tap); ok {
			tappedIdx, tappedOk = s.game.SkillAtDisplayRow(p, row)
		}
	}
	tapped := tapSelectOrConfirm(tappedIdx, tappedOk, &s.skillIndex, s.game.Audio)

	s.skillLevelCursors[p][s.skillIndex] = s.skillLevelCursor(p, s.skillIndex)
	// 数字キーでLvを直接選ぶ(メニューのスキル画面と同じ。覚えているLvより
	// 大きい数字なら一番上のLv)。左右キーはマス目の中を動くのに使うので、
	// キーでLvを変えるのはこの数字キーだけ(指ではLvの▲・▼)。
	if dg, ok := pressedDigitKey(); ok {
		if idx, ok := digitToIndex(dg, s.game.skillLevel(p, s.skillIndex), true); ok {
			s.setSkillLevelCursor(p, idx+1)
		}
	}
	if isEscapePressed() || (!tappedOk && isTapOutsideBattleSubWindow()) {
		s.game.Audio.PlaySEByKey("cancel")
		s.battlePhase = phasePlayerMenu
		return
	}

	if !isConfirmKeyPressed() && !tapped {
		return
	}

	lv := s.skillLevelCursors[p][s.skillIndex]
	data := skills[s.skillIndex].Levels[lv-1]
	// 使える相手がいないのは、倒れている味方がいないときの復活など。
	noTarget := data.targetsAlly() && data.Target != TargetSelf && len(s.allyAllTargets(data)) == 0
	if !s.game.IsSkillUnlocked(p, s.skillIndex) || s.game.PlayerMP[p] < s.effectiveMPCost(data.MPCost) || noTarget {
		s.game.Audio.PlaySEByKey("error")
		return
	}
	s.game.Audio.PlaySEByKey("decide")
	s.pendingSkill = s.skillIndex + 1
	s.lastSkillIndex[p] = s.skillIndex
	s.lastSkillLevel[p][s.skillIndex] = lv

	if data.Target == TargetSelf {
		s.executeSelfSkill()
		return
	}
	if data.targetsAlly() {
		if data.Target == TargetAll {
			s.healTargetIndex = partySize
		} else {
			s.healTargetIndex = firstValidTarget(s.lastHealTarget[p], partySize, func(i int) bool {
				return s.allyTargetValid(data, i)
			})
		}
		s.battlePhase = phaseHealSelect
		return
	}

	s.openEnemyTargetSelect(data.Target)
}
