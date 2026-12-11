package main

import (
	"fmt"
	"image/color"
	"slices"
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
	// unsupported なら problems は読めたシートの「まだできない効果」の
	// 一覧。その効果は無いものとして、シートの数値で戦える。
	unsupported bool
	notice      string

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
	s.problems, s.unsupported = nil, false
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
	if len(l.data.Unsupported) > 0 {
		s.problems = l.data.Unsupported
		s.unsupported = true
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
	sub      string   // 2行目
	stats    []string // 空でなければ、labelを左に寄せて能力表の列に並べる
	selected bool
	strong   bool // 目立たせる(戦う など)
	disabled bool
	action   func()
}

const (
	balFont    = 20.0
	balFontBig = 30.0
	balLineH   = 26.0
)

const (
	balLeftX  = 16.0
	balLeftW  = 568.0
	balRightX = 600.0
	balRightW = 344.0

	balStatusY  = 34.0
	balRow1Y    = 66.0
	balRow2Y    = 116.0
	balRowH     = 44.0
	balControlX = balLeftX + 100
	balStepW    = 64.0 // レベルと技のレベルのボタンの間隔
	balToggleW  = 140.0
	balTableY   = 166.0
	balLineupY  = 304.0
	balEnemyY   = 334.0
	balEnemyH   = 32.0
	balEnemyGap = 3.0
	balFightY   = 478.0
	balFightH   = 50.0

	balGridCols = 2
	balGridRows = 5
	balGridGap  = 8.0

	balHalfW  = 460.0
	balHalfX2 = gameWidth - balLeftX - balHalfW

	balResultY    = 140.0
	balResultRowH = 34.0
	balProblemY   = 72.0
	balProblemH   = 28.0
)

// balStatTable は能力表1つ分の列。数値は列の右端にそろえる。
type balStatTable struct {
	nameW, colW float64
	labels      []string
}

// 敵はMPを使わず運も無いので、味方とは列を分ける。どちらも4桁まで隣に
// くっつかない。敵の名前の幅には、いちばん長い「ジャイアントバット1」が入る。
var (
	balPartyTable = balStatTable{80, 60, []string{"HP", "MP", "攻撃", "魔法", "防御", "魔防", "速さ", "運"}}
	balEnemyTable = balStatTable{156, 63, []string{"HP", "攻撃", "魔法", "防御", "魔防", "速さ"}}
)

// colX は列iの右端。
func (t *balStatTable) colX(i int) float64 { return balLeftX + t.nameW + float64(i+1)*t.colW }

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
		rect: tapRect{780, 8, 164, 48}, label: "シートを読み直す", disabled: s.loading, action: s.reload,
	}
	left := tapRect{balLeftX, balFightY, balHalfW, balFightH}
	right := tapRect{balHalfX2, balFightY, balHalfW, balFightH}
	switch {
	case len(s.problems) > 0:
		cont := "直さずに続ける"
		if s.unsupported {
			cont = "効果なしで続ける"
		}
		return []balanceButton{
			{rect: left, label: "直したので読み直す", strong: true, disabled: s.loading, action: s.reload},
			{rect: right, label: cont, action: func() { s.problems, s.unsupported = nil, false }},
		}
	case s.result != nil:
		return []balanceButton{
			reload,
			{rect: left, label: "もう一度", strong: true, disabled: s.loading || len(s.setup.Enemies) == 0, action: s.fight},
			{rect: right, label: "条件を変える", action: func() { s.result = nil }},
		}
	}
	return append([]balanceButton{reload}, s.setupButtons()...)
}

func (s *BalanceScene) setupButtons() []balanceButton {
	var out []balanceButton
	add := func(b balanceButton) { out = append(out, b) }

	for i, step := range []int{-5, -1, 1, 5} {
		x := balControlX + float64(i)*balStepW
		if step > 0 {
			x += balStepW // 真ん中に今のレベルを出す
		}
		next := max(1, min(s.setup.Level+step, maxPlayerLevel))
		add(balanceButton{
			rect: tapRect{x, balRow1Y, balStepW - balGridGap, balRowH}, label: fmt.Sprintf("%+d", step),
			disabled: next == s.setup.Level, action: func() { s.setup.Level = next },
		})
	}
	for lv := 1; lv <= maxSkillLevel; lv++ {
		add(balanceButton{
			rect: tapRect{balControlX + float64(lv-1)*balStepW, balRow2Y, balStepW - balGridGap, balRowH}, label: fmt.Sprint(lv),
			selected: s.setup.SkillLv == lv, action: func() { s.setup.SkillLv = lv },
		})
	}
	toggleX := balLeftX + balLeftW - balToggleW
	add(balanceButton{
		rect: tapRect{toggleX, balRow1Y, balToggleW, balRowH}, label: "アイテム " + ariNashi(s.setup.Items),
		selected: s.setup.Items, action: func() { s.setup.Items = !s.setup.Items },
	})
	add(balanceButton{
		rect: tapRect{toggleX, balRow2Y, balToggleW, balRowH}, label: "ゲージ " + ariNashi(s.setup.Gauge),
		selected: s.setup.Gauge, action: func() { s.setup.Gauge = !s.setup.Gauge },
	})

	for i, name := range s.setup.Enemies {
		e, _ := balanceEnemyStats(name)
		add(balanceButton{
			rect:  tapRect{balLeftX, balEnemyY + float64(i)*(balEnemyH+balEnemyGap), balLeftW, balEnemyH},
			label: e.Name,
			stats: []string{fmt.Sprint(e.HP), fmt.Sprint(e.PhysAtk), fmt.Sprint(e.MagicAtk),
				fmt.Sprint(e.PhysDef), fmt.Sprint(e.MagicDef), fmt.Sprint(e.Spd)},
			action: func() { s.setup.Enemies = slices.Delete(s.setup.Enemies, i, i+1) },
		})
	}
	add(balanceButton{
		rect: tapRect{balLeftX, balFightY, balLeftW, balFightH}, label: "戦う", strong: true,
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
	face := s.game.FontFace(balFont)

	title, titleColor := "お試しモード", uiColorSelect
	switch {
	case s.unsupported:
		title, titleColor = "ゲームがまだできない効果があります", uiColorDanger
	case len(s.problems) > 0:
		title, titleColor = "シートを読めませんでした", uiColorDanger
	}
	drawText(screen, title, face, balLeftX, 6, titleColor)
	sub := s.status
	if s.notice != "" {
		sub = s.notice
	}
	drawText(screen, sub, face, balLeftX, balStatusY, balColorSub)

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
	face := s.game.FontFace(balFont)
	cx, cy := b.rect.x+b.rect.w/2, b.rect.y+b.rect.h/2
	switch {
	case b.stats != nil:
		y := cy - balFont/2
		s.drawStatRow(screen, &balEnemyTable, b.label, b.stats, y, fg)
		drawText(screen, "×", face, b.rect.x+b.rect.w-24, y, balColorSub)
		return
	case b.sub != "":
		drawTextAligned(screen, b.sub, face, cx, cy+balLineH/2, balColorSub, text.AlignCenter, text.AlignCenter)
		cy -= balLineH / 2
	}
	drawTextAligned(screen, b.label, face, cx, cy, fg, text.AlignCenter, text.AlignCenter)
}

// drawStatRow は能力表の1行を描く。数値は右にそろえる。
func (s *BalanceScene) drawStatRow(screen *ebiten.Image, t *balStatTable, name string, stats []string, y float64, clr color.Color) {
	face := s.game.FontFace(balFont)
	drawText(screen, name, face, balLeftX+6, y, clr)
	for i, v := range stats {
		drawTextAligned(screen, v, face, t.colX(i), y, clr, text.AlignEnd, text.AlignStart)
	}
}

func (s *BalanceScene) drawSetup(screen *ebiten.Image) {
	g := s.game
	face := g.FontFace(balFont)
	const rowTextY = (balRowH - balFont) / 2
	drawText(screen, "レベル", face, balLeftX, balRow1Y+rowTextY, uiColorText)
	drawText(screen, "技のレベル", face, balLeftX, balRow2Y+rowTextY, uiColorText)
	drawTextAligned(screen, fmt.Sprint(s.setup.Level), g.FontFace(balFontBig), balControlX+2*balStepW+(balStepW-balGridGap)/2, balRow1Y+balRowH/2, uiColorSelect, text.AlignCenter, text.AlignCenter)

	// 味方の能力。技を上げた分も足した、戦闘で実際に使う値を出す。
	s.drawStatRow(screen, &balPartyTable, "", balPartyTable.labels, balTableY, balColorSub)
	for i := range partySize {
		st := s.setup.partyStats(i)
		var cells []string
		for _, v := range []int{st.HP, st.MP, st.PhysAtk, st.MagicAtk, st.PhysDef, st.MagicDef, st.Spd, st.Luck} {
			cells = append(cells, fmt.Sprint(v))
		}
		s.drawStatRow(screen, &balPartyTable, PlayerNames[i], cells, balTableY+float64(i+1)*balLineH, uiColorText)
	}

	if len(s.setup.Enemies) == 0 {
		drawText(screen, "右の一覧から、戦う相手を選んでください", face, balLeftX, balLineupY, balColorSub)
		return
	}
	label := fmt.Sprintf("戦う相手 %d/%d", len(s.setup.Enemies), maxEnemies)
	s.drawStatRow(screen, &balEnemyTable, label, balEnemyTable.labels, balLineupY, balColorSub)
}

func (s *BalanceScene) drawProblems(screen *ebiten.Image) {
	face := s.game.FontFace(balFont)
	for i, l := range problemLines(s.problems, face) {
		drawText(screen, l, face, balLeftX, balProblemY+float64(i)*balProblemH, uiColorText)
	}
}

// problemLines は画面に入るだけのまちがいを、折り返した行にして返す。
func problemLines(problems []string, face text.Face) []string {
	const maxLines = 14
	var lines []string
	shown := 0
	for _, p := range problems {
		wrapped := wrapByWidth("・"+p, face, gameWidth-balLeftX*2)
		// 最後の1行は「ほか○件」のために空けておく。
		if len(lines)+len(wrapped) > maxLines-1 {
			break
		}
		lines = append(lines, wrapped...)
		shown++
	}
	if rest := len(problems) - shown; rest > 0 {
		lines = append(lines, fmt.Sprintf("ほか%d件", rest))
	}
	return lines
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
	drawText(screen, outcome, g.FontFace(balFontBig*4/3), balLeftX, 72, clr)

	face := g.FontFace(balFont)
	sec := int(r.Seconds)
	drawText(screen, fmt.Sprintf("時間 %d分%02d秒", sec/60, sec%60), face, 184, 70, uiColorText)
	drawText(screen, fmt.Sprintf("味方全体の残りHP %d％", percent(r.PartyHPRatio)), face, 184, 98, uiColorText)
	drawText(screen, fmt.Sprintf("レベル %d  技のレベル %d", r.Setup.Level, r.Setup.SkillLv), face, 500, 70, balColorSub)
	drawText(screen, fmt.Sprintf("ゲージ %s  アイテム %s", ariNashi(r.Setup.Gauge), ariNashi(r.Setup.Items)), face, 500, 98, balColorSub)

	y := balResultY
	for i := range partySize {
		s.drawResultRow(screen, y, PlayerNames[i], r.HP[i], r.MaxHP[i], fmt.Sprintf("MP %d/%d", r.MP[i], r.MaxMP[i]))
		y += balResultRowH
	}
	y += 12
	for i, name := range r.EnemyNames {
		s.drawResultRow(screen, y, name, r.EnemyHP[i], r.EnemyMaxHP[i], "")
		y += balResultRowH
	}
}

func (s *BalanceScene) drawResultRow(screen *ebiten.Image, y float64, name string, hp, maxHP int, extra string) {
	face := s.game.FontFace(balFont)
	ratio := 0.0
	if maxHP > 0 {
		ratio = max(0, float64(hp)/float64(maxHP))
	}
	clr := color.Color(uiColorText)
	if hp <= 0 {
		clr = uiColorDisabled
	}
	drawText(screen, name, face, balLeftX, y, clr)
	const barX, barW, barH = 184.0, 270.0, 16.0
	fillRect(screen, barX, y+4, barW, barH, balColorButton)
	fillRect(screen, barX, y+4, barW*ratio, barH, balColorBar)
	right := func(str string, x float64) {
		drawTextAligned(screen, str, face, x, y, clr, text.AlignEnd, text.AlignStart)
	}
	right(fmt.Sprintf("%d/%d", hp, maxHP), 610)
	right(fmt.Sprintf("%d％", percent(ratio)), 686)
	drawText(screen, extra, face, 720, y, balColorSub)
}

func ariNashi(on bool) string {
	if on {
		return "あり"
	}
	return "なし"
}

// percent は割合を%にする。少しでも残っていれば0%とは出さない。
func percent(ratio float64) int {
	if ratio > 0 && ratio < 0.01 {
		return 1
	}
	return int(ratio * 100)
}
