package main

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// メニューのステータスボックスは、位置(x/y/行間/レベルx/アイコン位置)以外
// すべてバトル側の定数・関数をそのまま使う。数値/バーはdrawStatusBox
// （battle_draw_panels.go、statusValueOffsetX / statusHPBarY / statusMPBarY /
// statusValueGapAboveBar / statusBlockW など battle_types.go 参照）、
// 名前のフォントサイズもpartyNameFontSize（battle_types.go）を流用する。
// メニュー画面独自に定数化してよいのは以下の6つ（ブロックの位置x/y、行間、
// レベルのx位置、アイコンの位置x/y）だけで、それ以外はここで新しく定数や
// 描画ロジックを作らないこと。カーソル「▶」は名前の描画位置から自動で
// 逆算して置くので、個別の位置調整は不要（かつ用意しない）。
const (
	menuStatusOffsetX  = 280.0
	menuStatusStartY   = 40.0
	menuStatusSpacingY = 116.0
	menuStatusLevelX   = 110.0

	// アイコン画像のオフセット（右端合わせ/縦中央合わせの基準座標からのずれ）。
	menuStatusIconOffsetX = -5.0
	menuStatusIconOffsetY = 38.0
)

const (
	cmdListFontSize = 23.0
	cmdListStartX   = 20.0
	cmdListStartY   = 30.0
	cmdListRowGapY  = 40.0
)

const (
	menuFrameLeft   = 15.0
	menuFrameTop    = 8.0
	menuFrameRight  = gameWidth - menuFrameLeft
	menuFrameBottom = gameHeight - menuFrameTop

	menuFrameDividerX = 190.0
	menuFrameDividerY = 364.0

	menuLineWidth = 2.0
)

func drawMenuBgFrame(screen *ebiten.Image) {
	w := menuLineWidth

	fillRect(screen, menuFrameLeft, menuFrameTop, menuFrameRight-menuFrameLeft, w, uiColorMenuLine)
	fillRect(screen, menuFrameLeft, menuFrameBottom-w, menuFrameRight-menuFrameLeft, w, uiColorMenuLine)
	fillRect(screen, menuFrameLeft, menuFrameTop, w, menuFrameBottom-menuFrameTop, uiColorMenuLine)
	fillRect(screen, menuFrameRight-w, menuFrameTop, w, menuFrameBottom-menuFrameTop, uiColorMenuLine)

	fillRect(screen, menuFrameDividerX-w/2, menuFrameTop, w, menuFrameBottom-menuFrameTop, uiColorMenuLine)

	fillRect(screen, menuFrameLeft, menuFrameDividerY-w/2, menuFrameDividerX-menuFrameLeft+w/2, w, uiColorMenuLine)
}

const (
	confirmPanelW           = 480.0
	confirmPanelH           = 190.0
	confirmPanelBorderWidth = 2.0
	confirmFontSize         = 22.0

	confirmImageOffsetX = 0.0
	confirmImageOffsetY = 0.0

	confirmTextOffsetX = 0.0
	confirmTextOffsetY = 35.0

	confirmChoiceOffsetX = 0.0
	confirmChoiceStartY  = 108.0
	confirmChoiceGap     = 32.0
)

func (m *MenuScene) drawCommandList(screen *ebiten.Image) {
	cmdFace := m.game.FontFace(cmdListFontSize)
	cmdArrowGap := text.Advance("▶ ", cmdFace)
	for i, cmdName := range m.commands {
		baseX, baseY := cmdListStartX, cmdListStartY+float64(i)*cmdListRowGapY
		col := uiColorText
		if i == m.menuIndex {
			col = uiColorSelect
			arrowOp := &text.DrawOptions{}
			arrowOp.GeoM.Translate(baseX, baseY)
			arrowOp.ColorScale.ScaleWithColor(col)
			text.Draw(screen, "▶", cmdFace, arrowOp)
		}
		cmdOp := &text.DrawOptions{}
		cmdOp.GeoM.Translate(baseX+cmdArrowGap, baseY)
		cmdOp.ColorScale.ScaleWithColor(col)
		text.Draw(screen, cmdName, cmdFace, cmdOp)
	}
}

func (m *MenuScene) allTargetRowState() (allowed, selected bool) {
	switch m.menuState {
	case menuStateSkillSub:
		return true, false
	case menuStateHealTarget:
		return true, m.healTargetIndex == partySize
	case menuStateItemTarget:
		def, ok := GetItemDef(m.pendingItemID)
		if !ok {
			return false, false
		}
		allowAll := def.Target == TargetAll || def.Target == TargetBoth
		return allowAll, allowAll && m.itemTargetIndex == partySize
	}
	return false, false
}

const drawAllTargetRowBoxH = 30.0

// drawAllTargetRowBoxW is the menu "全体" box's width (the icon-to-bar span
// it's centered on is 220 wide).
const drawAllTargetRowBoxW = 180.0

// drawAllTargetRowYOffset raises the menu "全体" row above its default spot
// (the slot a 5th party row would take); smaller values move it down.
const drawAllTargetRowYOffset = 6.0

// allTargetRowBox returns the menu "全体" box (also used by the 全快 button,
// which takes the same slot while the "全体" row is hidden): drawAllTargetRowBoxW
// wide, centered on the span from the party icon's left edge to the right end
// of the HP/MP bars drawn by drawStatusBox. centerY is the row's text line.
func (m *MenuScene) allTargetRowBox(statusX float64) (box tapRect, centerY float64) {
	y := menuStatusStartY + partySize*menuStatusSpacingY - drawAllTargetRowYOffset
	iconW := float64(m.game.PartyIconImgs[0].Bounds().Dx())
	spanLeft := statusX - iconW + menuStatusIconOffsetX
	spanRight := statusX + statusBlockW
	boxW := drawAllTargetRowBoxW
	return tapRect{
		x: (spanLeft+spanRight)/2 - boxW/2,
		y: y - drawAllTargetRowBoxH/2,
		w: boxW,
		h: drawAllTargetRowBoxH,
	}, y
}

func (m *MenuScene) drawAllTargetRow(screen *ebiten.Image, statusX float64) {
	allowed, selected := m.allTargetRowState()
	if !allowed {
		return
	}

	box, y := m.allTargetRowBox(statusX)

	interactive := m.menuState == menuStateHealTarget || m.menuState == menuStateItemTarget

	col := uiColorText
	boxFillCol := color.RGBA{45, 45, 55, 200}
	if !interactive {
		col = uiColorDisabled
	}
	if selected {
		col = uiColorSelect
		boxFillCol = color.RGBA{41, 58, 94, 220}
	}

	boxX, boxY, boxW := box.x, box.y, box.w

	fillRect(screen, boxX, boxY, boxW, drawAllTargetRowBoxH, boxFillCol)

	nameFace := m.game.FontFace(partyNameFontSize)
	textCenterX := boxX + boxW/2

	if selected {
		const bw = 2.0
		fillRect(screen, boxX, boxY, boxW, bw, col)
		fillRect(screen, boxX, boxY+drawAllTargetRowBoxH-bw, boxW, bw, col)
		fillRect(screen, boxX, boxY, bw, drawAllTargetRowBoxH, col)
		fillRect(screen, boxX+boxW-bw, boxY, bw, drawAllTargetRowBoxH, col)

		nameW := text.Advance("全体", nameFace)
		arrowOp := &text.DrawOptions{}
		arrowOp.GeoM.Translate(textCenterX-nameW/2-6, y)
		arrowOp.PrimaryAlign = text.AlignEnd
		arrowOp.SecondaryAlign = text.AlignCenter
		arrowOp.ColorScale.ScaleWithColor(col)
		text.Draw(screen, "▶", nameFace, arrowOp)
	}

	nameOp := &text.DrawOptions{}
	nameOp.GeoM.Translate(textCenterX, y)
	nameOp.PrimaryAlign = text.AlignCenter
	nameOp.SecondaryAlign = text.AlignCenter
	nameOp.ColorScale.ScaleWithColor(col)
	text.Draw(screen, "全体", nameFace, nameOp)
}

func (m *MenuScene) Draw(screen *ebiten.Image) {
	if m.titleOptions {
		screen.Fill(color.RGBA{0, 0, 0, 255})
		drawBackButton(screen, m.game)

		titleOp := &text.DrawOptions{}
		titleOp.GeoM.Translate(titleMenuHeadingX, titleMenuHeadingY)
		titleOp.ColorScale.ScaleWithColor(uiColorText)
		text.Draw(screen, "オプション", m.game.FontFace(titleMenuHeadingFontSize), titleOp)

		m.drawVolumePanel(screen)
		if m.menuState == menuStateOptionResetConfirm {
			drawConfirmDialog(screen, m.game, "設定を初期値に戻しますか？", m.confirmIndex, confirmImageOffsetX)
		}
		if m.menuState == menuStateOptionResetDone {
			drawConfirmDialog(screen, m.game, "初期設定に戻しました", 0, confirmImageOffsetX, false)
		}
		m.drawMenuDescription(screen)
		return
	}

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(
		float64(gameWidth)/float64(m.game.MenuBgImg.Bounds().Dx()),
		float64(gameHeight)/float64(m.game.MenuBgImg.Bounds().Dy()),
	)
	screen.DrawImage(m.game.MenuBgImg, op)
	drawMenuBgFrame(screen)

	drawBackButton(screen, m.game)

	switch m.menuState {

	case menuStateStatus:
		m.drawCommandList(screen)
		m.drawStatusScreen(screen)
		if m.showReturnTitleConfirm {
			drawConfirmDialog(screen, m.game, "タイトル画面に戻りますか？\n※現在までの進行状況は失われます。", m.confirmIndex, confirmImageOffsetX)
		}
		m.drawMenuDescription(screen)
		return

	case menuStateSaveConfirm, menuStateLoadConfirm:
		m.drawCommandList(screen)
		drawSlotList(screen, m.game, m.slotIndex, m.slotData, m.slotThumbs, m.slotScrollTop, slotCardStartX, slotCardStartY, m.slotDragAccum, m.saveMode)

		line := "ロードしますか？\n※現在までの進行状況は失われます。"
		if m.menuState == menuStateSaveConfirm {
			line = "セーブしますか？\n※すでにセーブデータがある場合は上書きされます。"
		}
		drawConfirmDialog(screen, m.game, line, m.confirmIndex, confirmImageOffsetX)

		m.drawMenuDescription(screen)
		return

	case menuStateSaveDone:
		m.drawCommandList(screen)
		drawSlotList(screen, m.game, m.slotIndex, m.slotData, m.slotThumbs, m.slotScrollTop, slotCardStartX, slotCardStartY, m.slotDragAccum, m.saveMode)
		drawConfirmDialog(screen, m.game, m.saveResultMsg, 0, confirmImageOffsetX, false)
		m.drawMenuDescription(screen)
		return

	case menuStateSaveSlot, menuStateLoadSlot:
		m.drawCommandList(screen)
		drawSlotList(screen, m.game, m.slotIndex, m.slotData, m.slotThumbs, m.slotScrollTop, slotCardStartX, slotCardStartY, m.slotDragAccum, m.saveMode)
		if m.showReturnTitleConfirm {
			drawConfirmDialog(screen, m.game, "タイトル画面に戻りますか？\n※現在までの進行状況は失われます。", m.confirmIndex, confirmImageOffsetX)
		}
		m.drawMenuDescription(screen)
		return

	case menuStateOption, menuStateOptionResetConfirm, menuStateOptionResetDone:
		m.drawCommandList(screen)
		m.drawVolumePanel(screen)
		if m.menuState == menuStateOptionResetConfirm {
			drawConfirmDialog(screen, m.game, "設定を初期値に戻しますか？", m.confirmIndex, confirmImageOffsetX)
		}
		if m.menuState == menuStateOptionResetDone {
			drawConfirmDialog(screen, m.game, "初期設定に戻しました", 0, confirmImageOffsetX, false)
		}
		if m.showReturnTitleConfirm {
			drawConfirmDialog(screen, m.game, "タイトル画面に戻りますか？\n※現在までの進行状況は失われます。", m.confirmIndex, confirmImageOffsetX)
		}
		m.drawMenuDescription(screen)
		return
	}

	statusX := menuStatusOffsetX
	m.drawCommandList(screen)

	for i := range 4 {
		itemY := menuStatusStartY + float64(i)*menuStatusSpacingY

		isDead := m.game.PlayerHP[i] <= 0

		textColor := uiColorText
		inSkillCharMode := m.menuState == menuStateSkillCharSel ||
			m.menuState == menuStateSkillSub
		selectedSkillChar := i == m.skillCharIndex &&
			(inSkillCharMode || m.menuState == menuStateHealTarget)
		committedSkillChar := i == m.skillCharIndex &&
			(m.menuState == menuStateSkillSub || m.menuState == menuStateHealTarget)
		if selectedSkillChar && inSkillCharMode {
			textColor = uiColorSelect
		}
		if m.menuState == menuStateHealTarget &&
			(m.healTargetIndex == i || m.healTargetIndex == partySize) {
			textColor = uiColorSelect
		}
		if m.menuState == menuStateItemTarget &&
			(m.itemTargetIndex == i || m.itemTargetIndex == partySize) {
			textColor = uiColorSelect
		}
		if isDead {
			textColor = uiColorDead
		}
		alpha := 1.0
		if isDead {
			alpha = 0.4
		}

		img := m.game.PartyIconImgs[i]
		iw := float64(img.Bounds().Dx())
		ih := float64(img.Bounds().Dy())
		iconX := statusX - iw + menuStatusIconOffsetX
		iconY := itemY - ih/2 + menuStatusIconOffsetY
		if selectedSkillChar {
			spanLeft := iconX
			spanRight := statusX + statusBlockW
			backgroundAlpha := uint8(40)
			if committedSkillChar {
				backgroundAlpha = 70
			}
			fillRect(screen, spanLeft-4, itemY-6, spanRight-spanLeft+8, 88,
				color.RGBA{41, 58, 94, backgroundAlpha})
			if committedSkillChar {
				fillRect(screen, spanLeft-4, itemY-6, menuLineWidth, 88, uiColorSelect)
			}
		}
		if committedSkillChar {
			fillRect(screen, iconX-menuLineWidth, iconY-menuLineWidth,
				iw+menuLineWidth*2, menuLineWidth, uiColorSelect)
			fillRect(screen, iconX-menuLineWidth, iconY+ih,
				iw+menuLineWidth*2, menuLineWidth, uiColorSelect)
			fillRect(screen, iconX-menuLineWidth, iconY-menuLineWidth,
				menuLineWidth, ih+menuLineWidth*2, uiColorSelect)
			fillRect(screen, iconX+iw, iconY-menuLineWidth,
				menuLineWidth, ih+menuLineWidth*2, uiColorSelect)
		}
		iconOp := &ebiten.DrawImageOptions{}
		iconOp.GeoM.Translate(iconX, iconY)
		if isDead {
			iconOp.ColorScale.Scale(1, 1, 1, float32(alpha))
		}
		screen.DrawImage(img, iconOp)

		prefix := "  "
		if m.menuState == menuStateSkillCharSel && m.skillCharIndex == i {
			prefix = "▶ "
		}
		if m.menuState == menuStateHealTarget &&
			(m.healTargetIndex == i || m.healTargetIndex == partySize) {
			prefix = "▶ "
		}
		if m.menuState == menuStateItemTarget &&
			(m.itemTargetIndex == i || m.itemTargetIndex == partySize) {
			prefix = "▶ "
		}
		// 名前・カーソル・レベルはすべて同じフォント(partyNameFontSize、
		// battle_types.go)と同じ基準（partyNameOffsetX/Y、常に0、縦方向の
		// アラインも指定しない＝バトルのdrawBattleOutlinedTextと同じ既定値）
		// をstatusX/itemYに適用しただけの位置（個別の位置調整はしない）。
		nameFace := m.game.FontFace(partyNameFontSize)
		nameX := statusX + partyNameOffsetX
		nameY := itemY + partyNameOffsetY

		prefixOp := &text.DrawOptions{}
		prefixOp.GeoM.Translate(nameX-text.Advance(prefix, nameFace), nameY)
		prefixOp.ColorScale.ScaleWithColor(textColor)
		text.Draw(screen, prefix, nameFace, prefixOp)

		nameOp := &text.DrawOptions{}
		nameOp.GeoM.Translate(nameX, nameY)
		nameOp.ColorScale.ScaleWithColor(textColor)
		text.Draw(screen, PlayerNames[i], nameFace, nameOp)

		levelOp := &text.DrawOptions{}
		levelOp.GeoM.Translate(statusX+menuStatusLevelX, itemY+partyNameOffsetY)
		levelOp.ColorScale.ScaleWithColor(textColor)
		text.Draw(screen, fmt.Sprintf("Lv %d", m.game.PlayerLv[i]), nameFace, levelOp)

		valueColor := uiColorText
		if isDead {
			valueColor = uiColorDead
		}

		drawStatusBox(screen, m.game, statusX, itemY,
			m.game.PlayerHP[i], m.game.PlayerMaxHP[i],
			m.game.PlayerMP[i], m.game.PlayerMaxMP[i],
			alpha, valueColor, isDead)
	}

	m.drawAllTargetRow(screen, statusX)
	m.drawAutoHealButton(screen, statusX)

	skillPanelVisible := m.menuState == menuStateSkillSub || m.menuState == menuStateHealTarget
	itemPanelVisible := m.menuState == menuStateItemList || m.menuState == menuStateItemTarget

	if !skillPanelVisible && !itemPanelVisible {
		m.drawMinimap(screen)
	}

	if skillPanelVisible {
		m.drawSkillSubMenu(screen)
	}

	if itemPanelVisible {
		m.drawItemListMenu(screen)
	}

	if m.showReturnTitleConfirm {
		drawConfirmDialog(screen, m.game, "タイトル画面に戻りますか？\n※現在までの進行状況は失われます。", m.confirmIndex, confirmImageOffsetX)
	}

	m.drawMenuDescription(screen)
}

const (
	skillNameX        = 480.0
	skillRowStartY    = 90.0
	skillRowGapY      = 65.0
	skillNameFontSize = cmdListFontSize

	skillLevelStartX       = 710.0
	skillLevelGapX         = 90.0
	skillLevelOffsetY      = 0.0
	skillLevelFontSize     = 50.0
	skillLevelArrowOffsetX = 30.0
	skillGaugeOffsetY      = 20.0
	skillGaugeWidth        = 40.0
	skillGaugeHeight       = 10.0
	skillRequiredSPOffsetX = 23.0
	skillRequiredSPOffsetY = 16.0
	skillBottomFontSize    = 18.0
	skillSPHeaderFontSize  = 20.0

	skillSPHeaderX = 920.0
	skillSPHeaderY = 20.0
)

func (m *MenuScene) drawSkillSubMenu(screen *ebiten.Image) {
	spHeaderOp := &text.DrawOptions{}
	spHeaderOp.GeoM.Translate(skillSPHeaderX, skillSPHeaderY)
	spHeaderOp.PrimaryAlign = text.AlignEnd
	spHeaderOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, fmt.Sprintf("所持SP: %d", m.game.PlayerSP[m.skillCharIndex]), m.game.FontFace(skillSPHeaderFontSize), spHeaderOp)

	skills := m.game.CharacterSkills(m.skillCharIndex)

	for i, sk := range skills {
		if len(sk.Levels) == 0 {
			continue
		}
		if !m.game.IsSkillUnlocked(m.skillCharIndex, i) {
			continue
		}
		curLv := min(max(m.game.PlayerSkillLv[m.skillCharIndex][i], 1), len(sk.Levels))

		rowCenterY := skillRowStartY + float64(m.game.SkillDisplayRow(m.skillCharIndex, i))*skillRowGapY
		rowSelected := i == m.skillSubIndex

		curData := sk.Levels[curLv-1]
		usable := curData.IsHeal && m.game.PlayerMP[m.skillCharIndex] >= curData.MPCost

		nameCol := uiColorText
		if !usable {
			nameCol = uiColorDisabled
		}
		if rowSelected {
			if usable {
				nameCol = uiColorSelect
			}
		}

		nameFace := m.game.FontFace(skillNameFontSize)
		nameOp := &text.DrawOptions{}
		nameOp.GeoM.Translate(skillNameX, rowCenterY)
		nameOp.SecondaryAlign = text.AlignCenter
		nameOp.ColorScale.ScaleWithColor(nameCol)
		text.Draw(screen, sk.Name, nameFace, nameOp)

		for lv := 1; lv <= len(sk.Levels); lv++ {
			numX := skillLevelStartX + float64(lv-1)*skillLevelGapX
			col := uiColorLocked
			label := fmt.Sprintf("%d", lv)
			if lv <= curLv {
				col = uiColorText
				if !usable {
					col = uiColorDisabled
				}
			}

			selected := rowSelected && lv == m.skillLevelCursor
			if selected && usable && lv <= curLv {
				col = uiColorSelect
			}

			numCenterY := rowCenterY + skillLevelOffsetY
			numOp := &text.DrawOptions{}
			numOp.GeoM.Translate(numX, numCenterY)
			numOp.PrimaryAlign = text.AlignCenter
			numOp.SecondaryAlign = text.AlignCenter
			numOp.ColorScale.ScaleWithColor(col)
			text.Draw(screen, label, m.game.FontFace(skillLevelFontSize), numOp)

			if lv > curLv {
				gaugeX := numX - skillGaugeWidth/2
				gaugeY := numCenterY + skillGaugeOffsetY
				fillRect(screen, gaugeX, gaugeY, skillGaugeWidth, skillGaugeHeight, color.RGBA{45, 45, 55, 255})
				gaugeRatio := 0.0
				if selected {
					gaugeRatio = m.upgradeProgress
				}
				fillRect(screen, gaugeX, gaugeY, skillGaugeWidth*gaugeRatio, skillGaugeHeight, uiColorSelect)
			}

			if lv > curLv {
				requiredSP := "-"
				if cost := SkillUpgradeCost(sk, lv-1); cost > 0 {
					requiredSP = fmt.Sprintf("%d", cost)
				}
				spOp := &text.DrawOptions{}
				spOp.GeoM.Translate(numX+skillRequiredSPOffsetX, numCenterY+skillRequiredSPOffsetY)
				spOp.ColorScale.ScaleWithColor(uiColorLocked)
				text.Draw(screen, requiredSP, m.game.FontFace(skillBottomFontSize), spOp)
			}

			if selected {
				arrowOp := &text.DrawOptions{}
				arrowOp.GeoM.Translate(numX-skillLevelArrowOffsetX, numCenterY)
				arrowOp.SecondaryAlign = text.AlignCenter
				arrowOp.ColorScale.ScaleWithColor(uiColorSelect)
				text.Draw(screen, "▶", m.game.FontFace(skillNameFontSize), arrowOp)
			}
		}
	}
}
