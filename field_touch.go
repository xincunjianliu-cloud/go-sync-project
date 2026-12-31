package main

import (
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	// touchPadCenterX/Y is the resting position shown before the player
	// touches down. The stick itself floats to wherever the player
	// actually places their thumb within stickZone, so they don't
	// need to look down and hit an exact spot.
	touchPadCenterX = 110.0
	touchPadCenterY = gameHeight - 110.0
	stickBaseR      = 70.0
	stickKnobR      = 32.0
	stickDeadzone   = 8.0
	stickArrowSize  = 18.0

	// stickWalkFullAtRatio: pushing the stick past this fraction of its
	// radius already yields full walk speed, so small nudges give fine,
	// analog-feeling control while the rest of the throw is "free".
	stickWalkFullAtRatio = 0.5

	touchActionX = gameWidth - 96.0
	touchActionY = gameHeight - 96.0
	touchActionR = 50.0

	touchMenuSize        = 72.0
	touchMenuCenterX     = gameWidth - touchMenuSize/2 - 16.0
	touchMenuCenterY     = touchMenuSize/2 + 16.0
	touchMenuKeyGapY     = 4.0
	touchMenuBorderWidth = 4.0

	touchActionTapMargin = 16.0
	touchMenuTapMargin   = 14.0
	promptTapMargin      = 10.0
)

var (
	// Touches starting anywhere in stickZone (the left third of the
	// screen, ending before the 「調べる」 prompt at the bottom center) spawn
	// the stick right under the thumb.
	stickZone = tapRect{w: 340, h: gameHeight}

	touchMenuRect = tapRect{
		x: touchMenuCenterX - touchMenuSize/2, y: touchMenuCenterY - touchMenuSize/2,
		w: touchMenuSize, h: touchMenuSize,
	}
)

type touchPoint struct{ x, y float64 }

var fieldMobileControlsEnabled bool

// pointer は画面を押している指か、マウスの左ボタン(mouse=true)。
type pointer struct {
	touchID ebiten.TouchID
	mouse   bool
}

// justPressedPointers は、このフレームに押し始めた指とマウス。
func justPressedPointers() []pointer {
	var out []pointer
	for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
		out = append(out, pointer{touchID: id})
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		out = append(out, pointer{mouse: true})
	}
	return out
}

func (p pointer) held() bool {
	if p.mouse {
		return ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	}
	return slices.Contains(ebiten.AppendTouchIDs(nil), p.touchID)
}

func (p pointer) pos() touchPoint {
	x, y := ebiten.CursorPosition()
	if !p.mouse {
		x, y = ebiten.TouchPosition(p.touchID)
	}
	return touchPoint{float64(x), float64(y)}
}

// activeTouchPoints は今押している所(指とマウス)。
func activeTouchPoints() []touchPoint {
	var pts []touchPoint
	for _, id := range ebiten.AppendTouchIDs(nil) {
		pts = append(pts, pointer{touchID: id}.pos())
	}
	if mouse := (pointer{mouse: true}); mouse.held() {
		pts = append(pts, mouse.pos())
	}
	return pts
}

func justPressedTouchPoints() []touchPoint {
	touches, mouse := justPressedTouchAndMousePoints()
	return append(touches, mouse...)
}

func justPressedTouchAndMousePoints() (touches, mouse []touchPoint) {
	for _, p := range justPressedPointers() {
		if p.mouse {
			mouse = append(mouse, p.pos())
		} else {
			touches = append(touches, p.pos())
		}
	}
	return touches, mouse
}

// stickOriginForTouch clamps the touch-down point so the whole stick base
// stays on screen, letting the joystick float to wherever the thumb lands.
func stickOriginForTouch(p touchPoint) touchPoint {
	const margin = stickBaseR + 6
	return touchPoint{
		x: max(margin, min(p.x, stickZone.w)),
		y: max(margin, min(p.y, gameHeight-margin)),
	}
}

// promptPressed は「調べる」などの文字がタップかクリックされたかを返す。
func (s *FieldScene) promptPressed() bool {
	return s.promptLabel() != "" && s.promptRect().justPressed(promptTapMargin)
}

// tiltStick はスティックをpのほうへ倒す(倒せるのは台の端まで)。
func (s *FieldScene) tiltStick(p touchPoint) {
	dx, dy := p.x-s.stickOrigin.x, p.y-s.stickOrigin.y
	scale := 1.0
	if dist := math.Hypot(dx, dy); dist > stickBaseR {
		scale = stickBaseR / dist
	}
	s.stickDX, s.stickDY = dx*scale, dy*scale
}

func (s *FieldScene) releaseStick() {
	s.stickPointer = nil
	s.stickDX, s.stickDY = 0, 0
}

func (s *FieldScene) updateTouchStick() {
	if s.stickPointer != nil && fieldMobileControlsEnabled && s.stickPointer.held() {
		s.tiltStick(s.stickPointer.pos())
		return
	}
	s.releaseStick()
	if !fieldMobileControlsEnabled {
		return
	}
	for _, p := range justPressedPointers() {
		if pos := p.pos(); stickZone.contains(pos) {
			s.stickPointer = &p
			s.stickOrigin = stickOriginForTouch(pos)
			s.tiltStick(pos)
			return
		}
	}
}

const dashThreshold = stickBaseR - 10

func (s *FieldScene) touchStickDash() bool {
	return math.Hypot(s.stickDX, s.stickDY) >= dashThreshold
}

// touchStickSpeedScale gives analog control near the center of the stick:
// a light push moves slowly and precisely, while anything past
// stickWalkFullAtRatio of the radius already moves at full walk speed.
func (s *FieldScene) touchStickSpeedScale() float64 {
	const fullAt = stickBaseR * stickWalkFullAtRatio
	t := (math.Hypot(s.stickDX, s.stickDY) - stickDeadzone) / (fullAt - stickDeadzone)
	t = max(0, min(t, 1))
	return t * t * (3 - 2*t)
}

// touchesActionButton は、pointsのどれかが右下の丸ボタンの上か。marginは広げる幅。
func touchesActionButton(points []touchPoint, margin float64) bool {
	return slices.ContainsFunc(points, func(p touchPoint) bool {
		return math.Hypot(p.x-touchActionX, p.y-touchActionY) <= touchActionR+margin
	})
}

func fieldTouchActionPressed() bool {
	if !fieldMobileControlsEnabled {
		return false
	}
	touches, mouse := justPressedTouchAndMousePoints()
	return touchesActionButton(touches, touchActionTapMargin) || touchesActionButton(mouse, 0)
}

func fieldTouchMenuPressed() bool {
	return touchMenuRect.justPressed(touchMenuTapMargin)
}

// drawStickArrow はスティックの台の端に、(ux, uy)の向きの三角を描く。
func drawStickArrow(screen *ebiten.Image, cx, cy, ux, uy float64) {
	const (
		tip   = stickBaseR - 10
		base  = tip - stickArrowSize
		halfW = stickArrowSize * 0.55
	)
	fillTriPath(screen, uiColorText, [][2]float64{
		{cx + ux*tip, cy + uy*tip},
		{cx + ux*base - uy*halfW, cy + uy*base + ux*halfW},
		{cx + ux*base + uy*halfW, cy + uy*base - ux*halfW},
	})
}

// drawRingOutline は輪の線を描く。
func drawRingOutline(screen *ebiten.Image, cx, cy, radius float64, col color.Color) {
	var ring vector.Path
	const segs = 40
	for i := range segs + 1 {
		ang := float64(i) / segs * 2 * math.Pi
		ring.LineTo(float32(cx+radius*math.Cos(ang)), float32(cy+radius*math.Sin(ang)))
	}
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(col)
	vector.StrokePath(screen, &ring, &vector.StrokeOptions{Width: 2}, op)
}

// drawRestingStickHint shows a light, unobtrusive marker at the default
// stick position so the player still has a visual anchor, even though a
// touch anywhere in the movement zone will spawn the stick right there.
func drawRestingStickHint(screen *ebiten.Image) {
	area := tapRect{x: touchPadCenterX - stickBaseR, y: touchPadCenterY - stickBaseR, w: stickBaseR * 2, h: stickBaseR * 2}
	drawCached(screen, drawSlot{name: "スティックの置き場所"}, area, nil, func(dst *ebiten.Image) {
		drawRingOutline(dst, touchPadCenterX, touchPadCenterY, stickBaseR*0.7, uiColorFaint)
		vector.FillCircle(dst, touchPadCenterX, touchPadCenterY, stickKnobR*0.5, uiColorFaint, true)
	})
}

func (s *FieldScene) drawActiveStick(screen *ebiten.Image) {
	cx, cy := s.stickOrigin.x, s.stickOrigin.y
	const half = stickBaseR + 2 // 輪の線の太さの分だけ広げる
	area := tapRect{x: cx - half, y: cy - half, w: half * 2, h: half * 2}
	drawCached(screen, drawSlot{name: "スティックの台"}, area, s.stickOrigin, func(dst *ebiten.Image) {
		vector.FillCircle(dst, float32(cx), float32(cy), stickBaseR, uiColorVeil, true)
		drawRingOutline(dst, cx, cy, stickBaseR, uiColorFaint)
		for dir := range 4 {
			dx, dy := dirVector(dir)
			drawStickArrow(dst, cx, cy, dx, dy)
		}
	})

	knobX, knobY := float32(cx+s.stickDX), float32(cy+s.stickDY)
	knobColor := uiColorText
	if s.touchStickDash() {
		knobColor = uiColorSelect
		vector.FillCircle(screen, knobX, knobY, stickKnobR+4, scaleAlpha(knobColor, 0.3), true)
	}
	vector.FillCircle(screen, knobX, knobY, stickKnobR, knobColor, true)
}

// drawActionButton は右下の丸ボタンを描く。litは「調べる」などができるとき。
func drawActionButton(screen *ebiten.Image, pressed, lit bool) {
	fillColor := uiColorFaint
	ringColor := uiColorHalf
	if lit {
		fillColor = uiColorHalf
		ringColor.A = 255
	}
	if pressed {
		fillColor.A += 76                   // 濃さ+30%
		ringColor.A = max(ringColor.A, 230) // 濃さ90%
	}
	const half = touchActionR + 2 // 輪の線の太さの分だけ広げる
	area := tapRect{x: touchActionX - half, y: touchActionY - half, w: half * 2, h: half * 2}
	drawCached(screen, drawSlot{name: "右下の丸ボタン"}, area, [2]bool{pressed, lit}, func(dst *ebiten.Image) {
		vector.FillCircle(dst, touchActionX, touchActionY, touchActionR, fillColor, true)
		drawRingOutline(dst, touchActionX, touchActionY, touchActionR, ringColor)
	})
}

func drawHamburgerMenuButton(screen *ebiten.Image, game *Game) {
	r := touchMenuRect
	fillRect(screen, r.x, r.y, r.w, r.h, uiColorBoxFill)
	vector.StrokeRect(screen, float32(r.x), float32(r.y), float32(r.w), float32(r.h), touchMenuBorderWidth, uiColorBoxLine, false)

	const (
		barW  = touchMenuSize * 0.6
		barH  = touchMenuSize * 0.09
		stepY = touchMenuSize * 0.1875
	)
	for _, dy := range []float64{-stepY, 0, stepY} {
		fillRect(screen, touchMenuCenterX-barW/2, touchMenuCenterY+dy-barH/2, barW, barH, uiColorText)
	}

	if !game.MobileMode {
		drawKeyCap(screen, game, "M", ctrlLabelFontSize, touchMenuCenterX, r.y+r.h+touchMenuKeyGapY, keyHintColor(false, true), text.AlignCenter, text.AlignStart)
	}
}

// drawTouchControls はスマホの、スティック(showStickのとき)と右下の丸ボタンを描く。
func (s *FieldScene) drawTouchControls(screen *ebiten.Image, showStick bool) {
	if showStick {
		if s.stickPointer != nil {
			s.drawActiveStick(screen)
		} else {
			drawRestingStickHint(screen)
		}
	}
	drawActionButton(screen, touchesActionButton(activeTouchPoints(), 0), s.promptLabel() != "")
}
