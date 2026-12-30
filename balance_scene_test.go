package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// checkBalanceButtons は、今の画面のボタンの字がはみ出さず、ボタンどうしが
// 重ならず、画面に収まることを確かめる。
func checkBalanceButtons(t *testing.T, name string, s *BalanceScene) {
	t.Helper()
	checkButtonsFit(t, name, s.game, s.buttons())
}

func checkButtonsFit(t *testing.T, name string, g *Game, buttons []balanceButton) {
	t.Helper()
	face := g.FontFace(balFont)
	for i, b := range buttons {
		r := b.rect
		if r.x < 0 || r.y < 0 || r.x+r.w > gameWidth || r.y+r.h > gameHeight {
			t.Errorf("%s: 「%s」が画面の外に出る", name, b.label)
		}
		width := max(text.Advance(b.label, face), text.Advance(b.sub, face))
		if b.stats != nil || b.draw != nil {
			width = 0 // 列の幅はTestBalanceStatColumnsFitとTestBalanceViewsFitで見る
		}
		if width > r.w-8 {
			t.Errorf("%s: 「%s」の字がはみ出す(字%.0f, ボタン%.0f)", name, b.label, width, r.w)
		}
		for _, o := range buttons[i+1:] {
			if tapRectsOverlap(r, o.rect) {
				t.Errorf("%s: 「%s」と「%s」が重なる", name, b.label, o.label)
			}
		}
	}
}

// どのページでも、ボタンの字がボタンからはみ出さず、ボタンどうしが重ならず、
// 画面に収まる。
func TestBalanceButtonsFit(t *testing.T) {
	g := gameWithFont(t)

	s := &BalanceScene{game: g, setup: balanceSetup{Level: 50, SkillLv: 1}}
	for range maxEnemies {
		s.setup.addEnemy("ジャイアントバット1")
	}
	if len(s.setup.Enemies) != maxEnemies {
		t.Fatal("相手を選べていない")
	}
	for page := range s.pages() {
		s.page = page
		checkBalanceButtons(t, fmt.Sprintf("条件の画面(ページ%d)", page), s)
	}
	s.showResult(&balanceResult{})
	checkBalanceButtons(t, "結果の画面", s)
	s.problems = []string{"まちがい"}
	checkBalanceButtons(t, "まちがいの画面", s)
}

// 能力表は、いちばん長い名前と4桁の数値でも隣の列にくっつかない(ボス1の
// 防御と魔防は4桁)。
func TestBalanceStatColumnsFit(t *testing.T) {
	face := gameWithFont(t).FontFace(balFont)
	names := map[*balStatTable][]string{&balPartyTable: PlayerNames[:], &balEnemyTable: {"戦う相手 4/4", "この中の1〜4体"}}
	for _, e := range EnemyDatabase {
		names[&balEnemyTable] = append(names[&balEnemyTable], e.Name)
	}
	names[&balEnemyTable] = append(names[&balEnemyTable], BossNames[:]...)
	for table, list := range names {
		for _, label := range table.labels {
			if w := text.Advance(label, face); w > table.colW-6 {
				t.Errorf("「%s」の幅%.0fは列の幅%vに入らない", label, w, table.colW)
			}
		}
		for _, name := range list {
			if end := balLeftX + table.nameX + text.Advance(name, face); end > table.colX(0)-text.Advance("9999", face) {
				t.Errorf("「%s」がHPの数値に重なる", name)
			}
		}
	}
	party, enemy := balPartyTable.colX(len(balPartyTable.labels)-1), balEnemyTable.colX(len(balEnemyTable.labels)-1)
	if party != enemy || party > balLeftX+balLeftW-6 {
		t.Errorf("能力表の右端がそろっていないか、はみ出す(味方%v, 敵%v)", party, enemy)
	}
	if end := balLeftX + 10 + text.Advance("×", face); end > balLeftX+balEnemyTable.nameX {
		t.Errorf("「×」が敵の名前に重なる(%.0f)", end)
	}
}

// 画面の上の説明は、右上のボタンにかからない。
func TestBalanceStatusFits(t *testing.T) {
	keepStatTables(t)
	g := gameWithFont(t)
	face := g.FontFace(balFont)
	s := &BalanceScene{game: g, setup: balanceSetup{Level: 1, SkillLv: 1}}
	limit := balReloadRect.x - balGridGap - balStatusX(balTitle, face)
	check := func() {
		t.Helper()
		if w := text.Advance(s.status, face); w > limit {
			t.Errorf("「%s」が長すぎる(%.0f > %.0f)", s.status, w, limit)
		}
	}
	d := builtinSheet()
	s.finishReload(balanceLoad{err: errors.New("offline")})
	check()
	s.finishReload(balanceLoad{data: d})
	check()
	s.finishReload(balanceLoad{data: d})
	check()
	if !strings.Contains(s.status, "前と同じ") {
		t.Errorf("status = %q", s.status)
	}
	d.Enemies[0].HP++
	s.finishReload(balanceLoad{data: d})
	check()
	d.Enemies[0].HP--
	s.finishReload(balanceLoad{data: d})
	check()
	if !strings.Contains(s.status, "前の数値に戻りました") {
		t.Errorf("status = %q", s.status)
	}
	s.loadedAt = time.Now()
	s.finishReload(balanceLoad{err: errors.New("offline")})
	check()
}

// fitText は、入る所まで出して「…」で終わる。入るなら、そのまま。
func TestFitText(t *testing.T) {
	face := gameWithFont(t).FontFace(balFont)
	const s = "この廃校には、夜になると誰もいない音楽室からピアノの音が聞こえるという噂がある。ABC 123"
	for w := 0.0; w < 960; w += 7 {
		want := s
		for r := []rune(s); text.Advance(want, face) > w && len(r) > 0; r = r[:len(r)-1] {
			want = string(r[:len(r)-1]) + "…"
		}
		if got := fitText(s, face, w); got != want {
			t.Fatalf("幅%v: %q, want %q", w, got, want)
		}
	}
}

// 2行目の説明は、どの画面でも「全部見る」のボタンにかからない。
func TestBalanceHintFits(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(balFont)
	setup := testSetup(maxPlayerLevel, MaxSkillLevel, "boss_4")
	setup.Gauge = true
	s := &BalanceScene{game: g, setup: setup, changes: []string{"変わった"}, tweakParty: true, sweep: newBalanceSweep(setup)}
	s.sweep.Sims[0].done = 1000
	s.result = &balanceResult{Setup: setup}
	check := func(v balView, m *balanceSim) {
		t.Helper()
		s.view, s.detailSim = v, m
		if hint, _ := s.hint(); hint == "" || text.Advance(hint, face) > s.hintW() {
			t.Errorf("画面%d: 「%s」の幅%.0f, 入るのは%.0f", v, hint, text.Advance(hint, face), s.hintW())
		}
	}
	for _, v := range []balView{balViewSetup, balViewResult, balViewTweak, balViewSkills, balViewParty, balViewSim, balViewDetail} {
		check(v, nil)
	}
	check(balViewDetail, &balanceSim{setup: setup, done: 1000})
}

// まちがいが多いときは入るだけ出して、残りは件数にする。
func TestProblemLines(t *testing.T) {
	face := gameWithFont(t).FontFace(balFont)
	var problems []string
	for i := range 200 {
		problems = append(problems, fmt.Sprintf("味方シート %d行目: HP が空です", i+2))
	}
	lines := problemLines(problems, face)
	if bottom := balProblemY + float64(len(lines))*balProblemH; bottom > balFightY {
		t.Errorf("まちがいの一覧がボタンに重なる(下端%v)", bottom)
	}
	if want := fmt.Sprintf("ほか%d件", 200-(len(lines)-1)); lines[len(lines)-1] != want {
		t.Errorf("最後の行 = %q, want %q", lines[len(lines)-1], want)
	}
}
