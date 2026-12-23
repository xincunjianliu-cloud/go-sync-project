package main

import (
	"fmt"
	"image"
	"image/color"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	// battleTargetCursorHeight は戦闘で敵・味方を選ぶときの手の高さ(ピクセル)。
	// メニューの手より大きくする。
	battleTargetCursorHeight = 26
	// allyTargetCursorTipX は、味方を選ぶときの指先の横位置(味方の枠の左端
	// partyScreenXから)。手がキャラの体に少し重なるくらいにする。
	allyTargetCursorTipX = 22.0
	// enemyTargetCursorOverlap は、敵を選ぶとき、敵の絵の左端(透明な余白は除く)
	// より指先をどれだけ右に入れるか。
	enemyTargetCursorOverlap = 8.0
)

// enemyInkCache は敵の絵ごとの、透明でない部分の範囲(絵の左上が原点)。
var enemyInkCache = map[*ebiten.Image]image.Rectangle{}

// enemyInkBounds は敵の絵の、透明でない部分の範囲を返す。絵ごとに1回だけ調べる。
func enemyInkBounds(img *ebiten.Image) image.Rectangle {
	if r, ok := enemyInkCache[img]; ok {
		return r
	}
	b := img.Bounds()
	pix := make([]byte, 4*b.Dx()*b.Dy())
	img.ReadPixels(pix)
	ink := image.Rectangle{}
	for y := range b.Dy() {
		for x := range b.Dx() {
			if pix[4*(y*b.Dx()+x)+3] != 0 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if ink.Empty() {
		ink = image.Rect(0, 0, b.Dx(), b.Dy())
	}
	enemyInkCache[img] = ink
	return ink
}

// drawAllyTargetCursor は戦闘で味方iを選ぶときの手を描く。縦はキャラの体の真ん中
// (枠の高さの半分。スプライトの見えている部分の上下の真ん中とほぼ同じ)に合わせる。
// 手の絵が無いときは、元どおり(枠の左上から fallbackDX, 20 の所に)「▶」を描く。
func (s *BattleScene) drawAllyTargetCursor(screen *ebiten.Image, i int, fallbackDX float64) {
	x, y := s.partyScreenX[i], s.partyScreenY[i]
	if selectCursorSrc == nil {
		drawText(screen, "▶", s.game.FontFace(15), x+fallbackDX, y+20, uiColorSelect)
		return
	}
	drawSelectCursorHand(screen, x+allyTargetCursorTipX, y+spriteFrameH/2, battleTargetCursorHeight, uiColorSelect)
}

func (s *BattleScene) drawTargetSelectUI(screen *ebiten.Image) {
	isAll := s.currentAttackIsAllTarget()

	if s.currentTargetAllowsAll() {
		s.drawEnemyAllTargetRow(screen, isAll, !s.currentTargetIsForcedAll())
	}

	for i := range s.enemies {
		if s.enemies[i].HP <= 0 || s.enemies[i].Image == nil {
			continue
		}
		x, y, _, h := s.enemyDrawRect(i)

		showArrow := false
		if isAll {
			showArrow = true
		} else {
			showArrow = s.targetIndex == i
		}
		if !showArrow {
			continue
		}

		if selectCursorSrc == nil {
			drawText(screen, "▶", s.game.FontFace(15), x-24.0, y+h/2-8.0, uiColorSelect)
			continue
		}
		// 指先を敵の見えている部分の左端に少し入れ、縦は見えている部分の真ん中に合わせる。
		ink := enemyInkBounds(s.enemies[i].Image)
		tipX := x + float64(ink.Min.X) + enemyTargetCursorOverlap
		centerY := y + float64(ink.Min.Y+ink.Max.Y)/2
		drawSelectCursorHand(screen, tipX, centerY, battleTargetCursorHeight, uiColorSelect)
	}
}

func (s *BattleScene) drawHealTargetUI(screen *ebiten.Image) {
	isAll := s.healTargetIndex == partySize
	data, _ := s.pendingSkillData()

	if data.Target == TargetAll || data.Target == TargetBoth {
		s.drawAllTargetRow(screen, isAll, data.Target == TargetBoth)
	}

	for i := range partySize {
		showArrow := false
		if isAll {
			showArrow = s.allyTargetValid(data, i)
		} else {
			showArrow = s.healTargetIndex == i
		}

		if showArrow {
			s.drawAllyTargetCursor(screen, i, -4)
		}
	}
}

func (s *BattleScene) targetSelectDescription() string {
	p := s.waitingActor
	if s.pendingSynergy {
		return commandDescriptions[2]
	}
	if p < 0 || p >= partySize || s.pendingSkill < 1 {
		return ""
	}
	skillIdx := s.pendingSkill - 1
	skills := s.game.CharacterSkills(p)
	if skillIdx < 0 || skillIdx >= len(skills) {
		return ""
	}
	lv := min(max(s.lastSkillLevel[p][skillIdx], 1), len(skills[skillIdx].Levels))
	return skills[skillIdx].Levels[lv-1].Description
}

func (s *BattleScene) drawResultPanel(screen *ebiten.Image) {

	panelAlpha := float32(1.0)
	if s.resultSubPhase == resSubResultFadeIn {
		panelAlpha = float32(s.resultAnimTimer / 0.5)
		if panelAlpha > 1.0 {
			panelAlpha = 1.0
		}
	}

	panelW := float64(gameWidth) * resultPanelWidthRatio
	panelH := float64(gameHeight)
	fillRect(screen, 0, 0, panelW, panelH,
		scaleAlpha(resultPanelBgColor, float64(panelAlpha)))
	if s.resultFadeAlpha > 0 {
		alphaByte := uint8(255 * s.resultFadeAlpha)
		fillRect(screen, 0, 0, panelW, panelH, color.RGBA{0, 0, 0, alphaByte})
	}

	// drawFaded は文字をパネルと同じ濃さで描く。
	drawFaded := func(str string, size, x, y float64, clr color.Color, primary, secondary text.Align) {
		op := &text.DrawOptions{}
		op.PrimaryAlign = primary
		op.SecondaryAlign = secondary
		op.GeoM.Translate(x, y)
		op.ColorScale.ScaleWithColor(clr)
		op.ColorScale.ScaleAlpha(panelAlpha)
		text.Draw(screen, str, s.game.FontFace(size), op)
	}

	drawFaded("Battle Results", resultTitleFontSize, resultTitleX, resultTitleY, uiColorText, text.AlignStart, text.AlignStart)

	drawFaded("EXP", resultExpFontSize, resultExpLabelX, resultExpY, uiColorText, text.AlignStart, text.AlignStart)

	drawFaded(fmt.Sprintf("%d", s.totalBattleExp()), resultExpFontSize, resultExpValueX, resultExpY, uiColorText, text.AlignStart, text.AlignStart)

	drawFaded("SP", resultSpFontSize, resultSpLabelX, resultSpY, uiColorText, text.AlignStart, text.AlignStart)

	drawFaded(fmt.Sprintf("%d", s.totalEnemySP()), resultSpFontSize, resultSpValueX, resultSpY, uiColorText, text.AlignStart, text.AlignStart)

	fillRect(screen, resultDividerX, resultDividerY, resultDividerW, resultDividerH, uiColorText)

	barW := resultBarWAbs

	for i := range partySize {
		// KO'd members earn EXP and revive at 1 HP after the battle, so every
		// row looks the same regardless of HP.
		rowY := resultRowStartY + float64(i)*resultRowGap
		barX := resultBarStartX
		barY := rowY + resultBarOffsetY
		barH := resultBarH

		drawFaded(PlayerNames[i], resultNameFontSize, barX, rowY, uiColorText, text.AlignStart, text.AlignStart)

		drawFaded(fmt.Sprintf("Lv %d", s.drawPlayerLv[i]), resultNameFontSize, barX+barW, rowY, uiColorText, text.AlignEnd, text.AlignStart)

		expRightX := barX + barW
		// The EXP label and both numbers sit bottom-aligned on this line so
		// their different font sizes still share a baseline.
		expBaseY := barY - resultExpTextGapY
		// A max-level character has no next level (PlayerNextEXP is 0), so
		// show MAX with a full bar instead of 0/0 and an empty one.
		isMaxLevel := s.drawPlayerLv[i] >= maxPlayerLevel

		if isMaxLevel {
			drawFaded("MAX", resultExpCurFontSize, expRightX, expBaseY, uiColorText, text.AlignEnd, text.AlignEnd)
		} else {
			curExpStr := strconv.Itoa(s.drawPlayerEXP[i])
			maxExpStr := fmt.Sprintf("/%d", s.drawPlayerMaxEXP[i])

			drawFaded(maxExpStr, resultExpMaxFontSize, expRightX, expBaseY, uiColorText, text.AlignEnd, text.AlignEnd)

			maxExpW, _ := text.Measure(maxExpStr, s.game.FontFace(resultExpMaxFontSize), 0)

			drawFaded(curExpStr, resultExpCurFontSize, expRightX-maxExpW, expBaseY, uiColorText, text.AlignEnd, text.AlignEnd)
		}

		drawFaded("EXP", resultExpLabelFontSize, barX+resultExpLabelOffsetX, expBaseY, uiColorText, text.AlignStart, text.AlignEnd)

		if s.resultSubPhase >= resSubBarAnimate {
			fillRect(screen, barX, barY, barW, barH, resultBarBgColor)
			if isMaxLevel {
				fillRect(screen, barX, barY, barW, barH, resultBarFillColor)
			} else if s.drawPlayerMaxEXP[i] > 0 {
				ratio := s.drawPlayerEXPF[i] / float64(s.drawPlayerMaxEXP[i])
				if ratio > 1.0 {
					ratio = 1.0
				}
				if ratio < 0.0 {
					ratio = 0.0
				}
				if int(barW*ratio) >= 1 {
					fillRect(screen, barX, barY, barW*ratio, barH, resultBarFillColor)
				}
			}
		}

		if s.isLevelUp[i] && s.drawPlayerLv[i] > s.resultStartLevel[i] {
			drawFaded("LEVEL UP!", resultLevelUpFontSize, barX+resultLevelUpOffsetX, rowY+resultLevelUpOffsetY, resultLevelUpColor, text.AlignStart, text.AlignStart)

			if s.skillUnlockedByDrawLevel(i) {
				drawFaded("スキル解放！", resultSkillUnlockFontSize, barX+barW, rowY+resultLevelUpOffsetY, resultSkillUnlockColor, text.AlignEnd, text.AlignStart)
			}
		}
	}

	drawFaded("獲得アイテム", resultItemsHeaderFontSize, resultItemsHeaderX, resultItemsHeaderY, uiColorText, text.AlignStart, text.AlignStart)

	fillRect(screen, resultItemsDividerX, resultItemsDividerY, resultItemsDividerW, resultItemsDividerH,
		scaleAlpha(resultItemsDividerColor, float64(panelAlpha)))

	for i, item := range s.earnedItems {
		rowY := resultItemsStartY + float64(i/resultItemsColumns)*resultItemsRowGap
		colX := float64(i%resultItemsColumns) * resultItemsColumnGap

		drawFaded(item.Name, resultItemsFontSize, colX+resultItemsNameX, rowY, uiColorText, text.AlignStart, text.AlignStart)

		drawFaded(fmt.Sprintf("x%d", item.Count), resultItemsFontSize, colX+resultItemsCountX, rowY, uiColorText, text.AlignEnd, text.AlignStart)
	}

	if s.resultSubPhase == resSubDoneWait {
		hint := "Enter / Space / Z で進みます"
		if s.game.MobileMode {
			hint = "画面タップで進みます"
		}
		drawText(screen, hint, s.game.FontFace(resultHintFontSize), resultHintX, float64(gameHeight)-resultHintYFromBtm, uiColorText)
	}
}

// drawBottomDescription は左下の説明の文を描く。仲間の名前やHP・MPの数字と
// 同じく黒い縁取りを付けて、どんな背景の上でも読めるようにする。文字の下端は
// コマンドの箱の下端にそろえる。
func (s *BattleScene) drawBottomDescription(screen *ebiten.Image, desc string) {
	if desc == "" {
		return
	}
	descGlyphs = text.AppendGlyphs(descGlyphs[:0], desc, s.game.FontFace(descFontSize), &text.LayoutOptions{SecondaryAlign: text.AlignEnd})
	drawOutlinedGlyphs(screen, descGlyphs, descX, descBottomY, 1, uiColorText, color.RGBA{0, 0, 0, 255})
}

// descGlyphs はdrawBottomDescriptionが使い回す文字の並び。
var descGlyphs []text.Glyph

// scaleAlpha はcをfactor倍の濃さにする。color.RGBAのR・G・BはAを掛けた後の値
// なので、Aだけ下げると薄くならずに光ってしまう。4つとも同じだけ下げる。
func scaleAlpha(c color.RGBA, factor float64) color.RGBA {
	scale := func(v uint8) uint8 { return uint8(float64(v) * factor) }
	return color.RGBA{scale(c.R), scale(c.G), scale(c.B), scale(c.A)}
}

// drawStatusValue はHPやMPの「今の値 / 最大値」を縁取り付きで描く。数字の下端が
// inkBottomの1ピクセル上に来るようにする。
func drawStatusValue(screen *ebiten.Image, g *Game, layout statusLayout, x, inkBottom float64, current, maximum int, alpha float64, textColor color.RGBA) {
	restOffsetY := 2.5 * layout.valueSmall / statusValueFontSizeSmall
	curStr := strconv.Itoa(current)
	faceLarge := g.FontFace(layout.valueLarge)
	statusGlyphs = text.AppendGlyphs(statusGlyphs[:0], curStr, faceLarge, nil)
	split := len(statusGlyphs)
	statusGlyphs = text.AppendGlyphs(statusGlyphs, fmt.Sprintf(" / %d", maximum), g.FontFace(layout.valueSmall), nil)
	cur, rest := statusGlyphs[:split], statusGlyphs[split:]

	_, curBottom, _ := glyphsInkY(cur)
	_, restBottom, _ := glyphsInkY(rest)
	y := inkBottom - (max(curBottom, restOffsetY+restBottom) + 1)
	restX := x + text.Advance(curStr, faceLarge)

	outline := color.RGBA{0, 0, 0, uint8(255 * alpha)}
	textColor = scaleAlpha(textColor, alpha)
	drawOutlinedGlyphs(screen, cur, x, y, 1, textColor, outline)
	drawOutlinedGlyphs(screen, rest, restX, y+restOffsetY, 1, textColor, outline)
}

// statusGlyphs はdrawStatusValueが使い回す文字の並び。
var statusGlyphs []text.Glyph

func drawSlantedQuad(screen *ebiten.Image, x, y, w, h, slant float64, c color.RGBA) {
	fillQuad(screen, [4][2]float64{{x + slant, y}, {x + w, y}, {x + w - slant, y + h}, {x, y + h}}, c)
}

// drawSlantedStatusBar は平行四辺形のバーを、黒い縁取り付きでratioのところまで塗る。
func drawSlantedStatusBar(screen *ebiten.Image, x, y, w, h, slant, ratio float64, fill, empty color.RGBA) {
	drawSlantedQuad(screen, x-1, y-1, w+2, h+2, slant, color.RGBA{0, 0, 0, empty.A})
	drawSlantedQuad(screen, x, y, w, h, slant, empty)
	if ratio > 0 {
		drawSlantedQuad(screen, x, y, slant+(w-slant)*ratio, h, slant, fill)
	}
}

// drawStatusBox draws the HP/MP number+bar pairs shared by the battle HUD
// and the menu party list, anchored at sx/sy (the block's base position —
// partyNamePosition's return value in battle, or the menu's equivalent
// statusX/itemY). This is the single place that lays out the status box
// content itself; battle_draw_hud.go and menu_draw.go both call this instead
// of re-implementing it, so the two screens cannot drift apart. alpha is a
// plain fade multiplier (intro fade-in in battle; always 1 in the menu);
// isDead switches the bar palette to gray and the value text to
// valueColor, matching the original battle behavior.
// statusLayout は、HP・MPの数字の大きさ、バーの太さ、名前の位置からバーまでの
// ずれ。メニュー(menuStatusLayout)と戦闘(battleStatusLayout)で違う。
type statusLayout struct {
	valueLarge, valueSmall float64 // 今の値と「 / 最大値」の文字の大きさ
	barH                   float64
	hpBarY, mpBarY         float64
}

var (
	menuStatusLayout = statusLayout{
		valueLarge: statusValueFontSizeLarge, valueSmall: statusValueFontSizeSmall,
		barH: statusBarH, hpBarY: statusHPBarY, mpBarY: statusMPBarY,
	}
	battleStatusLayout = statusLayout{
		valueLarge: battleStatusValueFontSizeLarge, valueSmall: battleStatusValueFontSizeSmall,
		barH: battleStatusBarH, hpBarY: battleStatusHPBarY, mpBarY: battleStatusMPBarY,
	}
)

func drawStatusBox(screen *ebiten.Image, g *Game, layout statusLayout, sx, sy, w float64, hp, maxHP, mp, maxMP int, alpha float64, valueColor color.RGBA, isDead bool) {
	hpPalette := statusBarPalette{fill: color.RGBA{75, 171, 120, 255}, empty: color.RGBA{20, 50, 30, 255}}
	mpPalette := statusBarPalette{fill: color.RGBA{75, 105, 171, 255}, empty: color.RGBA{20, 30, 55, 255}}
	if isDead {
		hpPalette = deadStatusBarPalette
		mpPalette = deadStatusBarPalette
	}
	drawStatusGaugeRow(screen, g, layout, sx, sy+layout.hpBarY, w, hp, maxHP, alpha, valueColor, hpPalette)
	drawStatusGaugeRow(screen, g, layout, sx, sy+layout.mpBarY, w, mp, maxMP, alpha, valueColor, mpPalette)
}

type statusBarPalette struct{ fill, empty color.RGBA }

var deadStatusBarPalette = statusBarPalette{fill: color.RGBA{90, 90, 90, 255}, empty: color.RGBA{30, 30, 30, 255}}

// drawStatusGaugeRow はHPまたはMPの「数値＋斜めバー」1行ぶんを描く。
func drawStatusGaugeRow(screen *ebiten.Image, g *Game, layout statusLayout, sx, barY, w float64, cur, maxVal int, alpha float64, valueColor color.RGBA, pal statusBarPalette) {
	ratio := 0.0
	if maxVal > 0 {
		ratio = min(float64(cur)/float64(maxVal), 1.0)
	}
	drawStatusValue(screen, g, layout, sx+statusValueOffsetX, barY-statusValueGapAboveBar, cur, maxVal, alpha, valueColor)
	drawSlantedStatusBar(screen, sx, barY, w, layout.barH, statusBarSlant, ratio,
		scaleAlpha(pal.fill, alpha), scaleAlpha(pal.empty, alpha))
}

// partyNamePosition returns the i-th party member's name draw position
// (baseX/baseY), in screen coordinates. This IS the name's position
// (partyNameOffsetX/Y below are applied on top and are 0) — every other
// status-block offset defined here (and statusHPBarY/statusMPBarY/
// statusValueGapAboveBar/statusValueOffsetX/statusBlockW in
// battle_types.go) is positioned relative to this same point. menu_draw.go
// reuses these same constants directly instead of defining its own
// equivalents, so this must not be computed ad hoc elsewhere.
func partyNamePosition(i int) (float64, float64) {
	return partyNameBaseX + float64(i)*(battleStatusBlockW+battleStatusBlockGap), partyNameBaseY
}

// Everything below is an individual offset relative to the name's draw
// position (baseX/baseY = partyNamePosition's return value).
// partyNameOffsetX/Y are always 0, but are kept here in case just the name
// needs to be nudged. Both battle and menu (menu_draw.go) reference these
// same constants directly as a shared basis. Visuals like plate images or
// cursor effects can differ per screen, but the name's position alone must
// always use this as its single source of truth.
const (
	partyNameOffsetX = 0.0
	partyNameOffsetY = 0.0

	namePlateLineOffsetX = -20.0
	namePlateLineOffsetY = 10.0

	namePlateMyTurnOffsetX = -70.0
	namePlateMyTurnOffsetY = -70.0
)

// battleNamePlateScaleX は、戦闘で名前の下の線と自分の番の光を横に縮める倍率。
const battleNamePlateScaleX = battleStatusBlockW / statusBlockW

func (s *BattleScene) drawPartyName(screen *ebiten.Image, i int, xPos, winY, alpha float64) {
	baseX := xPos
	baseY := winY

	isDead := s.game.PlayerHP[i] <= 0

	nameCol := uiColorText
	if isDead {
		nameCol = uiColorDead
	}

	lineImg := s.game.NameImg
	if isDead {
		lineImg = s.game.NameDeadImg
	}

	// 名前の下の線の絵は、メニューの幅(statusBlockW)に合わせて描いてあるので、
	// 戦闘の細いステータスに合わせて横だけ縮める。
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(battleNamePlateScaleX, 1)
	op.GeoM.Translate(baseX+namePlateLineOffsetX*battleNamePlateScaleX, baseY+namePlateLineOffsetY)
	op.ColorScale.ScaleAlpha(float32(alpha))
	screen.DrawImage(lineImg, op)

	nameCol = scaleAlpha(nameCol, alpha)
	glyphs := text.AppendGlyphs(nil, PlayerNames[i], s.game.FontFace(battlePartyNameFontSize), nil)
	drawOutlinedGlyphs(screen, glyphs, baseX+partyNameOffsetX, baseY+partyNameOffsetY, 1, nameCol, color.RGBA{0, 0, 0, uint8(255 * alpha)})

	s.drawPartyStatIcons(screen, i, baseX+partyNameOffsetX+statIconOffsetX, baseY+partyNameOffsetY, alpha)
}

// drawMyTurnOverlay draws the command-selection highlight image for whichever
// party member is currently acting. It is drawn before the status bar so the
// name and HP/MP display remain in front of the highlight.
func (s *BattleScene) drawMyTurnOverlay(screen *ebiten.Image) {
	i := s.waitingActor
	isMyTurn := i >= 0 && i < partySize &&
		(s.battlePhase == phasePlayerMenu || s.battlePhase == phaseSkillMenu ||
			s.battlePhase == phaseTargetSelect || s.battlePhase == phaseHealSelect ||
			s.battlePhase == phaseItemMenu || s.battlePhase == phaseItemTarget)
	if !isMyTurn {
		return
	}

	xPos, winY := partyNamePosition(i)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(battleNamePlateScaleX, 1)
	op.GeoM.Translate(xPos+namePlateMyTurnOffsetX*battleNamePlateScaleX, winY+namePlateMyTurnOffsetY)
	op.ColorScale.ScaleAlpha(float32(s.statusBarAlpha()))
	screen.DrawImage(s.game.NameMyTurnImg, op)
}
