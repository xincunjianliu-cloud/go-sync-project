package main

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (s *BattleScene) currentItemDescription() string {
	items := s.battleUsableItems()
	if s.itemIndex < 0 || s.itemIndex >= len(items) {
		return ""
	}
	def, ok := GetItemDef(items[s.itemIndex].ItemID)
	if !ok {
		return ""
	}
	return def.Description
}

func (s *BattleScene) drawItemSubMenu(screen *ebiten.Image) {
	windowX, _, _, _ := s.battleSubPanelOrigin()

	items := s.battleUsableItems()
	if len(items) == 0 {
		return
	}

	itemFace := s.game.FontFace(battleSubItemFontSize)
	countFace := s.game.FontFace(battleSubItemCountFontSize)
	drawBattleList(screen, len(items), s.itemScroll.offset, func(dst *ebiten.Image, i int, rowRect tapRect) {
		slot := items[i]
		def, ok := GetItemDef(slot.ItemID)
		if !ok {
			return
		}
		labelCol := uiColorText
		selected := i == s.itemIndex
		if selected {
			labelCol = uiColorSelect
		}

		// 1行は2段で、上の段に名前、下の段の右に個数を置く。
		s.drawBattleRowBox(dst, rowRect, selected, itemFace)
		nameX, nameY := battleListNamePoint(rowRect)
		count := fmt.Sprintf("x%d", slot.Count)
		drawTextAligned(dst, def.Name, itemFace, nameX, nameY, labelCol, text.AlignStart, text.AlignCenter)
		// 個数は右端をそろえる(桁が変わっても一の位が動かない)。
		drawTextAligned(dst, count, countFace, battleRowCountRight(windowX), rowRect.y+battleSubLowerLineY, labelCol, text.AlignEnd, text.AlignCenter)
	})
}

func (s *BattleScene) drawItemTargetUI(screen *ebiten.Image) {
	isAll := s.itemTargetIndex == partySize

	def, ok := GetItemDef(s.pendingItemID)
	allowAll := ok && (def.Target == TargetAll || def.Target == TargetBoth)
	if allowAll {
		s.drawAllTargetRow(screen, isAll)
	}
	if ok && def.Target == TargetBoth {
		drawAllTargetKeyHint(screen, s.game, s.allTargetRowRect())
	}

	for i := range partySize {
		showArrow := isAll || s.itemTargetIndex == i
		if !showArrow {
			continue
		}

		s.drawAllyTargetCursor(screen, i, -16)
	}
}

func (s *BattleScene) itemTargetDescription() string {
	def, ok := GetItemDef(s.pendingItemID)
	if !ok {
		return ""
	}
	return def.Description
}
