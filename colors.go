package main

import "image/color"

var (
	uiColorText = color.RGBA{255, 255, 255, 255}

	uiColorSelect = color.RGBA{255, 220, 80, 255}

	uiColorDisabled = color.RGBA{140, 140, 140, 255}

	// 未解放のスキルレベル専用（使える/使えないとは無関係）
	uiColorLocked = color.RGBA{130, 110, 200, 255}

	// 未解放のスキルレベルの数字（鍵の下）。必要SP(uiColorLocked)より暗くする。
	uiColorLockedLevel = color.RGBA{75, 65, 115, 255}

	uiColorDead = color.RGBA{90, 70, 70, 255}

	uiColorDanger = color.RGBA{255, 100, 100, 255}

	uiColorPanelBg = color.NRGBA{0, 0, 0, 210}

	uiColorConfirmBg = color.NRGBA{0, 0, 0, 240}

	uiColorMenuLine = color.RGBA{235, 240, 240, 230}
)

// keyHintColor はショートカットキーの表示(コマンドの数字、「全体」の→、
// 「全快」のH、Esc・M・A・L・Ctrlなど)の色。ゲーム全体のルール:
// キーで操作するもの(ボタン・行)の名前と同じ色にする。普段は白、選ばれて
// いるときは黄色、今は使えないときだけ灰色(使えないのが優先)。
// キーの表示だけ別の色(いつも灰色など)にすると、使えないように見えるので、
// キーの表示の色は必ずこの関数で決める。形は必ずdrawKeyCap(key_cap.go)の
// キーボードのキーのような四角にする。
func keyHintColor(selected, enabled bool) color.Color {
	switch {
	case !enabled:
		return uiColorDisabled
	case selected:
		return uiColorSelect
	default:
		return uiColorText
	}
}
