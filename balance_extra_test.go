package main

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"my-rpg/internal/statsheet"
)

// どのマスにもシートの言葉があり、同じ見出しが2回出ない。
func TestBalanceTableFields(t *testing.T) {
	japanese := map[string]bool{"次のレベルまで": true, "ドロップ": true}
	for _, l := range statsheet.FieldLabels {
		japanese[l] = true
	}
	seen := map[[2]string]bool{}
	for _, f := range balanceTableFields() {
		if !japanese[f.Name] {
			t.Errorf("%s: 「%s」の日本語が FieldLabels にない", f.Owner, f.Name)
		}
		if k := [2]string{f.Owner, f.Name}; seen[k] {
			t.Errorf("%s の %s が2つある", f.Owner, f.Name)
		} else {
			seen[k] = true
		}
	}
}

// シートを読み直すと変わったところだけが出て、古い表が届くと元に戻ったと分かる。
func TestBalanceReloadChanges(t *testing.T) {
	keepStatTables(t)
	s := &BalanceScene{game: gameWithFont(t), setup: testSetup(1, 1)}
	reload := func(d *statsheet.Data) { s.finishReload(balanceLoad{data: d}) }
	reload(builtinSheet())
	if len(s.changes) != 0 || s.showsChangesButton() {
		t.Fatalf("公開中と同じなのに %q", s.changes)
	}
	old, edited := builtinSheet(), builtinSheet()
	e := &edited.Enemies[0]
	hp := e.HP
	e.HP = hp + 7
	edited.EnemySkills[0].CT = 33
	reload(edited)
	if len(s.changes) != 2 || !strings.HasPrefix(s.changes[0], e.Name+": HP ") || !strings.Contains(s.changes[1], "CT ") {
		t.Errorf("変わった数値 = %q", s.changes)
	}
	if !strings.Contains(s.status, "反映されました") || !s.showsReflected() || !s.showsChangesButton() || s.watching {
		t.Errorf("status = %q", s.status)
	}
	reload(old)
	if !strings.Contains(s.status, "前の数値に戻りました") || s.showsReflected() || !s.watching {
		t.Errorf("古い表が届いたとき = %q", s.status)
	}
	reload(edited) // 古い表の後に、新しい表がまた届いた
	if !s.showsReflected() || s.watching {
		t.Errorf("新しい表がまた届いたとき = %q", s.status)
	}
	reload(edited)
	if len(s.changes) != 0 || !strings.Contains(s.status, "前と同じ") || s.showsReflected() {
		t.Errorf("同じ表 = %q, %q", s.status, s.changes)
	}
}

// まだ届いていなければ自動で確かめ続け、届いたら知らせてやめる。
func TestBalanceWatchesSheet(t *testing.T) {
	keepStatTables(t)
	s := &BalanceScene{game: gameWithFont(t), setup: testSetup(1, 1)}
	reload := func(d *statsheet.Data) { s.finishReload(balanceLoad{data: d}) }
	reload(builtinSheet())
	if s.watching || s.showsReflected() {
		t.Fatal("開いただけで、確かめ始めたか反映を知らせた")
	}
	reload(builtinSheet())
	if !s.watching {
		t.Fatal("前と同じなのに、確かめ続けない")
	}
	waiting := s.status
	s.finishReload(balanceLoad{err: errors.New("offline")})
	reload(builtinSheet())
	if s.status != waiting || !s.watching || len(s.problems) != 0 {
		t.Errorf("待っている間に画面が変わった: %q, %q", s.status, s.problems)
	}
	edited := builtinSheet()
	edited.Enemies[0].HP++
	reload(edited)
	if !s.showsReflected() || s.watching {
		t.Errorf("届いたとき = %q", s.status)
	}

	// 届かないまま決めた回数だけ確かめたら、やめる。
	reload(edited)
	s.checksLeft = 0
	reload(edited)
	if s.watching || !strings.Contains(s.status, "やめました") {
		t.Errorf("やめたとき = %q", s.status)
	}
}

// まちがいを直した後も、直ったものが届くまで確かめ続ける。
func TestBalanceWatchesProblems(t *testing.T) {
	keepStatTables(t)
	s := &BalanceScene{game: gameWithFont(t), setup: testSetup(1, 1)}
	bad := balanceLoad{err: statsheet.Problems{"敵シート 2行目: HP が空です"}}
	s.finishReload(balanceLoad{data: builtinSheet()})
	s.finishReload(bad)
	if s.watching || len(s.problems) != 1 {
		t.Fatalf("まちがいが出ない: %q", s.problems)
	}
	s.finishReload(bad)
	if !s.watching || len(s.problems) != 1 {
		t.Fatalf("前と同じまちがいなのに、確かめ続けない: %q", s.status)
	}
	s.problems = nil // 「直さずに続ける」
	s.finishReload(bad)
	if len(s.problems) != 0 {
		t.Error("続けると決めたまちがいが、また出た")
	}
	s.finishReload(balanceLoad{data: builtinSheet()})
	if !s.showsReflected() || s.watching {
		t.Errorf("直ったとき = %q", s.status)
	}
}

// 確かめるのは、待っているときだけ。自動で戦っている間は確かめない。
func TestBalanceCheckSheetTiming(t *testing.T) {
	s := &BalanceScene{loaded: make(chan balanceLoad, 1)}
	s.watch()
	later := s.nextCheck.Add(time.Second)
	s.fetching = true // 取りに行っている間は、重ねて取りに行かない
	s.checkSheet(later)
	s.fetching, s.sweepRunning = false, true
	s.checkSheet(later)
	s.sweepRunning = false
	s.checkSheet(s.nextCheck.Add(-time.Second))
	if s.fetching || s.checksLeft != balWatchChecks {
		t.Error("確かめる時ではないのに、確かめた")
	}
}

// 結果は、ページを開き直しても同じ数で出る。壊れたデータは無かったことにする。
func TestBalanceHistory(t *testing.T) {
	setup := testSetup(10, 1, EnemyDatabase[0].Name)
	setup.SimSkills = true
	s := &BalanceScene{setup: setup, sweep: newBalanceSweep(setup)}
	for !s.sweep.Sims.advance(time.Now().Add(time.Second)) {
	}
	run := &balanceRun{setup: setup}
	battle, _ := newBalanceTestBattle(setup)
	run.use(tallyParty, "史郎", "技|記号")
	run.damage(tallyParty, "史郎", "技|記号", 5)
	run.finish(battle, balanceWon)
	s.showResult(run.result)

	var got BalanceScene
	got.loadHistory()
	if !reflect.DeepEqual(got.result, s.result) {
		t.Errorf("戦闘の結果\n got %+v\nwant %+v", got.result, s.result)
	}
	if got.sweep == nil {
		t.Fatal("自動の結果が戻らない")
	}
	got.setup = setup
	want := s.sweepRows()
	for i, r := range got.sweepRows() {
		if r.cells() != want[i].cells() {
			t.Errorf("自動 = %q, want %q", r.cells(), want[i].cells())
		}
		for _, side := range []tallySide{tallyParty, tallyEnemy} {
			if !reflect.DeepEqual(r.now.rows(side), want[i].now.rows(side)) {
				t.Errorf("内訳が変わった: %+v", r.now.rows(side))
			}
		}
	}
	for _, bad := range []string{"{", `{"result":{"Outcome":9}}`, `{"sweep":{"Levels":[1],"Sims":[null]}}`} {
		if err := writeRuntimeFile(balanceHistoryPath, []byte(bad)); err != nil {
			t.Fatal(err)
		}
		var broken BalanceScene
		if broken.loadHistory(); broken.result != nil || broken.sweep != nil {
			t.Errorf("壊れたデータ %q が残った", bad)
		}
	}
}

func TestSweepLevels(t *testing.T) {
	for _, c := range []struct{ step, around, first, last int }{{5, 7, 5, 50}, {1, 1, 1, 10}, {1, 20, 16, 25}, {1, 50, 41, 50}} {
		lv := sweepLevels(c.step, c.around)
		if len(lv) != balanceSweepRows || lv[0] != c.first || lv[len(lv)-1] != c.last {
			t.Errorf("%dずつ Lv%dのまわり = %v", c.step, c.around, lv)
		}
	}
	// 途中で止めても、終わった分の結果は残る。
	setup := testSetup(10, 1, EnemyDatabase[0].Name)
	s := &BalanceScene{setup: setup}
	s.startSweep()
	s.sweep.Sims[0].advance(time.Now().Add(time.Minute))
	s.stopRunning()
	if s.sweepRunning || s.sweep.at(5) == nil || s.sweep.at(10) != nil {
		t.Error("途中で止めた結果がおかしい")
	}
	s.startSweep()
	if s.prevSweep.at(5) == nil || s.sweepRows()[0].cells()[2] == "" {
		t.Error("前回の結果が並ばない")
	}
}

// 戦闘中のボタンは、ゴールの下に並ぶたいきのアイコンに重ならず、文字も入る。
func TestBalanceBattleButtonsClearOfWaitingIcons(t *testing.T) {
	iconRight := goalCenterX + iconSize/2
	face := gameWithFont(t).FontFace(balFont)
	for _, b := range []struct {
		rect  tapRect
		label string
	}{{balQuitRect, "やめる"}, {balSpeedRect, "速さ×4"}} {
		if b.rect.x < iconRight || b.rect.x+b.rect.w > gameWidth {
			t.Errorf("%s のボタン%vが、たいきのアイコン(右端%v)に重なるか画面から出る", b.label, b.rect, iconRight)
		}
		if w, _ := text.Measure(b.label, face, 0); w > b.rect.w-6 {
			t.Errorf("%s の幅%vが、ボタン%vに入らない", b.label, w, b.rect)
		}
	}
}

// お試しモードの画面ではLoadingを出さず(ボタンに重なる)、戦闘に入るときは出す。
func TestBalanceNoLoadingOverButtons(t *testing.T) {
	g := newLoadingTestGame(&BalanceScene{})
	g.heavyAssetsReady = false
	g.heavyTierReady = [len(g.heavyTierReady)]bool{}
	if g.isLoading() {
		t.Error("条件の画面にLoadingが出る")
	}
	g.fadeMode, g.pendingPrep = FadeLoading, scenePrep{loadPoint: true}
	if !g.isLoading() {
		t.Error("戦闘に入るときのLoadingが出ない")
	}
	g.fadeMode, g.currentScene = FadeNone, &stubScene{"title"}
	if !g.isLoading() {
		t.Error("タイトル画面のLoadingが出ない")
	}
}

// 一覧の数は、戦闘で出るダメージ・回復(±10%)の真ん中。
func TestPartySkillRowsMatchBattle(t *testing.T) {
	setup := testSetup(maxPlayerLevel, 2, "boss_1")
	g := &Game{}
	g.applyBalanceParty(setup)
	s := newBalanceBattle(g, setup)
	attacks := 0
	for who := range partySize {
		for _, all := range []bool{false, true} {
			rows := setup.partySkillRows("boss_1", who, all)
			if len(rows) != len(characterSkillSets[who])+1 {
				t.Fatalf("%s: %d行", PlayerNames[who], len(rows))
			}
			for i, sk := range characterSkillSets[who] {
				for lv, data := range sk.Levels {
					c := rows[i+1].Levels[lv]
					isAll := data.Target == TargetAll || data.Target == TargetBoth && all
					atk, power, def, mult := s.skillDamageInputs(who, data, isAll, 0)
					if power == 0 || data.targetsAlly() {
						if !c.Heal && c.Text == "" {
							t.Errorf("%s Lv%d: 何も出ない", sk.Name, lv+1)
						}
						continue
					}
					attacks++
					for range 20 {
						got := float64(rollDamageNoCrit(atk, power, def, mult))
						if want := float64(c.Amount); math.Abs(got-want) > want*0.1+1.5 {
							t.Fatalf("%s Lv%d: 戦闘%v, 画面%v", sk.Name, lv+1, got, want)
						}
					}
				}
			}
		}
	}
	if attacks == 0 {
		t.Error("攻撃の技がない")
	}
	low := testSetup(1, 1, "boss_1")
	if rows := low.partySkillRows("boss_1", 3, false); !slices.ContainsFunc(rows, func(r partySkillRow) bool { return r.Unlock > 1 }) {
		t.Error("まだ覚えていない技が分からない")
	}
}

// いちばん低いザコよりレベルが低くても、もらえるSPの目安が0にならない。
func TestSPEarnedBelowLowestEnemy(t *testing.T) {
	keepStatTables(t)
	EnemyDatabase = []EnemyStats{{Lv: 5, Exp: 10, SP: 10}, {Lv: 9, Exp: 10, SP: 90}}
	b := testSetup(4, 2)
	if lo, hi := b.spEarned(); lo == 0 || lo != hi {
		t.Errorf("Lv4 = %d〜%d", lo, hi)
	}
}

// レベルまでに倒すザコの数は、そのレベルまでのザコの経験値の平均で数える。
func TestZakoNeeded(t *testing.T) {
	keepStatTables(t)
	EnemyDatabase = []EnemyStats{{Lv: 5, Exp: 20}, {Lv: 5, Exp: 40}, {Lv: 9, Exp: 90}, {Lv: 5}}
	for i := range PlayerExpToNextByLevel {
		PlayerExpToNextByLevel[i] = 50
	}
	for lv, want := range map[int]int{
		1:  0,
		2:  2,  // 50÷30。ザコよりレベルが低くても、いちばん低いザコで数える
		8:  12, // 350÷30
		9:  8,  // 400÷50
		50: 49, // 2450÷50
	} {
		b := testSetup(lv, 1)
		if got := b.zakoNeeded(); got != want {
			t.Errorf("Lv%d = %d体, want %d体", lv, got, want)
		}
	}
	EnemyDatabase[2].Exp = 3 // 2450÷21=116.7
	b := testSetup(50, 1)
	if got := b.zakoLine(); got != "ザコ約120体" {
		t.Errorf("100体より多いとき = %q", got)
	}
	EnemyDatabase = nil
	if got := b.zakoLine(); got != "" {
		t.Errorf("ザコがいないとき = %q", got)
	}
}

// 今のシートの数値で、どのレベルでも、数がレベルのボタンにかからない。
func TestZakoLineFits(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(balFont)
	edge := balControlX + 5*balStepW - balGridGap // 「+5」のボタンの右端
	for lv := 1; lv <= maxPlayerLevel; lv++ {
		b := testSetup(lv, 1)
		for _, l := range []string{balZakoHead, b.zakoLine()} {
			if left := balLeftX + balLeftW - text.Advance(l, face); left < edge+4 {
				t.Errorf("Lv%d: 「%s」がボタンにかかる(%.0f)", lv, l, left)
			}
		}
	}
}

// 足した画面の字とボタンも、収まって重ならない。
func TestBalanceExtraViewsFit(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(balFont)
	width := func(str string) float64 { return text.Advance(str, face) }
	s := &BalanceScene{game: g, setup: testSetup(maxPlayerLevel, MaxSkillLevel, "boss_4")}
	for i := range 40 {
		s.changes = append(s.changes, strings.Repeat("長い名前", 20)+string(rune('a'+i%26)))
	}

	s.view = balViewSim
	checkBalanceButtons(t, "自動(まだ)", s)
	s.sweep = newBalanceSweep(s.setup)
	s.prevSweep = s.sweep
	for _, m := range s.sweep.Sims {
		m.done, m.wins, m.hpSum, m.seconds = 1000, 1000, 1000, 1000*1200
	}
	s.sweepRunning = true // 途中でも、今回と前回が並ぶ
	checkBalanceButtons(t, "自動", s)
	for c, col := range balSweepCols {
		left := col.x - max(width(col.label), width(s.sweepRows()[9].cells()[c]))
		if edge := balLeftX; c == 0 && left < edge || c > 0 && left < balSweepCols[c-1].x+6 {
			t.Errorf("自動: 「%s」が左の列にかかる", col.label)
		}
	}
	s.sweepRunning = false

	s.view = balViewChanges
	checkBalanceButtons(t, "変わった数値", s)
	if bottom := balProblemY + balChangeRows*balProblemH; bottom > balFightY {
		t.Errorf("変わった数値がボタンに重なる(%v)", bottom)
	}

	s.view = balViewParty
	for _, lv := range []int{1, maxPlayerLevel} {
		s.setup.Level = lv
		for who := range partySize {
			for _, key := range s.allEnemyKeys() {
				for _, all := range []bool{false, true} {
					s.partyWho, s.skillEnemy, s.partyAll = who, key, all
					checkBalanceButtons(t, "味方の技", s)
					for i, r := range s.partyRows() {
						if rect := partyRowRect(i); rect.y+rect.h > balFightY {
							t.Errorf("「%s」の行が下のボタンにかかる", r.Name)
						}
						if end := balSkillNameX + max(width(r.Name), width(partyNote(r))); end > balPartyFirstX+4 {
							t.Errorf("「%s」「%s」が次の列にかかる(%.0f)", r.Name, partyNote(r), end)
						}
						for _, c := range r.Levels {
							if width(c.label()) > balPartyColW-16 {
								t.Errorf("%s %s: 「%s」が長すぎる", key, r.Name, c.label())
							}
						}
					}
				}
			}
		}
	}
}
