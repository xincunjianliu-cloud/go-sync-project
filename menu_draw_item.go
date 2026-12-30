package main

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	itemRowStartY     = 75.0
	itemRowGapY       = 55.0
	itemCountFontSize = 25.0
	itemCountX        = 915.0 // 個数の右端(桁が変わっても一の位が動かないよう右でそろえる)

	itemScrollBarX = 930.0
	menuScrollBarH = 440.0
)

func (m *MenuScene) drawItemListMenu(screen *ebiten.Image) {
	items := m.menuItems()
	if len(items) == 0 {
		return
	}
	offset := m.itemListScroll.offset
	area := m.itemListScrollArea(len(items))
	dst := clipRows(screen, area.wheel.y, area.wheel.y+area.wheel.h)

	// 使う相手を選んでいる間は、スキルと同じく決めたアイテムだけ白で残して一覧を沈ませる。
	// 黄色は「今操作しているところ」＝パーティ側の▶だけにする。
	choosingTarget := m.menuState == menuStateItemTarget
	nameFace, countFace := m.game.FontFace(skillNameFontSize), m.game.FontFace(itemCountFontSize)
	first := int(offset)
	for i := first; i < min(first+menuItemVisibleRowCount(len(items))+1, len(items)); i++ {
		def, _ := GetItemDef(items[i].ItemID)
		y := itemRowStartY + (float64(i)-offset)*itemRowGapY
		selected := i == m.itemListIndex
		col := keyHintColor(selected && !choosingTarget, def.UsableInField)
		if choosingTarget && !selected {
			col = dimColor(col, uiDimScale)
		}
		if selected {
			drawSelectCursorAligned(dst, nameFace, skillNameX, y, col, text.AlignStart, text.AlignCenter)
		}
		drawTextAligned(dst, def.Name, nameFace, skillNameX+text.Advance("▶ ", nameFace), y, col, text.AlignStart, text.AlignCenter)
		drawTextAligned(dst, fmt.Sprintf("x%d", items[i].Count), countFace, itemCountX, y, col, text.AlignEnd, text.AlignCenter)
	}

	brightness := 1.0
	if choosingTarget {
		brightness = uiDimScale
	}
	area.bar.draw(screen, offset, area.maxOffset, brightness)
}
