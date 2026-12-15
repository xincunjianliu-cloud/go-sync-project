package main

func isResultAdvancePressed() bool {
	return isConfirmKeyPressed() || len(justPressedTouchPoints()) > 0
}

// resetTapArmOnPhaseChange は、場面(battlePhase)が変わったら、1回目のタップを
// 済ませた印(tapArmed)を消す。相手選びやゲームオーバーの選択肢に入った
// ときは、最初からカーソルが乗っているものでも、1回目のタップは選ぶだけにする。
func (s *BattleScene) resetTapArmOnPhaseChange() {
	if s.battlePhase != s.tapArmPhase {
		s.tapArmPhase = s.battlePhase
		s.tapArmed = false
	}
}
