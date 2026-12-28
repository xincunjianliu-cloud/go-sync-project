package main

import (
	"fmt"
	"image/color"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの「能力を変える」: 敵と味方の能力を、シートを直さずに仮の数字に変えて
// 戦う。敵は「HPを350にする」、味方は「どのレベルでも攻撃+5」の形。

// enemyTweak は敵1種類の仮の数字。0の所は、シートの数字のまま。
type enemyTweak struct {
	HP       int `json:"hp,omitempty"`
	PhysAtk  int `json:"phys_atk,omitempty"`
	MagicAtk int `json:"magic_atk,omitempty"`
	PhysDef  int `json:"phys_def,omitempty"`
	MagicDef int `json:"magic_def,omitempty"`
	Spd      int `json:"spd,omitempty"`
}

// tweakStats は、変えられる能力。
var tweakStats = []struct {
	label string
	field func(*enemyTweak) *int
	stat  func(*EnemyStats) *int
}{
	{"HP", func(t *enemyTweak) *int { return &t.HP }, func(e *EnemyStats) *int { return &e.HP }},
	{"攻撃", func(t *enemyTweak) *int { return &t.PhysAtk }, func(e *EnemyStats) *int { return &e.PhysAtk }},
	{"魔法", func(t *enemyTweak) *int { return &t.MagicAtk }, func(e *EnemyStats) *int { return &e.MagicAtk }},
	{"防御", func(t *enemyTweak) *int { return &t.PhysDef }, func(e *EnemyStats) *int { return &e.PhysDef }},
	{"魔防", func(t *enemyTweak) *int { return &t.MagicDef }, func(e *EnemyStats) *int { return &e.MagicDef }},
	{"速さ", func(t *enemyTweak) *int { return &t.Spd }, func(e *EnemyStats) *int { return &e.Spd }},
}

// partyTweakStats は、味方の変えられる能力。
var partyTweakStats = []struct {
	label string
	field func(*PlayerStats) *int
}{
	{"HP", func(p *PlayerStats) *int { return &p.HP }},
	{"MP", func(p *PlayerStats) *int { return &p.MP }},
	{"攻撃", func(p *PlayerStats) *int { return &p.PhysAtk }},
	{"魔法", func(p *PlayerStats) *int { return &p.MagicAtk }},
	{"防御", func(p *PlayerStats) *int { return &p.PhysDef }},
	{"魔防", func(p *PlayerStats) *int { return &p.MagicDef }},
	{"速さ", func(p *PlayerStats) *int { return &p.Spd }},
	{"運", func(p *PlayerStats) *int { return &p.Luck }},
}

// partyFrom は、味方の足し引きを決めたときのレベルと、そのレベルのシートの数字。
// 足し引きした分をシートに書き写したのに気づくために使う。
type partyFrom struct {
	Level int         `json:"level"`
	Stats PlayerStats `json:"stats"`
}

// balanceMaxStat は仮の数字の上限(画面の表に入る4桁)。
const balanceMaxStat = 9999

// tweakRow は「能力を変える」の1行。baseは、変えていないときの数字。
type tweakRow struct {
	label            string
	value, base, max int
	add              int                     // 味方だけ。どのレベルにも足す数
	field            func(*enemyTweak) *int  // 敵の行
	partyField       func(*PlayerStats) *int // 味方の行
}

func (r tweakRow) changed() bool { return r.value != r.base || r.add != 0 }

// clamp は、nを入れられる範囲に収める。
func (r tweakRow) clamp(n int) int { return max(min(1, r.base), min(n, r.max)) }

// tweakRows は敵keyの、今の数字と元の数字。
func (b *balanceSetup) tweakRows(key string) []tweakRow {
	base, ok := balanceEnemyStats(key)
	if !ok {
		return nil
	}
	now, _ := b.enemyStats(key)
	var rows []tweakRow
	for _, st := range tweakStats {
		n := *st.stat(&base)
		rows = append(rows, tweakRow{label: st.label, value: *st.stat(&now), base: n, max: max(balanceMaxStat, n), field: st.field})
	}
	return rows
}

// partyTweakRows は味方whoの、今のレベルでの数字と、足し引きする前の数字。
func (b *balanceSetup) partyTweakRows(who int) []tweakRow {
	base, now := b.partyBase(who), b.partyStats(who)
	var rows []tweakRow
	for _, st := range partyTweakStats {
		n := *st.field(&base)
		rows = append(rows, tweakRow{
			label: st.label, value: *st.field(&now), base: n, max: max(balanceMaxStat, n),
			add: *st.field(&b.PartyAdd[who]), partyField: st.field,
		})
	}
	return rows
}

// setPartyTweak は味方whoの1つの数字を、今のレベルでnになるように足し引きする。
func (b *balanceSetup) setPartyTweak(who int, r tweakRow, n int) {
	*r.partyField(&b.PartyAdd[who]) = r.clamp(n) - r.base
	b.PartyFrom[who] = partyFrom{b.Level, PlayerStatsByLevel[b.Level-1][who]}
}

// partyAdd は味方whoの能力に、今のレベルで実際に足す数。元が小さいレベルでは、
// 引きすぎて1より小さくならないように止める。
func (b *balanceSetup) partyAdd(who int) PlayerStats {
	base, add := b.partyBase(who), b.PartyAdd[who]
	for _, st := range partyTweakStats {
		n, d := *st.field(&base), st.field(&add)
		r := tweakRow{base: n, max: max(balanceMaxStat, n)}
		*d = r.clamp(n+*d) - n
	}
	return add
}

// setTweak は敵keyの1つの数字をnにする。元の数字と同じなら、変えていないことにする。
func (b *balanceSetup) setTweak(key string, r tweakRow, n int) {
	if n = r.clamp(n); n == r.base {
		n = 0
	}
	t := b.Tweaks[key]
	*r.field(&t) = n
	b.storeTweak(key, t)
}

func (b *balanceSetup) storeTweak(key string, t enemyTweak) {
	if t == (enemyTweak{}) {
		delete(b.Tweaks, key)
		return
	}
	if b.Tweaks == nil {
		b.Tweaks = map[string]enemyTweak{}
	}
	b.Tweaks[key] = t
}

// dropSameTweaks は、シートの数字と同じになった仮の数字を消す。仮の数字をシートに
// 書き写して読み直した後、次にシートを直したときに古い仮の数字が残らないように。
func (b *balanceSetup) dropSameTweaks() {
	for key, t := range b.Tweaks {
		base, _ := balanceEnemyStats(key)
		for _, st := range tweakStats {
			if f := st.field(&t); *f == *st.stat(&base) {
				*f = 0
			}
		}
		b.storeTweak(key, t)
	}
	// 味方は、足し引きを決めたレベルの行が、ちょうどその分だけ変わっていたら消す。
	for i, from := range b.PartyFrom {
		if from.Level < 1 || from.Level > maxPlayerLevel {
			continue
		}
		sheet := PlayerStatsByLevel[from.Level-1][i]
		for _, st := range partyTweakStats {
			if d := st.field(&b.PartyAdd[i]); *st.field(&sheet) == *st.field(&from.Stats)+*d {
				*d = 0
			}
		}
	}
}

// resetTweaks は、敵も味方も全部シートの数字に戻す。
func (b *balanceSetup) resetTweaks() {
	b.Tweaks, b.PartyAdd, b.PartyFrom = nil, [partySize]PlayerStats{}, [partySize]partyFrom{}
}

func (b *balanceSetup) partyTweaked() bool { return b.PartyAdd != [partySize]PlayerStats{} }

// tweaked は、戦う相手か味方の数字を仮のものに変えているか。
func (b *balanceSetup) tweaked() bool {
	return b.partyTweaked() || slices.ContainsFunc(b.Enemies, func(key string) bool {
		return slices.ContainsFunc(b.tweakRows(key), tweakRow.changed)
	})
}

// enemyStats は、敵の数値を仮の数字に差し替えたもの(戦闘で使う値)。
func (b *balanceSetup) enemyStats(key string) (EnemyStats, bool) {
	e, ok := balanceEnemyStats(key)
	t := b.Tweaks[key]
	for _, st := range tweakStats {
		if n := *st.field(&t); n > 0 {
			*st.stat(&e) = n
		}
	}
	return e, ok
}

// snapshot は、後で画面の条件を変えても変わらない写し。仮の数字は、戦う相手の
// 分だけを残す(関係ない敵の分で、違う条件と見なされないように)。
func (b balanceSetup) snapshot() balanceSetup {
	all := b.Tweaks
	b.Enemies, b.Tweaks = slices.Clone(b.Enemies), nil
	for _, key := range b.Enemies {
		b.storeTweak(key, all[key])
	}
	return b
}

// ---- 画面 ----

const (
	balTweakRowY  = 116.0
	balTweakRowH  = 45.0 // 行の間隔。味方の8行が入る
	balTweakCellH = 41.0
	balTweakX     = 112.0
	balTweakStepW = 88.0
	balTweakSideW = 84.0 // 「敵」「味方」のボタン
	balTweakTabX  = balLeftX + 2*(balTweakSideW+balGridGap) + balGridGap
	balTweakTabW  = (gameWidth - balLeftX - balTweakTabX - balGridGap*3) / 4
	balTweakBackX = 740.0

	balTweakAddFont = 16.0 // 能力の名前の下に出す「+5」
)

var balTweakSteps = []int{-100, -10, -1, 1, 10, 100}

func tweakRowRect(i int, x, w float64) tapRect {
	return tapRect{x, balTweakRowY + float64(i)*balTweakRowH, w, balTweakCellH}
}

// tweakKey は「能力を変える」で見ている敵。戦う相手がいなければ空。
func (s *BalanceScene) tweakKey() string {
	switch enemies := s.setup.Enemies; {
	case slices.Contains(enemies, s.tweakEnemy):
		return s.tweakEnemy
	case len(enemies) > 0:
		return enemies[0]
	}
	return ""
}

// shownTweakRows は、今出している敵か味方の行。
func (s *BalanceScene) shownTweakRows() []tweakRow {
	if s.tweakParty {
		return s.setup.partyTweakRows(s.tweakWho)
	}
	return s.setup.tweakRows(s.tweakKey())
}

func (s *BalanceScene) setShownTweak(r tweakRow, n int) {
	if s.tweakParty {
		s.setup.setPartyTweak(s.tweakWho, r, n)
	} else {
		s.setup.setTweak(s.tweakKey(), r, n)
	}
}

// backLabel は、行の右端の、元に戻すボタンの字。
func (r tweakRow) backLabel() string {
	switch {
	case r.partyField != nil && r.changed(): // 技を上げた分も入るので、シートの数字とは限らない
		return fmt.Sprintf("もとの%dに戻す", r.base)
	case r.partyField != nil:
		return fmt.Sprintf("もとは%d", r.base)
	case r.changed():
		return fmt.Sprintf("シートの%dに戻す", r.base)
	}
	return fmt.Sprintf("シートは%d", r.base)
}

func (s *BalanceScene) tweakButtons() []balanceButton {
	side := func(i int, label string, party bool) balanceButton {
		return balanceButton{
			rect:  tapRect{balLeftX + float64(i)*(balTweakSideW+balGridGap), balRow1Y, balTweakSideW, balRowH},
			label: label, selected: s.tweakParty == party, action: func() { s.tweakParty = party },
		}
	}
	out := []balanceButton{s.toSetupButton(), {
		rect: tapRect{balLeftX, balFightY, 220, balFightH}, label: "全部もとに戻す",
		disabled: len(s.setup.Tweaks) == 0 && !s.setup.partyTweaked(), action: s.setup.resetTweaks,
	}, side(0, "敵", false), side(1, "味方", true)}

	tab := func(i int, label string, selected bool, action func()) {
		out = append(out, balanceButton{
			rect:  tapRect{balTweakTabX + float64(i)*(balTweakTabW+balGridGap), balRow1Y, balTweakTabW, balRowH},
			label: label, selected: selected, action: action,
		})
	}
	if s.tweakParty {
		for i, name := range PlayerNames {
			tab(i, name, s.tweakWho == i, func() { s.tweakWho = i })
		}
	} else {
		for i, key := range uniqueNames(s.setup.Enemies) {
			e, _ := balanceEnemyStats(key)
			tab(i, e.Name, key == s.tweakKey(), func() { s.tweakEnemy = key })
		}
	}
	for i, r := range s.shownTweakRows() {
		for col, step := range balTweakSteps {
			x := balTweakX + float64(col)*balTweakStepW
			if step > 0 {
				x += balTweakStepW // 真ん中に今の数字を出す
			}
			out = append(out, balanceButton{
				rect: tweakRowRect(i, x, balTweakStepW-balGridGap), label: fmt.Sprintf("%+d", step),
				disabled: r.clamp(r.value+step) == r.value,
				action:   func() { s.setShownTweak(r, r.value+step) },
			})
		}
		out = append(out, balanceButton{
			rect: tweakRowRect(i, balTweakBackX, gameWidth-balLeftX-balTweakBackX), label: r.backLabel(),
			disabled: !r.changed(), action: func() { s.setShownTweak(r, r.base) },
		})
	}
	return out
}

// tweakHint は、味方の数字の見方。敵の画面では空。
func (s *BalanceScene) tweakHint() string {
	if !s.tweakParty {
		return ""
	}
	return fmt.Sprintf("Lv%dの数字です。増減はどのレベルにも同じだけかかります", s.setup.Level)
}

func (s *BalanceScene) drawTweak(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	drawText(screen, s.tweakHint(), face, balSPX, 6, balColorSub)
	rows := s.shownTweakRows()
	if len(rows) == 0 {
		drawText(screen, "条件の画面で、戦う相手を選んでください", face, balLeftX, balTweakRowY, balColorSub)
		return
	}
	for i, r := range rows {
		cell := tweakRowRect(i, balTweakX+3*balTweakStepW, balTweakStepW-balGridGap)
		clr := color.Color(uiColorText)
		if r.changed() {
			clr = uiColorSelect
		}
		labelY := cell.y + (balTweakCellH-balFont)/2
		if r.add != 0 {
			labelY = cell.y
			drawText(screen, fmt.Sprintf("%+d", r.add), s.game.FontFace(balTweakAddFont), balLeftX, cell.y+balFont+3, uiColorSelect)
		}
		drawText(screen, r.label, face, balLeftX, labelY, uiColorText)
		drawTextAligned(screen, fmt.Sprint(r.value), s.game.FontFace(balFontBig), cell.x+cell.w/2, cell.y+cell.h/2, clr, text.AlignCenter, text.AlignCenter)
	}
}
