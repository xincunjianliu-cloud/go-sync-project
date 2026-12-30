package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"my-rpg/internal/storysheet"
)

const testScenarioCSV = `id,phase,speaker,text,bgm,background,battle
a,,,,talk_tense,黒背景,
,,史郎,……誰もいないのか,,,"スライム1,スライム2"
,,村長,まだだ,,,
,2回目以降,史郎,もう行こう,,,
`

// loadTestScenario は、CSVから読んだ会話(タブは chapter1 と boss_1)。
func loadTestScenario(t *testing.T, csv string) scenarioLoad {
	t.Helper()
	files := map[string]string{"1": csv, "b": "phase,speaker,text\n戦闘前,花子さん,来たね\n撃破後,花子さん,そんな\n"}
	sources := []storysheet.Source{{Name: "chapter1", URL: "1"}, {Name: "boss_1", URL: "b", Kind: "boss"}}
	names := storysheet.Names{Speakers: map[string]string{"史郎": "player1", "花子さん": "boss1"}, Enemies: builtinEnemyNames}
	tabs, err := storysheet.Load(sources, func(url string) ([]byte, error) { return []byte(files[url]), nil }, names)
	return scenarioLoad{tabs, err}
}

func testScenarioScene(t *testing.T) *ScenarioScene {
	t.Helper()
	g := gameWithFont(t)
	g.heavyAssetsReady = true
	s := &ScenarioScene{game: g}
	s.finishReload(loadTestScenario(t, testScenarioCSV))
	return s
}

// シートの会話が、タブごとに並ぶ。
func TestScenarioList(t *testing.T) {
	s := testScenarioScene(t)
	labels := func() (out []string) {
		for _, b := range s.buttons() {
			out = append(out, b.label)
		}
		return out
	}
	if got, want := labels(), []string{"シートを読み直す", "chapter1", "boss_1", "a 1回目", "a 2回目以降"}; !slices.Equal(got, want) {
		t.Errorf("一覧 = %q, want %q", got, want)
	}
	if hint, clr := s.hint(); hint != "立ち絵の無い名前: 村長" || clr != uiColorText {
		t.Errorf("説明 = %q", hint)
	}
	s.buttons()[2].action()
	if got := labels()[3:]; !slices.Equal(got, []string{BossNames[0] + " 戦闘前", BossNames[0] + " 撃破後"}) {
		t.Errorf("ボスのタブ = %q", got)
	}
}

// ゲームに出ないところがあれば、赤い字で知らせる。
func TestScenarioWarnsAboutMissingText(t *testing.T) {
	s := testScenarioScene(t)
	s.finishReload(loadTestScenario(t, "id,text\n,無い\na,"+strings.Repeat("あ", 90)+"\n,一/二/三\n,一/二\n"))
	want := "2行目は上にidが無いので入りません  2行に入りきらず、後ろが出ない行: 3・4"
	if hint, clr := s.hint(); hint != want || clr != uiColorDanger {
		t.Errorf("説明 = %q, want %q", hint, want)
	}
}

// 会話は最初から流れ、戦闘は始めずに文字で出して、終わると一覧へ戻る。
func TestScenarioPlay(t *testing.T) {
	s := testScenarioScene(t)
	f := &FieldScene{game: s.game, mapBGM: "map.mp3"}
	f.startDialogue(withoutBattles(s.tabs[0].talks[0].talk))
	p := &scenarioPlay{scene: s, field: f}
	if f.msgBackground != "黒背景" || f.currentBGM() != bgmByKey["talk_tense"] {
		t.Errorf("背景 %q, 曲 %q", f.msgBackground, f.currentBGM())
	}
	for _, want := range []string{"……誰もいないのか", "(ここで戦闘: スライム1・スライム2)", "まだだ"} {
		if next := p.Update(1.0 / 60); next != Scene(p) || f.msgTexts[f.msgIndex].Text != want {
			t.Fatalf("%q の所で %+v", want, f.msgTexts[f.msgIndex])
		}
		f.advanceMessage()
	}
	if next := p.Update(1.0 / 60); next != Scene(s) {
		t.Errorf("終わった後の画面 = %T", next)
	}
}

// 読み直すと、直したものが届いたか、まちがいがあるかが分かる。
func TestScenarioReload(t *testing.T) {
	s := testScenarioScene(t)
	if s.reflected || !strings.HasSuffix(s.status, "に読みました") {
		t.Errorf("最初: %q", s.status)
	}
	s.finishReload(loadTestScenario(t, testScenarioCSV))
	if s.reflected || !strings.HasSuffix(s.status, "前と同じです") {
		t.Errorf("同じシート: %q", s.status)
	}
	s.finishReload(loadTestScenario(t, strings.Replace(testScenarioCSV, "もう行こう", "帰ろう", 1)))
	if !s.reflected || !strings.HasSuffix(s.status, "反映されました!") {
		t.Errorf("直したシート: %q", s.status)
	}

	s.finishReload(loadTestScenario(t, strings.Replace(testScenarioCSV, "2回目以降", "3回目", 1)))
	if len(s.problems) != 1 || !strings.HasPrefix(s.problems[0], "chapter1 5行目: phase は") || s.reflected {
		t.Errorf("まちがいのあるシート: %q", s.problems)
	}
	s.buttons()[1].action() // 直さずに続ける
	if len(s.problems) > 0 || len(s.tabs[0].talks) != 1 {
		t.Errorf("続けられない: %q", s.problems)
	}
	s.finishReload(loadTestScenario(t, testScenarioCSV))
	if len(s.problems) > 0 || !s.reflected {
		t.Errorf("直した後: %q %q", s.problems, s.status)
	}
	s.finishReload(scenarioLoad{err: errors.New("offline")})
	if len(s.problems) != 1 || len(s.tabs[0].talks) != 2 {
		t.Error("通信に失敗すると、読んであった会話まで消える")
	}
}

// どの画面でも、ボタンの字がはみ出さず、ボタンどうしが重ならず、上の行も右上のボタンに
// かからない。
func TestScenarioScreensFit(t *testing.T) {
	s := testScenarioScene(t)
	face := s.game.FontFace(balFont)
	check := func(name string) {
		t.Helper()
		checkButtonsFit(t, name, s.game, s.buttons())
		if w := balStatusX("シナリオ", face) + text.Advance(s.status, face); w > balReloadRect.x-balGridGap {
			t.Errorf("%s: 「%s」が右上のボタンにかかる", name, s.status)
		}
	}
	// 本物のシートのタブが並び、会話もたくさんあるとき。
	csv := "id,text\n"
	for i := range 30 {
		csv += "chapter1-" + string(rune('a'+i)) + "," + strings.Repeat("長", 60) + "\n"
	}
	s.finishReload(loadTestScenario(t, csv))
	sources, _ := storysheet.ParseConfig(scenarioSheetConfig)
	for _, src := range sources {
		s.tabs = append(s.tabs, scenarioTab{name: src.Name})
	}
	for page := range 4 {
		s.tabPage, s.talkPage = page, page
		check("一覧")
	}
	s.finishReload(loadTestScenario(t, "text\n一\n"))
	check("まちがい")
}
