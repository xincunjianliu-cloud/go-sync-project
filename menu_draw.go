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

// 術者の印（assets/images/menu/ui/caster_mark.png と caster_select.png）を置く位置。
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
	const w = menuLineWidth
	strokeRectInside(screen, tapRect{x: menuFrameLeft, y: menuFrameTop, w: menuFrameRight - menuFrameLeft, h: menuFrameBottom - menuFrameTop}, w, uiColorBoxLine)
	fillRect(screen, menuFrameDividerX-w/2, menuFrameTop, w, menuFrameBottom-menuFrameTop, uiColorBoxLine)
	fillRect(screen, menuFrameLeft, menuFrameDividerY-w/2, menuFrameDividerX-menuFrameLeft+w/2, w, uiColorBoxLine)
}

func (m *MenuScene) drawCommandList(screen *ebiten.Image) {
	cmdFace := m.game.FontFace(cmdListFontSize)
	cmdArrowGap := text.Advance("▶ ", cmdFace)
	// 黄色は「今操作しているところ」だけ。コマンドを決めて中（アイテム一覧・
	// スキル・確認画面など）に入ったら、決めたコマンドは▶ごと白で残す。
	operating := m.menuState == menuStateMain && !m.showReturnTitleConfirm
	for i, cmd := range menuCommands {
		baseX, baseY := cmdListStartX, cmdListStartY+float64(i)*cmdListRowGapY
		col := keyHintColor(operating && i == m.menuIndex, true)
		if i == m.menuIndex {
			drawSelectCursor(screen, cmdFace, baseX, baseY, col)
		}
		drawText(screen, cmd.name, cmdFace, baseX+cmdArrowGap, baseY, col)
	}
}

// menuTargetOptions は、いま対象を選んでいるスキル・アイテムの対象の一覧
// (1人ずつの番号と、全体ならpartySize)。対象を選んでいないときはnil。
func (m *MenuScene) menuTargetOptions() []int {
	switch m.menuState {
	case menuStateHealTarget:
		return menuHealTargetOptions(m.game, m.selectedSkillLevel())
	case menuStateItemTarget:
		return itemTargetOptions(m.game, m.selectedItem())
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
// which takes the same slot while the "全体" row is hidden), centered on the
// span from the party icon's left edge to the right end of the HP/MP bars
// drawn by drawStatusBox.
func (m *MenuScene) allTargetRowBox() tapRect {
	iconW := float64(m.game.PartyIconImgs[0].Bounds().Dx())
	centerX := menuStatusOffsetX + (menuStatusIconOffsetX-iconW+statusBlockW)/2
	return tapRect{
		x: centerX - drawAllTargetRowBoxW/2,
		y: menuStatusStartY + partySize*menuStatusSpacingY - drawAllTargetRowYOffset - drawAllTargetRowBoxTopAbove,
		w: drawAllTargetRowBoxW,
		h: drawAllTargetRowBoxH,
	}
}

// drawAllTargetRow は「全体」の箱を描く。対象を選んでいるときだけ、それも全体を
// 選べるスキル・アイテムのときだけ出す。
func (m *MenuScene) drawAllTargetRow(screen *ebiten.Image) {
	singles, all := splitAllTarget(m.menuTargetOptions())
	if all < 0 {
		return
	}
	selected := m.targetIndex == partySize
	col := keyHintColor(selected, true)
	box := m.allTargetRowBox()
	centerY := box.y + box.h/2
	drawUIBox(screen, box, selected)

	// 中身(1人と全体を切り替えられるときは→キーと「全体」、それ以外は「全体」だけ)を
	// まとまりで箱の真ん中にそろえ、選択中の手はその左に出す。
	left := drawAllTargetCenteredContents(screen, m.game, box, centerY, menuAllTargetLabelFontSize, col, len(singles) > 0)
	if selected {
		drawSelectCursorAligned(screen, m.game.FontFace(menuAllTargetLabelFontSize), left-6, centerY, col, text.AlignEnd, text.AlignCenter)
	}
}

func (m *MenuScene) drawContent(screen *ebiten.Image) {
	if m.titleOptions {
		screen.Fill(uiColorBackdrop)
		drawText(screen, "オプション", m.game.FontFace(titleMenuHeadingFontSize), titleMenuHeadingX, titleMenuHeadingY, uiColorText)
	} else {
		screen.DrawImage(m.game.MenuBgImg, nil)
		drawMenuBgFrame(screen)
		m.drawCommandList(screen)
	}
	drawBackButton(screen, m.game)

	switch m.menuState {
	case menuStateStatus:
		m.drawStatusScreen(screen)
	case menuStateSaveSlot, menuStateLoadSlot, menuStateSaveConfirm, menuStateLoadConfirm, menuStateSaveDone:
		m.slots.draw(screen, m.game)
	case menuStateOption, menuStateOptionResetConfirm, menuStateOptionResetDone:
		m.drawOptionPanel(screen)
	default:
		m.drawPartyRows(screen)
		m.drawAllTargetRow(screen)
		m.drawAutoHealButton(screen)
		switch m.menuState {
		case menuStateSkillSub, menuStateHealTarget:
			m.drawSkillSubMenu(screen)
		case menuStateItemList, menuStateItemTarget:
			m.drawItemListMenu(screen)
		default:
			m.drawMinimap(screen)
		}
	}
	m.drawDialog(screen)
	m.drawMenuDescription(screen)
}

// drawDialog は、開いている確認などの窓を描く。
func (m *MenuScene) drawDialog(screen *ebiten.Image) {
	if m.showReturnTitleConfirm {
		drawConfirmDialog(screen, m.game, "タイトル画面に戻りますか？\n※現在までの進行状況は失われます。", m.confirmIndex)
		return
	}
	if m.upgradeMsgShown() {
		drawMessageDialog(screen, m.game, m.upgradeMsg)
		return
	}
	switch m.menuState {
	case menuStateSaveConfirm:
		drawConfirmDialog(screen, m.game, "セーブしますか？\n※すでにセーブデータがある場合は上書きされます。", m.confirmIndex)
	case menuStateLoadConfirm:
		drawConfirmDialog(screen, m.game, "ロードしますか？\n※現在までの進行状況は失われます。", m.confirmIndex)
	case menuStateSaveDone:
		drawMessageDialog(screen, m.game, m.saveResultMsg)
	case menuStateOptionResetConfirm:
		drawConfirmDialog(screen, m.game, "設定を初期値に戻しますか？", m.confirmIndex)
	case menuStateOptionResetDone:
		drawMessageDialog(screen, m.game, "初期設定に戻しました")
	}
}

func (m *MenuScene) drawPartyRows(screen *ebiten.Image) {
	choosingTarget := m.menuState == menuStateHealTarget || m.menuState == menuStateItemTarget
	// 名前・カーソル・レベルはすべて同じフォント(partyNameFontSize、
	// battle_types.go)で描く。
	face := m.game.FontFace(partyNameFontSize)
	for i := range partySize {
		x, y := menuStatusOffsetX, menuStatusStartY+float64(i)*menuStatusSpacingY
		dead := m.game.PlayerHP[i] <= 0
		// 術者の名前が黄色なのは術者を選んでいる間だけ。決めた後(スキル選択中)は白。
		selected := m.menuState == menuStateSkillCharSel && i == m.skillCharIndex ||
			choosingTarget && (i == m.targetIndex || m.targetIndex == partySize)
		col := uiColorText
		switch {
		case dead:
			col = dimColor(uiColorText, uiDownedScale)
		case selected:
			col = uiColorSelect
		}

		icon := m.game.PartyIconImgs[i]
		iconOp := &ebiten.DrawImageOptions{}
		iconOp.GeoM.Translate(
			x-float64(icon.Bounds().Dx())+menuStatusIconOffsetX,
			y-float64(icon.Bounds().Dy())/2+menuStatusIconOffsetY)
		// 術者の印は素材。決めた後はcaster_mark.png、選んでいる途中のカーソル位置は
		// caster_select.png。どちらも顔アイコンの左上を基準に置き、
		// アイコン・名前・HP/MPより奥に描く。
		if i == m.skillCharIndex {
			markOp := &ebiten.DrawImageOptions{GeoM: iconOp.GeoM}
			markOp.GeoM.Translate(menuCasterMarkOffsetX, menuCasterMarkOffsetY)
			switch m.menuState {
			case menuStateSkillCharSel:
				screen.DrawImage(m.game.MenuCasterSelectImg, markOp)
			case menuStateSkillSub, menuStateHealTarget:
				screen.DrawImage(m.game.MenuCasterMarkImg, markOp)
			}
		}
		if dead {
			iconOp.ColorScale.Scale(uiDownedScale, uiDownedScale, uiDownedScale, 1)
		}
		screen.DrawImage(icon, iconOp)

		if selected {
			drawSelectCursor(screen, face, x-text.Advance("▶ ", face), y, uiColorSelect)
		}
		drawText(screen, PlayerNames[i], face, x, y, col)
		drawTextAligned(screen, fmt.Sprintf("Lv %d", m.game.PlayerLv[i]), face, x+menuStatusLevelX, y, col, text.AlignEnd, text.AlignStart)

		drawStatusBox(screen, m.game, menuStatusLayout, i, x, y, statusBlockW, 1)
	}
}

const (
	skillNameX        = 480.0
	skillRowStartY    = 90.0
	skillRowGapY      = 65.0
	skillNameFontSize = cmdListFontSize

	skillLevelStartX       = 703.0
	skillLevelGapX         = 90.0
	skillLevelFontSize     = 50.0
	skillLevelArrowOffsetX = 30.0
	skillGaugeOffsetY      = 21.0
	skillGaugeWidth        = 40.0
	skillGaugeHeight       = 8.0
	skillRequiredSPOffsetX = 23.0
	skillRequiredSPOffsetY = 16.0
	skillBottomFontSize    = 18.0
	skillSPHeaderFontSize  = 20.0

	skillSPHeaderX = 920.0
	skillSPHeaderY = 20.0
)

func (m *MenuScene) drawSkillSubMenu(screen *ebiten.Image) {
	p := m.skillCharIndex
	drawTextAligned(screen, fmt.Sprintf("所持SP: %d", m.game.PlayerSP[p]), m.game.FontFace(skillSPHeaderFontSize), skillSPHeaderX, skillSPHeaderY, uiColorText, text.AlignEnd, text.AlignStart)

	// 回復する相手を選んでいる間は、決めたスキルとレベルだけ白で残して一覧を沈ませる。
	// 黄色は「今操作しているところ」＝パーティ側の▶だけにする。
	choosingTarget := m.menuState == menuStateHealTarget
	shade := func(c color.RGBA, selected bool) color.RGBA {
		switch {
		case !choosingTarget:
			return c
		case selected:
			return uiColorText
		}
		return dimColor(c, uiDimScale)
	}

	nameFace, levelFace := m.game.FontFace(skillNameFontSize), m.game.FontFace(skillLevelFontSize)
	for i, sk := range m.game.CharacterSkills(p) {
		if !m.game.IsSkillUnlocked(p, i) {
			continue
		}
		curLv := m.game.skillLevel(p, i)
		y := skillRowStartY + float64(m.game.SkillDisplayRow(p, i))*skillRowGapY
		rowSelected := i == m.skillSubIndex

		// メニューで使えるのは、MPが足りる回復だけ。名前は、使えるレベルが1つも無いときだけ灰色。
		usable := func(data SkillLevelData) bool { return data.IsHeal && m.game.PlayerMP[p] >= data.MPCost }
		nameCol := keyHintColor(rowSelected, slices.ContainsFunc(sk.Levels[:curLv], usable))
		drawTextAligned(screen, sk.Name, nameFace, skillNameX, y, shade(nameCol, rowSelected), text.AlignStart, text.AlignCenter)

		for lv := 1; lv <= len(sk.Levels); lv++ {
			x := skillLevelStartX + float64(lv-1)*skillLevelGapX
			selected := rowSelected && lv == m.skillLevelCursor
			levelCol := uiColorLocked
			if lv <= curLv {
				levelCol = keyHintColor(selected, usable(sk.Levels[lv-1]))
			}
			drawTextAligned(screen, fmt.Sprint(lv), levelFace, x, y, shade(levelCol, selected), text.AlignCenter, text.AlignCenter)
			if lv > curLv {
				progress := 0.0
				if selected {
					progress = m.upgradeProgress
				}
				m.drawLockedLevel(screen, x, y, sk.Levels[lv-1].UpgradeSP, progress, shade)
			}
			if selected {
				drawSelectCursorAligned(screen, nameFace, x-skillLevelArrowOffsetX, y, shade(uiColorSelect, true), text.AlignStart, text.AlignCenter)
			}
		}
	}
}

// drawLockedLevel は、まだ上げていないレベルの数字(真ん中が(x, y))に、鍵の素材
// (skill_lock.png)と、長押しのゲージと、いるSPを重ねる。
func (m *MenuScene) drawLockedLevel(screen *ebiten.Image, x, y float64, requiredSP int, progress float64, shade func(color.RGBA, bool) color.RGBA) {
	lock := m.game.SkillLockImg
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x-float64(lock.Bounds().Dx())/2, y-float64(lock.Bounds().Dy())/2)
	if m.menuState == menuStateHealTarget {
		op.ColorScale.Scale(uiDimScale, uiDimScale, uiDimScale, 1)
	}
	screen.DrawImage(lock, op)

	gaugeX, gaugeY := x-skillGaugeWidth/2, y+skillGaugeOffsetY
	fillRect(screen, gaugeX, gaugeY, skillGaugeWidth, skillGaugeHeight, shade(uiColorBarEmpty, false))
	fillRect(screen, gaugeX, gaugeY, skillGaugeWidth*progress, skillGaugeHeight, uiColorSelect)

	drawText(screen, fmt.Sprint(requiredSP), m.game.FontFace(skillBottomFontSize), x+skillRequiredSPOffsetX, y+skillRequiredSPOffsetY, shade(uiColorLocked, false))
}
