package main

import (
	"image/color"
	"math/rand/v2"

	"github.com/hajimehoshi/ebiten/v2"
)

// メニュー画面の揺れ。スキルレベルを長押しで上げている間は小さく揺れ続け
// （ゲージが溜まるほど強く）、上がった瞬間に大きく揺れる。

const (
	menuHoldShakeMin = 0.5 // 長押しし始めの揺れ幅(px)
	menuHoldShakeMax = 2.5 // ゲージが溜まりきる直前の揺れ幅(px)

	menuLevelUpShakePower = 8.0  // レベルが上がった瞬間の揺れ幅(px)
	menuLevelUpShakeTime  = 0.35 // その揺れが収まるまでの秒数
)

type menuShake struct {
	timer float64 // レベルアップの揺れの残り時間
	x, y  float64
	buf   *ebiten.Image
}

// triggerLevelUpShake はスキルレベルが上がったときの大きな揺れを始める。
func (m *MenuScene) triggerLevelUpShake() {
	m.shake.timer = menuLevelUpShakeTime
}

// updateShake は今のフレームの揺れ量を決める。
func (m *MenuScene) updateShake(dt float64) {
	power := 0.0
	if m.menuState == menuStateSkillSub && m.upgradeProgress > 0 {
		power = menuHoldShakeMin + (menuHoldShakeMax-menuHoldShakeMin)*min(m.upgradeProgress, 1)
	}
	if m.shake.timer > 0 {
		m.shake.timer = max(m.shake.timer-dt, 0)
		power = max(power, menuLevelUpShakePower*m.shake.timer/menuLevelUpShakeTime)
	}
	if power <= 0 {
		m.shake.x, m.shake.y = 0, 0
		return
	}
	m.shake.x = (rand.Float64()*2 - 1) * power
	m.shake.y = (rand.Float64()*2 - 1) * power
}

// drawShaken はdrawを揺れの分ずらして画面に描く。揺れていなければそのまま描く。
func (m *MenuScene) drawShaken(screen *ebiten.Image, draw func(*ebiten.Image)) {
	if m.shake.x == 0 && m.shake.y == 0 {
		draw(screen)
		return
	}
	if m.shake.buf == nil {
		m.shake.buf = ebiten.NewImage(gameWidth, gameHeight)
	} else {
		m.shake.buf.Clear()
	}
	draw(m.shake.buf)
	screen.Fill(color.Black)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(m.shake.x, m.shake.y)
	screen.DrawImage(m.shake.buf, op)
}
