package main

import (
	"fmt"
	"image/color"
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
	Sims   simList // Levelsと同じ並び
}

// simList は、表にするために条件を変えて順に進める自動の戦闘。
type simList []*balanceSim

// done は、終わった戦闘の回数の合計。
func (l simList) done() int {
	n := 0
	for _, m := range l {
		n += m.done
	}
	return n
}

// advance はdeadlineまで戦闘を進め、全部終わったらtrueを返す。
func (l simList) advance(deadline time.Time) bool {
	for _, m := range l {
		if m.finished() {
			continue
		}
		if !m.advance(deadline) {
			return false
		}
		m.tally, m.faced = nil, nil // 表には要らず、保存すると大きい
	}
	return true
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
	return w.Sims.done() > 0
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

// ---- 画面 ----

const (
	balSweepHeadY = 150.0
	balSweepRowY  = 176.0
	balSweepRowH  = 29.0
)

// balCol は表の列の見出しと、右端の場所。
type balCol struct {
	label string
	x     float64
}

var balSweepCols = [...]balCol{
	{"レベル", 84}, {"勝った割合", 250}, {"前回", 340}, {"平均の時間", 520}, {"前回", 640}, {"残りHPの平均", 830}, {"前回", 920},
}

// running は、自動の戦闘を進めている途中か。
func (s *BalanceScene) running() bool { return s.simRunning || s.sweepRunning }

func (s *BalanceScene) startSweep() {
	if s.cannotFight() {
		return
	}
	s.setup.save()
	setup := s.setup.snapshot()
	kept := s.sweep
	// 今の条件と比べられるほうを、前回に残す。
	if !kept.matches(setup) && s.prevSweep.matches(setup) {
		kept = s.prevSweep
	}
	if kept != nil && kept.Sims.done() > 0 {
		s.prevSweep = kept
	}
	s.sweep = newBalanceSweep(s.setup)
	s.sweepRunning = true
}

// matches は、setupと同じ条件(レベルと回数は別)で調べた表か。
func (w *balanceSweep) matches(setup balanceSetup) bool {
	return w != nil && w.Sims.done() > 0 && w.Sims[0].setup.sameFight(setup)
}

// shownSweep は画面に出す表。今の条件で調べたものでなければnil。
func (s *BalanceScene) shownSweep() *balanceSweep {
	if s.sweepRunning || s.sweep.matches(s.setup.snapshot()) {
		return s.sweep
	}
	return nil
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
		balanceButton{rect: bottomRect(2, 3), label: "条件の画面へ", action: func() {
			s.stopRunning()
			s.open(balViewSetup)()
		}})
	for i, step := range balanceSweepSteps {
		out = append(out, balanceButton{
			rect: tapRect{gameWidth - balLeftX - float64(len(balanceSweepSteps)-i)*98 + balGridGap, 114, 90, 32}, label: fmt.Sprintf("%dずつ", step),
			selected: s.setup.SweepStep == step, disabled: s.sweepRunning, action: func() { s.setup.SweepStep = step },
		})
	}
	w := s.shownSweep()
	if w == nil {
		return out
	}
	for i, lv := range w.Levels {
		rect := tapRect{balLeftX, balSweepRowY + float64(i)*balSweepRowH, gameWidth - balLeftX*2, balSweepRowH - 2}
		out = append(out, balanceButton{
			rect: rect, label: fmt.Sprintf("Lv%d", lv), selected: s.setup.Level == lv, disabled: s.sweepRunning,
			draw:   func(screen *ebiten.Image, fg color.Color) { s.drawSweepRow(screen, i, rect.y+(rect.h-balFont)/2, fg) },
			action: func() { s.setup.Level = lv },
		})
	}
	return out
}

// sweepPrev は、i番目のレベルの前回の結果。レベルと回数のほかの条件が全部同じ
// ときだけ比べる。無ければnil。
func (s *BalanceScene) sweepPrev(i int) *balanceSim {
	if prev := s.prevSweep.at(s.sweep.Levels[i]); prev != nil && prev.setup.sameFight(s.sweep.Sims[i].setup) {
		return prev
	}
	return nil
}

// sweepCells は表の1行。
func (s *BalanceScene) sweepCells(i int) [len(balSweepCols)]string {
	lv, m := s.sweep.Levels[i], s.sweep.Sims[i]
	out := [len(balSweepCols)]string{fmt.Sprintf("Lv%d", lv)}
	if cells := s.sweepPrev(i).simCells(); cells != nil {
		out[2], out[4], out[6] = cells[0], cells[1], cells[2]
	}
	if cells := m.simCells(); cells != nil {
		out[1], out[3], out[5] = cells[0], cells[1], cells[2]
	}
	return out
}

func (s *BalanceScene) drawSweepRow(screen *ebiten.Image, i int, y float64, fg color.Color) {
	face := s.game.FontFace(balFont)
	if s.sweepRunning { // 押せない間も、出た結果は読めるようにする
		fg = uiColorText
	}
	changes := s.sweep.Sims[i].simChanges(s.sweepPrev(i))
	for c, cell := range s.sweepCells(i) {
		clr := fg
		if c%2 == 1 {
			clr = changeColor(changes[c/2], clr)
		} else if c > 0 { // 前回
			clr = balColorSub
		}
		drawTextAligned(screen, cell, face, balSweepCols[c].x, y, clr, text.AlignEnd, text.AlignStart)
	}
}

func (s *BalanceScene) drawSweep(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	s.drawSimOptions(screen)
	w := s.shownSweep()
	line := simStyle(s.setup) + s.setup.summaryNoLevel()
	if len(s.setup.Enemies) == 0 {
		line = "条件の画面で、戦う相手を選んでください"
	}
	drawText(screen, fitText(line, face, 700), face, balLeftX, 120, uiColorText)
	if s.sweepRunning {
		s.drawProgress(screen, w.Sims.done(), balanceSweepRows*w.Sims[0].setup.SimCount)
	}
	if w == nil {
		for i, l := range wrapByWidth("味方のレベルだけを変えて、自動の戦闘をくり返します。「5ずつ」はLv5〜50、「1ずつ」は今のレベルのまわりの10レベルを調べます。表の行を押すと、そのレベルが条件の画面に入ります。", face, 900) {
			drawText(screen, l, face, balLeftX, balSweepRowY+float64(i)*balLineH, balColorSub)
		}
		return
	}
	var changes [][3]simChange
	hasPrev := false
	for i, m := range w.Sims {
		prev := s.sweepPrev(i)
		hasPrev = hasPrev || prev != nil
		changes = append(changes, m.simChanges(prev))
	}
	s.drawChangeLegend(screen, changes...)
	for i, c := range balSweepCols {
		if i > 0 && i%2 == 0 && !hasPrev { // 前回が無ければ、見出しも出さない
			continue
		}
		drawTextAligned(screen, c.label, face, c.x, balSweepHeadY, balColorSub, text.AlignEnd, text.AlignStart)
	}
}
