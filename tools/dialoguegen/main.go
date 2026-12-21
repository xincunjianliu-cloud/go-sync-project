// Command dialoguegen regenerates every dialogue asset file under
// assets/dialogues/ from spreadsheet data, mirroring how tools/genstats
// regenerates stats_generated.go.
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
// There are two kinds of tab, set per source via "kind":
//
//   - "story" (default): becomes assets/dialogues/story/<name>.json, and
//     can hold any number of dialogue ids. Columns:
//     id          The dialogue id (event_story_<id> in Tiled). A blank cell
//     continues the id of the row above. "下書き" leaves that row and
//     the blank-id rows under it out, up to the next id.
//     phase       "first"/"1回目" or "repeat"/"2回目以降". A blank cell
//     continues the phase of the row above when the id is the same,
//     otherwise it is "first".
//   - "boss": becomes assets/dialogues/<name>.json directly, and the tab
//     name must be boss_1..boss_4 (one tab = one boss's whole file, no id
//     column). Columns:
//     phase       "battle"/"戦闘前" or "clear"/"撃破後". A blank cell
//     continues the row above (the first line must have one).
//     "下書き" leaves rows out up to the next phase, like a story id.
//
// Both kinds share these columns (by header name, so reordering columns
// in the sheet is fine). The words the sheet's dropdowns offer
// (sheet_setup.gs) are accepted alongside the older codes:
//
//	speaker     blank or "ナレーション" = narration. A party member's or
//	            boss's name (game.go PlayerNames/BossNames) or
//	            "player1"/"boss1"; anything else is a literal NPC name.
//	expression  通常/笑顔/怒り/驚き or 0..3 (blank = 通常).
//	text        the line. "/" or a newline in the cell breaks the line.
//	bgm         A BGM key switches to that BGM from that line on, "stop" goes
//	            silent, and a blank cell keeps whatever is playing. The map
//	            BGM returns when the conversation ends. A "(…)" note after
//	            the key, as in "talk_sad(悲しい)", is ignored.
//	side        optional, 左/右/真ん中 or 0/1/2; pins that speaker to a side for this
//	            group (see MessageSystem.SpeakerSides).
//	background  An assets/images/backgrounds/<key>.png key drawn full-screen
//	            instead of the map from that line on, "map" goes back to the
//	            map, and a blank cell keeps the current one (the map at first).
//	            A "(…)" note after the key is ignored, as for bgm.
//	title       A chapter title call ("第二章/水底の都": small upper line /
//	            big lower line, or just one line) shown on a dark screen for
//	            a few seconds before this row's line. The row's bgm and
//	            background change under the dark; text may be blank.
//	wait        A pause in seconds ("1.5" or "1.5秒", up to 10) before this
//	            row's line: the message window goes away and nothing happens
//	            for that long. It comes after the row's bgm/background change,
//	            so "stop" + wait is a silence. text may be blank.
//
// Story tabs also have:
//
//	battle      Enemy names ("スライム1" or "スライム1,スライム2"). After this
//	            line a battle that can't be fled starts; once it is won the
//	            conversation goes on from the next row.
//
// The generated files are derived data: edit the CSV/spreadsheet and
// rerun this tool instead of hand-editing the JSON.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const (
	configPath     = "tools/dialoguegen/config.json"
	storyOutputDir = "assets/dialogues/story"
	bossOutputDir  = "assets/dialogues"
	enemyStatsPath = "stats_generated.go"
	gameNamesPath  = "game.go"
)

var validBossTabNames = map[string]bool{"boss_1": true, "boss_2": true, "boss_3": true, "boss_4": true}

// The following mirror the JSON shapes event_data.go unmarshals at
// runtime (dialogueCommandJSON / bossDialogueJSON / storyDialogueFileJSON /
// bossDialogueFileJSON). Keep the field names/tags in sync with that file.
type dialogueCommandJSON struct {
	Speaker    string `json:"speaker"`
	Text       string `json:"text"`
	Expression int    `json:"expression,omitempty"`
}

type bossDialogueJSON struct {
	Commands     []dialogueCommandJSON `json:"commands"`
	SpeakerSlots map[string]int        `json:"speakerSlots,omitempty"`
	Background   string                `json:"background,omitempty"`
}

type storyDialogueFileJSON struct {
	First  *bossDialogueJSON `json:"first,omitempty"`
	Repeat *bossDialogueJSON `json:"repeat,omitempty"`
}

type bossDialogueFileJSON struct {
	Battle *bossDialogueJSON `json:"battle,omitempty"`
	Clear  *bossDialogueJSON `json:"clear,omitempty"`
}

type source struct {
	Name string `json:"name"`
	// URL is a local file path or full http(s) URL. Leave it blank to
	// derive it from config.SpreadsheetID + this GID — the normal case
	// for a real spreadsheet tab.
	URL string `json:"url,omitempty"`
	// GID is the tab's numeric sheet id, visible in the URL when that
	// tab is open in the browser (the number after "gid=", e.g. the
	// first tab is usually gid=0). Used to derive URL when URL is blank.
	//
	// This uses Sheets' plain CSV export (.../export?format=csv&gid=...)
	// rather than the gviz "fetch by tab name" endpoint: the gviz one
	// was observed serving a stale cached copy of a tab for several
	// minutes after an edit (reads back an older version of the sheet),
	// which is silently wrong instead of just an error, so it's not
	// used even though it's more convenient (no gid to look up).
	GID string `json:"gid,omitempty"`
	// Kind is "story" (default) or "boss". See the package doc comment.
	Kind string `json:"kind,omitempty"`
}

type config struct {
	// SpreadsheetID: the Google Sheets file to pull tabs from when a
	// source's URL is left blank (see source.URL / source.GID).
	SpreadsheetID string   `json:"spreadsheetId,omitempty"`
	Sources       []source `json:"sources"`
}

// sheetCSVURL builds the URL that exports one tab (by numeric gid) of a
// Google Sheets file as CSV. The file just needs to be shared as "anyone
// with the link" can view.
func sheetCSVURL(spreadsheetID, gid string) string {
	return fmt.Sprintf(
		"https://docs.google.com/spreadsheets/d/%s/export?format=csv&gid=%s",
		spreadsheetID, url.QueryEscape(gid),
	)
}

// allSources fills in a URL (derived from SpreadsheetID + GID) for any
// source that left URL blank.
func (c config) allSources() ([]source, error) {
	out := make([]source, len(c.Sources))
	copy(out, c.Sources)
	for i := range out {
		if out[i].URL != "" {
			continue
		}
		if out[i].GID == "" {
			return nil, fmt.Errorf(`source %q has no url and no gid (open that tab in the browser and copy the number after "gid=" in the address bar)`, out[i].Name)
		}
		if c.SpreadsheetID == "" {
			return nil, fmt.Errorf("source %q has no url and spreadsheetId is not set", out[i].Name)
		}
		out[i].URL = sheetCSVURL(c.SpreadsheetID, out[i].GID)
	}
	return out, nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "dialoguegen:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	sources, err := cfg.allSources()
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		return fmt.Errorf("no sources configured (set sources in %s)", configPath)
	}

	seenNames := map[string]bool{}
	for _, src := range sources {
		if seenNames[src.Name] {
			return fmt.Errorf("source name %q is listed more than once", src.Name)
		}
		seenNames[src.Name] = true
	}

	knownEnemies, err = loadEnemyNames(enemyStatsPath)
	if err != nil {
		return fmt.Errorf("enemy names: %w", err)
	}
	speakerKeys, err = loadSpeakerKeys(gameNamesPath)
	if err != nil {
		return fmt.Errorf("character names: %w", err)
	}

	seenIDs := map[string]string{} // id -> which source defined it first
	var indexNames []string

	for _, src := range sources {
		rows, err := fetchCSV(src.URL)
		if err != nil {
			return fmt.Errorf("%s: %w", src.Name, err)
		}

		if src.Kind == "boss" {
			if !validBossTabNames[src.Name] {
				return fmt.Errorf(`%s: a "boss" source must be named boss_1, boss_2, boss_3, or boss_4`, src.Name)
			}
			fileJSON, err := buildBossFileJSON(rows)
			if err != nil {
				return fmt.Errorf("%s: %w", src.Name, err)
			}
			data, err := json.MarshalIndent(fileJSON, "", "  ")
			if err != nil {
				return fmt.Errorf("%s: marshal: %w", src.Name, err)
			}
			outPath := filepath.Join(bossOutputDir, src.Name+".json")
			if err := os.WriteFile(outPath, append(data, '\n'), 0o644); err != nil {
				return fmt.Errorf("write %s: %w", outPath, err)
			}
			fmt.Printf("wrote %s\n", outPath)
			printNPCNames(src.Name)
			continue
		}

		fileJSON, err := buildFileJSON(rows)
		if err != nil {
			return fmt.Errorf("%s: %w", src.Name, err)
		}

		for id := range fileJSON {
			if prev, dup := seenIDs[id]; dup {
				return fmt.Errorf("id %q is defined in both %q and %q", id, prev, src.Name)
			}
			seenIDs[id] = src.Name
		}

		data, err := json.MarshalIndent(fileJSON, "", "  ")
		if err != nil {
			return fmt.Errorf("%s: marshal: %w", src.Name, err)
		}

		outPath := filepath.Join(storyOutputDir, src.Name+".json")
		if err := os.WriteFile(outPath, append(data, '\n'), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", outPath, err)
		}
		indexNames = append(indexNames, src.Name+".json")
		fmt.Printf("wrote %s (%d ids)\n", outPath, len(fileJSON))
		printNPCNames(src.Name)
	}

	indexData, err := json.MarshalIndent(indexNames, "", "  ")
	if err != nil {
		return err
	}
	indexPath := filepath.Join(storyOutputDir, "_index.json")
	if err := os.WriteFile(indexPath, append(indexData, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", indexPath, err)
	}
	fmt.Printf("wrote %s (%d files)\n", indexPath, len(indexNames))
	return nil
}

func loadConfig(path string) (config, error) {
	var cfg config
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// fetchCSV loads rows (including the header row) from a local path or an
// http(s) URL, stripping a leading UTF-8 BOM if present (Excel's "CSV
// UTF-8" export adds one, which would otherwise corrupt the "id" header).
func fetchCSV(source string) ([][]string, error) {
	var data []byte
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		resp, err := http.Get(source)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: status %s", source, resp.Status)
		}
		data, err = io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		data, err = os.ReadFile(source)
		if err != nil {
			return nil, err
		}
	}

	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1 // spreadsheets often trim trailing empty cells unevenly
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s: empty", source)
	}
	return rows, nil
}

func columnIndex(header []string, name string) int {
	for i, h := range header {
		if strings.EqualFold(strings.TrimSpace(h), name) {
			return i
		}
	}
	return -1
}

func cell(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

type dialogueGroup struct {
	started  bool // a row has been added
	commands []dialogueCommandJSON
	// sides is each speaker's side from the start (chosen on their first
	// line); current is where they stand now, and spoken who has had a line.
	sides      map[string]int
	current    map[string]int
	spoken     map[string]bool
	background string
}

// lineBreakMark is the "/" (half or full width) typed in a text cell where the
// line should break, since phone keyboards can't put a newline in a cell.
// Spaces and real newlines around it are swallowed.
var lineBreakMark = regexp.MustCompile(`[\s　]*[/／][\s　]*`)

// appendRow adds one row's line, preceded by the BGM and background changes
// its cells ask for (blank = no change). The first row's background is the
// group's own background, so it is already up when the conversation opens.
func (g *dialogueGroup) appendRow(title, bgm, background, wait string, cmd dialogueCommandJSON) error {
	var waitCommand string
	if wait != "" {
		var err error
		if waitCommand, err = parseWait(wait); err != nil {
			return err
		}
	}
	if title != "" {
		command, err := parseTitle(title)
		if err != nil {
			return err
		}
		// 先にタイトルを出し、曲・背景はタイトルの暗転の後で切り替える。
		g.appendSystem(command)
		g.started = true
	}
	if cmd.Speaker != systemSpeaker {
		cmd.Text = strings.TrimSpace(lineBreakMark.ReplaceAllString(cmd.Text, "\n"))
	}
	bgm, background = stripNote(bgm), stripNote(background)
	switch {
	case bgm == "":
	case strings.EqualFold(bgm, "stop"):
		g.appendSystem("STOP_BGM")
	default:
		g.appendSystem("PLAY_BGM_" + bgm)
	}
	if background != "" {
		key := background
		if strings.EqualFold(key, "map") {
			key = ""
		}
		if g.started {
			g.appendSystem("SET_BACKGROUND_" + key)
		} else {
			g.background = key
		}
	}
	if waitCommand != "" {
		// 曲・背景を切り替えてから間を置く(stop と同じ行なら無音の間になる)。
		g.appendSystem(waitCommand)
	}
	g.started = true
	g.commands = append(g.commands, cmd)
	return nil
}

// maxWaitSeconds is the longest pause a wait cell may ask for.
const maxWaitSeconds = 10

// waitPrefix mirrors the game's cmdWaitPrefix: "WAIT_<seconds>" pauses the
// conversation with the message window hidden.
const waitPrefix = "WAIT_"

// parseWait turns a wait cell ("1.5" or "1.5秒") into the WAIT_ command.
func parseWait(cellText string) (string, error) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(cellText), "秒"))
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r == '．':
			return '.'
		}
		return r
	}, s)
	sec, err := strconv.ParseFloat(s, 64)
	if err != nil || sec <= 0 || sec > maxWaitSeconds {
		return "", fmt.Errorf("wait: 0より大きく%d以下の秒数にしてください(例: 1.5): %q", maxWaitSeconds, cellText)
	}
	return waitPrefix + strconv.FormatFloat(sec, 'f', -1, 64), nil
}

// maxTitleWidth is how many characters fit on one title line at the game's
// title-call font size (field_title_call.go).
const maxTitleWidth = 18

// parseTitle turns a title cell ("第二章/水底の都") into the TITLE_CALL_ command's
// text. The part before "/" is the small upper line.
func parseTitle(cellText string) (string, error) {
	lines := strings.Split(strings.TrimSpace(lineBreakMark.ReplaceAllString(cellText, "\n")), "\n")
	if len(lines) > 2 {
		return "", fmt.Errorf("title: 「/」で区切れるのは2段までです: %q", cellText)
	}
	for _, line := range lines {
		if line == "" {
			return "", fmt.Errorf("title: 空の段があります: %q", cellText)
		}
		if n := len([]rune(line)); n > maxTitleWidth {
			return "", fmt.Errorf("title: 1段%d文字までです(%d文字): %q", maxTitleWidth, n, line)
		}
	}
	return "TITLE_CALL_" + strings.Join(lines, "\n"), nil
}

func (g *dialogueGroup) appendSystem(text string) {
	g.commands = append(g.commands, dialogueCommandJSON{Speaker: systemSpeaker, Text: text})
}

const systemSpeaker = "SYSTEM_COMMAND"

// maxBattleEnemies mirrors the game's maxEnemies.
const maxBattleEnemies = 4

// knownEnemies is the set of names a battle cell may use (see loadEnemyNames).
var knownEnemies map[string]bool

// enemyNamePattern matches normal enemies only: bosses are written as
// Name: BossNames[N].
var enemyNamePattern = regexp.MustCompile(`\{Name: "([^"]+)"`)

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

// parseBattle turns a battle cell into the START_BATTLE_ command's text.
func parseBattle(cellText string) (string, error) {
	names := strings.FieldsFunc(cellText, func(r rune) bool { return strings.ContainsRune(",，、", r) })
	if len(names) == 0 || len(names) > maxBattleEnemies {
		return "", fmt.Errorf("battle: 敵は1〜%d体で書いてください: %q", maxBattleEnemies, cellText)
	}
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
		if !knownEnemies[names[i]] {
			return "", fmt.Errorf("battle: 敵 %q が見つかりません(強さのシートにある名前を書いてください)", names[i])
		}
	}
	return "START_BATTLE_" + strings.Join(names, ","), nil
}

// speakerKeys maps a party member's or boss's display name to the key the
// game uses for its portrait ("史郎" -> "player1"); see loadSpeakerKeys.
var speakerKeys map[string]string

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

// narrationWord is what the speaker dropdown offers for narration, since a
// dropdown can't offer a blank cell.
const narrationWord = "ナレーション"

// npcNames collects the speakers that weren't a known character, so run can
// list them: a misspelled party member's name would otherwise silently
// become an NPC without a portrait.
var npcNames = map[string]bool{}

func parseSpeaker(s string) string {
	if s == narrationWord {
		return ""
	}
	if key, ok := speakerKeys[s]; ok {
		return key
	}
	if s != "" && !speakerKeyPattern.MatchString(s) && s != systemSpeaker {
		npcNames[s] = true
	}
	return s
}

var speakerKeyPattern = regexp.MustCompile(`^(player|boss)[1-4]$`)

// printNPCNames lists (and forgets) the NPC names one tab used.
func printNPCNames(tab string) {
	if len(npcNames) == 0 {
		return
	}
	names := make([]string, 0, len(npcNames))
	for n := range npcNames {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("  %s: 仲間・ボス以外の名前(立ち絵なし): %s\n", tab, strings.Join(names, ", "))
	npcNames = map[string]bool{}
}

var expressionWords = map[string]int{"通常": 0, "笑顔": 1, "怒り": 2, "驚き": 3}

func parseExpression(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	if v, ok := expressionWords[s]; ok {
		return v, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 || v > 3 {
		return 0, fmt.Errorf("expression は 通常/笑顔/怒り/驚き のどれかにしてください: %q", s)
	}
	return v, nil
}

var sideWords = map[string]int{"左": 0, "右": 1, "真ん中": 2, "0": 0, "1": 1, "2": 2}

// noteSuffix is a "(…)" note after a key, as the bgm dropdown shows it.
var noteSuffix = regexp.MustCompile(`\s*[(（][^()（）]*[)）]\s*$`)

func stripNote(s string) string {
	return strings.TrimSpace(noteSuffix.ReplaceAllString(s, ""))
}

// lineColumns are the per-line columns both tab kinds share.
type lineColumns struct{ speaker, expr, side, bgm, bg, title, wait int }

// hasStep reports whether a row with blank text still adds something to the
// conversation (a title call or a pause), so it must not be skipped.
func (c lineColumns) hasStep(row []string) bool {
	return cell(row, c.title) != "" || cell(row, c.wait) != ""
}

func findLineColumns(header []string) lineColumns {
	return lineColumns{
		speaker: columnIndex(header, "speaker"),
		expr:    columnIndex(header, "expression"),
		side:    columnIndex(header, "side"),
		bgm:     columnIndex(header, "bgm"),
		bg:      columnIndex(header, "background"),
		title:   columnIndex(header, "title"),
		wait:    columnIndex(header, "wait"),
	}
}

// addLine appends one row's line (plus its title/bgm/background) to g and
// records the speaker's side.
func (g *dialogueGroup) addLine(row []string, c lineColumns, text string) error {
	speaker := parseSpeaker(cell(row, c.speaker))
	expr, err := parseExpression(cell(row, c.expr))
	if err != nil {
		return err
	}
	side := -1
	if s := cell(row, c.side); s != "" {
		if speaker == "" {
			return fmt.Errorf("side を書いた行は speaker も書いてください")
		}
		v, ok := sideWords[s]
		if !ok {
			return fmt.Errorf("side は 左・右・真ん中 のどれかにしてください: %q", s)
		}
		side = v
	}
	if err := g.appendRow(cell(row, c.title), cell(row, c.bgm), cell(row, c.bg), cell(row, c.wait), dialogueCommandJSON{Speaker: speaker, Text: text, Expression: expr}); err != nil {
		return err
	}
	if speaker == "" {
		return nil
	}
	if g.current == nil {
		g.sides, g.current, g.spoken = map[string]int{}, map[string]int{}, map[string]bool{}
	}
	switch cur, known := g.current[speaker]; {
	case side < 0:
	case !g.spoken[speaker]:
		// その人の最初の行で選んだ位置は、会話の最初から決めておく
		g.sides[speaker], g.current[speaker] = side, side
	case !known || cur != side:
		// 途中で選び直した位置は、その行のセリフの前に移動する
		move := dialogueCommandJSON{Speaker: systemSpeaker, Text: fmt.Sprintf("%s%d_%s", setSidePrefix, side, speaker)}
		g.commands = slices.Insert(g.commands, len(g.commands)-1, move)
		g.current[speaker] = side
	}
	g.spoken[speaker] = true
	return nil
}

// setSidePrefix mirrors the game's cmdSetSidePrefix: "SET_SIDE_<side>_<speaker>"
// moves that speaker to the side from their next line on.
const setSidePrefix = "SET_SIDE_"

// draftWord in a story tab's id cell (a boss tab's phase cell) leaves that
// row and the blank-id (blank-phase) rows under it out of the game, so the
// writer can keep drafts in the tab. The next real id (phase) ends it.
const draftWord = "下書き"

var storyPhaseWords = map[string]string{"first": "first", "1回目": "first", "repeat": "repeat", "2回目以降": "repeat"}
var bossPhaseWords = map[string]string{"battle": "battle", "戦闘前": "battle", "clear": "clear", "撃破後": "clear"}

// buildFileJSON turns one CSV's rows (header included) into the id ->
// {first, repeat} map that a story/<name>.json file holds.
func buildFileJSON(rows [][]string) (map[string]storyDialogueFileJSON, error) {
	header := rows[0]
	data := rows[1:]

	idCol := columnIndex(header, "id")
	if idCol < 0 {
		return nil, fmt.Errorf(`missing required column "id"`)
	}
	textCol := columnIndex(header, "text")
	if textCol < 0 {
		return nil, fmt.Errorf(`missing required column "text"`)
	}
	phaseCol := columnIndex(header, "phase")
	battleCol := columnIndex(header, "battle")
	cols := findLineColumns(header)

	groups := map[[2]string]*dialogueGroup{}
	var order [][2]string
	prevID, prevPhase := "", ""
	drafting := false

	for i, row := range data {
		lineNo := i + 2 // 1-indexed, plus the header row
		id := cell(row, idCol)
		text := cell(row, textCol)
		battle := cell(row, battleCol)
		if id == "" && text == "" && battle == "" && !cols.hasStep(row) {
			continue // tolerate a stray blank row from the spreadsheet
		}
		if id == draftWord {
			drafting, prevID = true, ""
			continue
		}
		if id == "" && drafting {
			continue
		}
		drafting = false
		if id == "" {
			id = prevID
		}
		if id == "" {
			fmt.Printf("warning: row %d: id is empty; row skipped (%q)\n", lineNo, text)
			continue
		}

		phaseCell := strings.ToLower(cell(row, phaseCol))
		phase := storyPhaseWords[phaseCell]
		switch {
		case phaseCell == "" && id == prevID:
			phase = prevPhase
		case phaseCell == "":
			phase = "first"
		case phase == "":
			return nil, fmt.Errorf(`row %d: phase は 1回目 か 2回目以降 にしてください: %q`, lineNo, phaseCell)
		}
		prevID, prevPhase = id, phase

		key := [2]string{id, phase}
		g, ok := groups[key]
		if !ok {
			g = &dialogueGroup{}
			groups[key] = g
			order = append(order, key)
		}
		if err := g.addLine(row, cols, text); err != nil {
			return nil, fmt.Errorf("row %d: %w", lineNo, err)
		}
		if battle != "" {
			command, err := parseBattle(battle)
			if err != nil {
				return nil, fmt.Errorf("row %d: %w", lineNo, err)
			}
			g.appendSystem(command)
		}
	}

	out := map[string]storyDialogueFileJSON{}
	for _, key := range order {
		id, phase := key[0], key[1]
		g := groups[key]
		bd := &bossDialogueJSON{Commands: g.commands, SpeakerSlots: g.sides, Background: g.background}
		entry := out[id]
		if phase == "first" {
			entry.First = bd
		} else {
			entry.Repeat = bd
		}
		out[id] = entry
	}
	return out, nil
}

// buildBossFileJSON turns one CSV's rows (header included) into the
// {battle, clear} structure a boss_N.json file holds. Unlike story files
// there's no id column: every row belongs to the one boss this tab
// represents, split only by phase (battle/clear).
func buildBossFileJSON(rows [][]string) (bossDialogueFileJSON, error) {
	header := rows[0]
	data := rows[1:]

	textCol := columnIndex(header, "text")
	if textCol < 0 {
		return bossDialogueFileJSON{}, fmt.Errorf(`missing required column "text"`)
	}
	phaseCol := columnIndex(header, "phase")
	battleCol := columnIndex(header, "battle")
	cols := findLineColumns(header)

	groups := map[string]*dialogueGroup{}
	prevPhase := ""
	drafting := false

	for i, row := range data {
		lineNo := i + 2
		text := cell(row, textCol)
		phaseCell := strings.ToLower(cell(row, phaseCol))
		if phaseCell == draftWord {
			drafting = true
			continue
		}
		if phaseCell == "" && drafting {
			continue
		}
		drafting = false
		if cell(row, battleCol) != "" {
			return bossDialogueFileJSON{}, fmt.Errorf("row %d: battle列はボスタブでは使えません(会話の後に自動でボス戦になります)", lineNo)
		}
		if phaseCell == "" && text == "" && !cols.hasStep(row) {
			continue // tolerate a stray blank row from the spreadsheet
		}
		phase := bossPhaseWords[phaseCell]
		if phaseCell == "" {
			phase = prevPhase
		}
		if phase == "" {
			return bossDialogueFileJSON{}, fmt.Errorf(`row %d: phase は 戦闘前 か 撃破後 にしてください(最初の行は空欄にできません): %q`, lineNo, phaseCell)
		}
		prevPhase = phase

		g, ok := groups[phase]
		if !ok {
			g = &dialogueGroup{}
			groups[phase] = g
		}
		if err := g.addLine(row, cols, text); err != nil {
			return bossDialogueFileJSON{}, fmt.Errorf("row %d: %w", lineNo, err)
		}
	}

	var out bossDialogueFileJSON
	if g, ok := groups["battle"]; ok {
		out.Battle = &bossDialogueJSON{Commands: g.commands, SpeakerSlots: g.sides, Background: g.background}
	}
	if g, ok := groups["clear"]; ok {
		out.Clear = &bossDialogueJSON{Commands: g.commands, SpeakerSlots: g.sides, Background: g.background}
	}
	return out, nil
}
