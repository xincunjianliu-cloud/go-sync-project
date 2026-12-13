package main

import (
	"image/color"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
)

// 対象選択(戦闘の敵・味方・アイテム、メニューのスキル・アイテム)のキー操作。
// 方向キーは1人(1体)ずつの対象だけを動き、「全体」には行かない。
// 「全体」は→で選び、←で1人に戻る(「全体」の箱は対象の集まりの右上に
// あるので、見た目の向きと同じ)。
// タップ・クリックでは、今まで通り「全体」の箱を押して選ぶ。

// allTargetKeyLabel は「全体」のショートカットキーの名前。PCでは「全体」の箱の
// 右に出す。
const allTargetKeyLabel = "→"

// allTargetSide は、対象選択で押された左右(→なら1、←なら-1、無ければ0)。
// 押した瞬間だけ(押しっぱなしでくり返さない)。
func allTargetSide() int {
	switch {
	case menuKeys.pressed(menuDirRight):
		return 1
	case menuKeys.pressed(menuDirLeft):
		return -1
	}
	return 0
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
// 押すと、下ならsinglesの最初、上なら最後に戻る。左右(side)では、→で
// 「全体」へ、←でsinglesの最初へ。全体しか選べないとき(singlesが空)は動かない。
func moveTargetCursor(cur *int, step, side int, singles []int, allIdx int) bool {
	if allIdx >= 0 && *cur == allIdx {
		switch {
		case len(singles) == 0:
			return false
		case step > 0 || side < 0:
			*cur = singles[0]
		case step < 0:
			*cur = singles[len(singles)-1]
		default:
			return false
		}
		return true
	}
	if allIdx >= 0 && len(singles) > 0 && side > 0 {
		*cur = allIdx
		return true
	}
	if !slices.Contains(singles, *cur) && len(singles) > 0 && step != 0 {
		*cur = singles[0]
		return true
	}
	return moveAmongOptions(cur, step, singles)
}

// allTargetContentsWidth は、「全体」の箱の中身(PCで1人と全体を切り替えられる
// ときは→キーと「全体」、それ以外は「全体」だけ)の幅。
func allTargetContentsWidth(game *Game, labelSize float64, showKey bool) float64 {
	return keyedLabelWidth(game, allTargetKeyLabel, ctrlLabelFontSize, "全体", labelSize, showKey)
}

// drawAllTargetCenteredContents は「全体」の箱rの中身を、→キーも含めたまとまりで
// 箱の真ん中に置き、その左端を返す(選択中の手はその左に出す)。
func drawAllTargetCenteredContents(dst *ebiten.Image, game *Game, r tapRect, centerY, labelSize float64, col color.Color, showKey bool) (left float64) {
	left = r.x + r.w/2 - allTargetContentsWidth(game, labelSize, showKey)/2
	drawKeyedLabel(dst, game, allTargetKeyLabel, ctrlLabelFontSize, "全体", labelSize, left, centerY, col, showKey)
	return left
}
