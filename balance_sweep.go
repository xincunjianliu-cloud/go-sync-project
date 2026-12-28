package main

import (
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの「自動で戦う」: 味方のレベルを変えながら自動の戦闘をくり返し、
// いくつなら勝てるかを1つの表にする。行を押すと、そのレベルの内訳が出る。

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

// matches は、setupと同じ条件(レベルと回数は別)で調べた表か。
func (w *balanceSweep) matches(setup balanceSetup) bool {
	return w != nil && w.Sims.done() > 0 && w.Sims[0].setup.sameFight(setup)
}

// sweepSummary は、レベルのほかの条件と味方の動きを1行にまとめたもの。
func sweepSummary(setup balanceSetup) string {
	style := "たたかうだけ "
	if setup.SimSkills {
		style = "技も使う "
	}
	return style + setup.summaryNoLevel()
}

// running は、自動の戦闘を進めている途中か。
func (s *BalanceScene) running() bool { return s.sweepRunning }

// shownSweeps は、画面に出す今回と前回。今回は、今の条件で戦ったものだけ。前回は、
// 同じ相手と戦った中でいちばん新しいもの。無ければnil。
func (s *BalanceScene) shownSweeps() (now, before *balanceSweep) {
	setup := s.setup.snapshot()
	past := []*balanceSweep{s.sweep, s.prevSweep}
	if s.sweepRunning || s.sweep.matches(setup) {
		now, past = s.sweep, past[1:]
	}
	for _, w := range past {
		if w != nil && w.Sims.done() > 0 && w.Sims[0].setup.sameEnemies(setup) {
			return now, w
		}
	}
	return now, nil
}

func (s *BalanceScene) startSweep() {
	if s.cannotFight() {
		return
	}
	s.setup.save()
	switch now, before := s.shownSweeps(); {
	case now != nil:
		s.prevSweep = now
	case before != nil:
		s.prevSweep = before
	case s.sweep != nil: // 別の相手の結果も、選び直せば見られるように残す
		s.prevSweep = s.sweep
	}
	if s.prevSweep != nil {
		for _, m := range s.prevSweep.Sims {
			m.tally, m.faced = nil, nil // 内訳は今回の分しか出さない
		}
	}
	s.sweep = newBalanceSweep(s.setup)
	s.sweepRunning = true
}

// stopRunning は自動の戦闘を途中で止める。そこまでの結果は残る。
func (s *BalanceScene) stopRunning() {
	if s.sweepRunning {
		s.sweepRunning = false
		s.saveHistory()
	}
}

// ---- 画面 ----

const (
	balSweepLineY = 112.0
	balSweepPrevY = 133.0
	balSweepHeadY = 155.0
	balSweepRowY  = 177.0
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

// sweepRow は表の1行。まだ戦っていなければ、nowやbeforeはnil。
type sweepRow struct {
	level       int
	now, before *balanceSim
}

func (s *BalanceScene) sweepRows() []sweepRow {
	now, before := s.shownSweeps()
	base := now
	if base == nil {
		base = before
	}
	if base == nil {
		return nil
	}
	var rows []sweepRow
	for _, lv := range base.Levels {
		rows = append(rows, sweepRow{lv, now.at(lv), before.at(lv)})
	}
	return rows
}

// simCells は、勝った割合・平均の時間・残りHPの平均。まだ戦っていなければnil。
func (m *balanceSim) simCells() []string {
	if m == nil || m.done == 0 {
		return nil
	}
	n := float64(m.done)
	cells := []string{fmt.Sprintf("%d％", percent(float64(m.wins)/n)), minSec(m.seconds / n), "－"}
	if m.timeouts > 0 { // 途中で打ち切ったので、平均の時間は意味がない
		cells[1] = fmt.Sprintf("時間切れ%d回", m.timeouts)
	}
	if m.decided() > 0 {
		cells[2] = fmt.Sprintf("%d％", percent(m.hpSum/float64(m.decided())))
	}
	return cells
}

func (r sweepRow) cells() [len(balSweepCols)]string {
	out := [len(balSweepCols)]string{fmt.Sprintf("Lv%d", r.level)}
	for i, c := range r.now.simCells() {
		out[1+i*2] = c
	}
	for i, c := range r.before.simCells() {
		out[2+i*2] = c
	}
	return out
}

func (s *BalanceScene) simButtons() []balanceButton {
	start := balanceButton{rect: bottomRect(0, 2), label: "始める", strong: true, disabled: s.cannotFight(), action: s.startSweep}
	if s.sweepRunning {
		start.label, start.disabled, start.action = "止める", false, s.stopRunning
	}
	back := s.toSetupButton()
	back.action = func() {
		s.stopRunning()
		s.open(balViewSetup)()
	}
	out := []balanceButton{start, back,
		{rect: tapRect{120, balRow1Y, 150, balRowH}, label: "たたかうだけ", selected: !s.setup.SimSkills, disabled: s.sweepRunning,
			action: func() { s.setup.SimSkills = false }},
		{rect: tapRect{278, balRow1Y, 150, balRowH}, label: "技も使う", selected: s.setup.SimSkills, disabled: s.sweepRunning,
			action: func() { s.setup.SimSkills = true }},
	}
	for i, n := range balanceSimCounts {
		out = append(out, balanceButton{
			rect: tapRect{530 + float64(i)*98, balRow1Y, 90, balRowH}, label: fmt.Sprintf("%d回", n),
			selected: s.setup.SimCount == n, disabled: s.sweepRunning, action: func() { s.setup.SimCount = n },
		})
	}
	for i, step := range balanceSweepSteps {
		out = append(out, balanceButton{
			rect: tapRect{gameWidth - balLeftX - float64(len(balanceSweepSteps)-i)*98 + balGridGap, 114, 90, 32}, label: fmt.Sprintf("%dずつ", step),
			selected: s.setup.SweepStep == step, disabled: s.sweepRunning, action: func() { s.setup.SweepStep = step },
		})
	}
	for i, r := range s.sweepRows() {
		rect := tapRect{balLeftX, balSweepRowY + float64(i)*balSweepRowH, gameWidth - balLeftX*2, balSweepRowH - 2}
		out = append(out, balanceButton{
			rect: rect, label: fmt.Sprintf("Lv%d", r.level), disabled: r.now == nil,
			draw:   func(screen *ebiten.Image, _ color.Color) { s.drawSweepRow(screen, r, rect.y+(rect.h-balFont)/2) },
			action: func() { s.openDetailOf(r.now) },
		})
	}
	return out
}

func (s *BalanceScene) drawSweepRow(screen *ebiten.Image, r sweepRow, y float64) {
	changes := r.now.simChanges(r.before)
	for c, cell := range r.cells() {
		clr := color.Color(uiColorText)
		if c%2 == 1 {
			clr = changeColor(changes[c/2], clr)
		} else if c > 0 { // 前回
			clr = balColorSub
		}
		drawTextAligned(screen, cell, s.game.FontFace(balFont), balSweepCols[c].x, y, clr, text.AlignEnd, text.AlignStart)
	}
}

const balSweepIntro = "味方のレベルを変えながら戦って、いくつなら勝てるかを表にします。「5ずつ」はLv5〜50、「1ずつ」は条件の画面で選んだレベルのまわりの10レベルです。"

func (s *BalanceScene) drawSim(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	const rowTextY = (balRowH - balFont) / 2
	drawText(screen, "味方の動き", face, balLeftX, balRow1Y+rowTextY, uiColorText)
	drawText(screen, "回数", face, 470, balRow1Y+rowTextY, uiColorText)
	if len(s.setup.Enemies) == 0 {
		drawText(screen, "条件の画面で、戦う相手を選んでください", face, balLeftX, balSweepLineY, uiColorText)
		return
	}
	line := func(str string, y float64, clr color.Color) {
		drawText(screen, fitText(str, face, 720), face, balLeftX, y, clr)
	}
	summary := sweepSummary(s.setup)
	line(summary, balSweepLineY, uiColorText)
	if s.sweepRunning {
		drawTextAligned(screen, fmt.Sprintf("%d/%d", s.sweep.Sims.done(), balanceSweepRows*s.sweep.Sims[0].setup.SimCount), face,
			gameWidth-balLeftX, balRow1Y+rowTextY, uiColorSelect, text.AlignEnd, text.AlignStart)
	}

	rows := s.sweepRows()
	if rows == nil {
		for i, l := range wrapByWidth(balSweepIntro, face, 900) {
			drawText(screen, l, face, balLeftX, balSweepRowY+float64(i)*balLineH, balColorSub)
		}
		return
	}
	now, before := s.shownSweeps()
	if before != nil && sweepSummary(before.Sims[0].setup) != summary {
		line("前回 "+sweepSummary(before.Sims[0].setup), balSweepPrevY, balColorSub)
	} else if now != nil {
		line("行を押すと、そのレベルの内訳が出ます", balSweepPrevY, balColorSub)
	}
	var changes [][3]simChange
	hasPrev := false
	for _, r := range rows {
		hasPrev = hasPrev || r.before != nil
		changes = append(changes, r.now.simChanges(r.before))
	}
	s.drawChangeLegend(screen, changes...)
	for i, c := range balSweepCols {
		if i > 0 && i%2 == 0 && !hasPrev { // 前回が無ければ、見出しも出さない
			continue
		}
		drawTextAligned(screen, c.label, face, c.x, balSweepHeadY, balColorSub, text.AlignEnd, text.AlignStart)
	}
}
