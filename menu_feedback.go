package main

import "slices"

type confirmResult int

const (
	confirmPending confirmResult = iota
	confirmYes
	confirmNo
)

func confirmDialogRect() tapRect {
	return tapRect{
		x: float64(gameWidth)/2 - confirmPanelW/2 + confirmImageOffsetX,
		y: float64(gameHeight)/2 - confirmPanelH/2 + confirmImageOffsetY,
		w: confirmPanelW,
		h: confirmPanelH,
	}
}

// pollYesNoDialog は「はい／いいえ」の確認画面の操作。どの画面の確認も
// これを使う。上下キーで選んで決定キー、または選択肢を1回タップで決まる。
// cancelableなら、キャンセルキーと枠の外のタップは「いいえ」になる。
func pollYesNoDialog(game *Game, index, lockTicks *int, cancelable bool) confirmResult {
	if consumeDialogInputLock(lockTicks) {
		return confirmPending
	}
	if cancelable && isEscapePressed() {
		game.Audio.PlaySEByKey("cancel")
		return confirmNo
	}
	if moveListIndex(index, menuStepY(), 2) {
		game.Audio.PlaySEByKey("cursor")
	}
	tappedIdx, tapped := hitTestConfirmDialog(confirmImageOffsetX)
	if tapped {
		*index = tappedIdx
	}
	if tapped || isConfirmKeyPressed() {
		if *index == 0 {
			game.Audio.PlaySEByKey("decide")
			return confirmYes
		}
		game.Audio.PlaySEByKey("cancel")
		return confirmNo
	}
	if pts := justPressedTouchPoints(); cancelable && len(pts) > 0 && !confirmDialogRect().contains(pts[0]) {
		game.Audio.PlaySEByKey("cancel")
		return confirmNo
	}
	return confirmPending
}

func (m *MenuScene) pollConfirmDialog() confirmResult {
	return pollYesNoDialog(m.game, &m.confirmIndex, &m.inputLockTicks, true)
}

func (m *MenuScene) pollMessageDialog() bool {
	if consumeDialogInputLock(&m.inputLockTicks) {
		return false
	}
	pressed := isEscapePressed() || isConfirmKeyPressed() || len(justPressedTouchPoints()) > 0
	if pressed {
		m.game.Audio.PlaySEByKey("decide")
	}
	return pressed
}

func (m *MenuScene) isModalMenuState() bool {
	if m.showReturnTitleConfirm {
		return true
	}
	switch m.menuState {
	case menuStateSaveConfirm, menuStateLoadConfirm, menuStateSaveDone,
		menuStateOptionResetConfirm, menuStateOptionResetDone:
		return true
	}
	return false
}

func tapInsideRect(r tapRect) bool {
	return slices.ContainsFunc(justPressedTouchPoints(), r.contains)
}
