// Package storysheet reads the scenario spreadsheet. tools/dialoguegen writes
// what it holds into assets/dialogues, and the game's scenario test mode
// (scenario_mode.go) plays it straight from the sheet.
//
// There are two kinds of tab, set per source via "kind":
//
//   - "story" (default): any number of dialogue ids. Columns:
//     id          The dialogue id (event_story_<id> in Tiled). A blank cell
//     continues the id of the row above.
//     phase       "1回目" or "2回目以降". A blank cell continues the phase of
//     the row above when the id is the same, otherwise it is "1回目".
//   - "boss": one boss's conversations, no id column. Columns:
//     phase       "戦闘前" or "撃破後". A blank cell continues the row above
//     (the first line must have one).
//
// Both kinds share these columns (by header name, so reordering columns
// in the sheet is fine). The cells hold the words the sheet's dropdowns
// offer (tools/dialoguegen/sheet_setup.gs):
//
//	speaker     blank or "ナレーション" = narration. A party member's or
//	            boss's name (Names.Speakers); anything else is a literal NPC
//	            name.
//	expression  通常/笑顔/怒り/驚き (blank = 通常).
//	text        the line. "/" or a newline in the cell breaks the line.
//	bgm         A BGM key switches to that BGM from that line on, "stop" goes
//	            silent, and a blank cell keeps whatever is playing. The map
//	            BGM returns when the conversation ends. A "(…)" note after
//	            the key, as in "talk_sad(悲しい)", is ignored. text may be blank.
//	side        optional, 左/右/真ん中; pins that speaker to a side for this
//	            group (see MessageSystem.SpeakerSides).
//	background  An assets/images/backgrounds/<key>.png key drawn full-screen
//	            instead of the map from that line on, "map" goes back to the
//	            map, and a blank cell keeps the current one (the map at first).
//	            A "(…)" note after the key is ignored, as for bgm. text may be
//	            blank.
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
package storysheet

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Command is one line of a conversation, or a SystemSpeaker command.
type Command struct {
	// Speaker is "player1"/"boss1" for a known character, the name itself for
	// an NPC, "" for narration.
	Speaker string `json:"speaker"`
	Text    string `json:"text"`
	// Expression is the frame of chara_<キャラ>_sheet.png: 0=通常 1=笑顔
	// 2=怒り 3=驚き, the same for every character. Characters without a sheet
	// keep their one portrait.
	Expression int `json:"expression,omitempty"`
	// Row is the sheet row it was written in (0 when read from a JSON file).
	Row int `json:"-"`
}

// Talk is one conversation.
type Talk struct {
	Commands []Command `json:"commands"`
	// SpeakerSlots pins speakers to the left (0), the right (1) or the center
	// (2). A speaker without an entry takes the side that spoke less recently.
	// Speakers pinned to the same side take turns there.
	SpeakerSlots map[string]int `json:"speakerSlots,omitempty"`
	// Background is the image shown instead of the map
	// (assets/images/backgrounds/<key>.png) from the start.
	Background string `json:"background,omitempty"`
}

// StoryEntry is a dialogue id's conversations. Without Repeat, First is used
// every time.
type StoryEntry struct {
	First  *Talk `json:"first,omitempty"`
	Repeat *Talk `json:"repeat,omitempty"`
}

// BossEntry is a boss's conversations before and after the fight.
type BossEntry struct {
	Battle *Talk `json:"battle,omitempty"`
	Clear  *Talk `json:"clear,omitempty"`
}

// Source is one tab.
type Source struct {
	Name string `json:"name"`
	// URL is a local file path or a full http(s) URL. Left blank, it is the
	// CSV export of the spreadsheet's tab GID.
	URL string `json:"url,omitempty"`
	// GID is the tab's numeric sheet id, visible in the URL when that
	// tab is open in the browser (the number after "gid=", e.g. the
	// first tab is usually gid=0).
	//
	// This uses Sheets' plain CSV export (.../export?format=csv&gid=...)
	// rather than the gviz "fetch by tab name" endpoint: the gviz one
	// was observed serving a stale cached copy of a tab for several
	// minutes after an edit (reads back an older version of the sheet),
	// which is silently wrong instead of just an error, so it's not
	// used even though it's more convenient (no gid to look up).
	GID string `json:"gid,omitempty"`
	// Kind is "story" (default) or "boss".
	Kind string `json:"kind,omitempty"`
}

// IsBoss reports whether the tab holds one boss's conversations.
func (s Source) IsBoss() bool { return s.Kind == "boss" }

// ParseConfig reads tools/dialoguegen/config.json: the spreadsheet's id and its
// tabs. Every tab comes back with its URL.
func ParseConfig(data []byte) ([]Source, error) {
	var cfg struct {
		// SpreadsheetID is the long id in the sheet's URL (.../d/<id>/edit).
		// The file just needs to be shared as "anyone with the link" can view.
		SpreadsheetID string   `json:"spreadsheetId"`
		Sources       []Source `json:"sources"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if len(cfg.Sources) == 0 {
		return nil, errors.New("no sources configured")
	}
	seen := map[string]bool{}
	for i := range cfg.Sources {
		src := &cfg.Sources[i]
		switch {
		case seen[src.Name]:
			return nil, fmt.Errorf("source name %q is listed more than once", src.Name)
		case src.URL != "":
		case src.GID == "":
			return nil, fmt.Errorf(`source %q has no url and no gid (open that tab in the browser and copy the number after "gid=" in the address bar)`, src.Name)
		case cfg.SpreadsheetID == "":
			return nil, fmt.Errorf("source %q has no url and spreadsheetId is not set", src.Name)
		default:
			src.URL = csvURL(cfg.SpreadsheetID, src.GID)
		}
		seen[src.Name] = true
	}
	return cfg.Sources, nil
}

// csvURL is where Google Sheets exports one tab as CSV.
func csvURL(spreadsheetID, gid string) string {
	return fmt.Sprintf(
		"https://docs.google.com/spreadsheets/d/%s/export?format=csv&gid=%s",
		spreadsheetID, url.QueryEscape(gid),
	)
}

// Names is what the sheet's words are checked against.
type Names struct {
	// Speakers maps a party member's or boss's name to the key the game uses
	// for its portrait ("史郎" -> "player1").
	Speakers map[string]string
	// Enemies is the set of names a battle cell may use.
	Enemies map[string]bool
}

// Tab is what one tab holds.
type Tab struct {
	Source
	Story map[string]StoryEntry // a story tab's conversations by id
	IDs   []string              // their ids in the sheet's order
	Boss  BossEntry             // a boss tab's conversations
	// NPCs are the speakers that aren't a known character: a misspelled party
	// member's name would otherwise silently become an NPC without a portrait.
	NPCs []string
	// NoID are the rows left out because no id is written above them.
	NoID []int
}

// Problems are the mistakes in the sheet. All of them are collected instead of
// stopping at the first one, so they can be fixed in one go.
type Problems []string

func (p Problems) Error() string { return strings.Join(p, "\n") }

// Load fetches every tab and reads it. With Problems the tabs come back too,
// without what is wrong in them.
func Load(sources []Source, fetch func(source string) ([]byte, error), names Names) ([]*Tab, error) {
	files := make([][]byte, len(sources))
	errs := make([]error, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Go(func() { files[i], errs[i] = fetch(src.URL) })
	}
	wg.Wait()

	var tabs []*Tab
	var problems Problems
	definedIn := map[string]string{} // id -> the tab that has it
	for i, src := range sources {
		if errs[i] != nil {
			return nil, fmt.Errorf("%s: %w", src.Name, errs[i])
		}
		tab, found := names.read(src, files[i])
		for _, id := range tab.IDs {
			if first, dup := definedIn[id]; dup {
				found = append(found, fmt.Sprintf("id「%s」は %s にもあります", id, first))
				continue
			}
			definedIn[id] = src.Name
		}
		for _, p := range found {
			problems = append(problems, src.Name+" "+p)
		}
		tabs = append(tabs, tab)
	}
	if len(problems) > 0 {
		return tabs, problems
	}
	return tabs, nil
}

// read reads one tab's CSV.
func (n Names) read(src Source, data []byte) (*Tab, Problems) {
	r := &reader{names: n, tab: &Tab{Source: src}}
	rows, err := parseCSV(data)
	switch {
	case err != nil:
		r.problems = Problems{err.Error()}
	case src.IsBoss():
		r.readBoss(rows)
	default:
		r.readStory(rows)
	}
	return r.tab, r.problems
}

// parseCSV splits the CSV into rows (including the header row), stripping a
// leading UTF-8 BOM if present (Excel's "CSV UTF-8" export adds one, which
// would otherwise corrupt the "id" header).
func parseCSV(data []byte) ([][]string, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})))
	r.FieldsPerRecord = -1 // spreadsheets often trim trailing empty cells unevenly
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("何も書かれていません")
	}
	return rows, nil
}

func columnIndex(header []string, name string) int {
	return slices.IndexFunc(header, func(h string) bool { return strings.EqualFold(strings.TrimSpace(h), name) })
}

func cell(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

// reader reads one tab row by row.
type reader struct {
	names    Names
	tab      *Tab
	row      int // the sheet row being read
	problems Problems
}

func (r *reader) problem(err error) {
	r.problems = append(r.problems, fmt.Sprintf("%d行目: %v", r.row, err))
}

// group is one conversation (an id's or a boss's one phase) being put together
// row by row.
type group struct {
	Talk
	started bool // a row has been added
	// SpeakerSlots is each speaker's side from the start (chosen on their first
	// line); current is where they stand now, and spoken who has had a line.
	current map[string]int
	spoken  map[string]bool
}

// groupFor returns the conversation under key, a new one the first time.
func groupFor[K comparable](groups map[K]*group, key K) *group {
	if groups[key] == nil {
		groups[key] = &group{}
	}
	return groups[key]
}

// talk is the finished conversation (nil if the tab has no rows for it).
func (g *group) talk() *Talk {
	if g == nil {
		return nil
	}
	return &g.Talk
}

// lineBreakMark is the "/" (half or full width) typed in a text cell where the
// line should break, since phone keyboards can't put a newline in a cell.
// Spaces and real newlines around it are swallowed.
var lineBreakMark = regexp.MustCompile(`[\s　]*[/／][\s　]*`)

// SystemSpeaker marks the commands the game carries out instead of showing.
const SystemSpeaker = "SYSTEM_COMMAND"

func (r *reader) system(text string) Command {
	return Command{Speaker: SystemSpeaker, Text: text, Row: r.row}
}

// appendRow adds one row's line, preceded by the BGM and background changes
// its cells ask for (blank = no change). The first row's background is the
// group's own background, so it is already up when the conversation opens.
func (r *reader) appendRow(g *group, title, bgm, background, wait string, cmd Command) error {
	var waitCommand, titleCommand string
	var err error
	if wait != "" {
		if waitCommand, err = parseWait(wait); err != nil {
			return err
		}
	}
	if title != "" {
		if titleCommand, err = parseTitle(title); err != nil {
			return err
		}
		// 先にタイトルを出し、曲・背景はタイトルの暗転の後で切り替える。
		g.Commands = append(g.Commands, r.system(titleCommand))
		g.started = true
	}
	if cmd.Speaker != SystemSpeaker {
		cmd.Text = strings.TrimSpace(lineBreakMark.ReplaceAllString(cmd.Text, "\n"))
	}
	bgm, background = stripNote(bgm), stripNote(background)
	switch {
	case bgm == "":
	case strings.EqualFold(bgm, "stop"):
		g.Commands = append(g.Commands, r.system("STOP_BGM"))
	default:
		g.Commands = append(g.Commands, r.system("PLAY_BGM_"+bgm))
	}
	if background != "" {
		key := background
		if strings.EqualFold(key, "map") {
			key = ""
		}
		if g.started {
			g.Commands = append(g.Commands, r.system("SET_BACKGROUND_"+key))
		} else {
			g.Background = key
		}
	}
	if waitCommand != "" {
		// 曲・背景を切り替えてから間を置く(stop と同じ行なら無音の間になる)。
		g.Commands = append(g.Commands, r.system(waitCommand))
	}
	g.started = true
	g.Commands = append(g.Commands, cmd)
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
	if err != nil || !(sec > 0 && sec <= maxWaitSeconds) {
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

// MaxBattleEnemies mirrors the game's maxEnemies.
const MaxBattleEnemies = 4

// parseBattle turns a battle cell into the START_BATTLE_ command's text.
func (n Names) parseBattle(cellText string) (string, error) {
	names := strings.FieldsFunc(cellText, func(r rune) bool { return strings.ContainsRune(",，、", r) })
	if len(names) == 0 || len(names) > MaxBattleEnemies {
		return "", fmt.Errorf("battle: 敵は1〜%d体で書いてください: %q", MaxBattleEnemies, cellText)
	}
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
		if !n.Enemies[names[i]] {
			return "", fmt.Errorf("battle: 敵 %q が見つかりません(強さのシートにある名前を書いてください)", names[i])
		}
	}
	return "START_BATTLE_" + strings.Join(names, ","), nil
}

// NarrationWord is what the speaker dropdown offers for narration, since a
// dropdown can't offer a blank cell.
const NarrationWord = "ナレーション"

func (r *reader) parseSpeaker(s string) (string, error) {
	if s == NarrationWord {
		return "", nil
	}
	if key, ok := r.names.Speakers[s]; ok {
		return key, nil
	}
	if speakerKeyPattern.MatchString(s) {
		return "", fmt.Errorf("speaker は番号ではなく、シートの一覧にある名前で書いてください: %q", s)
	}
	if s != "" && s != SystemSpeaker && !slices.Contains(r.tab.NPCs, s) {
		r.tab.NPCs = append(r.tab.NPCs, s)
	}
	return s, nil
}

// speakerKeyPattern matches the keys the generated JSON uses for known
// characters. In the sheet they would pass for an NPC's name and still turn
// into that character in the game, so parseSpeaker refuses them.
var speakerKeyPattern = regexp.MustCompile(`^(player|boss)\d+$`)

// The words of the sheet's dropdowns, in the order of the game's numbers.
var (
	ExpressionWords = []string{"通常", "笑顔", "怒り", "驚き"}
	SideWords       = []string{"左", "右", "真ん中"}
)

func parseExpression(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	if i := slices.Index(ExpressionWords, s); i >= 0 {
		return i, nil
	}
	return 0, fmt.Errorf("expression は 通常/笑顔/怒り/驚き のどれかにしてください: %q", s)
}

// noteSuffix is a "(…)" note after a key, as the bgm dropdown shows it.
var noteSuffix = regexp.MustCompile(`\s*[(（][^()（）]*[)）]\s*$`)

func stripNote(s string) string {
	return strings.TrimSpace(noteSuffix.ReplaceAllString(s, ""))
}

// lineColumns are the per-line columns both tab kinds share.
type lineColumns struct{ speaker, expr, side, bgm, bg, title, wait int }

// hasStep reports whether a row with blank text still adds something to the
// conversation (a title call, a pause, a BGM or background change), so it must
// not be skipped.
func (c lineColumns) hasStep(row []string) bool {
	return cell(row, c.title) != "" || cell(row, c.wait) != "" || cell(row, c.bgm) != "" || cell(row, c.bg) != ""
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
func (r *reader) addLine(g *group, row []string, c lineColumns, text string) error {
	speaker, err := r.parseSpeaker(cell(row, c.speaker))
	if err != nil {
		return err
	}
	expr, err := parseExpression(cell(row, c.expr))
	if err != nil {
		return err
	}
	side := -1
	if s := cell(row, c.side); s != "" {
		if speaker == "" {
			return errors.New("side を書いた行は speaker も書いてください")
		}
		if side = slices.Index(SideWords, s); side < 0 {
			return fmt.Errorf("side は 左・右・真ん中 のどれかにしてください: %q", s)
		}
	}
	line := Command{Speaker: speaker, Text: text, Expression: expr, Row: r.row}
	if err := r.appendRow(g, cell(row, c.title), cell(row, c.bgm), cell(row, c.bg), cell(row, c.wait), line); err != nil {
		return err
	}
	if speaker == "" {
		return nil
	}
	if g.current == nil {
		g.SpeakerSlots, g.current, g.spoken = map[string]int{}, map[string]int{}, map[string]bool{}
	}
	switch cur, known := g.current[speaker]; {
	case side < 0:
	case !g.spoken[speaker]:
		// その人の最初の行で選んだ位置は、会話の最初から決めておく
		g.SpeakerSlots[speaker], g.current[speaker] = side, side
	case !known || cur != side:
		// 途中で選び直した位置は、その行のセリフの前に移動する
		move := r.system(fmt.Sprintf("%s%d_%s", setSidePrefix, side, speaker))
		g.Commands = slices.Insert(g.Commands, len(g.Commands)-1, move)
		g.current[speaker] = side
	}
	g.spoken[speaker] = true
	return nil
}

// setSidePrefix mirrors the game's cmdSetSidePrefix: "SET_SIDE_<side>_<speaker>"
// moves that speaker to the side from their next line on.
const setSidePrefix = "SET_SIDE_"

// The words of the phase column, first the one a conversation starts with.
var (
	StoryPhases = []string{"1回目", "2回目以降"}
	BossPhases  = []string{"戦闘前", "撃破後"}
)

// readStory reads a tab with any number of ids.
func (r *reader) readStory(rows [][]string) {
	header := rows[0]
	idCol, textCol := columnIndex(header, "id"), columnIndex(header, "text")
	if idCol < 0 || textCol < 0 {
		r.problems = Problems{"1行目に id と text の見出しが必要です"}
		return
	}
	phaseCol := columnIndex(header, "phase")
	battleCol := columnIndex(header, "battle")
	cols := findLineColumns(header)

	groups := map[[2]string]*group{} // id and phase
	prevID, prevPhase := "", ""

	for i, row := range rows[1:] {
		r.row = i + 2 // 1-indexed, plus the header row
		id := cell(row, idCol)
		text := cell(row, textCol)
		battle := cell(row, battleCol)
		if id == "" && text == "" && battle == "" && !cols.hasStep(row) {
			continue // tolerate a stray blank row from the spreadsheet
		}
		if id == "" {
			id = prevID
		}
		if id == "" {
			r.tab.NoID = append(r.tab.NoID, r.row)
			continue
		}

		phase := StoryPhases[0]
		if id == prevID {
			phase = prevPhase
		}
		if p := cell(row, phaseCol); slices.Contains(StoryPhases, p) {
			phase = p
		} else if p != "" {
			r.problem(fmt.Errorf("phase は 1回目 か 2回目以降 にしてください: %q", p))
		}
		prevID, prevPhase = id, phase
		if !slices.Contains(r.tab.IDs, id) {
			r.tab.IDs = append(r.tab.IDs, id)
		}

		g := groupFor(groups, [2]string{id, phase})
		if err := r.addLine(g, row, cols, text); err != nil {
			r.problem(err)
			continue
		}
		if battle != "" {
			command, err := r.names.parseBattle(battle)
			if err != nil {
				r.problem(err)
				continue
			}
			g.Commands = append(g.Commands, r.system(command))
		}
	}

	r.tab.Story = map[string]StoryEntry{}
	for _, id := range r.tab.IDs {
		r.tab.Story[id] = StoryEntry{
			First:  groups[[2]string{id, StoryPhases[0]}].talk(),
			Repeat: groups[[2]string{id, StoryPhases[1]}].talk(),
		}
	}
}

// readBoss reads a tab with one boss's conversations. Unlike story tabs
// there's no id column: every row belongs to the one boss this tab
// represents, split only by phase.
func (r *reader) readBoss(rows [][]string) {
	header := rows[0]
	textCol := columnIndex(header, "text")
	if textCol < 0 {
		r.problems = Problems{"1行目に text の見出しが必要です"}
		return
	}
	phaseCol := columnIndex(header, "phase")
	battleCol := columnIndex(header, "battle")
	cols := findLineColumns(header)

	groups := map[string]*group{}
	prevPhase := ""

	for i, row := range rows[1:] {
		r.row = i + 2
		text := cell(row, textCol)
		phase := cell(row, phaseCol)
		if cell(row, battleCol) != "" {
			r.problem(errors.New("battle列はボスタブでは使えません(会話の後に自動でボス戦になります)"))
		}
		if phase == "" && text == "" && !cols.hasStep(row) {
			continue // tolerate a stray blank row from the spreadsheet
		}
		if phase == "" {
			phase = prevPhase
		}
		if !slices.Contains(BossPhases, phase) {
			r.problem(fmt.Errorf("phase は 戦闘前 か 撃破後 にしてください(最初の行は空欄にできません): %q", phase))
			phase = cmp.Or(prevPhase, BossPhases[0])
		}
		prevPhase = phase

		if err := r.addLine(groupFor(groups, phase), row, cols, text); err != nil {
			r.problem(err)
		}
	}
	r.tab.Boss = BossEntry{Battle: groups[BossPhases[0]].talk(), Clear: groups[BossPhases[1]].talk()}
}
