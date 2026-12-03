package main

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"my-rpg/internal/statsheet"
)

// BalanceScene はお試しモード(balance_mode.go)の画面。条件を選ぶ画面・
// 戦闘の結果・シートのまちがいの一覧の3つを切り替えて出す。スマホで
// 押しやすいよう、操作はすべて大きめのボタンにしてある。
type BalanceScene struct {
	game  *Game
	setup balanceSetup

	// page は右の一覧で開いているページ(0=ボス、1以降=ザコ)。
	page int

	loading  bool
	loaded   chan balanceLoad
	loadedAt time.Time // 最後にシートを読めた時刻(まだならゼロ)
	status   string
	problems []string // 空でなければ、まちがいの一覧を出す
	notice   string

	result *balanceResult // nilでなければ、戦闘の結果を出す
}

type balanceLoad struct {
	data *statsheet.Data
	err  error
}

func newBalanceScene(g *Game) *BalanceScene {
	s := &BalanceScene{game: g, setup: loadBalanceSetup(), loaded: make(chan balanceLoad, 1), page: 1}
	if len(s.setup.Enemies) == 0 {
		if name := defaultBalanceEnemy(); name != "" {
			s.setup.addEnemy(name)
		}
	} else if _, ok := bossIndexFromEnemyType(s.setup.Enemies[0]); ok {
		s.page = 0
	}
	s.reload()
	return s
}

func (s *BalanceScene) desiredBGM(transitionDuration float64) (string, float64, bool) {
	return bgmTitle, transitionDuration, false
}

// reload はシートを裏で読み始める。
func (s *BalanceScene) reload() {
	if s.loading {
		return
	}
	s.loading = true
	s.problems = nil
	s.notice = ""
	s.status = "シートを読み込み中..."
	loaded := s.loaded
	go func() {
		data, err := loadStatSheet()
		loaded <- balanceLoad{data, err}
	}()
}

func (s *BalanceScene) finishReload(l balanceLoad) {
	s.loading = false
	if l.err != nil {
		s.problems = sheetProblemLines(l.err)
		s.status = "シートを読めなかったので、公開中の数値です"
		if !s.loadedAt.IsZero() {
			s.status = "シートを読めなかったので、" + s.loadedAt.Format("15:04") + "に読んだ数値です"
		}
		return
	}
	first := s.loadedAt.IsZero()
	changed := applyStatSheet(l.data)
	s.loadedAt = time.Now()
	s.setup.normalize()
	s.status = s.loadedAt.Format("15:04") + "に読んだシートの数値です"
	switch {
	case changed && first:
		s.status += "(公開中のものと違います)"
	case changed:
		s.status += "(前から変わりました)"
	case first:
		s.status += "(公開中のものと同じです)"
	default:
		s.status += "(前と同じ。直した後は反映に5分ほどかかります)"
	}
}

func (s *BalanceScene) fight() {
	if s.loading || len(s.setup.Enemies) == 0 {
		return
	}
	if s.game.heavyAssetsErr != nil {
		s.notice = "画像を読み込めませんでした。ページを開き直してください"
		return
	}
	s.setup.save()
	setup := s.setup
	setup.Enemies = slices.Clone(setup.Enemies)
	s.game.startBalanceBattle(s, setup)
}

func (s *BalanceScene) Update(dt float64) Scene {
	select {
	case l := <-s.loaded:
		s.finishReload(l)
	default:
	}

	buttons := s.buttons()
	rects := make([]tapRect, len(buttons))
	for i, b := range buttons {
		rects[i] = b.rect
	}
	if i, ok := hitTestTapRects(rects); ok {
		if b := buttons[i]; b.disabled {
			s.game.Audio.PlaySEByKey("error")
		} else {
			s.game.Audio.PlaySEByKey("decide")
			b.action()
		}
		return s
	}
	if len(s.problems) == 0 && inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		s.fight()
	}
	return s
}

// balanceButton は押せる四角。画面を描くときと押されたかを調べるときに、
// 同じbuttons()の結果を使う。
type balanceButton struct {
	rect     tapRect
	label    string
	sub      string // 2行目(小さい字)
	selected bool
	strong   bool // 目立たせる(戦う など)
	disabled bool
	size     float64 // 字の大きさ(0なら16)
	action   func()
}

const (
	balLeftX  = 16.0
	balLeftW  = 440.0
	balRightX = 472.0
	balRightW = 472.0

	balRow1Y   = 72.0
	balRow2Y   = 126.0
	balRowH    = 46.0
	balTableY  = 186.0
	balLineupY = 318.0
	balFightY  = 478.0
	balFightH  = 50.0

	balGridCols = 3
	balGridRows = 5
	balGridGap  = 8.0
)

var (
	balColorBg     = color.NRGBA{20, 22, 32, 255}
	balColorButton = color.NRGBA{52, 58, 78, 255}
	balColorStrong = color.NRGBA{150, 56, 44, 255}
	balColorLine   = color.NRGBA{110, 118, 145, 255}
	balColorSub    = color.RGBA{180, 186, 205, 255}
	balColorBar    = color.RGBA{90, 200, 110, 255}
)

func (s *BalanceScene) buttons() []balanceButton {
	reload := balanceButton{
		rect: tapRect{780, 10, 164, 48}, label: "シートを読み直す", disabled: s.loading, action: s.reload,
	}
	switch {
	case len(s.problems) > 0:
		return []balanceButton{
			{rect: tapRect{balLeftX, balFightY, 450, balFightH}, label: "直したので読み直す", strong: true, disabled: s.loading, size: 20, action: s.reload},
			{rect: tapRect{494, balFightY, 450, balFightH}, label: "直さずに続ける", size: 20, action: func() { s.problems = nil }},
		}
	case s.result != nil:
		return []balanceButton{
			reload,
			{rect: tapRect{balLeftX, balFightY, 450, balFightH}, label: "もう一度", strong: true, disabled: s.loading || len(s.setup.Enemies) == 0, size: 20, action: s.fight},
			{rect: tapRect{494, balFightY, 450, balFightH}, label: "条件を変える", size: 20, action: func() { s.result = nil }},
		}
	}
	return append([]balanceButton{reload}, s.setupButtons()...)
}

func (s *BalanceScene) setupButtons() []balanceButton {
	var out []balanceButton
	add := func(b balanceButton) { out = append(out, b) }

	for i, step := range []int{-5, -1, 1, 5} {
		x := balLeftX + 100 + float64(i)*66
		if step > 0 {
			x += 80 // 真ん中に今のレベルを出す
		}
		next := max(1, min(s.setup.Level+step, maxPlayerLevel))
		add(balanceButton{
			rect: tapRect{x, balRow1Y, 60, balRowH}, label: fmt.Sprintf("%+d", step),
			disabled: next == s.setup.Level, action: func() { s.setup.Level = next },
		})
	}
	for lv := 1; lv <= maxSkillLevel; lv++ {
		add(balanceButton{
			rect: tapRect{balLeftX + 100 + float64(lv-1)*54, balRow2Y, 48, balRowH}, label: fmt.Sprint(lv),
			selected: s.setup.SkillLv == lv, action: func() { s.setup.SkillLv = lv },
		})
	}
	gauge := "ゲージ なし"
	if s.setup.Gauge {
		gauge = "ゲージ あり"
	}
	add(balanceButton{
		rect: tapRect{balLeftX + balLeftW - 130, balRow2Y, 130, balRowH}, label: gauge,
		selected: s.setup.Gauge, action: func() { s.setup.Gauge = !s.setup.Gauge },
	})

	for i, name := range s.setup.Enemies {
		e, _ := balanceEnemyStats(name)
		add(balanceButton{
			rect:   tapRect{balLeftX, balLineupY + 20 + float64(i)*34, balLeftW, 31},
			label:  fmt.Sprintf("%s  HP%d 攻%d/%d 防%d/%d 速%d", e.Name, e.HP, e.PhysAtk, e.MagicAtk, e.PhysDef, e.MagicDef, e.Spd),
			action: func() { s.setup.Enemies = slices.Delete(s.setup.Enemies, i, i+1) },
		})
	}
	add(balanceButton{
		rect: tapRect{balLeftX, balFightY, balLeftW, balFightH}, label: "戦う", strong: true, size: 22,
		disabled: s.loading || len(s.setup.Enemies) == 0, action: s.fight,
	})

	pages := s.pages()
	s.page = max(0, min(s.page, len(pages)-1))
	tabW := (balRightW - balGridGap*float64(len(pages)-1)) / float64(len(pages))
	for i := range pages {
		label := "ボス"
		if i > 0 {
			label = fmt.Sprintf("ザコ%d", i)
		}
		add(balanceButton{
			rect: tapRect{balRightX + float64(i)*(tabW+balGridGap), balRow1Y, tabW, balRowH}, label: label,
			selected: s.page == i, action: func() { s.page = i },
		})
	}
	cellW := (balRightW - balGridGap*(balGridCols-1)) / balGridCols
	cellH := (balFightY + balFightH - balRow2Y - balGridGap*(balGridRows-1)) / balGridRows
	for i, name := range pages[s.page] {
		e, _ := balanceEnemyStats(name)
		add(balanceButton{
			rect: tapRect{
				balRightX + float64(i%balGridCols)*(cellW+balGridGap),
				balRow2Y + float64(i/balGridCols)*(cellH+balGridGap), cellW, cellH,
			},
			label: e.Name, sub: fmt.Sprintf("Lv%d HP%d", e.Lv, e.HP),
			selected: slices.Contains(s.setup.Enemies, name),
			action: func() {
				s.notice = ""
				if !s.setup.addEnemy(name) {
					s.notice = fmt.Sprintf("戦えるのは%d体までです。左の一覧を押すと外せます", maxEnemies)
				}
			},
		})
	}
	return out
}

// pages は右の一覧の中身。0ページ目がボス、その後はザコをシートの順に並べる。
func (s *BalanceScene) pages() [][]string {
	var bosses []string
	for key := range BossDatabase {
		bosses = append(bosses, key)
	}
	slices.Sort(bosses)
	pages := [][]string{bosses}
	var names []string
	for _, e := range EnemyDatabase {
		names = append(names, e.Name)
	}
	for chunk := range slices.Chunk(names, balGridCols*balGridRows) {
		pages = append(pages, chunk)
	}
	return pages
}

func (s *BalanceScene) Draw(screen *ebiten.Image) {
	screen.Fill(balColorBg)
	g := s.game

	title, titleColor := "お試しモード", uiColorSelect
	if len(s.problems) > 0 {
		title, titleColor = "シートを読めませんでした", uiColorDanger
	}
	drawText(screen, title, g.FontFace(22), balLeftX, 8, titleColor)
	sub := s.status
	if s.notice != "" {
		sub = s.notice
	}
	drawText(screen, sub, g.FontFace(16), balLeftX, 38, balColorSub)

	switch {
	case len(s.problems) > 0:
		s.drawProblems(screen)
	case s.result != nil:
		s.drawResult(screen)
	default:
		s.drawSetup(screen)
	}
	for _, b := range s.buttons() {
		s.drawButton(screen, b)
	}
}

func (s *BalanceScene) drawButton(screen *ebiten.Image, b balanceButton) {
	bg, line, fg := color.Color(balColorButton), color.Color(balColorLine), color.Color(uiColorText)
	if b.strong {
		bg = balColorStrong
	}
	if b.selected {
		line, fg = uiColorSelect, uiColorSelect
	}
	if b.disabled {
		bg, fg = balColorBg, uiColorDisabled
	}
	fillRect(screen, b.rect.x, b.rect.y, b.rect.w, b.rect.h, bg)
	strokeRectInside(screen, b.rect, 2, line)
	size := b.size
	if size == 0 {
		size = 16
	}
	cx, cy := b.rect.x+b.rect.w/2, b.rect.y+b.rect.h/2
	if b.sub != "" {
		drawTextAligned(screen, b.sub, s.game.FontFace(16), cx, cy+13, balColorSub, text.AlignCenter, text.AlignCenter)
		cy -= 11
	}
	drawTextAligned(screen, b.label, s.game.FontFace(size), cx, cy, fg, text.AlignCenter, text.AlignCenter)
}

func (s *BalanceScene) drawSetup(screen *ebiten.Image) {
	g := s.game
	face := g.FontFace(16)
	drawTextAligned(screen, "レベル", face, balLeftX, balRow1Y+balRowH/2, uiColorText, text.AlignStart, text.AlignCenter)
	drawTextAligned(screen, fmt.Sprint(s.setup.Level), g.FontFace(30), balLeftX+100+2*66+37, balRow1Y+balRowH/2, uiColorSelect, text.AlignCenter, text.AlignCenter)
	drawTextAligned(screen, "技のレベル", face, balLeftX, balRow2Y+balRowH/2, uiColorText, text.AlignStart, text.AlignCenter)

	// 味方の能力。技を上げた分も足した、戦闘で実際に使う値を出す。
	small := g.FontFace(16)
	cols := []string{"HP", "MP", "攻", "魔", "防", "魔防", "速", "運"}
	colX := func(i int) float64 { return balLeftX + 110 + float64(i)*47 }
	for i, c := range cols {
		drawTextAligned(screen, c, small, colX(i), balTableY, balColorSub, text.AlignEnd, text.AlignStart)
	}
	for i := range partySize {
		y := balTableY + 24 + float64(i)*24
		drawText(screen, PlayerNames[i], small, balLeftX, y, uiColorText)
		st := s.setup.partyStats(i)
		for j, v := range []int{st.HP, st.MP, st.PhysAtk, st.MagicAtk, st.PhysDef, st.MagicDef, st.Spd, st.Luck} {
			drawTextAligned(screen, fmt.Sprint(v), small, colX(j), y, uiColorText, text.AlignEnd, text.AlignStart)
		}
	}

	label := fmt.Sprintf("戦う相手 %d/%d(押すと外す) 攻・防は物理/魔法", len(s.setup.Enemies), maxEnemies)
	if len(s.setup.Enemies) == 0 {
		label = "右の一覧から、戦う相手を選んでください"
	}
	drawText(screen, label, small, balLeftX, balLineupY, balColorSub)
}

func (s *BalanceScene) drawProblems(screen *ebiten.Image) {
	face := s.game.FontFace(16)
	const top, lineH, maxLines = 72.0, 24.0, 16
	var lines []string
	shown := 0
	for _, p := range s.problems {
		wrapped := wrapByWidth("・"+p, face, gameWidth-balLeftX*2)
		// 最後の1行は「ほか○件」のために空けておく。
		if len(lines)+len(wrapped) > maxLines-1 {
			break
		}
		lines = append(lines, wrapped...)
		shown++
	}
	if rest := len(s.problems) - shown; rest > 0 {
		lines = append(lines, fmt.Sprintf("ほか%d件", rest))
	}
	for i, l := range lines {
		drawText(screen, l, face, balLeftX, top+float64(i)*lineH, uiColorText)
	}
}

func (s *BalanceScene) drawResult(screen *ebiten.Image) {
	g, r := s.game, s.result
	outcome, clr := "勝ち", color.Color(uiColorSelect)
	switch r.Outcome {
	case balanceLost:
		outcome, clr = "負け", uiColorDanger
	case balanceFled:
		outcome, clr = "逃げた", uiColorText
	}
	drawText(screen, outcome, g.FontFace(40), balLeftX, 76, clr)

	face := g.FontFace(20)
	sec := int(r.Seconds)
	drawText(screen, fmt.Sprintf("時間 %d分%02d秒", sec/60, sec%60), face, 200, 76, uiColorText)
	drawText(screen, fmt.Sprintf("味方全体の残りHP %d%%", percent(r.PartyHPRatio)), face, 200, 104, uiColorText)
	gauge := "なし"
	if r.Setup.Gauge {
		gauge = "あり"
	}
	drawTextAligned(screen, fmt.Sprintf("レベル%d 技%d ゲージ%s", r.Setup.Level, r.Setup.SkillLv, gauge),
		g.FontFace(16), gameWidth-balLeftX, 80, balColorSub, text.AlignEnd, text.AlignStart)

	y := 152.0
	for i := range partySize {
		s.drawResultRow(screen, y, PlayerNames[i], r.HP[i], r.MaxHP[i], fmt.Sprintf("MP %d/%d", r.MP[i], r.MaxMP[i]))
		y += 34
	}
	y += 14
	for i, name := range r.EnemyNames {
		s.drawResultRow(screen, y, name, r.EnemyHP[i], r.EnemyMaxHP[i], "")
		y += 34
	}
}

func (s *BalanceScene) drawResultRow(screen *ebiten.Image, y float64, name string, hp, maxHP int, extra string) {
	face := s.game.FontFace(18)
	ratio := 0.0
	if maxHP > 0 {
		ratio = max(0, float64(hp)/float64(maxHP))
	}
	clr := color.Color(uiColorText)
	if hp <= 0 {
		clr = uiColorDisabled
	}
	drawText(screen, name, face, balLeftX, y, clr)
	const barX, barW = 220.0, 240.0
	fillRect(screen, barX, y+4, barW, 12, balColorButton)
	fillRect(screen, barX, y+4, barW*ratio, 12, balColorBar)
	drawTextAligned(screen, fmt.Sprintf("%d/%d", hp, maxHP), face, 600, y, clr, text.AlignEnd, text.AlignStart)
	drawTextAligned(screen, fmt.Sprintf("%d%%", percent(ratio)), face, 680, y, clr, text.AlignEnd, text.AlignStart)
	drawText(screen, strings.TrimSpace(extra), face, 730, y, balColorSub)
}

// percent は割合を%にする。少しでも残っていれば0%とは出さない。
func percent(ratio float64) int {
	if ratio > 0 && ratio < 0.01 {
		return 1
	}
	return int(ratio * 100)
}
