package main

import (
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
	if !strings.Contains(s.status, "変わった数値") || !s.showsChangesButton() {
		t.Errorf("status = %q", s.status)
	}
	reload(old)
	if !strings.Contains(s.status, "前の数値に戻りました") {
		t.Errorf("古い表が届いたとき = %q", s.status)
	}
	reload(edited)
	reload(edited)
	if len(s.changes) != 0 || !strings.Contains(s.status, "前と同じ") {
		t.Errorf("同じ表 = %q, %q", s.status, s.changes)
	}
}

// 結果は、ページを開き直しても同じ数で出る。壊れたデータは無かったことにする。
func TestBalanceHistory(t *testing.T) {
	setup := testSetup(10, 1, EnemyDatabase[0].Name)
	setup.SimSkills = true
	s := &BalanceScene{setup: setup, sim: runSim(t, setup)}
	s.sweep = newBalanceSweep(setup)
	for !s.sweep.Sims.advance(time.Now().Add(time.Second)) {
	}
	run := &balanceRun{setup: setup, round: 1}
	s.setup.RosterCount = 20
	s.roster = newBalanceRoster(s.setup, []string{"boss_1", EnemyDatabase[0].Name})
	for !s.roster.advance(time.Now().Add(time.Second)) {
	}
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
	if got.sim == nil || got.sweep == nil {
		t.Fatal("自動の結果が戻らない")
	}
	if !slices.Equal(got.sim.simCells(), s.sim.simCells()) || got.sim.summary() != s.sim.summary() {
		t.Errorf("自動 = %q %q", got.sim.simCells(), got.sim.summary())
	}
	for _, side := range []tallySide{tallyParty, tallyEnemy} {
		if !reflect.DeepEqual(got.sim.rows(side), s.sim.rows(side)) {
			t.Errorf("内訳が変わった: %+v", got.sim.rows(side))
		}
	}
	for i := range s.sweep.Levels {
		if got.sweepCells(i) != s.sweepCells(i) {
			t.Errorf("レベルごと = %q, want %q", got.sweepCells(i), s.sweepCells(i))
		}
		if !got.sweep.Sims[i].setup.sameFight(s.sweep.Sims[i].setup) {
			t.Error("保存すると、同じ条件と見なされなくなる")
		}
	}
	for _, key := range []string{"boss_1", EnemyDatabase[0].Name} {
		if c := got.rosterCells(key); c[2] == "" || c != s.rosterCells(key) {
			t.Errorf("全部の敵 = %q, want %q", c, s.rosterCells(key))
		}
	}

	for _, bad := range []string{"{", `{"result":{"Outcome":9}}`, `{"sim":{}}`, `{"sweep":{"Levels":[1],"Sims":[null]}}`, `{"roster":[null]}`, `{"roster":[{"Done":1}]}`} {
		if err := writeRuntimeFile(balanceHistoryPath, []byte(bad)); err != nil {
			t.Fatal(err)
		}
		var broken BalanceScene
		if broken.loadHistory(); broken.result != nil || broken.sim != nil || broken.sweep != nil || broken.roster != nil {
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
	if s.running() || s.sweep.at(5) == nil || s.sweep.at(10) != nil {
		t.Error("途中で止めた結果がおかしい")
	}
	s.startSweep()
	if s.prevSweep.at(5) == nil || s.sweepCells(0)[2] == "" {
		t.Error("前回の結果が並ばない")
	}
	// 回数だけ違うなら比べられる。ほかの条件が1つでも違えば、前回を並べない。
	now := &s.sweep.Sims[0].setup
	same := *now
	now.SimCount = 1000
	if c := s.sweepCells(0); c[2] == "" || c[4] == "" || c[6] == "" {
		t.Errorf("回数だけ違うのに前回が並ばない: %q", c)
	}
	for name, change := range map[string]func(){
		"相手":    func() { now.Enemies = []string{EnemyDatabase[1].Name} },
		"味方の動き": func() { now.SimSkills = true },
		"技のレベル": func() { now.SkillLv = 2 },
		"ゲージ":   func() { now.Gauge = true },
		"仮の数値":  func() { now.EnemyHP = 150 },
	} {
		*now = same
		if change(); s.sweepCells(0)[2] != "" {
			t.Errorf("%sが違うのに前回が並ぶ", name)
		}
	}
}

// 全部の敵の表は、敵と同じレベルの味方で1体ずつ戦い、いつも同じ条件になる。
func TestBalanceRoster(t *testing.T) {
	last := EnemyDatabase[len(EnemyDatabase)-1]
	s := &BalanceScene{setup: testSetup(3, 2, EnemyDatabase[0].Name, EnemyDatabase[0].Name)}
	s.setup.EnemyHP, s.setup.Rounds, s.setup.FirstSkill = 300, 3, "なにか"
	s.startRoster()
	keys := s.allEnemyKeys()
	if len(s.roster) != len(keys) || len(keys) != len(EnemyDatabase)+len(BossDatabase) || !s.running() {
		t.Fatalf("%d体の表、敵は%d体", len(s.roster), len(keys))
	}
	for i, m := range s.roster {
		e, _ := balanceEnemyStats(keys[i])
		b := m.setup
		if !slices.Equal(b.Enemies, []string{keys[i]}) || b.Level != min(max(e.Lv, 1), maxPlayerLevel) || b.SkillLv != 2 {
			t.Errorf("%s: %+v", e.Name, b)
		}
		if b.tweaked() || b.Rounds != 1 || b.FirstSkill != "" || b.SimCount != balanceRosterCount {
			t.Errorf("%s: 細かい条件が残っている %+v", e.Name, b)
		}
		if gauge := keys[i] != "boss_1" && e.Lv > BossDatabase["boss_1"].Lv; b.Gauge != gauge {
			t.Errorf("%s: ゲージ %v", e.Name, b.Gauge)
		}
	}
	for !s.roster.advance(time.Now().Add(time.Second)) {
	}
	s.stopRunning()
	if s.running() || s.roster.done() != balanceRosterCount*len(keys) {
		t.Errorf("%d回で終わった", s.roster.done())
	}
	first := s.rosterCells(keys[0])

	// 2回目は、終わる前から前回の数字が並ぶ。
	s.startRoster()
	if c := s.rosterCells(keys[0]); c[2] != "" || c[3] != first[2] || c[5] != first[4] || c[7] != first[6] {
		t.Errorf("前回 = %q, want %q", c, first)
	}
	s.stopRunning()
	s.setup.SimSkills = true
	s.roster = newBalanceRoster(s.setup, keys)
	if c := s.rosterCells(keys[0]); c[3] != "" {
		t.Errorf("味方の動きが違うのに前回 %q が並ぶ", c[3])
	}

	s.pickRosterEnemy(last.Name)
	if !slices.Equal(s.setup.Enemies, []string{last.Name}) || s.setup.Level != min(last.Lv, maxPlayerLevel) || s.setup.EnemyHP != 300 {
		t.Errorf("行を押した後の条件 = %+v", s.setup)
	}
}

// 戦闘中のボタンは、ゴールの下に並ぶたいきのアイコンに重ならず、文字も入る。
func TestBalanceBattleButtonsClearOfWaitingIcons(t *testing.T) {
	iconRight := goalAnchorLayout.X + iconSize/2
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
						got := float64(s.rollDamageNoCrit(atk, power, def, mult, 0))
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

// 足した画面の字とボタンも、収まって重ならない。
func TestBalanceExtraViewsFit(t *testing.T) {
	g := gameWithFont(t)
	face := g.FontFace(balFont)
	width := func(str string) float64 { return text.Advance(str, face) }
	s := &BalanceScene{game: g, setup: testSetup(maxPlayerLevel, maxSkillLevel, "boss_4")}
	for i := range 40 {
		s.changes = append(s.changes, strings.Repeat("長い名前", 20)+string(rune('a'+i%26)))
	}

	s.view = balViewSweep
	checkBalanceButtons(t, "レベルごと(まだ)", s)
	s.sweep = newBalanceSweep(s.setup)
	s.prevSweep = s.sweep
	for _, m := range s.sweep.Sims {
		m.done, m.wins, m.hpSum, m.hpMin, m.seconds = 1000, 1000, 1000, 1, 1000*1200
	}
	checkBalanceButtons(t, "レベルごと", s)
	for c, col := range balSweepCols {
		left := col.x - max(width(col.label), width(s.sweepCells(9)[c]))
		if edge := balLeftX; c == 0 && left < edge || c > 0 && left < balSweepCols[c-1].x+6 {
			t.Errorf("レベルごと: 「%s」が左の列にかかる", col.label)
		}
	}

	s.view = balViewRoster
	checkBalanceButtons(t, "全部の敵(まだ)", s)
	s.roster = newBalanceRoster(s.setup, s.allEnemyKeys())
	s.prevRoster = s.roster
	for _, m := range s.roster {
		m.done, m.wins, m.hpSum, m.seconds = 100, 100, 100, 100*1200
	}
	for page, keys := range s.pages() {
		s.rosterPage = page
		checkBalanceButtons(t, "全部の敵", s)
		for _, key := range keys {
			cells := s.rosterCells(key)
			end := balSkillNameX + width(cells[0])
			for c := 1; c < len(cells); c++ {
				if left := balRosterCols[c].x - max(width(balRosterCols[c].label), width(cells[c])); left < end+6 {
					t.Errorf("全部の敵 %s: 「%s」が左の列にかかる", cells[0], balRosterCols[c].label)
				}
				end = balRosterCols[c].x
			}
		}
	}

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
							top, bottom := c.lines()
							if width(top) > partySubX[2]-8 {
								t.Errorf("%s %s: 「%s」が長すぎる", key, r.Name, top)
							}
							for k := 1; k < len(bottom); k++ {
								if bottom[k] != "" && partySubX[k]-width(bottom[k]) < partySubX[k-1]+4 {
									t.Errorf("%s %s: 「%s」が左の数にかかる", key, r.Name, bottom[k])
								}
							}
						}
					}
				}
			}
		}
	}
	for k := range partySubLabels {
		left := 12 + width("Lv1")
		if k > 0 {
			left = partySubX[k-1]
		}
		if partySubX[k]-width(partySubLabels[k]) < left+4 {
			t.Errorf("見出し「%s」が左にかかる", partySubLabels[k])
		}
	}
}
