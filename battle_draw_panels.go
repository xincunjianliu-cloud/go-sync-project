package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	// battleTargetCursorHeight は戦闘で敵・味方を選ぶときの手の高さ(ピクセル)。
	// メニューの手より大きくする。cursor_hand.pngの手(余白を除く)と同じ高さなので、
	// 拡大も縮小もされず、描いたドットがそのまま出る。
	battleTargetCursorHeight = 25
	// allyTargetCursorTipX は、味方を選ぶときの指先の横位置(味方の枠の左端
	// partyScreenXから)。手がキャラの体に少し重なるくらいにする。
	allyTargetCursorTipX = 22.0
	// enemyTargetCursorOverlap は、敵を選ぶとき、敵の絵の左端(透明な余白は除く)
	// より指先をどれだけ右に入れるか。
	enemyTargetCursorOverlap = 8.0
	// enemyScanCursorGap は、指先からHPと弱点の文字(縁取りを含まない)の左端まで。
	enemyScanCursorGap = 4.0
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

// enemyInkRect は敵の絵の見えている部分が、画面のどこに描かれるか(揺れは含まない)。
func (s *BattleScene) enemyInkRect(slot int) tapRect {
	x, y, _, _ := s.enemyDrawRect(slot)
	ink := enemyInkBounds(s.enemies[slot].Image)
	return tapRect{
		x: x + float64(ink.Min.X*pixelArtScale), y: y + float64(ink.Min.Y*pixelArtScale),
		w: float64(ink.Dx() * pixelArtScale), h: float64(ink.Dy() * pixelArtScale),
	}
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
		s.drawAllTargetBox(screen, s.enemyAllTargetRowRect(), isAll, !s.currentTargetIsForcedAll())
	}

	for _, i := range s.aliveEnemyIndices() {
		if s.enemies[i].Image == nil || !isAll && s.targetIndex != i {
			continue
		}
		if selectCursorSrc == nil {
			x, y, _, h := s.enemyDrawRect(i)
			drawText(screen, "▶", s.game.FontFace(15), x-24.0, y+h/2-8.0, uiColorSelect)
			continue
		}
		// 指先を敵の見えている部分の左端に少し入れ、縦は見えている部分の真ん中に合わせる。
		ink := s.enemyInkRect(i)
		tipX := ink.x + enemyTargetCursorOverlap
		if s.enemyScanAlpha(i) > 0 {
			// 小さい敵ではHPと弱点の文字が絵より広いので、文字の左によける。
			w, _ := text.Measure(enemyScanText(&s.enemies[i]), s.game.FontFace(enemyScanFontSize), enemyScanLineH)
			tipX = min(tipX, ink.x+ink.w/2-w/2-enemyScanCursorGap)
		}
		centerY := ink.y + ink.h/2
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
		if s.healTargetIndex == i || isAll && s.allyTargetValid(data, i) {
			s.drawAllyTargetCursor(screen, i, -4)
		}
	}
}

func (s *BattleScene) targetSelectDescription() string {
	if s.pendingSynergy {
		return waitAttack.Description
	}
	data, _ := s.pendingSkillData()
	return data.Description
}

func (s *BattleScene) drawResultPanel(screen *ebiten.Image) {
	panelAlpha := 1.0
	if s.resultSubPhase == resSubResultFadeIn {
		panelAlpha = min(s.resultAnimTimer/0.5, 1)
	}
	fillRect(screen, 0, 0, gameWidth*resultPanelWidthRatio, gameHeight, scaleAlpha(uiColorBoxFill, panelAlpha))

	// drawFaded は文字をパネルと同じ濃さで描く。
	drawFaded := func(str string, size, x, y float64, clr color.Color, primary, secondary text.Align) {
		op := &text.DrawOptions{}
		op.PrimaryAlign = primary
		op.SecondaryAlign = secondary
		op.GeoM.Translate(x, y)
		op.ColorScale.ScaleWithColor(clr)
		op.ColorScale.ScaleAlpha(float32(panelAlpha))
		text.Draw(screen, str, s.game.FontFace(size), op)
	}

	drawFaded("Battle Results", resultTitleFontSize, resultTitleX, resultTitleY, uiColorText, text.AlignStart, text.AlignStart)

	drawFaded("EXP", resultExpFontSize, resultExpLabelX, resultExpY, uiColorText, text.AlignStart, text.AlignStart)

	drawFaded(fmt.Sprintf("%d", s.totalBattleExp()), resultExpFontSize, resultExpValueX, resultExpY, uiColorText, text.AlignStart, text.AlignStart)

	drawFaded("SP", resultSpFontSize, resultSpLabelX, resultSpY, uiColorText, text.AlignStart, text.AlignStart)

	drawFaded(fmt.Sprintf("%d", s.totalEnemySP()), resultSpFontSize, resultSpValueX, resultSpY, uiColorText, text.AlignStart, text.AlignStart)

	fillRect(screen, resultDividerX, resultDividerY, resultDividerW, resultDividerH, scaleAlpha(uiColorText, panelAlpha))

	const barX, barW, barH = resultBarStartX, resultBarWAbs, resultBarH
	const expRightX = barX + barW

	for i := range partySize {
		// KO'd members earn EXP and revive at 1 HP after the battle, so every
		// row looks the same regardless of HP.
		rowY := resultRowStartY + float64(i)*resultRowGap
		barY := rowY + resultBarOffsetY

		drawFaded(PlayerNames[i], resultNameFontSize, barX, rowY, uiColorText, text.AlignStart, text.AlignStart)

		drawFaded(fmt.Sprintf("Lv %d", s.drawPlayerLv[i]), resultNameFontSize, barX+barW, rowY, uiColorText, text.AlignEnd, text.AlignStart)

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
			ratio := 1.0
			if !isMaxLevel && s.drawPlayerMaxEXP[i] > 0 {
				ratio = min(max(s.drawPlayerEXPF[i]/float64(s.drawPlayerMaxEXP[i]), 0), 1)
			}
			fillRect(screen, barX, barY, barW, barH, uiColorBarEmpty)
			if barW*ratio >= 1 {
				fillRect(screen, barX, barY, barW*ratio, barH, resultBarFillColor)
			}
		}

		if s.drawPlayerLv[i] > s.resultStartLevel[i] {
			drawFaded("LEVEL UP!", resultLevelUpFontSize, barX+resultLevelUpOffsetX, rowY+resultLevelUpOffsetY, uiColorSelect, text.AlignStart, text.AlignStart)

			if s.skillUnlockedByDrawLevel(i) {
				drawFaded("スキル解放！", resultSkillUnlockFontSize, barX+barW, rowY+resultLevelUpOffsetY, resultSkillUnlockColor, text.AlignEnd, text.AlignStart)
			}
		}
	}

	drawFaded("獲得アイテム", resultItemsHeaderFontSize, resultItemsHeaderX, resultItemsHeaderY, uiColorText, text.AlignStart, text.AlignStart)

	fillRect(screen, resultItemsDividerX, resultItemsDividerY, resultItemsDividerW, resultItemsDividerH,
		scaleAlpha(uiColorText, panelAlpha))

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
	area := tapRect{x: descX - 1, y: descBottomY - descFontSize*1.5, w: gameWidth - descX, h: descFontSize*1.5 + 1}
	drawCached(screen, drawSlot{name: "説明の文"}, area, desc, func(dst *ebiten.Image) {
		glyphs := text.AppendGlyphs(nil, desc, s.game.FontFace(descFontSize), &text.LayoutOptions{SecondaryAlign: text.AlignEnd})
		drawOutlinedGlyphs(dst, glyphs, descX, descBottomY, 1, uiColorText, uiColorBlack)
	})
}

// scaleAlpha はcをfactor倍の濃さにする。color.RGBAのR・G・BはAを掛けた後の値
// なので、Aだけ下げると薄くならずに光ってしまう。4つとも同じだけ下げる。
func scaleAlpha(c color.RGBA, factor float64) color.RGBA {
	scale := func(v uint8) uint8 { return uint8(float64(v) * factor) }
	return color.RGBA{scale(c.R), scale(c.G), scale(c.B), scale(c.A)}
}

// drawStatusValue はHPやMPの「今の値 / 最大値」を縁取り付きで描く。数字の下端が
// inkBottomの1ピクセル上に来るようにする。
func drawStatusValue(screen *ebiten.Image, g *Game, layout statusLayout, x, inkBottom float64, current, maximum int, alpha float64, curColor, textColor color.RGBA) {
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
	drawOutlinedGlyphs(screen, cur, x, y, 1, scaleAlpha(curColor, alpha), outline)
	drawOutlinedGlyphs(screen, rest, restX, y+restOffsetY, 1, scaleAlpha(textColor, alpha), outline)
}

// statusGlyphs はdrawStatusValueが使い回す文字の並び。
var statusGlyphs []text.Glyph

// drawSlantedStatusBar は平行四辺形のバーを、黒い縁取り付きでratioのところまで塗る。
// wは左下の角から右上の角までの幅。
func drawSlantedStatusBar(screen *ebiten.Image, x, y, w, h, ratio float64, fill, empty color.RGBA) {
	slope := statusBarSlant / h
	w -= statusBarSlant
	// 縁は上下も斜めの辺も、辺から測って1ピクセルの太さにする。斜めの辺では、
	// 横に測ると少し広くなる。
	side := math.Hypot(1, slope)
	fillSlantedBar(screen, x-side-slope, y-1, w+side*2, h+2, slope, color.RGBA{0, 0, 0, empty.A})
	fillSlantedBar(screen, x, y, w, h, slope, empty)
	if ratio > 0 {
		fillSlantedBar(screen, x, y, w*ratio, h, slope, fill)
	}
}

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

// drawStatusBox draws party member i's HP/MP number+bar pairs, shared by the
// battle HUD and the menu party list, anchored at sx/sy (the block's base
// position — partyNamePosition's return value in battle, or the menu's
// equivalent statusX/itemY). This is the single place that lays out the
// status box content itself; battle_draw_hud.go and menu_draw.go both call
// this instead of re-implementing it, so the two screens cannot drift apart.
// alpha is a plain fade multiplier (intro fade-in in battle; always 1 in the
// menu). A downed member's bars and numbers are dimmed (dimColor).
func drawStatusBox(screen *ebiten.Image, g *Game, layout statusLayout, i int, sx, sy, w, alpha float64) {
	type boxState struct {
		layout               statusLayout
		hp, maxHP, mp, maxMP int
		alpha                float64
	}
	st := boxState{layout, g.PlayerHP[i], g.PlayerMaxHP[i], g.PlayerMP[i], g.PlayerMaxMP[i], alpha}
	// 数字の縁とバーのとがった端が収まるように、左右と下を広げる。
	area := tapRect{x: sx - 8, y: sy, w: w + 16, h: layout.mpBarY + layout.barH + 4}
	drawCached(screen, drawSlot{"HPとMP", i}, area, st, func(dst *ebiten.Image) {
		valueColor := uiColorText
		hpPalette := statusBarPalette{fill: uiColorHP, empty: color.RGBA{20, 50, 30, 255}}
		mpPalette := statusBarPalette{fill: uiColorMP, empty: color.RGBA{20, 30, 55, 255}}
		if st.hp <= 0 {
			valueColor, hpPalette, mpPalette = dimColor(valueColor, uiDownedScale), hpPalette.dimmed(), mpPalette.dimmed()
		}
		drawStatusGaugeRow(dst, g, layout, sx, sy+layout.hpBarY, w, st.hp, st.maxHP, alpha, hpValueColor(st.hp, st.maxHP, valueColor), valueColor, hpPalette)
		drawStatusGaugeRow(dst, g, layout, sx, sy+layout.mpBarY, w, st.mp, st.maxMP, alpha, valueColor, valueColor, mpPalette)
	})
}

// hpDangerPercent は、今のHPの数字を赤にする残りの割合(%)。
const hpDangerPercent = 25

// hpValueColor は、今のHPの数字の色。減っていないとき・倒れているときは normal。
func hpValueColor(hp, maxHP int, normal color.RGBA) color.RGBA {
	if hp > 0 && hp*100 <= maxHP*hpDangerPercent {
		return uiColorDanger
	}
	return normal
}

type statusBarPalette struct{ fill, empty color.RGBA }

// dimmed は倒れた仲間のバーの色。
func (p statusBarPalette) dimmed() statusBarPalette {
	return statusBarPalette{fill: dimColor(p.fill, uiDownedScale), empty: dimColor(p.empty, uiDownedScale)}
}

// drawStatusGaugeRow はHPまたはMPの「数値＋斜めバー」1行ぶんを描く。
func drawStatusGaugeRow(screen *ebiten.Image, g *Game, layout statusLayout, sx, barY, w float64, cur, maxVal int, alpha float64, curColor, valueColor color.RGBA, pal statusBarPalette) {
	ratio := 0.0
	if maxVal > 0 {
		ratio = min(float64(cur)/float64(maxVal), 1.0)
	}
	drawStatusValue(screen, g, layout, sx+statusValueOffsetX, barY-statusValueGapAboveBar, cur, maxVal, alpha, curColor, valueColor)
	drawSlantedStatusBar(screen, sx, barY, w, layout.barH, ratio,
		scaleAlpha(pal.fill, alpha), scaleAlpha(pal.empty, alpha))
}

// partyNamePosition returns the i-th party member's name draw position
// (baseX/baseY), in screen coordinates. Every other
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
const (
	namePlateLineOffsetX = -16.0
	namePlateLineOffsetY = 10.0

	namePlateMyTurnOffsetX = -56.0
	namePlateMyTurnOffsetY = -70.0
)

func (s *BattleScene) drawPartyName(screen *ebiten.Image, i int, baseX, baseY, alpha float64) {
	nameCol, lineImg := uiColorText, s.game.NameImg
	if s.game.PlayerHP[i] <= 0 {
		nameCol, lineImg = dimColor(uiColorText, uiDownedScale), s.game.NameDeadImg
	}

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(baseX+namePlateLineOffsetX, baseY+namePlateLineOffsetY)
	op.ColorScale.ScaleAlpha(float32(alpha))
	screen.DrawImage(lineImg, op)

	nameCol = scaleAlpha(nameCol, alpha)
	area := tapRect{x: baseX - 1, y: baseY - 1, w: battleStatusBlockW, h: battlePartyNameFontSize * 1.5}
	drawCached(screen, drawSlot{"味方の名前", i}, area, nameCol, func(dst *ebiten.Image) {
		glyphs := text.AppendGlyphs(nil, PlayerNames[i], s.game.FontFace(battlePartyNameFontSize), nil)
		drawOutlinedGlyphs(dst, glyphs, baseX, baseY, 1, nameCol, color.RGBA{0, 0, 0, uint8(255 * alpha)})
	})

	s.drawPartyStatIcons(screen, i, baseX+statIconOffsetX, baseY, alpha)
}

// drawMyTurnOverlay draws the command-selection highlight image for whichever
// party member is currently acting. It is drawn before the status bar so the
// name and HP/MP display remain in front of the highlight.
func (s *BattleScene) drawMyTurnOverlay(screen *ebiten.Image) {
	if s.waitingActor < 0 || !s.choosingAction() {
		return
	}
	x, y := partyNamePosition(s.waitingActor)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x+namePlateMyTurnOffsetX, y+namePlateMyTurnOffsetY)
	op.ColorScale.ScaleAlpha(float32(s.statusBarAlpha()))
	screen.DrawImage(s.game.NameMyTurnImg, op)
}
