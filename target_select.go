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

// allTargetKeyLabel は「全体」のショートカットキーの名前。PCでは「全体」の箱の中で、
// 文字の左に出す。
const allTargetKeyLabel = "→"

// partyTargetOptions は、対象がtargetの物を使える相手の一覧。1人ずつ選べるなら
// validな味方の番号、全体に使えるなら「全体」の番号(partySize)が入る。
func partyTargetOptions(target SkillTarget, valid func(i int) bool) []int {
	var options []int
	for i := range partySize {
		if target != TargetAll && valid(i) {
			options = append(options, i)
		}
	}
	if target == TargetAll || target == TargetBoth {
		options = append(options, partySize)
	}
	return options
}

// splitAllTarget は、対象の一覧optionsを、1人ずつの対象と「全体」の番号(partySize)に
// 分ける。全体を選べなければall=-1。
func splitAllTarget(options []int) (singles []int, all int) {
	all = -1
	for _, o := range options {
		if o == partySize {
			all = partySize
		} else {
			singles = append(singles, o)
		}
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
