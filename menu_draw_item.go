package main

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	itemRowStartY     = 75.0
	itemRowGapY       = 55.0
	itemCountFontSize = 25.0
	itemCountX        = 915.0 // 個数の右端(桁が変わっても一の位が動かないよう右でそろえる)

	itemScrollBarRightGap = 12.0
	itemScrollBarMinH     = 24.0
	itemScrollBarTrackH   = 440.0
)

func (m *MenuScene) drawItemListMenu(screen *ebiten.Image) {
	items := m.menuItems()
	if len(items) == 0 {
		return
	}

	scrollOffset := m.itemListScroll.offset
	firstVisible := int(math.Floor(scrollOffset))
	visibleRows := menuItemVisibleRowCount(len(items))
	lastVisible := min(firstVisible+visibleRows+1, len(items))
	viewport := m.menuItemListViewport(len(items))
	dst := clipRows(screen, viewport.y, viewport.y+viewport.h)

	// 使う相手を選んでいる間は、スキルと同じく決めたアイテムだけ白で残して一覧を沈ませる。
	// 黄色は「今操作しているところ」＝パーティ側の▶だけにする。
	choosingTarget := m.menuState == menuStateItemTarget

	for i := firstVisible; i < lastVisible; i++ {
		slot := items[i]
		def, ok := GetItemDef(slot.ItemID)
		if !ok {
			continue
		}
		rowCenterY := itemRowStartY + float64(i)*itemRowGapY - scrollOffset*itemRowGapY

		selected := false
		switch m.menuState {
		case menuStateItemList:
			selected = i == m.itemListIndex
		case menuStateItemTarget:
			selected = slot.ItemID == m.pendingItemID
		}

		nameCol := uiColorText
		if !def.UsableInField {
			nameCol = uiColorDisabled
		} else if selected {
			nameCol = uiColorSelect
		}
		if choosingTarget {
			if selected {
				nameCol = uiColorText
			} else {
				nameCol = dimMenuColor(nameCol)
			}
		}

		nameFace := m.game.FontFace(skillNameFontSize)
		if selected {
			drawSelectCursorAligned(dst, nameFace, skillNameX, rowCenterY, nameCol, text.AlignStart, text.AlignCenter)
		}
		drawTextAligned(dst, def.Name, nameFace, skillNameX+text.Advance("▶ ", nameFace), rowCenterY, nameCol, text.AlignStart, text.AlignCenter)

		count := fmt.Sprintf("x%d", slot.Count)
		countFace := m.game.FontFace(itemCountFontSize)
		drawTextAligned(dst, count, countFace, itemCountX, rowCenterY, nameCol, text.AlignEnd, text.AlignCenter)
	}

	barX, trackY, trackHeight, thumbY, thumbH, ok := menuItemScrollBarGeometryAtOffset(len(items), firstVisible, min(firstVisible+visibleRows, len(items)), scrollOffset)
	if ok {
		trackCol, thumbCol := scrollBarTrackColor, scrollBarCursorColor
		if choosingTarget {
			trackCol, thumbCol = dimScrollBarColor(trackCol), dimScrollBarColor(thumbCol)
		}
		fillRect(screen, barX, trackY, scrollBarTrackWidth, trackHeight, trackCol)
		fillRect(screen, barX, thumbY, scrollBarCursorWidth, thumbH, thumbCol)
	}
}

// dimScrollBarColor はスクロールバーの色を一覧と同じ明るさまで沈ませる（透けぐあいはそのまま）。
func dimScrollBarColor(c color.NRGBA) color.NRGBA {
	const k = dimMenuScale
	return color.NRGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), c.A}
}
