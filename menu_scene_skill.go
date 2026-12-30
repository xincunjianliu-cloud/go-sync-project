package main

import (
	"fmt"
	"slices"
)

// selectedSkillLevel は、スキル画面で選んでいるレベルの中身。
func (m *MenuScene) selectedSkillLevel() SkillLevelData {
	return m.game.CharacterSkills(m.skillCharIndex)[m.skillSubIndex].Levels[m.skillLevelCursor-1]
}

// skillLevelCellRect はskillIdx番目のスキルのレベルlvのマスのタップ範囲。
func (m *MenuScene) skillLevelCellRect(skillIdx, lv int) tapRect {
	y := skillRowStartY + float64(m.game.SkillDisplayRow(m.skillCharIndex, skillIdx))*skillRowGapY
	x := skillLevelStartX + float64(lv-1)*skillLevelGapX
	return tapRect{x: x - skillLevelGapX/2, y: y - skillRowGapY/2, w: skillLevelGapX, h: skillRowGapY}
}

// hitTestSkills は、押したスキルとレベル。名前を押したときのレベルは0。
func (m *MenuScene) hitTestSkills() (skillIdx, lv int, ok bool) {
	var rects []tapRect
	var cells [][2]int
	for i, sk := range m.game.CharacterSkills(m.skillCharIndex) {
		// 覚えていないスキルは一覧に出ていない（詰めた行が次のスキルと重なる）。
		if !m.game.IsSkillUnlocked(m.skillCharIndex, i) {
			continue
		}
		for lv := 1; lv <= len(sk.Levels); lv++ {
			rects = append(rects, m.skillLevelCellRect(i, lv))
			cells = append(cells, [2]int{i, lv})
		}
		name := m.skillLevelCellRect(i, 1)
		name.x, name.w = skillNameX-4, skillLevelStartX-skillNameX
		rects = append(rects, name)
		cells = append(cells, [2]int{i, 0})
	}
	hit, ok := hitTestTapRects(rects)
	if !ok {
		return 0, 0, false
	}
	return cells[hit][0], cells[hit][1], true
}

func (m *MenuScene) selectedSkillCellHeld() bool {
	return slices.ContainsFunc(activeTouchPoints(), m.skillLevelCellRect(m.skillSubIndex, m.skillLevelCursor).contains)
}

// reachableSkillLevel は、カーソルを置ける一番上のレベル(今のレベルの1つ上まで)。
func (m *MenuScene) reachableSkillLevel(skillIdx int) int {
	return min(m.game.skillLevel(m.skillCharIndex, skillIdx)+1, MaxSkillLevel)
}

func (m *MenuScene) updateSkillCharSel() {
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.menuState = menuStateMain
		return
	}
	if moveListIndex(&m.skillCharIndex, menuStepY(), partySize) {
		m.game.LastSkillCharIndex = m.skillCharIndex
		m.game.Audio.PlaySEByKey("cursor")
	}
	idx, tapped := m.hitTestPartyRows(false)
	if !tapped {
		idx = m.skillCharIndex
	}
	if tapped || isConfirmKeyPressed() {
		if idx != m.skillCharIndex {
			m.game.Audio.PlaySEByKey("cursor")
		}
		m.game.Audio.PlaySEByKey("decide")
		m.enterSkillCharacter(idx)
	}
}

func (m *MenuScene) enterSkillCharacter(idx int) {
	g := m.game
	m.skillCharIndex = idx
	g.LastSkillCharIndex = idx

	m.skillSubIndex = g.rememberedIndex(g.LastSkillSubIndex)
	if !g.IsSkillUnlocked(idx, m.skillSubIndex) {
		m.skillSubIndex, _ = g.SkillAtDisplayRow(idx, 0)
	}
	m.skillLevelCursor = g.rememberedIndex(g.LastSkillLevelCursor)
	if m.skillLevelCursor < 1 || m.skillLevelCursor > m.reachableSkillLevel(m.skillSubIndex) {
		m.skillLevelCursor = g.skillLevel(idx, m.skillSubIndex)
	}
	m.upgradeProgress = 0
	m.upgradeHoldArmed = false
	m.menuState = menuStateSkillSub
}

// moveSkillCursor は、カーソルをスキルskillIdxのレベルlvに置く。別のスキルに
// 移ったら、長押しはやり直しになる。
func (m *MenuScene) moveSkillCursor(skillIdx, lv int) {
	if skillIdx == m.skillSubIndex && lv == m.skillLevelCursor {
		return
	}
	if skillIdx != m.skillSubIndex {
		m.upgradeProgress = 0
		m.upgradeHoldArmed = false
		m.skillSubIndex = skillIdx
		m.game.LastSkillSubIndex = skillIdx
	}
	m.skillLevelCursor = lv
	m.game.LastSkillLevelCursor = lv
	m.game.Audio.PlaySEByKey("cursor")
}

// useSelectedSkill は、選んでいるスキルが回復で、使えるなら、使う相手を選び始める。
func (m *MenuScene) useSelectedSkill() {
	data := m.selectedSkillLevel()
	if !data.IsHeal || m.game.PlayerHP[m.skillCharIndex] <= 0 || m.game.PlayerMP[m.skillCharIndex] < data.MPCost {
		m.game.Audio.PlaySEByKey("error")
		return
	}
	m.game.Audio.PlaySEByKey("decide")
	m.targetIndex = menuHealTargetOptions(m.game, data)[0]
	m.menuState = menuStateHealTarget
}

// menuHealTargetOptions は、回復スキルの対象として選べる味方と「全体」(partySize)。
func menuHealTargetOptions(g *Game, data SkillLevelData) []int {
	return partyTargetOptions(data.Target, func(i int) bool { return g.PlayerHP[i] > 0 })
}

func (m *MenuScene) updateSkillSub() {
	if idx, ok := m.hitTestPartyRows(false); ok {
		if idx != m.skillCharIndex {
			m.game.Audio.PlaySEByKey("decide")
			m.enterSkillCharacter(idx)
		}
		return
	}
	if idx := m.skillCharIndex; moveListIndex(&idx, charSwitchStep(), partySize) {
		m.game.Audio.PlaySEByKey("cursor")
		m.enterSkillCharacter(idx)
		return
	}

	skillIdx, lv, tapped := m.hitTestSkills()
	switch curLv := m.game.skillLevel(m.skillCharIndex, skillIdx); {
	case !tapped:
	case lv == 0: // 名前
		tapped = false
		if skillIdx != m.skillSubIndex {
			m.moveSkillCursor(skillIdx, curLv)
			return
		}
	default:
		lv = min(lv, m.reachableSkillLevel(skillIdx))
		moved := skillIdx != m.skillSubIndex
		if moved {
			m.moveSkillCursor(skillIdx, lv)
		} else if lv != m.skillLevelCursor {
			m.upgradeProgress = 0
			m.skillLevelCursor = lv
			m.game.LastSkillLevelCursor = lv
		}
		if lv <= curLv {
			m.useSelectedSkill()
			return
		}
		if moved {
			return
		}
		m.upgradeHoldArmed = true
	}

	held := isConfirmKeyDown() || m.selectedSkillCellHeld()
	if !held {
		m.upgradeHoldArmed = true
		m.upgradeProgress = 0
	}
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.menuState = menuStateSkillCharSel
		return
	}
	if dir := menuStepY(); dir != 0 {
		next := nextUnlockedSkillIndex(m.game, m.skillCharIndex, m.skillSubIndex, dir)
		if next != m.skillSubIndex {
			m.moveSkillCursor(next, m.game.skillLevel(m.skillCharIndex, next))
		}
		return
	}
	reachable := m.reachableSkillLevel(m.skillSubIndex)
	m.moveSkillCursor(m.skillSubIndex, max(1, min(m.skillLevelCursor+menuStepX(), reachable)))
	if digit, ok := pressedDigitKey(); ok {
		m.moveSkillCursor(m.skillSubIndex, min(digit, reachable))
	}

	if m.skillLevelCursor <= m.game.skillLevel(m.skillCharIndex, m.skillSubIndex) {
		if isConfirmKeyPressed() {
			m.useSelectedSkill()
		}
		return
	}
	if !m.game.CanUpgradeSkill(m.skillCharIndex, m.skillSubIndex) {
		m.upgradeProgress = 0
		if isConfirmKeyPressed() || tapped {
			m.game.Audio.PlaySEByKey("error")
		}
		return
	}
	if !m.upgradeHoldArmed || !held {
		m.upgradeProgress = 0
		return
	}
	m.upgradeProgress += 1.0 / (1.5 * 60.0)
	if m.upgradeProgress >= 1 {
		m.upgradeSelectedSkill()
	}
}

// upgradeSelectedSkill は、選んでいるスキルを強化して、知らせの窓を開く。
func (m *MenuScene) upgradeSelectedSkill() {
	m.upgradeProgress = 0
	m.upgradeHoldArmed = false
	m.game.UpgradeSkill(m.skillCharIndex, m.skillSubIndex)
	m.game.Audio.PlaySEByKey("skill_level_up")
	m.triggerLevelUpShake()
	name := m.game.CharacterSkills(m.skillCharIndex)[m.skillSubIndex].Name
	m.upgradeMsg = skillUpgradeMessage(name, m.game.skillLevel(m.skillCharIndex, m.skillSubIndex))
	lockDialogInput(&m.inputLockTicks)
}

func skillUpgradeMessage(name string, lv int) string {
	return fmt.Sprintf("%sのレベル%dが解放されました", name, lv)
}

// upgradeMsgShown は、強化の知らせの窓が出ているか。上がったレベルの数字が窓に
// 隠れないよう、強化したときの揺れが収まってから出す。
func (m *MenuScene) upgradeMsgShown() bool {
	return m.upgradeMsg != "" && m.shake.timer <= 0
}

func (m *MenuScene) updateUpgradeMsg() {
	if m.upgradeMsgShown() && pollMessageDialog(m.game, &m.inputLockTicks) {
		m.upgradeMsg = ""
	}
}

func (m *MenuScene) updateHealTarget() {
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.menuState = menuStateSkillSub
		return
	}
	data := m.selectedSkillLevel()
	options := menuHealTargetOptions(m.game, data)
	if !slices.Contains(options, m.targetIndex) {
		m.targetIndex = options[0]
	}
	singles, all := splitAllTarget(options)
	if moveTargetCursor(&m.targetIndex, menuStepY(), menuPressX(), singles, all) {
		m.game.Audio.PlaySEByKey("cursor")
	}
	tappedIdx, tappedOk := m.hitTestPartyRows(all >= 0)
	if !tapArmSelectOrConfirm(tappedIdx, tappedOk, &m.targetIndex, &m.tapArmed, m.game.Audio) && !isConfirmKeyPressed() {
		return
	}

	caster := m.skillCharIndex
	if m.game.PlayerMP[caster] < data.MPCost {
		m.game.Audio.PlaySEByKey("error")
		m.menuState = menuStateSkillSub
		return
	}
	amount := data.healAmount(m.game.PlayerMagicAtk[caster], m.targetIndex == partySize)
	if m.game.menuHealGain(m.targetIndex, amount) == 0 {
		m.game.Audio.PlaySEByKey("error")
		return
	}
	m.game.PlayerMP[caster] -= data.MPCost
	m.game.healParty(m.targetIndex, amount)
	m.game.Audio.PlaySEByKey("menu_heal")
}
