package main

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// pixelArtScale はドット絵を画面に描くときの倍率。味方の戦闘画像・立ち絵・
// ステータス画面の顔・敵(ボスも)・歩き画像・レバー・
// 宝箱・ブロック類・フィールドのボス・戦闘背景・会話の背景・マップのタイル(1マス16×16)は、画像を等倍(1ドット=1ピクセル)で保存し、描くときにこの倍率で
// 拡大する。2倍にして保存すると、見た目は同じままメモリを4倍使う。
// 対象は、世界の中のドット絵(キャラ・敵・背景・フィールドの物・タイル)だけ。アイコンや枠など
// 画面に重ねる部品と、ドット絵ではない絵は、画面に出す大きさで保存してそのまま描く。
// 絵ごとの大きさの一覧は docs/作業の手順.md の「絵を保存するとき」。
const pixelArtScale = 2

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

// fillPath はpathの中をclrで塗る(ふちはなめらか)。
func fillPath(dst *ebiten.Image, path *vector.Path, clr color.Color) {
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(clr)
	vector.FillPath(dst, path, nil, op)
}

// drawPixelBackground は、等倍(480×270)で保存した背景をpixelArtScale倍で画面全体に描く。
func drawPixelBackground(screen, bg *ebiten.Image) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(pixelArtScale, pixelArtScale)
	screen.DrawImage(bg, op)
}

// drawImageCentered は、画像の真ん中を(cx, cy)に合わせて、そのままの大きさで描く。
func drawImageCentered(dst, img *ebiten.Image, cx, cy float64) {
	if img == nil { // 読み込めなかったボスのアイコンなど
		return
	}
	b := img.Bounds()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(cx-float64(b.Dx())/2, cy-float64(b.Dy())/2)
	dst.DrawImage(img, op)
}

// drawUIBox は、共通の色の箱(地と、内側に太さ2の線)を描く。選んでいるときは
// 線を黄色にする。
func drawUIBox(dst *ebiten.Image, r tapRect, selected bool) {
	line := uiColorBoxLine
	if selected {
		line = uiColorSelect
	}
	fillRect(dst, r.x, r.y, r.w, r.h, uiColorBoxFill)
	strokeRectInside(dst, r, 2, line)
}

// drawText は文字列の左上を(x, y)に合わせ、clrの色で描く。
func drawText(dst *ebiten.Image, str string, face text.Face, x, y float64, clr color.Color) {
	drawTextAligned(dst, str, face, x, y, clr, text.AlignStart, text.AlignStart)
}

// drawTextAligned はdrawTextと同じだが、(x, y)に文字列のどこを合わせるかを
// 横(primary)と縦(secondary)で指定する。
func drawTextAligned(dst *ebiten.Image, str string, face text.Face, x, y float64, clr color.Color, primary, secondary text.Align) {
	drawTextFaded(dst, str, face, x, y, clr, 1, primary, secondary)
}

// drawTextFaded はdrawTextAlignedと同じだが、alpha(0〜1)の濃さで描く。
func drawTextFaded(dst *ebiten.Image, str string, face text.Face, x, y float64, clr color.Color, alpha float64, primary, secondary text.Align) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(clr)
	op.ColorScale.ScaleAlpha(float32(alpha))
	op.PrimaryAlign = primary
	op.SecondaryAlign = secondary
	text.Draw(dst, str, face, op)
}

// textHeight は、1行の文字の高さ。
func textHeight(face text.Face) float64 {
	m := face.Metrics()
	return m.HAscent + m.HDescent
}

// wrapText は、改行のある文章を、幅maxWに収まるように折り返す。
func wrapText(s string, face text.Face, maxW float64) []string {
	var lines []string
	for paragraph := range strings.SplitSeq(s, "\n") {
		lines = append(lines, wrapByWidth(paragraph, face, maxW)...)
	}
	return lines
}

type wrapKey struct {
	s    string
	face text.Face
	maxW float64
}

// wrapCache はwrapByWidthの結果。同じ文章を毎フレーム描くので、覚えておく。
var wrapCache = map[wrapKey][]string{}

// wrapByWidth は改行の無い文を、幅maxWに収まるように折り返す。句読点と閉じかっこは
// 行の頭に来ないよう、1文字だけなら幅をこえても前の行に残す。返した行は書き換えないこと。
func wrapByWidth(s string, face text.Face, maxW float64) []string {
	key := wrapKey{s, face, maxW}
	if lines, ok := wrapCache[key]; ok {
		return lines
	}
	var lines []string
	line := ""
	for _, r := range s {
		next := line + string(r)
		hang := strings.ContainsRune("、。」』", r) && text.Advance(line, face) <= maxW
		if line != "" && !hang && text.Advance(next, face) > maxW {
			lines = append(lines, line)
			next = string(r)
		}
		line = next
	}
	lines = append(lines, line)
	if len(wrapCache) >= 500 { // 1文字ずつ出す会話の途中の文も入るので、ため続けない
		clear(wrapCache)
	}
	wrapCache[key] = lines
	return lines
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

// glyphInkCenter は drawText(dst, str, face, 0, 0, ...) で1文字strを描いたときの、
// 見えている部分の真ん中の位置を返す。
func glyphInkCenter(str string, face text.Face) (x, y float64) {
	for _, g := range text.AppendGlyphs(nil, str, face, nil) {
		if g.Image != nil {
			b := g.Image.Bounds()
			return g.X + float64(b.Dx())/2, g.Y + float64(b.Dy())/2
		}
	}
	return 0, 0
}

// clipRows は、スクロールする一覧を描くための切り抜き。上端topから下端bottomの
// 外を切る。切るのはスクロールで隠れる上下だけで、左右は画面いっぱいのまま
// (手のカーソルなど、一覧の枠より横にはみ出す物を切らないため)。
func clipRows(screen *ebiten.Image, top, bottom float64) *ebiten.Image {
	b := screen.Bounds()
	return screen.SubImage(image.Rect(b.Min.X, int(top), b.Max.X, int(bottom))).(*ebiten.Image)
}

// drawSlot は、drawCachedで描く部分の名前。同じ物が並ぶときは番号iで分ける。
type drawSlot struct {
	name string
	i    int
}

// cachedDrawing は、drawCachedが使い回す絵と、それを描いたときの中身。
type cachedDrawing struct {
	img   *ebiten.Image
	state any
}

var cachedDrawings = map[drawSlot]cachedDrawing{}

// drawCached は、めったに変わらない部分を、stateが変わったときだけdrawで描き、あとは
// その絵を使い回す。縁取りの付いた数字やvector.FillPathの図形は、毎フレーム描くと
// スマホで重い。areaは画面の中の範囲で、drawには画面と同じ座標で描ける絵を渡す。
// 見た目を変えるものは、全部stateに入れること。
func drawCached(screen *ebiten.Image, slot drawSlot, area tapRect, state any, draw func(dst *ebiten.Image)) {
	r := image.Rect(int(math.Floor(area.x)), int(math.Floor(area.y)), int(math.Ceil(area.x+area.w)), int(math.Ceil(area.y+area.h)))
	c, ok := cachedDrawings[slot]
	if !ok || c.state != state || c.img.Bounds() != r {
		if ok && c.img.Bounds() == r {
			c.img.Clear()
		} else {
			c.img = ebiten.NewImageWithOptions(r, nil)
		}
		c.state = state
		draw(c.img)
		cachedDrawings[slot] = c
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
	screen.DrawImage(c.img, op)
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
	var vs [4]ebiten.Vertex
	for i, c := range corners {
		vs[i] = colorVertex(c[0], c[1], clr, 1)
	}
	drawColorTriangles(dst, vs[:], quadIndices)
}

var quadIndices = []uint16{0, 1, 2, 0, 2, 3}

// fillSlantedBar は、左右の辺が右上へ傾いた横長の平行四辺形を塗る。xは左下の角、
// wは横幅、slopeは1ピクセル上がるごとに右へずれる量。左右の辺は、横にslope+1
// ピクセルの幅で少しずつ薄くして、なめらかに見せる(fillQuadと同じくまとめて描ける)。
// 上下の辺はぼかさないので、yとhは整数にする。
func fillSlantedBar(dst *ebiten.Image, x, y, w, h, slope float64, clr color.Color) {
	soft := slope + 1
	inner1, inner2 := x+soft/2, x+w-soft/2
	// 幅がぼかす幅より細いときは、その分だけ全体を薄くする。
	if inner1 > inner2 {
		inner1, inner2 = inner2, inner1
	}
	peak := min(w/soft, 1)
	var vs [8]ebiten.Vertex
	for i, v := range [4]struct{ x, strength float64 }{{x - soft/2, 0}, {inner1, peak}, {inner2, peak}, {x + w + soft/2, 0}} {
		vs[i*2] = colorVertex(v.x+slope*h, y, clr, v.strength)
		vs[i*2+1] = colorVertex(v.x, y+h, clr, v.strength)
	}
	drawColorTriangles(dst, vs[:], slantedBarIndices)
}

var slantedBarIndices = []uint16{0, 1, 2, 1, 2, 3, 2, 3, 4, 3, 4, 5, 4, 5, 6, 5, 6, 7}

// colorVertex は、clrをstrength倍(0〜1)の濃さにした頂点を作る。
func colorVertex(x, y float64, clr color.Color, strength float64) ebiten.Vertex {
	r, g, b, a := clr.RGBA()
	k := float32(strength) / 0xffff
	return ebiten.Vertex{
		DstX: float32(x), DstY: float32(y), SrcX: 1, SrcY: 1,
		ColorR: float32(r) * k, ColorG: float32(g) * k, ColorB: float32(b) * k, ColorA: float32(a) * k,
	}
}

func drawColorTriangles(dst *ebiten.Image, vs []ebiten.Vertex, indices []uint16) {
	dst.DrawTriangles(vs, indices, whitePixel, &ebiten.DrawTrianglesOptions{
		ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha,
	})
}
