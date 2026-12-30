package main

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (s *BattleScene) Draw(screen *ebiten.Image) {
	if s.tutorialActive {
		s.drawBattleTutorial(screen)
		return
	}

	s.drawBackground(screen)
	s.drawEnemyHeader(screen)
	s.drawPartySprites(screen)

	if s.battlePhase == phaseBattleEnd && s.isWon {
		if s.resultSubPhase < resSubWinWait {
			s.drawUI(screen)
		}

		if s.resultSubPhase >= resSubResultFadeIn {
			s.drawResultPanel(screen)
		}
	} else {
		s.drawUI(screen)
	}
	s.balance.drawButtons(screen, s.game)
}

func (s *BattleScene) drawBackground(screen *ebiten.Image) {
	if bg := s.battleBgImage(); bg != nil {
		drawPixelBackground(screen, bg)
		return
	}
	screen.Fill(uiColorBackdrop)
}

// hitFlashIntensity は、攻撃が当たって光る強さ(0〜1)。timerは残り秒数。
func hitFlashIntensity(timer float64) float64 {
	r := max(timer, 0) / spriteFlashDuration
	return r * r
}

func (s *BattleScene) drawEnemyHeader(screen *ebiten.Image) {
	for i := range s.enemies {
		e := &s.enemies[i]
		if e.DeathPhase >= 2 || e.Image == nil {
			continue
		}

		x, y, _, _ := s.enemyDrawRect(i)

		var g ebiten.GeoM
		scale := float64(s.enemyImageScale())
		g.Scale(scale, scale)
		g.Translate(x+e.AttackOffsetX+s.shakeX, y+s.shakeY)
		if e.DeathPhase == 1 {
			op := &ebiten.DrawImageOptions{GeoM: g}
			op.ColorScale.ScaleAlpha(float32(e.Alpha))
			screen.DrawImage(e.Image, op)
			continue
		}

		drawWithHitFlash(screen, e.Image, g, hitFlashIntensity(e.HitFlashTimer))
	}
	// 文字は、手前の敵の絵に隠れないように、敵を全部描いてから重ねる。
	for i := range s.enemies {
		if alpha := s.enemyScanAlpha(i); alpha > 0 {
			s.drawEnemyScanInfo(screen, i, alpha)
		}
	}

	for _, p := range s.deathParticles {
		size := p.Size
		fillRect(screen, p.X-size/2+s.shakeX, p.Y-size/2+s.shakeY, size, size,
			scaleAlpha(uiColorText, p.Life))
	}
}

// partySpriteSrcRect computes the current sprite sheet and the sub-rect of
// the frame currently being displayed for party member i. Shared by drawing
// and by pixel-accurate touch hit-testing so both always agree on which
// frame is on screen.
func (s *BattleScene) partySpriteSrcRect(i int) (spriteSheet *ebiten.Image, srcRect image.Rectangle, ok bool) {
	spriteSheet = s.game.PlayerAttackSprites[i]
	if spriteSheet == nil {
		return nil, image.Rectangle{}, false
	}

	row, frame := s.partySpriteRowFrame(i)
	srcX := frame * battleSpriteCellW
	srcY := row * battleSpriteCellH
	bounds := spriteSheet.Bounds()
	if srcX >= bounds.Max.X || srcY >= bounds.Max.Y {
		return nil, image.Rectangle{}, false
	}
	srcRect = image.Rect(
		srcX,
		srcY,
		min(srcX+battleSpriteCellW, bounds.Max.X),
		min(srcY+battleSpriteCellH, bounds.Max.Y),
	)

	return spriteSheet, srcRect, true
}

// partySpriteRowFrame は味方iの今のポーズで表示する、スプライトシートの行とコマ。
func (s *BattleScene) partySpriteRowFrame(i int) (row, frame int) {
	frames := func(row int) int { return partySpriteRowFrames[i][row] }
	timer := s.playerAnimTimer[i]

	switch s.playerPose[i] {
	case poseDamage:
		return spriteRowDamage, loopFrame(frames(spriteRowDamage), timer)
	case poseWalk:
		return spriteRowWalk, loopFrame(frames(spriteRowWalk), timer)
	case poseReady:
		return spriteRowCommand, 0
	case poseReadyGlow:
		return spriteRowCommand, glowFrameForLevel(s.skillGlowLevel, timer, frames(spriteRowCommand))
	case poseAttack:
		return spriteRowAttack, actionFrame(frames(spriteRowAttack), s.attackPhaseTimer)
	case poseSkill:
		return s.actionRow[i], actionFrame(s.actionFrames[i], s.attackPhaseTimer)
	case poseHealCast:
		if i == s.healingCaster && s.healingAnimTimer[i] > 0 {
			n := s.actionFrames[i]
			return s.actionRow[i], actionFrame(n, actionAnimDuration(n)-s.healingAnimTimer[i])
		}
	case poseRecv:
		return s.recvRow[i], actionFrame(frames(s.recvRow[i]), timer)
	}
	return spriteRowIdle, loopFrame(frames(spriteRowIdle), timer)
}

// partySpriteOrigin は味方iのスプライトのマスを画面に描く左上の位置（揺れは含まない）。
// battleSpriteScale倍にしたマスの下端・左右中央を、画面上の枠
// （partyScreenX/Yから spriteFrameW×spriteFrameH）にそろえる。
func (s *BattleScene) partySpriteOrigin(i int) (x, y float64) {
	x = s.partyScreenX[i] + (spriteFrameW-battleSpriteCellW*battleSpriteScale)/2
	y = s.partyScreenY[i] + spriteFrameH - battleSpriteCellH*battleSpriteScale
	return x, y
}

func (s *BattleScene) drawPartySprites(screen *ebiten.Image) {
	for i := range partySize {
		spriteSheet, srcRect, ok := s.partySpriteSrcRect(i)
		if !ok {
			continue
		}
		frameImg := spriteSheet.SubImage(srcRect).(*ebiten.Image)

		op := &ebiten.DrawImageOptions{}
		s.partyScreenX[i] = partyBaseX + float64(i)*partyStepX + s.readySlideX[i] + s.introCharOffsetX + s.evadeOffsetX[i]
		s.partyScreenY[i] = partyBaseY + float64(i)*partyStepY

		originX, originY := s.partySpriteOrigin(i)
		op.GeoM.Scale(battleSpriteScale, battleSpriteScale)
		op.GeoM.Translate(originX+s.shakeX, originY+s.shakeY)

		if s.playerPose[i] == poseDead && s.playerFlashTimer[i] <= 0 {
			pulse := float32(0.5 + 0.5*math.Sin(s.playerAnimTimer[i]*2.2))
			op.ColorScale.Scale(1.0, 1.0-pulse*0.85, 1.0-pulse*0.85, 1.0)
			screen.DrawImage(frameImg, op)
			continue
		}

		drawWithHitFlash(screen, frameImg, op.GeoM, hitFlashIntensity(s.playerFlashTimer[i]))
	}
}

func (s *BattleScene) drawUI(screen *ebiten.Image) {
	s.drawTimeline(screen)
	if !s.introActive {
		s.drawMyTurnOverlay(screen)
	}
	s.drawStatusBar(screen)
	s.drawGaugeTriangle(screen)

	if s.introActive {
		return
	}

	for i := range s.enemies {
		if e := &s.enemies[i]; e.HP > 0 && e.Image != nil {
			s.drawEnemyStatIcons(screen, i)
		}
	}

	s.drawBattleLog(screen)
	s.drawGameOverChoices(screen)

	for _, pop := range s.damagePops {
		if pop.Timer < 0 {
			continue
		}
		fade := pop.alpha()
		popX := pop.X + *pop.SlideX + s.shakeX
		outline := scaleAlpha(uiColorBlack, fade)

		// Hit numbers punch upward once and settle back down (a single
		// hump, no repeated bouncing); heals keep the classic float-up-
		// and-fade motion (handled in Update).
		drawY := pop.Y
		if !pop.IsHeal {
			const wobbleDecay, wobbleAmp = 9.0, 21.6
			t := wobbleDecay * pop.Timer
			drawY -= wobbleAmp * t * math.Exp(1.0-t)
		}

		msg := fmt.Sprintf("%d", pop.Value)
		numFontSize := damagePopFontSize
		mainColor := scaleAlpha(damagePopColor(pop), fade)
		if pop.Label != "" {
			msg = pop.Label
		} else if pop.IsMiss {
			msg = "MISS"
		} else if pop.IsCrit && !pop.IsHeal {
			numFontSize = damagePopCritFontSize
		}
		numFace := s.game.FontFace(numFontSize)

		glyphs := text.AppendGlyphs(nil, msg, numFace, &text.LayoutOptions{PrimaryAlign: text.AlignCenter, SecondaryAlign: text.AlignCenter})
		drawOutlinedGlyphs(screen, glyphs, popX, drawY+s.shakeY, 2, mainColor, outline)

		// 数字の上の「CRITICAL」と「WEAK」。両方なら「WEAK」を上に重ねる。
		labelFace := s.game.FontFace(damagePopLabelFontSize)
		drawLabel := func(label string, gapY float64, clr color.RGBA) {
			drawTextAligned(screen, label, labelFace, popX+1.0, drawY-gapY+s.shakeY, outline, text.AlignCenter, text.AlignCenter)
			drawTextAligned(screen, label, labelFace, popX, drawY-gapY-1.0+s.shakeY, scaleAlpha(clr, fade), text.AlignCenter, text.AlignCenter)
		}
		weakGapY := damagePopWeakLabelGapY
		if pop.IsCrit {
			drawLabel("CRITICAL", damagePopCritLabelGapY, popColorCrit)
			weakGapY = damagePopCritLabelGapY + damagePopLabelStepY
		}
		if pop.IsWeak {
			drawLabel("WEAK", weakGapY, popColorDamage)
		}
	}

	s.drawAutoBattleButton(screen)

	switch s.battlePhase {
	case phasePlayerMenu:
		// オートの間は、次のフレームで自動で決めるので、コマンドを一瞬も出さない。
		if !s.autoBattleOn() {
			s.drawCommandPanel(screen)
			s.drawBottomDescription(screen, battleCommandDescription(s.commandIndex))
		}
	case phaseSkillMenu:
		s.drawCommandPanel(screen)
		s.drawSkillSubMenu(screen)
		s.drawBottomDescription(screen, s.selectedSkillData().Description)
	case phaseTargetSelect:
		s.drawTargetSelectUI(screen)
		s.drawBottomDescription(screen, s.targetSelectDescription())
	case phaseHealSelect:
		s.drawHealTargetUI(screen)
		s.drawBottomDescription(screen, s.targetSelectDescription())
	case phaseItemMenu:
		s.drawCommandPanel(screen)
		s.drawItemSubMenu(screen)
		s.drawBottomDescription(screen, s.currentItemDescription())
	case phaseItemTarget:
		s.drawItemTargetUI(screen)
		s.drawBottomDescription(screen, s.itemTargetDescription())
	}
}

// Damage popup colors, all in one place.
var (
	popColorDamage = uiColorText                    // damage dealt to enemies
	popColorCrit   = color.RGBA{255, 130, 40, 255}  // critical hit
	popColorHeal   = uiColorHP                      // HP recovery
	popColorMPHeal = uiColorMP                      // MP recovery
	popColorMiss   = color.RGBA{170, 170, 170, 255} // miss
)

// damagePopColor picks the popup color for pop (the caller fades it).
func damagePopColor(pop DamagePop) color.RGBA {
	switch {
	case pop.IsMiss:
		return popColorMiss
	case pop.IsMP:
		return popColorMPHeal
	case pop.IsHeal:
		return popColorHeal
	case pop.IsCrit:
		return popColorCrit
	}
	return popColorDamage
}

var elementNames = [elementalTypeCount]string{"炎", "雷", "氷", "風"}

const (
	enemyScanFontSize = 18
	enemyScanLineH    = 20.0

	// みやぶるを使った直後にHPと弱点を出しておく秒数と、そのうち最後に薄れて消える秒数。
	enemyScanShowTime = 3.0
	enemyScanFadeTime = 0.3
)

// enemyScanText is the HP and elemental weaknesses (negative resistances)
// みやぶる revealed.
func enemyScanText(e *EnemyUnit) string {
	weak := ""
	for i, r := range e.ElementResist {
		if r < 0 {
			weak += elementNames[i]
		}
	}
	if weak == "" {
		weak = "なし"
	}
	return fmt.Sprintf("HP %d/%d\n弱点:%s", e.HP, e.MaxHP, weak)
}

// enemyScanAlpha は、敵のHPと弱点を出す濃さ(0なら出さない)。みやぶるで調べた敵だけ、
// 使った直後と、攻撃する相手として狙っているあいだに出す。
func (s *BattleScene) enemyScanAlpha(slot int) float64 {
	e := &s.enemies[slot]
	if !e.Scanned || e.HP <= 0 || e.Image == nil {
		return 0
	}
	if s.battlePhase == phaseTargetSelect && (s.targetIndex == slot || s.currentAttackIsAllTarget()) {
		return 1
	}
	return min(e.ScanShowTimer/enemyScanFadeTime, 1)
}

// drawEnemyScanInfo は、HPと弱点を敵の絵の見えている部分の下のほうに重ねて描く。
// 顔にかかりにくい高さにしてある。選ぶ手は、この文字をよけて出す(drawTargetSelectUI)。
func (s *BattleScene) drawEnemyScanInfo(screen *ebiten.Image, slot int, alpha float64) {
	ink := s.enemyInkRect(slot)
	face := s.game.FontFace(enemyScanFontSize)
	glyphs := text.AppendGlyphs(nil, enemyScanText(&s.enemies[slot]), face, &text.LayoutOptions{PrimaryAlign: text.AlignCenter, SecondaryAlign: text.AlignEnd, LineSpacing: enemyScanLineH})
	drawOutlinedGlyphs(screen, glyphs, ink.x+ink.w/2+s.shakeX, ink.y+ink.h+s.shakeY, 2,
		scaleAlpha(uiColorText, alpha), scaleAlpha(uiColorBlack, alpha))
}

const (
	partyBaseY = 115.0

	// 味方は左上から右下へ斜めに並ぶ。partyBaseX/Yがいちばん上の人の枠の左上で、
	// 1人ごとにpartyStepX・partyStepYずつずらす。いちばん下の人の足元(400)は、
	// 右下のコマンドの箱の上端(battleCommandGrid、400)と同じ高さ(かからない)。
	// それより下には下げられないので、全体を下げるときは縦の間隔を詰める。
	// 横は、いちばん下の人の枠の右端(820)がオートのボタンの左端(838)の
	// 少し手前に来る所。678より右にすると、枠がボタンにかかる。
	partyBaseX = 660.0
	partyStepX = 32.0
	partyStepY = 63.0

	// 敵の横の位置は、絵の真ん中で決める(左端で決めると、絵が大きいほど味方の
	// ほうへ出てしまう)。敵が1体(ボスも雑魚も)のときはenemyCenterRefX、2体からは、ここから
	// enemyZigzagSpacingXずつ右(1・3体目)と左(2・4体目)にずらした2列に並ぶ。
	// 左右の列の間(110)は、いちばん幅の広い雑魚(オーク、116)どうしの端が触れるくらいの幅。
	// 画面の左端からここまでは、味方の並びの真ん中から右端までとほぼ同じ(左右のつり合い)。
	enemyCenterRefX     = 218.0
	enemyZigzagSpacingX = 55.0

	// 敵の縦の並びは味方と同じ間隔(partyStepY)。4体なら足元が味方4人の足元と
	// それぞれ同じ高さになり、3体以下はその4段の真ん中に寄せる。
	enemyCenterRefY = partyBaseY + float64(maxEnemies-1)/2.0*partyStepY + spriteFrameH
)

// enemyImageScale は、この戦闘の敵の絵を描くときの倍率。ボス戦の敵はボス1体だけ。
func (s *BattleScene) enemyImageScale() int {
	if _, ok := bossIndexFromEnemyType(s.enemyType); ok {
		return bossImageScale
	}
	return pixelArtScale
}

func (s *BattleScene) enemyDrawRect(slot int) (x, y, w, h float64) {
	n := len(s.enemies)
	if slot < 0 || slot >= n || s.enemies[slot].Image == nil {
		return enemyCenterRefX, enemyCenterRefY, 0, 0
	}
	img := s.enemies[slot].Image
	w = float64(img.Bounds().Dx() * s.enemyImageScale())
	h = float64(img.Bounds().Dy() * s.enemyImageScale())

	if _, ok := bossIndexFromEnemyType(s.enemyType); ok {
		// ボス(いつも1体)は縦位置を一番下の味方の足元に合わせる。
		groundY := partyBaseY + float64(partySize-1)*partyStepY + spriteFrameH
		return enemyCenterRefX - w/2, groundY - h, w, h
	}
	// Vertical position still follows the party's diagonal spacing reference.
	offsetY := float64(slot) - float64(n-1)/2.0
	y = enemyCenterRefY + offsetY*partyStepY - h

	// Horizontal position alternates right/left to form a zigzag row.
	centerX := enemyCenterRefX + enemyZigzagSpacingX
	if n == 1 {
		centerX = enemyCenterRefX
	} else if slot%2 == 1 {
		centerX = enemyCenterRefX - enemyZigzagSpacingX
	}
	return centerX - w/2, y, w, h
}

func (s *BattleScene) enemyCenter(slot int) (float64, float64) {
	x, y, w, h := s.enemyDrawRect(slot)
	return x + w/2, y + h/2
}
