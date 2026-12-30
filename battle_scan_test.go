package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// みやぶるの情報は、使った側のアニメーションが終わるまで出ないこと。
func TestScanRevealsAfterSkillAnimation(t *testing.T) {
	g := &Game{}
	for i := range partySize {
		g.PlayerHP[i] = 100
		g.PlayerMaxHP[i] = 100
	}
	s := &BattleScene{
		game:              g,
		enemies:           []EnemyUnit{{HP: 10, MaxHP: 10}, {HP: 10, MaxHP: 10}},
		attackAnimType:    animSkill,
		pendingPlayerHits: []pendingPlayerHit{{slot: 0, scan: true}},
	}
	s.actionFrames[0] = 4

	const dt = 1.0 / 60
	for s.activeAttacker == 0 || s.hitStopTimer > 0 {
		if s.enemies[0].Scanned {
			t.Fatal("enemy info shown before the animation finished")
		}
		s.Update(dt)
	}
	if !s.enemies[0].Scanned {
		t.Fatal("enemy info not shown after the animation finished")
	}
	if s.enemies[0].ScanShowTimer <= 0 {
		t.Fatal("enemy info has no display time after the scan")
	}
	if s.enemies[1].Scanned {
		t.Fatal("untargeted enemy was scanned")
	}
}

// HPと弱点は、使った直後と、相手選びで狙っているあいだだけ出ること。
func TestScanInfoShownOnlyWhenNeeded(t *testing.T) {
	img := ebiten.NewImage(20, 30)
	s := &BattleScene{game: &Game{}, enemies: []EnemyUnit{
		{HP: 10, MaxHP: 10, Image: img, Scanned: true, ScanShowTimer: enemyScanShowTime},
		{HP: 10, MaxHP: 10, Image: img},
	}}
	check := func(when string, want0, want1 bool) {
		t.Helper()
		for i, want := range []bool{want0, want1} {
			if got := s.enemyScanAlpha(i) > 0; got != want {
				t.Errorf("%s: 敵%dの表示 = %v、want %v", when, i+1, got, want)
			}
		}
	}
	check("使った直後", true, false)
	s.enemies[0].ScanShowTimer = 0
	check("時間がたった後", false, false)
	s.battlePhase = phaseTargetSelect
	s.targetIndex = 0
	check("調べた敵を狙っている", true, false)
	s.targetIndex = 1
	check("調べていない敵を狙っている", false, false)
	// 全体技(男のみやぶる Lv2)を選んでいるとき。
	const scanSkill = 5
	s.pendingSkill = scanSkill + 1
	s.lastSkillLevel[0][scanSkill] = 2
	if !s.currentAttackIsAllTarget() {
		t.Fatal("みやぶる Lv2が全体技ではない")
	}
	s.targetIndex = maxEnemies
	check("全体を狙っている", true, false)
	s.enemies[0].HP = 0
	check("倒した後", false, false)
}
