package main

import "testing"

func newAutoTestBattle(t *testing.T, evType string) *BattleScene {
	t.Helper()
	g := &Game{}
	g.applyBalanceParty(balanceSetup{Level: 1, SkillLv: 1})
	name := EnemyDatabase[0].Name
	s := NewBattleScene(g, "", 0, 0, 0, evType, []string{name, name})
	s.introActive = false
	s.tutorialActive = false
	return s
}

// オートの間は、番が来た味方がコマンドを出さずに「たたかう」を出す。
// 前に狙った敵が倒れていれば、生きている敵を狙う。MPは使わない。
func TestAutoBattleAttacksWithoutMenu(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	s.game.BattleAuto = true
	s.enemies[0].HP = 0
	s.lastEnemyTarget[0] = 0
	mp := s.game.PlayerMP[0]

	s.openPlayerMenu(0)
	s.updatePlayerMenu(1.0 / 60)

	if s.activeAttacker != 0 || s.attackAnimType != animNormal {
		t.Fatalf("たたかうを出していない(activeAttacker=%d, anim=%v)", s.activeAttacker, s.attackAnimType)
	}
	if len(s.pendingPlayerHits) != 1 || s.pendingPlayerHits[0].slot != 1 {
		t.Errorf("生きている敵(2体目)を狙っていない: %+v", s.pendingPlayerHits)
	}
	if s.battlePhase != phaseATB {
		t.Errorf("たたかうの後の段階が%v", s.battlePhase)
	}
	if s.game.PlayerMP[0] != mp {
		t.Errorf("オートでMPが減った: %d → %d", mp, s.game.PlayerMP[0])
	}
}

// ボス戦ではオートは出ず、ONのままでもコマンドを選ぶ。
func TestAutoBattleNotInBossBattle(t *testing.T) {
	s := newAutoTestBattle(t, "boss_test")
	s.game.BattleAuto = true
	if s.autoBattleAvailable() {
		t.Fatal("ボス戦でオートが使える")
	}
	s.openPlayerMenu(0)
	s.updatePlayerMenu(1.0 / 60)
	if s.activeAttacker != -1 || s.battlePhase != phasePlayerMenu {
		t.Errorf("ボス戦で自動で動いた(activeAttacker=%d, phase=%v)", s.activeAttacker, s.battlePhase)
	}
}

// オートをONにすると、選びかけの窓を閉じ、連携の待機もやめる。
func TestStartAutoBattleLeavesSubMenus(t *testing.T) {
	for _, phase := range []int{phaseSkillMenu, phaseItemMenu, phaseTargetSelect, phaseHealSelect, phaseItemTarget} {
		s := newAutoTestBattle(t, "enemy")
		s.openPlayerMenu(0)
		s.enterWaitStance(1)
		s.enterWaitStance(2)
		s.battlePhase = phase
		s.pendingSkill = 2
		s.pendingSynergy = true

		s.game.BattleAuto = true
		s.startAutoBattle()

		if s.battlePhase != phasePlayerMenu {
			t.Errorf("段階%vからオートにしたら段階が%v", phase, s.battlePhase)
		}
		if s.countWaitStance() != 0 || len(s.waitOrder) != 0 || s.pendingSynergy || s.pendingSkill != 0 {
			t.Errorf("段階%vからオートにしても待機や選びかけが残る", phase)
		}
	}
}

// オートのボタンは画面の中で、コマンドの枠・スキルとアイテムの窓・味方の枠・
// 味方の「全体」の箱のどれにも重ならない。
func TestAutoBattleButtonPlacement(t *testing.T) {
	b := autoBattleButtonRect()
	overlaps := func(r tapRect) bool {
		return b.x < r.x+r.w && r.x < b.x+b.w && b.y < r.y+r.h && r.y < b.y+b.h
	}
	if b.x < 0 || b.y < 0 || b.x+b.w > gameWidth || b.y+b.h > gameHeight {
		t.Errorf("オートのボタン%vが画面から出る", b)
	}
	if overlaps(battleCommandGrid.panel()) {
		t.Errorf("オートのボタン%vがコマンドの枠%vに重なる", b, battleCommandGrid.panel())
	}
	if overlaps(battleSubWindowRect()) {
		t.Errorf("オートのボタン%vがスキル・アイテムの窓%vに重なる", b, battleSubWindowRect())
	}
	s := &BattleScene{}
	if overlaps(s.allTargetRowRect()) {
		t.Errorf("オートのボタン%vが味方の「全体」%vに重なる", b, s.allTargetRowRect())
	}
	for i := range partySize {
		frame := tapRect{x: partyBaseX + float64(i)*partyStepX, y: partyBaseY + float64(i)*partyStepY, w: spriteFrameW, h: spriteFrameH}
		if overlaps(frame) {
			t.Errorf("オートのボタン%vが%d人目の枠%vに重なる", b, i+1, frame)
		}
	}
}

// オートにしておけば、何も押さなくても雑魚戦が決着まで進む。
func TestAutoBattleRunsToTheEnd(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	s.game.BattleAuto = true
	for i := range s.game.PlayerHP {
		s.game.PlayerHP[i] = 99999
	}
	for i := range s.enemies {
		s.enemies[i].HP = 1
	}
	for frame := 0; frame < 60*120; frame++ {
		s.Update(1.0 / 60)
		if s.battlePhase == phaseBattleEnd {
			if !s.isWon {
				t.Fatal("負けた")
			}
			return
		}
		if s.battlePhase != phaseATB && s.battlePhase != phasePlayerMenu {
			t.Fatalf("オートなのに段階%vに入った", s.battlePhase)
		}
	}
	t.Fatal("2分たっても決着がつかない")
}

// オートのボタンの横の位置と幅は、すぐ下(いちばん右の列)のコマンドの箱と同じ。
func TestAutoBattleButtonMatchesCommandBox(t *testing.T) {
	g := battleCommandGrid
	below := battleRowBoxRect(g.cellAt(g.cols, g.cols-1, 0))
	b := autoBattleButtonRect()
	if b.x != below.x || b.w != below.w {
		t.Errorf("オートのボタン%vの横が、下の箱%vとそろっていない", b, below)
	}
	if b.y+b.h >= below.y {
		t.Errorf("オートのボタン%vが下の箱%vにかかる", b, below)
	}
}
