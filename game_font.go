package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// gameFontPath はゲーム中のすべての文字に使うフォント。web/index.htmlの先読みと、
// .github/workflows/deploy-pages.ymlで使わない漢字を取り除く所にも同じパスがある。
const gameFontPath = "assets/fonts/RocknRollOne-Regular.ttf"

// fullFontPath は、公開するWeb版だけにある、漢字を減らす前のフォント(deploy-pages.yml)。
const fullFontPath = "assets/fonts/RocknRollOne-full.ttf"

// gameFontPaths は使うフォント。読めなければ次のものを使う。シナリオのお試しモードでは、
// シートに書いたばかりの漢字も出るように、漢字を減らす前のものにする。
func gameFontPaths() []string {
	if isWebBuild && scenarioMode {
		return []string{fullFontPath, gameFontPath}
	}
	return []string{gameFontPath}
}

func loadGameFont() (data []byte, err error) {
	for _, path := range gameFontPaths() {
		if data, err = loadAssetBytesCached(path); err == nil {
			break
		}
	}
	return data, err
}

const (
	// gameFontScale はFontFace(size)の文字を、sizeの何倍の大きさで描くか。
	// 画面の配置は横に細い書体(1文字がsizeの約2/3)に合わせて作られていて、
	// そのままの大きさだと、ほとんどの画面で文字がはみ出す。
	gameFontScale = 0.8

	// 1行の上端から文字の下線まで・下線から下端までの高さ(文字の大きさの千分率)。
	// gameFontScaleをかけて足すとちょうどsizeになり、漢字や数字がその真ん中に来る。
	// フォントにもともと書かれている値だと、行の間が空きすぎて下へずれる。
	gameFontAscent  = 945
	gameFontDescent = 305
)

// newGameFontSource はフォントのデータから、行の高さを上の値に直したものを作る。
func newGameFontSource(data []byte) (*text.GoTextFaceSource, error) {
	data = bytes.Clone(data)
	if err := setFontLineHeight(data, gameFontAscent, gameFontDescent); err != nil {
		return nil, err
	}
	return text.NewGoTextFaceSource(bytes.NewReader(data))
}

// setFontLineHeight はフォントのhhea表にある行の高さ(千分率)を書きかえる。
func setFontLineHeight(data []byte, ascent, descent int) error {
	be := binary.BigEndian
	find := func(tag string, size int) []byte {
		if len(data) < 12 {
			return nil
		}
		for i := range int(be.Uint16(data[4:])) {
			rec := 12 + 16*i
			if rec+16 > len(data) {
				return nil
			}
			if string(data[rec:rec+4]) != tag {
				continue
			}
			if off := int(be.Uint32(data[rec+8:])); off+size <= len(data) {
				return data[off : off+size]
			}
		}
		return nil
	}
	head, hhea := find("head", 54), find("hhea", 36)
	if head == nil || hhea == nil {
		return errors.New("フォントの表(head・hhea)が見つからない")
	}
	unitsPerEm := int(be.Uint16(head[18:]))
	be.PutUint16(hhea[4:], uint16(int16(ascent*unitsPerEm/1000)))
	be.PutUint16(hhea[6:], uint16(int16(-descent*unitsPerEm/1000)))
	be.PutUint16(hhea[8:], 0) // 行と行の間に足すすき間
	return nil
}

var multiFaceCache = map[float64]*text.MultiFace{}

// FontFace は1行の高さがほぼsizeになる文字を返す。「▶」「◀」「▼」「▲」だけは、フォントでは
// なくarrow_glyph.goの形で描く(MultiFaceは先に書いた方を優先する)。
func (g *Game) FontFace(size float64) text.Face {
	if f, ok := multiFaceCache[size]; ok {
		return f
	}
	// 大きさに端数があると、文字の間隔だけが切り上がって少し空いて見えるので、整数にする。
	base := &text.GoTextFace{Source: g.fontSource, Size: math.Round(size * gameFontScale)}
	mf, err := text.NewMultiFace(triangleFallbackFace(size), base)
	if err != nil {
		panic(err)
	}
	multiFaceCache[size] = mf
	return mf
}
