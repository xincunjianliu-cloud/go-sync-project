package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	dialogW           = 480.0
	dialogH           = 190.0
	dialogFontSize    = 22.0
	dialogTextOffsetY = 35.0

	dialogChoiceStartY = 108.0
	dialogChoiceGap    = 32.0
	dialogChoiceTapW   = 240.0
	dialogChoiceTapUp  = 6.0 // 押せる範囲の上端は、文字の上端よりこれだけ上
)

var dialogChoices = [...]string{"はい", "いいえ"}

type confirmResult int

const (
	confirmPending confirmResult = iota
	confirmYes
	confirmNo
)

// dialogRect は画面の真ん中に出す窓の範囲。
func dialogRect() tapRect {
	return tapRect{x: (gameWidth - dialogW) / 2, y: (gameHeight - dialogH) / 2, w: dialogW, h: dialogH}
}

// drawDialogPanel は、窓の地と文を描く。yは文の高さで、alignでその上端か真ん中かを選ぶ。
func drawDialogPanel(screen *ebiten.Image, game *Game, message string, y float64, align text.Align) {
	drawUIBox(screen, dialogRect(), false)

	face := game.FontFace(dialogFontSize)
	op := &text.DrawOptions{}
	op.GeoM.Translate(gameWidth/2, y)
	op.PrimaryAlign = text.AlignCenter
	op.SecondaryAlign = align
	op.LineSpacing = textHeight(face) + 4
	op.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, message, face, op)
}

// drawMessageDialog は、選ぶもののない窓を描く。操作はpollMessageDialog。
func drawMessageDialog(screen *ebiten.Image, game *Game, message string) {
	drawDialogPanel(screen, game, message, gameHeight/2, text.AlignCenter)
}

// drawConfirmDialog は「はい／いいえ」の確認画面を描く。操作はpollYesNoDialog。
func drawConfirmDialog(screen *ebiten.Image, game *Game, message string, selectedIndex int) {
	win := dialogRect()
	drawDialogPanel(screen, game, message, win.y+dialogTextOffsetY, text.AlignStart)
	drawDialogChoices(screen, game, dialogChoices[:], selectedIndex, win.y+dialogChoiceStartY)
}

// drawDialogChoices は、窓の選択肢を画面の左右中央に縦に並べて描く。yは1つ目の文字の上端。
// 全滅したときの「リトライ／タイトルへ戻る」も、これで描く。
func drawDialogChoices(screen *ebiten.Image, game *Game, choices []string, selectedIndex int, y float64) {
	face := game.FontFace(dialogFontSize)
	for i, choice := range choices {
		col := keyHintColor(i == selectedIndex, true)
		if i == selectedIndex {
			drawSelectCursor(screen, face, gameWidth/2-text.Advance(choice, face)/2-text.Advance("▶ ", face), y, col)
		}
		drawTextAligned(screen, choice, face, gameWidth/2, y, col, text.AlignCenter, text.AlignStart)
		y += dialogChoiceGap
	}
}

// dialogChoiceRects は、drawDialogChoicesで描いたn個の選択肢を押せる範囲。
func dialogChoiceRects(n int, y float64) []tapRect {
	rects := make([]tapRect, n)
	for i := range rects {
		rects[i] = tapRect{
			x: (gameWidth - dialogChoiceTapW) / 2, y: y - dialogChoiceTapUp + float64(i)*dialogChoiceGap,
			w: dialogChoiceTapW, h: dialogChoiceGap,
		}
	}
	return rects
}

func hitTestConfirmDialog() (int, bool) {
	return hitTestTapRects(dialogChoiceRects(len(dialogChoices), dialogRect().y+dialogChoiceStartY))
}

// pollYesNoDialog は「はい／いいえ」の確認画面の操作。どの画面の確認も
// これを使う。上下キーで選んで決定キー、または選択肢を1回タップで決まる。
// cancelableなら、キャンセルキーと枠の外のタップは「いいえ」になる。
func pollYesNoDialog(game *Game, index, lockTicks *int, cancelable bool) confirmResult {
	if consumeDialogInputLock(lockTicks) {
		return confirmPending
	}
	no := func() confirmResult {
		game.Audio.PlaySEByKey("cancel")
		return confirmNo
	}
	if cancelable && isEscapePressed() {
		return no()
	}
	if moveListIndex(index, menuStepY(), len(dialogChoices)) {
		game.Audio.PlaySEByKey("cursor")
	}
	tappedIdx, tapped := hitTestConfirmDialog()
	if tapped {
		*index = tappedIdx
	}
	if tapped || isConfirmKeyPressed() {
		if *index != 0 {
			return no()
		}
		game.Audio.PlaySEByKey("decide")
		return confirmYes
	}
	if pts := justPressedTouchPoints(); cancelable && len(pts) > 0 && !dialogRect().contains(pts[0]) {
		return no()
	}
	return confirmPending
}

func (m *MenuScene) pollConfirmDialog() confirmResult {
	return pollYesNoDialog(m.game, &m.confirmIndex, &m.inputLockTicks, true)
}

// pollMessageDialog は「セーブしました」のような、選ぶもののない窓の操作。
// 決定キーかキャンセルキー、または画面のどこかをタップすると閉じる(true)。
func pollMessageDialog(game *Game, lockTicks *int) bool {
	if consumeDialogInputLock(lockTicks) {
		return false
	}
	pressed := isEscapePressed() || isConfirmKeyPressed() || len(justPressedTouchPoints()) > 0
	if pressed {
		game.Audio.PlaySEByKey("decide")
	}
	return pressed
}

func (m *MenuScene) isModalMenuState() bool {
	if m.showReturnTitleConfirm || m.upgradeMsg != "" {
		return true
	}
	switch m.menuState {
	case menuStateSaveConfirm, menuStateLoadConfirm, menuStateSaveDone,
		menuStateOptionResetConfirm, menuStateOptionResetDone:
		return true
	}
	return false
}
