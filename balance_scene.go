package main

import (
	"errors"
	"fmt"
	"image/color"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"my-rpg/internal/statsheet"
)

// balView はお試しモードのどの画面を出しているか。シートのまちがいがある間は、
// どの画面でもその一覧が代わりに出る。
type balView int

const (
	balViewSetup   balView = iota // 条件を選ぶ
	balViewResult                 // 戦闘の結果
	balViewTweak                  // 能力を変える(仮の数値)
	balViewSkills                 // 敵の技
	balViewSim                    // 自動で戦う
	balViewDetail                 // 技ごとの内訳
	balViewParty                  // 味方の技
	balViewChanges                // 読み直して変わった数値
)

// BalanceScene はお試しモード(balance_mode.go)の画面。このファイルは条件を選ぶ
// 画面・戦闘の結果・シートのまちがいの一覧、ほかの画面は balance_views.go。
// スマホで押しやすいよう、操作はすべて大きめのボタンにしてある。
type BalanceScene struct {
	game  *Game
	setup balanceSetup
	view  balView
	speed int // 戦闘の速さ(balanceSpeedsの何番目か)

	// page は右の一覧で開いているページ(0=ボス、その後ザコ、最後がマップ)。
	page     int
	zones    []balanceZone
	zoneMaps int // zonesを作ったときに読み込みの済んでいたマップの数
	zonePage int

	tweakEnemy string // 「能力を変える」で選んだ敵
	tweakParty bool   // 「能力を変える」で、敵ではなく味方の数字を出しているか
	tweakWho   int    // 「能力を変える」で選んだ味方

	skillEnemy string // 「敵の技」で見ている敵
	skillPage  int

	partyWho      int  // 「味方の技」で見ている味方
	partyAll      bool // 1人か全員かを選べる技を、全員に使ったときの数を出すか
	partyCacheKey partyRowsKey
	partyCache    []partySkillRow

	sweep, prevSweep *balanceSweep
	sweepRunning     bool // 自動の戦闘を進めている途中か

	// changes は最後にシートを読んだとき変わった数値。olderFields は、その
	// ひとつ前に変わる前の数値(古い表が届いて元に戻ったのに気づくため)。
	changes     []string
	changesPage int
	changesFrom balView
	olderFields []statsheet.Field

	detailFrom balView     // 「内訳」を開いた画面
	detailSim  *balanceSim // 自動で戦った内訳なら、その結果
	detailSide tallySide
	detailPage int

	loading  bool // ボタンで読み直している間(戦えない)
	fetching bool // シートを取ってきている間(自動の確認も)
	loaded   chan balanceLoad
	loadedAt time.Time // 最後にシートを読めた時刻(まだならゼロ)
	status   string
	// reflected は、最後に読んだとき、直したものが届いたか。目立つ帯で出す。
	reflected bool

	// watching は、直したものがまだ届かないので、自動で確かめ続けているか。
	watching   bool
	checksLeft int
	nextCheck  time.Time

	badSheet []string // 最後に見つかった、シートのまちがい
	broken   bool     // 最後に読んだシートに、まちがいがあったか
	missing  []string // 最後に読めたシートの「まだできない効果」
	wentBack bool     // 最後に変わったとき、前の数値に戻ったか

	problems []string // 空でなければ、まちがいの一覧を出す
	// unsupported なら problems は読めたシートの「まだできない効果」の
	// 一覧。その効果は無いものとして、シートの数値で戦える。
	unsupported bool
	notice      string

	result, prevResult *balanceResult // 最後の戦闘と、その前の戦闘の結果
}

type balanceLoad struct {
	data *statsheet.Data
	err  error
}

func newBalanceScene(g *Game) *BalanceScene {
	s := &BalanceScene{game: g, setup: loadBalanceSetup(), loaded: make(chan balanceLoad, 1), page: 1}
	if len(s.setup.Enemies) == 0 {
		s.setup.addEnemy(EnemyDatabase[0].Name)
	} else if _, ok := bossIndexFromEnemyType(s.setup.Enemies[0]); ok {
		s.page = 0
	} else if s.setup.Zone != nil {
		s.page = len(s.pages())
	}
	s.loadHistory()
	s.reload()
	return s
}

func (s *BalanceScene) desiredBGM(transitionDuration float64) (string, float64) {
	return bgmTitle, transitionDuration
}

// reload はシートを裏で読み始める。
func (s *BalanceScene) reload() {
	if s.loading || s.sweepRunning {
		return
	}
	s.loading, s.watching, s.reflected = true, false, false
	s.problems, s.unsupported = nil, false
	s.notice = ""
	s.status = "シートを読み込み中..."
	s.fetch()
}

// fetch はシートを裏で取ってくる。もう取りに行っていれば、それを待つ。
func (s *BalanceScene) fetch() {
	if s.fetching {
		return
	}
	s.fetching = true
	loaded := s.loaded
	go func() {
		data, err := loadStatSheet()
		loaded <- balanceLoad{data, err}
	}()
}

// 直したものが届くまで5分ほどかかるので、その倍の間、自動で確かめる。
const (
	balWatchEvery  = 30 * time.Second
	balWatchChecks = 20
)

// watch は、直したものが届くまで自動で確かめ始める。確かめている間も戦える。
func (s *BalanceScene) watch() {
	s.watching, s.checksLeft = true, balWatchChecks
	s.nextCheck = time.Now().Add(balWatchEvery)
}

// checkSheet は、次に確かめる時刻になっていたらシートを取りに行く。戦っている間や
// ブラウザの別のタブを見ている間は呼ばれないので、戻ってきたときにすぐ確かめる。
func (s *BalanceScene) checkSheet(now time.Time) {
	if !s.watching || s.fetching || s.sweepRunning || now.Before(s.nextCheck) {
		return
	}
	s.checksLeft--
	s.nextCheck = now.Add(balWatchEvery)
	s.fetch()
}

// stillWaiting は、自動で確かめてもまだ届いていなかったとき。画面は変えない。
func (s *BalanceScene) stillWaiting() {
	if s.checksLeft <= 0 {
		s.watching = false
		s.status = time.Now().Format("15:04") + " 前と同じなので、自動の確認をやめました"
	}
}

func (s *BalanceScene) finishReload(l balanceLoad) {
	auto := s.watching && !s.loading
	s.loading, s.fetching = false, false
	if l.err != nil {
		s.finishFailedReload(l.err, auto)
		return
	}
	first, fixed := s.loadedAt.IsZero(), s.broken
	before := balanceTableFields()
	changed := applyStatSheet(l.data)
	now := balanceTableFields()
	s.loadedAt = time.Now()
	changed = changed || !slices.Equal(l.data.Unsupported, s.missing)
	if auto && !changed && !fixed {
		s.stillWaiting()
		return
	}
	s.broken, s.missing = false, l.data.Unsupported
	s.changes, s.changesPage = statsheet.Changes(before, now), 0
	back := false
	if len(s.changes) > 0 {
		// 戻った後にもう一度変わったなら、新しいほうの表が届いている。
		back = !s.wentBack && slices.Equal(now, s.olderFields)
		s.olderFields, s.wentBack = before, back
	}
	s.setup.normalize()
	s.setup.dropSameTweaks()
	s.reflected = fixed || changed && !first && !back
	s.watching = false
	clock := s.loadedAt.Format("15:04")
	switch {
	case s.reflected && len(s.changes) > 0:
		s.status = clock + " 反映されました! " + changesLine(s.changes)
	case s.reflected && fixed:
		s.status = clock + " 反映されました! まちがいが直りました"
	case s.reflected:
		s.status = clock + " 反映されました! (数値は同じです)"
	case back:
		s.status = clock + " 前の数値に戻りました。新しい数値を待っています"
		s.watch()
	case first && len(s.changes) > 0:
		s.status = clock + " 公開中と違う数値: " + changesLine(s.changes)
	case first:
		s.status = clock + "に読んだシートの数値です(公開中のものと同じです)"
	default:
		s.status = clock + " まだ前と同じです。反映されたら自動で出ます"
		s.watch()
	}
	s.problems, s.unsupported = l.data.Unsupported, len(l.data.Unsupported) > 0
}

// finishFailedReload は、シートを読めなかったとき。autoは、自動で確かめたときか。
func (s *BalanceScene) finishFailedReload(err error, auto bool) {
	lines := sheetProblemLines(err)
	_, inSheet := errors.AsType[statsheet.Problems](err) // シートのまちがいか(通信の失敗ではなく)
	same := inSheet && slices.Equal(lines, s.badSheet)
	if auto && (same || !inSheet) {
		s.stillWaiting()
		return
	}
	s.problems, s.unsupported = lines, false
	s.watching, s.reflected = false, false
	if inSheet {
		s.badSheet, s.broken = lines, true
	}
	switch {
	case same:
		s.status = "まだ前と同じです。直っていれば自動で出ます"
		s.watch()
	case s.loadedAt.IsZero():
		s.status = "シートを読めなかったので、公開中の数値です"
	default:
		s.status = "シートを読めなかったので、" + s.loadedAt.Format("15:04") + "に読んだ数値です"
	}
}

// cannotFight は、戦闘を始められないか。
func (s *BalanceScene) cannotFight() bool { return s.loading || len(s.setup.Enemies) == 0 }

// fight は戦闘を始める。
func (s *BalanceScene) fight() {
	if s.cannotFight() {
		return
	}
	if s.game.heavyAssetsErr != nil {
		s.notice = "画像を読み込めませんでした。ページを開き直してください"
		return
	}
	s.notice = ""
	s.setup.save()
	s.game.startBalanceBattle(s, s.setup.snapshot())
}

// showResult は終わった戦闘の結果を出す。
func (s *BalanceScene) showResult(r *balanceResult) {
	s.prevResult, s.result = s.result, r
	s.view = balViewResult
	s.saveHistory()
}

func (s *BalanceScene) Update(dt float64) Scene {
	if s.sweepRunning {
		if s.sweep.Sims.advance(time.Now().Add(balSimBudget)) {
			s.stopRunning()
		}
	} else { // 自動で戦っている途中で数値が変わらないように
		select {
		case l := <-s.loaded:
			s.finishReload(l)
			if s.reflected {
				s.game.Audio.PlaySEByKey("item_get")
			}
		default:
		}
		s.checkSheet(time.Now())
	}

	pressBalanceButton(s.game, s.buttons(), len(s.problems) == 0)
	return s
}

// pressBalanceButton は、押されたボタンを動かす。enterなら、目立たせたボタンはEnterキーでも
// 押せる。
func pressBalanceButton(g *Game, buttons []balanceButton, enter bool) {
	rects := make([]tapRect, len(buttons))
	for i, b := range buttons {
		rects[i] = b.rect
	}
	if i, ok := hitTestTapRects(rects); ok {
		if b := buttons[i]; b.disabled {
			g.Audio.PlaySEByKey("error")
		} else {
			g.Audio.PlaySEByKey("decide")
			b.action()
		}
		return
	}
	if enter && inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		if i := slices.IndexFunc(buttons, func(b balanceButton) bool { return b.strong && !b.disabled }); i >= 0 {
			buttons[i].action()
		}
	}
}

// balanceButton は押せる四角。画面を描くときと押されたかを調べるときに、
// 同じbuttons()の結果を使う。
type balanceButton struct {
	rect     tapRect
	label    string
	sub      string                                     // 2行目
	stats    []string                                   // 空でなければ、labelを左に寄せて能力表の列に並べる
	draw     func(screen *ebiten.Image, fg color.Color) // nilでなければ、字の代わりに中身を描く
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

	balTitleY = 6.0  // 題と、読んだシートの時刻
	balHintY  = 34.0 // その画面の説明

	balReflectedH = 30.0 // 「反映されました」の帯の高さ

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
	balZoneRows = 6 // マップの一覧の行数

	balHalfW  = 460.0
	balHalfX2 = gameWidth - balLeftX - balHalfW

	balResultY    = 140.0
	balResultRowH = 34.0
	balProblemY   = 72.0
	balProblemH   = 28.0
)

// balStatTable は能力表1つ分の列。数値は列の右端にそろえる。
type balStatTable struct {
	nameX, nameW, colW float64 // nameXは、名前を右にずらす幅
	labels             []string
}

// 敵にはMPも運も無いので、味方より2列少ない。列の位置は、右端から味方とそろえる。
// どちらも4桁まで隣にくっつかない。敵の名前の左には、外すための「×」が入る。
var (
	balPartyTable = balStatTable{0, 80, 60, []string{"HP", "MP", "攻撃", "魔法", "防御", "魔防", "速さ", "運"}}
	balEnemyTable = balStatTable{32, 200, 60, []string{"HP", "攻撃", "魔法", "防御", "魔防", "速さ"}}
)

// colX は列iの右端。
func (t *balStatTable) colX(i int) float64 { return balLeftX + t.nameW + float64(i+1)*t.colW }

var (
	// お試しモードだけの意味の色。どれもゲームの色から作る。
	balColorStrong    = dimColor(uiColorDanger, uiDownedScale) // 目立たせるボタンの地
	balColorReflected = dimColor(uiColorHP, uiDownedScale)     // 「反映されました」の帯

	balColorUp   = uiColorMP // 前回より上がった・下がった数字
	balColorDown = popColorCrit
)

var balReloadRect = tapRect{780, 8, 164, 48}

// bottomRect は、画面の下に並べるn個のボタンのi番目の場所。
func bottomRect(i, n int) tapRect {
	const w = gameWidth - balLeftX*2
	cell := (w - balGridGap*float64(n-1)) / float64(n)
	return tapRect{balLeftX + float64(i)*(cell+balGridGap), balFightY, cell, balFightH}
}

// open は画面vを開くボタンの動き。
func (s *BalanceScene) open(v balView) func() {
	return func() {
		s.notice = ""
		s.view = v
	}
}

func (s *BalanceScene) buttons() []balanceButton {
	reload := balanceButton{
		rect: balReloadRect, label: "シートを読み直す", disabled: s.loading || s.sweepRunning, action: s.reload,
	}
	left := tapRect{balLeftX, balFightY, balHalfW, balFightH}
	right := tapRect{balHalfX2, balFightY, balHalfW, balFightH}
	if len(s.problems) > 0 {
		cont := "直さずに続ける"
		if s.unsupported {
			cont = "効果なしで続ける"
		}
		return []balanceButton{
			{rect: left, label: "直したので読み直す", strong: true, disabled: s.loading, action: s.reload},
			{rect: right, label: cont, action: func() { s.problems, s.unsupported = nil, false }},
		}
	}
	var out []balanceButton
	switch s.view {
	case balViewResult:
		out = s.resultButtons()
	case balViewTweak:
		out = s.tweakButtons()
	case balViewSkills:
		out = s.skillButtons()
	case balViewSim:
		out = s.simButtons()
	case balViewDetail:
		out = s.detailButtons()
	case balViewParty:
		out = s.partyButtons()
	case balViewChanges:
		out = s.changesButtons()
	default:
		out = s.setupButtons()
	}
	if s.showsChangesButton() {
		out = append(out, balanceButton{rect: balChangesRect, label: "全部見る", action: s.openChanges})
	}
	return append([]balanceButton{reload}, out...)
}

func (s *BalanceScene) resultButtons() []balanceButton {
	return []balanceButton{
		{rect: bottomRect(0, 3), label: "もう一度", strong: true, disabled: s.cannotFight(), action: s.fight},
		{rect: bottomRect(1, 3), label: "技ごとの内訳", action: s.openDetail},
		{rect: bottomRect(2, 3), label: "条件の画面へ", action: s.open(balViewSetup)},
	}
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
	for lv := 1; lv <= MaxSkillLevel; lv++ {
		add(balanceButton{
			rect: tapRect{balControlX + float64(lv-1)*balStepW, balRow2Y, balStepW - balGridGap, balRowH}, label: fmt.Sprint(lv),
			selected: s.setup.SkillLv == lv, action: func() { s.setup.SkillLv = lv },
		})
	}
	add(balanceButton{
		rect: tapRect{balLeftX + balLeftW - balToggleW, balRow2Y, balToggleW, balRowH}, label: "ゲージ " + ariNashi(s.setup.Gauge),
		selected: s.setup.Gauge, action: func() { s.setup.Gauge = !s.setup.Gauge },
	})

	for i, name := range s.setup.Enemies {
		e, _ := s.setup.enemyStats(name)
		add(balanceButton{
			rect:  tapRect{balLeftX, balEnemyY + float64(i)*(balEnemyH+balEnemyGap), balLeftW, balEnemyH},
			label: e.Name,
			stats: []string{fmt.Sprint(e.HP), fmt.Sprint(e.PhysAtk), fmt.Sprint(e.MagicAtk),
				fmt.Sprint(e.PhysDef), fmt.Sprint(e.MagicDef), fmt.Sprint(e.Spd)},
			action: func() { s.setup.removeEnemy(i) },
		})
	}
	menuW := (balLeftW - balGridGap*3) / 4
	for i, b := range []balanceButton{
		{label: "戦う", strong: true, disabled: s.cannotFight(), action: s.fight},
		{label: "自動で戦う", action: s.open(balViewSim)},
		{label: "技のダメージ", selected: s.setup.FirstSkill != "", action: s.openSkills},
		{label: "能力を変える", selected: s.setup.tweaked(), action: s.open(balViewTweak)},
	} {
		b.rect = tapRect{balLeftX + float64(i)*(menuW+balGridGap), balFightY, menuW, balFightH}
		add(b)
	}

	pages := s.pages()
	s.page = max(0, min(s.page, len(pages)))
	tabW := (balRightW - balGridGap*float64(len(pages))) / float64(len(pages)+1)
	for i := range len(pages) + 1 {
		label := enemyPageLabel(i)
		if i == len(pages) {
			label = "マップ"
		}
		add(balanceButton{
			rect: tapRect{balRightX + float64(i)*(tabW+balGridGap), balRow1Y, tabW, balRowH}, label: label,
			selected: s.page == i, action: func() { s.page = i },
		})
	}
	if s.page == len(pages) {
		return append(out, s.zoneButtons()...)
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
			label: e.Name, sub: fmt.Sprintf("HP%d", e.HP),
			selected: s.setup.Zone == nil && slices.Contains(s.setup.Enemies, name),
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

// zoneButtons はマップの「敵が出る場所」の一覧。入りきらなければ、最後の行が
// 次のページへのボタンになる。
func (s *BalanceScene) zoneButtons() []balanceButton {
	s.refreshZones()
	perPage := balZoneRows
	if len(s.zones) > balZoneRows {
		perPage--
	}
	rowH := (balFightY + balFightH - balRow2Y - balGridGap*(balZoneRows-1)) / balZoneRows
	rect := func(row int) tapRect {
		return tapRect{balRightX, balRow2Y + float64(row)*(rowH+balGridGap), balRightW, rowH}
	}
	face := s.game.FontFace(balFont)
	out := addNextPage(nil, rect(balZoneRows-1), &s.zonePage, pageCount(len(s.zones), perPage))
	for row, z := range s.zones[s.zonePage*perPage : min((s.zonePage+1)*perPage, len(s.zones))] {
		out = append(out, balanceButton{
			rect:     rect(row),
			label:    fitText(z.Place+" "+z.countLabel(), face, balRightW-16),
			sub:      fitText(strings.Join(z.Names, "・"), face, balRightW-16),
			selected: s.setup.Zone != nil && s.setup.Zone.Key == z.Key,
			disabled: len(z.candidates()) == 0,
			action:   func() { s.setup.setZone(z) },
		})
	}
	return out
}

// refreshZones は、マップの読み込みが進んでいたら一覧を作り直す。
func (s *BalanceScene) refreshZones() {
	if n := loadedTiledMapCount(); n != s.zoneMaps || s.zones == nil {
		s.zoneMaps, s.zones = n, findBalanceZones()
	}
}

// fitText は、幅maxWに入らない字を「…」で終わらせる。
func fitText(s string, face text.Face, maxW float64) string {
	if text.Advance(s, face) <= maxW {
		return s
	}
	r := []rune(s)
	n := sort.Search(len(r), func(n int) bool { return text.Advance(string(r[:n+1])+"…", face) > maxW })
	return string(r[:n]) + "…"
}

// enemyPageLabel は pages のi番目のページの名前。
func enemyPageLabel(i int) string {
	if i == 0 {
		return "ボス"
	}
	return fmt.Sprintf("ザコ%d", i)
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

// balTitle は、まちがいが無いときの題。
const balTitle = "お試しモード"

// balStatusX は、題の右に出す、読んだシートの時刻の左端。
func balStatusX(title string, face text.Face) float64 {
	return balLeftX + text.Advance(title, face) + 24
}

// showsReflected は、直したものが届いた知らせの帯を出すか。
func (s *BalanceScene) showsReflected() bool {
	return s.reflected && s.notice == "" && len(s.problems) == 0
}

// hint は、2行目に出す、開いている画面の説明。
func (s *BalanceScene) hint() (string, color.Color) {
	party := fmt.Sprintf("味方 Lv%d 技%d  ", s.setup.Level, s.setup.SkillLv)
	switch s.view {
	case balViewSetup:
		line, short := s.setup.spLine()
		if short {
			return line, uiColorDanger
		}
		return line, uiColorText
	case balViewResult:
		return s.result.Setup.summary(), uiColorText
	case balViewTweak:
		return s.tweakHint(), uiColorText
	case balViewSkills:
		return party + "技を押すと、敵が最初に使う技になります", uiColorText
	case balViewParty:
		return party + "枠のある技は、押すと1人と全員が変わります", uiColorText
	case balViewSim:
		if s.sweepRows() != nil {
			return "行を押すと、そのレベルの内訳が出ます", uiColorText
		}
	case balViewDetail:
		if m := s.detailSim; m != nil {
			return fmt.Sprintf("Lv%dで%d回戦った、1戦の平均です", m.setup.Level, m.done), uiColorText
		}
		return "自分で戦った1回分です", uiColorText
	}
	return "", uiColorText
}

// hintW は、説明に使える幅。
func (s *BalanceScene) hintW() float64 {
	if s.showsChangesButton() {
		return balChangesRect.x - balGridGap - balLeftX
	}
	return balReloadRect.x - balGridGap - balLeftX
}

func (s *BalanceScene) Draw(screen *ebiten.Image) {
	screen.Fill(uiColorBackdrop)
	face := s.game.FontFace(balFont)

	title, titleColor := balTitle, uiColorSelect
	switch {
	case s.unsupported:
		title, titleColor = "ゲームがまだできない効果があります", uiColorDanger
	case len(s.problems) > 0:
		title, titleColor = "シートを読めませんでした", uiColorDanger
	}
	sub := s.status
	if s.notice != "" {
		sub = s.notice
	}
	statusEnd := balReloadRect.x - balGridGap
	if len(s.problems) > 0 { // 「シートを読み直す」が無い
		statusEnd = gameWidth - balLeftX
	}
	drawBalanceHead(screen, face, title, titleColor, sub, statusEnd, s.showsReflected())
	if len(s.problems) == 0 {
		hint, clr := s.hint()
		drawText(screen, fitText(hint, face, s.hintW()), face, balLeftX, balHintY, clr)
	}

	switch {
	case len(s.problems) > 0:
		drawBalanceProblems(screen, face, s.problems)
	case s.view == balViewResult:
		s.drawResult(screen)
	case s.view == balViewTweak:
		s.drawTweak(screen)
	case s.view == balViewSkills:
		s.drawSkills(screen)
	case s.view == balViewSim:
		s.drawSim(screen)
	case s.view == balViewDetail:
		s.drawDetail(screen)
	case s.view == balViewParty:
		s.drawPartySkills(screen)
	case s.view == balViewChanges:
		s.drawChanges(screen)
	default:
		s.drawSetup(screen)
	}
	for _, b := range s.buttons() {
		drawBalanceButton(screen, face, b)
	}
}

// drawBalanceHead は、いちばん上の行に、題とその右のstatusを描く。endはstatusの右端。
// reflectedなら、題の代わりに、statusを緑の帯で出す。
func drawBalanceHead(screen *ebiten.Image, face text.Face, title string, titleColor color.Color, status string, end float64, reflected bool) {
	x := balStatusX(title, face)
	if reflected {
		title, x = "", balLeftX
		fillRect(screen, 0, 0, end, balReflectedH, balColorReflected)
	}
	drawText(screen, title, face, balLeftX, balTitleY, titleColor)
	drawText(screen, fitText(status, face, end-x), face, x, balTitleY, uiColorText)
}

func drawBalanceButton(screen *ebiten.Image, face text.Face, b balanceButton) {
	drawUIBox(screen, b.rect, b.selected)
	if b.strong && !b.disabled {
		fillRect(screen, b.rect.x+2, b.rect.y+2, b.rect.w-4, b.rect.h-4, balColorStrong)
	}
	fg := keyHintColor(b.selected, !b.disabled)
	cx, cy := b.rect.x+b.rect.w/2, b.rect.y+b.rect.h/2
	switch {
	case b.draw != nil:
		b.draw(screen, fg)
		return
	case b.stats != nil:
		y := cy - balFont/2
		drawStatRow(screen, face, &balEnemyTable, b.label, b.stats, y, fg)
		drawText(screen, "×", face, b.rect.x+10, y, fg)
		return
	case b.sub != "":
		drawTextAligned(screen, b.sub, face, cx, cy+balLineH/2, fg, text.AlignCenter, text.AlignCenter)
		cy -= balLineH / 2
	}
	drawTextAligned(screen, b.label, face, cx, cy, fg, text.AlignCenter, text.AlignCenter)
}

// drawStatRow は能力表の1行を描く。数値は右にそろえる。
func drawStatRow(screen *ebiten.Image, face text.Face, t *balStatTable, name string, stats []string, y float64, clr color.Color) {
	drawText(screen, name, face, balLeftX+t.nameX, y, clr)
	for i, v := range stats {
		drawTextAligned(screen, v, face, t.colX(i), y, clr, text.AlignEnd, text.AlignStart)
	}
}

const balZakoHead = "このLvまでに"

func (s *BalanceScene) drawSetup(screen *ebiten.Image) {
	g := s.game
	face := g.FontFace(balFont)
	const rowTextY = (balRowH - balFont) / 2
	drawText(screen, "レベル", face, balLeftX, balRow1Y+rowTextY, uiColorText)
	drawText(screen, "技のレベル", face, balLeftX, balRow2Y+rowTextY, uiColorText)
	drawTextAligned(screen, fmt.Sprint(s.setup.Level), g.FontFace(balFontBig), balControlX+2*balStepW+(balStepW-balGridGap)/2, balRow1Y+balRowH/2, uiColorSelect, text.AlignCenter, text.AlignCenter)

	if line := s.setup.zakoLine(); line != "" { // レベルのボタンの右の、空いている所
		for i, l := range []string{balZakoHead, line} {
			drawTextAligned(screen, l, face, balLeftX+balLeftW, balRow1Y+1+float64(i)*22, uiColorText, text.AlignEnd, text.AlignStart)
		}
	}

	// 味方の能力。技を上げた分も足した、戦闘で実際に使う値を出す。
	drawStatRow(screen, face, &balPartyTable, "", balPartyTable.labels, balTableY, uiColorText)
	for i := range partySize {
		st := s.setup.partyStats(i)
		var cells []string
		for _, v := range []int{st.HP, st.MP, st.PhysAtk, st.MagicAtk, st.PhysDef, st.MagicDef, st.Spd, st.Luck} {
			cells = append(cells, fmt.Sprint(v))
		}
		drawStatRow(screen, face, &balPartyTable, PlayerNames[i], cells, balTableY+float64(i+1)*balLineH, uiColorText)
	}

	// マップの一覧は、マップを読み込むまで空。
	s.refreshZones()
	if s.page == len(s.pages()) && len(s.zones) == 0 {
		drawText(screen, "マップを読み込み中...", face, balRightX, balRow2Y+rowTextY, uiColorText)
	}

	if len(s.setup.Enemies) == 0 {
		drawText(screen, "右の一覧から、戦う相手を選んでください", face, balLeftX, balLineupY, uiColorText)
		return
	}
	label := fmt.Sprintf("戦う相手 %d/%d", len(s.setup.Enemies), maxEnemies)
	if s.setup.Zone != nil {
		label = "この中の" + s.setup.Zone.countLabel()
	}
	drawText(screen, label, face, balLeftX, balLineupY, uiColorText)
	drawStatRow(screen, face, &balEnemyTable, "", balEnemyTable.labels, balLineupY, uiColorText)
}

// drawBalanceProblems は、シートのまちがいの一覧を描く。
func drawBalanceProblems(screen *ebiten.Image, face text.Face, problems []string) {
	for i, l := range problemLines(problems, face) {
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
	clr := color.Color(uiColorSelect)
	switch r.Outcome {
	case balanceLost:
		clr = uiColorDanger
	case balanceFled:
		clr = uiColorText
	}
	drawText(screen, outcomeLabel(r.Outcome), g.FontFace(balFontBig*4/3), balLeftX, 72, clr)

	face := g.FontFace(balFont)
	drawText(screen, "時間 "+minSec(r.Seconds), face, 184, 70, uiColorText)
	drawText(screen, fmt.Sprintf("味方全体の残りHP %d％", percent(r.PartyHPRatio)), face, 184, 98, uiColorText)

	// 前の戦闘の割合を右端に並べる。敵は、同じ顔ぶれのときだけ。
	prev := s.prevResult
	before := func(hp, maxHP int, y float64) {
		drawTextAligned(screen, fmt.Sprintf("前回 %d％", percent(float64(hp)/float64(max(maxHP, 1)))), face,
			gameWidth-balLeftX, y, uiColorText, text.AlignEnd, text.AlignStart)
	}
	y := balResultY
	for i := range partySize {
		s.drawResultRow(screen, y, PlayerNames[i], r.HP[i], r.MaxHP[i], fmt.Sprintf("MP %d/%d", r.MP[i], r.MaxMP[i]))
		if prev != nil {
			before(prev.HP[i], prev.MaxHP[i], y)
		}
		y += balResultRowH
	}
	y += 12
	for i, name := range r.EnemyNames {
		s.drawResultRow(screen, y, name, r.EnemyHP[i], r.EnemyMaxHP[i], "")
		if prev != nil && slices.Equal(prev.EnemyNames, r.EnemyNames) {
			before(prev.EnemyHP[i], prev.EnemyMaxHP[i], y)
		}
		y += balResultRowH
	}
	if prev != nil {
		line := fmt.Sprintf("前回 %s %s 残りHP %d％  %s", outcomeLabel(prev.Outcome), minSec(prev.Seconds), percent(prev.PartyHPRatio), prev.Setup.summary())
		drawText(screen, fitText(line, face, gameWidth-balLeftX*2), face, balLeftX, 452, uiColorText)
	}
}

func outcomeLabel(outcome int) string {
	return [...]string{balanceWon: "勝ち", balanceLost: "負け", balanceFled: "逃げた"}[outcome]
}

func minSec(seconds float64) string {
	sec := int(seconds)
	return fmt.Sprintf("%d分%02d秒", sec/60, sec%60)
}

func (s *BalanceScene) drawResultRow(screen *ebiten.Image, y float64, name string, hp, maxHP int, extra string) {
	face := s.game.FontFace(balFont)
	ratio := 0.0
	if maxHP > 0 {
		ratio = max(0, float64(hp)/float64(maxHP))
	}
	clr := keyHintColor(false, hp > 0)
	drawText(screen, name, face, balLeftX, y, clr)
	const barX, barW, barH = 184.0, 270.0, 16.0
	fillRect(screen, barX, y+4, barW, barH, uiColorBarEmpty)
	fillRect(screen, barX, y+4, barW*ratio, barH, uiColorHP)
	right := func(str string, x float64) {
		drawTextAligned(screen, str, face, x, y, clr, text.AlignEnd, text.AlignStart)
	}
	right(fmt.Sprintf("%d/%d", hp, maxHP), 610)
	right(fmt.Sprintf("%d％", percent(ratio)), 686)
	drawText(screen, extra, face, 720, y, uiColorText)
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
	return int(ratio*100 + 1e-6) // 0.29*100 は 28.999…になる
}
