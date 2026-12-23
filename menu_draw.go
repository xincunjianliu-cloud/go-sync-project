package main

import (
	"fmt"
	"image/color"
	"slices"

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
	menuStatusLevelX   = 138.0 // 「Lv 30」の右端

	// アイコン画像のオフセット（右端合わせ/縦中央合わせの基準座標からのずれ）。
	menuStatusIconOffsetX = -5.0
	menuStatusIconOffsetY = 38.0
)

// 術者の印（assets/images/menu/ui/術者の印.png と 術者選択中.png）を置く位置。
// 顔アイコンの左上からのずれ。2枚とも同じ位置に置く。
// 素材の大きさを変えたら、ここで位置を合わせる。
const (
	menuCasterMarkOffsetX = -4.0
	menuCasterMarkOffsetY = -4.0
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
	// 黄色は「今操作しているところ」だけ。コマンドを決めて中（アイテム一覧・
	// スキル・確認画面など）に入ったら、決めたコマンドは▶ごと白で残す。
	operating := m.menuState == menuStateMain && !m.showReturnTitleConfirm
	for i, cmdName := range m.commands {
		baseX, baseY := cmdListStartX, cmdListStartY+float64(i)*cmdListRowGapY
		col := uiColorText
		if i == m.menuIndex {
			if operating {
				col = uiColorSelect
			}
			drawSelectCursor(screen, cmdFace, baseX, baseY, col)
		}
		drawText(screen, cmdName, cmdFace, baseX+cmdArrowGap, baseY, col)
	}
}

// allTargetRowState は、メニューの「全体」の箱を出すか(allowed)と、選ばれて
// いるか(selected)。箱は対象を選んでいるときだけ、それも全体を選べるスキル・
// アイテムのときだけ出す(スキルやアイテムを選んでいる間は出さない)。
func (m *MenuScene) allTargetRowState() (allowed, selected bool) {
	if !slices.Contains(m.menuTargetOptions(), partySize) {
		return false, false
	}
	switch m.menuState {
	case menuStateHealTarget:
		return true, m.healTargetIndex == partySize
	case menuStateItemTarget:
		return true, m.itemTargetIndex == partySize
	}
	return false, false
}

// menuTargetOptions は、いま対象を選んでいるスキル・アイテムの対象の一覧
// (1人ずつの番号と、全体ならpartySize)。対象を選んでいないときはnil。
func (m *MenuScene) menuTargetOptions() []int {
	switch m.menuState {
	case menuStateHealTarget:
		skills := m.game.CharacterSkills(m.skillCharIndex)
		skillIdx := m.pendingSkill - 1
		if skillIdx < 0 || skillIdx >= len(skills) {
			return nil
		}
		lv := min(max(m.pendingSkillLevel, 1), len(skills[skillIdx].Levels))
		return menuHealTargetOptions(m.game, skills[skillIdx].Levels[lv-1])
	case menuStateItemTarget:
		def, ok := GetItemDef(m.pendingItemID)
		if !ok {
			return nil
		}
		return itemTargetOptions(m.game, def)
	}
	return nil
}

// drawAllTargetRowBoxH は「全体」の箱(と全快ボタン)の高さ。
const drawAllTargetRowBoxH = 40.0

// menuAllTargetLabelFontSize は「全体」の箱と全快ボタンの文字の大きさ
// (パーティの名前より少し大きい)。キーの表示はctrlLabelFontSizeのまま。
const menuAllTargetLabelFontSize = 24.0

// drawAllTargetRowBoxTopAbove は、箱の上端が行の基準の高さ(5人目の段の位置)より
// どれだけ上か。箱を縦に大きくしても上端はここで止め、下にだけ伸ばす。
const drawAllTargetRowBoxTopAbove = 15.0

// drawAllTargetRowBoxW is the menu "全体" box's width (the icon-to-bar span
// it's centered on is 220 wide).
const drawAllTargetRowBoxW = 180.0

// drawAllTargetRowYOffset raises the menu "全体" row above its default spot
// (the slot a 5th party row would take); smaller values move it down.
const drawAllTargetRowYOffset = 6.0

// allTargetRowBox returns the menu "全体" box (also used by the 全快 button,
// which takes the same slot while the "全体" row is hidden): drawAllTargetRowBoxW
// wide, centered on the span from the party icon's left edge to the right end
// of the HP/MP bars drawn by drawStatusBox. centerY is the row's text line
// (the box's vertical centre).
func (m *MenuScene) allTargetRowBox(statusX float64) (box tapRect, centerY float64) {
	top := menuStatusStartY + partySize*menuStatusSpacingY - drawAllTargetRowYOffset - drawAllTargetRowBoxTopAbove
	iconW := float64(m.game.PartyIconImgs[0].Bounds().Dx())
	spanLeft := statusX - iconW + menuStatusIconOffsetX
	spanRight := statusX + statusBlockW
	boxW := drawAllTargetRowBoxW
	return tapRect{
		x: (spanLeft+spanRight)/2 - boxW/2,
		y: top,
		w: boxW,
		h: drawAllTargetRowBoxH,
	}, top + drawAllTargetRowBoxH/2
}

func (m *MenuScene) drawAllTargetRow(screen *ebiten.Image, statusX float64) {
	allowed, selected := m.allTargetRowState()
	if !allowed {
		return
	}

	box, y := m.allTargetRowBox(statusX)

	col := uiColorText
	boxFillCol := color.RGBA{45, 45, 55, 200}
	if selected {
		col = uiColorSelect
		boxFillCol = color.RGBA{41, 58, 94, 220}
	}

	fillRect(screen, box.x, box.y, box.w, box.h, boxFillCol)

	// 中身(PCで切り替えられるときは→キーと「全体」、それ以外は「全体」だけ)を
	// まとまりで箱の真ん中にそろえ、選択中の手はその左に出す。
	left := drawAllTargetCenteredContents(screen, m.game, box, y, menuAllTargetLabelFontSize, col, m.allTargetKeyUsable())

	if selected {
		const bw = 2.0
		strokeRectInside(screen, box, bw, col)

		drawSelectCursorAligned(screen, m.game.FontFace(menuAllTargetLabelFontSize), left-6, y, col, text.AlignEnd, text.AlignCenter)
	}
}

// allTargetKeyUsable は、いまの対象選択で、ショートカットキーで「全体」と
// 1人を切り替えられるか(1人も全体も選べるとき)。
func (m *MenuScene) allTargetKeyUsable() bool {
	singles, all := splitAllTarget(m.menuTargetOptions(), partySize)
	return all >= 0 && len(singles) > 0
}

// drawOptionScreen はオプション画面と、初期設定に戻すときの確認を描く。
func (m *MenuScene) drawOptionScreen(screen *ebiten.Image) {
	m.drawVolumePanel(screen)
	switch m.menuState {
	case menuStateOptionResetConfirm:
		drawConfirmDialog(screen, m.game, "設定を初期値に戻しますか？", m.confirmIndex, confirmImageOffsetX)
	case menuStateOptionResetDone:
		drawConfirmDialog(screen, m.game, "初期設定に戻しました", 0, confirmImageOffsetX, false)
	}
}

func (m *MenuScene) drawReturnTitleConfirm(screen *ebiten.Image) {
	if m.showReturnTitleConfirm {
		drawConfirmDialog(screen, m.game, "タイトル画面に戻りますか？\n※現在までの進行状況は失われます。", m.confirmIndex, confirmImageOffsetX)
	}
}

func (m *MenuScene) Draw(screen *ebiten.Image) {
	m.drawShaken(screen, m.drawContent)
}

func (m *MenuScene) drawContent(screen *ebiten.Image) {
	if m.titleOptions {
		screen.Fill(titleBackgroundColor)
		drawBackButton(screen, m.game)

		drawText(screen, "オプション", m.game.FontFace(titleMenuHeadingFontSize), titleMenuHeadingX, titleMenuHeadingY, uiColorText)

		m.drawOptionScreen(screen)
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
		m.drawReturnTitleConfirm(screen)
		m.drawMenuDescription(screen)
		return

	case menuStateSaveSlot, menuStateLoadSlot, menuStateSaveConfirm, menuStateLoadConfirm, menuStateSaveDone:
		m.drawCommandList(screen)
		drawSlotList(screen, m.game, m.slotIndex, m.slotData, m.slotThumbs, m.slotScroll.offset, slotCardStartX, slotCardStartY, m.saveMode)
		switch m.menuState {
		case menuStateSaveConfirm:
			drawConfirmDialog(screen, m.game, "セーブしますか？\n※すでにセーブデータがある場合は上書きされます。", m.confirmIndex, confirmImageOffsetX)
		case menuStateLoadConfirm:
			drawConfirmDialog(screen, m.game, "ロードしますか？\n※現在までの進行状況は失われます。", m.confirmIndex, confirmImageOffsetX)
		case menuStateSaveDone:
			drawConfirmDialog(screen, m.game, m.saveResultMsg, 0, confirmImageOffsetX, false)
		default:
			m.drawReturnTitleConfirm(screen)
		}
		m.drawMenuDescription(screen)
		return

	case menuStateOption, menuStateOptionResetConfirm, menuStateOptionResetDone:
		m.drawCommandList(screen)
		m.drawOptionScreen(screen)
		m.drawReturnTitleConfirm(screen)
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
		// 術者の名前が黄色なのは術者を選んでいる間だけ。決めた後(スキル選択中)は白。
		if selectedSkillChar && m.menuState == menuStateSkillCharSel {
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
		img := m.game.PartyIconImgs[i]
		iw := float64(img.Bounds().Dx())
		ih := float64(img.Bounds().Dy())
		iconX := statusX - iw + menuStatusIconOffsetX
		iconY := itemY - ih/2 + menuStatusIconOffsetY
		// 術者の印は素材。決めた後は術者の印.png、選んでいる途中のカーソル位置は
		// 術者選択中.png。どちらも顔アイコンの左上を基準に置き、
		// アイコン・名前・HP/MPより奥に描く。
		var markImg *ebiten.Image
		if committedSkillChar {
			markImg = m.game.MenuCasterMarkImg
		} else if selectedSkillChar {
			markImg = m.game.MenuCasterSelectImg
		}
		if markImg != nil {
			markOp := &ebiten.DrawImageOptions{}
			markOp.GeoM.Translate(iconX+menuCasterMarkOffsetX, iconY+menuCasterMarkOffsetY)
			screen.DrawImage(markImg, markOp)
		}
		iconOp := &ebiten.DrawImageOptions{}
		iconOp.GeoM.Translate(iconX, iconY)
		if isDead {
			iconOp.ColorScale.ScaleAlpha(0.4)
		}
		screen.DrawImage(img, iconOp)

		cursorOn := (m.menuState == menuStateSkillCharSel && m.skillCharIndex == i) ||
			(m.menuState == menuStateHealTarget &&
				(m.healTargetIndex == i || m.healTargetIndex == partySize)) ||
			(m.menuState == menuStateItemTarget &&
				(m.itemTargetIndex == i || m.itemTargetIndex == partySize))
		// 名前・カーソル・レベルはすべて同じフォント(partyNameFontSize、
		// battle_types.go)と同じ基準（partyNameOffsetX/Y、常に0、縦方向の
		// アラインも指定しない＝バトルの名前と同じ既定値）
		// をstatusX/itemYに適用しただけの位置（個別の位置調整はしない）。
		nameFace := m.game.FontFace(partyNameFontSize)
		nameX := statusX + partyNameOffsetX
		nameY := itemY + partyNameOffsetY

		if cursorOn {
			drawSelectCursor(screen, nameFace, nameX-text.Advance("▶ ", nameFace), nameY, textColor)
		}

		drawText(screen, PlayerNames[i], nameFace, nameX, nameY, textColor)

		drawTextAligned(screen, fmt.Sprintf("Lv %d", m.game.PlayerLv[i]), nameFace, statusX+menuStatusLevelX, itemY+partyNameOffsetY, textColor, text.AlignEnd, text.AlignStart)

		valueColor := uiColorText
		if isDead {
			valueColor = uiColorDead
		}

		// 倒れている仲間は色(valueColorと灰色のバー)だけで暗くする。さらに薄くすると
		// 数字が背景に沈んで読めない。
		drawStatusBox(screen, m.game, menuStatusLayout, statusX, itemY, statusBlockW,
			m.game.PlayerHP[i], m.game.PlayerMaxHP[i],
			m.game.PlayerMP[i], m.game.PlayerMaxMP[i],
			1, valueColor, isDead)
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

	m.drawReturnTitleConfirm(screen)

	m.drawMenuDescription(screen)
}

const (
	skillNameX        = 480.0
	skillRowStartY    = 90.0
	skillRowGapY      = 65.0
	skillNameFontSize = cmdListFontSize

	skillLevelStartX       = 703.0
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

// dimMenuColor は操作していない側の一覧を沈ませる色（不透明のまま暗くする）。
func dimMenuColor(c color.RGBA) color.RGBA {
	const k = dimMenuScale
	return color.RGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), c.A}
}

// dimMenuScale は沈ませるときの明るさ（元の色の何倍にするか）。画像（鍵など）にも使う。
const dimMenuScale = 0.4

// 鍵（assets/images/menu/ui/鍵.png）の位置。未解放のレベルの数字の中心に画像の中心を
// 合わせたうえでのずれ。
const (
	skillLockOffsetX = 0.0
	skillLockOffsetY = 0.0
)

func (m *MenuScene) drawSkillSubMenu(screen *ebiten.Image) {
	drawTextAligned(screen, fmt.Sprintf("所持SP: %d", m.game.PlayerSP[m.skillCharIndex]), m.game.FontFace(skillSPHeaderFontSize), skillSPHeaderX, skillSPHeaderY, uiColorText, text.AlignEnd, text.AlignStart)

	skills := m.game.CharacterSkills(m.skillCharIndex)

	// 回復する相手を選んでいる間は、決めたスキルとレベルだけ白で残して一覧を沈ませる。
	// 黄色は「今操作しているところ」＝パーティ側の▶だけにする。
	choosingTarget := m.menuState == menuStateHealTarget
	chosenSkill, chosenLv := m.pendingSkill-1, max(m.pendingSkillLevel, 1)
	shade := func(c color.RGBA, chosen bool) color.RGBA {
		if !choosingTarget {
			return c
		}
		if chosen {
			return uiColorText
		}
		return dimMenuColor(c)
	}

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
		drawTextAligned(screen, sk.Name, nameFace, skillNameX, rowCenterY, shade(nameCol, i == chosenSkill), text.AlignStart, text.AlignCenter)

		for lv := 1; lv <= len(sk.Levels); lv++ {
			numX := skillLevelStartX + float64(lv-1)*skillLevelGapX
			col := uiColorLockedLevel
			label := fmt.Sprintf("%d", lv)
			if lv <= curLv {
				col = uiColorText
				if !usable {
					col = uiColorDisabled
				}
			}

			selected := rowSelected && lv == m.skillLevelCursor
			chosen := i == chosenSkill && lv == chosenLv
			if selected && usable && lv <= curLv {
				col = uiColorSelect
			}

			numCenterY := rowCenterY + skillLevelOffsetY
			drawTextAligned(screen, label, m.game.FontFace(skillLevelFontSize), numX, numCenterY, shade(col, chosen), text.AlignCenter, text.AlignCenter)

			if lv > curLv && m.game.SkillLockImg != nil {
				// 未解放のレベルの数字の上に鍵の素材（鍵.png）を重ねる。数字の中心が基準。
				lock := m.game.SkillLockImg
				lockOp := &ebiten.DrawImageOptions{}
				lockOp.GeoM.Translate(
					numX-float64(lock.Bounds().Dx())/2+skillLockOffsetX,
					numCenterY-float64(lock.Bounds().Dy())/2+skillLockOffsetY)
				if choosingTarget {
					lockOp.ColorScale.Scale(dimMenuScale, dimMenuScale, dimMenuScale, 1)
				}
				screen.DrawImage(lock, lockOp)
			}

			if lv > curLv {
				gaugeX := numX - skillGaugeWidth/2
				gaugeY := numCenterY + skillGaugeOffsetY
				fillRect(screen, gaugeX, gaugeY, skillGaugeWidth, skillGaugeHeight, shade(color.RGBA{45, 45, 55, 255}, false))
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
				drawText(screen, requiredSP, m.game.FontFace(skillBottomFontSize), numX+skillRequiredSPOffsetX, numCenterY+skillRequiredSPOffsetY, shade(uiColorLocked, false))
			}

			if selected {
				drawSelectCursorAligned(screen, m.game.FontFace(skillNameFontSize), numX-skillLevelArrowOffsetX, numCenterY, shade(uiColorSelect, chosen), text.AlignStart, text.AlignCenter)
			}
		}
	}
}
