package main

import (
	"image/color"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// コマンドの枠。たたかう・スキル・アイテム・たいき・巻き戻し・にげるを、
// スキルやアイテムの一覧と同じ枠(battleSubPanelGeometry)に1行ずつ並べる。
// スキルやアイテムを選ぶと、同じ枠の中身がその一覧に変わる。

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

// battleCommandRow は、cmdsの中でのcommandIndexの行。見つからなければ0行目。
func (s *BattleScene) battleCommandRow(cmds []int) int {
	for row, cmd := range cmds {
		if cmd == s.commandIndex {
			return row
		}
	}
	return 0
}

// battleCommandRowAt はrow行目のコマンドの箱(スクロールする前の位置)。
// 箱の大きさはスキル・アイテムと同じ(battleListBoxAt)。
func battleCommandRowAt(row int) tapRect {
	return battleListBoxAt(row)
}

// battleCommandRowRect はcmdの行の箱の、スクロールが一番上のときの位置
// (チュートリアルはスクロールを一番上にして描く)。
// cmdが並んでいなければok=false。
func (s *BattleScene) battleCommandRowRect(cmd int) (r tapRect, ok bool) {
	for row, c := range s.battleCommandList() {
		if c == cmd {
			return battleCommandRowAt(row), true
		}
	}
	return tapRect{}, false
}

// 1行ずつの四角い箱。選んでいる行の箱も大きさは同じで、色と縁と左の手で示す。
const (
	battleRowBoxInsetY    = 4.0 // 行の上下の端から箱までの隙間
	battleRowBoxBorder    = 2.0
	battleRowBoxBorderSel = 3.0
	battleCommandFontSize = battleListFontSize
)

var (
	battleRowBoxFill    = color.RGBA{14, 16, 28, 220}
	battleRowBoxFillSel = color.RGBA{44, 38, 18, 235}
	battleRowBoxLine    = color.RGBA{190, 196, 215, 255}
	battleRowBoxLineSel = uiColorSelect
)

// battleRowBoxRect は、rowの押せる範囲の中に描く箱の四角。選んでいてもいなくても同じ。
func battleRowBoxRect(row tapRect) tapRect {
	return tapRect{x: row.x, y: row.y + battleRowBoxInsetY, w: row.w, h: row.h - battleRowBoxInsetY*2}
}

// drawBattleRowBox はrowの箱を描き、その四角を返す。選んでいる箱には、
// 左に手を添える(手の指先が箱の左の縁に来る)。
func (s *BattleScene) drawBattleRowBox(dst *ebiten.Image, row tapRect, selected bool, cursorFace text.Face) tapRect {
	box := battleRowBoxRect(row)
	fill, line, border := battleRowBoxFill, battleRowBoxLine, battleRowBoxBorder
	if selected {
		fill, line, border = battleRowBoxFillSel, battleRowBoxLineSel, battleRowBoxBorderSel
	}
	fillRect(dst, box.x, box.y, box.w, box.h, fill)
	strokeRectInside(dst, box, border, line)
	if selected {
		drawSelectCursorAligned(dst, cursorFace, box.x+4, box.y+box.h/2, uiColorSelect, text.AlignEnd, text.AlignCenter)
	}
	return box
}

func (s *BattleScene) drawCommandPanel(screen *ebiten.Image) {
	cmds := s.battleCommandList()
	face := s.game.FontFace(battleCommandFontSize)
	drawBattleList(screen, len(cmds), s.commandScroll.offset, func(dst *ebiten.Image, row int, rowRect tapRect) {
		cmd := cmds[row]
		selected := cmd == s.commandIndex
		s.drawBattleRowBox(dst, rowRect, selected, face)
		col := keyHintColor(selected, s.battleCommandEnabled(cmd))
		// 名前はスキル・アイテムと同じ大きさ・同じ高さ。
		x, y := battleListNamePoint(rowRect)
		// PCでは、そのコマンドを選ぶ数字キーを名前の左に出し、名前はその分右に
		// ずらす(スマホはキーが無いので、スキル・アイテムと同じ位置)。大きさは
		// スキル名と、色は名前と同じ(keyHintColorのルール)。
		if !s.game.MobileMode {
			key := drawKeyCap(dst, s.game, strconv.Itoa(row+1), battleCommandKeyFontSize, x, y, col, text.AlignStart, text.AlignCenter)
			x = key.x + key.w + battleCommandKeyGapX
		}
		drawTextAligned(dst, battleCommandLabel(cmd), face, x, y, col, text.AlignStart, text.AlignCenter)
	})
}

// battleCommandKeyGapX は、コマンドの数字キーの右端から名前の左端まで。
const battleCommandKeyGapX = keyLabelGapX

// battleCommandKeyFontSize は、コマンドの名前の左に出す数字キーの文字の大きさ。
// スキル名と同じ大きさ。
const battleCommandKeyFontSize = battleSubSkillFontSize
