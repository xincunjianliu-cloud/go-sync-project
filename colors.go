package main

import "image/color"

var (
	uiColorText = color.RGBA{255, 255, 255, 255}

	uiColorBlack = color.RGBA{0, 0, 0, 255}

	// uiColorBackdrop は、絵の無い所の地。タイトルとそこから開くロード・オプション、
	// マップの外側、背景の絵が読めなかった戦闘、お試しモード、マップのまちがいの画面。
	uiColorBackdrop = color.RGBA{30, 30, 30, 255}

	uiColorSelect = color.RGBA{255, 220, 80, 255}

	uiColorDisabled = color.RGBA{140, 140, 140, 255}

	// 未解放のスキルレベルの数字と、その必要SP（使える/使えないとは無関係）
	uiColorLocked = color.RGBA{130, 110, 200, 255}

	// HP・MPのバーと、回復したときの数字。暗くすると、戦闘の背景で数字が読みにくくなる。
	uiColorHP = color.RGBA{100, 214, 152, 255}
	uiColorMP = color.RGBA{108, 152, 236, 255}

	// 残り少ないHPの数字や、読み込みの失敗などの知らせ。
	uiColorDanger = color.RGBA{255, 100, 100, 255}

	// uiColorBoxFill と uiColorBoxLine は、プログラムで描く箱・窓・帯の地と線の色。
	// バトルログ、コマンド、スキル・アイテムの窓、確認の窓、「全体」「全快」、会話や
	// メニューのボタン、メニューの枠線などで共通。
	// 選んでいる箱は、地はそのままで、線と文字をuiColorSelectにして示す。
	uiColorBoxFill = color.RGBA{0, 0, 0, 217} // 濃さ85%
	uiColorBoxLine = uiColorText

	// 透ける黒は、箱の地(uiColorBoxFill)とこの幕の2段階だけ。会話ログの後ろの幕、
	// スティックの台、キーの中。web/index.htmlの一時停止の幕も同じ濃さ。
	uiColorVeil = color.RGBA{0, 0, 0, 153} // 濃さ60%

	// 透ける白は2段階だけ。Halfは丸ボタンの輪とスクロールの線など、Faintは後ろが
	// 見えるように薄く出すスティックと丸ボタン。
	uiColorHalf  = color.NRGBA{255, 255, 255, 128} // 濃さ50%
	uiColorFaint = color.NRGBA{255, 255, 255, 70}  // 濃さ27%

	// バーのたまっていない所(EXP・音量・スキルの強化・読み込み)。web/index.htmlの
	// 読み込みのバーも同じ色。戦闘とメニューのHPとMPのバーだけは、それぞれの色を暗く
	// したものを使う。
	uiColorBarEmpty = color.RGBA{70, 70, 70, 255}
)

// 暗く沈ませるときの明るさ（元の色の何倍にするか）。
const (
	// uiDimScale は、操作していない側、話していない立ち絵、ステータス画面で選んでいない顔。
	// uiColorVeilを上に重ねたのと同じ暗さになる。
	uiDimScale = 0.4
	// uiDownedScale は倒れた仲間。生き返らせるか決めるときにHPとMPを見るので、
	// 数字が読めるようにuiDimScaleより明るくする。
	uiDownedScale = 0.55
)

// dimColor はcをk倍の明るさに沈ませた色（不透明のまま暗くする）。
func dimColor(c color.RGBA, k float64) color.RGBA {
	return color.RGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), c.A}
}

// keyHintColor はショートカットキーの表示(コマンドの数字、「全体」の→、
// 「全快」のH、Esc・M・A・L・Ctrlなど)の色。ゲーム全体のルール:
// キーで操作するもの(ボタン・行)の名前と同じ色にする。普段は白、選ばれて
// いるときは黄色、今は使えないときだけ灰色(使えないのが優先)。
// キーの表示だけ別の色(いつも灰色など)にすると、使えないように見えるので、
// キーの表示の色は必ずこの関数で決める。形は必ずdrawKeyCap(key_cap.go)の
// キーボードのキーのような四角にする。
func keyHintColor(selected, enabled bool) color.RGBA {
	switch {
	case !enabled:
		return uiColorDisabled
	case selected:
		return uiColorSelect
	default:
		return uiColorText
	}
}
