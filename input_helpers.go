package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

func isMenuCloseKeyPressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyM)
}

// isFieldMenuOpenKeyPressed はフィールドでメニューを開くキー。M のほか、
// ツクール製ゲームに慣れた人が最初に押す X・Esc でも開く。
// 右クリックやタッチの戻るボタンは含めない(isEscapePressedとは別)。
func isFieldMenuOpenKeyPressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyM) ||
		inpututil.IsKeyJustPressed(ebiten.KeyX) ||
		inpututil.IsKeyJustPressed(ebiten.KeyEscape)
}

// Alt+Enterはフルスクリーン切り替え(updateFullscreenShortcut)に使うので、
// Altを押している間のEnterは決定にしない。
func isConfirmKeyPressed() bool {
	return isConfirmKeyboardPressed() || fieldTouchActionPressed()
}

// isConfirmKeyboardPressed は決定のキーだけ。右下の丸いボタンを出していない画面では、
// ボタンのあった場所を触っても決定にならないように、こちらを使う。
func isConfirmKeyboardPressed() bool {
	enter := !isAltKeyDown() && (inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter))
	return enter ||
		inpututil.IsKeyJustPressed(ebiten.KeySpace) ||
		inpututil.IsKeyJustPressed(ebiten.KeyZ)
}

func isConfirmKeyDown() bool {
	return ebiten.IsKeyPressed(ebiten.KeyEnter) ||
		ebiten.IsKeyPressed(ebiten.KeyNumpadEnter) ||
		ebiten.IsKeyPressed(ebiten.KeySpace) ||
		ebiten.IsKeyPressed(ebiten.KeyZ)
}

// isEscapePressed はキャンセルのキー(Esc・X)と右クリック。画面の戻るボタンは
// 含めない(ボタンを描いている画面はisBackPressedを使う)。
func isEscapePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyEscape) ||
		inpututil.IsKeyJustPressed(ebiten.KeyX) ||
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
}

// isBackPressed はキャンセルのキーか、左下の戻るボタンのタップ。
// drawBackButtonで戻るボタンを描いている画面だけで使う。
func isBackPressed() bool {
	return isEscapePressed() || isTouchBackPressed()
}

// 左右を分けて調べる(IsKeyJustPressedは、左右をまとめたKeyControlでは働かない)。
func isSkipKeyPressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyControlLeft) ||
		inpututil.IsKeyJustPressed(ebiten.KeyControlRight)
}

func isAutoTogglePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyA)
}

func isLogTogglePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyL)
}

func isDashTogglePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyShiftLeft) ||
		inpututil.IsKeyJustPressed(ebiten.KeyShiftRight)
}

// charSwitchStep は、メニューで前後のキャラに切り替えるキー(Q・PageUpで前、
// E・PageDownで次)。前なら-1、次なら1、押していなければ0。
// 左右キーをLv選びに使うスキル画面でも、キャラを直接切り替えられるようにする。
func charSwitchStep() int {
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyQ) || inpututil.IsKeyJustPressed(ebiten.KeyPageUp):
		return -1
	case inpututil.IsKeyJustPressed(ebiten.KeyE) || inpututil.IsKeyJustPressed(ebiten.KeyPageDown):
		return 1
	}
	return 0
}

// pressedDigitKey は押した数字キー(1〜9。テンキーも可)。
// Shiftを押している間は、デバッグ用のShift+数字と重ならないよう数えない。
func pressedDigitKey() (int, bool) {
	if ebiten.IsKeyPressed(ebiten.KeyShift) {
		return 0, false
	}
	keys := [9][2]ebiten.Key{
		{ebiten.Key1, ebiten.KeyNumpad1}, {ebiten.Key2, ebiten.KeyNumpad2}, {ebiten.Key3, ebiten.KeyNumpad3},
		{ebiten.Key4, ebiten.KeyNumpad4}, {ebiten.Key5, ebiten.KeyNumpad5}, {ebiten.Key6, ebiten.KeyNumpad6},
		{ebiten.Key7, ebiten.KeyNumpad7}, {ebiten.Key8, ebiten.KeyNumpad8}, {ebiten.Key9, ebiten.KeyNumpad9},
	}
	for i, pair := range keys {
		if inpututil.IsKeyJustPressed(pair[0]) || inpututil.IsKeyJustPressed(pair[1]) {
			return i + 1, true
		}
	}
	return 0, false
}

// digitToIndex は数字キーdigit(1始まり)を、count個の並びの番号(0始まり)にする。
// 並びより大きい数字なら、clampがtrueなら最後に、falseなら選べない(ok=false)。
func digitToIndex(digit, count int, clamp bool) (int, bool) {
	if digit < 1 || count < 1 {
		return 0, false
	}
	if digit > count {
		if !clamp {
			return 0, false
		}
		digit = count
	}
	return digit - 1, true
}
