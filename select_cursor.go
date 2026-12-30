package main

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	xdraw "golang.org/x/image/draw"
)

// selectCursorPath は選択カーソル(手の絵)の画像。右を指す手を1枚だけ描く。
// 背景は透明。余白は読み込むときに自動で切り落とすので、あってもよい。
const selectCursorPath = "assets/images/common/cursor_hand.png"

// selectCursorHeightRatio は手の高さを、元の「▶」の三角形の高さの何倍にするか。
// 手は三角形より形が細かいので、大きめにしている。
// (戦闘で敵・味方を選ぶときの手は別で、battleTargetCursorHeight)
const selectCursorHeightRatio = 1.6

// selectCursorSrc は余白を切り落とした手の絵。起動時(タイトルロゴと同時)に
// 読み込む。読み込めなかったときはnilのままで、そのときは今までどおり「▶」を描く。
var selectCursorSrc image.Image

// selectCursorScaled は高さ(ピクセル)ごとに縮小した手の絵。ゲーム画面は
// 960×540と小さく、手は10〜20ピクセルほどで出るので、毎回GPUで縮めると
// 輪郭線が飛んでしまう。大きさごとに1回だけ、きれいに縮めたものを作っておく。
var selectCursorScaled = map[int]*ebiten.Image{}

// setSelectCursorImage は読み込んだ手の絵(等倍で保存したもの)を、まわりの透明な余白を
// 切り落として登録する。
func setSelectCursorImage(img image.Image) {
	selectCursorScaled = map[int]*ebiten.Image{}
	if img == nil {
		selectCursorSrc = nil
		return
	}
	selectCursorSrc = trimTransparent(img)
}

// trimTransparent は画像のまわりの、完全に透明な部分を切り落とす。
func trimTransparent(img image.Image) image.Image {
	b := img.Bounds()
	ink := image.Rectangle{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if ink.Empty() {
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, ink.Dx(), ink.Dy()))
	xdraw.Draw(dst, dst.Bounds(), img, ink.Min, xdraw.Src)
	return dst
}

// selectCursorImageForHeight は高さhに縮めた手の絵を返す(幅は縦横比のまま)。
func selectCursorImageForHeight(h int) *ebiten.Image {
	if img, ok := selectCursorScaled[h]; ok {
		return img
	}
	sb := selectCursorSrc.Bounds()
	w := max(1, int(math.Round(float64(sb.Dx())*float64(h)/float64(sb.Dy()))))
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), selectCursorSrc, sb, xdraw.Src, nil)
	img := ebiten.NewImageFromImage(dst)
	selectCursorScaled[h] = img
	return img
}

// drawSelectCursor は選択カーソルを、drawText(dst, "▶", face, x, y, clr) と同じ
// 場所に描く。
func drawSelectCursor(dst *ebiten.Image, face text.Face, x, y float64, clr color.Color) {
	drawSelectCursorAligned(dst, face, x, y, clr, text.AlignStart, text.AlignStart)
}

// drawSelectCursorAligned は選択カーソルを、
// drawTextAligned(dst, "▶", face, x, y, clr, primary, secondary) と同じ場所に描く。
// 手の指先を「▶」の先(右端)に、手の縦の真ん中を「▶」の縦の真ん中に合わせる。
// 文字の間隔は今までどおり「▶ 」の幅で決めてよい。手が「▶」より横に長い分は、
// 左にはみ出す。色はselectCursorTintを参照。
func drawSelectCursorAligned(dst *ebiten.Image, face text.Face, x, y float64, clr color.Color, primary, secondary text.Align) {
	if selectCursorSrc == nil {
		drawTextAligned(dst, "▶", face, x, y, clr, primary, secondary)
		return
	}
	tipX, centerY, triH, ok := selectCursorAnchor(face, x, y, primary, secondary)
	if !ok {
		return
	}
	drawSelectCursorHand(dst, tipX, centerY, int(math.Round(triH*selectCursorHeightRatio)), clr)
}

// selectCursorAnchor は drawTextAligned(dst, "▶", face, x, y, ...) で描いたときの、
// 「▶」の先(右端)の横位置・縦の真ん中・高さを返す。
func selectCursorAnchor(face text.Face, x, y float64, primary, secondary text.Align) (tipX, centerY, height float64, ok bool) {
	glyphs := text.AppendGlyphs(nil, "▶", face, &text.LayoutOptions{PrimaryAlign: primary, SecondaryAlign: secondary})
	for i := range glyphs {
		g := &glyphs[i]
		if g.Image == nil {
			continue
		}
		tb := g.Image.Bounds()
		return x + g.X + float64(tb.Dx()), y + g.Y + float64(tb.Dy())/2, float64(tb.Dy()), true
	}
	return 0, 0, 0, false
}

// drawSelectCursorHand は高さhの手を、指先(右端)をtipXに、縦の真ん中をcenterYに
// 合わせて描く。
func drawSelectCursorHand(dst *ebiten.Image, tipX, centerY float64, h int, clr color.Color) {
	img := selectCursorImageForHeight(max(1, h))
	ib := img.Bounds()
	op := &ebiten.DrawImageOptions{}
	// 縮めた絵を1ピクセルずつそのまま写すよう、位置は整数にそろえる。
	// 画面の左端で切れないよう、はみ出す分だけ右に寄せる。
	left := max(math.Round(tipX-float64(ib.Dx())), 0)
	op.GeoM.Translate(left, math.Round(centerY-float64(ib.Dy())/2))
	selectCursorTint(&op.ColorScale, clr)
	dst.DrawImage(img, op)
}

// selectCursorTint は手の絵にかける色を決める。手は描いた絵の色のまま出し、
// 色の明るさだけを使う。黄色や白のような明るい色(選択中・通常)はそのまま、
// 灰色(選べない)や暗くした色ならその分だけ暗く、半透明ならその分だけ薄くする。
func selectCursorTint(cs *ebiten.ColorScale, clr color.Color) {
	r, g, b, a := clr.RGBA()
	if a == 0 {
		cs.Scale(0, 0, 0, 0)
		return
	}
	alpha := float32(a) / 0xffff
	bright := float32(max(r, g, b)) / float32(a)
	cs.Scale(bright*alpha, bright*alpha, bright*alpha, alpha)
}
