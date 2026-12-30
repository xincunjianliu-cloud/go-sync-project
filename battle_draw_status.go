package main

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// statIconOrder is the fixed left-to-right order the per-stat icons are drawn
// in: physical attack, magic attack, physical defense, magic defense.
var statIconOrder = [statKindCount]StatKind{StatAtk, StatMat, StatDef, StatMdf}

// drawPartyStatIcons draws party member i's icons to the right of their name.
func (s *BattleScene) drawPartyStatIcons(screen *ebiten.Image, i int, x, y, alpha float64) {
	s.drawHudIcons(screen, s.statIcons(s.PlayerBuffs[i], s.PlayerDebuffs[i]), x, y+statIconOffsetY, alpha)
}

// statNet is how much each stat is raised (+) or lowered (-) in percent.
// A stat with both a buff and a debuff counts the difference.
func statNet(buffs []Buff, debuffs []Debuff) [statKindCount]int {
	return statNetAfter(buffs, debuffs, 0)
}

// statNetAfter は、戦闘の時間が seconds 秒進んだときの statNet。それまでに切れる
// ものを除いて数える。かばうの Buff は秒数を持たないので、除かない。
func statNetAfter(buffs []Buff, debuffs []Debuff, seconds float64) (net [statKindCount]int) {
	var up, down [statKindCount]int
	for _, b := range buffs {
		if b.Seconds <= 0 || b.Seconds > seconds {
			up[b.Type] = max(up[b.Type], b.Percent)
		}
	}
	for _, d := range debuffs {
		if d.Seconds <= 0 || d.Seconds > seconds {
			down[d.Type] = max(down[d.Type], d.Percent)
		}
	}
	for st := range net {
		net[st] = up[st] - down[st]
	}
	return net
}

// statEnding は、アイコンの出ている上げ下げのうち、もうすぐ(statEndingSeconds 秒
// 以内に)切れるか弱まるもの。もっと強くなるだけのものは入れない。
func statEnding(buffs []Buff, debuffs []Debuff) (ending [statKindCount]bool) {
	now, later := statNet(buffs, debuffs), statNetAfter(buffs, debuffs, statEndingSeconds)
	for st := range ending {
		ending[st] = now[st] > 0 && later[st] < now[st] || now[st] < 0 && later[st] > now[st]
	}
	return ending
}

const (
	// statEndingSeconds は、切れる何秒前からアイコンを点滅させるか。
	statEndingSeconds = 5.0
	// statBlinkPeriod は点滅1回の秒数、statBlinkMinAlpha はいちばん薄いときの濃さ。
	statBlinkPeriod   = 0.8
	statBlinkMinAlpha = 0.15
)

// statBlinkAlpha は、点滅しているアイコンの、時刻 t での濃さ。
func statBlinkAlpha(t float64) float64 {
	wave := (1 + math.Cos(2*math.Pi*t/statBlinkPeriod)) / 2
	return statBlinkMinAlpha + (1-statBlinkMinAlpha)*wave
}

// hudIcon は並べて描くアイコン1つ。ending なら点滅させる。
type hudIcon struct {
	img    *ebiten.Image
	ending bool
}

// statIcons is one icon per changed stat: blue up for a raised stat, red down
// for a lowered one.
func (s *BattleScene) statIcons(buffs []Buff, debuffs []Debuff) []hudIcon {
	var icons []hudIcon
	net, ending := statNet(buffs, debuffs), statEnding(buffs, debuffs)
	for _, stat := range statIconOrder {
		if net[stat] == 0 {
			continue
		}
		img := s.game.StatIconDownImgs[stat]
		if net[stat] > 0 {
			img = s.game.StatIconUpImgs[stat]
		}
		icons = append(icons, hudIcon{img, ending[stat]})
	}
	return icons
}

// drawHudIcons draws icons left-to-right from (x, y). An icon about
// to run out blinks, also while the timeline stands still for a command: that
// is when the player decides whether to use the skill again.
func (s *BattleScene) drawHudIcons(screen *ebiten.Image, icons []hudIcon, x, y, alpha float64) {
	for _, icon := range icons {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x, y)
		a := alpha
		if icon.ending {
			a *= statBlinkAlpha(s.gaugeColorAnimTimer)
		}
		op.ColorScale.ScaleAlpha(float32(a))
		screen.DrawImage(icon.img, op)
		x += statIconW
	}
}

// enemyStatIconGap は、敵の絵の見えている部分の下端とアイコンのあいだ。
const enemyStatIconGap = 2.0

// enemyStatIconPos は、敵のアイコンの列の左上。敵の見えている部分のすぐ下に、
// 左右の真ん中をそろえて置く。
func (s *BattleScene) enemyStatIconPos(slot, count int) (x, y float64) {
	ink := s.enemyInkRect(slot)
	return ink.x + ink.w/2 - float64(count)*statIconW/2, ink.y + ink.h + enemyStatIconGap
}

// drawEnemyStatIcons は、敵にかかっている能力の上げ下げを、味方と同じ
// アイコンで敵の足元の下に出す。
func (s *BattleScene) drawEnemyStatIcons(screen *ebiten.Image, slot int) {
	e := &s.enemies[slot]
	icons := s.statIcons(e.Buffs, e.Debuffs)
	if len(icons) == 0 {
		return
	}
	x, y := s.enemyStatIconPos(slot, len(icons))
	s.drawHudIcons(screen, icons, x+s.shakeX, y+s.shakeY, 1)
}
