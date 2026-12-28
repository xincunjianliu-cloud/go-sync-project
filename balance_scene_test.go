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
	face := s.game.FontFace(balFont)
	buttons := s.buttons()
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
			if r.x < o.rect.x+o.rect.w && o.rect.x < r.x+r.w && r.y < o.rect.y+o.rect.h && o.rect.y < r.y+r.h {
				t.Errorf("%s: 「%s」と「%s」が重なる", name, b.label, o.label)
			}
		}
	}
}

// どのページでも、ボタンの字がボタンからはみ出さず、ボタンどうしが重ならず、
// 画面に収まる。
func TestBalanceButtonsFit(t *testing.T) {
	g := gameWithFont(t)
	check := func(name string, s *BalanceScene) {
		t.Helper()
		checkBalanceButtons(t, name, s)
	}
	s := &BalanceScene{game: g, setup: balanceSetup{Level: 50, SkillLv: 1}}
	for range maxEnemies {
		s.setup.addEnemy("ジャイアントバット1")
	}
	if len(s.setup.Enemies) != maxEnemies {
		t.Fatal("相手を選べていない")
	}
	for page := range s.pages() {
		s.page = page
		check(fmt.Sprintf("条件の画面(ページ%d)", page), s)
	}
	s.showResult(&balanceResult{})
	check("結果の画面", s)
	s.problems = []string{"まちがい"}
	check("まちがいの画面", s)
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
			if end := balLeftX + 6 + text.Advance(name, face); end > table.colX(0)-text.Advance("9999", face) {
				t.Errorf("「%s」がHPの数値に重なる", name)
			}
		}
	}
	if right := balPartyTable.colX(len(balPartyTable.labels) - 1); right > balLeftX+balLeftW {
		t.Errorf("味方の能力表の右端%vがはみ出す", right)
	}
	// 敵の行の右端には、外すための「×」がある。
	if right := balEnemyTable.colX(len(balEnemyTable.labels) - 1); right > balLeftX+balLeftW-28 {
		t.Errorf("敵の能力表の右端%vが「×」に重なる", right)
	}
}

// 画面の上の説明は、右上のボタンにかからない。
func TestBalanceStatusFits(t *testing.T) {
	keepStatTables(t)
	g := gameWithFont(t)
	face := g.FontFace(balFont)
	s := &BalanceScene{game: g, setup: balanceSetup{Level: 1, SkillLv: 1}}
	limit := s.buttons()[0].rect.x - balLeftX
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
	s.loadedAt = time.Now()
	s.finishReload(balanceLoad{err: errors.New("offline")})
	check()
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
