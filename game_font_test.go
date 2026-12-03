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

// セーブ枠の日時は右の画像に、場所の名前は枠の中に収まる。
func TestSaveSlotTextFits(t *testing.T) {
	face := gameWithFont(t).FontFace(slotTextFontSize)
	if right := slotTextOffsetX + text.Advance("2026/12/30 20:00:00", face); right > slotThumbOffsetX-8 {
		t.Errorf("日時の右端%.0fが画像(%.0f)に近すぎる", right, slotThumbOffsetX)
	}
	playLeft := slotThumbOffsetX - slotTextThumbGap - text.Advance("999:59", face)
	if right := slotTextOffsetX + text.Advance("Lv 99", face); right > playLeft-8 {
		t.Errorf("Lvの右端%.0fがプレイ時間(%.0f)に近すぎる", right, playLeft)
	}
}

// 戦闘のアイテム一覧で、個数がスクロールバーに重ならず、名前が細くなりすぎない。
func TestBattleItemRowsFit(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(18)
	const panelW = 190
	if battleSubCountLocalX > panelW-battleItemScrollBarRightGap-scrollBarTrackWidth-4 {
		t.Error("個数がスクロールバーに近すぎる")
	}
	for _, def := range ItemDatabase {
		// 縮めすぎると読めないので、7割より細くなる名前は付けられない。
		if scale := battleItemNameScaleX(def.Name, "x99", face); scale < 0.7 {
			t.Errorf("「%s」は長すぎて%.2f倍に縮む", def.Name, scale)
		}
	}
}
