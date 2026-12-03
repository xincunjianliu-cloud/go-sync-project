package main

import "testing"

func TestInitialMenuHealTarget(t *testing.T) {
	g := &Game{}
	for i := range partySize {
		g.PlayerHP[i] = 100
		g.PlayerMaxHP[i] = 100
	}

	if got := initialMenuHealTarget(g, SkillLevelData{Target: TargetAll}); got != partySize {
		t.Errorf("TargetAll initial target = %d, want %d", got, partySize)
	}
	if got := initialMenuHealTarget(g, SkillLevelData{Target: TargetBoth}); got != 0 {
		t.Errorf("TargetBoth initial target = %d, want 0", got)
	}
	g.PlayerHP[1] = 50
	g.PlayerHP[2] = 50
	g.PlayerHP[0] = 50
	if got := initialMenuHealTarget(g, SkillLevelData{Target: TargetSingle}); got != 0 {
		t.Errorf("TargetSingle initial target = %d, want 0", got)
	}
	g.PlayerHP[0] = 0
	if got := initialMenuHealTarget(g, SkillLevelData{Target: TargetSingle, ReviveHPPercent: 20}); got != 0 {
		t.Errorf("revive initial target = %d, want 0", got)
	}
}

func TestUnlockedSkillNavigationStopsAtEnds(t *testing.T) {
	g := &Game{}
	for i := range partySize {
		g.PlayerLv[i] = maxPlayerLevel
	}
	skills := g.CharacterSkills(0)
	if len(skills) < 2 {
		t.Fatal("expected multiple skills for the first character")
	}

	if got := nextUnlockedSkillIndex(g, 0, 0, -1, len(skills)); got != 0 {
		t.Errorf("skill navigation from top = %d, want 0", got)
	}
	if got := nextUnlockedSkillIndex(g, 0, len(skills)-1, 1, len(skills)); got != len(skills)-1 {
		t.Errorf("skill navigation from bottom = %d, want %d", got, len(skills)-1)
	}

	if got := nextUnlockedSkillIndex(g, 0, 0, 0, len(skills)); got != 0 {
		t.Errorf("skill navigation with no direction = %d, want 0", got)
	}

	g.PlayerLv[0] = 3
	if got := nextUnlockedSkillIndex(g, 0, 0, 1, len(skills)); got != 2 {
		t.Errorf("skill navigation should skip locked row 1: got %d, want 2", got)
	}
}

func TestMenuHealCanApplyOnlyWhenHPIsMissing(t *testing.T) {
	g := &Game{}
	for i := range partySize {
		g.PlayerHP[i] = 100
		g.PlayerMaxHP[i] = 100
	}

	if g.menuHealCanApply(0, 50) {
		t.Fatal("full-HP target: menuHealCanApply() = true, want false")
	}
	if g.menuHealCanApply(partySize, 50) {
		t.Fatal("full-HP party: menuHealCanApply() = true, want false")
	}

	g.PlayerHP[1] = 80
	if !g.menuHealCanApply(1, 50) {
		t.Fatal("injured target: menuHealCanApply() = false, want true")
	}
	if !g.menuHealCanApply(partySize, 50) {
		t.Fatal("injured party member: all-target menuHealCanApply() = false, want true")
	}

	g.PlayerHP[1] = 0
	if g.menuHealCanApply(1, 50) {
		t.Fatal("dead target: menuHealCanApply() = true, want false")
	}
	if g.menuHealCanApply(partySize, 0) {
		t.Fatal("zero heal amount: menuHealCanApply() = true, want false")
	}
}
