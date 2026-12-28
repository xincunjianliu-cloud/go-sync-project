package main

import (
	"fmt"
	"image/color"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの「細かい条件」: 敵の能力を、シートを直さずに仮の数字に変えて戦う。

// enemyTweak は敵1種類の仮の数字。0の所は、シートの数字のまま。
type enemyTweak struct {
	HP       int `json:"hp,omitempty"`
	PhysAtk  int `json:"phys_atk,omitempty"`
	MagicAtk int `json:"magic_atk,omitempty"`
	PhysDef  int `json:"phys_def,omitempty"`
	MagicDef int `json:"magic_def,omitempty"`
	Spd      int `json:"spd,omitempty"`
	StartHP  int `json:"start_hp,omitempty"` // 戦闘が始まるときのHP。0なら満タン
}

// tweakStats は、変えられる能力。
var tweakStats = []struct {
	label string
	field func(*enemyTweak) *int
	stat  func(*EnemyStats) *int
}{
	{"最大HP", func(t *enemyTweak) *int { return &t.HP }, func(e *EnemyStats) *int { return &e.HP }},
	{"攻撃", func(t *enemyTweak) *int { return &t.PhysAtk }, func(e *EnemyStats) *int { return &e.PhysAtk }},
	{"魔法", func(t *enemyTweak) *int { return &t.MagicAtk }, func(e *EnemyStats) *int { return &e.MagicAtk }},
	{"防御", func(t *enemyTweak) *int { return &t.PhysDef }, func(e *EnemyStats) *int { return &e.PhysDef }},
	{"魔防", func(t *enemyTweak) *int { return &t.MagicDef }, func(e *EnemyStats) *int { return &e.MagicDef }},
	{"速さ", func(t *enemyTweak) *int { return &t.Spd }, func(e *EnemyStats) *int { return &e.Spd }},
}

func startHPField(t *enemyTweak) *int { return &t.StartHP }

// balanceMaxStat は仮の数字の上限(画面の表に入る4桁)。
const balanceMaxStat = 9999

// tweakRow は「細かい条件」の1行。baseは、変えていないときの数字。
type tweakRow struct {
	label            string
	value, base, max int
	field            func(*enemyTweak) *int
}

func (r tweakRow) changed() bool { return r.value != r.base }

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
		rows = append(rows, tweakRow{st.label, *st.stat(&now), n, max(balanceMaxStat, n), st.field})
	}
	return append(rows, tweakRow{"最初のHP", b.startHP(key), now.HP, now.HP, startHPField})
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
}

// tweaked は、戦う相手の数字を仮のものに変えているか。
func (b *balanceSetup) tweaked() bool {
	return slices.ContainsFunc(b.Enemies, func(key string) bool {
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

// startHP は、戦闘が始まるときの敵keyのHP。
func (b *balanceSetup) startHP(key string) int {
	e, _ := b.enemyStats(key)
	if n := b.Tweaks[key].StartHP; n > 0 {
		return min(n, e.HP)
	}
	return e.HP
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
	balTweakRowY  = 118.0
	balTweakRowH  = 50.0
	balTweakX     = 112.0
	balTweakStepW = 88.0
	balTweakTabW  = 180.0
	balTweakBackX = 740.0
)

var balTweakSteps = []int{-100, -10, -1, 1, 10, 100}

func tweakRowRect(i int, x, w float64) tapRect {
	return tapRect{x, balTweakRowY + float64(i)*balTweakRowH, w, balRowH}
}

// tweakKey は「細かい条件」で見ている敵。戦う相手がいなければ空。
func (s *BalanceScene) tweakKey() string {
	switch enemies := s.setup.Enemies; {
	case slices.Contains(enemies, s.tweakEnemy):
		return s.tweakEnemy
	case len(enemies) > 0:
		return enemies[0]
	}
	return ""
}

func (s *BalanceScene) tweakButtons() []balanceButton {
	out := append(s.backButtons(), balanceButton{
		rect: tapRect{gameWidth - balLeftX - 164, balRow1Y, 164, balRowH}, label: "全部もとに戻す",
		disabled: len(s.setup.Tweaks) == 0, action: func() { s.setup.Tweaks = nil },
	})
	current := s.tweakKey()
	for i, key := range uniqueNames(s.setup.Enemies) {
		e, _ := balanceEnemyStats(key)
		out = append(out, balanceButton{
			rect:  tapRect{balLeftX + float64(i)*(balTweakTabW+balGridGap), balRow1Y, balTweakTabW, balRowH},
			label: e.Name, selected: key == current, action: func() { s.tweakEnemy = key },
		})
	}
	for i, r := range s.setup.tweakRows(current) {
		for col, step := range balTweakSteps {
			x := balTweakX + float64(col)*balTweakStepW
			if step > 0 {
				x += balTweakStepW // 真ん中に今の数字を出す
			}
			out = append(out, balanceButton{
				rect: tweakRowRect(i, x, balTweakStepW-balGridGap), label: fmt.Sprintf("%+d", step),
				disabled: r.clamp(r.value+step) == r.value,
				action:   func() { s.setup.setTweak(current, r, r.value+step) },
			})
		}
		back := balanceButton{
			rect: tweakRowRect(i, balTweakBackX, gameWidth-balLeftX-balTweakBackX), label: fmt.Sprintf("シートは%d", r.base),
			disabled: !r.changed(), action: func() { s.setup.setTweak(current, r, r.base) },
		}
		switch isStart := i == len(tweakStats); {
		case isStart && r.changed():
			back.label = "満タンに戻す"
		case isStart:
			back.label = "満タン"
		case r.changed():
			back.label = fmt.Sprintf("シートの%dに戻す", r.base)
		}
		out = append(out, back)
	}
	return out
}

func (s *BalanceScene) drawTweak(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	if len(s.setup.Enemies) == 0 {
		drawText(screen, "条件の画面で、戦う相手を選んでください", face, balLeftX, balTweakRowY, balColorSub)
		return
	}
	for i, r := range s.setup.tweakRows(s.tweakKey()) {
		cell := tweakRowRect(i, balTweakX+3*balTweakStepW, balTweakStepW-balGridGap)
		clr := color.Color(uiColorText)
		if r.changed() {
			clr = uiColorSelect
		}
		drawText(screen, r.label, face, balLeftX, cell.y+(balRowH-balFont)/2, uiColorText)
		drawTextAligned(screen, fmt.Sprint(r.value), s.game.FontFace(balFontBig), cell.x+cell.w/2, cell.y+cell.h/2, clr, text.AlignCenter, text.AlignCenter)
	}
}
