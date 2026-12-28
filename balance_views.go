package main

import (
	"fmt"
	"image/color"
	"slices"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの、条件と結果のほかの画面: 敵の技・変わった数値・技ごとの内訳。
// 自動で戦う画面は balance_sweep.go。

const (
	balTableHeadY = 116.0
	balTableRowY  = 144.0

	balSkillRows = 9
	balSkillRowH = 36.0

	balDetailRows = 11
	balDetailRowH = 29.0

	// balSimBudget は、自動のくり返しを1フレームに進める時間。1/60秒より短くして、
	// 途中でも画面とボタンが動くようにする。
	balSimBudget = 10 * time.Millisecond
)

// toSetupButton は、条件の画面から開いた画面の、戻るボタン。戦うボタンは条件の
// 画面にだけ置く(見たり直したりしている途中で、うっかり始めないように)。
func (s *BalanceScene) toSetupButton() balanceButton {
	return balanceButton{rect: bottomRect(1, 2), label: "条件の画面へ", action: s.open(balViewSetup)}
}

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
		{rect: bottomRect(0, 2), label: label, action: s.open(other)},
		s.toSetupButton(),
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
	balSkillTargetX = 300.0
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
	drawText(screen, r.target(), face, balSkillTargetX, y, balColorSub)
	for i := range partySize {
		label, clr := "－", color.Color(balColorSub)
		switch {
		case r.ToOne:
			label, clr = "HP1に", uiColorDanger
		case !r.Harmless:
			p := r.percentOfMax(i, s.setup.partyStats(i))
			label, clr = fmt.Sprintf("%d％", p), uiColorText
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
	drawText(screen, "1回で減るHP", face, balSkillNameX, balTableHeadY, balColorSub)
	for i := range partySize {
		drawTextAligned(screen, PlayerNames[i], face, skillTableColX(i), balTableHeadY, balColorSub, text.AlignEnd, text.AlignStart)
	}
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
	s.detailFrom, s.detailPage, s.detailSim = s.view, 0, nil
	s.open(balViewDetail)()
}

// openDetailOf は、自動で戦った1つのレベルの内訳を開く。
func (s *BalanceScene) openDetailOf(m *balanceSim) {
	s.openDetail()
	s.detailSim = m
}

// detailRows は内訳の行と、何回分の合計か。
func (s *BalanceScene) detailRows() ([]tallyRow, int) {
	if m := s.detailSim; m != nil {
		return m.rows(s.detailSide), m.done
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
)

// detailPartyX は、内訳の上に出す味方iの欄の右端。
func detailPartyX(i int) float64 { return gameWidth - balLeftX - float64(partySize-1-i)*118 }

const (
	balDetailLevelX = 316.0
	balDetailLabelX = 392.0
)

// drawDetailParty は、自動で戦った後の味方それぞれの残りHPと、倒れて終わった割合。
func (s *BalanceScene) drawDetailParty(screen *ebiten.Image, m *balanceSim) {
	face := s.game.FontFace(balFont)
	const y1, y2 = balRow1Y + 1, balRow1Y + 23
	drawText(screen, fmt.Sprintf("Lv%d", m.setup.Level), face, balDetailLevelX, y1, uiColorSelect)
	drawText(screen, fmt.Sprintf("%d回", m.done), face, balDetailLevelX, y2, balColorSub)
	drawText(screen, "残りHP", face, balDetailLabelX, y1, balColorSub)
	drawText(screen, "倒れた", face, balDetailLabelX, y2, balColorSub)
	n := float64(max(m.decided(), 1))
	for i := range partySize {
		for _, c := range []struct {
			y     float64
			label string
		}{
			{y1, fmt.Sprintf("%s%d％", PlayerNames[i], percent(m.charHP[i]/n))},
			{y2, fmt.Sprintf("%d％", percent(float64(m.charDown[i])/n))},
		} {
			drawTextAligned(screen, c.label, face, detailPartyX(i), c.y, uiColorText, text.AlignEnd, text.AlignStart)
		}
	}
}

func (s *BalanceScene) drawDetail(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	right := func(str string, x, y float64, clr color.Color) {
		drawTextAligned(screen, str, face, x, y, clr, text.AlignEnd, text.AlignStart)
	}
	rows, runs := s.detailRows()
	action := "行動"
	if s.detailSim != nil {
		s.drawDetailParty(screen, s.detailSim)
		action = "行動(1戦の平均)"
	}
	total := 0
	for _, r := range rows {
		total += r.damage
	}
	drawText(screen, "だれ", face, balLeftX, balTableHeadY, balColorSub)
	drawText(screen, action, face, balDetailActionX, balTableHeadY, balColorSub)
	right("使った回数", balDetailUsesX, balTableHeadY, balColorSub)
	right("ダメージ", balDetailDamageX, balTableHeadY, balColorSub)
	right("割合", balDetailShareX, balTableHeadY, balColorSub)
	right("回復", balDetailHealX, balTableHeadY, balColorSub)

	number := func(n int) string {
		if n == 0 {
			return "－"
		}
		if s.detailSim == nil {
			return fmt.Sprint(n)
		}
		switch avg := float64(n) / float64(runs); {
		case avg < 0.1: // 「0.0」だと、使っていないように見える
			return fmt.Sprintf("%.2f", max(avg, 0.01))
		case avg < 100:
			return fmt.Sprintf("%.1f", avg)
		default:
			return fmt.Sprintf("%.0f", avg)
		}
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

	}
}
