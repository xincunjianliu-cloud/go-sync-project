package main

import "math"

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
	bar       tapRect // スクロールバーが無ければ空
	thumbH    float64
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

func (v *scrollView) ease(dt, maxOffset float64) {
	v.target = max(0, min(v.target, maxOffset))
	v.offset = approachScrollPosition(v.offset, v.target, dt, maxOffset)
}

func (v *scrollView) update(dt float64, area scrollArea) scrollResult {
	if area.unitPx <= 0 {
		return scrollResult{}
	}
	v.ease(dt, area.maxOffset)

	position, changed, held := updateScrollBarPosition(&v.bar, area.bar, area.thumbH, v.offset, area.maxOffset)
	if changed {
		v.jumpTo(position)
	}
	if held {
		v.list.velocity = 0
		return scrollResult{moved: changed, busy: true}
	}

	if wheelY := wheelDeltaInViewport(area.wheel); wheelY != 0 && area.maxOffset > 0 {
		v.list.velocity = 0
		v.target = scrollPositionByWheel(v.target, wheelY, area.maxOffset, area.unitPx)
		return scrollResult{moved: true, busy: true}
	}

	delta := v.list.step(area.drag.x, area.drag.y, area.drag.w, area.drag.h)
	if delta != 0 {
		v.jumpTo(scrollPositionAfterDrag(v.offset, -delta/area.unitPx, 0, area.maxOffset))
	}
	return scrollResult{
		tap:    touchPoint{v.list.tapX, v.list.tapY},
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
