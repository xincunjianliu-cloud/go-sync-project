package main

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (s *BattleScene) drawTimeline(screen *ebiten.Image) {
	drawX, drawY := s.timelineDrawOrigin()
	goalX := s.goalScreenX()
	centerY := trackCenterY()

	introX := 0.0
	if s.introActive && s.introPhase == 0 {
		introX = -s.introOffsetX
	}

	introVertY := 0.0
	if s.introActive && s.introPhase == 1 {
		introVertY = s.introVertOffsetY
	}

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(drawX+introX, drawY)
	screen.DrawImage(s.game.TimelineBarImg, op)

	if !s.introActive || s.introPhase >= 1 {
		vertX, vertY := s.timelineVertDrawOrigin()
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(vertX, vertY+introVertY)
		screen.DrawImage(s.game.TimelineBarVertImg, op)
	}

	if !s.introActive || s.introPhase >= 2 {
		gw := float64(s.game.GoalImg.Bounds().Dx())
		gh := float64(s.game.GoalImg.Bounds().Dy())
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(goalX-gw/2, centerY-gh/2)
		screen.DrawImage(s.game.GoalImg, op)
	}

	if s.introActive && s.introPhase < 3 {
		return
	}

	frozen := s.battlePhase == phaseBattleEnd && !s.isWon

	anyoneSelecting := s.waitingActor >= 0 &&
		(s.battlePhase == phasePlayerMenu || s.battlePhase == phaseSkillMenu ||
			s.battlePhase == phaseItemMenu || s.battlePhase == phaseItemTarget)

	order := make([]int, partySize+len(s.enemies))
	for i := range order {
		order[i] = i
	}

	heldAtGoal := func(actor int) bool {
		isDead := actor < partySize && s.game.PlayerHP[actor] <= 0
		isActive := s.waitingActor == actor && (s.battlePhase == phasePlayerMenu || s.battlePhase == phaseSkillMenu || s.battlePhase == phaseItemMenu || s.battlePhase == phaseItemTarget)
		isHoldingSize := !isDead && actor < partySize && s.returnDelayTimer[actor] > 0
		isMyselfWaiting := !isDead && ((actor < partySize && (s.waitStance[actor] || s.waitCancelHold[actor] > 0)) || (isActive && s.commandIndex == cmdWait))
		ready := !isDead && s.isActorReady(actor)
		if isEnemyActor(actor) && s.enemyIsActing && enemySlotFromActor(actor) == s.actingEnemySlot {
			ready = true
		}
		return ready || ((isActive || isHoldingSize) && !isMyselfWaiting)
	}
	less := func(a, b int) bool {
		ha, hb := heldAtGoal(a), heldAtGoal(b)
		if ha != hb {
			return hb
		}
		return s.atbGauge[a] < s.atbGauge[b]
	}
	for i := range order {
		for j := i + 1; j < len(order); j++ {
			if less(order[j], order[i]) {
				order[i], order[j] = order[j], order[i]
			}
		}
	}

	for _, actor := range order {
		if isEnemyActor(actor) && s.enemies[enemySlotFromActor(actor)].HP <= 0 {
			continue
		}

		useSnapshot := frozen && actor < partySize

		var x, y, currentIconSize float64
		var isEnlarged bool

		if useSnapshot {
			x = s.tlFrozenX[actor]
			y = s.tlFrozenY[actor]
			currentIconSize = s.tlFrozenSize[actor]
			isEnlarged = s.tlFrozenLarge[actor]
		} else {
			isDead := actor < partySize && s.game.PlayerHP[actor] <= 0
			isActive := s.waitingActor == actor && (s.battlePhase == phasePlayerMenu || s.battlePhase == phaseSkillMenu || s.battlePhase == phaseItemMenu || s.battlePhase == phaseItemTarget)
			isHoldingPosition := !isDead && actor < partySize && s.returnDelayTimer[actor] > 0
			isHoldingSize := isHoldingPosition
			isMyselfWaiting := !isDead && ((actor < partySize && (s.waitStance[actor] || s.waitCancelHold[actor] > 0)) || (isActive && s.commandIndex == cmdWait))
			currentIconSize = float64(iconSize)
			if (isActive || isHoldingSize) && !isMyselfWaiting {
				currentIconSize = float64(iconSize) * 1.5
			}

			x = s.actorPosX(actor)
			ready := !isDead && s.isActorReady(actor)
			if isEnemyActor(actor) && s.enemyIsActing && enemySlotFromActor(actor) == s.actingEnemySlot {
				ready = true
			}
			if actor < partySize && s.deadWaitStuck[actor] {
				x = timelineStartX - (currentIconSize / 2)
			}
			if ready || ((isActive || isHoldingPosition) && !isMyselfWaiting) {
				x = goalX - (currentIconSize / 2)
			}
			if actor < partySize && s.deadWaitStuck[actor] {
				x = timelineStartX - (currentIconSize / 2)
			}

			y = centerY - currentIconSize/2

			if isMyselfWaiting {
				downCount := -1
				waitingOrder := s.waitOrder
				if actor < partySize && s.waitCancelHold[actor] > 0 {
					waitingOrder = s.waitCancelOrder
				}
				for orderIdx, actorIdx := range waitingOrder {
					if actorIdx == actor {
						downCount = orderIdx
						break
					}
				}
				if downCount == -1 {
					downCount = len(s.waitOrder)
				}
				// 待機中は常に通常サイズのアイコンなので、その実際の高さで
				// ゴール画像の下端から縦に積む。描画時に画像を枠の中央へ
				// 寄せる分(currentIconSize-高さ)/2を差し引いて上端を合わせる。
				waitIconH := float64(iconSize)
				if actor < partySize && s.game.TimelineIcons[actor] != nil {
					waitIconH = float64(s.game.TimelineIcons[actor].Bounds().Dy())
				}
				goalBottom := centerY + float64(s.game.GoalImg.Bounds().Dy())/2
				y = goalBottom + waitIconFirstGap - (currentIconSize-waitIconH)/2 +
					float64(downCount)*(waitIconH+waitIconStackGap)
			}

			blockedByOther := anyoneSelecting && actor != s.waitingActor && actor < partySize
			isEnlarged = (ready || isActive || isHoldingSize) && !isMyselfWaiting && !blockedByOther

			if actor < partySize {
				s.tlFrozenX[actor] = x
				s.tlFrozenY[actor] = y
				s.tlFrozenSize[actor] = currentIconSize
				s.tlFrozenLarge[actor] = isEnlarged
			}
		}

		var iconImg *ebiten.Image
		if actor < partySize {
			if isEnlarged {
				iconImg = s.game.TimelineIconsLarge[actor]
			} else {
				iconImg = s.game.TimelineIcons[actor]
			}
		} else {
			name := s.enemies[enemySlotFromActor(actor)].Name
			if isEnlarged {
				iconImg = s.game.GetEnemyTimelineIconLarge(s.enemyType, name)
			} else {
				iconImg = s.game.GetEnemyTimelineIcon(s.enemyType, name)
			}
		}

		iw := float64(iconImg.Bounds().Dx())
		ih := float64(iconImg.Bounds().Dy())

		offsetX := (currentIconSize - iw) / 2
		offsetY := (currentIconSize - ih) / 2

		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x+offsetX, y+offsetY)

		screen.DrawImage(iconImg, op)
	}
}

// statusBarAlpha computes the intro fade-in alpha shared by the status HUD
// (name plates, HP/MP, and the my-turn overlay drawn separately on top).
func (s *BattleScene) statusBarAlpha() float64 {
	alpha := 1.0
	if s.introActive {
		if s.introPhase < 3 {
			alpha = 0.0
		} else {
			ratio := 1.0 - s.introCharOffsetX/introStartOffsetX
			const fadeStart = 0.7
			if ratio < fadeStart {
				alpha = 0.0
			} else {
				alpha = (ratio - fadeStart) / (1.0 - fadeStart)
				if alpha > 1.0 {
					alpha = 1.0
				}
			}
		}
	}
	return alpha
}

func (s *BattleScene) drawStatusBar(screen *ebiten.Image) {

	alpha := s.statusBarAlpha()
	for i := range partySize {
		sx, sy := partyNamePosition(i)

		s.drawPartyName(screen, i, sx, sy, alpha)

		isDead := s.game.PlayerHP[i] <= 0
		valueColor := uiColorText
		if isDead {
			valueColor = uiColorDead
		}

		drawStatusBox(screen, s.game, sx, sy,
			s.game.PlayerHP[i], s.game.PlayerMaxHP[i],
			s.game.PlayerMP[i], s.game.PlayerMaxMP[i],
			alpha, valueColor, isDead)

	}
}

// statIconOrder is the fixed left-to-right order the battle HUD's per-stat
// icons are drawn in next to a party member's name: physical attack, magic
// attack, physical defense, magic defense, luck.
var statIconOrder = [...]StatKind{StatAtk, StatMat, StatDef, StatMdf, StatLuk}

// drawPartyStatIcons draws one icon per stat currently buffed or debuffed for
// party member i, packed left-to-right starting at (x, y) in statIconOrder.
// A stat with both a buff and a debuff active nets the two percentages and
// shows a single icon for whichever direction still wins, so at most one
// icon is drawn per stat: StatIconUpImgs[stat] (blue) when the net is
// positive, StatIconDownImgs[stat] (red) when negative, nothing when they
// cancel out exactly.
func (s *BattleScene) drawPartyStatIcons(screen *ebiten.Image, i int, x, y, alpha float64) {
	for _, stat := range statIconOrder {
		net := SumBuffPercent(s.PlayerBuffs[i], stat) - SumDebuffPercent(s.PlayerDebuffs[i], stat)
		if net == 0 {
			continue
		}
		img := s.game.StatIconDownImgs[stat]
		if net > 0 {
			img = s.game.StatIconUpImgs[stat]
		}
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x, y+statIconOffsetY)
		op.ColorScale.ScaleAlpha(float32(alpha))
		screen.DrawImage(img, op)
		x += float64(img.Bounds().Dx()) + statIconGapX
	}
}

func (s *BattleScene) drawGaugeTriangle(screen *ebiten.Image) {
	if !s.gaugeUnlocked {
		return
	}
	x := gaugeTriX
	y := gaugeTriY
	w := float64(s.game.GaugeImg.Bounds().Dx())
	h := float64(s.game.GaugeImg.Bounds().Dy())
	pad := gaugeImgBorder
	ix := x + pad
	iy := y + pad
	iw := w - pad*2
	ih := h - pad*2

	completedStages := s.gaugePoint / gaugePointsPerStage
	remainder := s.gaugePoint % gaugePointsPerStage
	filledHeight := float64(completedStages)*(float64(gaugePointsPerStage)*gaugeFillPerPoint+gaugeDividerHeight) +
		float64(remainder)*gaugeFillPerPoint
	if filledHeight > ih {
		filledHeight = ih
	}
	if filledHeight < 0 {
		filledHeight = 0
	}

	ixI := int(math.Round(ix))
	iyI := int(math.Round(iy))
	iwI := int(math.Round(iw))
	ihI := int(math.Round(ih))

	stageSlot := float64(gaugePointsPerStage)*gaugeFillPerPoint + gaugeDividerHeight

	for stage := 0; stage < completedStages && stage < gaugeMaxStage; stage++ {
		hStart := float64(stage) * stageSlot
		hEnd := hStart + stageSlot
		if hEnd > ih {
			hEnd = ih
		}
		s.fillGaugeTriSegment(screen, ixI, iyI, iwI, ihI, hStart, hEnd, s.gaugeSegmentColor(stage))
	}

	if remainder > 0 && completedStages < gaugeMaxStage {
		hStart := float64(completedStages) * stageSlot
		hEnd := hStart + float64(remainder)*gaugeFillPerPoint
		if hEnd > ih {
			hEnd = ih
		}
		s.fillGaugeTriSegment(screen, ixI, iyI, iwI, ihI, hStart, hEnd, s.gaugeSegmentColor(completedStages))
	}

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x, y)
	screen.DrawImage(s.game.GaugeImg, op)
}

// drawSkillSubMenuEnlarged is used only by the skill-upgrade tutorial's
// mockup (field_tutorial.go): it renders the normal skill submenu into a
// scratch buffer, then composites that buffer back onto screen scaled up by
// battleSkillPanelScale around battleSkillPanelPivot (the panel's own right
// edge) so the level number and its ▼ switch read more clearly while being
// explained, without pushing anything off the right edge of the screen.
// Real battles keep drawing drawSkillSubMenu at normal size.
func (s *BattleScene) drawSkillSubMenuEnlarged(screen *ebiten.Image) {
	if s.skillSubMenuImg == nil {
		s.skillSubMenuImg = ebiten.NewImage(gameWidth, gameHeight)
	}
	buf := s.skillSubMenuImg
	buf.Clear()
	s.drawSkillSubMenu(buf)

	pivotX, pivotY := s.battleSkillPanelPivot()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-pivotX, -pivotY)
	op.GeoM.Scale(battleSkillPanelScale, battleSkillPanelScale)
	op.GeoM.Translate(pivotX, pivotY)
	screen.DrawImage(buf, op)
}

func (s *BattleScene) drawSkillSubMenu(screen *ebiten.Image) {
	p := s.waitingActor
	skills := s.game.CharacterSkills(p)

	skillListFace := s.game.FontFace(battleSubSkillFontSize)
	lvFace := s.game.FontFace(battleSubLevelFontSize)
	arrowFace := s.game.FontFace(battleSkillLvArrowSize)
	mpFace := s.game.FontFace(battleSubMPFontSize)

	// 一覧は覚えているスキルだけを詰めて並べている。
	drawBattleList(screen, s.battleSkillRowCount(p), s.skillScroll.offset, func(dst *ebiten.Image, row int, rowRect tapRect) {
		i, ok := s.game.SkillAtDisplayRow(p, row)
		if !ok {
			return
		}
		sk := skills[i]
		curLv := min(max(s.game.PlayerSkillLv[p][i], 1), len(sk.Levels))

		lv := min(max(s.skillLevelCursors[p][i], 1), curLv)

		data := sk.Levels[lv-1]
		costText := fmt.Sprintf("MP%d", s.effectiveMPCost(data.MPCost))
		insufficient := s.game.PlayerMP[p] < s.effectiveMPCost(data.MPCost)

		selected := i == s.skillIndex

		textCol := uiColorText
		if selected {
			textCol = uiColorSelect
		}
		if insufficient {
			textCol = uiColorDisabled
		}

		s.drawBattleRowBox(dst, rowRect, selected, skillListFace)
		nameX, nameY := battleListNamePoint(rowRect)
		drawTextAligned(dst, sk.Name, skillListFace, nameX, nameY, textCol, text.AlignStart, text.AlignCenter)

		// 下の段。左にMP、右に「Lv3」。選んでいる行で強化してあるスキルだけ、
		// その右に▼(押すとレベルの一覧が開く)。
		ctl := s.skillLevelControl(row)
		drawTextAligned(dst, costText, mpFace, nameX, ctl.y, textCol, text.AlignStart, text.AlignCenter)
		drawTextAligned(dst, skillLvText(lv), lvFace, ctl.lvRight, ctl.y, textCol, text.AlignEnd, text.AlignCenter)
		if selected && curLv > 1 {
			drawTextAligned(dst, skillLvDropdownArrow, arrowFace, ctl.arrowX, ctl.y, textCol, text.AlignCenter, text.AlignCenter)
		}
	})
	s.drawSkillLevelDropdown(screen, p, skills)
}

// drawSkillLevelDropdown は、開いているレベルの一覧(Lv1〜今のレベル)を描く。
// 使うレベルの行を、選んでいる箱と同じ色で示す。
func (s *BattleScene) drawSkillLevelDropdown(screen *ebiten.Image, p int, skills []SkillDef) {
	i := s.skillIndex
	if !s.skillLvDropdownOpen || i < 0 || i >= len(skills) {
		return
	}
	curLv := s.skillCurrentLevel(p, i, skills)
	if curLv <= 1 {
		return
	}
	lv := min(max(s.skillLevelCursors[p][i], 1), curLv)
	lvFace := s.game.FontFace(battleSkillLvDropdownFontSize)
	rects := s.skillLevelDropdownRects(s.game.SkillDisplayRow(p, i), curLv)
	all := tapRect{x: rects[0].x, y: rects[0].y, w: rects[0].w, h: rects[len(rects)-1].y + rects[len(rects)-1].h - rects[0].y}
	fillRect(screen, all.x, all.y, all.w, all.h, battleRowBoxFill)
	for k, r := range rects {
		col := uiColorText
		if k+1 == lv {
			col = uiColorSelect
			fillRect(screen, r.x, r.y, r.w, r.h, battleRowBoxFillSel)
			strokeRectInside(screen, r, battleRowBoxBorder, battleRowBoxLineSel)
		}
		drawTextAligned(screen, skillLvText(k+1), lvFace, r.x+r.w/2, r.y+r.h/2, col, text.AlignCenter, text.AlignCenter)
	}
	strokeRectInside(screen, all, battleRowBoxBorder, battleRowBoxLine)
}

func (s *BattleScene) drawLogWindowBackground(screen *ebiten.Image) {
	winX := 0.0
	winW := float64(gameWidth)
	winY := logPanelY
	winH := 28.0
	fillRect(screen, winX, winY, winW, winH, color.RGBA{0, 0, 0, 200})
	borderColor := color.RGBA{255, 255, 255, 255}
	fillRect(screen, winX, winY, winW, 1, borderColor)
	fillRect(screen, winX, winY+winH-1, winW, 1, borderColor)
}

func (s *BattleScene) drawBattleMessage(screen *ebiten.Image) {
	if s.battleLog == "" {
		return
	}
	drawTextAligned(screen, s.battleLog, s.game.FontFace(18), float64(gameWidth)/2, logPanelY+logPanelH/2, uiColorText, text.AlignCenter, text.AlignCenter)
}

const (
	gameOverWinX, gameOverWinY = 380.0, 235.0
	gameOverWinW, gameOverWinH = 220.0, 80.0
)

// gameOverChoiceRects は「リトライ」「タイトルへ戻る」を押せる範囲。
func gameOverChoiceRects() []tapRect {
	const rowH = gameOverWinH / 2
	return []tapRect{
		{x: gameOverWinX, y: gameOverWinY, w: gameOverWinW, h: rowH},
		{x: gameOverWinX, y: gameOverWinY + rowH, w: gameOverWinW, h: rowH},
	}
}

func (s *BattleScene) drawDirectMessages(screen *ebiten.Image) {
	if s.battlePhase == phaseBattleEnd && !s.isWon && s.battleLogTimer <= 0 && s.balance == nil {
		winX, winY, winW, winH := gameOverWinX, gameOverWinY, gameOverWinW, gameOverWinH
		fillRect(screen, winX, winY, winW, winH, color.RGBA{40, 10, 10, 220})
		fillRect(screen, winX, winY, winW, 1, uiColorDanger)
		fillRect(screen, winX, winY+winH, winW, 1, uiColorDanger)
		fillRect(screen, winX, winY, 1, winH, uiColorDanger)
		fillRect(screen, winX+winW, winY, 1, winH, uiColorDanger)

		gameOverFace := s.game.FontFace(18)
		gameOverArrowGap := text.Advance("▶ ", gameOverFace)

		retryCol := uiColorText
		retrySelected := s.gameOverIdx == 0
		if retrySelected {
			retryCol = uiColorSelect
			drawSelectCursor(screen, gameOverFace, winX+24, winY+22, retryCol)
		}
		drawText(screen, "リトライ", gameOverFace, winX+24+gameOverArrowGap, winY+22, retryCol)

		titleCol := uiColorText
		titleSelected := s.gameOverIdx == 1
		if titleSelected {
			titleCol = uiColorSelect
			drawSelectCursor(screen, gameOverFace, winX+24, winY+50, titleCol)
		}
		drawText(screen, "タイトルへ戻る", gameOverFace, winX+24+gameOverArrowGap, winY+50, titleCol)
	}
}
