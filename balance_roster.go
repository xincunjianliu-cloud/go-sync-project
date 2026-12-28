package main

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの「全部の敵の表」: ボスとザコの全員と、同じレベルの味方で
// 1体ずつ自動の戦闘をくり返す。シートを直したとき、ほかの敵とのつり合いが
// くずれていないかを見る。

// balanceRosterCounts は、敵1体につき選べる回数。20回では、数値が同じでも
// 勝率が30%ほどずれることがあるので、選ぶまでは100回にする。
var balanceRosterCounts = []int{20, 100, 300}

const balanceRosterCount = 100

// newBalanceRoster は敵keysの表を作る。いつも同じ条件で比べられるように、
// setupから使うのは技のレベル・味方の動き・回数だけ。
func newBalanceRoster(setup balanceSetup, keys []string) simList {
	var out simList
	for _, key := range keys {
		b := setup.rosterSetup(key)
		out = append(out, newBalanceSim(b))
	}
	return out
}

// rosterSetup は、敵key1体と戦う条件。味方のレベルは敵に合わせる(上限まで)。
// ゲージは本編どおり、ボス1を倒した後の相手(ボス1よりレベルが高い相手)で使える。
func (b *balanceSetup) rosterSetup(key string) balanceSetup {
	e, _ := balanceEnemyStats(key)
	out := balanceSetup{
		Level: e.Lv, SkillLv: b.SkillLv, SimSkills: b.SimSkills,
		Gauge: e.Lv > BossDatabase["boss_1"].Lv,
	}
	out.addEnemy(key)
	out.normalize()
	out.SimCount = b.RosterCount
	return out
}

// rosterSim は、表listの中の敵keyの結果。まだ無ければnil。
func rosterSim(list simList, key string) *balanceSim {
	for _, m := range list {
		if m.done > 0 && m.setup.Enemies[0] == key {
			return m
		}
	}
	return nil
}

// validRoster は、保存してあった表が使えるか。
func validRoster(list simList) bool {
	for _, m := range list {
		if m == nil || len(m.setup.Enemies) != 1 {
			return false
		}
	}
	return list.done() > 0
}

// ---- 画面 ----

// balRosterCols は表の列の右端(敵の名前だけは左にそろえる)。
var balRosterCols = [...]balCol{
	{"敵", 0}, {"味方のLv", 280}, {"勝った割合", 400}, {"前回", 472}, {"平均の時間", 590}, {"前回", 690}, {"残りHPの平均", 830}, {"前回", 900},
}

func (s *BalanceScene) startRoster() {
	if s.loading {
		return
	}
	s.setup.save()
	if s.roster.done() > 0 {
		s.prevRoster = s.roster
	}
	s.roster = newBalanceRoster(s.setup, s.allEnemyKeys())
	s.rosterRunning = true
}

func (s *BalanceScene) rosterButtons() []balanceButton {
	start := balanceButton{rect: bottomRect(0, 3), label: "始める", strong: true, disabled: s.loading, action: s.startRoster}
	if s.rosterRunning {
		start.label, start.disabled, start.action = "止める", false, s.stopRunning
	}
	out := append(s.simOptionButtons(balanceRosterCounts, &s.setup.RosterCount), start,
		balanceButton{rect: bottomRect(1, 3), label: "1つの相手で戦う", disabled: s.rosterRunning, action: s.open(balViewSim)},
		balanceButton{rect: bottomRect(2, 3), label: "条件を変える", action: func() {
			s.stopRunning()
			s.open(balViewSetup)()
		}})
	pages := s.pages()
	s.rosterPage = max(0, min(s.rosterPage, len(pages)-1))
	for i := range pages {
		out = append(out, balanceButton{
			rect:  tapRect{gameWidth - balLeftX - float64(len(pages)-i)*98 + balGridGap, 114, 90, 32},
			label: enemyPageLabel(i), selected: s.rosterPage == i, action: func() { s.rosterPage = i },
		})
	}
	if s.roster == nil {
		return out
	}
	for i, key := range pages[s.rosterPage] {
		rect := tapRect{balLeftX, balSweepRowY + float64(i)*balSweepRowH, gameWidth - balLeftX*2, balSweepRowH - 2}
		picked := len(s.setup.Enemies) == 1 && s.setup.Zone == nil && s.setup.Enemies[0] == key
		out = append(out, balanceButton{
			rect: rect, label: key, selected: picked, disabled: s.rosterRunning,
			draw: func(screen *ebiten.Image, fg color.Color) {
				s.drawRosterRow(screen, key, rect.y+(rect.h-balFont)/2, fg)
			},
			action: func() { s.pickRosterEnemy(key) },
		})
	}
	return out
}

// pickRosterEnemy は、押した行の相手と味方のレベルを条件の画面に入れる。
func (s *BalanceScene) pickRosterEnemy(key string) {
	b := s.setup.rosterSetup(key)
	s.setup.Zone, s.setup.Enemies = nil, b.Enemies
	s.setup.Level, s.setup.Gauge = b.Level, b.Gauge
	s.setup.checkFirstSkill()
}

// rosterPrev は、敵keyの前回の結果。技のレベルと味方の動きが同じときだけ比べる。
// 無ければnil。
func (s *BalanceScene) rosterPrev(key string) *balanceSim {
	prev := rosterSim(s.prevRoster, key)
	if prev == nil || len(s.roster) == 0 {
		return nil
	}
	if now := s.roster[0].setup; prev.setup.SkillLv != now.SkillLv || prev.setup.SimSkills != now.SimSkills {
		return nil
	}
	return prev
}

// rosterCells は敵keyの行。
func (s *BalanceScene) rosterCells(key string) [len(balRosterCols)]string {
	e, _ := balanceEnemyStats(key)
	out := [len(balRosterCols)]string{e.Name, fmt.Sprintf("Lv%d", s.setup.rosterSetup(key).Level)}
	if m := rosterSim(s.roster, key); m != nil {
		out[1] = fmt.Sprintf("Lv%d", m.setup.Level)
		cells := m.simCells()
		out[2], out[4], out[6] = cells[0], cells[1], cells[2]
	}
	if cells := s.rosterPrev(key).simCells(); cells != nil {
		out[3], out[5], out[7] = cells[0], cells[1], cells[2]
	}
	return out
}

func (s *BalanceScene) rosterChanges(key string) [3]simChange {
	return rosterSim(s.roster, key).simChanges(s.rosterPrev(key))
}

func (s *BalanceScene) drawRosterRow(screen *ebiten.Image, key string, y float64, fg color.Color) {
	face := s.game.FontFace(balFont)
	if s.rosterRunning { // 押せない間も、出た結果は読めるようにする
		fg = uiColorText
	}
	cells := s.rosterCells(key)
	changes := s.rosterChanges(key)
	drawText(screen, cells[0], face, balSkillNameX, y, fg)
	for c := 1; c < len(cells); c++ {
		clr := fg
		if c%2 == 1 { // 味方のLvと前回
			clr = balColorSub
		} else {
			clr = changeColor(changes[c/2-1], clr)
		}
		drawTextAligned(screen, cells[c], face, balRosterCols[c].x, y, clr, text.AlignEnd, text.AlignStart)
	}
}

func (s *BalanceScene) drawRoster(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	s.drawSimOptions(screen)
	if s.roster == nil {
		for i, l := range wrapByWidth("ボスとザコの全員と、1体ずつ自動で戦って比べます。味方は敵と同じレベル(50まで)で、技のレベルは条件の画面のものです。細かい条件は使いません。表の行を押すと、その相手とレベルが条件の画面に入ります。", face, 900) {
			drawText(screen, l, face, balLeftX, balSweepRowY+float64(i)*balLineH, balColorSub)
		}
		return
	}
	now := s.roster[0].setup
	drawText(screen, fmt.Sprintf("今回 %s技%d", simStyle(now), now.SkillLv), face, balLeftX, 120, uiColorText)
	if s.rosterRunning {
		s.drawProgress(screen, s.roster.done(), len(s.roster)*now.SimCount)
	}
	var changes [][3]simChange
	for _, key := range s.pages()[s.rosterPage] {
		changes = append(changes, s.rosterChanges(key))
	}
	s.drawChangeLegend(screen, changes...)
	drawText(screen, balRosterCols[0].label, face, balSkillNameX, balSweepHeadY, balColorSub)
	for _, c := range balRosterCols[1:] {
		drawTextAligned(screen, c.label, face, c.x, balSweepHeadY, balColorSub, text.AlignEnd, text.AlignStart)
	}
}
