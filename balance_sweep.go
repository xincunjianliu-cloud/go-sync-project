package main

import (
	"fmt"
	"image/color"
	"slices"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの「レベルごと」: 味方のレベルだけを変えて自動の戦闘をくり返し、
// いくつなら勝てるかを1つの表にする。

// balanceSweepRows は1回に調べるレベルの数。
const balanceSweepRows = 10

// balanceSweepSteps は選べるレベルの間隔。1のときは、今のレベルのまわりを調べる。
var balanceSweepSteps = []int{5, 1}

type balanceSweep struct {
	Levels []int
	Sims   []*balanceSim // Levelsと同じ並び
}

func newBalanceSweep(setup balanceSetup) *balanceSweep {
	w := &balanceSweep{Levels: sweepLevels(setup.SweepStep, setup.Level)}
	for _, lv := range w.Levels {
		setup.Level = lv
		w.Sims = append(w.Sims, newBalanceSim(setup))
	}
	return w
}

func sweepLevels(step, around int) []int {
	first := step
	if step == 1 {
		first = max(1, min(around-4, maxPlayerLevel-balanceSweepRows+1))
	}
	out := make([]int, balanceSweepRows)
	for i := range out {
		out[i] = first + i*step
	}
	return out
}

func (w *balanceSweep) valid() bool {
	if len(w.Levels) != balanceSweepRows || len(w.Sims) != balanceSweepRows {
		return false
	}
	for _, m := range w.Sims {
		if m == nil {
			return false
		}
	}
	return w.done() > 0
}

// done は、終わった戦闘の回数の合計。
func (w *balanceSweep) done() int {
	n := 0
	for _, m := range w.Sims {
		n += m.done
	}
	return n
}

// advance はdeadlineまで戦闘を進め、全部終わったらtrueを返す。
func (w *balanceSweep) advance(deadline time.Time) bool {
	for _, m := range w.Sims {
		if m.finished() {
			continue
		}
		if !m.advance(deadline) {
			return false
		}
		m.tally, m.seen, m.faced = nil, nil, nil // 表には要らず、保存すると大きい
	}
	return true
}

// at はレベルlvの結果。調べていなければnil。
func (w *balanceSweep) at(lv int) *balanceSim {
	if w != nil {
		for i, l := range w.Levels {
			if l == lv && w.Sims[i].done > 0 {
				return w.Sims[i]
			}
		}
	}
	return nil
}

func (w *balanceSweep) summary() string {
	setup := w.Sims[0].setup
	return simStyle(setup) + setup.summaryNoLevel()
}

// ---- 画面 ----

const (
	balSweepHeadY = 150.0
	balSweepRowY  = 176.0
	balSweepRowH  = 29.0
)

// balSweepCols は表の列の右端。
var balSweepCols = [...]struct {
	label string
	x     float64
}{{"レベル", 96}, {"勝った割合", 250}, {"前回", 330}, {"平均の時間", 480}, {"残りHPの平均", 650}, {"いちばん少ない", 820}, {"回数", 930}}

// running は、自動の戦闘を進めている途中か。
func (s *BalanceScene) running() bool { return s.simRunning || s.sweepRunning }

func (s *BalanceScene) startSweep() {
	if s.cannotFight() {
		return
	}
	s.setup.save()
	if s.sweep != nil && s.sweep.done() > 0 {
		s.prevSweep = s.sweep
	}
	s.sweep = newBalanceSweep(s.setup)
	s.sweepRunning = true
}

// stopRunning は自動の戦闘を途中で止める。そこまでの結果は残る。
func (s *BalanceScene) stopRunning() {
	if s.running() {
		s.simRunning, s.sweepRunning = false, false
		s.saveHistory()
	}
}

func (s *BalanceScene) sweepButtons() []balanceButton {
	start := balanceButton{rect: bottomRect(0, 3), label: "始める", strong: true, disabled: s.cannotFight(), action: s.startSweep}
	if s.sweepRunning {
		start.label, start.disabled, start.action = "止める", false, s.stopRunning
	}
	out := append(s.simOptionButtons(), start,
		balanceButton{rect: bottomRect(1, 3), label: "1つのレベルで戦う", disabled: s.sweepRunning, action: s.open(balViewSim)},
		balanceButton{rect: bottomRect(2, 3), label: "条件を変える", action: func() {
			s.stopRunning()
			s.open(balViewSetup)()
		}})
	for i, step := range balanceSweepSteps {
		out = append(out, balanceButton{
			rect: tapRect{gameWidth - balLeftX - float64(len(balanceSweepSteps)-i)*98 + balGridGap, 114, 90, 32}, label: fmt.Sprintf("%dずつ", step),
			selected: s.setup.SweepStep == step, disabled: s.sweepRunning, action: func() { s.setup.SweepStep = step },
		})
	}
	if s.sweep == nil {
		return out
	}
	for i, lv := range s.sweep.Levels {
		rect := tapRect{balLeftX, balSweepRowY + float64(i)*balSweepRowH, gameWidth - balLeftX*2, balSweepRowH - 2}
		out = append(out, balanceButton{
			rect: rect, label: fmt.Sprintf("Lv%d", lv), selected: s.setup.Level == lv, disabled: s.sweepRunning,
			draw:   func(screen *ebiten.Image, fg color.Color) { s.drawSweepRow(screen, i, rect.y+(rect.h-balFont)/2, fg) },
			action: func() { s.setup.Level = lv },
		})
	}
	return out
}

// sweepCells は表の1行。
func (s *BalanceScene) sweepCells(i int) [len(balSweepCols)]string {
	lv, m := s.sweep.Levels[i], s.sweep.Sims[i]
	out := [len(balSweepCols)]string{fmt.Sprintf("Lv%d", lv)}
	// 前回とは、同じ相手のときだけ比べる。
	if prev := s.prevSweep.at(lv); prev != nil && slices.Equal(prev.setup.Enemies, m.setup.Enemies) {
		out[2] = prev.simCells()[0]
	}
	if cells := m.simCells(); cells != nil {
		out[1], out[3], out[4], out[5], out[6] = cells[0], cells[1], cells[2], cells[3], fmt.Sprint(m.done)
	}
	return out
}

func (s *BalanceScene) drawSweepRow(screen *ebiten.Image, i int, y float64, fg color.Color) {
	face := s.game.FontFace(balFont)
	if s.sweepRunning { // 押せない間も、出た結果は読めるようにする
		fg = uiColorText
	}
	for c, cell := range s.sweepCells(i) {
		clr := fg
		if c != 1 && c != 0 {
			clr = balColorSub
		}
		drawTextAligned(screen, cell, face, balSweepCols[c].x, y, clr, text.AlignEnd, text.AlignStart)
	}
}

func (s *BalanceScene) drawSweep(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	s.drawSimOptions(screen)
	line := simStyle(s.setup) + s.setup.summaryNoLevel()
	if len(s.setup.Enemies) == 0 {
		line = "条件の画面で、戦う相手を選んでください"
	} else if s.sweep != nil {
		line = "今回 " + s.sweep.summary()
	}
	drawText(screen, fitText(line, face, 700), face, balLeftX, 120, uiColorText)
	if s.sweepRunning {
		s.drawProgress(screen, s.sweep.done(), balanceSweepRows*s.sweep.Sims[0].setup.SimCount)
	}
	if s.sweep == nil {
		for i, l := range wrapByWidth("味方のレベルだけを変えて、自動の戦闘をくり返します。「5ずつ」はLv5〜50、「1ずつ」は今のレベルのまわりの10レベルを調べます。表の行を押すと、そのレベルが条件の画面に入ります。", face, 900) {
			drawText(screen, l, face, balLeftX, balSweepRowY+float64(i)*balLineH, balColorSub)
		}
		return
	}
	for _, c := range balSweepCols {
		drawTextAligned(screen, c.label, face, c.x, balSweepHeadY, balColorSub, text.AlignEnd, text.AlignStart)
	}
}
