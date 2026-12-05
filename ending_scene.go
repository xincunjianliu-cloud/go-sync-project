package main

import (
	"encoding/json"
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	creditLineGap               = 32.0
	creditSectionGap            = 24.0
	creditBlockGap              = 96.0
	creditFontSize              = 20.0
	creditFallbackMusicDuration = 90.0
	endingCreditsClearPause     = 1.5
	endingLogoFadeInDelay       = 0.8
	endingLogoFadeInDuration    = 0.8
	endingLogoHoldDuration      = 3.0
	endingLogoFadeOutDuration   = 0.8
	endingLogoFadeOutStart      = endingLogoFadeInDelay + endingLogoFadeInDuration + endingLogoHoldDuration
	endingLogoDuration          = endingLogoFadeOutStart + endingLogoFadeOutDuration
	endingBGMFinishBeforeLogo   = 1.5
	endingCreditTailDuration    = endingCreditsClearPause + endingLogoDuration - endingBGMFinishBeforeLogo
)

type CreditPage struct {
	Lines []string `json:"lines"`
}

func loadCredits(path string) ([]CreditPage, error) {
	data, err := loadAssetBytes(path)
	if err != nil {
		return nil, err
	}
	var f struct {
		Pages []CreditPage `json:"pages"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return f.Pages, nil
}

const (
	endingPhaseCredits = iota
	endingPhaseCreditPause
	endingPhaseLogo
	endingPhaseAskSave
	endingPhaseSaveSlot
	endingPhaseSlotConfirm
	endingPhaseSaveDone
)

type EndingScene struct {
	game  *Game
	field *FieldScene

	pages                 []CreditPage
	creditScrollDistance  float64
	creditMusicOffset     float64
	creditDuration        float64
	creditElapsed         float64
	creditFallbackElapsed float64
	creditPlaybackStarted bool
	creditPlaybackWarned  bool

	phase              int
	creditPauseElapsed float64
	logoElapsed        float64
	logoMissingWarned  bool
	endingBGMStopped   bool

	skipConfirm    bool
	skipConfirmIdx int

	askSaveIndex int

	slotIndex  int
	slotScroll scrollView
	slotData   [saveSlotCount]*SaveData
	slotThumbs [saveSlotCount]*ebiten.Image

	confirmIndex  int
	pendingSlot   int
	saveResultMsg string

	inputLockTicks int

	nextScene Scene
}

func NewEndingScene(game *Game, field *FieldScene) *EndingScene {
	pages, err := loadCredits("assets/credits.json")
	if err != nil || len(pages) == 0 {
		pages = []CreditPage{{Lines: []string{"THE END"}}}
	}
	return &EndingScene{
		game:                 game,
		field:                field,
		pages:                pages,
		creditScrollDistance: creditRollDistance(pages),
		creditDuration:       creditFallbackMusicDuration,
		phase:                endingPhaseCredits,
	}
}

// desiredBGM starts the ending track as the transition reveals the credits.
func (s *EndingScene) desiredBGM(transitionDuration float64) (string, float64, bool) {
	s.creditMusicOffset = transitionDuration
	return bgmEnding, 2.0, false
}

func creditRollDistance(pages []CreditPage) float64 {
	lineCount := 0
	sectionGapDistance := 0.0
	for i, page := range pages {
		if len(page.Lines) == 0 {
			continue
		}
		lineCount += len(page.Lines)
		if i > 0 {
			if isWideCreditBlock(page) {
				sectionGapDistance += creditBlockGap
			} else {
				sectionGapDistance += creditSectionGap
			}
		}
	}
	contentHeight := float64(lineCount)*creditLineGap + sectionGapDistance
	return float64(gameHeight) + contentHeight
}

func isWideCreditBlock(page CreditPage) bool {
	if len(page.Lines) == 0 {
		return false
	}
	return page.Lines[0] == "ENGINE" || page.Lines[0] == "Special Thanks"
}

func creditScrollProgress(elapsed, duration float64) float64 {
	if duration <= 0 {
		return 1
	}
	progress := elapsed / duration
	return max(0, min(progress, 1))
}

func (s *EndingScene) Update(dt float64) Scene {
	if s == nil {
		return s
	}
	if s.nextScene != nil {
		return s.nextScene
	}

	if s.phase == endingPhaseCredits {
		if s.skipConfirm {
			s.updateSkipConfirm()
			return s
		}
		if isSkipKeyPressed() || isSkipHintJustPressed(s.game) {
			s.skipConfirm = true
			s.skipConfirmIdx = 0
			lockDialogInput(&s.inputLockTicks)
			if s.game != nil {
				if s.game.Audio != nil {
					s.game.Audio.PauseBGM()
					s.game.Audio.PlaySEByKey("decide")
				}
			}
			return s
		}
	}

	switch s.phase {
	case endingPhaseCredits:
		s.updateCredits(dt)
	case endingPhaseCreditPause:
		s.creditPauseElapsed += dt
		if s.creditPauseElapsed >= endingCreditsClearPause {
			s.enterEndingLogo()
		}
	case endingPhaseLogo:
		s.logoElapsed += dt
		if !s.endingBGMStopped && s.logoElapsed >= endingLogoDuration-endingBGMFinishBeforeLogo {
			if s.game != nil && s.game.Audio != nil {
				s.game.Audio.StopBGM()
			}
			s.endingBGMStopped = true
		}
		if s.logoElapsed >= endingLogoDuration {
			s.enterAskSave()
		}
	case endingPhaseAskSave:
		s.updateAskSave()
	case endingPhaseSaveSlot:
		s.updateSaveSlot(dt)
	case endingPhaseSlotConfirm:
		s.updateSlotConfirm()
	case endingPhaseSaveDone:
		s.updateSaveDone()
	}
	return s
}

func (s *EndingScene) updateCredits(dt float64) {
	playbackAvailable := false
	if s.game != nil && s.game.Audio != nil {
		if position, musicDuration, ok := s.game.Audio.BGMPlaybackInfo(bgmEnding); ok {
			s.creditDuration = endingCreditRollDuration(musicDuration.Seconds(), s.creditMusicOffset)
			s.creditElapsed = max(0, min(position.Seconds()-s.creditMusicOffset, s.creditDuration))
			s.creditPlaybackStarted = s.creditDuration > 0
			playbackAvailable = s.creditPlaybackStarted
		}
	}
	if !playbackAvailable && s.creditPlaybackStarted {
		s.creditElapsed = min(s.creditElapsed+dt, s.creditDuration)
	} else if !playbackAvailable {
		if !s.creditPlaybackWarned {
			loadTrace("エンディング曲の再生位置を取得できないため、スタッフロールを%.0f秒で再生", endingCreditRollDuration(creditFallbackMusicDuration, 0))
			s.creditPlaybackWarned = true
		}
		s.creditDuration = endingCreditRollDuration(creditFallbackMusicDuration, 0)
		s.creditFallbackElapsed += dt
		s.creditElapsed = min(s.creditFallbackElapsed, s.creditDuration)
	}

	if s.creditElapsed >= s.creditDuration {
		s.enterCreditPause()
	}
}

func endingCreditRollDuration(musicDuration, musicOffset float64) float64 {
	return max(0, musicDuration-musicOffset-endingCreditTailDuration)
}

func (s *EndingScene) updateSkipConfirm() {
	switch pollYesNoDialog(s.game, &s.skipConfirmIdx, &s.inputLockTicks, true) {
	case confirmPending:
		return
	case confirmNo:
		s.skipConfirm = false
		s.resumeCredits()
		return
	}
	s.skipConfirm = false
	s.game.Audio.StopBGM()
	s.endingBGMStopped = true
	s.enterEndingLogo()
}

func (s *EndingScene) resumeCredits() {
	if s.game != nil && s.game.Audio != nil {
		s.game.Audio.ResumeBGM()
	}
}

func (s *EndingScene) enterEndingLogo() {
	s.phase = endingPhaseLogo
	s.logoElapsed = 0
}

func (s *EndingScene) enterCreditPause() {
	s.phase = endingPhaseCreditPause
	s.creditPauseElapsed = 0
}

func (s *EndingScene) enterAskSave() {
	s.phase = endingPhaseAskSave
	s.askSaveIndex = 0
	lockDialogInput(&s.inputLockTicks)
}

func (s *EndingScene) updateAskSave() {
	// 「いいえ」はセーブせずにタイトルへ戻るので、キャンセルキーや
	// 枠の外のタップでは選ばせない。
	switch pollYesNoDialog(s.game, &s.askSaveIndex, &s.inputLockTicks, false) {
	case confirmPending:
		return
	case confirmNo:
		s.nextScene = NewTitleScene(s.game)
		return
	}
	loadSlots(s.game, &s.slotData, &s.slotThumbs)
	s.slotIndex = 1
	s.slotScroll = scrollView{list: dragScrollState{suppressUntilRelease: true}}
	s.phase = endingPhaseSaveSlot
}

func (s *EndingScene) updateSaveSlot(dt float64) {
	if isEscapePressed() {
		s.game.Audio.PlaySEByKey("cancel")
		s.phase = endingPhaseAskSave
		s.askSaveIndex = 0
		return
	}

	if !updateSlotSelection(dt, s.game, &s.slotScroll, &s.slotIndex, slotCardStartX-80, slotCardStartY, 0, true) {
		return
	}
	s.game.Audio.PlaySEByKey("decide")
	s.pendingSlot = s.slotIndex
	s.confirmIndex = 1
	s.phase = endingPhaseSlotConfirm
	lockDialogInput(&s.inputLockTicks)
}

func (s *EndingScene) updateSlotConfirm() {
	switch pollYesNoDialog(s.game, &s.confirmIndex, &s.inputLockTicks, true) {
	case confirmPending:
		return
	case confirmNo:
		s.slotScroll.list = dragScrollState{suppressUntilRelease: true}
		s.phase = endingPhaseSaveSlot
		return
	}

	slot := s.pendingSlot
	if s.field == nil {
		s.saveResultMsg = "セーブに失敗しました（保存元のデータが見つかりません）"
	} else {
		globalActiveFieldInstanceForSave = s.field
		err := SaveGame(slot, s.field.currentMap, s.field.px, s.field.py, s.game.PlayerHP)
		s.game.saveThumbToFile(slot)
		if err != nil {
			s.saveResultMsg = fmt.Sprintf("セーブに失敗しました（%v）", err)
			s.game.Audio.PlaySEByKey("error")
		} else {
			s.saveResultMsg = "セーブしました"
			s.game.Audio.PlaySEByKey("save_done")
		}
	}
	s.phase = endingPhaseSaveDone
	lockDialogInput(&s.inputLockTicks)
}

func (s *EndingScene) updateSaveDone() {
	if consumeDialogInputLock(&s.inputLockTicks) {
		return
	}
	tapped := endingSaveDoneButtonTapped(justPressedTouchPoints())
	if !isConfirmKeyPressed() && !tapped {
		return
	}
	s.game.Audio.PlaySEByKey("decide")
	s.nextScene = NewTitleScene(s.game)
}

func endingSaveDoneButtonRect() tapRect {
	panel := confirmDialogRect()
	const (
		buttonWidth  = 200.0
		buttonHeight = 42.0
		buttonBottom = 14.0
	)
	return tapRect{
		x: panel.x + (panel.w-buttonWidth)/2,
		y: panel.y + panel.h - buttonBottom - buttonHeight,
		w: buttonWidth,
		h: buttonHeight,
	}
}

func endingSaveDoneButtonTapped(points []touchPoint) bool {
	button := endingSaveDoneButtonRect()
	for _, point := range points {
		if button.contains(point) {
			return true
		}
	}
	return false
}

func (s *EndingScene) drawSaveDone(screen *ebiten.Image) {
	panel := confirmDialogRect()
	fillRect(screen, panel.x, panel.y, panel.w, panel.h, uiColorText)
	fillRect(
		screen,
		panel.x+confirmPanelBorderWidth,
		panel.y+confirmPanelBorderWidth,
		panel.w-confirmPanelBorderWidth*2,
		panel.h-confirmPanelBorderWidth*2,
		uiColorConfirmBg,
	)

	drawTextAligned(screen, s.saveResultMsg, s.game.FontFace(confirmFontSize), panel.x+panel.w/2, panel.y+48, uiColorText, text.AlignCenter, text.AlignCenter)

	button := endingSaveDoneButtonRect()
	fillRect(screen, button.x, button.y, button.w, button.h, uiColorSelect)
	drawTextAligned(screen, "タイトルへ", s.game.FontFace(confirmFontSize), button.x+button.w/2, button.y+button.h/2, color.NRGBA{20, 20, 20, 255}, text.AlignCenter, text.AlignCenter)
}

func (s *EndingScene) Draw(screen *ebiten.Image) {
	if s == nil {
		return
	}
	screen.Fill(color.RGBA{0, 0, 0, 255})

	switch s.phase {
	case endingPhaseAskSave:
		drawConfirmDialog(screen, s.game, "クリアデータを保存しますか？", s.askSaveIndex, confirmImageOffsetX)
		return
	case endingPhaseLogo:
		s.drawEndingLogo(screen)
		return
	case endingPhaseSaveSlot:
		drawSlotList(screen, s.game, s.slotIndex, s.slotData, s.slotThumbs, s.slotScroll.offset, slotCardStartX-80, slotCardStartY, true)
		return
	case endingPhaseSlotConfirm:
		drawSlotList(screen, s.game, s.slotIndex, s.slotData, s.slotThumbs, s.slotScroll.offset, slotCardStartX-80, slotCardStartY, true)
		drawConfirmDialog(screen, s.game, "セーブしますか？", s.confirmIndex, confirmImageOffsetX)
		return
	case endingPhaseSaveDone:
		drawSlotList(screen, s.game, s.slotIndex, s.slotData, s.slotThumbs, s.slotScroll.offset, slotCardStartX-80, slotCardStartY, true)
		s.drawSaveDone(screen)
		return
	}

	if s.phase == endingPhaseCredits {
		drawSkipHint(screen, s.game)
		progress := creditScrollProgress(s.creditElapsed, s.creditDuration)
		scrollOffset := s.creditScrollDistance * progress
		col := color.RGBA{255, 255, 255, 255}
		lineY := float64(gameHeight) - scrollOffset
		for pageIndex, page := range s.pages {
			if len(page.Lines) == 0 {
				continue
			}
			if pageIndex > 0 {
				if isWideCreditBlock(page) {
					lineY += creditBlockGap
				} else {
					lineY += creditSectionGap
				}
			}
			for _, line := range page.Lines {
				drawTextAligned(screen, line, s.game.FontFace(creditFontSize), float64(gameWidth)/2, lineY, col, text.AlignCenter, text.AlignStart)
				lineY += creditLineGap
			}
		}
	}
	if s.skipConfirm {
		drawConfirmDialog(screen, s.game,
			"エンディングをスキップしますか？",
			s.skipConfirmIdx, confirmImageOffsetX)
	}
}

func (s *EndingScene) drawEndingLogo(screen *ebiten.Image) {
	if s.game == nil || s.game.TitleLogoImg == nil {
		if !s.logoMissingWarned {
			loadTrace("エンディングロゴを表示できません: assets/images/title/title_logo.png が未読み込みです")
			s.logoMissingWarned = true
		}
		return
	}
	drawTitleLogo(screen, s.game.TitleLogoImg, 0, endingLogoAlpha(s.logoElapsed))
}

func endingLogoAlpha(elapsed float64) float64 {
	if elapsed < endingLogoFadeInDelay {
		return 0
	}
	fadeInElapsed := elapsed - endingLogoFadeInDelay
	if fadeInElapsed < endingLogoFadeInDuration {
		return max(0, fadeInElapsed/endingLogoFadeInDuration)
	}
	if elapsed > endingLogoFadeOutStart {
		return max(0, (endingLogoDuration-elapsed)/endingLogoFadeOutDuration)
	}
	return 1
}
