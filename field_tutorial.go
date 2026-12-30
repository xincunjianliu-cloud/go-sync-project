package main

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// スキル強化の案内のページ。出す順。
const (
	skillUpgradeTutorialPageIntro = iota
	skillUpgradeTutorialPageSelectSkill
	skillUpgradeTutorialPageSpendSP
	skillUpgradeTutorialPageLevelUpEffects
	skillUpgradeTutorialPageKnockbackExample
	skillUpgradeTutorialPageAttackStatExample
	skillUpgradeTutorialPageLevelSwitch
	skillUpgradeTutorialPageCount
)

func skillUpgradeTutorialBody(page int) string {
	return [skillUpgradeTutorialPageCount]string{
		skillUpgradeTutorialPageIntro:       "スキル強化ができるようになりました。",
		skillUpgradeTutorialPageSelectSkill: "メニューの「スキル」を選択しよう。",
		skillUpgradeTutorialPageSpendSP: "スキルはバトルで入手した「SP」を使って\n" +
			"強化することができます。",
		skillUpgradeTutorialPageLevelUpEffects: "スキルレベルが上がると技の威力が上昇するほか、\n" +
			"新たな効果が付与されることもあります。\n" +
			"またそのスキルに関連したステータスが上昇します。",
		skillUpgradeTutorialPageKnockbackExample: "例えば「" + skillUpgradeTutorialSkillName() + "」をレベル2に強化すると、\n" +
			"攻撃力アップに加えて敵をノックバックさせる\n" +
			"効果が付与されます。",
		skillUpgradeTutorialPageAttackStatExample: "また「" + skillUpgradeTutorialSkillName() + "」のような攻撃系スキルを強化すると、\n" +
			"それに伴ってキャラクターの攻撃ステータスも\n" +
			"上昇します。",
		skillUpgradeTutorialPageLevelSwitch: "強化したスキルは、選んでからレベルの上下の\n" +
			"▲▼を押すと、レベルを切り替えて使えます。",
	}[page]
}

// skillUpgradeTutorialCharIdx/SkillIdx pick a single real character+skill
// (the hero's first skill) as the tutorial's live example on every mockup page, so
// the name/levels/costs shown always come from this game's real data
// instead of invented placeholder text. It is always unlocked from level
// 1, so the tutorial always has something to show regardless of the
// player's actual progress.
const (
	skillUpgradeTutorialCharIdx  = 0
	skillUpgradeTutorialSkillIdx = 0
)

// skillUpgradeTutorialSkillName は説明文に出すスキル名。味方の技の表の名前を
// 変えれば、説明文もそのまま変わる。
func skillUpgradeTutorialSkillName() string {
	return characterSkillSets[skillUpgradeTutorialCharIdx][skillUpgradeTutorialSkillIdx].Name
}

// skillUpgradeTutorialMockLevel is the skill level briefly forced onto the
// example above while its mockup pages render, so the "next level" gauge,
// cost and level buttons it's meant to illustrate are actually visible even
// though the player has (realistically) never upgraded anything yet at the
// point this tutorial fires.
const skillUpgradeTutorialMockLevel = 2

// withMockSkillLevel briefly forces the tutorial's example skill to
// skillUpgradeTutorialMockLevel, runs draw, and restores the real level
// immediately after - the same save/override/restore trick the gauge
// tutorial uses (see battleTutorialGaugePageRewindUnlock in
// battle_tutorial.go) to show UI state the player hasn't actually reached
// yet, without ever letting the override leak into real save data.
func (s *FieldScene) withMockSkillLevel(draw func()) {
	origLv := s.game.PlayerSkillLv[skillUpgradeTutorialCharIdx][skillUpgradeTutorialSkillIdx]
	s.game.PlayerSkillLv[skillUpgradeTutorialCharIdx][skillUpgradeTutorialSkillIdx] = skillUpgradeTutorialMockLevel
	draw()
	s.game.PlayerSkillLv[skillUpgradeTutorialCharIdx][skillUpgradeTutorialSkillIdx] = origLv
}

// drawSkillUpgradeTutorialMockup draws this tutorial's backdrop: a mockup of
// whichever real screen the current page is explaining, built either by
// reusing the actual MenuScene/BattleScene draw methods on a throwaway
// instance (so the look can never drift from the real UI) or, for the
// command list, drawing it directly with the real layout constants.
func (s *FieldScene) drawSkillUpgradeTutorialMockup(scene *ebiten.Image, page int) {
	// The level-switch page explains something that only ever appears
	// mid-battle, so it gets an actual battle screen as its backdrop rather
	// than the menu's - see drawBattleLevelSwitchMockup.
	if page == skillUpgradeTutorialPageLevelSwitch {
		s.drawBattleLevelSwitchMockup(scene)
		return
	}

	scene.DrawImage(s.game.MenuBgImg, nil)
	drawMenuBgFrame(scene)

	switch page {
	case skillUpgradeTutorialPageIntro:
		// Nothing is selected yet on this page (menuIndex -1 matches no
		// row, so drawCommandList highlights none of them) - it's just
		// showing the menu that's about to be opened.
		(&MenuScene{game: s.game, menuIndex: -1}).drawCommandList(scene)

	case skillUpgradeTutorialPageSelectSkill:
		(&MenuScene{game: s.game, menuIndex: menuCmdSkill, menuState: menuStateMain}).drawCommandList(scene)

	case skillUpgradeTutorialPageSpendSP, skillUpgradeTutorialPageLevelUpEffects, skillUpgradeTutorialPageKnockbackExample, skillUpgradeTutorialPageAttackStatExample:
		s.withMockSkillLevel(func() {
			mockMenu := &MenuScene{
				game:           s.game,
				skillCharIndex: skillUpgradeTutorialCharIdx,
				skillSubIndex:  skillUpgradeTutorialSkillIdx,
			}
			mockMenu.drawSkillSubMenu(scene)
		})
	}
}

// skillUpgradeTutorialMockBattleScene lazily builds (and caches on
// FieldScene) the throwaway BattleScene the level-switch page mocks up.
// It's reused across frames/calls instead of built anew every Draw call.
func (s *FieldScene) skillUpgradeTutorialMockBattleScene() *BattleScene {
	if s.skillUpgradeTutorialMockBattle == nil {
		s.skillUpgradeTutorialMockBattle = &BattleScene{
			game:         s.game,
			waitingActor: skillUpgradeTutorialCharIdx,
			skillIndex:   skillUpgradeTutorialSkillIdx,
		}
	}
	return s.skillUpgradeTutorialMockBattle
}

// drawBattleLevelSwitchMockup renders the real battle background and party
// sprites (BattleScene.drawBackground/drawPartySprites on a throwaway
// instance) with the real battle skill submenu on top, so this page reads
// as "this is what you'll see in battle" instead of floating the same skill
// panel over the menu's own backdrop like the earlier pages.
func (s *FieldScene) drawBattleLevelSwitchMockup(scene *ebiten.Image) {
	mockBattle := s.skillUpgradeTutorialMockBattleScene()
	mockBattle.drawBackground(scene)
	mockBattle.drawPartySprites(scene)

	s.withMockSkillLevel(func() {
		mockBattle.skillLevelCursors[skillUpgradeTutorialCharIdx][skillUpgradeTutorialSkillIdx] = skillUpgradeTutorialMockLevel
		mockBattle.drawSkillSubMenu(scene)
	})
}

// skillUpgradeTutorialBox returns the highlight box for the given page, or
// nil on pages with nothing to highlight (the intro). Coordinates reuse the
// exact same layout constants as the real screens being mocked up
// (menu_draw.go / battle_submenu_touch.go) so the box always lands on the
// element it names regardless of later layout tweaks there.
func (s *FieldScene) skillUpgradeTutorialBox(page int) *tapRect {
	switch page {
	case skillUpgradeTutorialPageSelectSkill:
		cmdFace := s.game.FontFace(cmdListFontSize)
		label := "▶ " + menuCommands[menuCmdSkill].name
		rowW := text.Advance(label, cmdFace)
		rowH := textHeight(cmdFace)
		baseX := cmdListStartX
		baseY := cmdListStartY + float64(menuCmdSkill)*cmdListRowGapY
		const padX, padTop, padBottom = 14.0, 8.0, 10.0
		return &tapRect{baseX - padX, baseY - padTop, rowW + padX*2, rowH + padTop + padBottom}

	case skillUpgradeTutorialPageSpendSP:
		spFace := s.game.FontFace(skillSPHeaderFontSize)
		spText := fmt.Sprintf("所持SP: %d", s.game.PlayerSP[skillUpgradeTutorialCharIdx])
		spW := text.Advance(spText, spFace)
		spH := textHeight(spFace)
		const padX, padY = 14.0, 10.0
		return &tapRect{skillSPHeaderX - spW - padX, skillSPHeaderY - padY, spW + padX*2, spH + padY*2}

	case skillUpgradeTutorialPageKnockbackExample, skillUpgradeTutorialPageAttackStatExample:
		maxLv := len(s.game.CharacterSkills(skillUpgradeTutorialCharIdx)[skillUpgradeTutorialSkillIdx].Levels)
		firstX := skillLevelStartX
		lastX := skillLevelStartX + float64(maxLv-1)*skillLevelGapX
		lvFace := s.game.FontFace(skillLevelFontSize)
		lvH := textHeight(lvFace)
		centerY := skillRowStartY
		const padX, padTop, bottomReach = 40.0, 16.0, 40.0
		top := centerY - lvH/2 - padTop
		bottom := centerY + bottomReach
		left := firstX - skillLevelGapX/2 - padX
		right := lastX + skillLevelGapX/2 + padX
		return &tapRect{left, top, right - left, bottom - top}

	case skillUpgradeTutorialPageLevelSwitch:
		mock := s.skillUpgradeTutorialMockBattleScene()
		// Lvの▲・数字・▼を囲む。
		spin := mock.skillLevelSpinnerBox(0)
		// 列は画面の右端の近くにあるので、横の余白は少なめにする。
		const padX, padY = 8.0, 8.0
		return &tapRect{spin.x - padX, spin.y - padY, spin.w + padX*2, spin.h + padY*2}

	default:
		return nil
	}
}

func (s *FieldScene) drawSkillUpgradeTutorial(screen *ebiten.Image) {
	page := s.skillUpgradeTutorialPage
	hint := ""
	if (s.wallAnimTick/30)%2 == 0 {
		hint = "▼ 決定で次へ"
		if page >= skillUpgradeTutorialPageCount-1 {
			hint = "▼ 決定で閉じる"
		}
	}
	s.game.drawTutorialPage(screen, tutorialPage{
		title:     "スキル強化",
		body:      skillUpgradeTutorialBody(page),
		drawScene: func(scene *ebiten.Image) { s.drawSkillUpgradeTutorialMockup(scene, page) },
		box:       s.skillUpgradeTutorialBox(page),
		hint:      hint,
	})
}
