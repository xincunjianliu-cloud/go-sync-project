package main

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// testSetup は、範囲の外の値を直した条件。
func testSetup(level, skillLv int, enemies ...string) balanceSetup {
	b := balanceSetup{Level: level, SkillLv: skillLv, Enemies: enemies}
	b.normalize()
	return b
}

func runSim(t *testing.T, setup balanceSetup) *balanceSim {
	t.Helper()
	m := newBalanceSim(setup)
	if !m.advance(time.Now().Add(time.Minute)) {
		t.Fatal("1分たっても終わらない")
	}
	return m
}

// 自動のくり返しは決めた回数だけ戦い、弱い敵には勝ち、強すぎる敵には負ける。
func TestBalanceSim(t *testing.T) {
	easy := testSetup(10, 1, EnemyDatabase[0].Name)
	m := runSim(t, easy)
	if m.done != 100 || m.wins != 100 || m.timeouts != 0 || m.seconds <= 0 {
		t.Errorf("弱い敵: %d回中%d勝 時間切れ%d %.0f秒", m.done, m.wins, m.timeouts, m.seconds)
	}
	if avg := m.hpSum / 100; avg <= 0 || avg > 1 {
		t.Errorf("残りHPの平均 %v", avg)
	}
	for _, r := range m.rows(tallyParty) {
		if r.action != tallyNormalAttack {
			t.Errorf("「たたかうだけ」なのに「%s」を使った", r.action)
		}
	}

	hard := testSetup(1, 1, "boss_4")
	hard.Tweaks = map[string]enemyTweak{"boss_4": {HP: 3000, PhysAtk: 200, MagicAtk: 200}} // 元の数値だと、まれに勝つ
	if m := runSim(t, hard); m.wins != 0 || m.done != 100 || m.charDown != [partySize]int{100, 100, 100, 100} {
		t.Errorf("強すぎる敵: %d回中%d勝 倒れた回数%v", m.done, m.wins, m.charDown)
	}

	// 仮の数字で味方を強くすると、自動の戦闘でも勝てるようになる。
	for i := range partySize {
		hard.PartyAdd[i] = PlayerStats{HP: 5000, PhysAtk: 500}
	}
	if m := runSim(t, hard); m.wins != 100 {
		t.Errorf("味方を強くしたのに、%d回中%d勝", m.done, m.wins)
	}
}

// どのボスとも、技を使う自動の戦闘が、止まらずに決着までいく。
func TestBalanceSimSkillsAllBosses(t *testing.T) {
	used := map[string]bool{}
	for i := range BossNames {
		setup := testSetup(maxPlayerLevel, maxSkillLevel, fmt.Sprintf("boss_%d", i+1))
		setup.SimSkills, setup.Gauge = true, i > 0
		m := newBalanceSim(setup)
		m.setup.SimCount = 10
		m.advance(time.Now().Add(time.Minute))
		if m.done != 10 || m.timeouts > 0 {
			t.Errorf("ボス%d: %d回, 決着がつかない%d回", i+1, m.done, m.timeouts)
		}
		for _, r := range m.rows(tallyParty) {
			used[r.action] = true
			if r.uses == 0 {
				t.Errorf("使っていない「%s」にダメージか回復がある: %+v", r.action, r)
			}
		}
	}
	if len(used) < 3 {
		t.Errorf("技をほとんど使っていない: %v", used)
	}
}

// 復活・回復・攻撃の順に技を選ぶ。MPが無ければ「たたかう」だけ。
func TestSimUseSkill(t *testing.T) {
	turn := func(p int, prepare func(g *Game)) (*BattleScene, bool) {
		s, _ := newBalanceTestBattle(testSetup(maxPlayerLevel, 1, "boss_1"))
		prepare(s.game)
		s.waitingActor, s.battlePhase = p, phasePlayerMenu
		return s, s.simUseSkill()
	}
	find := func(ok func(SkillLevelData) bool) (int, int) {
		for c, skills := range characterSkillSets {
			for i, sk := range skills {
				if ok(sk.Levels[0]) {
					return c, i
				}
			}
		}
		t.Fatal("技がない")
		return 0, 0
	}
	healer, _ := find(func(d SkillLevelData) bool { return d.IsHeal })
	hurt := (healer + 1) % partySize
	s, ok := turn(healer, func(g *Game) { g.PlayerHP[hurt] = 1 })
	if !ok || s.game.PlayerHP[hurt] <= 1 {
		t.Errorf("%sがHPの減った味方を回復しない", PlayerNames[healer])
	}
	reviver, _ := find(func(d SkillLevelData) bool { return d.ReviveHPPercent > 0 })
	down := (reviver + 1) % partySize
	s, ok = turn(reviver, func(g *Game) { g.PlayerHP[down] = 0 })
	if !ok || s.game.PlayerHP[down] <= 0 {
		t.Errorf("%sが倒れた味方を復活させない", PlayerNames[reviver])
	}
	for p := range partySize {
		if s, ok := turn(p, func(g *Game) { g.PlayerMP = [partySize]int{} }); ok {
			if data, _ := s.pendingSkillData(); data.MPCost > 0 {
				t.Errorf("%sがMPなしで技を使った", PlayerNames[p])
			}
		}
	}
}

// 技ごとの記録の合計は、実際に減ったHPと同じ。
func TestBalanceTallyMatchesHP(t *testing.T) {
	setup := testSetup(20, 1, EnemyDatabase[0].Name, EnemyDatabase[1].Name)
	for range 20 {
		m := newBalanceSim(setup)
		m.startBattle()
		s := m.battle
		start := 0
		for _, hp := range s.game.PlayerHP {
			start += hp
		}
		for s.balance.result == nil {
			s.simStep(false)
		}
		dealt, taken, healed := 0, 0, 0
		for k, e := range s.balance.tally {
			if k.side == tallyParty {
				dealt += e.damage
			} else {
				taken += e.damage
				healed += e.heal
			}
		}
		lost, left := 0, 0
		for i := range s.enemies {
			lost += s.balance.result.EnemyMaxHP[i] - s.balance.result.EnemyHP[i]
		}
		for _, hp := range s.balance.result.HP {
			left += hp
		}
		if dealt != lost+healed {
			t.Errorf("味方が与えた記録%d, 敵の減ったHP%d(回復%d)", dealt, lost, healed)
		}
		if taken != start-left {
			t.Errorf("敵が与えた記録%d, 味方の減ったHP%d", taken, start-left)
		}
	}
}

// 仮の数値と最初の技が、戦闘の敵に入る。技は最初の1回だけ。
func TestBalanceTweaksReachBattle(t *testing.T) {
	setup := testSetup(5, 1, "boss_2")
	base, _ := balanceEnemyStats("boss_2")
	skill := base.Skills[len(base.Skills)-1].Name
	setup.Tweaks = map[string]enemyTweak{"boss_2": {HP: 900, PhysAtk: 41, MagicAtk: 42, PhysDef: 43, MagicDef: 44, Spd: 999}}
	setup.FirstSkill = skill
	g := &Game{}
	g.applyBalanceParty(setup)
	battle := newBalanceBattle(g, setup)
	e := &battle.enemies[0]
	if e.MaxHP != 900 || e.HP != 900 || e.PhysAtk != 41 || e.MagicAtk != 42 || e.Def != 43 || e.MagicDef != 44 || e.Speed != 999 {
		t.Errorf("敵の数値 = %+v (元 %+v)", e, base)
	}
	// 速さは、最初の並びにも効く。
	enemyPos := battle.atbGauge[battle.enemyActorIndex(0)]
	for i := range partySize {
		if battle.atbGauge[i] >= enemyPos {
			t.Errorf("速さ999の敵(%.0f)より、%s(%.0f)が前にいる", enemyPos, PlayerNames[i], battle.atbGauge[i])
		}
	}
	if n := pickEnemySkill(e, func(int) int { return 99 }); n == 0 || e.Skills[n-1].Name != skill {
		t.Errorf("最初の技 = %d, want 「%s」", n, skill)
	}
	if e.FirstSkill != 0 {
		t.Error("最初の技が2回目も続く")
	}

	setup.Enemies = []string{EnemyDatabase[0].Name}
	setup.normalize()
	if setup.FirstSkill != "" {
		t.Errorf("使う敵がいないのに最初の技「%s」が残る", setup.FirstSkill)
	}
	// ふつうの戦闘(何も変えない)は、シートの数値のまま。
	plain := testSetup(5, 1, "boss_2")
	g.applyBalanceParty(plain)
	e = &newBalanceBattle(g, plain).enemies[0]
	if e.HP != base.HP || e.PhysAtk != base.PhysAtk || e.MagicDef != base.MagicDef || e.FirstSkill != 0 {
		t.Errorf("何も変えていないのに数値が違う: %+v", e)
	}
}

// 「敵の技」の割合の元になるダメージは、戦闘で出るダメージ(±10%)の真ん中。
func TestEnemySkillRowsMatchBattle(t *testing.T) {
	setup := testSetup(10, 1, "boss_3")
	g := &Game{}
	g.applyBalanceParty(setup)
	s := newBalanceBattle(g, setup)
	stats, _ := setup.enemyStats("boss_3")
	rows := setup.enemySkillRows(stats)
	if len(rows) != len(stats.Skills)+1 {
		t.Fatalf("行が%d, 技が%d", len(rows), len(stats.Skills))
	}
	for k, sk := range s.enemies[0].Skills {
		r := rows[k+1]
		if r.Name != sk.Name {
			t.Fatalf("%d番目 = 「%s」, want 「%s」", k, r.Name, sk.Name)
		}
		for target := range partySize {
			want := float64(r.Damage[target])
			for range 30 {
				got := float64(s.enemySkillDamageFrom(0, sk.Power, sk.Element, target))
				if math.Abs(got-want) > want*0.1+1.5 {
					t.Fatalf("「%s」→%s: 戦闘%v, 画面%v", sk.Name, PlayerNames[target], got, want)
				}
			}
		}
	}
}

// 技のレベルにいるSPは、レベル1なら0で、上げるほど増える。
func TestBalanceSPLine(t *testing.T) {
	b := testSetup(20, 1)
	if line, _ := b.spLine(); line != "" {
		t.Errorf("技のレベル1なのに %q", line)
	}
	b.SkillLv = maxSkillLevel
	line, short := b.spLine()
	if !strings.Contains(line, fmt.Sprint(b.spNeeded())) || short != (b.spNeeded() > func() int { _, hi := b.spEarned(); return hi }()) {
		t.Errorf("%q short=%v", line, short)
	}
	prev := -1
	for lv := 1; lv <= maxPlayerLevel; lv++ {
		b.Level = lv
		lo, hi := b.spEarned()
		if lo > hi || hi < prev {
			t.Fatalf("Lv%d: もらえるSP %d〜%d (前のレベルは最大%d)", lv, lo, hi, prev)
		}
		prev = hi
	}
}

func loadAllMaps(t *testing.T) {
	t.Helper()
	files, err := filepath.Glob("assets/maps/*.tmj")
	if err != nil || len(files) == 0 {
		t.Fatal("マップがない", err)
	}
	for _, f := range files {
		if _, err := loadTiledMap(filepath.ToSlash(f)); err != nil {
			t.Fatal(err)
		}
	}
}

// マップの「敵が出る場所」を選ぶと、そこに出る敵だけが、最大数までで出る。
func TestBalanceZones(t *testing.T) {
	loadAllMaps(t)
	zones := findBalanceZones()
	if len(zones) == 0 {
		t.Fatal("敵が出る場所が見つからない")
	}
	for _, z := range zones {
		setup := testSetup(10, 1)
		setup.setZone(z)
		if len(setup.Enemies) == 0 {
			t.Errorf("%s: 戦える敵がいない", z.Key)
			continue
		}
		most := 0
		for range 60 {
			g := &Game{}
			g.applyBalanceParty(setup)
			s := newBalanceBattle(g, setup)
			most = max(most, len(s.enemies))
			for _, e := range s.enemies {
				if !slices.Contains(z.Names, e.Name) {
					t.Fatalf("%s: 出ないはずの%sが出た", z.Key, e.Name)
				}
			}
		}
		if most != z.Max {
			t.Errorf("%s: いちばん多くて%d体, want %d体", z.Key, most, z.Max)
		}
		setup.addEnemy(EnemyDatabase[0].Name)
		if setup.Zone != nil || len(setup.Enemies) != 1 {
			t.Errorf("敵を選び直してもマップが残る: %+v", setup)
		}
	}
}

// 早送りは、コマンドを選ぶところで止まる。
func TestBalanceSpeed(t *testing.T) {
	seconds := func(speed int) float64 {
		s, scene := newBalanceTestBattle(testSetup(1, 1, EnemyDatabase[0].Name))
		scene.speed = speed
		for range 30 {
			s.Update(1.0 / 60)
		}
		return s.balance.seconds
	}
	if x1, x4 := seconds(0), seconds(2); math.Abs(x4-x1*4) > 0.01 {
		t.Errorf("30フレームで ×1は%v秒, ×4は%v秒", x1, x4)
	}
	s, scene := newBalanceTestBattle(testSetup(1, 1, EnemyDatabase[0].Name))
	scene.speed = 2
	for range 60 * 20 {
		if s.battlePhase == phasePlayerMenu {
			break
		}
		s.Update(1.0 / 60)
	}
	if s.battlePhase != phasePlayerMenu {
		t.Fatal("番が来ない")
	}
	before := s.balance.seconds
	s.Update(1.0 / 60)
	if got := s.balance.seconds - before; got > 1.5/60 {
		t.Errorf("コマンドを選ぶ間も%v秒進んだ", got)
	}
}

// 追加した画面の字とボタンも、収まって重ならない。
func TestBalanceViewsFit(t *testing.T) {
	loadAllMaps(t)
	g := gameWithFont(t)
	face := g.FontFace(balFont)
	s := &BalanceScene{game: g, setup: testSetup(maxPlayerLevel, maxSkillLevel, "boss_4")}
	s.setup.SimSkills = true
	s.result = &balanceResult{Setup: s.setup, EnemyNames: []string{BossNames[3]}, Tally: battleTally{}}
	m := newBalanceSim(s.setup)
	m.setup.SimCount = 2
	m.advance(time.Now().Add(time.Minute))
	s.page = len(s.pages())
	s.refreshZones()
	for page := range 3 {
		s.zonePage = page
		checkBalanceButtons(t, fmt.Sprintf("マップの一覧%d", page), s)
	}
	for _, v := range []balView{balViewTweak, balViewSim} {
		s.view = v
		checkBalanceButtons(t, fmt.Sprintf("画面%d", v), s)
	}
	for _, sim := range []*balanceSim{nil, m} {
		s.view = balViewResult
		if s.openDetail(); sim != nil {
			s.view = balViewSim
			s.openDetailOf(sim)
		}
		for _, side := range []tallySide{tallyParty, tallyEnemy} {
			s.detailSide = side
			checkBalanceButtons(t, "内訳", s)
			rows, _ := s.detailRows()
			for _, r := range rows {
				if w := text.Advance(r.who, face); balLeftX+w > balDetailActionX-6 {
					t.Errorf("内訳: 「%s」が行動の列にかかる", r.who)
				}
				if w := text.Advance(r.action, face); balDetailActionX+w > balDetailUsesX-text.Advance("999.9", face)-6 {
					t.Errorf("内訳: 「%s」が回数の列にかかる", r.action)
				}
			}
		}
	}

	s.setup.Level = 1 // ダメージの割合がいちばん大きくなる
	s.view = balViewSkills
	for _, key := range s.allEnemyKeys() {
		s.showSkillsOf(key)
		stats, _ := s.setup.enemyStats(key)
		rows := s.setup.enemySkillRows(stats)
		for page := 0; page*balSkillRows < len(rows); page++ {
			s.skillPage = page
			checkBalanceButtons(t, key+"の技", s)
		}
		for _, r := range rows {
			if end := balSkillNameX + text.Advance(r.Name, face); end > balSkillTargetX-6 {
				t.Errorf("敵の技: 「%s」が次の列にかかる", r.Name)
			}
			for i := range partySize {
				label := r.damageText(i, s.setup.partyStats(i))
				left := skillTableColX(i) - text.Advance(label, face)
				edge := balSkillTargetX + text.Advance(r.target(), face)
				if i > 0 {
					edge = skillTableColX(i - 1)
				}
				if left < edge+4 {
					t.Errorf("敵の技: %s「%s」の%sが左の列にかかる", key, r.Name, label)
				}
			}
		}
	}
	s.setup.Level = maxPlayerLevel // 最大HPがいちばん大きくなる
	edge := balSkillNameX + text.Advance(balSkillHint, face)
	for i := range partySize {
		if left := skillTableColX(i) - text.Advance(s.skillHead(i), face); left < edge+4 {
			t.Errorf("敵の技: 見出し「%s」が左にかかる", s.skillHead(i))
		}
		edge = skillTableColX(i)
	}
	if end, left := balSkillNameX+text.Advance(balPartySkillHint, face), partyColX(0)-text.Advance("技Lv1", face); left < end+4 {
		t.Errorf("味方の技: 見出しが「技Lv1」にかかる(%.0f)", end)
	}
}
