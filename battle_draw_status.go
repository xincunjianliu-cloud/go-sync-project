package main

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"my-rpg/internal/statsheet"
)

// statIconOrder is the fixed left-to-right order the per-stat icons are drawn
// in: physical attack, magic attack, physical defense, magic defense.
var statIconOrder = [statKindCount]StatKind{StatAtk, StatMat, StatDef, StatMdf}

// drawPartyStatIcons draws party member i's icons to the right of their name.
func (s *BattleScene) drawPartyStatIcons(screen *ebiten.Image, i int, x, y, alpha float64) {
	s.drawStatIcons(screen, partyStatNet(s.PlayerBuffs[i], s.PlayerDebuffs[i]), x, y+statIconOffsetY, alpha)
}

// partyStatNet is how much each stat is raised (+) or lowered (-) in percent.
// A stat with both a buff and a debuff counts the difference.
func partyStatNet(buffs []Buff, debuffs []Debuff) (net [statKindCount]int) {
	for st := range statKindCount {
		net[st] = BuffPercent(buffs, st) - DebuffPercent(debuffs, st)
	}
	return net
}

// statNet is partyStatNet for an enemy. While a skill holds its defenses at 1
// (柔らかくなる), both count as lowered whatever the buffs say.
func (e *EnemyUnit) statNet() [statKindCount]int {
	net := partyStatNet(e.Buffs, e.Debuffs)
	if e.WeakTimer > 0 && e.WeakDefToOne {
		net[StatDef], net[StatMdf] = -100, -100
	}
	return net
}

// drawStatIcons draws one icon per changed stat, packed left-to-right from
// (x, y): blue up for a raised stat, red down for a lowered one.
func (s *BattleScene) drawStatIcons(screen *ebiten.Image, net [statKindCount]int, x, y, alpha float64) {
	for _, stat := range statIconOrder {
		if net[stat] == 0 {
			continue
		}
		img := s.game.StatIconDownImgs[stat]
		if net[stat] > 0 {
			img = s.game.StatIconUpImgs[stat]
		}
		scale := statIconH / float64(img.Bounds().Dy())
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(scale, scale)
		op.GeoM.Translate(x, y)
		op.ColorScale.ScaleAlpha(float32(alpha))
		screen.DrawImage(img, op)
		x += float64(img.Bounds().Dx())*scale + statIconGapX
	}
}

// statIconW は、アイコン1つを描く幅(絵は24×25px)。
const statIconW = 24.0*statIconH/25.0 + statIconGapX

// enemyStatIconGap は、敵の絵の見えている部分とアイコンのあいだ。
const enemyStatIconGap = 4.0

// enemyStatIconPos は、敵のアイコンの列の左上。敵は左右交互に並ぶので、となりの
// 敵にかからない外側(右の列は右、左の列は左)に、見えている部分の上端に
// そろえて置く。頭の上は、みやぶるのHPと弱点が使う。背の低い敵では、横の
// 真ん中に出る選ぶ手(drawTargetSelectUI)にかからない高さまで上げる。
func (s *BattleScene) enemyStatIconPos(slot, count int) (x, y float64) {
	ex, ey, _, _ := s.enemyDrawRect(slot)
	ink := enemyInkBounds(s.enemies[slot].Image)
	handTop := float64(ink.Min.Y+ink.Max.Y)/2 - battleTargetCursorHeight/2
	y = ey + min(float64(ink.Min.Y), handTop-statIconH)
	if slot%2 == 1 {
		return ex + float64(ink.Min.X) - enemyStatIconGap - float64(count)*statIconW, y
	}
	return ex + float64(ink.Max.X) + enemyStatIconGap, y
}

// drawEnemyStatIcons は、敵にかかっている能力の上げ下げを、味方と同じ
// アイコンで敵の横に出す。
func (s *BattleScene) drawEnemyStatIcons(screen *ebiten.Image, slot int) {
	net := s.enemies[slot].statNet()
	count := 0
	for _, v := range net {
		if v != 0 {
			count++
		}
	}
	if count == 0 {
		return
	}
	x, y := s.enemyStatIconPos(slot, count)
	s.drawStatIcons(screen, net, x+s.shakeX, y+s.shakeY, 1)
}

// partyStatusLabel は、味方の横に出す状態1つ。
type partyStatusLabel struct {
	text string
	bad  bool // 敵にかけられた困る状態
}

// partyStatusLabels は、味方iにかかっている、アイコンの無い状態。残りの秒数か
// 回数を付ける。
func (s *BattleScene) partyStatusLabels(i int) []partyStatusLabel {
	if s.game.PlayerHP[i] <= 0 {
		return nil
	}
	var out []partyStatusLabel
	if t := s.sealTimer[i]; t > 0 {
		label := "金縛り"
		if t <= statsheet.UntilBattleEnd/2 { // 戦闘が終わるまで続くものは、残りを出さない
			label = fmt.Sprintf("金縛り %d秒", int(math.Ceil(t)))
		}
		out = append(out, partyStatusLabel{label, true})
	}
	if t := s.counterTimer[i]; t > 0 {
		out = append(out, partyStatusLabel{fmt.Sprintf("カウンター %d秒", int(math.Ceil(t))), false})
	}
	if n := s.coverCount[i]; n > 0 {
		out = append(out, partyStatusLabel{fmt.Sprintf("かばう %d回", n), false})
	}
	if n := s.guardCount[i]; n > 0 {
		out = append(out, partyStatusLabel{fmt.Sprintf("守りの祈り %d回", n), false})
	}
	return out
}

const (
	partyStatusFontSize = 15.0
	partyStatusLineH    = 17.0
	// partyStatusGapX は、味方の枠の左端と状態の文字の右端のあいだ。味方を選ぶ
	// 手(drawAllyTargetCursor)が入る幅を空ける。
	partyStatusGapX = 15.0
)

// partyStatusColorBad は、困る状態(金縛り)の文字の色。
var partyStatusColorBad = color.RGBA{255, 140, 140, 255}

// drawPartyStatusLabels は、味方の左横に状態を右ぞろえで縦に並べる。枠の
// 真ん中の高さにそろえる。
func (s *BattleScene) drawPartyStatusLabels(screen *ebiten.Image) {
	face := s.game.FontFace(partyStatusFontSize)
	for i := range partySize {
		labels := s.partyStatusLabels(i)
		x := s.partyScreenX[i] - partyStatusGapX + s.shakeX
		y := s.partyScreenY[i] + spriteFrameH/2 - float64(len(labels))*partyStatusLineH/2 + s.shakeY
		for _, l := range labels {
			clr := uiColorText
			if l.bad {
				clr = partyStatusColorBad
			}
			glyphs := text.AppendGlyphs(nil, l.text, face, &text.LayoutOptions{PrimaryAlign: text.AlignEnd})
			drawOutlinedGlyphs(screen, glyphs, x, y, 1, clr, color.Black)
			y += partyStatusLineH
		}
	}
}
