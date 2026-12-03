package main

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

type tapRect struct {
	x, y, w, h float64
}

func stepListIndex(index, delta, itemCount int) int {
	if itemCount <= 0 {
		return 0
	}
	return max(0, min(index+delta, itemCount-1))
}

func moveListIndex(index *int, delta, itemCount int) bool {
	next := stepListIndex(*index, delta, itemCount)
	if next == *index {
		return false
	}
	*index = next
	return true
}

func moveListIndexWithSE(index *int, delta, itemCount int, audio *AudioManager) bool {
	if !moveListIndex(index, delta, itemCount) {
		return false
	}
	audio.PlaySEByKey("cursor")
	return true
}

// scrollTargetForIndex keeps the selected row inside the visible window.
// The selection adjustment runs after the max-offset clamp, matching the
// previous per-list code, so a selection can still land past maxOffset when
// the visible row count is zero.
func scrollTargetForIndex(target float64, index, itemCount, visibleRows int) float64 {
	maxOffset := max(float64(itemCount-visibleRows), 0)
	target = max(0, min(target, maxOffset))
	first := int(math.Floor(target))
	if index < first {
		return float64(index)
	}
	if index >= first+visibleRows {
		return float64(index - visibleRows + 1)
	}
	return target
}

func clampIndexToScroll(index int, scrollTarget float64, itemCount, visibleRows int) int {
	first := int(math.Floor(scrollTarget))
	last := min(first+visibleRows, itemCount)
	return max(first, min(index, last-1))
}

func (r tapRect) contains(p touchPoint) bool {
	return p.inRect(r.x, r.y, r.w, r.h)
}

func wheelDeltaInViewport(viewport tapRect) float64 {
	mouseX, mouseY := ebiten.CursorPosition()
	if !viewport.contains(touchPoint{float64(mouseX), float64(mouseY)}) {
		return 0
	}
	_, wheelY := ebiten.Wheel()
	return wheelY
}

func hitTestTapRects(rects []tapRect) (int, bool) {
	idx, _, ok := hitTestTapRectsWithPoint(rects)
	return idx, ok
}

func hitTestTapRectsWithPoint(rects []tapRect) (int, touchPoint, bool) {
	for _, p := range justPressedTouchPoints() {
		for i, r := range rects {
			if r.contains(p) {
				return i, p, true
			}
		}
	}
	return -1, touchPoint{}, false
}

func tapSelect(tappedIdx int, tappedOk bool, currentIdx *int, audio *AudioManager) bool {
	if !tappedOk {
		return false
	}
	if tappedIdx != *currentIdx {
		audio.PlaySEByKey("cursor")
	}
	*currentIdx = tappedIdx
	return true
}

// tapSelectOrConfirm はタップ位置の項目を選択・確定するための二段階方式の
// 共通ロジック。1回目のタップは選択のみ(カーソルがジャンプする)、既に
// 選択済みの項目への2回目のタップで確定となる。選択がジャンプした瞬間にも
// キー操作のカーソル移動と同じ選択音を鳴らす。
func tapSelectOrConfirm(tappedIdx int, tappedOk bool, currentIdx *int, audio *AudioManager) bool {
	if !tappedOk {
		return false
	}
	alreadySelected := tappedIdx == *currentIdx
	*currentIdx = tappedIdx
	if !alreadySelected {
		audio.PlaySEByKey("cursor")
	}
	return alreadySelected
}

func tapArmSelectOrConfirm(tappedIdx int, tappedOk bool, currentIdx *int, armed *bool, audio *AudioManager) bool {
	if !tappedOk {
		return false
	}
	confirm := *armed && tappedIdx == *currentIdx
	if !confirm {
		audio.PlaySEByKey("cursor")
	}
	*currentIdx = tappedIdx
	*armed = true
	return confirm
}

func tapArmButtonConfirm(pressed bool, armed *bool, audio *AudioManager) bool {
	if !pressed {
		return false
	}
	confirm := *armed
	if !confirm {
		audio.PlaySEByKey("cursor")
	}
	*armed = true
	return confirm
}

type dragScrollState struct {
	active         bool
	lastX, lastY   float64
	startMoveTotal float64
	captured       bool
	pointerTouchID ebiten.TouchID
	pointerIsMouse bool

	velocity float64

	justTapped bool
	tapX, tapY float64

	suppressUntilRelease bool
}

const (
	scrollFriction       = 0.90
	tapMoveThreshold     = 12.0
	scrollEaseRate       = 18.0
	scrollSettleDistance = 0.1
)

func (d *dragScrollState) update(left, top, w, h float64) float64 {
	d.justTapped = false
	if d.suppressUntilRelease {
		d.active = len(ebiten.AppendTouchIDs(nil)) > 0 || ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
		if !d.active {
			d.suppressUntilRelease = false
		}
		return 0
	}

	if d.captured {
		point, held := d.capturedPointerPosition()
		return d.updateCapturedPointer(point, held)
	}

	d.active = false
	for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
		x, y := ebiten.TouchPosition(id)
		point := touchPoint{float64(x), float64(y)}
		if point.inRect(left, top, w, h) {
			d.captureTouch(id, point)
			return 0
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		point := touchPoint{float64(x), float64(y)}
		if point.inRect(left, top, w, h) {
			d.captureMouse(point)
		}
	}
	return 0
}

func (d *dragScrollState) captureTouch(id ebiten.TouchID, point touchPoint) {
	d.captured = true
	d.pointerTouchID = id
	d.pointerIsMouse = false
	d.active = true
	d.lastX, d.lastY = point.x, point.y
	d.startMoveTotal = 0
	d.velocity = 0
}

func (d *dragScrollState) captureMouse(point touchPoint) {
	d.captured = true
	d.pointerIsMouse = true
	d.active = true
	d.lastX, d.lastY = point.x, point.y
	d.startMoveTotal = 0
	d.velocity = 0
}

func (d *dragScrollState) capturedPointerPosition() (touchPoint, bool) {
	if d.pointerIsMouse {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			return touchPoint{}, false
		}
		x, y := ebiten.CursorPosition()
		return touchPoint{float64(x), float64(y)}, true
	}
	for _, id := range ebiten.AppendTouchIDs(nil) {
		if id == d.pointerTouchID {
			x, y := ebiten.TouchPosition(id)
			return touchPoint{float64(x), float64(y)}, true
		}
	}
	return touchPoint{}, false
}

func (d *dragScrollState) updateCapturedPointer(point touchPoint, held bool) float64 {
	if held {
		delta := point.y - d.lastY
		d.startMoveTotal += math.Abs(delta) + math.Abs(point.x-d.lastX)
		d.lastX, d.lastY = point.x, point.y
		d.active = true
		return delta
	}

	d.active = false
	d.captured = false
	if d.startMoveTotal < tapMoveThreshold {
		d.justTapped = true
		d.tapX, d.tapY = d.lastX, d.lastY
	}
	return 0
}

func (d *dragScrollState) cancel() {
	d.active = false
	d.captured = false
	d.justTapped = false
}

func (d *dragScrollState) step(x, y, w, h float64) float64 {
	delta := d.update(x, y, w, h)
	if d.active {
		d.velocity = delta
		return delta
	}
	if d.justTapped {
		d.velocity = 0
		return 0
	}
	if math.Abs(d.velocity) < 0.4 {
		d.velocity = 0
		return 0
	}
	d.velocity *= scrollFriction
	return d.velocity
}

const wheelScrollPxPerNotch = 60.0

func scrollPositionFromTrackTap(tapY, trackY, trackHeight, thumbHeight, maxPosition float64) float64 {
	moveRange := max(trackHeight-thumbHeight, 0)
	if moveRange == 0 || maxPosition <= 0 {
		return 0
	}
	thumbY := max(trackY, min(tapY-thumbHeight/2, trackY+moveRange))
	return (thumbY - trackY) / moveRange * maxPosition
}

func scrollPositionAfterTrackDrag(position, delta, trackHeight, thumbHeight, maxPosition float64) float64 {
	moveRange := max(trackHeight-thumbHeight, 0)
	if delta != 0 && moveRange > 0 && maxPosition > 0 {
		position += delta / moveRange * maxPosition
	}
	return max(0, min(position, maxPosition))
}

func scrollPositionByWheel(position, wheelY, maxPosition, pixelsPerPositionUnit float64) float64 {
	if pixelsPerPositionUnit <= 0 {
		return max(0, min(position, maxPosition))
	}
	return max(0, min(position-wheelY*wheelScrollPxPerNotch/pixelsPerPositionUnit, maxPosition))
}

func scrollPositionAfterDrag(position, delta, minPosition, maxPosition float64) float64 {
	return max(minPosition, min(position+delta, maxPosition))
}

func scrollBarHitbox(x, y, width, height, horizontalPadding float64) tapRect {
	return tapRect{
		x: x - horizontalPadding,
		y: y,
		w: width + horizontalPadding*2,
		h: height,
	}
}

func scrollBarThumbY(trackY, trackHeight, thumbHeight, position, maxPosition float64) float64 {
	moveRange := max(trackHeight-thumbHeight, 0)
	if maxPosition <= 0 {
		return trackY
	}
	ratio := max(0, min(position/maxPosition, 1))
	return trackY + ratio*moveRange
}

func updateScrollBarPosition(drag *dragScrollState, hitbox tapRect, thumbHeight, position, maxPosition float64) (float64, bool, bool) {
	if hitbox.w <= 0 || hitbox.h <= 0 {
		drag.cancel()
		return position, false, false
	}

	delta := drag.update(hitbox.x, hitbox.y, hitbox.w, hitbox.h)
	changed := false
	if drag.justTapped {
		position = scrollPositionFromTrackTap(drag.tapY, hitbox.y, hitbox.h, thumbHeight, maxPosition)
		changed = true
	} else if delta != 0 {
		next := scrollPositionAfterTrackDrag(position, delta, hitbox.h, thumbHeight, maxPosition)
		changed = next != position
		position = next
	}
	return position, changed, drag.active || drag.justTapped
}

func approachScrollPosition(position, target, dt, maxPosition float64) float64 {
	position = max(0, min(position, maxPosition))
	target = max(0, min(target, maxPosition))
	if dt <= 0 {
		return position
	}
	position += (target - position) * (1 - math.Exp(-scrollEaseRate*dt))
	if math.Abs(target-position) < scrollSettleDistance {
		return target
	}
	return position
}

func centeredTextRect(centerX, y float64, label string, face text.Face, height float64) tapRect {
	w := text.Advance(label, face)
	return tapRect{x: centerX - w/2 - 10, y: y - 4, w: w + 20, h: height}
}
