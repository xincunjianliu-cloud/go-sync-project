package main

import (
	"image"
	"image/draw"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

// imageInk は絵の、透明でない所(絵の左上が原点)。敵や味方を押したかの判定と、敵を選ぶ手の
// 位置に使う。GPUに送った後の画像から読み取ると画面が一瞬止まるので、読みこんだ
// ときに調べておく。
type imageInk struct {
	width  int
	pixels []uint64        // 1ピクセルに1ビット。透明でなければ1
	bounds image.Rectangle // 透明でない所を全部囲む四角
}

var imageInks = map[*ebiten.Image]imageInk{}

// newAssetImage は、読みこんだ画像pathをebiten.Imageにする。戦闘のキャラの絵なら、
// 透明でない所も調べる。
func newAssetImage(path string, src image.Image) *ebiten.Image {
	img := ebiten.NewImageFromImage(src)
	dir, name, _ := strings.Cut(strings.TrimPrefix(path, "assets/images/battle/"), "/")
	if (dir == "players" || dir == "enemies" || dir == "bosses") && !strings.Contains(name, "_icon") {
		imageInks[img] = findInk(src)
	}
	return img
}

func findInk(src image.Image) imageInk {
	var pix []byte
	var stride int
	switch src := src.(type) {
	case *image.RGBA:
		pix, stride = src.Pix, src.Stride
	case *image.NRGBA:
		pix, stride = src.Pix, src.Stride
	default:
		rgba := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
		draw.Draw(rgba, rgba.Rect, src, src.Bounds().Min, draw.Src)
		pix, stride = rgba.Pix, rgba.Stride
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	ink := imageInk{width: w, pixels: make([]uint64, (w*h+63)/64)}
	for y := range h {
		row := pix[y*stride:][:w*4]
		first, last := -1, -1
		for x := range w {
			if row[x*4+3] == 0 {
				continue
			}
			if first < 0 {
				first = x
			}
			last = x
			i := y*w + x
			ink.pixels[i/64] |= 1 << (i % 64)
		}
		if first >= 0 {
			ink.bounds = ink.bounds.Union(image.Rect(first, y, last+1, y+1))
		}
	}
	return ink
}

// inkBounds は絵の、透明でない所を囲む四角。何も描かれていないか、調べていない絵なら全体。
func inkBounds(img *ebiten.Image) image.Rectangle {
	if ink := imageInks[img]; !ink.bounds.Empty() {
		return ink.bounds
	}
	return image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy())
}

// inked は、絵のy行目の、fromXからtoXの手前までに、透明でない所があるか。
func inked(img *ebiten.Image, fromX, toX, y int) bool {
	ink, ok := imageInks[img]
	if !ok {
		return true
	}
	for i := y*ink.width + fromX; i < y*ink.width+toX; i++ {
		if ink.pixels[i/64]>>(i%64)&1 != 0 {
			return true
		}
	}
	return false
}
