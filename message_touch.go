package main

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	ctrlIconR        = 12.0
	ctrlIconLabelGap = 6.0
	// ctrlIconBorderWidth はアイコンを囲む白い線の太さ。
	ctrlIconBorderWidth = 2.0
	ctrlMarginTop       = 18.0
	ctrlKeyHintGapY     = 4.0

	ctrlLabelFontSize = 20.0
	ctrlIconTapMargin = 16.0
)

func ctrlRowY() float64 {
	return ctrlMarginTop
}

// ctrlIconX はオート・ログ・スキップのアイコンの中心。右の文字の長さに合わせてある。
var ctrlIconX = [...]float64{696, 788, 864}

func ctrlIconXAt(index int) float64 {
	return ctrlIconX[index]
}

func msgControlPanelRect() (x, y, w, h float64) {
	x = ctrlIconXAt(0) - ctrlIconR - ctrlIconTapMargin
	y = ctrlRowY() - ctrlIconR - ctrlIconTapMargin
	bottom := ctrlRowY() + ctrlIconR + ctrlKeyHintGapY + math.Round(ctrlLabelFontSize*keyCapHeightRatio)
	w = float64(gameWidth) - x
	h = bottom - y
	return
}

// drawIconBackdrop はアイコンの後ろの、白い線で囲んだ四角を描く。線は四角の内側に引く。
func drawIconBackdrop(screen *ebiten.Image, cx, cy, r float64) {
	fillRect(screen, cx-r, cy-r, r*2, r*2, color.NRGBA{0, 0, 0, 150})
	const b = ctrlIconBorderWidth
	vector.StrokeRect(screen, float32(cx-r+b/2), float32(cy-r+b/2), float32(r*2-b), float32(r*2-b), b, color.White, false)
}

func fillTriPath(screen *ebiten.Image, col color.Color, pts [][2]float64) {
	var path vector.Path
	for i, p := range pts {
		if i == 0 {
			path.MoveTo(float32(p[0]), float32(p[1]))
		} else {
			path.LineTo(float32(p[0]), float32(p[1]))
		}
	}
	path.Close()
	var cs ebiten.ColorScale
	cs.ScaleWithColor(col)
	vector.FillPath(screen, &path, &vector.FillOptions{}, &vector.DrawPathOptions{AntiAlias: true, ColorScale: cs})
}

func drawAutoIcon(screen *ebiten.Image, cx, cy, r float64, active bool) {
	drawIconBackdrop(screen, cx, cy, r)
	if active {
		barW := r * 0.28
		barH := r * 1.1
		gap := r * 0.3
		vector.FillRect(screen, float32(cx-gap/2-barW), float32(cy-barH/2), float32(barW), float32(barH), color.White, true)
		vector.FillRect(screen, float32(cx+gap/2), float32(cy-barH/2), float32(barW), float32(barH), color.White, true)
		return
	}
	s := r * 0.9
	fillTriPath(screen, color.White, [][2]float64{
		{cx - s*0.35, cy - s*0.5},
		{cx - s*0.35, cy + s*0.5},
		{cx + s*0.55, cy},
	})
}

func drawLogIcon(screen *ebiten.Image, cx, cy, r float64) {
	drawIconBackdrop(screen, cx, cy, r)
	lineW := r * 0.95
	for _, dy := range []float64{-r * 0.35, 0, r * 0.35} {
		vector.FillCircle(screen, float32(cx-lineW*0.42), float32(cy+dy), 1.6, color.White, true)
		vector.StrokeLine(screen,
			float32(cx-lineW*0.22), float32(cy+dy),
			float32(cx+lineW*0.42), float32(cy+dy),
			2, color.White, true)
	}
}

func drawSkipIcon(screen *ebiten.Image, cx, cy, r float64) {
	drawIconBackdrop(screen, cx, cy, r)
	s := r * 0.6
	for _, offsetX := range []float64{-s * 0.35, s * 0.55} {
		fillTriPath(screen, color.White, [][2]float64{
			{cx + offsetX - s*0.45, cy - s*0.55},
			{cx + offsetX - s*0.45, cy + s*0.55},
			{cx + offsetX + s*0.45, cy},
		})
	}
}

func ctrlIconHitRect(game *Game, cx, cy float64, label string, margin float64) (x, y, w, h float64) {
	labelW := text.Advance(label, game.FontFace(ctrlLabelFontSize))
	x = cx - ctrlIconR - margin
	y = cy - ctrlIconR - margin
	w = ctrlIconR + ctrlIconLabelGap + labelW + ctrlIconR + margin*2
	h = ctrlIconR*2 + margin*2
	return
}

func isAutoIconJustPressed(game *Game) bool {
	touches, mouse := justPressedTouchAndMousePoints()
	return ctrlIconHit(game, 0, "オート", touches, mouse)
}

func isLogIconJustPressed(game *Game) bool {
	touches, mouse := justPressedTouchAndMousePoints()
	return ctrlIconHit(game, 1, "ログ", touches, mouse)
}

func isSkipIconJustPressed(game *Game) bool {
	touches, mouse := justPressedTouchAndMousePoints()
	return ctrlIconHit(game, 2, "スキップ", touches, mouse)
}

func ctrlIconHit(game *Game, index int, label string, touches, mouse []touchPoint) bool {
	cx, cy := ctrlIconXAt(index), ctrlRowY()
	tx, ty, tw, th := ctrlIconHitRect(game, cx, cy, label, ctrlIconTapMargin)
	for _, p := range touches {
		if p.inRect(tx, ty, tw, th) {
			return true
		}
	}
	mx, my, mw, mh := ctrlIconHitRect(game, cx, cy, label, 0)
	for _, p := range mouse {
		if p.inRect(mx, my, mw, mh) {
			return true
		}
	}
	return false
}

func isMessageAdvancePressed() bool {
	enter := !isAltKeyDown() && (inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter))
	if enter ||
		inpututil.IsKeyJustPressed(ebiten.KeySpace) ||
		inpututil.IsKeyJustPressed(ebiten.KeyZ) {
		return true
	}

	px, py, pw, ph := msgControlPanelRect()
	for _, p := range justPressedTouchPoints() {
		if p.inRect(px, py, pw, ph) {
			continue
		}
		return true
	}
	return false
}

func drawLabel(screen *ebiten.Image, game *Game, cx, cy float64, label string) {
	drawTextAligned(screen, label, game.FontFace(ctrlLabelFontSize), cx+ctrlIconR+ctrlIconLabelGap, cy, uiColorText, text.AlignStart, text.AlignCenter)
}

func drawKeyHintPC(screen *ebiten.Image, game *Game, cx, cy float64, label, key string) tapRect {
	labelW := text.Advance(label, game.FontFace(ctrlLabelFontSize))
	leftX := cx - ctrlIconR
	rightX := cx + ctrlIconR + ctrlIconLabelGap + labelW
	midX := (leftX + rightX) / 2

	return drawKeyCap(screen, game, key, ctrlLabelFontSize, midX, cy+ctrlIconR+ctrlKeyHintGapY, keyHintColor(false, true), text.AlignCenter, text.AlignStart)
}

func drawMessageControlPanel(screen *ebiten.Image, game *Game, autoOn bool) {
	y := ctrlRowY()
	autoX := ctrlIconXAt(0)
	drawAutoIcon(screen, autoX, y, ctrlIconR, autoOn)
	drawLabel(screen, game, autoX, y, "オート")

	logX := ctrlIconXAt(1)
	drawLogIcon(screen, logX, y, ctrlIconR)
	drawLabel(screen, game, logX, y, "ログ")

	skipX := ctrlIconXAt(2)
	drawSkipIcon(screen, skipX, y, ctrlIconR)
	drawLabel(screen, game, skipX, y, "スキップ")

	if !game.MobileMode {
		drawKeyHintPC(screen, game, autoX, y, "オート", "A")
		drawKeyHintPC(screen, game, logX, y, "ログ", "L")
		drawKeyHintPC(screen, game, skipX, y, "スキップ", "Ctrl")
	}
}
