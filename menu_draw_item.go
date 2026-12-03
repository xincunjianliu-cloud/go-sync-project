package main

import (
	"fmt"
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	itemRowStartY     = 75.0
	itemRowGapY       = 55.0
	itemCountFontSize = 25.0
	itemCountX        = 915.0

	itemScrollBarRightGap = 12.0
	itemScrollBarMinH     = 24.0
	itemScrollBarTrackH   = 440.0
)

func (m *MenuScene) drawItemListMenu(screen *ebiten.Image) {
	items := m.menuItems()
	if len(items) == 0 {
		return
	}

	scrollOffset := m.itemListScrollOffset
	firstVisible := int(math.Floor(scrollOffset))
	visibleRows := menuItemVisibleRowCount(len(items))
	lastVisible := min(firstVisible+visibleRows+1, len(items))
	viewport := m.menuItemListViewport(len(items))
	listRect := image.Rect(int(viewport.x), int(viewport.y), int(viewport.x+viewport.w), int(viewport.y+viewport.h))
	dst := screen.SubImage(listRect).(*ebiten.Image)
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

		nameFace := m.game.FontFace(skillNameFontSize)
		if selected {
			arrowOp := &text.DrawOptions{}
			arrowOp.GeoM.Translate(skillNameX, rowCenterY)
			arrowOp.SecondaryAlign = text.AlignCenter
			arrowOp.ColorScale.ScaleWithColor(nameCol)
			text.Draw(dst, "▶", nameFace, arrowOp)
		}
		nameOp := &text.DrawOptions{}
		nameOp.GeoM.Translate(skillNameX+text.Advance("▶ ", nameFace), rowCenterY)
		nameOp.SecondaryAlign = text.AlignCenter
		nameOp.ColorScale.ScaleWithColor(nameCol)
		text.Draw(dst, def.Name, nameFace, nameOp)

		countOp := &text.DrawOptions{}
		countOp.GeoM.Translate(itemCountX, rowCenterY)
		countOp.SecondaryAlign = text.AlignCenter
		countOp.PrimaryAlign = text.AlignEnd
		countOp.ColorScale.ScaleWithColor(nameCol)
		text.Draw(dst, fmt.Sprintf("x%d", slot.Count), m.game.FontFace(itemCountFontSize), countOp)
	}

	barX, trackY, trackHeight, thumbY, thumbH, ok := menuItemScrollBarGeometryAtOffset(len(items), firstVisible, min(firstVisible+visibleRows, len(items)), scrollOffset)
	if ok {
		fillRect(screen, barX, trackY, scrollBarTrackWidth, trackHeight, scrollBarTrackColor)
		fillRect(screen, barX, thumbY, scrollBarCursorWidth, thumbH, scrollBarCursorColor)
	}
}
