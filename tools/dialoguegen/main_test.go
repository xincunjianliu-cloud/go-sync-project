package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"my-rpg/internal/storysheet"
)

// ボスのタブは、game.go のボスの人数だけ。1回の敵の数はゲームの上限と同じ。
func TestLimitsMatchGame(t *testing.T) {
	speakers, err := loadSpeakerKeys(filepath.Join("..", "..", gameNamesPath))
	if err != nil {
		t.Fatal(err)
	}
	sources, err := loadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	var tabs []string
	for _, src := range sources {
		if src.IsBoss() {
			tabs = append(tabs, src.Name)
		}
	}
	if got := bossTabNames(speakers); fmt.Sprint(got) != fmt.Sprint(tabs) {
		t.Errorf("ボスのタブ %q が、game.go のボス %q と合わない", tabs, got)
	}

	src, err := os.ReadFile(filepath.Join("..", "..", "battle_types.go"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*maxEnemies\s*= (\d+)`).FindSubmatch(src)
	if m == nil || string(m[1]) != fmt.Sprint(storysheet.MaxBattleEnemies) {
		t.Errorf("battle_types.go の maxEnemies(%q)と、MaxBattleEnemies(%d)がちがう", m, storysheet.MaxBattleEnemies)
	}
}

// battle列に書ける敵は、ザコだけ(ボスと、敵の技の名前は入らない)。
func TestLoadEnemyNames(t *testing.T) {
	names, err := loadEnemyNames(filepath.Join("..", "..", enemyStatsPath))
	if err != nil {
		t.Fatal(err)
	}
	if !names["スライム1"] || names["たいあたり"] || names["花子さん"] || names["boss_1"] {
		t.Errorf("敵の名前 = %v", names)
	}
}

// sheet_setup.gs offers these words in the sheet's dropdowns; every one of
// them must be something internal/storysheet understands.
func TestSheetSetupScriptMatchesGame(t *testing.T) {
	src, err := os.ReadFile("sheet_setup.gs")
	if err != nil {
		t.Fatal(err)
	}
	lists := map[string][]string{}
	for _, m := range regexp.MustCompile(`(?m)^const (\w+) = \[([^\]]*)\];`).FindAllStringSubmatch(string(src), -1) {
		for _, q := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(m[2], -1) {
			lists[m[1]] = append(lists[m[1]], q[1])
		}
	}
	keys, err := loadSpeakerKeys(filepath.Join("..", "..", gameNamesPath))
	if err != nil {
		t.Fatal(err)
	}
	for prefix, name := range map[string]string{"player": "PLAYERS", "boss": "BOSSES"} {
		if len(lists[name]) != 4 {
			t.Errorf("%s: want 4 names, got %q", name, lists[name])
		}
		for i, n := range lists[name] {
			if want := fmt.Sprintf("%s%d", prefix, i+1); keys[n] != want {
				t.Errorf("%s[%d] = %q is %q in game.go, want %s (keep it in the same order as game.go)", name, i, n, keys[n], want)
			}
		}
	}
	for list, want := range map[string][]string{
		"OTHER_SPEAKERS": {storysheet.NarrationWord},
		"EXPRESSIONS":    storysheet.ExpressionWords,
		"SIDES":          storysheet.SideWords,
		"STORY_PHASES":   storysheet.StoryPhases,
		"BOSS_PHASES":    storysheet.BossPhases,
	} {
		if !slices.Equal(lists[list], want) {
			t.Errorf("%s = %q, want %q", list, lists[list], want)
		}
	}
	note := regexp.MustCompile(`\(.*\)$`)
	for list, check := range map[string]struct{ keep, dir, ext string }{
		"BGMS":        {"stop", "assets/bgm", ".mp3"},
		"BACKGROUNDS": {"map", "assets/images/backgrounds", ".png"},
	} {
		if len(lists[list]) == 0 {
			t.Errorf("%s is empty", list)
		}
		for _, label := range lists[list] {
			key := note.ReplaceAllString(label, "")
			if key == check.keep {
				continue
			}
			if _, err := os.Stat(filepath.Join("..", "..", check.dir, key+check.ext)); err != nil {
				t.Errorf("%s: %q: %v", list, label, err)
			}
		}
	}
}

// There is no JavaScript engine in the tests, so at least catch the slip that
// broke the script once: the same const declared twice in one function
// (Apps Script then refuses to save the project).
func TestSheetSetupScriptHasNoDuplicateConsts(t *testing.T) {
	src, err := os.ReadFile("sheet_setup.gs")
	if err != nil {
		t.Fatal(err)
	}
	decl := regexp.MustCompile(`^\s*(?:const|let) (\w+)\b`)
	scope, seen := "top", map[string]int{}
	for i, line := range strings.Split(string(src), "\n") {
		if strings.HasPrefix(line, "function ") {
			scope = line
		}
		if m := decl.FindStringSubmatch(line); m != nil && !strings.HasPrefix(strings.TrimSpace(line), "for") {
			key := scope + "|" + strings.Repeat(" ", len(line)-len(strings.TrimLeft(line, " "))) + m[1]
			if prev, dup := seen[key]; dup {
				t.Errorf("line %d: %q is already declared on line %d", i+1, m[1], prev)
			}
			seen[key] = i + 1
		}
	}
}
