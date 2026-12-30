package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/sfnt"

	"my-rpg/internal/statsheet"
)

// gameWithFont は実際のフォントを読み込んだGameを返す。
func gameWithFont(t *testing.T) *Game {
	t.Helper()
	data, err := os.ReadFile(gameFontPath)
	if err != nil {
		t.Fatal(err)
	}
	src, err := newGameFontSource(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { clear(multiFaceCache) })
	clear(multiFaceCache)
	return &Game{fontSource: src}
}

// 1行の高さは、FontFaceに渡した大きさとほぼ同じになる。
func TestGameFontLineHeight(t *testing.T) {
	g := gameWithFont(t)
	for _, size := range []float64{14, 18, 20, 23, 50} {
		m := g.FontFace(size).Metrics()
		if math.Abs(m.HAscent+m.HDescent+m.HLineGap-size) > 0.8 {
			t.Errorf("大きさ%vの行の高さが%v", size, m.HAscent+m.HDescent+m.HLineGap)
		}
	}
}

func TestSetFontLineHeightRejectsBrokenData(t *testing.T) {
	for _, data := range [][]byte{nil, make([]byte, 11), []byte("\x00\x01\x00\x00\x00\xff\x00\x00\x00\x00\x00\x00head")} {
		if setFontLineHeight(data, 1, 1) == nil {
			t.Errorf("%qをフォントとして受け付けた", data)
		}
	}
}

// ゲームに出る文字(コードの文字列・会話・マップの文章)が、すべてフォントにある。
func TestGameFontHasAllCharacters(t *testing.T) {
	data, err := os.ReadFile(gameFontPath)
	if err != nil {
		t.Fatal(err)
	}
	f, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	triangles := triangleGlyphFace{}
	checked := map[rune]bool{}
	check := func(str, where string) {
		for _, r := range str {
			if checked[r] || r < ' ' || r == utf8.RuneError || triangles.isTriangle(r) {
				continue
			}
			checked[r] = true
			if g, err := f.GlyphIndex(&buf, r); err != nil || g == 0 {
				t.Errorf("「%c」(%U)がフォントに無い: %s", r, r, where)
			}
		}
	}

	files, _ := filepath.Glob("*.go")
	for _, p := range files {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
				if s, err := strconv.Unquote(l.Value); err == nil {
					check(s, p)
				}
			}
			return true
		})
	}

	var walk func(v any, where string)
	walk = func(v any, where string) {
		switch v := v.(type) {
		case string:
			check(v, where)
		case []any:
			for _, e := range v {
				walk(e, where)
			}
		case map[string]any:
			for _, e := range v {
				walk(e, where)
			}
		}
	}
	err = filepath.WalkDir("assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !slices.Contains([]string{".json", ".tmj"}, filepath.Ext(p)) {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			return err
		}
		walk(v, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(checked) < 500 {
		t.Errorf("調べた文字が%d種類しかない", len(checked))
	}
}

// HP・MPは4桁どうしでもバーの幅からはみ出さない。
func TestStatusValueFitsBlock(t *testing.T) {
	g := gameWithFont(t)
	w := text.Advance("9999", g.FontFace(statusValueFontSizeLarge)) + text.Advance(" / 9999", g.FontFace(statusValueFontSizeSmall))
	if right := statusValueOffsetX + w + 1; right > statusBlockW {
		t.Errorf("右端%.0fがバー(%v)からはみ出す", right, statusBlockW)
	}
}

// 会話の右上の「オート」「ログ」「スキップ」は、となりのアイコンにも画面の端にも付かない。
func TestMessageControlLabelsFit(t *testing.T) {
	g := gameWithFont(t)
	for i, c := range messageControls {
		limit := float64(gameWidth)
		if i+1 < len(messageControls) {
			limit = messageControls[i+1].x - ctrlIconR
		}
		right := c.x + ctrlIconR + ctrlIconLabelGap + text.Advance(c.label, g.FontFace(ctrlLabelFontSize))
		if right > limit-8 {
			t.Errorf("「%s」の右端%.0fが%.0fに近すぎる", c.label, right, limit)
		}
	}
}

// セーブ枠の日付は、同じ行の右にあるプレイ時間に付かない。
func TestSaveSlotTextFits(t *testing.T) {
	face := gameWithFont(t).FontFace(slotTextFontSize)
	playLeft := slotThumbOffsetX - slotTextThumbGap - text.Advance("999:59", face)
	if right := slotTextOffsetX + text.Advance("2026/12/30", face); right > playLeft-8 {
		t.Errorf("日付の右端%.0fがプレイ時間(%.0f)に近すぎる", right, playLeft)
	}
}

// 戦闘のアイテム一覧で、名前も個数も箱に収まり、スクロールバーに重ならない。
func TestBattleItemRowsFit(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(battleListFontSize)
	countFace := g.FontFace(battleSubItemCountFontSize)
	for _, itemCount := range []int{1, 20} {
		for _, i := range []int{0, 1} {
			cell := battleSubGrid.cellAt(itemCount, i, 0)
			box := battleRowBoxRect(cell)
			if battleRowCountRight(cell) > box.x+box.w-battleRowBoxBorderSel-3 {
				t.Error("個数が箱の右端に近すぎる")
			}
			// スクロールバーが出る数でも、個数が描画範囲の外に切れない。
			clip := battleSubGrid.clip(itemCount)
			if clip.x+clip.w < battleRowCountRight(cell) {
				t.Errorf("アイテム%d種類で個数が切れる", itemCount)
			}
			// 個数は右端をそろえて描く。3桁でも、名前の左端より右に収まる。
			nameX, _ := battleListNamePoint(cell)
			if left := battleRowCountRight(cell) - text.Advance("x999", countFace); left < nameX {
				t.Errorf("3桁の個数の左端%.1fが名前の左端%.1fより左に出る", left, nameX)
			}
			// 名前は縮めずに描くので、全角でItemNameMaxLen文字の名前が、箱の中に
			// 入る(個数は下の段)。
			longest := strings.Repeat("絆", statsheet.ItemNameMaxLen)
			if right := nameX + text.Advance(longest, face); right > box.x+box.w-4 {
				t.Errorf("アイテム一覧で%d文字の名前が箱からはみ出す(名前の右端%.1f)", statsheet.ItemNameMaxLen, right)
			}
		}
	}
	// スクロールで切れる位置は、最初の段の上端と最後の段の下端にそろう。
	clip := battleSubGrid.clip(20)
	first := battleSubGrid.cellAt(20, 0, 0)
	last := battleSubGrid.cellAt(20, battleSubGrid.visibleLines(20)*battleSubGrid.cols-1, 0)
	above, below := first.y-clip.y, clip.y+clip.h-(last.y+last.h)
	if math.Abs(above) > 1 || math.Abs(below) > 1 {
		t.Errorf("アイテム一覧の切れる位置が段とずれている(上%.1f、下%.1f)", above, below)
	}
	// 戦闘後の獲得アイテムでは、2桁の個数に重ならない。
	longest := strings.Repeat("絆", statsheet.ItemNameMaxLen)
	const gap = 2.0 // 名前と個数の間
	result := g.FontFace(resultItemsFontSize)
	if right := resultItemsNameX + text.Advance(longest, result); right > resultItemsCountX-text.Advance("x99", result)-gap {
		t.Errorf("獲得アイテムで%d文字の名前が個数に重なる(名前の右端%.1f)", statsheet.ItemNameMaxLen, right)
	}
	for _, def := range ItemDatabase {
		if n := utf8.RuneCountInString(def.Name); n > statsheet.ItemNameMaxLen {
			t.Errorf("「%s」は%d文字で、%d文字をこえている", def.Name, n, statsheet.ItemNameMaxLen)
		}
	}
}

// 会話の文章は2行まで画面に収まり、名前や「▼」、画面の右端に重ならない。
func TestMessageTextFits(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(msgFontSize)
	nameFace := g.FontFace(msgNameFontSize)
	m := face.Metrics()
	lineH := m.HAscent + m.HDescent
	if bottom := msgTextStartY + msgMaxLines*lineH + (msgMaxLines-1)*msgLineSpacingExtra; bottom > msgArrowY {
		t.Errorf("最後の行の下端%.0fが「▼」に重なる", bottom)
	}
	if nameBottom := msgNameY + lineH; nameBottom > msgTextStartY {
		t.Errorf("名前の下端%.0fが本文に重なる", nameBottom)
	}

	var walk func(v any, where string)
	walk = func(v any, where string) {
		switch v := v.(type) {
		case []any:
			for _, e := range v {
				walk(e, where)
			}
		case map[string]any:
			if name, ok := v["speaker"].(string); ok && name != systemSpeaker {
				// 名前は下線(window.pngのx=109〜311)の真ん中に揃えるので、下線の幅に収まること。
				if w := text.Advance(name, nameFace); w > 311-109 {
					t.Errorf("%s: 名前%qの幅%.0fが名前の下線の幅をこえる", where, name, w)
				}
			}
			if str, ok := v["text"].(string); ok && v["speaker"] != systemSpeaker {
				lines := wrapMapBubbleText(str, face, msgTextMaxWidth)
				if len(lines) > msgMaxLines {
					t.Errorf("%s: 折り返すと%d行になり、最後まで表示されない: %q", where, len(lines), str)
				}
				for _, line := range lines {
					if right := msgTextStartX + text.Advance(line, face); right > float64(gameWidth)-8 {
						t.Errorf("%s: 右端%.0fが画面の端に近すぎる: %q", where, right, line)
					}
				}
				checkLogEntryFits(t, where, str, g.FontFace(logTextFontSize))
			}
			for _, e := range v {
				walk(e, where)
			}
		}
	}
	files, _ := filepath.Glob("assets/dialogues/*.json")
	story, _ := filepath.Glob("assets/dialogues/story/*.json")
	for _, p := range append(files, story...) {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatal(err)
		}
		walk(v, p)
	}
}

// checkLogEntryFits は、会話の文章がログの箱に最後まで入り、ななめの右端から
// はみ出さないことを確かめる。箱(log_entry_box.png)の白い所の右端は、y=25で
// x=537、y=85でx=463。
func checkLogEntryFits(t *testing.T, where, str string, face text.Face) {
	t.Helper()
	const boxBottom = 87.0
	m := face.Metrics()
	lines := logEntryLines(str, face)
	if got, want := strings.Join(lines, ""), strings.ReplaceAll(str, "\n", ""); got != want {
		t.Errorf("%s: ログに最後まで表示されない: %q", where, got)
	}
	for i, line := range lines {
		bottom := logTextOffsetY + float64(i)*logLineHeight(len(lines)) + m.HAscent + m.HDescent
		if bottom > boxBottom {
			t.Errorf("%s: ログの%d行目の下端%.0fが箱からはみ出す", where, i+1, bottom)
		}
		edge := 537 - (bottom-25)*(537-463)/(85-25)
		if right := logTextOffsetX + text.Advance(line, face); right > edge {
			t.Errorf("%s: ログの%d行目の右端%.0fが箱(%.0f)からはみ出す: %q", where, i+1, right, edge, line)
		}
	}
}
