package main

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	scrollBarW         = 3.0
	scrollBarTouchPad  = 16.0 // 細いので、つかめる範囲は左右に広げる
	scrollBarMinThumbH = 24.0
)

var scrollBarThumbColor = color.NRGBA{255, 0, 12, 255}

// scrollBar はスクロールバー1本。空なら、描いても何も出ず、つかめない。
type scrollBar struct {
	x, y, h float64
	thumbH  float64 // 赤いつまみの長さ
}

// newScrollBar は、一覧のうちvisibleの割合だけが見えているときのスクロールバー。
func newScrollBar(x, y, h, visible float64) scrollBar {
	return scrollBar{x: x, y: y, h: h, thumbH: min(h, max(scrollBarMinThumbH, h*visible))}
}

// hitbox はつかめる範囲。
func (b scrollBar) hitbox() tapRect {
	return tapRect{x: b.x - scrollBarTouchPad, y: b.y, w: scrollBarW + scrollBarTouchPad*2, h: b.h}
}

// thumbY は、一覧が0〜maxOffsetのうちoffsetの位置にあるときの、つまみの上端。
func (b scrollBar) thumbY(offset, maxOffset float64) float64 {
	if maxOffset <= 0 {
		return b.y
	}
	return b.y + max(0, min(offset/maxOffset, 1))*(b.h-b.thumbH)
}

// offsetAt は、バーのtapYの所を押したときに一覧を動かす位置。
func (b scrollBar) offsetAt(tapY, maxOffset float64) float64 {
	return b.dragged(0, tapY-b.thumbH/2-b.y, maxOffset)
}

// dragged は、つまみをdyだけ引きずったときの一覧の位置。
func (b scrollBar) dragged(offset, dy, maxOffset float64) float64 {
	if b.h > b.thumbH {
		offset += dy / (b.h - b.thumbH) * maxOffset
	}
	return max(0, min(offset, maxOffset))
}

// draw は、一覧がoffsetの位置にあるときのバーを描く。brightnessは明るさ(ふつうは1)。
func (b scrollBar) draw(dst *ebiten.Image, offset, maxOffset, brightness float64) {
	shade := func(c color.NRGBA) color.NRGBA {
		return color.NRGBA{uint8(float64(c.R) * brightness), uint8(float64(c.G) * brightness), uint8(float64(c.B) * brightness), c.A}
	}
	fillRect(dst, b.x, b.y, scrollBarW, b.h, shade(uiColorHalf))
	fillRect(dst, b.x, b.thumbY(offset, maxOffset), scrollBarW, b.thumbH, shade(scrollBarThumbColor))
}

// scrollView はスクロールする一覧1つ分の状態。アイテム・セーブスロット・
// オプション・会話ログのすべてがこれを使うので、キー・ホイール・ドラッグ・
// スクロールバーの動きはどの一覧でも同じになる。
//
// 位置の単位は一覧ごとに決める(行の一覧なら行数、オプションならピクセル)。
// 0が一番上。
type scrollView struct {
	offset float64 // 今の表示位置
	target float64 // 向かっている位置(キーとホイールはなめらかに動く)
	bar    dragScrollState
	list   dragScrollState
}

// scrollArea は一覧の大きさと、操作を受け付ける場所。
type scrollArea struct {
	maxOffset float64
	unitPx    float64 // 位置1つ分のピクセル数
	wheel     tapRect
	drag      tapRect
	bar       scrollBar // スクロールしない一覧では空
}

type scrollResult struct {
	tap    touchPoint
	tapped bool
	// moved は、ホイール・ドラッグ・スクロールバーで動いたか。
	// 呼び出し側は、カーソルを見えている行に移す。
	moved bool
	// busy は、つかんでいる最中など、決定を受け付けないときtrue。
	busy bool
}

func (v *scrollView) jumpTo(position float64) {
	v.offset, v.target = position, position
}

const (
	scrollEaseRate       = 18.0
	scrollSettleDistance = 0.1
)

// ease は、表示位置を向かっている位置になめらかに近づける。
func (v *scrollView) ease(dt, maxOffset float64) {
	v.offset = max(0, min(v.offset, maxOffset))
	v.target = max(0, min(v.target, maxOffset))
	v.offset += (v.target - v.offset) * (1 - math.Exp(-scrollEaseRate*dt))
	if math.Abs(v.target-v.offset) < scrollSettleDistance {
		v.offset = v.target
	}
}

func (v *scrollView) update(dt float64, area scrollArea) scrollResult {
	v.ease(dt, area.maxOffset)

	before := v.offset
	dy := v.bar.update(area.bar.hitbox())
	if v.bar.active || v.bar.justTapped {
		if v.bar.justTapped {
			v.jumpTo(area.bar.offsetAt(v.bar.last.y, area.maxOffset))
		} else if dy != 0 {
			v.jumpTo(area.bar.dragged(v.offset, dy, area.maxOffset))
		}
		v.list.velocity = 0
		return scrollResult{moved: v.bar.justTapped || v.offset != before, busy: true}
	}

	if wheelY := wheelDeltaInViewport(area.wheel); wheelY != 0 && area.maxOffset > 0 {
		v.list.velocity = 0
		v.target = scrollPositionByWheel(v.target, wheelY, area.maxOffset, area.unitPx)
		return scrollResult{moved: true, busy: true}
	}

	delta := v.list.step(area.drag)
	if delta != 0 {
		v.jumpTo(max(0, min(v.offset-delta/area.unitPx, area.maxOffset)))
	}
	return scrollResult{
		tap:    v.list.last,
		tapped: v.list.justTapped,
		moved:  delta != 0,
		busy:   v.list.active,
	}
}

// scrollRowEpsilon は、計算の誤差で行が隠れていることにならないための余裕。
const scrollRowEpsilon = 0.01

// showRow は、row行目が全部見える所までスクロールさせる。
func (v *scrollView) showRow(row, visibleRows, rowCount int) {
	before := v.target
	v.target = max(0, min(v.target, float64(rowCount-visibleRows)))
	if top := float64(row); top < v.target-scrollRowEpsilon {
		v.target = top
	} else if bottom := float64(row - visibleRows + 1); bottom > v.target+scrollRowEpsilon {
		v.target = bottom
	}
	if v.target != before {
		v.list.velocity = 0
	}
}

// visibleRow は、row行目がスクロールで隠れたとき、いちばん近い見えている行を返す。
func (v *scrollView) visibleRow(row, visibleRows, rowCount int) int {
	first := int(math.Ceil(v.target - scrollRowEpsilon))
	last := int(math.Floor(v.target+scrollRowEpsilon)) + visibleRows - 1
	return max(0, min(max(first, min(row, last)), rowCount-1))
}
