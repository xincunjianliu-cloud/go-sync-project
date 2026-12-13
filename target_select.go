package main

import (
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// 対象選択(戦闘の敵・味方・アイテム、メニューのスキル・アイテム)のキー操作。
// 方向キーは1人(1体)ずつの対象だけを動き、「全体」には行かない。
// 「全体」はショートカットキー(allTargetKeyLabel)で選び、もう一度押すと1人に戻る。
// タップ・クリックでは、今まで通り「全体」の箱を押して選ぶ。

// allTargetKeyLabel は「全体」のショートカットキーの名前。PCでは「全体」の箱の
// 右に出す。
const allTargetKeyLabel = "Shift"

func isAllTargetTogglePressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyShift) ||
		inpututil.IsKeyJustPressed(ebiten.KeyShiftLeft) ||
		inpututil.IsKeyJustPressed(ebiten.KeyShiftRight)
}

// splitAllTarget は、対象の一覧optionsを、1人ずつの対象と「全体」の番号に分ける。
// optionsにallIdxが無ければ(全体を選べなければ)all=-1。
func splitAllTarget(options []int, allIdx int) (singles []int, all int) {
	all = -1
	for _, o := range options {
		if o == allIdx {
			all = allIdx
			continue
		}
		singles = append(singles, o)
	}
	return singles, all
}

// moveTargetCursor は対象選択のカーソルをキーで動かし、動いたらtrueを返す。
// singlesは1人ずつ選べる対象、allIdxは「全体」の番号(選べなければ-1)。
// 方向キー(step)はsinglesの中だけを動く。「全体」にいるときに方向キーを
// 押すと、下ならsinglesの最初、上なら最後に戻る。ショートカットキー
// (togglePressed)では「全体」とsinglesの最初を行き来する。全体しか選べない
// とき(singlesが空)は動かない。
func moveTargetCursor(cur *int, step int, togglePressed bool, singles []int, allIdx int) bool {
	toggle := allIdx >= 0 && len(singles) > 0 && togglePressed
	if allIdx >= 0 && *cur == allIdx {
		switch {
		case len(singles) == 0:
			return false
		case step > 0 || toggle:
			*cur = singles[0]
		case step < 0:
			*cur = singles[len(singles)-1]
		default:
			return false
		}
		return true
	}
	if toggle {
		*cur = allIdx
		return true
	}
	if !slices.Contains(singles, *cur) && len(singles) > 0 && step != 0 {
		*cur = singles[0]
		return true
	}
	return moveAmongOptions(cur, step, singles)
}

// drawAllTargetKeyHint は、PCのとき「全体」の箱rの右に、ショートカットキーの
// 名前を出す(メニューの「全快」の「H」と同じ出し方)。
func drawAllTargetKeyHint(screen *ebiten.Image, game *Game, r tapRect) {
	if game.MobileMode {
		return
	}
	drawTextAligned(screen, allTargetKeyLabel, game.FontFace(ctrlLabelFontSize), r.x+r.w+autoHealKeyGapX, r.y+r.h/2, uiColorText, text.AlignStart, text.AlignCenter)
}
