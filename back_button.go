package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	backBtnR           = 36.0
	backBtnCX          = 60.0
	backBtnCY          = gameHeight - 52.0
	backBtnKeyGapY     = 4.0
	backBtnBorderWidth = 4.0
)

var backBtnRect = tapRect{x: backBtnCX - backBtnR, y: backBtnCY - backBtnR, w: backBtnR * 2, h: backBtnR * 2}

// isTouchBackPressed は左下の戻るボタンを押したか。ボタンを描いていない画面
// (戦闘など)で左下を押しても「戻る」にならないよう、直接は呼ばずに
// ボタンを描いている画面でisBackPressedを使う。
func isTouchBackPressed() bool { return backBtnRect.justPressed(0) }

func drawBackButton(screen *ebiten.Image, game *Game) {
	r := backBtnRect
	// 線の外側の半分と、上のEscのキーの分だけ広げる。
	area := tapRect{x: r.x - backBtnBorderWidth, y: r.y - 40, w: r.w + backBtnBorderWidth*2, h: r.h + 40 + backBtnBorderWidth}
	drawCached(screen, drawSlot{name: "戻るボタン"}, area, game.MobileMode, func(dst *ebiten.Image) {
		fillRect(dst, r.x, r.y, r.w, r.h, uiColorBoxFill)
		vector.StrokeRect(dst, float32(r.x), float32(r.y), float32(r.w), float32(r.h), backBtnBorderWidth, uiColorBoxLine, false)

		const s = backBtnR * 0.55
		fillTriPath(dst, uiColorText, [][2]float64{
			{backBtnCX - s, backBtnCY},
			{backBtnCX + s*0.3, backBtnCY - s},
			{backBtnCX + s*0.3, backBtnCY + s},
		})

		if !game.MobileMode {
			drawKeyCap(dst, game, "Esc", ctrlLabelFontSize, backBtnCX, r.y-backBtnKeyGapY, keyHintColor(false, true), text.AlignCenter, text.AlignEnd)
		}
	})
}
