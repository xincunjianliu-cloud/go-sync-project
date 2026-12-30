package storysheet

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

var testNames = Names{
	Speakers: map[string]string{"史郎": "player1", "花子さん": "boss1", "人体模型": "boss2"},
	Enemies:  map[string]bool{"スライム1": true, "スライム2": true},
}

// readRows reads made-up rows (the header first) the way a tab is read.
func readRows(kind string, rows [][]string) (*Tab, Problems) {
	var b bytes.Buffer
	if err := csv.NewWriter(&b).WriteAll(rows); err != nil {
		panic(err)
	}
	return testNames.read(Source{Name: "tab", Kind: kind}, b.Bytes())
}

func readStory(rows [][]string) (map[string]StoryEntry, error) {
	tab, problems := readRows("", rows)
	if len(problems) > 0 {
		return nil, problems
	}
	return tab.Story, nil
}

func readBoss(rows [][]string) (BossEntry, error) {
	tab, problems := readRows("boss", rows)
	if len(problems) > 0 {
		return BossEntry{}, problems
	}
	return tab.Boss, nil
}

func commandTexts(d *Talk) string {
	var texts []string
	for _, c := range d.Commands {
		texts = append(texts, c.Text)
	}
	return strings.Join(texts, "|")
}

func TestParseConfig(t *testing.T) {
	sources, err := ParseConfig([]byte(`{"spreadsheetId": "1AbC-xyz", "sources": [
		{"name": "chapter1", "gid": "123 456"},
		{"name": "boss_1", "url": "local/boss_1.csv", "kind": "boss"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://docs.google.com/spreadsheets/d/1AbC-xyz/export?format=csv&gid=123+456"; sources[0].URL != want || sources[0].IsBoss() {
		t.Errorf("a blank url must become the tab's CSV export: %+v", sources[0])
	}
	if sources[1].URL != "local/boss_1.csv" || !sources[1].IsBoss() {
		t.Errorf("an explicit url must be left as it is: %+v", sources[1])
	}
	for name, bad := range map[string]string{
		"no gid":            `{"spreadsheetId": "1AbC", "sources": [{"name": "a"}]}`,
		"no spreadsheet id": `{"sources": [{"name": "a", "gid": "0"}]}`,
		"a name twice":      `{"spreadsheetId": "1AbC", "sources": [{"name": "a", "gid": "0"}, {"name": "a", "gid": "1"}]}`,
		"no tabs":           `{"spreadsheetId": "1AbC"}`,
		"broken JSON":       `{`,
	} {
		if _, err := ParseConfig([]byte(bad)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestBattle(t *testing.T) {
	out, err := readStory([][]string{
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
		_, err := readStory([][]string{{"id", "text", "battle"}, {"a", "ok", ""}, {"a", "来るぞ", bad}})
		if err == nil || !strings.Contains(err.Error(), "3行目") {
			t.Errorf("battle %q: want an error naming row 3, got %v", bad, err)
		}
	}
	if _, err := readBoss([][]string{{"phase", "text", "battle"}, {"戦闘前", "x", "スライム1"}}); err == nil {
		t.Error("battle in a boss tab must be an error")
	}
}

// A row above the first id belongs to no conversation; it is left out and named.
func TestRowWithoutIDIsLeftOut(t *testing.T) {
	tab, problems := readRows("", [][]string{{"id", "text"}, {"", "hi"}, {"a", "a1"}})
	if len(problems) > 0 || !slices.Equal(tab.NoID, []int{2}) || !slices.Equal(tab.IDs, []string{"a"}) {
		t.Fatalf("got ids %q, rows without id %v, problems %v", tab.IDs, tab.NoID, problems)
	}
}

// The UTF-8 BOM that Excel's "CSV UTF-8" export prepends must not get glued
// onto the "id" header, which would make every row look like it has no id.
func TestBOMIsStripped(t *testing.T) {
	tab, problems := testNames.read(Source{Name: "tab"}, []byte("\xEF\xBB\xBFid,text\nscene,hi\n"))
	if len(problems) > 0 || !slices.Equal(tab.IDs, []string{"scene"}) {
		t.Fatalf("got ids %q, problems %v", tab.IDs, problems)
	}
}

// Every mistake is reported at once, and what is right can still be used.
func TestProblemsAreCollected(t *testing.T) {
	tab, problems := readRows("", [][]string{
		{"id", "phase", "speaker", "expression", "text", "battle"},
		{"a", "", "史郎", "泣き", "a1", ""},
		{"", "3回目", "史郎", "", "a2", ""},
		{"", "", "村長", "", "a3", "スライムX"},
		{"", "", "村長", "笑顔", "a4", ""},
	})
	if len(problems) != 3 || !strings.HasPrefix(problems[0], "2行目: ") || !strings.HasPrefix(problems[1], "3行目: ") || !strings.HasPrefix(problems[2], "4行目: ") {
		t.Errorf("problems = %q", problems)
	}
	if got := commandTexts(tab.Story["a"].First); got != "a2|a3|a4" {
		t.Errorf("got %q", got)
	}
	if !slices.Equal(tab.NPCs, []string{"村長"}) {
		t.Errorf("NPCs = %q", tab.NPCs)
	}
	_, problems = readRows("boss", [][]string{{"phase", "text"}, {"", "b1"}, {"", "b2"}, {"たおした後", "c1"}})
	if len(problems) != 2 {
		t.Errorf("a missing phase must be reported once, not on every row: %q", problems)
	}
}

func TestLoad(t *testing.T) {
	files := map[string]string{
		"one":  "id,text\na,a1\nb,b1\n",
		"two":  "id,text\nb,again\nc,c1\n",
		"boss": "phase,text\n戦闘前,x\n",
	}
	fetch := func(source string) ([]byte, error) {
		if s, ok := files[source]; ok {
			return []byte(s), nil
		}
		return nil, errors.New("offline")
	}
	sources := []Source{{Name: "chapter1", URL: "one"}, {Name: "boss_1", URL: "boss", Kind: "boss"}}
	tabs, err := Load(sources, fetch, testNames)
	if err != nil || len(tabs) != 2 || tabs[0].Name != "chapter1" || commandTexts(tabs[1].Boss.Battle) != "x" {
		t.Fatalf("tabs %+v, %v", tabs, err)
	}
	tabs, err = Load(append(sources, Source{Name: "chapter2", URL: "two"}), fetch, testNames)
	if problems, ok := errors.AsType[Problems](err); !ok || len(problems) != 1 || problems[0] != "chapter2 id「b」は chapter1 にもあります" || len(tabs) != 3 {
		t.Errorf("an id in two tabs: %v", err)
	}
	if _, err = Load(append(sources, Source{Name: "chapter3", URL: "gone"}), fetch, testNames); err == nil || err.Error() != "chapter3: offline" {
		t.Errorf("a tab that can't be read: %v", err)
	}
}

// Every command knows its sheet row, so the test mode can point at it.
func TestCommandsKnowTheirRow(t *testing.T) {
	out, err := readStory([][]string{
		{"id", "speaker", "text", "bgm", "side", "title", "wait", "battle"},
		{"a", "史郎", "一", "stop", "左", "終章", "1", "スライム1"},
		{"", "", "", "", "", "", "", ""},
		{"", "史郎", "二", "", "右", "", "", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	var rows []int
	for _, c := range out["a"].First.Commands {
		rows = append(rows, c.Row)
	}
	if got, want := commandTexts(out["a"].First), "TITLE_CALL_終章|STOP_BGM|WAIT_1|一|START_BATTLE_スライム1|SET_SIDE_1_player1|二"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if fmt.Sprint(rows) != "[2 2 2 2 2 4 4]" {
		t.Errorf("rows = %v", rows)
	}
}

func TestBackgroundPerRow(t *testing.T) {
	rows := [][]string{
		{"id", "text", "background"},
		{"opening", "one", "bg_a"},
		{"opening", "two", ""},
		{"opening", "three", "bg_b"},
		{"opening", "four", "map"},
		{"late", "one", ""},
		{"late", "two", "bg_a"},
	}
	out, err := readStory(rows)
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

func TestTitle(t *testing.T) {
	out, err := readStory([][]string{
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
		_, err := readStory([][]string{{"id", "text", "title"}, {"a", "ok", ""}, {"a", "", bad}})
		if err == nil || !strings.Contains(err.Error(), "3行目") {
			t.Errorf("title %q: want an error naming row 3, got %v", bad, err)
		}
	}
	boss, err := readBoss([][]string{{"phase", "text", "title"}, {"撃破後", "", "終章"}})
	if err != nil || commandTexts(boss.Clear) != "TITLE_CALL_終章|" {
		t.Fatalf("boss tab title: %v %q", err, commandTexts(boss.Clear))
	}
}

func TestWait(t *testing.T) {
	out, err := readStory([][]string{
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

	for _, bad := range []string{"0", "-1", "11", "すこし", "nan"} {
		_, err := readStory([][]string{{"id", "text", "wait"}, {"a", "ok", ""}, {"a", "", bad}})
		if err == nil || !strings.Contains(err.Error(), "3行目") {
			t.Errorf("wait %q: want an error naming row 3, got %v", bad, err)
		}
	}
	boss, err := readBoss([][]string{{"phase", "text", "wait"}, {"撃破後", "", "3"}})
	if err != nil || commandTexts(boss.Clear) != "WAIT_3|" {
		t.Fatalf("boss tab wait: %v %q", err, commandTexts(boss.Clear))
	}
}

func TestGroupsByIDAndPhase(t *testing.T) {
	rows := [][]string{
		{"id", "phase", "speaker", "expression", "text", "bgm", "side"},
		{"gate_hint", "1回目", "", "", "校門の先は静かだ……", "talk_tense", ""},
		{"gate_hint", "1回目", "史郎", "怒り", "先に進んでみよう", "", ""},
		{"gate_hint", "2回目以降", "史郎", "", "今日はもう戻ろうか", "", ""},
	}

	out, err := readStory(rows)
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
func TestSideOnFirstLineAndMoves(t *testing.T) {
	rows := [][]string{
		{"id", "phase", "speaker", "text", "side", "bgm"},
		{"scene", "1回目", "A", "alone", "真ん中", ""},
		{"scene", "1回目", "B", "hi", "右", ""},
		{"scene", "1回目", "A", "again", "左", "talk_sad"},
		{"scene", "1回目", "A", "still", "左", ""},
		{"scene", "1回目", "C", "auto", "", ""},
		{"scene", "1回目", "C", "pinned", "右", ""},
	}

	out, err := readStory(rows)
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

func TestSkipsBlankRows(t *testing.T) {
	rows := [][]string{
		{"id", "text"},
		{"scene", "hi"},
		{"", ""},
	}
	out, err := readStory(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected the blank row to be skipped, got %+v", out)
	}
}

func TestRejectsBadPhase(t *testing.T) {
	rows := [][]string{
		{"id", "phase", "text"},
		{"scene", "climax", "hi"},
	}
	if _, err := readStory(rows); err == nil {
		t.Fatalf("expected an error for an invalid phase value")
	}
}

// The writer fills id and phase only where they change; blank cells
// continue the row above (phase resets to first on a new id).
func TestCarriesIDAndPhaseDown(t *testing.T) {
	rows := [][]string{
		{"id", "phase", "text"},
		{"a", "", "a1"},
		{"", "", "a2"},
		{"", "", ""}, // a separator row
		{"", "2回目以降", "ar1"},
		{"", "", "ar2"},
		{"b", "", "b1"},
		{"", "2回目以降", "br1"},
	}
	out, err := readStory(rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		got  *Talk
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

func TestAcceptsDropdownWords(t *testing.T) {
	out, err := readStory([][]string{
		{"id", "phase", "speaker", "expression", "side", "text", "bgm", "background"},
		{"a", "1回目", "史郎", "笑顔", "右", "やあ", "talk_sad(悲しい)", "黒背景(真っ黒)"},
		{"a", "", "ナレーション", "", "", "静かだ", "stop(曲を止める)", "map(マップに戻す)"},
		{"a", "", "花子さん", "驚き", "左", "誰？", "", ""},
		{"a", "", "村長", "怒り", "右", "おお", "", ""},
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
		if c.Speaker != SystemSpeaker {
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

	for _, bad := range [][]string{
		{"a", "", "史郎", "泣き", "", "x"}, {"a", "", "史郎", "", "上", "x"}, {"a", "", "", "", "左", "x"},
		// 番号や英語では書けない(まちがって別の意味にならず、エラーになる)。
		{"a", "first", "史郎", "", "", "x"}, {"a", "", "player1", "", "", "x"}, {"a", "", "boss1", "", "", "x"},
		{"a", "", "史郎", "2", "", "x"}, {"a", "", "史郎", "", "0", "x"},
	} {
		_, err := readStory([][]string{{"id", "phase", "speaker", "expression", "side", "text"}, bad})
		if err == nil || !strings.Contains(err.Error(), "2行目") {
			t.Errorf("%q: want an error naming row 2, got %v", bad, err)
		}
	}
}

func TestRejectsMissingColumns(t *testing.T) {
	rows := [][]string{{"speaker", "text"}}
	if _, err := readStory(rows); err == nil {
		t.Fatalf("expected an error when the id column is missing")
	}
}

func TestBossGroupsByPhase(t *testing.T) {
	rows := [][]string{
		{"phase", "speaker", "text", "bgm"},
		{"戦闘前", "史郎", "あれが噂のボスか...", "talk_tense"},
		{"戦闘前", "花子さん", "貴様...ここまで来るとはな", ""},
		{"撃破後", "花子さん", "馬鹿な...この俺が...", "talk_peaceful"},
		{"撃破後", "SYSTEM_COMMAND", "START_ENDING", ""},
	}

	out, err := readBoss(rows)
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

func TestBossRejectsBadPhase(t *testing.T) {
	for _, bad := range []string{"intro", "battle", "clear"} {
		if _, err := readBoss([][]string{{"phase", "text"}, {bad, "hi"}}); err == nil {
			t.Errorf("phase %q: 戦闘前 か 撃破後 でないのに、エラーにならない", bad)
		}
	}
}

func TestBossCarriesPhaseDown(t *testing.T) {
	out, err := readBoss([][]string{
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
	if _, err := readBoss([][]string{{"phase", "text"}, {"", "x"}}); err == nil {
		t.Error("a blank phase on the first line must be an error")
	}
}

func TestBossKeepsPlaceholderEmptyText(t *testing.T) {
	rows := [][]string{
		{"phase", "speaker", "text"},
		{"戦闘前", "人体模型", ""},
	}
	out, err := readBoss(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Battle == nil || len(out.Battle.Commands) != 1 {
		t.Fatalf("expected the placeholder empty-text row to be kept, got %+v", out.Battle)
	}
}

func TestBGMPerRow(t *testing.T) {
	rows := [][]string{
		{"id", "text", "bgm"},
		{"a", "one", "talk_tense"},
		{"a", "two", ""},
		{"a", "three", "stop"},
		{"a", "four", "talk_sad"},
	}
	out, err := readStory(rows)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, want := commandTexts(out["a"].First), "PLAY_BGM_talk_tense|one|two|STOP_BGM|three|PLAY_BGM_talk_sad|four"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// id も text も空の行に書いた曲・背景も、上の行の会話の続きとして入る。
func TestBGMAndBackgroundOnlyRows(t *testing.T) {
	story, err := readStory([][]string{
		{"id", "text", "bgm", "background"},
		{"a", "one", "", ""},
		{"", "", "stop", ""},
		{"", "", "", "bg_a"},
		{"", "two", "", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	boss, err := readBoss([][]string{
		{"phase", "text", "bgm", "background"},
		{"戦闘前", "one", "", ""},
		{"", "", "stop", ""},
		{"", "", "", "bg_a"},
		{"", "two", "", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []*Talk{story["a"].First, boss.Battle} {
		if got, want := commandTexts(d), "one|STOP_BGM||SET_BACKGROUND_bg_a||two"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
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
		story, err := readStory([][]string{{"id", "text"}, {"a", in}})
		if err != nil {
			t.Fatal(err)
		}
		if got := story["a"].First.Commands[0].Text; got != want {
			t.Errorf("story %q: got %q, want %q", in, got, want)
		}
		boss, err := readBoss([][]string{{"phase", "text"}, {"戦闘前", in}})
		if err != nil {
			t.Fatal(err)
		}
		if got := boss.Battle.Commands[0].Text; got != want {
			t.Errorf("boss %q: got %q, want %q", in, got, want)
		}
	}
	out, err := readStory([][]string{{"id", "speaker", "text"}, {"a", "SYSTEM_COMMAND", "X/Y"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := out["a"].First.Commands[0].Text; got != "X/Y" {
		t.Errorf("SYSTEM_COMMAND text changed to %q", got)
	}
}
