package main

import (
	"math"
	"testing"
)

func TestMenuShakeWhileHoldingAndOnLevelUp(t *testing.T) {
	m := &MenuScene{menuState: menuStateSkillSub}

	m.updateShake(1.0 / 60)
	if m.shake.x != 0 || m.shake.y != 0 {
		t.Fatalf("shaking with no hold: %v,%v", m.shake.x, m.shake.y)
	}

	m.upgradeProgress = 0.5
	for range 30 {
		m.updateShake(1.0 / 60)
		if math.Abs(m.shake.x) > menuHoldShakeMax || math.Abs(m.shake.y) > menuHoldShakeMax {
			t.Fatalf("hold shake too strong: %v,%v", m.shake.x, m.shake.y)
		}
	}

	m.upgradeProgress = 0
	m.triggerLevelUpShake()
	m.updateShake(1.0 / 60)
	if m.shake.timer <= 0 {
		t.Fatal("level-up shake did not start")
	}
	for range 60 {
		m.updateShake(1.0 / 60)
	}
	if m.shake.x != 0 || m.shake.y != 0 || m.shake.timer != 0 {
		t.Fatalf("level-up shake did not settle: %v,%v timer=%v", m.shake.x, m.shake.y, m.shake.timer)
	}
}
