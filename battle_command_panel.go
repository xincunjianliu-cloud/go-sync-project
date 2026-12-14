package main

import (
	"image/color"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
)

// コマンドの枠。たたかう・スキル・アイテム・たいき・巻き戻し・にげるを、
// 画面の右下の枠に3列×2段で並べる(battleCommandGrid)。スキルやアイテムを
// 選ぶと、その上に別の窓が開いて一覧(2列×3段)が出る(battleSubGrid)。

// cmdRewind は巻き戻し。cmdItemと同じく、十字のアイコンの番号(0〜3)の外に置く。
const cmdRewind = -2

// battleCommandList は、枠に上から並べるコマンド。巻き戻しはゲージの
// 仕組みが解禁されてから並ぶ。
func (s *BattleScene) battleCommandList() []int {
	cmds := []int{cmdNormalAttack, cmdSkill, cmdItem, cmdWait}
	if s.gaugeUnlocked {
		cmds = append(cmds, cmdRewind)
	}
	return append(cmds, cmdFlee)
}

func battleCommandLabel(cmd int) string {
	switch cmd {
	case cmdNormalAttack:
		return "たたかう"
	case cmdSkill:
		return "スキル"
	case cmdItem:
		return "アイテム"
	case cmdWait:
		return "たいき"
	case cmdRewind:
		return "巻き戻し"
	case cmdFlee:
		return "にげる"
	}
	return ""
}

// battleCommandEnabled は、いま選んで使えるか。使えないコマンドは灰色で描く。
func (s *BattleScene) battleCommandEnabled(cmd int) bool {
	switch cmd {
	case cmdItem:
		return s.hasAnyBattleUsableItem()
	case cmdWait:
		return s.hasFullPartyForSynergy()
	case cmdRewind:
		p := s.waitingActor
		return p >= 0 && p < partySize && s.canUseRewind(p)
	}
	return true
}

// battleCommandRow は、cmdsの中でのcommandIndexの番号。見つからなければ0番目。
func (s *BattleScene) battleCommandRow(cmds []int) int {
	for row, cmd := range cmds {
		if cmd == s.commandIndex {
			return row
		}
	}
	return 0
}

// battleCommandCell はrow番目のコマンドのマス。コマンドはスクロールしない。
func (s *BattleScene) battleCommandCell(row int) tapRect {
	return battleCommandGrid.cellAt(len(s.battleCommandList()), row, 0)
}

// battleCommandRowRect はcmdのマス。cmdが並んでいなければok=false。
func (s *BattleScene) battleCommandRowRect(cmd int) (r tapRect, ok bool) {
	for row, c := range s.battleCommandList() {
		if c == cmd {
			return s.battleCommandCell(row), true
		}
	}
	return tapRect{}, false
}

// 1マスごとの四角い箱。選んでいるマスの箱も大きさは同じで、色と縁で示す
// (マスの間は狭いので、箱の外に手は出さない)。
const (
	battleRowBoxBorder    = 2.0
	battleRowBoxBorderSel = 3.0
	// battleCommandFontSize はコマンドの名前の大きさ。ボタンは1段なので、
	// スマホでも読みやすいよう、スキル・アイテムの名前より大きくする。
	battleCommandFontSize = 22.0
)

var (
	battleRowBoxFill    = color.RGBA{14, 16, 28, 220}
	battleRowBoxFillSel = color.RGBA{44, 38, 18, 235}
	battleRowBoxLine    = color.RGBA{190, 196, 215, 255}
	battleRowBoxLineSel = uiColorSelect
)

// battleRowBoxRect は、マスcellの中に描く箱の四角。選んでいてもいなくても同じ。
func battleRowBoxRect(cell tapRect) tapRect {
	return tapRect{x: cell.x + battleCellInset, y: cell.y + battleCellInset, w: cell.w - battleCellInset*2, h: cell.h - battleCellInset*2}
}

// drawBattleRowBox はマスcellの箱を描き、その四角を返す。
func drawBattleRowBox(dst *ebiten.Image, cell tapRect, selected bool) tapRect {
	box := battleRowBoxRect(cell)
	fill, line, border := battleRowBoxFill, battleRowBoxLine, battleRowBoxBorder
	if selected {
		fill, line, border = battleRowBoxFillSel, battleRowBoxLineSel, battleRowBoxBorderSel
	}
	fillRect(dst, box.x, box.y, box.w, box.h, fill)
	strokeRectInside(dst, box, border, line)
	return box
}

func (s *BattleScene) drawCommandPanel(screen *ebiten.Image) {
	cmds := s.battleCommandList()
	battleCommandGrid.draw(screen, len(cmds), 0, func(dst *ebiten.Image, row int, cell tapRect) {
		cmd := cmds[row]
		selected := cmd == s.commandIndex
		box := drawBattleRowBox(dst, cell, selected)
		col := keyHintColor(selected, s.battleCommandEnabled(cmd))
		// PCでは、そのコマンドを選ぶ数字キーを名前の左に出す。キーはどの箱でも
		// 左端からbattleCommandKeyInsetX(キーの縦の列がそろう)。スマホは名前だけを
		// 箱の真ん中に置く。キーの色は名前と同じ(keyHintColorのルール)。
		key, label := strconv.Itoa(row+1), battleCommandLabel(cmd)
		left := box.x + battleCommandKeyInsetX
		if s.game.MobileMode {
			left = box.x + (box.w-keyedLabelWidth(s.game, key, battleCommandKeyFontSize, label, battleCommandFontSize, true))/2
		}
		drawKeyedLabel(dst, s.game, key, battleCommandKeyFontSize, label, battleCommandFontSize, left, box.y+box.h/2, col, true)
	})
}

const (
	// battleCommandKeyFontSize は、コマンドの名前の左に出す数字キーの文字の大きさ。
	battleCommandKeyFontSize = 18.0
	// battleCommandKeyInsetX は、箱の左端から数字キーの左端まで(スキル・アイテムの
	// 名前の左の余白とそろえる)。
	battleCommandKeyInsetX = battleSubTextLocalX - battleCellInset
)

var (
	battleSubWindowFill = color.RGBA{8, 10, 20, 225}
	battleSubWindowLine = color.RGBA{190, 196, 215, 255}
)

// drawBattleSubWindow は、スキル・アイテムの窓の枠と地を描く。
func drawBattleSubWindow(dst *ebiten.Image) {
	r := battleSubWindowRect()
	fillRect(dst, r.x, r.y, r.w, r.h, battleSubWindowFill)
	strokeRectInside(dst, r, battleRowBoxBorder, battleSubWindowLine)
}
