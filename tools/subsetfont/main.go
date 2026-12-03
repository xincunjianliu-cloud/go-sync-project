// Command subsetfont はTrueTypeフォントから、ゲームで使わない漢字の形を取り除いて
// 上書きする。公開用にコピーしたフォントに対して、デプロイのたびに自動で行う
// (.github/workflows/deploy-pages.yml)。リポジトリの元のフォントは変えない。
//
//	go run ./tools/subsetfont web/assets/fonts/RocknRollOne-Regular.ttf
//
// 残すのは、漢字以外のすべてと、JIS第1水準の漢字(ふだん使う約3000字)と、
// ゲームのコード・会話・マップに出てくる漢字。セリフに難しい漢字を足しても、
// 次のデプロイで自動的に入る。
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"unicode"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/text/encoding/japanese"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("使い方: go run ./tools/subsetfont <フォントファイル>")
	}
	path := os.Args[1]
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	keep := commonKanji()
	if err := addUsedKanji(keep, "."); err != nil {
		log.Fatal(err)
	}
	out, err := subset(data, func(r rune) bool { return !unicode.Is(unicode.Han, r) || keep[r] })
	if err != nil {
		log.Fatalf("%s: %v", path, err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s: %d -> %d bytes\n", path, len(data), len(out))
}

// commonKanji はJIS第1水準の漢字(EUC-JPの0xB0〜0xCF区)を返す。
func commonKanji() map[rune]bool {
	keep := map[rune]bool{}
	dec := japanese.EUCJP.NewDecoder()
	for row := 0xB0; row <= 0xCF; row++ {
		for cell := 0xA1; cell <= 0xFE; cell++ {
			b, err := dec.Bytes([]byte{byte(row), byte(cell)})
			if err != nil {
				continue
			}
			for _, r := range string(b) {
				keep[r] = true
			}
		}
	}
	return keep
}

var (
	textExts      = []string{".go", ".json", ".tmj", ".tsx"}
	unicodeEscape = regexp.MustCompile(`\\u([0-9a-fA-F]{4})`)
)

// addUsedKanji はdirのゲームのコードと、assetsの会話・マップなどに出てくる漢字を
// keepに足す。Tiledは文字を\uXXXXの形で保存するので、それも読む。
func addUsedKanji(keep map[rune]bool, dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			if name := d.Name(); rel != "." && (name[0] == '.' || name == "web" || name == "tools") {
				return filepath.SkipDir
			}
			return nil
		}
		if !slices.Contains(textExts, filepath.Ext(p)) {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, r := range string(data) {
			if unicode.Is(unicode.Han, r) {
				keep[r] = true
			}
		}
		for _, m := range unicodeEscape.FindAllSubmatch(data, -1) {
			v, _ := strconv.ParseUint(string(m[1]), 16, 32)
			if unicode.Is(unicode.Han, rune(v)) {
				keep[rune(v)] = true
			}
		}
		return nil
	})
}

type table struct {
	tag  string
	data []byte
}

// subset はkeepがfalseを返す文字の形(glyfの中身)を空にしたフォントを返す。
// 文字の番号は変えないので、ほかの表はそのまま使える。
func subset(font []byte, keep func(rune) bool) ([]byte, error) {
	be := binary.BigEndian
	f, err := sfnt.Parse(font)
	if err != nil {
		return nil, err
	}
	var tables []table
	var glyf, loca, head *table
	for i := range int(be.Uint16(font[4:])) {
		rec := font[12+16*i:]
		off, n := be.Uint32(rec[8:]), be.Uint32(rec[12:])
		tables = append(tables, table{string(rec[:4]), slices.Clone(font[off : off+n])})
	}
	for i := range tables {
		switch t := &tables[i]; t.tag {
		case "glyf":
			glyf = t
		case "loca":
			loca = t
		case "head":
			head = t
		}
	}
	if glyf == nil || loca == nil || head == nil {
		return nil, errors.New("TrueType形式(glyf)のフォントではない")
	}

	n := f.NumGlyphs()
	offsets := make([]uint32, n+1)
	for i := range offsets {
		if be.Uint16(head.data[50:]) == 0 {
			offsets[i] = uint32(be.Uint16(loca.data[2*i:])) * 2
		} else {
			offsets[i] = be.Uint32(loca.data[4*i:])
		}
	}

	// 落とす文字だけが使っている番号を探す。ほかの文字と形を共有していたり、
	// 部品として使われていたりする番号は残す。
	dropped, needed := make([]bool, n), make([]bool, n)
	var buf sfnt.Buffer
	for r := rune(0x20); r <= 0x3FFFF; r++ {
		g, err := f.GlyphIndex(&buf, r)
		if err != nil {
			return nil, err
		}
		if keep(r) {
			needed[g] = true
		} else {
			dropped[g] = true
		}
	}
	var markParts func(g int)
	markParts = func(g int) {
		for _, part := range components(glyf.data[offsets[g]:offsets[g+1]]) {
			if !needed[part] {
				needed[part] = true
				markParts(part)
			}
		}
	}
	for g := range n {
		if needed[g] || !dropped[g] {
			needed[g] = true
			markParts(g)
		}
	}

	var newGlyf []byte
	newLoca := make([]byte, 0, 4*(n+1))
	for g := range n {
		newLoca = be.AppendUint32(newLoca, uint32(len(newGlyf)))
		if needed[g] {
			newGlyf = append(newGlyf, glyf.data[offsets[g]:offsets[g+1]]...)
			for len(newGlyf)%4 != 0 {
				newGlyf = append(newGlyf, 0)
			}
		}
	}
	newLoca = be.AppendUint32(newLoca, uint32(len(newGlyf)))
	glyf.data, loca.data = newGlyf, newLoca
	be.PutUint16(head.data[50:], 1) // locaは4バイトずつ
	return assemble(font[:12], tables), nil
}

// components は、ほかの文字の組み合わせでできた文字の部品の番号を返す。
func components(g []byte) []int {
	be := binary.BigEndian
	if len(g) < 10 || int16(be.Uint16(g)) >= 0 {
		return nil
	}
	var parts []int
	for p := 10; ; {
		flags := be.Uint16(g[p:])
		parts = append(parts, int(be.Uint16(g[p+2:])))
		p += 6
		if flags&0x0001 != 0 { // ARG_1_AND_2_ARE_WORDS
			p += 2
		}
		switch {
		case flags&0x0008 != 0: // WE_HAVE_A_SCALE
			p += 2
		case flags&0x0040 != 0: // WE_HAVE_AN_X_AND_Y_SCALE
			p += 4
		case flags&0x0080 != 0: // WE_HAVE_A_TWO_BY_TWO
			p += 8
		}
		if flags&0x0020 == 0 { // MORE_COMPONENTS
			return parts
		}
	}
}

// assemble は表をつなげて、チェックサムを付け直したフォントにする。
func assemble(header []byte, tables []table) []byte {
	be := binary.BigEndian
	out := slices.Clone(header)
	out = append(out, make([]byte, 16*len(tables))...)
	headOff := 0
	for i, t := range tables {
		if t.tag == "head" {
			headOff = len(out)
			be.PutUint32(t.data[8:], 0)
		}
		rec := out[12+16*i:]
		copy(rec, t.tag)
		be.PutUint32(rec[4:], checksum(t.data))
		be.PutUint32(rec[8:], uint32(len(out)))
		be.PutUint32(rec[12:], uint32(len(t.data)))
		out = append(out, t.data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	be.PutUint32(out[headOff+8:], 0xB1B0AFBA-checksum(out))
	return out
}

func checksum(b []byte) uint32 {
	var sum uint32
	for i := 0; i < len(b); i += 4 {
		var w [4]byte
		copy(w[:], b[i:])
		sum += binary.BigEndian.Uint32(w[:])
	}
	return sum
}
