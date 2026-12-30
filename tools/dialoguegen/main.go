// Command dialoguegen regenerates every dialogue asset file under
// assets/dialogues/ from spreadsheet data, mirroring how tools/genstats
// regenerates stats_generated.go. What the sheet's columns mean is in
// internal/storysheet.
//
// Preferred setup: one Google Sheets file, one tab per output file. Share
// the file so "anyone with the link" can view it, then in config.json set
// spreadsheetId to the file's id (the long id in its URL, .../d/<id>/edit)
// and list each tab as a source with a name and that tab's gid (open the
// tab in the browser and copy the number after "gid=" in the address
// bar — the first tab is usually gid=0) — a blank url derives the CSV
// URL from spreadsheetId + gid:
//
//	{
//	  "spreadsheetId": "1AbC...xyz",
//	  "sources": [
//	    { "name": "chapter1", "gid": "123456" },
//	    { "name": "boss_1", "gid": "789012", "kind": "boss" }
//	  ]
//	}
//
// A source's url can also be an explicit local file path or full http(s)
// URL (e.g. a tab published to the web the old way) — useful for local
// test fixtures, or when a source isn't a tab of the same spreadsheet.
// Then run:
//
//	go run ./tools/dialoguegen
//
// A "story" tab becomes assets/dialogues/story/<name>.json. A "boss" tab
// becomes assets/dialogues/<name>.json, and its name must be boss_<number>,
// one per name in game.go's BossNames.
//
// The generated files are derived data: edit the CSV/spreadsheet and
// rerun this tool instead of hand-editing the JSON.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"my-rpg/internal/sheetfile"
	"my-rpg/internal/storysheet"
)

const (
	configPath     = "tools/dialoguegen/config.json"
	storyOutputDir = "assets/dialogues/story"
	bossOutputDir  = "assets/dialogues"
	enemyStatsPath = "stats_generated.go"
	gameNamesPath  = "game.go"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "dialoguegen:", err)
		os.Exit(1)
	}
}

func run() error {
	sources, err := loadConfig(configPath)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	enemies, err := loadEnemyNames(enemyStatsPath)
	if err != nil {
		return fmt.Errorf("enemy names: %w", err)
	}
	speakers, err := loadSpeakerKeys(gameNamesPath)
	if err != nil {
		return fmt.Errorf("character names: %w", err)
	}
	bossTabs := bossTabNames(speakers)
	for _, src := range sources {
		if src.IsBoss() && !slices.Contains(bossTabs, src.Name) {
			return fmt.Errorf(`%s: a "boss" source must be named %s`, src.Name, strings.Join(bossTabs, ", "))
		}
	}

	tabs, err := storysheet.Load(sources, sheetfile.Read, storysheet.Names{Speakers: speakers, Enemies: enemies})
	if err != nil {
		return err
	}
	var indexNames []string
	for _, tab := range tabs {
		if tab.IsBoss() {
			err = writeJSON(filepath.Join(bossOutputDir, tab.Name+".json"), tab.Boss)
		} else {
			err = writeJSON(filepath.Join(storyOutputDir, tab.Name+".json"), tab.Story)
			indexNames = append(indexNames, tab.Name+".json")
		}
		if err != nil {
			return err
		}
		if len(tab.NPCs) > 0 {
			slices.Sort(tab.NPCs)
			fmt.Printf("  %s: 仲間・ボス以外の名前(立ち絵なし): %s\n", tab.Name, strings.Join(tab.NPCs, ", "))
		}
		for _, row := range tab.NoID {
			fmt.Printf("  %s: %d行目は、上に id が無いので入りません\n", tab.Name, row)
		}
	}
	return writeJSON(filepath.Join(storyOutputDir, "_index.json"), indexNames)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("%s: marshal: %w", path, err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", path)
	return nil
}

func loadConfig(path string) ([]storysheet.Source, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return storysheet.ParseConfig(data)
}

// enemyNamePattern matches normal enemies only: bosses are written as
// Name: BossNames[N], and an enemy's skills have no Lv.
var enemyNamePattern = regexp.MustCompile(`\{Name: "([^"]+)", Lv:`)

// loadEnemyNames reads the enemy names out of the file tools/genstats writes.
func loadEnemyNames(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, m := range enemyNamePattern.FindAllSubmatch(data, -1) {
		names[string(m[1])] = true
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no enemy names found in %s", path)
	}
	return names, nil
}

var nameArrayPattern = regexp.MustCompile(`var (PlayerNames|BossNames) = \[[^\]]*\]string\{([^}]*)\}`)
var quotedPattern = regexp.MustCompile(`"([^"]*)"`)

// loadSpeakerKeys reads PlayerNames and BossNames out of game.go, so the
// sheet can name the speaker the way the game shows it.
func loadSpeakerKeys(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	keys := map[string]string{}
	found := map[string]bool{}
	for _, m := range nameArrayPattern.FindAllSubmatch(data, -1) {
		prefix := "player"
		if string(m[1]) == "BossNames" {
			prefix = "boss"
		}
		found[string(m[1])] = true
		for i, q := range quotedPattern.FindAllSubmatch(m[2], -1) {
			keys[string(q[1])] = fmt.Sprintf("%s%d", prefix, i+1)
		}
	}
	if !found["PlayerNames"] || !found["BossNames"] {
		return nil, fmt.Errorf("PlayerNames/BossNames not found in %s", path)
	}
	return keys, nil
}

// bossTabNames lists the names a "boss" tab may have, one per boss in game.go.
func bossTabNames(speakers map[string]string) []string {
	var tabs []string
	for _, key := range speakers {
		if n, ok := strings.CutPrefix(key, "boss"); ok {
			tabs = append(tabs, "boss_"+n)
		}
	}
	slices.Sort(tabs)
	return tabs
}
