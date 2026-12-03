package main

import (
	"os"
	"testing"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const testFont = "../../assets/fonts/RocknRollOne-Regular.ttf"

func segments(t *testing.T, f *sfnt.Font, r rune) int {
	t.Helper()
	var buf sfnt.Buffer
	g, err := f.GlyphIndex(&buf, r)
	if err != nil {
		t.Fatal(err)
	}
	if g == 0 {
		t.Fatalf("「%c」の番号が無い", r)
	}
	segs, err := f.LoadGlyph(&buf, g, fixed.I(100), nil)
	if err != nil {
		t.Fatalf("「%c」: %v", r, err)
	}
	return len(segs)
}

// 使う文字の形は元と同じまま残り、使わない漢字の形だけが消える。
func TestSubset(t *testing.T) {
	data, err := os.ReadFile(testFont)
	if err != nil {
		t.Fatal(err)
	}
	keep := commonKanji()
	if len(keep) < 2900 || !keep['亜'] || !keep['腕'] || keep['鬱'] {
		t.Fatalf("第1水準の漢字が正しくない(%d字)", len(keep))
	}
	if err := addUsedKanji(keep, "../.."); err != nil {
		t.Fatal(err)
	}
	if !keep['艶'] { // スキル名「妖艶の舞」
		t.Error("ゲームのコードに出てくる漢字を拾えていない")
	}

	const dropped = '鬱'
	out, err := subset(data, func(r rune) bool { return r != dropped })
	if err != nil {
		t.Fatal(err)
	}
	before, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	after, err := sfnt.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range "あア亜艶0Aがパ、▼" {
		if a, b := segments(t, after, r), segments(t, before, r); a != b || a == 0 {
			t.Errorf("「%c」の形が変わった(%d -> %d)", r, b, a)
		}
	}
	if n := segments(t, after, dropped); n != 0 {
		t.Errorf("「%c」の形が残っている", dropped)
	}
	if sum := checksum(out); sum != 0xB1B0AFBA {
		t.Errorf("フォント全体のチェックサムが%08X", sum)
	}
}
