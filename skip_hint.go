package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	skipHintRadius = 14.0
	skipHintMargin = 24.0
	// skipHintFontSize は「Ctrl」のキーと、右の「スキップ」の文字の大きさ。
	skipHintFontSize = 12.0
)

func skipHintCenter(game *Game) (cx, cy float64) {
	labelW := text.Advance("スキップ", game.FontFace(skipHintFontSize))
	return gameWidth - skipHintMargin - labelW - 8 - skipHintRadius, gameHeight - skipHintMargin
}

func drawSkipHint(screen *ebiten.Image, game *Game) {
	cx, cy := skipHintCenter(game)
	drawKeyCap(screen, game, "Ctrl", skipHintFontSize, cx, cy, uiColorText, text.AlignCenter, text.AlignCenter)

	drawTextAligned(screen, "スキップ", game.FontFace(skipHintFontSize), cx+skipHintRadius+8, cy, uiColorText, text.AlignStart, text.AlignCenter)
}

// isSkipHintJustPressed は「スキップ」を今押したか(画面の右端まで押せる)。
func isSkipHintJustPressed(game *Game) bool {
	cx, cy := skipHintCenter(game)
	x := cx - skipHintRadius - 8
	return tapRect{x: x, y: cy - skipHintRadius, w: gameWidth - x, h: skipHintRadius * 2}.justPressed(0)
}
