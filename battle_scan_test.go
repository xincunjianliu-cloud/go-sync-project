package main

import "testing"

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
	if s.enemies[1].Scanned {
		t.Fatal("untargeted enemy was scanned")
	}
}
