package main

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (s *BattleScene) currentItemDescription() string {
	items := s.battleUsableItems()
	if s.itemIndex >= len(items) {
		return ""
	}
	def, _ := GetItemDef(items[s.itemIndex].ItemID)
	return def.Description
}

func (s *BattleScene) drawItemSubMenu(screen *ebiten.Image) {
	items := s.battleUsableItems()
	drawBattleSubWindow(screen)
	itemFace := s.game.FontFace(battleListFontSize)
	countFace := s.game.FontFace(battleSubItemCountFontSize)
	battleSubGrid.draw(screen, len(items), s.itemScroll.offset, func(dst *ebiten.Image, i int, rowRect tapRect) {
		slot := items[i]
		def, _ := GetItemDef(slot.ItemID)
		selected := i == s.itemIndex
		labelCol := keyHintColor(selected, true)

		// 1マスは2段で、上の段に名前、下の段の右に個数を置く。
		drawBattleRowBox(dst, rowRect, selected)
		nameX, nameY := battleListNamePoint(rowRect)
		count := fmt.Sprintf("x%d", slot.Count)
		drawTextAligned(dst, def.Name, itemFace, nameX, nameY, labelCol, text.AlignStart, text.AlignCenter)
		// 個数は右端をそろえる(桁が変わっても一の位が動かない)。
		drawTextAligned(dst, count, countFace, battleRowCountRight(rowRect), rowRect.y+battleSubLowerLineY, labelCol, text.AlignEnd, text.AlignCenter)
	})
}

func (s *BattleScene) drawItemTargetUI(screen *ebiten.Image) {
	isAll := s.itemTargetIndex == partySize

	def, _ := GetItemDef(s.pendingItemID)
	if allowSingle, allowAll := itemTargetModes(def); allowAll {
		s.drawAllTargetRow(screen, isAll, allowSingle)
	}

	for i := range partySize {
		// 「全体」のときは、効く味方(復活なら倒れている味方、ほかは生きている味方)にだけ手を出す。
		if s.itemTargetIndex == i || isAll && itemTargetValid(s.game, def, i) {
			s.drawAllyTargetCursor(screen, i, -16)
		}
	}
}

func (s *BattleScene) itemTargetDescription() string {
	def, _ := GetItemDef(s.pendingItemID)
	return def.Description
}
