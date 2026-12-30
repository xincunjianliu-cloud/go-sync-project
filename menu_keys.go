package main

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// 選択操作のキー入力。メニュー・戦闘・確認画面など、カーソルを動かす所は
// すべてここの menuStepY / menuStepX / menuPressX を使う。
//
//   - 押した瞬間に1回動き、押し続けるとくり返し動く。
//   - 一覧の端では止まる(ループしない)。
//   - 2つの方向を同時に押したら、後から押した方だけが動く。
//   - 前の画面から押しっぱなしのキーでは動かない。フィールドを歩いたまま
//     戦闘やメニューに入っても、カーソルが勝手に動かない。
const (
	menuRepeatDelayTicks = 20
	menuRepeatEvery      = 5
	// 音量などのスライダーは1%ずつ動くので、くり返しを速くする。
	menuSliderRepeatEvery = 2
)

type menuDir int

const (
	menuDirUp menuDir = iota
	menuDirDown
	menuDirLeft
	menuDirRight
	menuDirCount
)

var menuDirKeys = [menuDirCount][2]ebiten.Key{
	menuDirUp:    {ebiten.KeyUp, ebiten.KeyW},
	menuDirDown:  {ebiten.KeyDown, ebiten.KeyS},
	menuDirLeft:  {ebiten.KeyLeft, ebiten.KeyA},
	menuDirRight: {ebiten.KeyRight, ebiten.KeyD},
}

// menuKeyInput は1フレーム分の入力。
type menuKeyInput struct {
	just [menuDirCount]bool
	held [menuDirCount]bool
	// other は方向以外のキーやタップ。画面が変わるきっかけなので、
	// 押しっぱなしの方向キーはここで打ち切る。
	other bool
}

type menuKeyRepeat struct {
	// valid は、押し始めてからずっとカーソル操作に使われているか。
	valid [menuDirCount]bool
	ticks [menuDirCount]int
	// used は、前のフレームで選択画面がキーを見たか。
	used bool
}

var menuKeys menuKeyRepeat

func readMenuKeyInput() menuKeyInput {
	var in menuKeyInput
	isDirKey := func(k ebiten.Key) bool {
		for _, keys := range menuDirKeys {
			if k == keys[0] || k == keys[1] {
				return true
			}
		}
		return false
	}
	for dir, keys := range menuDirKeys {
		for _, k := range keys {
			in.just[dir] = in.just[dir] || inpututil.IsKeyJustPressed(k)
			in.held[dir] = in.held[dir] || ebiten.IsKeyPressed(k)
		}
	}
	for _, k := range inpututil.AppendJustPressedKeys(nil) {
		in.other = in.other || !isDirKey(k)
	}
	in.other = in.other || len(justPressedTouchPoints()) > 0 ||
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
	return in
}

// update は毎フレーム1回、シーンの更新より先に呼ぶ。
func (r *menuKeyRepeat) update(in menuKeyInput) {
	for dir := range menuDirCount {
		switch {
		case in.just[dir]:
			r.valid[dir] = true
			r.ticks[dir] = 1
		case in.held[dir] && r.valid[dir] && r.used && !in.other:
			r.ticks[dir]++
		default:
			r.valid[dir] = false
			r.ticks[dir] = 0
		}
	}
	r.used = false
}

// wait は、選択画面が開く途中(暗転や確認画面の入力待ち)に呼ぶ。この間に
// 押されたキーは捨てずに、操作できるようになった所で押したことにする。
func (r *menuKeyRepeat) wait() {
	r.used = true
	r.ticks = [menuDirCount]int{}
}

// fires は、このフレームでdirの方向に動くかを返す。
func (r *menuKeyRepeat) fires(dir menuDir, every int) bool {
	r.used = true
	for other := range menuDirCount {
		if other != dir && r.ticks[other] > 0 && r.ticks[other] < r.ticks[dir] {
			return false
		}
	}
	return repeatFires(r.ticks[dir], every)
}

// repeatFires は、押し始めからticks目のフレームで動くか(押した瞬間と、少し待ってから
// everyごと)。
func repeatFires(ticks, every int) bool {
	return ticks == 1 || ticks > menuRepeatDelayTicks && (ticks-menuRepeatDelayTicks)%every == 0
}

// menuStep は、キーで動かす向き(minusのキーなら-1、plusなら1、動かないなら0)。
func menuStep(minus, plus menuDir, every int) int {
	switch {
	case menuKeys.fires(minus, every):
		return -1
	case menuKeys.fires(plus, every):
		return 1
	}
	return 0
}

// menuStepY は上下キーで動かす行数(上なら-1、下なら1、動かないなら0)。
func menuStepY() int { return menuStep(menuDirUp, menuDirDown, menuRepeatEvery) }

// menuStepX は左右キーで動かす数(左なら-1、右なら1、動かないなら0)。
func menuStepX() int { return menuStep(menuDirLeft, menuDirRight, menuRepeatEvery) }

// menuPressX はmenuStepXと同じだが、押した瞬間だけで、押し続けてもくり返さない。
// ON/OFFの切り替えのように、くり返すと困る所で使う。
func menuPressX() int { return menuStep(menuDirLeft, menuDirRight, math.MaxInt) }
