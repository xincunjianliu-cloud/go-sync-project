package main

import (
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの「味方の技」: 味方の技を選んだ敵に1回使ったときのダメージと、
// MP・時間あたりの強さを、技のレベルごとに並べる。計算は戦闘と同じ処理で、
// ゲージ・強化・弱体・会心・ばらつき(±10%)は入れない。

// partySkillCell は、技の1つのレベルの強さ。
type partySkillCell struct {
	Amount  int     // ダメージか、回復する量
	Percent int     // ダメージが敵の最大HPの何%か
	Heal    bool    // Amountは回復
	Text    string  // ダメージも回復も無い技の、主な効果
	MP      int     // 使うMP
	PerSec  float64 // 1秒あたり(次の番までの時間で割る)
}

// partySkillRow は技1つ。1行目はいつも「たたかう」で、Levelsは1つだけ。
type partySkillRow struct {
	Name   string
	Target string
	Unlock int  // 覚えるレベル。もう覚えていれば0
	Both   bool // 1人か全員かを選べる
	Levels []partySkillCell
}

// perSecond は、使った後の復帰位置がreturnPosの行動の、時間あたりの量。
func (s *BattleScene) perSecond(p int, amount, returnPos float64) float64 {
	wait := max(atbMax-returnPos-s.actorReturnBonus(p), 0) / atbBaseSpeed
	return amount / (wait + simActionSeconds)
}

// partySkillRows は、味方whoの「たたかう」と技を、今の条件で敵enemyに使ったとき
// の行。allなら、1人か全員かを選べる技を全員に使う。
func (b *balanceSetup) partySkillRows(enemy string, who int, all bool) []partySkillRow {
	one := *b
	one.Zone, one.Enemies, one.FirstSkill, one.StartHP = nil, []string{enemy}, "", 100
	g := &Game{}
	g.applyBalanceParty(one)
	s := newBalanceBattle(g, one)

	damage := func(c *partySkillCell, atk, power, def, mult, returnPos float64) {
		c.Amount = int(baseDamage(atk, power, def, mult) + 0.5)
		c.Percent = c.Amount * 100 / max(s.enemies[0].MaxHP, 1)
		c.PerSec = s.perSecond(who, float64(c.Amount), returnPos)
	}
	var normal partySkillCell
	damage(&normal, float64(s.effectiveAtk(who)), 100, float64(s.effectiveEnemyDef(0, false)), 1, normalAttackReturnPosition)
	rows := []partySkillRow{{Name: tallyNormalAttack, Target: "敵1人", Levels: []partySkillCell{normal}}}

	for i, sk := range g.CharacterSkills(who) {
		row := partySkillRow{Name: sk.Name}
		if !g.IsSkillUnlocked(who, i) {
			row.Unlock = sk.UnlockLevel
		}
		for _, data := range sk.Levels {
			isAll := data.Target == TargetAll || data.Target == TargetBoth && all
			row.Both = row.Both || data.Target == TargetBoth
			c := partySkillCell{MP: data.MPCost}
			heal := data.HealMultiplierSingle
			if isAll {
				heal = data.HealMultiplierAll
			}
			switch atk, power, def, mult := s.skillDamageInputs(who, data, isAll, 0); {
			case heal > 0:
				c.Heal, c.Amount = true, int(float64(s.effectiveMagicAtk(who))*heal)
				c.PerSec = s.perSecond(who, float64(c.Amount), data.ReturnPosition)
			case power > 0 && !data.targetsAlly():
				damage(&c, atk, power, def, mult, data.ReturnPosition)
			default:
				c.Text = supportText(data)
			}
			row.Levels = append(row.Levels, c)
		}
		row.Target = skillTargetText(sk, all)
		rows = append(rows, row)
	}
	return rows
}

// skillTargetText は技の対象。レベルで変わる技は、Lv1のもの。
func skillTargetText(sk SkillDef, all bool) string {
	data := sk.Levels[0]
	side := "敵"
	if data.targetsAlly() {
		side = "味方"
	}
	switch {
	case data.Target == TargetSelf:
		return "自分"
	case data.Target == TargetAll || data.Target == TargetBoth && all:
		return side + "全員"
	}
	return side + "1人"
}

// supportText は、ダメージも回復も無い技の主な効果を短くしたもの。
func supportText(d SkillLevelData) string {
	switch {
	case d.ReviveHPPercent > 0:
		return fmt.Sprintf("HP%d％で復活", d.ReviveHPPercent)
	case d.CoverCount > 0:
		return fmt.Sprintf("%d回かばう", d.CoverCount)
	case d.GuardCount > 0:
		return fmt.Sprintf("HP%d％で守る", d.GuardHPPercent)
	case d.CounterSeconds > 0:
		return fmt.Sprintf("反撃+%d％", d.CounterBonus)
	case len(d.Effects) > 0:
		name, up := effectStatName(d.Effects[0].Type)
		sign := "-"
		if up {
			sign = "+"
		}
		if to := effectTargetTexts[d.Effects[0].To]; to != "" {
			name = to + "の" + name
		}
		return fmt.Sprintf("%s%s%d％", name, sign, d.Effects[0].Percent)
	case d.Scan:
		return "調べる"
	}
	return "－"
}

// ---- 画面 ----

const (
	balPartyRowH   = 46.0
	balPartyNameW  = 180.0
	balPartyColW   = 248.0
	balPartyFirstX = balLeftX + balPartyNameW
)

// partyRowsKey は、「味方の技」の計算に使うもの。変わったら計算し直す。
type partyRowsKey struct {
	enemy                             string
	who, level, skillLv, enemyHP, def int
	all                               bool
	loadedAt                          time.Time
}

func (s *BalanceScene) partyRows() []partySkillRow {
	b := &s.setup
	key := partyRowsKey{s.skillEnemy, s.partyWho, b.Level, b.SkillLv, b.EnemyHP, b.EnemyDef, s.partyAll, s.loadedAt}
	if s.partyCache == nil || s.partyCacheKey != key {
		s.partyCacheKey, s.partyCache = key, b.partySkillRows(s.skillEnemy, s.partyWho, s.partyAll)
	}
	return s.partyCache
}

func partyRowRect(i int) tapRect {
	return tapRect{balLeftX, balTableRowY + float64(i)*balPartyRowH, gameWidth - balLeftX*2, balPartyRowH - 2}
}

func (s *BalanceScene) partyButtons() []balanceButton {
	out := append(s.skillMenuButtons("敵の技", balViewSkills), s.enemyPickButtons()...)
	const x, w = 426.0, (gameWidth - balLeftX - 426.0 - balGridGap*(partySize-1)) / partySize
	for i, name := range PlayerNames {
		out = append(out, balanceButton{
			rect: tapRect{x + float64(i)*(w+balGridGap), balRow1Y, w, balRowH}, label: name,
			selected: s.partyWho == i, action: func() { s.partyWho = i },
		})
	}
	for i, r := range s.partyRows() {
		if r.Both { // 押すと、1人と全員を切りかえる
			out = append(out, balanceButton{
				rect: partyRowRect(i), label: r.Name,
				draw:   func(screen *ebiten.Image, _ color.Color) { s.drawPartyRow(screen, i, r) },
				action: func() { s.partyAll = !s.partyAll },
			})
		}
	}
	return out
}

// partyNote は技の名前の下に出す、対象と覚えるレベル。
func partyNote(r partySkillRow) string {
	switch {
	case r.Unlock > 0:
		return fmt.Sprintf("%s Lv%dから", r.Target, r.Unlock)
	case r.Both:
		return r.Target + "(押す)"
	}
	return r.Target
}

// lines は1マスの上の行と、下の行の MP・1MPあたり・1秒あたり。
func (c partySkillCell) lines() (top string, bottom [3]string) {
	switch {
	case c.Text != "":
		top = c.Text
	case c.Heal:
		top = fmt.Sprintf("回復 %d", c.Amount)
	default:
		top = fmt.Sprintf("%d (%d％)", c.Amount, c.Percent)
	}
	if c.MP > 0 {
		bottom[0] = fmt.Sprint(c.MP)
	}
	if c.Text == "" {
		if c.MP > 0 {
			bottom[1] = shortNumber(float64(c.Amount) / float64(c.MP))
		}
		bottom[2] = shortNumber(c.PerSec)
	}
	return top, bottom
}

func shortNumber(v float64) string {
	if v < 100 {
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.0f", v)
}

// partySubX は、レベルの列の中の MP・1MPで・1秒で の右端(列の左端から)。
var partySubX = [3]float64{84, 160, balPartyColW - 8}

var partySubLabels = [3]string{"MP", "1MPで", "1秒で"}

func (s *BalanceScene) drawPartyRow(screen *ebiten.Image, i int, r partySkillRow) {
	face := s.game.FontFace(balFont)
	y1 := partyRowRect(i).y + 1
	y2 := y1 + 21
	clr, sub := color.Color(uiColorText), color.Color(balColorSub)
	if r.Unlock > 0 {
		clr, sub = uiColorDisabled, uiColorDisabled
	}
	drawText(screen, r.Name, face, balSkillNameX, y1, clr)
	drawText(screen, partyNote(r), face, balSkillNameX, y2, sub)
	for lv, c := range r.Levels {
		x := balPartyFirstX + float64(lv)*balPartyColW
		top, bottom := c.lines()
		topClr := clr
		if c.Percent >= 100 && r.Unlock == 0 {
			topClr = uiColorSelect
		}
		drawTextAligned(screen, top, face, x+partySubX[2], y1, topClr, text.AlignEnd, text.AlignStart)
		for k, v := range bottom {
			drawTextAligned(screen, v, face, x+partySubX[k], y2, sub, text.AlignEnd, text.AlignStart)
		}
	}
}

func (s *BalanceScene) drawPartySkills(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	s.drawEnemyPick(screen)
	drawText(screen, fmt.Sprintf("味方 Lv%d 技%d", s.setup.Level, s.setup.SkillLv), face, balSkillNameX, balTableHeadY, balColorSub)
	for lv := range maxSkillLevel {
		x := balPartyFirstX + float64(lv)*balPartyColW
		clr := color.Color(balColorSub)
		if s.setup.SkillLv == lv+1 {
			clr = uiColorSelect
		}
		drawText(screen, fmt.Sprintf("Lv%d", lv+1), face, x+12, balTableHeadY, clr)
		for k, l := range partySubLabels {
			drawTextAligned(screen, l, face, x+partySubX[k], balTableHeadY, balColorSub, text.AlignEnd, text.AlignStart)
		}
	}
	for i, r := range s.partyRows() {
		if !r.Both {
			s.drawPartyRow(screen, i, r)
		}
	}
}
