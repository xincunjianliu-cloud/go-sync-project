package main

import (
	"fmt"
	"image"
	"math"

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

// battleItemNameScaleX はアイテムの名前を横に縮める割合。長い名前だけ、個数に
// 重ならない幅まで縮める。
func battleItemNameScaleX(name, count string, face text.Face) float64 {
	room := battleSubCountLocalX - text.Advance(count, face) - battleSubItemCountGap - battleSubTextLocalX
	return min(1, room/text.Advance(name, face))
}

func (s *BattleScene) drawItemSubMenu(screen *ebiten.Image) {
	windowX, windowY, _, _ := s.battleSubPanelOrigin()

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(windowX, windowY)
	screen.DrawImage(s.game.SkillPanelImg, op)

	items := s.battleUsableItems()
	if len(items) == 0 {
		return
	}

	scrollOffset := s.itemScrollOffset
	firstVisible := int(math.Floor(scrollOffset))
	viewport := s.battleItemListViewport(len(items))
	listRect := image.Rect(int(viewport.x), int(viewport.y), int(viewport.x+viewport.w), int(viewport.y+viewport.h))
	dst := screen.SubImage(listRect).(*ebiten.Image)
	_, panelTop, _, panelHeight := s.battleSubPanelOrigin()
	panelBottom := min(panelTop+panelHeight, float64(gameHeight))
	visibleRows := visibleBattleItemRowCount(len(items), panelTop, panelBottom)
	lastVisible := min(firstVisible+visibleRows+1, len(items))
	for i := firstVisible; i < lastVisible; i++ {
		slot := items[i]
		def, ok := GetItemDef(slot.ItemID)
		if !ok {
			continue
		}
		labelCol := uiColorText
		selected := i == s.itemIndex
		if selected {
			labelCol = uiColorSelect
		}

		itemFace := s.game.FontFace(18)
		baseX, rowY := battleSubPanelTextPoint(windowX, windowY, i)
		baseY := rowY - scrollOffset*battleSubRowHeight
		if selected {
			drawText(dst, "▶", itemFace, baseX-text.Advance("▶ ", itemFace), baseY, labelCol)
		}
		count := fmt.Sprintf("x%d", slot.Count)
		nameOp := &text.DrawOptions{}
		nameOp.GeoM.Scale(battleItemNameScaleX(def.Name, count, itemFace), 1)
		nameOp.GeoM.Translate(baseX, baseY)
		nameOp.ColorScale.ScaleWithColor(labelCol)
		text.Draw(dst, def.Name, itemFace, nameOp)

		drawTextAligned(dst, count, itemFace, windowX+battleSubCountLocalX, baseY, labelCol, text.AlignEnd, text.AlignStart)
	}

	barX, trackY, trackHeight, thumbY, thumbH, ok := s.battleItemScrollBarGeometryAtOffset(len(items), firstVisible, min(firstVisible+visibleRows, len(items)), scrollOffset)
	if ok {
		fillRect(screen, barX, trackY, scrollBarTrackWidth, trackHeight, scrollBarTrackColor)
		fillRect(screen, barX, thumbY, scrollBarCursorWidth, thumbH, scrollBarCursorColor)
	}
}

func (s *BattleScene) drawItemTargetUI(screen *ebiten.Image) {
	isAll := s.itemTargetIndex == partySize

	def, ok := GetItemDef(s.pendingItemID)
	allowAll := ok && (def.Target == TargetAll || def.Target == TargetBoth)
	if allowAll {
		s.drawAllTargetRow(screen, isAll)
	}

	for i := range partySize {
		centerX := s.partyScreenX[i]
		centerY := s.partyScreenY[i]

		showArrow := isAll || s.itemTargetIndex == i
		if !showArrow {
			continue
		}

		drawBattleTargetCursor(screen, centerX-16, centerY+20, s.game.FontFace(15))
	}
}

func (s *BattleScene) itemTargetDescription() string {
	def, ok := GetItemDef(s.pendingItemID)
	if !ok {
		return ""
	}
	return def.Description
}
