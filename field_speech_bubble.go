package main

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	mapBubbleWidth        = 404.0
	mapBubbleHeight       = 200.0
	mapBubblePaddingX     = 22.0
	mapBubbleMaxTextWidth = mapBubbleWidth - mapBubblePaddingX*2
	mapBubblePaddingY     = 12.0
	mapBubbleGap          = 10.0
	mapBubbleTailWidth    = 36.0
	mapBubbleTailLength   = 48.0
	mapBubbleCornerRadius = 18.0
)

// drawMapSpeechBubble は主人公の頭の上に、cmdの文章の吹き出しを描く。
func (s *FieldScene) drawMapSpeechBubble(screen *ebiten.Image, cmd EventCommand) {
	// 長い文章は、箱に入る大きさまで文字を小さくする。
	var face text.Face
	var lineHeight float64
	for fontSize := 28.0; fontSize >= 1; fontSize-- {
		face = s.game.FontFace(fontSize)
		lineHeight = textHeight(face) + 7
		lines := wrapText(cmd.Text, face, mapBubbleMaxTextWidth)
		if face.Metrics().HAscent+float64(len(lines))*lineHeight <= mapBubbleHeight-mapBubblePaddingY*2 {
			break
		}
	}

	camX, camY := s.worldOffset()
	playerX, playerY := s.playerCfg.DrawTopLeftAt(s.px, s.py)
	playerW, playerH := s.playerCfg.DrawSize()
	charLeft, charTop := playerX+camX, playerY+camY
	charRight := charLeft + playerW

	bubbleX := charRight + mapBubbleGap
	if bubbleX+mapBubbleWidth > gameWidth-12 {
		bubbleX = charLeft - mapBubbleWidth - mapBubbleGap
	}
	bubbleX = max(8, min(bubbleX, gameWidth-mapBubbleWidth-8))
	bubbleY := charTop + playerH*0.38 - mapBubbleHeight - mapBubbleGap*2
	tailAtTop := bubbleY < 4
	if tailAtTop {
		bubbleY = charTop + playerH + mapBubbleGap
	}
	bubbleY = max(4, min(bubbleY, gameHeight-mapBubbleHeight-4))

	tip := touchPoint{x: charLeft + playerW/2, y: charTop + playerH*0.5}
	const reach = mapBubbleTailLength + 3 // しっぽと線の太さの分
	area := tapRect{x: bubbleX - reach, y: bubbleY - reach, w: mapBubbleWidth + reach*2, h: mapBubbleHeight + reach*2}
	type shape struct {
		area tapRect
		tip  touchPoint
	}
	drawCached(screen, drawSlot{name: "吹き出し"}, area, shape{area, tip}, func(dst *ebiten.Image) {
		bubble := mapSpeechBubblePath(bubbleX, bubbleY, tip.x, tip.y, tailAtTop)
		fillPath(dst, &bubble, color.White)
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(uiColorBlack)
		vector.StrokePath(dst, &bubble, &vector.StrokeOptions{Width: 3, LineJoin: vector.LineJoinRound}, op)
	})

	textStartY := bubbleY + mapBubblePaddingY + face.Metrics().HAscent
	for i, line := range wrapText(s.msg.visibleText(cmd), face, mapBubbleMaxTextWidth) {
		drawText(screen, line, face, bubbleX+mapBubblePaddingX, textStartY+float64(i)*lineHeight, uiColorBlack)
	}
}

// mapSpeechBubblePath は(x, y)を左上にした、角の丸い吹き出しの形。しっぽは(tipX, tipY)の
// ほうを向く(長さは決まっている)。
func mapSpeechBubblePath(x, y, tipX, tipY float64, tailAtTop bool) vector.Path {
	const (
		w, h          = mapBubbleWidth, mapBubbleHeight
		radius        = mapBubbleCornerRadius
		tailHalfWidth = mapBubbleTailWidth / 2
	)
	tailBaseX := max(x+radius+tailHalfWidth, min(tipX, x+w-radius-tailHalfWidth))
	tailRightX := tailBaseX + tailHalfWidth
	tailLeftX := tailBaseX - tailHalfWidth
	baseY := y + h
	if tailAtTop {
		baseY = y
	}
	dx, dy := tipX-tailBaseX, tipY-baseY
	tailLength := math.Hypot(dx, dy)
	if tailLength > mapBubbleTailLength {
		scale := mapBubbleTailLength / tailLength
		tipX = tailBaseX + dx*scale
		tipY = baseY + dy*scale
	}

	var path vector.Path
	path.MoveTo(float32(x+radius), float32(y))
	if tailAtTop {
		path.LineTo(float32(tailLeftX), float32(y))
		path.LineTo(float32(tipX), float32(tipY))
		path.LineTo(float32(tailRightX), float32(y))
	}
	path.LineTo(float32(x+w-radius), float32(y))
	appendBubbleArc(&path, x+w-radius, y+radius, radius, -math.Pi/2, 0)
	path.LineTo(float32(x+w), float32(y+h-radius))
	appendBubbleArc(&path, x+w-radius, y+h-radius, radius, 0, math.Pi/2)
	if !tailAtTop {
		path.LineTo(float32(tailRightX), float32(baseY))
		path.LineTo(float32(tipX), float32(tipY))
		path.LineTo(float32(tailLeftX), float32(baseY))
	}
	path.LineTo(float32(x+radius), float32(y+h))
	appendBubbleArc(&path, x+radius, y+h-radius, radius, math.Pi/2, math.Pi)
	path.LineTo(float32(x), float32(y+radius))
	appendBubbleArc(&path, x+radius, y+radius, radius, math.Pi, math.Pi*1.5)
	path.Close()
	return path
}

func appendBubbleArc(path *vector.Path, cx, cy, radius, start, end float64) {
	const segments = 8
	for i := 1; i <= segments; i++ {
		angle := start + (end-start)*float64(i)/segments
		path.LineTo(float32(cx+radius*math.Cos(angle)), float32(cy+radius*math.Sin(angle)))
	}
}
