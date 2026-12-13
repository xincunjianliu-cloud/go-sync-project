package main

import (
	"image/color"
	"math"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// キーボードのショートカットの表示(コマンドの数字、「全体」の→、「全快」のH、
// Esc・M・A・L・Ctrlなど)は、ゲーム中どこでも drawKeyCap で、キーボードの
// キーのような四角(キーキャップ)に入れて描く。文字と枠の色は keyHintColor の
// ルールに従う(呼ぶ側で決めて渡す)。

const (
	// keyCapHeightRatio は、キーの高さを文字の大きさの何倍にするか。
	keyCapHeightRatio = 1.1
	// keyCapPadRatio は、2文字以上の名前(Esc・Ctrl)の左右にあける余白
	// (両側の合計)を文字の大きさの何倍にするか。1文字のキー(M・H・数字・→)は、
	// 高さと同じ幅の正方形にする。
	keyCapPadRatio = 0.6
	// keyCapBottomLine は下の線の太さ。ほかの3辺(1ピクセル)より太くして、
	// キーが浮き出ているように見せる。
	keyCapBottomLine = 2.0
)

// keyCapFill はキーの中の色。どんな背景の上でも枠と文字が読めるよう、少し暗くする。
var keyCapFill = color.RGBA{0, 0, 0, 110}

// keyCapSize は、大きさsizeの文字でlabelを入れたキーの幅と高さ。
func keyCapSize(game *Game, label string, size float64) (w, h float64) {
	h = math.Round(size * keyCapHeightRatio)
	adv := text.Advance(label, game.FontFace(size))
	if utf8.RuneCountInString(label) == 1 {
		return max(h, math.Round(adv+4)), h
	}
	return max(h, math.Round(adv+size*keyCapPadRatio)), h
}

// keyCapInkKey は keyCapInkCenter のキャッシュのキー。
type keyCapInkKey struct {
	label string
	size  float64
}

// keyCapInkCache は、文字の見えている部分の縦の真ん中(text.Drawに渡すyから
// のずれ)。毎フレーム文字の形を並べ直さないよう、文字と大きさごとに覚えておく。
var keyCapInkCache = map[keyCapInkKey]float64{}

func keyCapInkCenter(game *Game, label string, size float64) float64 {
	k := keyCapInkKey{label, size}
	if y, ok := keyCapInkCache[k]; ok {
		return y
	}
	y := textInkCenterY(label, game.FontFace(size))
	keyCapInkCache[k] = y
	return y
}

// drawKeyCap は、キーの名前labelを、キーボードのキーのような四角に入れて描き、
// その四角を返す。(x, y)に四角のどこを合わせるかは、drawTextAlignedと同じく
// 横(primary)と縦(secondary)で指定する。文字は四角の真ん中(下の太い線の
// 分だけ上)に置く。colは枠と文字の色(keyHintColorで決めたもの)。
func drawKeyCap(dst *ebiten.Image, game *Game, label string, size, x, y float64, col color.Color, primary, secondary text.Align) tapRect {
	w, h := keyCapSize(game, label, size)
	x, y = math.Round(alignedStart(x, w, primary)), math.Round(alignedStart(y, h, secondary))

	fillRect(dst, x+1, y+1, w-2, h-1-keyCapBottomLine, keyCapFill)
	// 角は1ピクセル落として、少し丸く見せる。
	fillRect(dst, x+1, y, w-2, 1, col)
	fillRect(dst, x+1, y+h-keyCapBottomLine, w-2, keyCapBottomLine, col)
	fillRect(dst, x, y+1, 1, h-1-keyCapBottomLine, col)
	fillRect(dst, x+w-1, y+1, 1, h-1-keyCapBottomLine, col)

	centerY := y + (h-keyCapBottomLine+1)/2
	drawTextAligned(dst, label, game.FontFace(size), x+w/2, centerY-keyCapInkCenter(game, label, size), col, text.AlignCenter, text.AlignStart)
	return tapRect{x: x, y: y, w: w, h: h}
}

// alignedStart は、長さlengthのものの、alignでposに合わせたときの始まりの位置。
func alignedStart(pos, length float64, align text.Align) float64 {
	switch align {
	case text.AlignCenter:
		return pos - length/2
	case text.AlignEnd:
		return pos - length
	}
	return pos
}

// keyLabelGapX は、名前の左に出すキーの右端から名前の左端まで(戦闘のコマンド、
// 「全体」、「全快」で共通)。
const keyLabelGapX = 6.0

// keyedLabelWidth は、drawKeyedLabelで並べる「キー・名前」の幅。キーを出さない
// とき(showKeyでないか、スマホ)は名前だけの幅。
func keyedLabelWidth(game *Game, key string, keySize float64, label string, labelSize float64, showKey bool) float64 {
	w := text.Advance(label, game.FontFace(labelSize))
	if showKey && !game.MobileMode {
		keyW, _ := keyCapSize(game, key, keySize)
		w += keyW + keyLabelGapX
	}
	return w
}

// drawKeyedLabel は、左端leftから、縦の真ん中をcenterYにそろえて、PCでshowKeyの
// ときはキーkeyを、その右に名前labelを並べる(スマホやshowKeyでないときは
// 名前だけ)。箱の真ん中に置くときは、keyedLabelWidthの半分だけ左から始める。
// キーと名前は同じ色col(keyHintColorのルール)。
func drawKeyedLabel(dst *ebiten.Image, game *Game, key string, keySize float64, label string, labelSize, left, centerY float64, col color.Color, showKey bool) {
	x := left
	if showKey && !game.MobileMode {
		r := drawKeyCap(dst, game, key, keySize, x, centerY, col, text.AlignStart, text.AlignCenter)
		x = r.x + r.w + keyLabelGapX
	}
	face := game.FontFace(labelSize)
	drawTextAligned(dst, label, face, x, centerY-textInkCenterY(label, face), col, text.AlignStart, text.AlignStart)
}
