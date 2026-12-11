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

	"github.com/hajimehoshi/ebiten/v2"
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
	for i, label := range []string{"オート", "ログ", "スキップ"} {
		limit := float64(gameWidth)
		if i+1 < len(ctrlIconX) {
			limit = ctrlIconXAt(i+1) - ctrlIconR
		}
		right := ctrlIconXAt(i) + ctrlIconR + ctrlIconLabelGap + text.Advance(label, g.FontFace(ctrlLabelFontSize))
		if right > limit-8 {
			t.Errorf("「%s」の右端%.0fが%.0fに近すぎる", label, right, limit)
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

// 戦闘のアイテム一覧で、個数がスクロールバーに重ならず、名前が個数に重ならない。
func TestBattleItemRowsFit(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(18)
	const panelW = 190
	if battleSubCountLocalX > panelW-battleItemScrollBarRightGap-scrollBarTrackWidth-4 {
		t.Error("個数がスクロールバーに近すぎる")
	}
	// スクロールバーが出る数でも、「▶」と個数が描画範囲の外に切れない。
	g.SkillPanelImg = ebiten.NewImage(panelW, 253)
	s := &BattleScene{game: g}
	windowX, windowY, _, _ := s.battleSubPanelOrigin()
	nameX, _ := battleSubPanelTextPoint(windowX, windowY, 0)
	for _, itemCount := range []int{1, 20} {
		clip := s.battleItemListClip(itemCount)
		if clip.x > nameX-text.Advance("▶ ", face) {
			t.Errorf("アイテム%d種類で「▶」が切れる", itemCount)
		}
		if clip.x+clip.w < windowX+battleSubCountLocalX {
			t.Errorf("アイテム%d種類で個数が切れる", itemCount)
		}
	}
	// スクロールで切れる位置は、最初の行の上と最後の行の下で同じだけ空ける。
	clip := s.battleItemListClip(20)
	_, firstY := battleSubPanelTextPoint(windowX, windowY, 0)
	_, lastY := battleSubPanelTextPoint(windowX, windowY, s.battleItemVisibleRows(20)-1)
	above, below := firstY-clip.y, clip.y+clip.h-(lastY+battleSubItemFontSize)
	if math.Abs(above-below) > 1 {
		t.Errorf("アイテム一覧の切れる位置が偏っている(上の余白%.1f、下の余白%.1f)", above, below)
	}
	// 1桁でも2桁でも「x」の位置がそろう。
	if one, two := itemCountOffsetX("x1", face), itemCountOffsetX("x88", face); one != two {
		t.Errorf("「x」の位置がそろわない(1桁%.1f、2桁%.1f)", one, two)
	}
	// 名前は縮めずに描くので、全角でItemNameMaxLen文字の名前が、2桁の個数に
	// 重ならずに入る(戦闘のアイテム一覧と、戦闘後の獲得アイテム)。
	longest := strings.Repeat("絆", statsheet.ItemNameMaxLen)
	if right := battleSubTextLocalX + text.Advance(longest, face); right > battleSubCountLocalX-itemCountOffsetX("x99", face)-battleSubItemCountGap {
		t.Errorf("アイテム一覧で%d文字の名前が個数に重なる(名前の右端%.1f)", statsheet.ItemNameMaxLen, right)
	}
	result := g.FontFace(resultItemsFontSize)
	if right := resultItemsNameX + text.Advance(longest, result); right > resultItemsCountX-text.Advance("x99", result)-battleSubItemCountGap {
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
	face := gameWithFont(t).FontFace(msgFontSize)
	m := face.Metrics()
	lineH := m.HAscent + m.HDescent
	if bottom := msgTextStartYRatio*float64(gameHeight) + msgMaxLines*lineH + (msgMaxLines-1)*msgLineSpacingExtra; bottom > msgArrowYRatio*float64(gameHeight) {
		t.Errorf("最後の行の下端%.0fが「▼」に重なる", bottom)
	}
	if nameBottom := msgNameYRatio*float64(gameHeight) + lineH; nameBottom > msgTextStartYRatio*float64(gameHeight) {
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
			if str, ok := v["text"].(string); ok && v["speaker"] != systemSpeaker {
				lines := wrapMapBubbleText(str, face, msgTextMaxWidth)
				if len(lines) > msgMaxLines {
					t.Errorf("%s: 折り返すと%d行になり、最後まで表示されない: %q", where, len(lines), str)
				}
				for _, line := range lines {
					if right := msgTextStartXRatio*float64(gameWidth) + text.Advance(line, face); right > float64(gameWidth)-8 {
						t.Errorf("%s: 右端%.0fが画面の端に近すぎる: %q", where, right, line)
					}
				}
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
