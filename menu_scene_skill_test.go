package main

import (
	"slices"
	"testing"
)

func TestMenuHealTargetOptions(t *testing.T) {
	g := &Game{PlayerHP: [partySize]int{0, 100, 0, 50}}
	for _, c := range []struct {
		target SkillTarget
		want   []int
	}{
		{TargetSingle, []int{1, 3}},
		{TargetBoth, []int{1, 3, partySize}},
		{TargetAll, []int{partySize}},
	} {
		if got := menuHealTargetOptions(g, SkillLevelData{Target: c.target}); !slices.Equal(got, c.want) {
			t.Errorf("target %d: options = %v, want %v", c.target, got, c.want)
		}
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

	if got := nextUnlockedSkillIndex(g, 0, 0, -1); got != 0 {
		t.Errorf("skill navigation from top = %d, want 0", got)
	}
	if got := nextUnlockedSkillIndex(g, 0, len(skills)-1, 1); got != len(skills)-1 {
		t.Errorf("skill navigation from bottom = %d, want %d", got, len(skills)-1)
	}

	g.PlayerLv[0] = 3
	if got := nextUnlockedSkillIndex(g, 0, 0, 1); got != 2 {
		t.Errorf("skill navigation should skip locked row 1: got %d, want 2", got)
	}
}

func TestMenuHealGainCountsOnlyMissingHP(t *testing.T) {
	g := &Game{}
	for i := range partySize {
		g.PlayerHP[i] = 100
		g.PlayerMaxHP[i] = 100
	}
	check := func(name string, target, amount, want int) {
		t.Helper()
		if got := g.menuHealGain(target, amount); got != want {
			t.Errorf("%s: menuHealGain(%d, %d) = %d, want %d", name, target, amount, got, want)
		}
	}

	check("full-HP target", 0, 50, 0)
	check("full-HP party", partySize, 50, 0)
	g.PlayerHP[1], g.PlayerHP[2] = 80, 10
	check("injured target", 1, 50, 20)
	check("injured party", partySize, 50, 70)
	g.PlayerHP[1] = 0
	check("dead target", 1, 50, 0)
	check("party with a dead member", partySize, 50, 50)
}
