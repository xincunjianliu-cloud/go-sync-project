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

// itemCountOffsetX は個数を描き始める位置(右端から左へのずれ)。2桁ぶんの幅を空けて、
// 1桁でも2桁でも「x」の位置をそろえる。3桁以上は、右にはみ出さないよう左へ伸ばす。
func itemCountOffsetX(count string, face text.Face) float64 {
	return max(text.Advance("x99", face), text.Advance(count, face))
}

// battleItemNameScaleX はアイテムの名前を横に縮める割合。長い名前だけ、個数に
// 重ならない幅まで縮める。
func battleItemNameScaleX(name, count string, face text.Face) float64 {
	room := battleSubCountLocalX - itemCountOffsetX(count, face) - battleSubItemCountGap - battleSubTextLocalX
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

	scrollOffset := s.itemScroll.offset
	firstVisible := int(math.Floor(scrollOffset))
	clip := s.battleItemListClip(len(items))
	listRect := image.Rect(int(clip.x), int(clip.y), int(clip.x+clip.w), int(clip.y+clip.h))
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

		itemFace := s.game.FontFace(battleSubItemFontSize)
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

		drawText(dst, count, itemFace, windowX+battleSubCountLocalX-itemCountOffsetX(count, itemFace), baseY, labelCol)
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
