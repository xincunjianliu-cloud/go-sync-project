package main

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// 雑魚戦のオート。ONの間は、味方の番が来てもコマンドを出さず、自動で
// 「たたかう」を出す(前にその人が狙った敵が生きていればその敵、いなければ
// いちばん前の敵)。MP・アイテム・巻き戻しは使わない。
// 逃げられる戦闘だけで使える(ボス戦・会話の途中の戦闘では出さない)。
// コマンドの枠のすぐ上の右端のボタンか、PCはOキー(Aは左の移動に使うので
// 使わない)で切り替える。ON/OFFはゲームを閉じるまで次の戦闘にも引き継ぐ。
// オートのまま全滅しないよう、味方のHPが2割を切るか倒れたら、オートは
// 自分で止まる(updateAutoBattleGuard)。

// autoBattleStopHPPercent は、オートが止まる味方のHPの割合(これより下)。
const autoBattleStopHPPercent = 20

// autoBattleKeyLabel はオートを切り替えるキー(ボタンに出す)。
const autoBattleKeyLabel = "O"

func isAutoBattleKeyPressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyO)
}

const (
	autoBattleButtonH   = 40.0
	autoBattleButtonGap = 8.0 // ボタンの下端から、コマンドの箱の上端まで

	autoBattleFontSize    = 20.0
	autoBattleKeyFontSize = 16.0
	autoBattleIconR       = 9.0  // ▶・‖の大きさ(半径)
	autoBattleIconInset   = 12.0 // 箱の右端から▶・‖の右端まで
)

// autoBattleButtonRect はオートのボタン。横の位置と幅は、いちばん右の列の
// コマンドの箱にそろえ、その箱のすぐ上に置く(スキル・アイテムの窓とも、
// 味方とも重ならない)。
func autoBattleButtonRect() tapRect {
	g := battleCommandGrid
	cmdBox := battleRowBoxRect(g.cellAt(g.cols, g.cols-1, 0))
	return tapRect{
		x: cmdBox.x,
		y: cmdBox.y - autoBattleButtonGap - autoBattleButtonH,
		w: cmdBox.w,
		h: autoBattleButtonH,
	}
}

// autoBattleAvailable は、いまオートのボタンを出して切り替えられるか。
func (s *BattleScene) autoBattleAvailable() bool {
	return !s.fleeForbidden() && !s.introActive && !s.tutorialActive &&
		!s.fleeSucceeded && s.battlePhase != phaseBattleEnd
}

// autoBattleOn は、いまオートで戦っているか。
func (s *BattleScene) autoBattleOn() bool {
	return s.game.BattleAuto && s.autoBattleAvailable()
}

// updateAutoBattleToggle は、ボタン・キーでオートを切り替える。この
// フレームの入力を使い切った(ほかの操作に回さない)ときtrue。
func (s *BattleScene) updateAutoBattleToggle() bool {
	if !s.autoBattleAvailable() || s.balance.simulating() {
		return false
	}
	pressed := isAutoBattleKeyPressed()
	if !pressed {
		r := autoBattleButtonRect()
		for _, p := range justPressedTouchPoints() {
			if r.contains(p) {
				pressed = true
				break
			}
		}
	}
	if !pressed {
		return false
	}
	s.game.BattleAuto = !s.game.BattleAuto
	if !s.game.BattleAuto {
		s.game.Audio.PlaySEByKey("cancel")
		return true
	}
	s.game.Audio.PlaySEByKey("decide")
	s.startAutoBattle()
	return true
}

// startAutoBattle は、オートをONにしたときに、選びかけのものをやめる。
func (s *BattleScene) startAutoBattle() {
	// 連携の待機はやめる(オートでは、たいきで全員がそろうことはない)。
	// 待機していた人は番が来ているので、すぐオートで動く。
	for i := range partySize {
		s.waitStance[i] = false
	}
	s.waitOrder = s.waitOrder[:0]
	s.pendingSynergy = false

	// スキル・アイテムの窓や、相手を選んでいるところなら、コマンドに戻す
	// (次のフレームのupdatePlayerMenuで、たたかうを出す)。
	switch s.battlePhase {
	case phaseSkillMenu, phaseItemMenu, phaseTargetSelect, phaseHealSelect, phaseItemTarget:
		s.pendingSkill = 0
		s.pendingItemID = ""
		s.battlePhase = phasePlayerMenu
	}
}

// autoBattleHPSafe は、味方iが倒れておらず、HPが2割以上あるか。
func (s *BattleScene) autoBattleHPSafe(i int) bool {
	hp := s.game.PlayerHP[i]
	return hp > 0 && hp*100 >= s.game.PlayerMaxHP[i]*autoBattleStopHPPercent
}

// updateAutoBattleGuard は、オートの間、味方のHPを見張る。オートを始めた
// (ONにした・ONのまま戦闘が始まった)ときにHPに余裕があった味方が、2割を
// 切るか倒れたら、オートをOFFにして知らせる。始めたときにもう減っていた
// 味方では止めない(わざとそのままオートにしたとみなす)。
func (s *BattleScene) updateAutoBattleGuard() {
	if !s.autoBattleOn() {
		s.autoGuardArmed = false
		return
	}
	if !s.autoGuardArmed {
		s.autoGuardArmed = true
		for i := range partySize {
			s.autoGuarded[i] = s.autoBattleHPSafe(i)
		}
		return
	}
	for i := range partySize {
		if !s.autoGuarded[i] || s.autoBattleHPSafe(i) {
			continue
		}
		s.game.BattleAuto = false
		s.autoGuardArmed = false
		s.game.Audio.PlaySEByKey("cancel")
		if s.game.PlayerHP[i] <= 0 {
			s.battleLog = "味方が倒れたためオートを解除した"
		} else {
			s.battleLog = "味方のHPが減ったためオートを解除した"
		}
		s.battleLogTimer = battleLogDuration
		return
	}
}

// runAutoAttack は、番が来た味方に、オートの「たたかう」を出させる。
func (s *BattleScene) runAutoAttack() {
	p := s.waitingActor
	if p < 0 || p >= partySize {
		s.battlePhase = phaseATB
		s.waitingActor = -1
		return
	}
	s.pendingSkill = 0
	s.pendingSynergy = false
	s.targetIndex = firstValidTarget(s.lastEnemyTarget[p], len(s.enemies), func(i int) bool {
		return s.enemies[i].HP > 0
	})
	s.lastEnemyTarget[p] = s.targetIndex
	s.executeNormalAttack(p)
}

// drawAutoBattleButton は、オートのボタンを描く。ONの間は選んでいる箱と同じ
// 色にし、右の印を▶(OFF・押すと始まる)から‖(ON・押すと止まる)に変える。
func (s *BattleScene) drawAutoBattleButton(screen *ebiten.Image) {
	if !s.autoBattleAvailable() {
		return
	}
	on := s.game.BattleAuto
	cell := autoBattleButtonRect()
	// drawBattleRowBoxはマスの内側に箱を描くので、その分だけ広げて渡す。
	cell = tapRect{x: cell.x - battleCellInset, y: cell.y - battleCellInset, w: cell.w + battleCellInset*2, h: cell.h + battleCellInset*2}
	box := drawBattleRowBox(screen, cell, on)
	col := keyHintColor(on, true)
	cy := box.y + box.h/2

	iconCX := box.x + box.w - autoBattleIconInset - autoBattleIconR
	drawAutoBattleIcon(screen, iconCX, cy, autoBattleIconR, on, col)

	// [O] オート は、箱の左端から▶・‖の左までの真ん中に置く。
	areaRight := iconCX - autoBattleIconR
	w := keyedLabelWidth(s.game, autoBattleKeyLabel, autoBattleKeyFontSize, "オート", autoBattleFontSize, true)
	left := box.x + (areaRight-box.x-w)/2
	drawKeyedLabel(screen, s.game, autoBattleKeyLabel, autoBattleKeyFontSize, "オート", autoBattleFontSize, left, cy, col, true)
}

// drawAutoBattleIcon は、OFFなら▶、ONなら‖を色colで描く(会話のオートの
// 印と同じ形。戦闘では箱の中に描くので、印の後ろの四角は描かない)。
func drawAutoBattleIcon(dst *ebiten.Image, cx, cy, r float64, on bool, col color.Color) {
	if on {
		barW, barH, gap := r*0.6, r*2, r*0.6
		vector.FillRect(dst, float32(cx-gap/2-barW), float32(cy-barH/2), float32(barW), float32(barH), col, true)
		vector.FillRect(dst, float32(cx+gap/2), float32(cy-barH/2), float32(barW), float32(barH), col, true)
		return
	}
	fillTriPath(dst, col, [][2]float64{
		{cx - r*0.75, cy - r},
		{cx - r*0.75, cy + r},
		{cx + r, cy},
	})
}
