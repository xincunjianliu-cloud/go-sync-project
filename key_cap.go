package main

import (
	"image/color"
	"math"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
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
	// keyCapBorder は左・上・右の枠の太さ、keyCapBottomLine は下の枠の太さ。
	// 下を太くして、キーが浮き出ているように見せる。
	keyCapBorder     = 1.5
	keyCapBottomLine = 3.0
	// keyCapRadiusRatio は、角の丸みの半径をキーの高さの何倍にするか。
	keyCapRadiusRatio = 0.28
)

// keyCapFill はキーの中の色。どんな背景の上でも枠と文字が読めるよう、少し暗くする。
var keyCapFill = color.RGBA{0, 0, 0, 120}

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

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x, y)
	dst.DrawImage(keyCapImage(w, h, col), op)

	centerY := y + (keyCapBorder+h-keyCapBottomLine)/2
	drawTextAligned(dst, label, game.FontFace(size), x+w/2, centerY-keyCapInkCenter(game, label, size), col, text.AlignCenter, text.AlignStart)
	return tapRect{x: x, y: y, w: w, h: h}
}

// keyCapImageKey は keyCapImage のキャッシュのキー。
type keyCapImageKey struct {
	w, h int
	col  color.RGBA
}

// keyCapImageCache は、大きさと色ごとに一度だけ描いたキーの形(文字は無し)。
// 角を丸くするのに描画先を切り替える(vector.FillPath)ので、毎フレーム描かずに
// 画像として覚えておき、ほかの絵とまとめて描けるようにする。
var keyCapImageCache = map[keyCapImageKey]*ebiten.Image{}

// keyCapImage は、幅w・高さhで、枠の色がcolのキーの形。角の丸い枠(下だけ太い)の
// 内側を keyCapFill で塗る。
func keyCapImage(w, h float64, col color.Color) *ebiten.Image {
	k := keyCapImageKey{int(w), int(h), color.RGBAModel.Convert(col).(color.RGBA)}
	if img, ok := keyCapImageCache[k]; ok {
		return img
	}
	img := ebiten.NewImage(k.w, k.h)
	fw, fh := float32(k.w), float32(k.h)
	r := float32(math.Round(h * keyCapRadiusRatio))
	b, bottom := float32(keyCapBorder), float32(keyCapBottomLine)
	inner := roundRect{x: b, y: b, w: fw - b*2, h: fh - b - bottom, r: max(r-b, 1)}

	// 枠は外側の形から内側の形をくりぬいた輪。
	var ring vector.Path
	roundRect{w: fw, h: fh, r: r}.appendTo(&ring)
	inner.appendTo(&ring)
	var cs ebiten.ColorScale
	cs.ScaleWithColor(col)
	vector.FillPath(img, &ring, &vector.FillOptions{FillRule: vector.FillRuleEvenOdd}, &vector.DrawPathOptions{AntiAlias: true, ColorScale: cs})

	var face vector.Path
	inner.appendTo(&face)
	var fs ebiten.ColorScale
	fs.ScaleWithColor(keyCapFill)
	vector.FillPath(img, &face, &vector.FillOptions{}, &vector.DrawPathOptions{AntiAlias: true, ColorScale: fs})

	keyCapImageCache[k] = img
	return img
}

// roundRect は角の丸い四角(左上(x, y)、幅w・高さh、角の半径r)。
type roundRect struct{ x, y, w, h, r float32 }

// appendTo は、この形をpに足す(閉じた線1本)。
func (q roundRect) appendTo(p *vector.Path) {
	x, y, w, h, r := q.x, q.y, q.w, q.h, min(q.r, q.w/2, q.h/2)
	p.MoveTo(x+r, y)
	p.LineTo(x+w-r, y)
	p.ArcTo(x+w, y, x+w, y+r, r)
	p.LineTo(x+w, y+h-r)
	p.ArcTo(x+w, y+h, x+w-r, y+h, r)
	p.LineTo(x+r, y+h)
	p.ArcTo(x, y+h, x, y+h-r, r)
	p.LineTo(x, y+r)
	p.ArcTo(x, y, x+r, y, r)
	p.Close()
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
