package main

import (
	"encoding/json"
	"fmt"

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
	endingLogoFadeInDelay       = 1.2
	endingLogoFadeInDuration    = 2.0
	endingLogoHoldDuration      = 4.0
	endingLogoFadeOutDuration   = 2.0
	endingLogoFadeOutStart      = endingLogoFadeInDelay + endingLogoFadeInDuration + endingLogoHoldDuration
	endingLogoDuration          = endingLogoFadeOutStart + endingLogoFadeOutDuration
	// 曲は、ロゴが消え始める0.7秒前に終わる。
	endingBGMFinishBeforeLogo = endingLogoFadeOutDuration + 0.7
	endingCreditTailDuration  = endingCreditsClearPause + endingLogoDuration - endingBGMFinishBeforeLogo
)

// CreditPage はクレジットの1項目。Linesの1つ目が役職名で、その下に残りの名前が並ぶ。
// どの行も画面の真ん中にそろえる。
type CreditPage struct {
	Lines []string `json:"lines"`
	// NewBlock はこの項目から新しいまとまり(絵、音など)が始まる印。前を広く空ける。
	NewBlock bool `json:"newBlock"`
}

// gapBefore は前の項目との間隔。
func (p CreditPage) gapBefore() float64 {
	if p.NewBlock {
		return creditBlockGap
	}
	return creditSectionGap
}

// height は項目の高さ。
func (p CreditPage) height() float64 {
	return float64(len(p.Lines)) * creditLineGap
}

// creditsPath はスタッフロールの文章。
const creditsPath = "assets/credits.json"

func loadCredits() ([]CreditPage, error) {
	data, err := loadAssetBytesCached(creditsPath)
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

	pages                []CreditPage
	creditScrollDistance float64
	creditMusicOffset    float64
	creditDuration       float64
	creditElapsed        float64

	phase              int
	creditPauseElapsed float64
	logoElapsed        float64

	skipConfirm    bool
	confirmIndex   int
	inputLockTicks int

	slots         slotList
	saveResultMsg string

	nextScene Scene
}

func NewEndingScene(game *Game, field *FieldScene) *EndingScene {
	pages, err := loadCredits()
	if err != nil || len(pages) == 0 {
		pages = []CreditPage{{Lines: []string{"THE END"}}}
	}
	return &EndingScene{
		game:                 game,
		field:                field,
		pages:                pages,
		creditScrollDistance: creditRollDistance(pages),
		creditDuration:       endingCreditRollDuration(creditFallbackMusicDuration, 0),
	}
}

// desiredBGM starts the ending track as the transition reveals the credits.
func (s *EndingScene) desiredBGM(transitionDuration float64) (string, float64) {
	s.creditMusicOffset = transitionDuration
	return bgmEnding, 2.0
}

func creditRollDistance(pages []CreditPage) float64 {
	contentHeight := 0.0
	for i, page := range pages {
		if i > 0 {
			contentHeight += page.gapBefore()
		}
		contentHeight += page.height()
	}
	return gameHeight + contentHeight
}

func creditScrollProgress(elapsed, duration float64) float64 {
	if duration <= 0 {
		return 1
	}
	return max(0, min(elapsed/duration, 1))
}

func (s *EndingScene) Update(dt float64) Scene {
	if s.nextScene != nil {
		return s.nextScene
	}
	switch s.phase {
	case endingPhaseCredits:
		s.updateCredits(dt)
	case endingPhaseCreditPause:
		s.creditPauseElapsed += dt
		if s.creditPauseElapsed >= endingCreditsClearPause {
			s.phase = endingPhaseLogo
		}
	case endingPhaseLogo:
		s.logoElapsed += dt
		if s.logoElapsed >= endingLogoDuration-endingBGMFinishBeforeLogo {
			s.game.Audio.StopBGM()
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
		if pollMessageDialog(s.game, &s.inputLockTicks) {
			s.nextScene = NewTitleScene(s.game)
		}
	}
	return s
}

// openDialog は、確認の窓を出す場面に移る。はじめはindex番目を選んでいる。
func (s *EndingScene) openDialog(phase, index int) {
	s.phase = phase
	s.confirmIndex = index
	lockDialogInput(&s.inputLockTicks)
}

func (s *EndingScene) updateCredits(dt float64) {
	if s.skipConfirm {
		s.updateSkipConfirm()
		return
	}
	if isSkipKeyPressed() || isSkipHintJustPressed(s.game) {
		s.skipConfirm = true
		s.openDialog(endingPhaseCredits, 1) // ほかの確認と同じく「いいえ」から
		s.game.Audio.PauseBGM()
		s.game.Audio.PlaySEByKey("decide")
		return
	}

	if position, musicDuration, ok := s.game.Audio.BGMPlaybackInfo(bgmEnding); ok {
		s.creditDuration = endingCreditRollDuration(musicDuration.Seconds(), s.creditMusicOffset)
		s.creditElapsed = followMusic(s.creditElapsed, min(position.Seconds()-s.creditMusicOffset, s.creditDuration), dt)
	} else {
		s.creditElapsed += dt
	}
	if s.creditElapsed >= s.creditDuration {
		s.phase = endingPhaseCreditPause
	}
}

// followMusic は、elapsedまで流れたクレジットを、曲の再生位置targetに合わせて進める。
// 進む速さは、ふつうの半分から倍まで。iPhoneで電話が来たときなど、音だけが止まる
// ことがあるので、曲の位置をそのまま使うと、クレジットが終わらなくなる。
func followMusic(elapsed, target, dt float64) float64 {
	return max(elapsed+dt/2, min(target, elapsed+2*dt))
}

func endingCreditRollDuration(musicDuration, musicOffset float64) float64 {
	return max(0, musicDuration-musicOffset-endingCreditTailDuration)
}

func (s *EndingScene) updateSkipConfirm() {
	switch pollYesNoDialog(s.game, &s.confirmIndex, &s.inputLockTicks, true) {
	case confirmNo:
		s.skipConfirm = false
		s.game.Audio.ResumeBGM()
	case confirmYes:
		s.skipConfirm = false
		s.game.Audio.StopBGM()
		s.phase = endingPhaseLogo
	}
}

func (s *EndingScene) enterAskSave() {
	s.openDialog(endingPhaseAskSave, 0)
}

func (s *EndingScene) updateAskSave() {
	// 「いいえ」はセーブせずにタイトルへ戻るので、キャンセルキーや
	// 枠の外のタップでは選ばせない。
	switch pollYesNoDialog(s.game, &s.confirmIndex, &s.inputLockTicks, false) {
	case confirmNo:
		s.nextScene = NewTitleScene(s.game)
	case confirmYes:
		s.slots.openFullScreen(true)
		s.phase = endingPhaseSaveSlot
	}
}

func (s *EndingScene) updateSaveSlot(dt float64) {
	if isBackPressed() {
		s.game.Audio.PlaySEByKey("cancel")
		s.phase = endingPhaseAskSave
		s.confirmIndex = 0
		return
	}
	if s.slots.update(dt, s.game) {
		s.game.Audio.PlaySEByKey("decide")
		s.openDialog(endingPhaseSlotConfirm, 1)
	}
}

func (s *EndingScene) updateSlotConfirm() {
	switch pollYesNoDialog(s.game, &s.confirmIndex, &s.inputLockTicks, true) {
	case confirmNo:
		s.slots.ignoreHeldTouch()
		s.phase = endingPhaseSaveSlot
	case confirmYes:
		s.saveResultMsg = "セーブしました"
		if err := s.field.saveToSlot(s.slots.index); err != nil {
			s.saveResultMsg = fmt.Sprintf("セーブに失敗しました（%v）", err)
		}
		s.openDialog(endingPhaseSaveDone, 0)
	}
}

func (s *EndingScene) Draw(screen *ebiten.Image) {
	screen.Fill(uiColorBlack)
	switch s.phase {
	case endingPhaseCredits:
		s.drawCredits(screen)
	case endingPhaseLogo:
		drawTitleLogo(screen, s.game.TitleLogoImg, 0, endingLogoAlpha(s.logoElapsed))
	case endingPhaseAskSave:
		drawConfirmDialog(screen, s.game, "クリアデータを保存しますか？", s.confirmIndex)
	case endingPhaseSaveSlot:
		s.slots.draw(screen, s.game)
		drawBackButton(screen, s.game) // 「クリアデータを保存しますか？」へ戻る
	case endingPhaseSlotConfirm:
		s.slots.draw(screen, s.game)
		drawConfirmDialog(screen, s.game, "セーブしますか？", s.confirmIndex)
	case endingPhaseSaveDone:
		s.slots.draw(screen, s.game)
		drawMessageDialog(screen, s.game, s.saveResultMsg)
	}
}

func (s *EndingScene) drawCredits(screen *ebiten.Image) {
	drawSkipHint(screen, s.game)
	face := s.game.FontFace(creditFontSize)
	y := gameHeight - s.creditScrollDistance*creditScrollProgress(s.creditElapsed, s.creditDuration)
	for i, page := range s.pages {
		if i > 0 {
			y += page.gapBefore()
		}
		for line, str := range page.Lines {
			if lineY := y + float64(line)*creditLineGap; lineY > -creditLineGap && lineY < gameHeight {
				drawTextAligned(screen, str, face, gameWidth/2, lineY, uiColorText, text.AlignCenter, text.AlignStart)
			}
		}
		y += page.height()
	}
	if s.skipConfirm {
		drawConfirmDialog(screen, s.game, "エンディングをスキップしますか？", s.confirmIndex)
	}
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
