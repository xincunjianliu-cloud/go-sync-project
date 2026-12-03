package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

func isMenuCloseKeyPressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyM)
}

// Alt+Enterはフルスクリーン切り替え(updateFullscreenShortcut)に使うので、
// Altを押している間のEnterは決定にしない。
func isConfirmKeyPressed() bool {
	enter := !isAltKeyDown() && (inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter))
	return enter ||
		inpututil.IsKeyJustPressed(ebiten.KeySpace) ||
		inpututil.IsKeyJustPressed(ebiten.KeyZ) ||
		fieldTouchActionPressed()
}

func isConfirmKeyDown() bool {
	return ebiten.IsKeyPressed(ebiten.KeyEnter) ||
		ebiten.IsKeyPressed(ebiten.KeyNumpadEnter) ||
		ebiten.IsKeyPressed(ebiten.KeySpace) ||
		ebiten.IsKeyPressed(ebiten.KeyZ)
}

func isEscapePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyEscape) ||
		inpututil.IsKeyJustPressed(ebiten.KeyX) ||
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) ||
		isTouchBackPressed()
}

func isSkipKeyPressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyControl) ||
		inpututil.IsKeyJustPressed(ebiten.KeyControlLeft) ||
		inpututil.IsKeyJustPressed(ebiten.KeyControlRight)
}

func isAutoTogglePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyA)
}

func isLogTogglePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyL)
}

func isDashTogglePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyShift) ||
		inpututil.IsKeyJustPressed(ebiten.KeyShiftLeft) ||
		inpututil.IsKeyJustPressed(ebiten.KeyShiftRight)
}

func pressedDigitKey() (int, bool) {
	keys := [9]ebiten.Key{
		ebiten.Key1, ebiten.Key2, ebiten.Key3,
		ebiten.Key4, ebiten.Key5, ebiten.Key6,
		ebiten.Key7, ebiten.Key8, ebiten.Key9,
	}
	for i, k := range keys {
		if inpututil.IsKeyJustPressed(k) {
			return i + 1, true
		}
	}
	return 0, false
}
