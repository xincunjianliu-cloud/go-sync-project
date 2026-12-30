package main

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの自動の戦闘で、前回との差が、たまたまのずれかどうかを見分ける。
// 同じ数値でも結果は毎回少しずれるので、ずれでは起きにくい差にだけ色を付ける。

const (
	// simSureSigma は、差がふつうのずれの何倍なら「変わった」とするか。3倍を超える
	// 差がたまたま出るのは、およそ400回に1回。
	simSureSigma = 3.0
	// simSureRuns より少ない回数しか戦っていなければ、比べない。
	simSureRuns = 20
)

// simChange は前回からの変わり方。
type simChange int

const (
	simSame simChange = iota
	simUp
	simDown
)

// simChanges は、勝った割合・平均の時間・残りHPの平均(simCellsの先頭と同じ並び)が、
// 前回から変わったか。画面の数字が同じなら、変わっていないことにする。
func (m *balanceSim) simChanges(prev *balanceSim) (out [3]simChange) {
	if m == nil || prev == nil || min(m.decided(), prev.decided()) < simSureRuns {
		return out
	}
	now, before := m.simCells(), prev.simCells()
	n, k := float64(m.done), float64(prev.done)
	a, b := float64(m.wins)/n, float64(prev.wins)/k
	all := float64(m.wins+prev.wins) / (n + k)
	diffs := [3]float64{a - b, m.seconds/n - prev.seconds/k, m.hpSum/float64(m.decided()) - prev.hpSum/float64(prev.decided())}
	errs := [3]float64{
		math.Sqrt(all * (1 - all) * (1/n + 1/k)),
		math.Sqrt(meanError(m.seconds, m.secSq, m.done) + meanError(prev.seconds, prev.secSq, prev.done)),
		math.Sqrt(meanError(m.hpSum, m.hpSq, m.decided()) + meanError(prev.hpSum, prev.hpSq, prev.decided())),
	}
	for i, d := range diffs {
		if now[i] == before[i] || math.Abs(d) <= errs[i]*simSureSigma {
			continue
		}
		out[i] = simUp
		if d < 0 {
			out[i] = simDown
		}
	}
	return out
}

// meanError は、n回の合計sumと2乗の合計sqから出した、平均のずれの2乗。
func meanError(sum, sq float64, n int) float64 {
	mean := sum / float64(n)
	return max(sq/float64(n)-mean*mean, 0) / float64(n-1)
}

// changeColor は、変わった数字の色。変わっていなければclrのまま。
func changeColor(c simChange, clr color.Color) color.Color {
	switch c {
	case simUp:
		return balColorUp
	case simDown:
		return balColorDown
	}
	return clr
}

// drawChangeLegend は、色の付いた数字が画面にあるとき、色の意味を右上に出す。
// 自動の途中は、同じ場所に進み具合が出るので出さない。
func (s *BalanceScene) drawChangeLegend(screen *ebiten.Image, changes ...[3]simChange) {
	if s.sweepRunning {
		return
	}
	for _, c := range changes {
		if c == [3]simChange{} {
			continue
		}
		face := s.game.FontFace(balFont)
		for i, l := range []struct {
			text string
			clr  color.Color
		}{{balLegendUp, balColorUp}, {balLegendDown, balColorDown}} {
			drawTextAligned(screen, l.text, face, gameWidth-balLeftX, balRow1Y+float64(i)*balLegendH, l.clr, text.AlignEnd, text.AlignStart)
		}
		return
	}
}

const (
	balLegendUp   = "上がった"
	balLegendDown = "下がった"
	balLegendH    = 22.0
)
