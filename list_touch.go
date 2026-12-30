package main

import (
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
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

// moveListIndex は一覧のカーソルをdelta行動かし、動いたらtrueを返す。
func moveListIndex(index *int, delta, itemCount int) bool {
	if delta == 0 {
		return false
	}
	next := stepListIndex(*index, delta, itemCount)
	if next == *index {
		return false
	}
	*index = next
	return true
}

// moveAmongOptions は、選べるものだけを並べたoptionsの中でカーソルを動かす。
// 選べないもの(倒れた味方など)は飛び越す。
func moveAmongOptions(current *int, delta int, options []int) bool {
	if delta == 0 || len(options) == 0 {
		return false
	}
	pos := max(slices.Index(options, *current), 0)
	next := options[stepListIndex(pos, delta, len(options))]
	if next == *current {
		return false
	}
	*current = next
	return true
}

func (r tapRect) contains(p touchPoint) bool {
	return p.x >= r.x && p.x < r.x+r.w && p.y >= r.y && p.y < r.y+r.h
}

// justPressed は四角を今押したか。指で押したときは、touchMarginだけ外側でもよい。
func (r tapRect) justPressed(touchMargin float64) bool {
	touches, mouse := justPressedTouchAndMousePoints()
	wide := tapRect{x: r.x - touchMargin, y: r.y - touchMargin, w: r.w + touchMargin*2, h: r.h + touchMargin*2}
	return slices.ContainsFunc(touches, wide.contains) || slices.ContainsFunc(mouse, r.contains)
}

func wheelDeltaInViewport(viewport tapRect) float64 {
	mouseX, mouseY := ebiten.CursorPosition()
	if !viewport.contains(touchPoint{float64(mouseX), float64(mouseY)}) {
		return 0
	}
	_, wheelY := ebiten.Wheel()
	return wheelNotches(wheelY, isWebBuild)
}

// webWheelPixelsPerNotch は、ブラウザがホイール1目盛りで送ってくる量。
// PC版は1目盛りが1で届くので、そろえてから使う。
const webWheelPixelsPerNotch = 100.0

func wheelNotches(wheelY float64, web bool) float64 {
	if web {
		return wheelY / webWheelPixelsPerNotch
	}
	return wheelY
}

// hitTestTapRects は、今押した四角の番号。
func hitTestTapRects(rects []tapRect) (int, bool) {
	for _, p := range justPressedTouchPoints() {
		for i, r := range rects {
			if r.contains(p) {
				return i, true
			}
		}
	}
	return -1, false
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

// tapArmButtonConfirm はボタン1つだけのときの tapArmSelectOrConfirm。押したときに呼ぶ。
func tapArmButtonConfirm(armed *bool, audio *AudioManager) bool {
	confirm := *armed
	if !confirm {
		audio.PlaySEByKey("cursor")
	}
	*armed = true
	return confirm
}

// dragScrollState は、指かマウスで一覧やスクロールバーをつかんで動かす操作。
type dragScrollState struct {
	captured       bool // つかんでいる(pointerが離れるまで)
	pointer        pointer
	last           touchPoint // 最後の位置。離したあとも残る
	startMoveTotal float64

	active     bool // この一覧を操作している最中
	velocity   float64
	justTapped bool // ほとんど動かさずに今離した(lastがその場所)

	// suppressUntilRelease は、画面が変わる前から押しっぱなしの指を離すまで受け付けない。
	suppressUntilRelease bool
}

const (
	scrollFriction   = 0.90
	tapMoveThreshold = 12.0
)

// update は1フレーム分の操作を進めて、縦に動いた長さを返す。つかめるのはareaの中だけで、
// つかんだあとは外に出てもよい。
func (d *dragScrollState) update(area tapRect) float64 {
	d.justTapped = false
	if d.suppressUntilRelease {
		d.active = len(activeTouchPoints()) > 0
		d.suppressUntilRelease = d.active
		return 0
	}
	if d.captured {
		return d.follow(d.pointer.pos(), d.pointer.held())
	}
	d.active = false
	for _, p := range justPressedPointers() {
		if pos := p.pos(); area.contains(pos) {
			d.capture(p, pos)
			break
		}
	}
	return 0
}

func (d *dragScrollState) capture(p pointer, pos touchPoint) {
	d.captured, d.active = true, true
	d.pointer = p
	d.last = pos
	d.startMoveTotal = 0
	d.velocity = 0
}

// follow はつかんでいる指のあとを追う。離したら(held=false)終わる。
func (d *dragScrollState) follow(pos touchPoint, held bool) float64 {
	d.captured, d.active = held, held
	if !held {
		d.justTapped = d.startMoveTotal < tapMoveThreshold
		return 0
	}
	delta := pos.y - d.last.y
	d.startMoveTotal += math.Abs(delta) + math.Abs(pos.x-d.last.x)
	d.last = pos
	return delta
}

// step はupdateと同じだが、離したあともしばらく同じ向きにすべらせる。
func (d *dragScrollState) step(area tapRect) float64 {
	delta := d.update(area)
	if d.active {
		d.velocity = delta
		return delta
	}
	if d.justTapped || math.Abs(d.velocity) < 0.4 {
		d.velocity = 0
		return 0
	}
	d.velocity *= scrollFriction
	return d.velocity
}

const wheelScrollPxPerNotch = 60.0

func scrollPositionByWheel(position, wheelY, maxPosition, pixelsPerPositionUnit float64) float64 {
	return max(0, min(position-wheelY*wheelScrollPxPerNotch/pixelsPerPositionUnit, maxPosition))
}
