package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestSheetCSVURLEscapesGID(t *testing.T) {
	got := sheetCSVURL("1AbC-xyz", "123 456")
	want := "https://docs.google.com/spreadsheets/d/1AbC-xyz/export?format=csv&gid=123+456"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestConfigAllSourcesDerivesURLFromSpreadsheetIDAndGID(t *testing.T) {
	cfg := config{
		SpreadsheetID: "1AbC",
		Sources: []source{
			{Name: "gate_hint", GID: "0"},
			{Name: "local_test", URL: "dialogue_src/story/local_test.csv"},
		},
	}
	got, err := cfg.allSources()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 sources, got %+v", got)
	}
	if got[0].URL != sheetCSVURL("1AbC", "0") {
		t.Fatalf("expected a blank url to be derived from spreadsheetId+gid, got %+v", got[0])
	}
	if got[1].URL != "dialogue_src/story/local_test.csv" {
		t.Fatalf("expected an explicit url to be left as-is, got %+v", got[1])
	}
}

func TestConfigAllSourcesErrorsWithoutGID(t *testing.T) {
	cfg := config{SpreadsheetID: "1AbC", Sources: []source{{Name: "gate_hint"}}}
	if _, err := cfg.allSources(); err == nil {
		t.Fatalf("expected an error for a blank url with no gid set")
	}
}

func TestConfigAllSourcesErrorsWithoutSpreadsheetID(t *testing.T) {
	cfg := config{Sources: []source{{Name: "gate_hint", GID: "0"}}}
	if _, err := cfg.allSources(); err == nil {
		t.Fatalf("expected an error for a blank url with no spreadsheetId set")
	}
}

func commandTexts(d *bossDialogueJSON) string {
	var texts []string
	for _, c := range d.Commands {
		texts = append(texts, c.Text)
	}
	return strings.Join(texts, "|")
}

func TestBuildFileJSONBackgroundPerRow(t *testing.T) {
	rows := [][]string{
		{"id", "text", "background"},
		{"opening", "one", "bg_a"},
		{"opening", "two", ""},
		{"opening", "three", "bg_b"},
		{"opening", "four", "map"},
		{"late", "one", ""},
		{"late", "two", "bg_a"},
	}
	out, err := buildFileJSON(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := out["opening"].First.Background; got != "bg_a" {
		t.Fatalf("first row's background: got %q", got)
	}
	if got, want := commandTexts(out["opening"].First), "one|two|SET_BACKGROUND_bg_b|three|SET_BACKGROUND_|four"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := out["late"].First.Background; got != "" {
		t.Fatalf("a background on a later row must not show from the start, got %q", got)
	}
	if got, want := commandTexts(out["late"].First), "one|SET_BACKGROUND_bg_a|two"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBuildFileJSONBattle(t *testing.T) {
	names, err := loadEnemyNames(filepath.Join("..", "..", enemyStatsPath))
	if err != nil {
		t.Fatal(err)
	}
	knownEnemies = names
	defer func() { knownEnemies = nil }()

	out, err := buildFileJSON([][]string{
		{"id", "text", "battle"},
		{"a", "来るぞ", "スライム1"},
		{"a", "まだいる", "スライム1、 スライム2"},
		{"a", "勝った", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := commandTexts(out["a"].First), "来るぞ|START_BATTLE_スライム1|まだいる|START_BATTLE_スライム1,スライム2|勝った"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	for _, bad := range []string{"スライムX", "boss_1", "スライム1,スライム1,スライム1,スライム1,スライム1", ","} {
		_, err := buildFileJSON([][]string{{"id", "text", "battle"}, {"a", "ok", ""}, {"a", "来るぞ", bad}})
		if err == nil || !strings.Contains(err.Error(), "row 3") {
			t.Errorf("battle %q: want an error naming row 3, got %v", bad, err)
		}
	}
	if _, err := buildBossFileJSON([][]string{{"phase", "text", "battle"}, {"battle", "x", "スライム1"}}); err == nil {
		t.Error("battle in a boss tab must be an error")
	}
}

func TestBuildFileJSONTitle(t *testing.T) {
	out, err := buildFileJSON([][]string{
		{"id", "text", "title", "background"},
		{"a", "行くぞ", "", ""},
		{"a", "", "第二章 / 水底の都", "bg_b"},
		{"a", "着いた", "", ""},
		{"a", "", "終章", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := commandTexts(out["a"].First), "行くぞ|TITLE_CALL_第二章\n水底の都|SET_BACKGROUND_bg_b||着いた|TITLE_CALL_終章|"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	for _, bad := range []string{"一/二/三", "/", strings.Repeat("長", 19)} {
		_, err := buildFileJSON([][]string{{"id", "text", "title"}, {"a", "ok", ""}, {"a", "", bad}})
		if err == nil || !strings.Contains(err.Error(), "row 3") {
			t.Errorf("title %q: want an error naming row 3, got %v", bad, err)
		}
	}
	boss, err := buildBossFileJSON([][]string{{"phase", "text", "title"}, {"clear", "", "終章"}})
	if err != nil || commandTexts(boss.Clear) != "TITLE_CALL_終章|" {
		t.Fatalf("boss tab title: %v %q", err, commandTexts(boss.Clear))
	}
}

func TestBuildFileJSONWait(t *testing.T) {
	out, err := buildFileJSON([][]string{
		{"id", "text", "bgm", "wait"},
		{"a", "……行こう。", "stop", ""},
		{"a", "", "", "2秒"},
		{"a", "そうして僕たちは、/鏡を打ち砕いた。", "", "１．５"},
		{"a", "", "", "0.5"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "STOP_BGM|……行こう。|WAIT_2||WAIT_1.5|そうして僕たちは、\n鏡を打ち砕いた。|WAIT_0.5|"
	if got := commandTexts(out["a"].First); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	for _, bad := range []string{"0", "-1", "11", "すこし"} {
		_, err := buildFileJSON([][]string{{"id", "text", "wait"}, {"a", "ok", ""}, {"a", "", bad}})
		if err == nil || !strings.Contains(err.Error(), "row 3") {
			t.Errorf("wait %q: want an error naming row 3, got %v", bad, err)
		}
	}
	boss, err := buildBossFileJSON([][]string{{"phase", "text", "wait"}, {"clear", "", "3"}})
	if err != nil || commandTexts(boss.Clear) != "WAIT_3|" {
		t.Fatalf("boss tab wait: %v %q", err, commandTexts(boss.Clear))
	}
}

func TestBuildFileJSONGroupsByIDAndPhase(t *testing.T) {
	rows := [][]string{
		{"id", "phase", "speaker", "expression", "text", "bgm", "side"},
		{"gate_hint", "first", "", "", "校門の先は静かだ……", "talk_tense", ""},
		{"gate_hint", "first", "player1", "2", "先に進んでみよう", "", ""},
		{"gate_hint", "repeat", "player1", "", "今日はもう戻ろうか", "", ""},
	}

	out, err := buildFileJSON(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entry, ok := out["gate_hint"]
	if !ok {
		t.Fatalf("expected gate_hint entry, got %+v", out)
	}
	if entry.First == nil || len(entry.First.Commands) != 3 {
		t.Fatalf("expected a BGM change + 2 lines in first, got %+v", entry.First)
	}
	if c := entry.First.Commands; c[0].Text != "PLAY_BGM_talk_tense" {
		t.Fatalf("expected PLAY_BGM_talk_tense first, got %+v", c)
	}
	if got := entry.First.Commands[2].Expression; got != 2 {
		t.Fatalf("expected expression 2 on second line, got %d", got)
	}
	if entry.Repeat == nil || len(entry.Repeat.Commands) != 1 {
		t.Fatalf("expected 1 line in repeat, got %+v", entry.Repeat)
	}
}

// A side on a speaker's first line is where they stand from the start; a
// different side later moves them from that line on (and a repeat of where
// they already stand does nothing).
func TestBuildFileJSONSideOnFirstLineAndMoves(t *testing.T) {
	rows := [][]string{
		{"id", "phase", "speaker", "text", "side", "bgm"},
		{"scene", "first", "A", "alone", "2", ""},
		{"scene", "first", "B", "hi", "1", ""},
		{"scene", "first", "A", "again", "0", "talk_sad"},
		{"scene", "first", "A", "still", "0", ""},
		{"scene", "first", "C", "auto", "", ""},
		{"scene", "first", "C", "pinned", "1", ""},
	}

	out, err := buildFileJSON(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	d := out["scene"].First
	if fmt.Sprint(d.SpeakerSlots) != "map[A:2 B:1]" {
		t.Fatalf("start sides: got %v", d.SpeakerSlots)
	}
	if got, want := commandTexts(d), "alone|hi|PLAY_BGM_talk_sad|SET_SIDE_0_A|again|still|auto|SET_SIDE_1_C|pinned"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBuildFileJSONSkipsBlankRows(t *testing.T) {
	rows := [][]string{
		{"id", "text"},
		{"scene", "hi"},
		{"", ""},
	}
	out, err := buildFileJSON(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected the blank row to be skipped, got %+v", out)
	}
}

func TestBuildFileJSONRejectsBadPhase(t *testing.T) {
	rows := [][]string{
		{"id", "phase", "text"},
		{"scene", "climax", "hi"},
	}
	if _, err := buildFileJSON(rows); err == nil {
		t.Fatalf("expected an error for an invalid phase value")
	}
}

func TestBuildFileJSONSkipsMissingID(t *testing.T) {
	rows := [][]string{
		{"id", "text"},
		{"", "hi"},
	}
	out, err := buildFileJSON(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("expected blank-id row to be skipped, got %+v", out)
	}
}

// The writer fills id and phase only where they change; blank cells
// continue the row above (phase resets to first on a new id).
func TestBuildFileJSONCarriesIDAndPhaseDown(t *testing.T) {
	rows := [][]string{
		{"id", "phase", "text"},
		{"a", "", "a1"},
		{"", "", "a2"},
		{"", "", ""}, // a separator row
		{"", "2回目以降", "ar1"},
		{"", "", "ar2"},
		{"b", "", "b1"},
		{"", "repeat", "br1"},
	}
	out, err := buildFileJSON(rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		got  *bossDialogueJSON
		want string
	}{
		{out["a"].First, "a1|a2"},
		{out["a"].Repeat, "ar1|ar2"},
		{out["b"].First, "b1"},
		{out["b"].Repeat, "br1"},
	} {
		if c.got == nil || commandTexts(c.got) != c.want {
			t.Errorf("got %+v, want %q", c.got, c.want)
		}
	}
}

func TestBuildFileJSONAcceptsDropdownWords(t *testing.T) {
	keys, err := loadSpeakerKeys(filepath.Join("..", "..", gameNamesPath))
	if err != nil {
		t.Fatal(err)
	}
	speakerKeys = keys
	defer func() { speakerKeys = nil }()

	out, err := buildFileJSON([][]string{
		{"id", "phase", "speaker", "expression", "side", "text", "bgm", "background"},
		{"a", "1回目", "史郎", "笑顔", "右", "やあ", "talk_sad(悲しい)", "黒背景(真っ黒)"},
		{"a", "", "ナレーション", "", "", "静かだ", "stop(曲を止める)", "map(マップに戻す)"},
		{"a", "", "花子さん", "驚き", "左", "誰？", "", ""},
		{"a", "", "村長", "2", "1", "おお", "", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	d := out["a"].First
	if got, want := commandTexts(d), "PLAY_BGM_talk_sad|やあ|STOP_BGM|SET_BACKGROUND_|静かだ|誰？|おお"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if d.Background != "黒背景" {
		t.Errorf("background: got %q", d.Background)
	}
	var speakers []string
	var exprs []int
	for _, c := range d.Commands {
		if c.Speaker != systemSpeaker {
			speakers = append(speakers, c.Speaker)
			exprs = append(exprs, c.Expression)
		}
	}
	if got, want := strings.Join(speakers, ","), "player1,,boss1,村長"; got != want {
		t.Errorf("speakers: got %q, want %q", got, want)
	}
	if fmt.Sprint(exprs) != "[1 0 3 2]" {
		t.Errorf("expressions: got %v", exprs)
	}
	if d.SpeakerSlots["player1"] != 1 || d.SpeakerSlots["boss1"] != 0 || d.SpeakerSlots["村長"] != 1 {
		t.Errorf("sides: got %v", d.SpeakerSlots)
	}

	for _, bad := range [][]string{{"a", "", "史郎", "泣き", "", "x"}, {"a", "", "史郎", "", "上", "x"}, {"a", "", "", "", "左", "x"}} {
		_, err := buildFileJSON([][]string{{"id", "phase", "speaker", "expression", "side", "text"}, bad})
		if err == nil || !strings.Contains(err.Error(), "row 2") {
			t.Errorf("%q: want an error naming row 2, got %v", bad, err)
		}
	}
}

func TestBuildFileJSONRejectsMissingColumns(t *testing.T) {
	rows := [][]string{{"speaker", "text"}}
	if _, err := buildFileJSON(rows); err == nil {
		t.Fatalf("expected an error when the id column is missing")
	}
}

// fetchCSV must tolerate the UTF-8 BOM that Excel's "CSV UTF-8" export
// prepends, which would otherwise get glued onto the "id" header text
// and make every row look like it's missing the id column.
func TestFetchCSVStripsUTF8BOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.csv")
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte("id,text\nscene,hi\n")...)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	rows, err := fetchCSV(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rows[0][0] != "id" {
		t.Fatalf("expected header %q, got %q (BOM not stripped)", "id", rows[0][0])
	}
}

func TestBuildBossFileJSONGroupsByPhase(t *testing.T) {
	rows := [][]string{
		{"phase", "speaker", "text", "bgm"},
		{"battle", "player1", "あれが噂のボスか...", "talk_tense"},
		{"battle", "boss1", "貴様...ここまで来るとはな", ""},
		{"clear", "boss1", "馬鹿な...この俺が...", "talk_peaceful"},
		{"clear", "SYSTEM_COMMAND", "START_ENDING", ""},
	}

	out, err := buildBossFileJSON(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Battle == nil || len(out.Battle.Commands) != 3 {
		t.Fatalf("expected a BGM change + 2 battle lines, got %+v", out.Battle)
	}
	if c := out.Battle.Commands; c[0].Text != "PLAY_BGM_talk_tense" {
		t.Fatalf("expected PLAY_BGM_talk_tense first, got %+v", c)
	}
	if out.Clear == nil || len(out.Clear.Commands) != 3 {
		t.Fatalf("expected 2 clear commands, got %+v", out.Clear)
	}
	if out.Clear.Commands[2].Speaker != "SYSTEM_COMMAND" || out.Clear.Commands[2].Text != "START_ENDING" {
		t.Fatalf("expected SYSTEM_COMMAND/START_ENDING as the last clear line, got %+v", out.Clear.Commands[2])
	}
}

func TestBuildBossFileJSONRejectsBadPhase(t *testing.T) {
	rows := [][]string{
		{"phase", "text"},
		{"intro", "hi"},
	}
	if _, err := buildBossFileJSON(rows); err == nil {
		t.Fatalf(`expected an error when phase is not "battle" or "clear"`)
	}
}

func TestBuildBossFileJSONCarriesPhaseDown(t *testing.T) {
	out, err := buildBossFileJSON([][]string{
		{"phase", "text"},
		{"戦闘前", "b1"},
		{"", "b2"},
		{"撃破後", "c1"},
		{"", ""},
		{"", "c2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if commandTexts(out.Battle) != "b1|b2" || commandTexts(out.Clear) != "c1|c2" {
		t.Fatalf("got battle %q, clear %q", commandTexts(out.Battle), commandTexts(out.Clear))
	}
	if _, err := buildBossFileJSON([][]string{{"phase", "text"}, {"", "x"}}); err == nil {
		t.Error("a blank phase on the first line must be an error")
	}
}

func TestBuildBossFileJSONKeepsPlaceholderEmptyText(t *testing.T) {
	rows := [][]string{
		{"phase", "speaker", "text"},
		{"battle", "boss2", ""},
	}
	out, err := buildBossFileJSON(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Battle == nil || len(out.Battle.Commands) != 1 {
		t.Fatalf("expected the placeholder empty-text row to be kept, got %+v", out.Battle)
	}
}

func TestBuildFileJSONBGMPerRow(t *testing.T) {
	rows := [][]string{
		{"id", "text", "bgm"},
		{"a", "one", "talk_tense"},
		{"a", "two", ""},
		{"a", "three", "stop"},
		{"a", "four", "talk_sad"},
	}
	out, err := buildFileJSON(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, want := commandTexts(out["a"].First), "PLAY_BGM_talk_tense|one|two|STOP_BGM|three|PLAY_BGM_talk_sad|four"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSlashBreaksLine(t *testing.T) {
	for in, want := range map[string]string{
		"一行目/二行目":     "一行目\n二行目",
		"一行目／二行目":     "一行目\n二行目",
		"一行目 /\n　二行目": "一行目\n二行目",
		"一行目\n二行目":    "一行目\n二行目",
		"一行目/":        "一行目",
	} {
		story, err := buildFileJSON([][]string{{"id", "text"}, {"a", in}})
		if err != nil {
			t.Fatal(err)
		}
		if got := story["a"].First.Commands[0].Text; got != want {
			t.Errorf("story %q: got %q, want %q", in, got, want)
		}
		boss, err := buildBossFileJSON([][]string{{"phase", "text"}, {"battle", in}})
		if err != nil {
			t.Fatal(err)
		}
		if got := boss.Battle.Commands[0].Text; got != want {
			t.Errorf("boss %q: got %q, want %q", in, got, want)
		}
	}
	out, err := buildFileJSON([][]string{{"id", "speaker", "text"}, {"a", "SYSTEM_COMMAND", "X/Y"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := out["a"].First.Commands[0].Text; got != "X/Y" {
		t.Errorf("SYSTEM_COMMAND text changed to %q", got)
	}
}

// sheet_setup.gs offers these words in the sheet's dropdowns; every one of
// them must be something buildFileJSON understands.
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
	if fmt.Sprint(lists["OTHER_SPEAKERS"]) != "["+narrationWord+"]" {
		t.Errorf("OTHER_SPEAKERS: got %q", lists["OTHER_SPEAKERS"])
	}
	for i, w := range lists["EXPRESSIONS"] {
		if v, err := parseExpression(w); err != nil || v != i {
			t.Errorf("EXPRESSIONS[%d] = %q parses as %d, %v", i, w, v, err)
		}
	}
	for i, w := range lists["SIDES"] {
		if sideWords[w] != i {
			t.Errorf("SIDES[%d] = %q", i, w)
		}
	}
	for list, words := range map[string]map[string]string{"STORY_PHASES": storyPhaseWords, "BOSS_PHASES": bossPhaseWords} {
		if len(lists[list]) < 2 {
			t.Errorf("%s: got %q", list, lists[list])
		}
		for _, w := range lists[list] {
			if words[w] == "" && w != draftWord {
				t.Errorf("%s: %q is not a phase word", list, w)
			}
		}
	}
	for list, check := range map[string]struct{ keep, dir, ext string }{
		"BGMS":        {"stop", "assets/bgm", ".mp3"},
		"BACKGROUNDS": {"map", "assets/images/backgrounds", ".png"},
	} {
		if len(lists[list]) == 0 {
			t.Errorf("%s is empty", list)
		}
		for _, label := range lists[list] {
			key := stripNote(label)
			if key == check.keep {
				continue
			}
			if _, err := os.Stat(filepath.Join("..", "..", check.dir, key+check.ext)); err != nil {
				t.Errorf("%s: %q: %v", list, label, err)
			}
		}
	}
}

func TestDraftRowsAreLeftOut(t *testing.T) {
	out, err := buildFileJSON([][]string{
		{"id", "text", "battle"},
		{"a", "a1", ""},
		{"下書き", "d1", ""},
		{"", "d2", "存在しない敵"}, // draft rows aren't checked either
		{"", "", ""},
		{"", "d3", ""},
		{"b", "b1", ""},
		{"", "b2", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || commandTexts(out["a"].First) != "a1" || commandTexts(out["b"].First) != "b1|b2" {
		t.Fatalf("got %+v", out)
	}

	boss, err := buildBossFileJSON([][]string{
		{"phase", "text"},
		{"戦闘前", "b1"},
		{"下書き", "d1"},
		{"", "d2"},
		{"撃破後", "c1"},
		{"", "c2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if commandTexts(boss.Battle) != "b1" || commandTexts(boss.Clear) != "c1|c2" {
		t.Fatalf("got battle %q, clear %q", commandTexts(boss.Battle), commandTexts(boss.Clear))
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
