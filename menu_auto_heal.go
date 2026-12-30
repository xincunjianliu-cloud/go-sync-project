package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// 全快ボタン。メニューを開いた最初の画面で、パーティ一覧の下（サブ画面で
// 「全体」行が出るのと同じ場所・同じ見た目の箱）に表示し、押すとメニューで
// 使える回復スキルを自動で使って、全員のHPが満タンになるかMPが尽きるまで回復する。

// autoHealVisible はボタンを出すかどうか。メニューを開いた最初の画面
// （コマンド選択中）だけで表示する。
func (m *MenuScene) autoHealVisible() bool {
	return m.menuState == menuStateMain && !m.isModalMenuState()
}

// updateAutoHeal は全快ボタンの操作。Hキーなら1回で使う。指(クリック)では
// 1回目のタップで選び(ボタンが光る)、もう1回押すと使う。選んだあとに
// ほかの所を押したら、選ぶのをやめる。この入力を使い切ったらtrue。
func (m *MenuScene) updateAutoHeal() bool {
	if !m.autoHealVisible() {
		m.autoHealArmed = false
		return false
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyH) {
		m.autoHealArmed = false
		m.tryAutoHeal()
		return true
	}
	if !m.allTargetRowRect().justPressed(0) {
		if len(justPressedTouchPoints()) > 0 || len(inpututil.AppendJustPressedKeys(nil)) > 0 {
			m.autoHealArmed = false
		}
		return false
	}
	if _, ok := m.game.bestAutoHealCast(); !ok {
		m.autoHealArmed = false
		m.game.Audio.PlaySEByKey("error")
		return true
	}
	if tapArmButtonConfirm(&m.autoHealArmed, m.game.Audio) {
		m.autoHealArmed = false
		m.tryAutoHeal()
	}
	return true
}

func (m *MenuScene) drawAutoHealButton(screen *ebiten.Image) {
	if !m.autoHealVisible() {
		return
	}
	game := m.game
	_, enabled := game.bestAutoHealCast()
	// 1回目のタップで選んだときは、「全体」の行を選んだときと同じ見た目にする。
	armed := m.autoHealArmed && enabled
	col := keyHintColor(armed, enabled)

	box := m.allTargetRowBox()
	y := box.y + box.h/2
	drawUIBox(screen, box, armed)

	// PCでは名前の左にHキーを出し、キーも含めたまとまりで箱の真ん中に置く。
	left := box.x + box.w/2 - keyedLabelWidth(game, "H", ctrlLabelFontSize, "全快", menuAllTargetLabelFontSize, true)/2
	drawKeyedLabel(screen, game, "H", ctrlLabelFontSize, "全快", menuAllTargetLabelFontSize, left, y, col, true)
	if armed {
		drawSelectCursorAligned(screen, game.FontFace(menuAllTargetLabelFontSize), left-6, y, col, text.AlignEnd, text.AlignCenter)
	}
}

// menuHealGain は、target(partySizeなら全員)をamount回復すると実際に増えるHPの
// 合計。最大HPを超える分と、倒れている味方は数えない。
func (g *Game) menuHealGain(target, amount int) int {
	gain := 0
	for i := range partySize {
		if (i == target || target == partySize) && g.PlayerHP[i] > 0 {
			gain += min(amount, g.PlayerMaxHP[i]-g.PlayerHP[i])
		}
	}
	return gain
}

// healParty は、target(partySizeなら全員)をamount回復する。倒れている味方は回復しない。
func (g *Game) healParty(target, amount int) {
	for i := range partySize {
		if (i == target || target == partySize) && g.PlayerHP[i] > 0 {
			g.PlayerHP[i] = min(g.PlayerHP[i]+amount, g.PlayerMaxHP[i])
		}
	}
}

type autoHealCast struct {
	caster, cost   int
	target, amount int // menuHealGain・healPartyに渡す値
	gain           int
}

// bestAutoHealCast は今使える回復スキルの中から、消費MPあたりの実回復量が
// 最も多いもの（同率なら回復量が多いもの）を選ぶ。単体回復はHPの減りが
// 一番大きい味方に使う。戦闘不能の味方は回復しない。
func (g *Game) bestAutoHealCast() (autoHealCast, bool) {
	missing := func(i int) int { return g.menuHealGain(i, g.PlayerMaxHP[i]) }
	neediest := 0
	for i := range partySize {
		if missing(i) > missing(neediest) {
			neediest = i
		}
	}

	var best autoHealCast
	for caster := range partySize {
		if g.PlayerHP[caster] <= 0 {
			continue
		}
		for skillIdx, sk := range g.CharacterSkills(caster) {
			if !g.IsSkillUnlocked(caster, skillIdx) {
				continue
			}
			for _, data := range sk.Levels[:g.skillLevel(caster, skillIdx)] {
				if !data.IsHeal || data.MPCost > g.PlayerMP[caster] {
					continue
				}
				for _, target := range []int{neediest, partySize} {
					isAll := target == partySize
					if data.healMultiplier(isAll) <= 0 {
						continue
					}
					c := autoHealCast{caster: caster, cost: data.MPCost, target: target, amount: data.healAmount(g.PlayerMagicAtk[caster], isAll)}
					c.gain = g.menuHealGain(c.target, c.amount)
					// gain/cost の比較を掛け算で行う（cost=0 でも割り算しない）。
					rate, bestRate := c.gain*best.cost, best.gain*c.cost
					if c.gain > 0 && (best.gain == 0 || rate > bestRate || rate == bestRate && c.gain > best.gain) {
						best = c
					}
				}
			}
		}
	}
	return best, best.gain > 0
}

// AutoHealParty は、使える回復スキルを繰り返し使って味方のHPを回復し、
// 1回でも回復したら true を返す。
func (g *Game) AutoHealParty() bool {
	healed := false
	for {
		c, ok := g.bestAutoHealCast()
		if !ok {
			return healed
		}
		g.PlayerMP[c.caster] -= c.cost
		g.healParty(c.target, c.amount)
		healed = true
	}
}

func (m *MenuScene) tryAutoHeal() {
	if !m.game.AutoHealParty() {
		m.game.Audio.PlaySEByKey("error")
		return
	}
	m.game.Audio.PlaySEByKey("menu_heal")
}
