package main

import (
	"os"
	"strings"
	"testing"

	"my-rpg/internal/statsheet"
)

// The seed CSVs (same layout as the published sheets) parse, 技 column
// included, and the generated code carries the skill IDs.
func TestSeedSkillsColumn(t *testing.T) {
	ids, err := loadSkillNames("../../" + skillTablePath)
	if err != nil {
		t.Fatal(err)
	}
	cfg := statsheet.Config{
		PlayerStatsURL: "seed/player_stats.csv",
		PlayerExpURL:   "seed/player_exp.csv",
		EnemiesURL:     "seed/enemies.csv",
		BossesURL:      "seed/bosses.csv",
	}
	data, err := statsheet.Load(cfg, os.ReadFile, func(name string) (string, bool) { id, ok := ids[name]; return id, ok })
	if err != nil {
		t.Fatal(err)
	}
	if got := data.Enemies[0].Skills; len(got) != 1 || got[0] != "tackle" {
		t.Errorf("%s skills = %v, want [tackle]", data.Enemies[0].Name, got)
	}
	if got := data.Bosses[0].Skills; len(got) != 2 {
		t.Errorf("%s skills = %v, want 2 skills", data.Bosses[0].Name, got)
	}
	src, err := generate(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `SkillIDs: []string{"flame_burst", "crushing_blow"}`) {
		t.Error("generated code is missing boss_1's SkillIDs")
	}
}
