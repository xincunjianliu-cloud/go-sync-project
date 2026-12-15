package main

import (
	"bytes"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// fillRect は非推奨になった ebitenutil.DrawRect の置き換え。
// float64座標のまま呼べるようにし、アンチエイリアス無しで塗りつぶす
// （ebitenutil.DrawRect と同じ見た目）。
func fillRect(dst *ebiten.Image, x, y, w, h float64, clr color.Color) {
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), clr, false)
}

// strokeRectInside は四角形rの内側に、太さwidthの枠線を描く。
func strokeRectInside(dst *ebiten.Image, r tapRect, width float64, clr color.Color) {
	fillRect(dst, r.x, r.y, r.w, width, clr)
	fillRect(dst, r.x, r.y+r.h-width, r.w, width, clr)
	fillRect(dst, r.x, r.y, width, r.h, clr)
	fillRect(dst, r.x+r.w-width, r.y, width, r.h, clr)
}

// drawText は文字列の左上を(x, y)に合わせ、clrの色で描く。
func drawText(dst *ebiten.Image, str string, face text.Face, x, y float64, clr color.Color) {
	drawTextAligned(dst, str, face, x, y, clr, text.AlignStart, text.AlignStart)
}

// drawTextAligned はdrawTextと同じだが、(x, y)に文字列のどこを合わせるかを
// 横(primary)と縦(secondary)で指定する。
func drawTextAligned(dst *ebiten.Image, str string, face text.Face, x, y float64, clr color.Color, primary, secondary text.Align) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(clr)
	op.PrimaryAlign = primary
	op.SecondaryAlign = secondary
	text.Draw(dst, str, face, op)
}

// drawGlyphs はtext.AppendGlyphsで並べた文字を(x, y)に描く。text.Drawで描くのと
// 同じ見た目だが、同じ文字列を何度も描くときに、並べる計算が1回で済む。
func drawGlyphs(dst *ebiten.Image, glyphs []text.Glyph, x, y float64, clr color.Color) {
	op := &ebiten.DrawImageOptions{}
	op.ColorScale.ScaleWithColor(clr)
	for i := range glyphs {
		g := &glyphs[i]
		if g.Image == nil {
			continue
		}
		op.GeoM.Reset()
		op.GeoM.Translate(g.X, g.Y)
		op.GeoM.Translate(x, y)
		dst.DrawImage(g.Image, op)
	}
}

// drawOutlinedGlyphs は上下左右にwidthずつずらした縁取りを付けて描く。
func drawOutlinedGlyphs(dst *ebiten.Image, glyphs []text.Glyph, x, y, width float64, fill, outline color.Color) {
	for _, d := range [4][2]float64{{-width, 0}, {width, 0}, {0, -width}, {0, width}} {
		drawGlyphs(dst, glyphs, x+d[0], y+d[1], outline)
	}
	drawGlyphs(dst, glyphs, x, y, fill)
}

// glyphsInkY は実際に描かれる部分の上端と下端を返す(何も描かれなければok=false)。
func glyphsInkY(glyphs []text.Glyph) (top, bottom float64, ok bool) {
	for i := range glyphs {
		g := &glyphs[i]
		if g.Image == nil {
			continue
		}
		gBottom := g.Y + float64(g.Image.Bounds().Dy())
		if !ok {
			top, bottom, ok = g.Y, gBottom, true
			continue
		}
		top, bottom = min(top, g.Y), max(bottom, gBottom)
	}
	return top, bottom, ok
}

// glyphInkCenter は drawText(dst, str, face, 0, 0, ...) で描いたときの、
// 文字の見えている部分の真ん中の位置を返す。
func glyphInkCenter(str string, face text.Face) (x, y float64) {
	glyphs := text.AppendGlyphs(nil, str, face, nil)
	first := true
	var minX, minY, maxX, maxY float64
	for i := range glyphs {
		g := &glyphs[i]
		if g.Image == nil {
			continue
		}
		b := g.Image.Bounds()
		x0, y0 := g.X, g.Y
		x1, y1 := x0+float64(b.Dx()), y0+float64(b.Dy())
		if first {
			minX, minY, maxX, maxY, first = x0, y0, x1, y1, false
			continue
		}
		minX, minY, maxX, maxY = min(minX, x0), min(minY, y0), max(maxX, x1), max(maxY, y1)
	}
	return (minX + maxX) / 2, (minY + maxY) / 2
}

// clipRows は、スクロールする一覧を描くための切り抜き。上端topから下端bottomの
// 外を切る。切るのはスクロールで隠れる上下だけで、左右は画面いっぱいのまま
// (手のカーソルなど、一覧の枠より横にはみ出す物を切らないため)。
func clipRows(screen *ebiten.Image, top, bottom float64) *ebiten.Image {
	b := screen.Bounds()
	return screen.SubImage(image.Rect(b.Min.X, int(top), b.Max.X, int(bottom))).(*ebiten.Image)
}

// whitePixel は図形を塗るための白い1ピクセル(にじまないよう周りも白)。
var whitePixel = func() *ebiten.Image {
	img := ebiten.NewImage(3, 3)
	img.WritePixels(bytes.Repeat([]byte{0xff}, 4*3*3))
	return img.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)
}()

// fillQuad は4つの角で囲んだ四角形を塗る(アンチエイリアス無し)。vector.FillPathと
// 違って描画先を切り替えないので、文字や画像とまとめて描ける。
func fillQuad(dst *ebiten.Image, corners [4][2]float64, clr color.Color) {
	r, g, b, a := clr.RGBA()
	var vs [4]ebiten.Vertex
	for i, c := range corners {
		vs[i] = ebiten.Vertex{
			DstX: float32(c[0]), DstY: float32(c[1]), SrcX: 1, SrcY: 1,
			ColorR: float32(r) / 0xffff, ColorG: float32(g) / 0xffff, ColorB: float32(b) / 0xffff, ColorA: float32(a) / 0xffff,
		}
	}
	dst.DrawTriangles(vs[:], quadIndices, whitePixel, &ebiten.DrawTrianglesOptions{
		ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha,
	})
}

var quadIndices = []uint16{0, 1, 2, 0, 2, 3}
