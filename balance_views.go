package main

import (
	"fmt"
	"image/color"
	"slices"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの、条件と結果のほかの画面: 細かい条件・敵の技・自動でくり返す・
// 技ごとの内訳・変わった数値。

const (
	balTableHeadY = 116.0
	balTableRowY  = 144.0

	balSkillRows = 9
	balSkillRowH = 36.0

	balDetailRows = 11
	balDetailRowH = 29.0

	balTweakRowH  = 50.0
	balTweakTextY = 330.0

	balSimTextY = 172.0
	balSimRowH  = 26.0

	// balSimBudget は、自動のくり返しを1フレームに進める時間。1/60秒より短くして、
	// 途中でも画面とボタンが動くようにする。
	balSimBudget = 10 * time.Millisecond
)

// backButtons は「細かい条件」の下のボタン。
func (s *BalanceScene) backButtons() []balanceButton {
	return []balanceButton{
		{rect: bottomRect(0, 3), label: "戦う", strong: true, disabled: s.cannotFight(), action: s.fight},
		{rect: bottomRect(1, 3), label: "自動で戦う", action: s.open(balViewSim)},
		{rect: bottomRect(2, 3), label: "条件の画面へ", action: s.open(balViewSetup)},
	}
}

// ---- 細かい条件 ----

type balTweak struct {
	label    string
	value    *int
	unit     string
	steps    []int
	min, max int
}

func (s *BalanceScene) tweaks() []balTweak {
	b := &s.setup
	percent := []int{-50, -10, 10, 50}
	return []balTweak{
		{"敵の最大HP", &b.EnemyHP, "％", percent, balanceMinPercent, balanceMaxPercent},
		{"敵の攻撃と魔法", &b.EnemyAtk, "％", percent, balanceMinPercent, balanceMaxPercent},
		{"敵の防御と魔防", &b.EnemyDef, "％", percent, balanceMinPercent, balanceMaxPercent},
		{"敵の最初のHP", &b.StartHP, "％", percent, balanceMinPercent, 100},
		{"続けて戦う数", &b.Rounds, "戦", []int{-1, 1}, 1, balanceMaxRounds},
	}
}

func tweakRowY(i int) float64 { return balRow1Y + float64(i)*balTweakRowH }

const (
	balTweakX     = balLeftX + 150
	balTweakStepW = 72.0
	balTweakNoteX = balTweakX + balTweakStepW*5 + 12
)

func (s *BalanceScene) tweakButtons() []balanceButton {
	out := s.backButtons()
	for i, t := range s.tweaks() {
		for j, step := range t.steps {
			// 真ん中に今の値を出すので、足すほうは1つ右へずらす。
			col := 2 + j - len(t.steps)/2
			if step > 0 {
				col++
			}
			next := max(t.min, min(*t.value+step, t.max))
			out = append(out, balanceButton{
				rect:  tapRect{balTweakX + float64(col)*balTweakStepW, tweakRowY(i), balTweakStepW - balGridGap, balRowH},
				label: fmt.Sprintf("%+d", step), disabled: next == *t.value,
				action: func() { *t.value = next },
			})
		}
	}
	return append(out, balanceButton{
		rect: tapRect{gameWidth - balLeftX - 164, tweakRowY(0), 164, balRowH}, label: "全部もとに戻す",
		disabled: !s.setup.tweaked() && s.setup.Rounds == 1,
		action: func() {
			b := &s.setup
			b.EnemyHP, b.EnemyAtk, b.EnemyDef, b.StartHP, b.Rounds = 100, 100, 100, 100, 1
		},
	})
}

func (s *BalanceScene) drawTweak(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	const rowTextY = (balRowH - balFont) / 2
	for i, t := range s.tweaks() {
		y := tweakRowY(i)
		drawText(screen, t.label, face, balLeftX, y+rowTextY, uiColorText)
		clr := color.Color(uiColorText)
		if *t.value != 100 && t.unit == "％" || *t.value > 1 && t.unit == "戦" {
			clr = uiColorSelect
		}
		drawTextAligned(screen, fmt.Sprint(*t.value)+t.unit, face, balTweakX+balTweakStepW*2.5-balGridGap/2, y+balRowH/2, clr, text.AlignCenter, text.AlignCenter)
	}
	drawText(screen, "HP・MP・持ち物は回復しないで続けます", face, balTweakNoteX, tweakRowY(4)+rowTextY, balColorSub)

	if len(s.setup.Enemies) == 0 {
		return
	}
	drawText(screen, "変えた後の数値(シートには自分で書き写します)", face, balLeftX, balTweakTextY-2, balColorSub)
	labels := []string{"HP", "攻撃", "魔法", "防御", "魔防"}
	for i, l := range labels {
		drawTextAligned(screen, l, face, tweakColX(i), balTweakTextY-2, balColorSub, text.AlignEnd, text.AlignStart)
	}
	for row, name := range uniqueNames(s.setup.Enemies) {
		y := balTweakTextY + float64(row+1)*balLineH
		before, _ := balanceEnemyStats(name)
		after, _ := s.setup.enemyStats(name)
		drawText(screen, after.Name, face, balLeftX, y, uiColorText)
		for i, v := range [][2]int{{before.HP, after.HP}, {before.PhysAtk, after.PhysAtk}, {before.MagicAtk, after.MagicAtk},
			{before.PhysDef, after.PhysDef}, {before.MagicDef, after.MagicDef}} {
			label, clr := fmt.Sprint(v[1]), color.Color(uiColorText)
			if v[0] != v[1] {
				label, clr = fmt.Sprintf("%d→%d", v[0], v[1]), uiColorSelect
			}
			drawTextAligned(screen, label, face, tweakColX(i), y, clr, text.AlignEnd, text.AlignStart)
		}
	}
}

// tweakColX は「変えた後の数値」の列iの右端。
func tweakColX(i int) float64 { return gameWidth - balLeftX - float64(4-i)*110 }

func uniqueNames(names []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// ---- 敵の技 ----

// skillMenuButtons は「敵の技」と「味方の技」の下のボタン。otherは、もう片方の画面。
func (s *BalanceScene) skillMenuButtons(label string, other balView) []balanceButton {
	return []balanceButton{
		{rect: bottomRect(0, 4), label: "戦う", strong: true, disabled: s.cannotFight(), action: s.fight},
		{rect: bottomRect(1, 4), label: "自動で戦う", action: s.open(balViewSim)},
		{rect: bottomRect(2, 4), label: label, action: s.open(other)},
		{rect: bottomRect(3, 4), label: "条件の画面へ", action: s.open(balViewSetup)},
	}
}

// enemyPickButtons は、技を見る敵を前後に動かすボタン。
func (s *BalanceScene) enemyPickButtons() []balanceButton {
	if _, ok := balanceEnemyStats(s.skillEnemy); !ok {
		s.showSkillsOf(s.allEnemyKeys()[0])
	}
	return []balanceButton{
		{rect: tapRect{balLeftX, balRow1Y, 64, balRowH}, label: "前", action: func() { s.moveSkillEnemy(-1) }},
		{rect: tapRect{balLeftX + 330, balRow1Y, 64, balRowH}, label: "次", action: func() { s.moveSkillEnemy(1) }},
	}
}

func (s *BalanceScene) drawEnemyPick(screen *ebiten.Image) {
	e, _ := balanceEnemyStats(s.skillEnemy)
	drawTextAligned(screen, e.Name, s.game.FontFace(balFont), balLeftX+197, balRow1Y+balRowH/2, uiColorSelect, text.AlignCenter, text.AlignCenter)
}

// allEnemyKeys はボスとザコを、シートの順に並べたもの。
func (s *BalanceScene) allEnemyKeys() []string {
	return slices.Concat(s.pages()...)
}

// openSkills は「敵の技」を、戦う相手の先頭の敵で開く。
func (s *BalanceScene) openSkills() {
	if len(s.setup.Enemies) > 0 && !slices.Contains(s.setup.Enemies, s.skillEnemy) {
		s.showSkillsOf(s.setup.Enemies[0])
	}
	s.open(balViewSkills)()
}

func (s *BalanceScene) showSkillsOf(key string) { s.skillEnemy, s.skillPage = key, 0 }

// moveSkillEnemy は「敵の技」で見る敵をstepだけ動かす。
func (s *BalanceScene) moveSkillEnemy(step int) {
	keys := s.allEnemyKeys()
	i := max(slices.Index(keys, s.skillEnemy), 0)
	s.showSkillsOf(keys[(i+step+len(keys))%len(keys)])
}

// skillTableColX は味方iの列の右端。
func skillTableColX(i int) float64 { return 596 + float64(i)*112 }

const (
	balSkillNameX   = balLeftX + 10
	balSkillWhenX   = 232.0
	balSkillTargetX = 416.0
)

func (s *BalanceScene) skillButtons() []balanceButton {
	out := append(s.skillMenuButtons("味方の技", balViewParty), s.enemyPickButtons()...)
	stats, _ := s.setup.enemyStats(s.skillEnemy)
	rows := s.setup.enemySkillRows(stats)
	pages := (len(rows) + balSkillRows - 1) / balSkillRows
	s.skillPage = max(0, min(s.skillPage, pages-1))
	if pages > 1 {
		next := (s.skillPage + 1) % pages
		out = append(out, balanceButton{
			rect: tapRect{gameWidth - balLeftX - 200, balRow1Y, 200, balRowH}, label: fmt.Sprintf("次のページ (%d/%d)", s.skillPage+1, pages),
			action: func() { s.skillPage = next },
		})
	}
	first := s.skillPage * balSkillRows
	for i, r := range rows[first:min(first+balSkillRows, len(rows))] {
		rect := tapRect{balLeftX, balTableRowY + float64(i)*balSkillRowH, gameWidth - balLeftX*2, balSkillRowH - 3}
		isNormal := first+i == 0
		out = append(out, balanceButton{
			rect: rect, label: r.Name, selected: !isNormal && r.Name == s.setup.FirstSkill,
			draw:   func(screen *ebiten.Image, fg color.Color) { s.drawSkillRow(screen, r, rect.y+(rect.h-balFont)/2, fg) },
			action: func() { s.pickFirstSkill(r.Name, isNormal) },
		})
	}
	return out
}

// pickFirstSkill は、押した技を「敵が最初に使う技」にする。もう一度押すとやめる。
func (s *BalanceScene) pickFirstSkill(name string, isNormal bool) {
	s.notice = ""
	switch {
	case isNormal || name == s.setup.FirstSkill:
		s.setup.FirstSkill = ""
	case !slices.Contains(s.setup.Enemies, s.skillEnemy):
		s.notice = "最初に使う技は、戦う相手に選んだ敵だけ決められます"
	default:
		s.setup.FirstSkill = name
	}
}

func (s *BalanceScene) drawSkillRow(screen *ebiten.Image, r enemySkillRow, y float64, fg color.Color) {
	face := s.game.FontFace(balFont)
	drawText(screen, r.Name, face, balSkillNameX, y, fg)
	drawText(screen, r.When, face, balSkillWhenX, y, balColorSub)
	target := "1人"
	if r.All {
		target = "全員"
	}
	if !r.Harmless || r.ToOne {
		drawText(screen, target, face, balSkillTargetX, y, balColorSub)
	}
	for i := range partySize {
		label, clr := "－", color.Color(balColorSub)
		switch {
		case r.ToOne:
			label, clr = "HP1に", uiColorDanger
		case !r.Harmless:
			p := r.percentOfMax(i, s.setup.partyStats(i))
			label, clr = fmt.Sprintf("%d (%d％)", r.Damage[i], p), uiColorText
			if p >= 100 {
				clr = uiColorDanger
			}
		}
		drawTextAligned(screen, label, face, skillTableColX(i), y, clr, text.AlignEnd, text.AlignStart)
	}
}

func (s *BalanceScene) drawSkills(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	s.drawEnemyPick(screen)
	drawText(screen, fmt.Sprintf("味方 Lv%d 技%d", s.setup.Level, s.setup.SkillLv), face, balLeftX+410, balRow1Y+2, balColorSub)
	drawText(screen, "押すと最初に使う技になります", face, balLeftX+410, balRow1Y+24, balColorSub)
	drawText(screen, "1回のダメージ", face, balSkillNameX, balTableHeadY, balColorSub)
	drawText(screen, "使うとき", face, balSkillWhenX, balTableHeadY, balColorSub)
	for i := range partySize {
		drawTextAligned(screen, PlayerNames[i], face, skillTableColX(i), balTableHeadY, balColorSub, text.AlignEnd, text.AlignStart)
	}
}

// ---- 自動でくり返す ----

func (s *BalanceScene) startSim() {
	if s.cannotFight() {
		return
	}
	s.setup.save()
	if s.sim != nil && s.sim.done > 0 {
		s.prevSim = s.sim
	}
	s.sim = newBalanceSim(s.setup)
	s.simRunning = true
}

func (s *BalanceScene) simButtons() []balanceButton {
	start := balanceButton{rect: bottomRect(0, 5), label: "始める", strong: true, disabled: s.cannotFight(), action: s.startSim}
	if s.simRunning {
		start.label, start.disabled, start.action = "止める", false, s.stopRunning
	}
	return append(s.simOptionButtons(balanceSimCounts, &s.setup.SimCount),
		start,
		balanceButton{rect: bottomRect(1, 5), label: "レベルごとの表", disabled: s.simRunning, action: s.open(balViewSweep)},
		balanceButton{rect: bottomRect(2, 5), label: "全部の敵の表", disabled: s.simRunning, action: s.open(balViewRoster)},
		balanceButton{rect: bottomRect(3, 5), label: "技ごとの内訳", disabled: s.sim == nil || s.sim.done == 0 || s.simRunning, action: s.openDetail},
		balanceButton{rect: bottomRect(4, 5), label: "条件を変える", action: func() {
			s.stopRunning()
			s.open(balViewSetup)()
		}})
}

// simOptionButtons は、自動の戦闘の味方の動きと回数。表の画面と共通で、
// 回数はcountsから選んでcountに入れる。
func (s *BalanceScene) simOptionButtons(counts []int, count *int) []balanceButton {
	out := []balanceButton{
		{rect: tapRect{120, balRow1Y, 150, balRowH}, label: "たたかうだけ", selected: !s.setup.SimSkills, disabled: s.running(),
			action: func() { s.setup.SimSkills = false }},
		{rect: tapRect{278, balRow1Y, 150, balRowH}, label: "技も使う", selected: s.setup.SimSkills, disabled: s.running(),
			action: func() { s.setup.SimSkills = true }},
	}
	for i, n := range counts {
		out = append(out, balanceButton{
			rect: tapRect{530 + float64(i)*98, balRow1Y, 90, balRowH}, label: fmt.Sprintf("%d回", n),
			selected: *count == n, disabled: s.running(), action: func() { *count = n },
		})
	}
	return out
}

// simCells は自動のくり返しの結果を、画面の左の表の行にする。
func (m *balanceSim) simCells() []string {
	if m == nil || m.done == 0 {
		return nil
	}
	n := float64(m.done)
	cells := []string{fmt.Sprintf("%d％", percent(float64(m.wins)/n)), minSec(m.seconds / n)}
	if m.decided() == 0 {
		return append(cells, "－", "－", "－", fmt.Sprintf("%d回", m.timeouts))
	}
	return append(cells,
		fmt.Sprintf("%d％", percent(m.hpSum/float64(m.decided()))),
		fmt.Sprintf("%d％", percent(m.hpMin)), fmt.Sprintf("%d％", percent(m.hpMax)), fmt.Sprintf("%d回", m.timeouts))
}

// balSimNote は、結果の下に出す説明。
const balSimNote = "負けた戦いの残りHPは0％です。「技も使う」は、強化や守りの技も得なときだけ使います(たいき・アイテムは使いません)。今回の数字に色が付くのは、たまたまではなさそうな差です。"

var balSimLabels = []string{"勝った割合", "平均の時間", "残りHPの平均", "いちばん少ない", "いちばん多い", "20分で終わらず"}

func (s *BalanceScene) drawSimOptions(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	const rowTextY = (balRowH - balFont) / 2
	drawText(screen, "味方の動き", face, balLeftX, balRow1Y+rowTextY, uiColorText)
	drawText(screen, "回数", face, 470, balRow1Y+rowTextY, uiColorText)
}

// drawProgress は、何回まで進んだか。
func (s *BalanceScene) drawProgress(screen *ebiten.Image, done, total int) {
	drawTextAligned(screen, fmt.Sprintf("%d/%d", done, total), s.game.FontFace(balFont),
		gameWidth-balLeftX, balRow1Y+(balRowH-balFont)/2, uiColorSelect, text.AlignEnd, text.AlignStart)
}

func (s *BalanceScene) drawSim(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	s.drawSimOptions(screen)

	line := s.setup.summary()
	if len(s.setup.Enemies) == 0 {
		line = "条件の画面で、戦う相手を選んでください"
	}
	m := s.sim
	if m != nil {
		line = "今回 " + m.summary()
	}
	drawText(screen, fitText(line, face, gameWidth-balLeftX*2), face, balLeftX, 116, uiColorText)
	if s.prevSim != nil {
		drawText(screen, fitText("前回 "+s.prevSim.summary(), face, gameWidth-balLeftX*2), face, balLeftX, 116+balSimRowH, balColorSub)
	}

	right := func(str string, x, y float64, clr color.Color) {
		drawTextAligned(screen, str, face, x, y, clr, text.AlignEnd, text.AlignStart)
	}
	y := balSimTextY + balSimRowH*float64(len(balSimLabels)+1) + 8
	for i, l := range wrapByWidth(balSimNote, face, 460) {
		drawText(screen, l, face, balLeftX, y+float64(i)*24, balColorSub)
	}
	if m == nil {
		return
	}
	if s.simRunning {
		s.drawProgress(screen, m.done, m.setup.SimCount)
	}
	if m.done == 0 {
		return
	}
	right(fmt.Sprintf("今回(%d回)", m.done), 320, balSimTextY, balColorSub)
	now, before := m.simCells(), s.prevSim.simCells()
	if before != nil {
		right(fmt.Sprintf("前回(%d回)", s.prevSim.done), 470, balSimTextY, balColorSub)
	}
	changes := m.simChanges(s.prevSim)
	s.drawChangeLegend(screen, changes)
	for i, l := range balSimLabels {
		y := balSimTextY + float64(i+1)*balSimRowH
		drawText(screen, l, face, balLeftX, y, uiColorText)
		clr := color.Color(uiColorText)
		if i < len(changes) {
			clr = changeColor(changes[i], clr)
		}
		right(now[i], 320, y, clr)
		if before != nil {
			right(before[i], 470, y, balColorSub)
		}
	}

	const colX, col1, col2 = 520.0, 790.0, 930.0
	y = balSimTextY
	drawText(screen, "味方", face, colX, y, balColorSub)
	right("残りHP", col1, y, balColorSub)
	right("倒れた", col2, y, balColorSub)
	n := float64(max(m.decided(), 1))
	for i := range partySize {
		y += balSimRowH
		drawText(screen, PlayerNames[i], face, colX, y, uiColorText)
		right(fmt.Sprintf("%d％", percent(m.charHP[i]/n)), col1, y, uiColorText)
		right(fmt.Sprintf("%d％", percent(float64(m.charDown[i])/n)), col2, y, uiColorText)
	}
	if m.setup.Rounds <= 1 {
		return
	}
	y += balSimRowH + 8
	drawText(screen, "連戦", face, colX, y, balColorSub)
	right("勝って残ったHP", col1, y, balColorSub)
	right("ここまで勝つ", col2, y, balColorSub)
	for i := range m.setup.Rounds {
		y += balSimRowH
		drawText(screen, fmt.Sprintf("%d戦目", i+1), face, colX, y, uiColorText)
		if m.roundWins[i] > 0 {
			right(fmt.Sprintf("%d％", percent(m.roundHP[i]/float64(m.roundWins[i]))), col1, y, uiColorText)
		}
		right(fmt.Sprintf("%d％", percent(float64(m.roundWins[i])/float64(m.done))), col2, y, uiColorText)
	}
}

// summary は条件と味方の動きを1行にまとめたもの。
func (m *balanceSim) summary() string {
	return simStyle(m.setup) + m.setup.summary()
}

func simStyle(setup balanceSetup) string {
	if setup.SimSkills {
		return "技も使う "
	}
	return "たたかうだけ "
}

// ---- 変わった数値 ----

// balChangesRect は、読み込みの説明の右に出す「全部見る」。
var balChangesRect = tapRect{668, 30, 104, 32}

const balChangeRows = 14

// showsChangesButton は「全部見る」を出すか。
func (s *BalanceScene) showsChangesButton() bool {
	return len(s.changes) > 0 && !s.loading && s.notice == "" && len(s.problems) == 0 && s.view != balViewChanges
}

// changesLine は変わった数値を1行にしたもの。
func changesLine(changes []string) string {
	if len(changes) == 1 {
		return changes[0]
	}
	return fmt.Sprintf("%d件 %s など", len(changes), changes[0])
}

func (s *BalanceScene) openChanges() {
	s.changesFrom, s.changesPage = s.view, 0
	s.open(balViewChanges)()
}

// changesLines は、折り返した行と、ページの数。
func (s *BalanceScene) changesLines() ([]string, int) {
	var lines []string
	for _, c := range s.changes {
		lines = append(lines, wrapByWidth("・"+c, s.game.FontFace(balFont), gameWidth-balLeftX*2)...)
	}
	return lines, max((len(lines)+balChangeRows-1)/balChangeRows, 1)
}

func (s *BalanceScene) changesButtons() []balanceButton {
	out := []balanceButton{{rect: bottomRect(1, 2), label: "戻る", action: s.open(s.changesFrom)}}
	_, pages := s.changesLines()
	s.changesPage = max(0, min(s.changesPage, pages-1))
	if pages > 1 {
		next := (s.changesPage + 1) % pages
		out = append(out, balanceButton{
			rect: bottomRect(0, 2), label: fmt.Sprintf("次のページ (%d/%d)", s.changesPage+1, pages),
			action: func() { s.changesPage = next },
		})
	}
	return out
}

func (s *BalanceScene) drawChanges(screen *ebiten.Image) {
	lines, _ := s.changesLines()
	first := min(s.changesPage*balChangeRows, len(lines))
	for i, l := range lines[first:min(first+balChangeRows, len(lines))] {
		drawText(screen, l, s.game.FontFace(balFont), balLeftX, balProblemY+float64(i)*balProblemH, uiColorText)
	}
}

// ---- 技ごとの内訳 ----

func (s *BalanceScene) openDetail() {
	s.detailFrom, s.detailPage = s.view, 0
	s.open(balViewDetail)()
}

// detailRows は内訳の行と、何回分の合計か。
func (s *BalanceScene) detailRows() ([]tallyRow, int) {
	if s.detailFrom == balViewSim {
		return s.sim.rows(s.detailSide), s.sim.done
	}
	return tallyRows(s.result.Tally, s.detailSide, s.result.EnemyNames), 1
}

func (s *BalanceScene) detailButtons() []balanceButton {
	out := []balanceButton{{rect: bottomRect(1, 2), label: "戻る", action: s.open(s.detailFrom)}}
	for i, label := range []string{"味方", "敵"} {
		side := tallySide(i)
		out = append(out, balanceButton{
			rect: tapRect{balLeftX + float64(i)*148, balRow1Y, balToggleW, balRowH}, label: label, selected: s.detailSide == side,
			action: func() { s.detailSide, s.detailPage = side, 0 },
		})
	}
	rows, _ := s.detailRows()
	pages := max((len(rows)+balDetailRows-1)/balDetailRows, 1)
	s.detailPage = max(0, min(s.detailPage, pages-1))
	if pages > 1 {
		next := (s.detailPage + 1) % pages
		out = append(out, balanceButton{
			rect: bottomRect(0, 2), label: fmt.Sprintf("次のページ (%d/%d)", s.detailPage+1, pages),
			action: func() { s.detailPage = next },
		})
	}
	return out
}

const (
	balDetailActionX = 190.0
	balDetailUsesX   = 500.0
	balDetailDamageX = 610.0
	balDetailShareX  = 700.0
	balDetailHealX   = 810.0
	balDetailSeenX   = 940.0
)

func (s *BalanceScene) drawDetail(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	right := func(str string, x, y float64, clr color.Color) {
		drawTextAligned(screen, str, face, x, y, clr, text.AlignEnd, text.AlignStart)
	}
	rows, runs := s.detailRows()
	sim := s.detailFrom == balViewSim
	if sim {
		drawText(screen, fmt.Sprintf("%d回の平均(1回あたり)", runs), face, 330, balRow1Y+(balRowH-balFont)/2, balColorSub)
	}
	total := 0
	for _, r := range rows {
		total += r.damage
	}
	drawText(screen, "だれ", face, balLeftX, balTableHeadY, balColorSub)
	drawText(screen, "行動", face, balDetailActionX, balTableHeadY, balColorSub)
	right("使った回数", balDetailUsesX, balTableHeadY, balColorSub)
	right("ダメージ", balDetailDamageX, balTableHeadY, balColorSub)
	right("割合", balDetailShareX, balTableHeadY, balColorSub)
	right("回復", balDetailHealX, balTableHeadY, balColorSub)
	if sim {
		right("使った戦い", balDetailSeenX, balTableHeadY, balColorSub)
	}
	number := func(n int) string {
		if n == 0 {
			return "－"
		}
		if !sim {
			return fmt.Sprint(n)
		}
		if avg := float64(n) / float64(runs); avg < 100 {
			return fmt.Sprintf("%.1f", avg)
		}
		return fmt.Sprintf("%.0f", float64(n)/float64(runs))
	}
	first := s.detailPage * balDetailRows
	for i, r := range rows[first:min(first+balDetailRows, len(rows))] {
		y := balTableRowY + float64(i)*balDetailRowH
		clr := color.Color(uiColorText)
		if r.uses == 0 {
			clr = uiColorDisabled
		}
		drawText(screen, r.who, face, balLeftX, y, clr)
		drawText(screen, r.action, face, balDetailActionX, y, clr)
		uses := number(r.uses)
		if r.uses == 0 {
			uses = "0"
		}
		right(uses, balDetailUsesX, y, clr)
		right(number(r.damage), balDetailDamageX, y, clr)
		if r.damage > 0 {
			right(fmt.Sprintf("%.0f％", float64(r.damage)*100/float64(total)), balDetailShareX, y, clr)
		}
		right(number(r.heal), balDetailHealX, y, clr)
		if sim {
			right(fmt.Sprintf("%d％", percent(float64(r.seen)/float64(max(r.faced, 1)))), balDetailSeenX, y, clr)
		}
	}
}
