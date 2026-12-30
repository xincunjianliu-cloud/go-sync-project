package main

import (
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	ctrlIconR        = 12.0
	ctrlIconLabelGap = 6.0
	// ctrlRowY はアイコンと文字の縦の中心。
	ctrlRowY        = 18.0
	ctrlKeyHintGapY = 4.0

	ctrlLabelFontSize = 20.0
	ctrlIconTapMargin = 16.0
)

// messageControl は会話の右上のボタン。xはアイコンの中心(右の文字の長さに合わせて
// ある)、keyはPCのショートカット。
type messageControl struct {
	x          float64
	label, key string
}

var (
	msgAutoControl = messageControl{696, "オート", "A"}
	msgLogControl  = messageControl{788, "ログ", "L"}
	msgSkipControl = messageControl{864, "スキップ", "Ctrl"}

	messageControls = [...]messageControl{msgAutoControl, msgLogControl, msgSkipControl}
)

// rect はアイコンと文字の範囲。
func (c messageControl) rect(game *Game) tapRect {
	labelW := text.Advance(c.label, game.FontFace(ctrlLabelFontSize))
	return tapRect{x: c.x - ctrlIconR, y: ctrlRowY - ctrlIconR, w: ctrlIconR*2 + ctrlIconLabelGap + labelW, h: ctrlIconR * 2}
}

func (c messageControl) justPressed(game *Game) bool {
	return c.rect(game).justPressed(ctrlIconTapMargin)
}

// drawKeyHint はショートカットのキーを、アイコンと文字の真ん中の下に描く。
func (c messageControl) drawKeyHint(screen *ebiten.Image, game *Game) tapRect {
	r := c.rect(game)
	return drawKeyCap(screen, game, c.key, ctrlLabelFontSize, r.x+r.w/2, r.y+r.h+ctrlKeyHintGapY, keyHintColor(false, true), text.AlignCenter, text.AlignStart)
}

// msgControlPanelRect は右上のボタンの並び全体。ここを押しても会話は進まない。
func msgControlPanelRect() tapRect {
	x := msgAutoControl.x - ctrlIconR - ctrlIconTapMargin
	y := ctrlRowY - ctrlIconR - ctrlIconTapMargin
	bottom := ctrlRowY + ctrlIconR + ctrlKeyHintGapY + math.Round(ctrlLabelFontSize*keyCapHeightRatio)
	return tapRect{x: x, y: y, w: gameWidth - x, h: bottom - y}
}

// drawIconBackdrop はアイコンの後ろの四角を描く。
func drawIconBackdrop(screen *ebiten.Image, cx, cy float64) {
	drawUIBox(screen, tapRect{x: cx - ctrlIconR, y: cy - ctrlIconR, w: ctrlIconR * 2, h: ctrlIconR * 2}, false)
}

func fillTriPath(screen *ebiten.Image, col color.Color, pts [][2]float64) {
	var path vector.Path
	for _, p := range pts {
		path.LineTo(float32(p[0]), float32(p[1]))
	}
	path.Close()
	fillPath(screen, &path, col)
}

func drawAutoIcon(screen *ebiten.Image, cx, cy float64, active bool) {
	drawIconBackdrop(screen, cx, cy)
	if active {
		const (
			barW = ctrlIconR * 0.28
			barH = ctrlIconR * 1.1
			gap  = ctrlIconR * 0.3
		)
		vector.FillRect(screen, float32(cx-gap/2-barW), float32(cy-barH/2), barW, barH, uiColorText, true)
		vector.FillRect(screen, float32(cx+gap/2), float32(cy-barH/2), barW, barH, uiColorText, true)
		return
	}
	const s = ctrlIconR * 0.9
	fillTriPath(screen, uiColorText, [][2]float64{
		{cx - s*0.35, cy - s*0.5},
		{cx - s*0.35, cy + s*0.5},
		{cx + s*0.55, cy},
	})
}

func drawLogIcon(screen *ebiten.Image, cx, cy float64) {
	drawIconBackdrop(screen, cx, cy)
	const lineW = ctrlIconR * 0.95
	for _, dy := range []float64{-ctrlIconR * 0.35, 0, ctrlIconR * 0.35} {
		vector.FillCircle(screen, float32(cx-lineW*0.42), float32(cy+dy), 1.6, uiColorText, true)
		vector.StrokeLine(screen,
			float32(cx-lineW*0.22), float32(cy+dy),
			float32(cx+lineW*0.42), float32(cy+dy),
			2, uiColorText, true)
	}
}

func drawSkipIcon(screen *ebiten.Image, cx, cy float64) {
	drawIconBackdrop(screen, cx, cy)
	const s = ctrlIconR * 0.6
	for _, offsetX := range []float64{-s * 0.35, s * 0.55} {
		fillTriPath(screen, uiColorText, [][2]float64{
			{cx + offsetX - s*0.45, cy - s*0.55},
			{cx + offsetX - s*0.45, cy + s*0.55},
			{cx + offsetX + s*0.45, cy},
		})
	}
}

func isMessageAdvancePressed() bool {
	return isConfirmKeyboardPressed() || slices.ContainsFunc(justPressedTouchPoints(), func(p touchPoint) bool {
		return !msgControlPanelRect().contains(p)
	})
}

func drawMessageControlPanel(screen *ebiten.Image, game *Game, autoOn bool) {
	drawCached(screen, drawSlot{name: "会話の右上のボタン"}, msgControlPanelRect(), [2]bool{autoOn, game.MobileMode}, func(dst *ebiten.Image) {
		drawAutoIcon(dst, msgAutoControl.x, ctrlRowY, autoOn)
		drawLogIcon(dst, msgLogControl.x, ctrlRowY)
		drawSkipIcon(dst, msgSkipControl.x, ctrlRowY)
		for _, c := range messageControls {
			drawTextAligned(dst, c.label, game.FontFace(ctrlLabelFontSize), c.x+ctrlIconR+ctrlIconLabelGap, ctrlRowY, uiColorText, text.AlignStart, text.AlignCenter)
			if !game.MobileMode {
				c.drawKeyHint(dst, game)
			}
		}
	})
}
