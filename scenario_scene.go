package main

import (
	"errors"
	"image/color"
	"reflect"
	"slices"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"my-rpg/internal/storysheet"
)

// ScenarioScene はシナリオのお試しモード(scenario_mode.go)の、会話の一覧の画面。
// 会話を押すと、最初から流れる(scenarioPlay)。
type ScenarioScene struct {
	game   *Game
	tabs   []scenarioTab
	tab    int    // 開いているタブ
	played string // 最後に流した会話

	tabPage, talkPage int

	loading   bool
	loaded    chan scenarioLoad
	loadedAt  time.Time // 最後にシートを読めた時刻(まだならゼロ)
	status    string
	reflected bool // 最後に読んだとき、直したものが届いたか。目立つ帯で出す
	problems  []string
	broken    bool // problems は、シートのまちがいか(通信の失敗ではなく)
}

type scenarioLoad struct {
	tabs []*storysheet.Tab
	err  error
}

func newScenarioScene(g *Game) *ScenarioScene {
	s := &ScenarioScene{game: g, loaded: make(chan scenarioLoad, 1)}
	// 読み終わるまでの間も、タブの名前だけは出しておく。
	sources, _ := storysheet.ParseConfig(scenarioSheetConfig)
	for _, src := range sources {
		s.tabs = append(s.tabs, scenarioTab{name: src.Name})
	}
	s.reload()
	return s
}

func (s *ScenarioScene) desiredBGM(transitionDuration float64) (string, float64) {
	return bgmTitle, transitionDuration
}

// reload はシートを裏で読み始める。
func (s *ScenarioScene) reload() {
	if s.loading {
		return
	}
	s.loading, s.reflected, s.problems = true, false, nil
	s.status = "シートを読み込み中..."
	go func() {
		tabs, err := loadScenarioSheet()
		s.loaded <- scenarioLoad{tabs, err}
	}()
}

func (s *ScenarioScene) finishReload(l scenarioLoad) {
	s.loading = false
	problems, inSheet := errors.AsType[storysheet.Problems](l.err)
	if l.err != nil && !inSheet { // 通信の失敗。前に読んだ会話のまま
		s.problems, s.broken = []string{l.err.Error()}, false
		s.status = "通信できるところで、もう一度読み直してください"
		return
	}
	var tabs []scenarioTab
	for _, tab := range l.tabs {
		tabs = append(tabs, newScenarioTab(tab, s.game.FontFace(msgFontSize)))
	}
	first, changed := s.loadedAt.IsZero(), s.broken || !reflect.DeepEqual(tabs, s.tabs)
	s.tabs, s.problems, s.broken, s.loadedAt = tabs, problems, inSheet, time.Now()
	s.reflected = changed && !first && !inSheet
	s.status = s.loadedAt.Format("15:04")
	switch {
	case inSheet:
		s.status += " 続けると、まちがいのある行だけ抜けます"
	case first:
		s.status += "に読みました"
	case changed:
		s.status += " 反映されました!"
	default:
		s.status += " 前と同じです"
	}
}

func (s *ScenarioScene) Update(dt float64) Scene {
	select {
	case l := <-s.loaded:
		s.finishReload(l)
		if s.reflected {
			s.game.Audio.PlaySEByKey("item_get")
		}
	default:
	}
	pressBalanceButton(s.game, s.buttons(), false)
	return s
}

// canPlay は、会話の画面に使う画像の読み込みが済んでいるか。
func (s *ScenarioScene) canPlay() bool { return s.game.assetTierReady(assetTierField) }

// play は会話tを最初から流す。
func (s *ScenarioScene) play(t scenarioTalk) {
	s.played = t.label()
	mapPath, spawn, x, y := scenarioStage(t)
	s.game.ChangeScenePrepared(scenePrep{tier: assetTierField, mapPath: mapPath}, func() Scene {
		field, err := NewRoomScene(s.game, mapPath, x, y, spawn, 0)
		if err != nil {
			s.status = err.Error()
			return nil
		}
		field.mapNameBannerActive = false
		field.startDialogue(withoutBattles(t.talk))
		return &scenarioPlay{scene: s, field: field}
	}, fadeTimeDoor)
}

const (
	scenarioRows  = 9 // 一覧の行数
	scenarioRowH  = (balFightY + balFightH - balRow1Y - balGridGap*(scenarioRows-1)) / scenarioRows
	scenarioTabW  = 176.0
	scenarioTalkX = balLeftX + scenarioTabW + balGridGap*2
	scenarioTalkW = gameWidth - balLeftX - scenarioTalkX

	// 会話のボタンの中の、名前・いつ流れるか・最初のセリフの左端。
	scenarioNameX  = 12.0
	scenarioPhaseX = 180.0
	scenarioFirstX = 300.0
)

// appendScenarioList は、縦に並ぶn個のボタンをoutに足す。入りきらなければ、最後の行が
// 次のページへのボタンになる。
func appendScenarioList(out []balanceButton, x, w float64, page *int, n int, button func(i int, r tapRect) balanceButton) []balanceButton {
	rect := func(row int) tapRect {
		return tapRect{x, balRow1Y + float64(row)*(scenarioRowH+balGridGap), w, scenarioRowH}
	}
	per := scenarioRows
	if n > per {
		per--
	}
	out = addNextPage(out, rect(scenarioRows-1), page, pageCount(n, per))
	for row := range min(per, n-*page*per) {
		out = append(out, button(*page*per+row, rect(row)))
	}
	return out
}

// buttons は、左のタブと、右の会話の一覧。
func (s *ScenarioScene) buttons() []balanceButton {
	if len(s.problems) > 0 {
		return []balanceButton{
			{rect: bottomRect(0, 2), label: "直したので読み直す", strong: true, action: s.reload},
			{rect: bottomRect(1, 2), label: "直さずに続ける", action: func() { s.problems = nil }},
		}
	}
	out := []balanceButton{{rect: balReloadRect, label: "シートを読み直す", disabled: s.loading, action: s.reload}}
	out = appendScenarioList(out, balLeftX, scenarioTabW, &s.tabPage, len(s.tabs), func(i int, r tapRect) balanceButton {
		return balanceButton{
			rect: r, label: fitText(s.tabs[i].name, s.game.FontFace(balFont), r.w-16),
			selected: i == s.tab, action: func() { s.tab, s.talkPage = i, 0 },
		}
	})
	talks := s.tabs[s.tab].talks
	return appendScenarioList(out, scenarioTalkX, scenarioTalkW, &s.talkPage, len(talks), func(i int, r tapRect) balanceButton {
		t := talks[i]
		return balanceButton{
			rect: r, label: t.label(), selected: t.label() == s.played, disabled: !s.canPlay(), action: func() { s.play(t) },
			draw: func(screen *ebiten.Image, fg color.Color) { s.drawTalk(screen, r, t, fg) },
		}
	})
}

func (s *ScenarioScene) drawTalk(screen *ebiten.Image, r tapRect, t scenarioTalk, fg color.Color) {
	face := s.game.FontFace(balFont)
	y := r.y + (r.h-balFont)/2
	drawText(screen, fitText(t.name, face, scenarioPhaseX-scenarioNameX-8), face, r.x+scenarioNameX, y, fg)
	drawText(screen, t.phase, face, r.x+scenarioPhaseX, y, fg)
	if i := slices.IndexFunc(t.talk.Commands, func(c EventCommand) bool { return c.Speaker != systemSpeaker }); i >= 0 {
		drawText(screen, fitText(t.talk.Commands[i].Text, face, r.w-scenarioFirstX-scenarioNameX), face, r.x+scenarioFirstX, y, fg)
	}
}

// hint は、2行目に出す説明。
func (s *ScenarioScene) hint() (string, color.Color) {
	tab := s.tabs[s.tab]
	switch {
	case s.game.heavyAssetsErr != nil:
		return "画像を読み込めませんでした。ページを開き直してください", uiColorDanger
	case !s.canPlay():
		return "画像を読み込み中...", uiColorText
	case tab.missing:
		return tab.note, uiColorDanger
	case tab.note != "":
		return tab.note, uiColorText
	}
	return "会話を押すと始まります", uiColorText
}

func (s *ScenarioScene) Draw(screen *ebiten.Image) {
	screen.Fill(uiColorBackdrop)
	face := s.game.FontFace(balFont)
	if len(s.problems) > 0 {
		title := "シートを読めませんでした"
		if s.broken {
			title = "シートにまちがいがあります"
		}
		drawBalanceHead(screen, face, title, uiColorDanger, s.status, gameWidth-balLeftX, false)
		drawBalanceProblems(screen, face, s.problems)
	} else {
		end := balReloadRect.x - balGridGap
		drawBalanceHead(screen, face, "シナリオ", uiColorSelect, s.status, end, s.reflected)
		hint, clr := s.hint()
		drawText(screen, fitText(hint, face, end-balLeftX), face, balLeftX, balHintY, clr)
	}
	for _, b := range s.buttons() {
		drawBalanceButton(screen, face, b)
	}
}

// scenarioPlay は会話を流している画面。会話は本編の FieldScene が動かす。歩く・自動で
// 保存するなど、会話のほかの動きは呼ばない。
type scenarioPlay struct {
	scene *ScenarioScene
	field *FieldScene
}

func (p *scenarioPlay) desiredBGM(transitionDuration float64) (string, float64) {
	return p.field.desiredBGM(transitionDuration)
}

// canQuit は「やめる」を出すか。ログと確認の窓には、それぞれの閉じ方がある。
func (p *scenarioPlay) canQuit() bool { return !p.field.isLogActive && !p.field.msgSkipConfirm }

func (p *scenarioPlay) Update(dt float64) Scene {
	f := p.field
	switch {
	case !f.isMsgActive:
		return p.scene
	case p.canQuit() && balQuitRect.justPressed(0):
		p.scene.game.Audio.PlaySEByKey("decide")
		return p.scene
	}
	f.tileAnimMs += dt * 1000
	if f.isLogActive {
		f.updateMessageLog(dt)
	} else {
		f.tickMessage()
		f.updateMessage(dt)
	}
	return p
}

func (p *scenarioPlay) Draw(screen *ebiten.Image) {
	if !p.field.isMsgActive { // 終わって一覧へ戻るところ。歩くときのボタンは出さない
		p.field.drawBackdrop(screen)
		return
	}
	p.field.Draw(screen)
	if p.canQuit() {
		drawBalanceButton(screen, p.scene.game.FontFace(balFont), balanceButton{rect: balQuitRect, label: "やめる"})
	}
}
