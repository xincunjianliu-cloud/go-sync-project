package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (s *BattleScene) drawTimeline(screen *ebiten.Image) {
	barX, vertY := gameWidth/2.0, gameHeight/2.0
	if s.introActive {
		switch s.introPhase {
		case 0:
			barX -= s.introOffsetX
		case 1:
			vertY += s.introVertOffsetY
		}
	}
	drawImageCentered(screen, s.game.TimelineBarImg, barX, trackCenterY-2)
	if !s.introActive || s.introPhase >= 1 {
		drawImageCentered(screen, s.game.TimelineBarVertImg, goalCenterX, vertY)
	}
	if !s.introActive || s.introPhase >= 2 {
		drawImageCentered(screen, s.game.GoalImg, goalCenterX, trackCenterY)
	}
	if s.introActive && s.introPhase < 3 {
		return
	}

	s.drawNextTurnPreview(screen)

	icons, atGoal := s.timelineIconLayout()
	if s.battlePhase == phaseBattleEnd && !s.isWon {
		copy(icons, s.timelineIcons[:])
	} else {
		copy(s.timelineIcons[:], icons)
	}

	// 後に描くアイコンほど手前に出る。ゴールにいる人、次に進んでいる人を手前にする。
	order := make([]int, len(icons))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if atGoal[a] != atGoal[b] {
			if atGoal[b] {
				return -1
			}
			return 1
		}
		return cmp.Compare(s.atbGauge[a], s.atbGauge[b])
	})

	for _, actor := range order {
		icon := icons[actor]
		var img *ebiten.Image
		if isEnemyActor(actor) {
			e := &s.enemies[enemySlotFromActor(actor)]
			if e.HP <= 0 {
				continue
			}
			if icon.large {
				img = s.game.GetEnemyTimelineIconLarge(s.enemyType, e.Name)
			} else {
				img = s.game.GetEnemyTimelineIcon(s.enemyType, e.Name)
			}
		} else if icon.large {
			img = s.game.TimelineIconsLarge[actor]
		} else {
			img = s.game.TimelineIcons[actor]
		}
		drawImageCentered(screen, img, icon.x+icon.size/2, icon.y+icon.size/2)
	}
}

// timelineIconLayout は、全員(味方、敵の順)のアイコンの場所と、ゴールにいるか
// (atGoal)を返す。
func (s *BattleScene) timelineIconLayout() (icons []timelineIcon, atGoal []bool) {
	icons = make([]timelineIcon, partySize+len(s.enemies))
	atGoal = make([]bool, len(icons))
	// 相手を選ぶ間は、選んでいるところに含めない。
	selecting := s.waitingActor >= 0 &&
		(s.battlePhase == phasePlayerMenu || s.battlePhase == phaseSkillMenu ||
			s.battlePhase == phaseItemMenu || s.battlePhase == phaseItemTarget)

	for actor := range icons {
		party := !isEnemyActor(actor)
		active := selecting && actor == s.waitingActor
		// held は、行動を選んでいるか、行動した後でまだゴールに残っているか。
		held, waiting, ready := active, false, false
		if !party {
			ready = s.isActorReady(actor) || s.enemyIsActing && enemySlotFromActor(actor) == s.actingEnemySlot
		} else if s.game.PlayerHP[actor] > 0 {
			ready = s.isActorReady(actor)
			held = held || s.returnDelayTimer[actor] > 0
			waiting = s.waitStance[actor] || s.waitCancelHold[actor] > 0 || active && s.commandIndex == cmdWait
		}
		atGoal[actor] = ready || held && !waiting

		size := iconSize
		if held && !waiting {
			size *= 1.5
		}
		x, y := s.actorPosX(actor), trackCenterY-size/2
		if atGoal[actor] {
			x = goalCenterX - size/2
		}
		if party && s.deadWaitStuck[actor] {
			x = timelineStartX - size/2
		}
		if waiting {
			// たいき中のアイコンは、実際の高さで、ゴールの絵の下端から縦に積む。
			// 描くときに枠の真ん中へ寄せる分(size-高さ)/2を引いて、上端を合わせる。
			waitOrder := s.waitOrder
			if s.waitCancelHold[actor] > 0 {
				waitOrder = s.waitCancelOrder
			}
			row := slices.Index(waitOrder, actor)
			if row < 0 {
				row = len(s.waitOrder)
			}
			h := float64(s.game.TimelineIcons[actor].Bounds().Dy())
			y = trackCenterY + float64(s.game.GoalImg.Bounds().Dy())/2 - (size-h)/2 + float64(row)*h
		}
		// 味方が行動を選んでいる間、ほかの味方は大きくしない。
		large := (ready || held) && !waiting && (active || !party || !selecting)
		icons[actor] = timelineIcon{x: x, y: y, size: size, large: large}
	}
	return icons, atGoal
}

// drawNextTurnPreview は、いま選んでいる行動の後に戻る位置へ、自分のアイコンを
// 薄く出す。ほかの人のアイコンと見間違えないよう、ゆっくり明滅させる。
func (s *BattleScene) drawNextTurnPreview(screen *ebiten.Image) {
	pos, ok := s.nextTurnPreview()
	if !ok {
		return
	}
	const period, minAlpha, maxAlpha = 1.4, 0.35, 0.65
	wave := (1 + math.Cos(2*math.Pi*s.gaugeColorAnimTimer/period)) / 2
	img := s.game.TimelineIcons[s.waitingActor]
	b := img.Bounds()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(s.timelineIconX(pos)+(iconSize-float64(b.Dx()))/2, trackCenterY-float64(b.Dy())/2)
	op.ColorScale.ScaleAlpha(float32(minAlpha + (maxAlpha-minAlpha)*wave))
	screen.DrawImage(img, op)
}

// statusBarAlpha computes the intro fade-in alpha shared by the status HUD
// (name plates, HP/MP, and the my-turn overlay drawn separately on top).
func (s *BattleScene) statusBarAlpha() float64 {
	if !s.introActive {
		return 1
	}
	if s.introPhase < 3 {
		return 0
	}
	const fadeStart = 0.7
	ratio := 1 - s.introCharOffsetX/introStartOffsetX
	return min(max((ratio-fadeStart)/(1-fadeStart), 0), 1)
}

func (s *BattleScene) drawStatusBar(screen *ebiten.Image) {
	alpha := s.statusBarAlpha()
	for i := range partySize {
		x, y := partyNamePosition(i)
		s.drawPartyName(screen, i, x, y, alpha)
		drawStatusBox(screen, s.game, battleStatusLayout, i, x, y, battleStatusBlockW, alpha)
	}
}

func (s *BattleScene) drawGaugeTriangle(screen *ebiten.Image) {
	if !s.gaugeUnlocked {
		return
	}
	b := s.game.GaugeImg.Bounds()
	inner := tapRect{
		x: gaugeTriX + gaugeImgBorder, y: gaugeTriY + gaugeImgBorder,
		w: float64(b.Dx()) - gaugeImgBorder*2, h: float64(b.Dy()) - gaugeImgBorder*2,
	}
	// たまった段階を下から塗り、その上に、次の段階のとちゅうまでを塗る。
	const stageH = gaugePointsPerStage*gaugeFillPerPoint + gaugeDividerHeight
	full, rest := s.gaugePoint/gaugePointsPerStage, s.gaugePoint%gaugePointsPerStage
	for stage := range full {
		bottom := float64(stage) * stageH
		fillGaugeTriSegment(screen, inner, bottom, bottom+stageH, s.gaugeSegmentColor(stage))
	}
	if rest > 0 {
		bottom := float64(full) * stageH
		fillGaugeTriSegment(screen, inner, bottom, bottom+float64(rest)*gaugeFillPerPoint, s.gaugeSegmentColor(full))
	}

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(gaugeTriX, gaugeTriY)
	screen.DrawImage(s.game.GaugeImg, op)
}

func (s *BattleScene) drawSkillSubMenu(screen *ebiten.Image) {
	p := s.waitingActor
	skills := s.game.CharacterSkills(p)

	skillListFace := s.game.FontFace(battleListFontSize)
	lvFace := s.game.FontFace(battleSubLevelFontSize)
	mpFace := s.game.FontFace(battleSubMPFontSize)

	// 一覧は覚えているスキルだけを詰めて並べている。
	drawBattleSubWindow(screen)
	battleSubGrid.draw(screen, s.battleSkillRowCount(p), s.skillScroll.offset, func(dst *ebiten.Image, row int, rowRect tapRect) {
		i, ok := s.game.SkillAtDisplayRow(p, row)
		if !ok {
			return
		}
		sk := skills[i]
		curLv, lv := s.game.skillLevel(p, i), s.skillLevelCursor(p, i)
		cost := s.effectiveMPCost(sk.Levels[lv-1].MPCost)
		selected := i == s.skillIndex
		textCol := keyHintColor(selected, s.game.PlayerMP[p] >= cost)

		drawBattleRowBox(dst, rowRect, selected)
		nameX, nameY := battleListNamePoint(rowRect)
		drawTextAligned(dst, sk.Name, skillListFace, nameX, nameY, textCol, text.AlignStart, text.AlignCenter)

		// 下の段の左にMP。右の縦の真ん中に使うレベル、選んでいて強化してあればその上下に▲▼。
		lowerY := rowRect.y + battleSubLowerLineY
		drawTextAligned(dst, fmt.Sprintf("MP%d", cost), mpFace, nameX, lowerY, textCol, text.AlignStart, text.AlignCenter)
		cx, cy, _, _ := s.skillLevelSpinner(row)
		drawTextAligned(dst, skillLvText(lv), lvFace, cx, cy, textCol, text.AlignCenter, text.AlignCenter)
		if !selected || curLv <= 1 {
			return
		}
		// それ以上レベルを変えられない向きは灰色。
		drawSkillLevelArrow(dst, cx, cy-battleSkillLvArrowDY, true, keyHintColor(true, lv < curLv))
		drawSkillLevelArrow(dst, cx, cy+battleSkillLvArrowDY, false, keyHintColor(true, lv > 1))
	})
}

// drawBattleLog は、バトルログの文を、後ろに敷く帯(地の色に、上下に線)と
// いっしょに描く。
func (s *BattleScene) drawBattleLog(screen *ebiten.Image) {
	if s.battleLog == "" {
		return
	}
	fillRect(screen, 0, logPanelY, gameWidth, logPanelH, uiColorBoxFill)
	fillRect(screen, 0, logPanelY, gameWidth, 1, uiColorBoxLine)
	fillRect(screen, 0, logPanelY+logPanelH-1, gameWidth, 1, uiColorBoxLine)
	drawTextAligned(screen, s.battleLog, s.game.FontFace(18), gameWidth/2, logPanelY+logPanelH/2, uiColorText, text.AlignCenter, text.AlignCenter)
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

func (s *BattleScene) drawGameOverChoices(screen *ebiten.Image) {
	if s.battlePhase != phaseBattleEnd || s.isWon || s.battleLogTimer > 0 || s.balance != nil {
		return
	}
	drawUIBox(screen, tapRect{x: gameOverWinX, y: gameOverWinY, w: gameOverWinW, h: gameOverWinH}, false)

	face := s.game.FontFace(18)
	x := gameOverWinX + 24
	for i, label := range []string{"リトライ", "タイトルへ戻る"} {
		y := gameOverWinY + 22 + 28*float64(i)
		col := keyHintColor(s.gameOverIdx == i, true)
		if s.gameOverIdx == i {
			drawSelectCursor(screen, face, x, y, col)
		}
		drawText(screen, label, face, x+text.Advance("▶ ", face), y, col)
	}
}
