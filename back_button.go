package main

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	backBtnR            = 36.0
	backBtnMarginLeft   = 24.0
	backBtnMarginBottom = 52.0
	backBtnKeyGapY      = 4.0
	backBtnBorderWidth  = 4.0
)

func backBtnCenter() (cx, cy float64) {
	return backBtnMarginLeft + backBtnR, float64(gameHeight) - backBtnMarginBottom
}

func backBtnRect() (x, y, w, h float64) {
	cx, cy := backBtnCenter()
	size := backBtnR * 2
	return cx - backBtnR, cy - backBtnR, size, size
}

// isTouchBackPressed は左下の戻るボタンを押したか。ボタンを描いていない画面
// (戦闘など)で左下を押しても「戻る」にならないよう、直接は呼ばずに
// ボタンを描いている画面でisBackPressedを使う。
func isTouchBackPressed() bool {
	x, y, w, h := backBtnRect()
	for _, p := range justPressedTouchPoints() {
		if p.inRect(x, y, w, h) {
			return true
		}
	}
	return false
}

func drawBackButton(screen *ebiten.Image, game *Game) {
	cx, cy := backBtnCenter()
	x, y, w, h := backBtnRect()
	fillRect(screen, x, y, w, h, color.NRGBA{0, 0, 0, 170})
	vector.StrokeRect(screen, float32(x), float32(y), float32(w), float32(h), backBtnBorderWidth, color.White, false)

	s := backBtnR * 0.55
	fillTriPath(screen, color.White, [][2]float64{
		{cx - s, cy},
		{cx + s*0.3, cy - s},
		{cx + s*0.3, cy + s},
	})

	if !game.MobileMode {
		drawKeyCap(screen, game, "Esc", ctrlLabelFontSize, cx, cy-backBtnR-backBtnKeyGapY, keyHintColor(false, true), text.AlignCenter, text.AlignEnd)
	}
}
