package main

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// 敵・ボスの技(スプレッドシートの技の列)が、すべてenemySkillTableにあり、
// 技の確率を足しても100%をこえないこと。
func TestEnemySkillNamesExist(t *testing.T) {
	check := func(owner string, uses []EnemySkillUse) {
		for _, u := range uses {
			if _, ok := enemySkillTable[u.Name]; !ok {
				t.Errorf("%s の技「%s」がenemySkillTableにありません", owner, u.Name)
			}
			if u.Chance < 0 || u.Chance > 100 {
				t.Errorf("%s の技「%s」の確率が%d%%", owner, u.Name, u.Chance)
			}
		}
		// 続きの技は、元の技といっしょに持たせる。残りHPのどこでも、
		// 確率で選ぶ技の合計は100%まで。
		skills := enemySkillList(uses)
		for _, sk := range skills {
			if sk.After != "" && !slices.ContainsFunc(skills, func(o EnemySkill) bool { return o.Name == sk.After }) {
				t.Errorf("%s の「%s」は、元の「%s」を持っていないので出ない", owner, sk.Name, sk.After)
			}
		}
		for name, sk := range enemySkillTable {
			has := func(n string) bool {
				return slices.ContainsFunc(skills, func(o EnemySkill) bool { return o.Name == n })
			}
			if sk.After != "" && has(sk.After) && !has(name) {
				t.Errorf("%s は「%s」の続きの「%s」を持っていない", owner, sk.After, name)
			}
		}
		for hp := 1; hp <= 100; hp++ {
			total := 0
			for _, sk := range skills {
				if sk.random() && sk.usableAt(hp, 100) {
					total += sk.Chance
				}
			}
			if total > 100 {
				t.Errorf("%s の技の確率の合計が%d%%(残りHP%d%%)", owner, total, hp)
			}
		}
	}
	for _, e := range EnemyDatabase {
		check(e.Name, e.Skills)
	}
	for key, b := range BossDatabase {
		check(key, b.Skills)
	}
}

// 技の表の中身がおかしくないこと。カウンターで出す技も表にあること。
func TestEnemySkillTableValid(t *testing.T) {
	for name, sk := range enemySkillTable {
		if sk.Power < 0 {
			t.Errorf("技「%s」の威力がマイナスです", name)
		}
		if sk.CounterSkill != "" && enemySkillTable[sk.CounterSkill].Power <= 0 {
			t.Errorf("技「%s」のカウンターの「%s」が攻撃の技ではありません", name, sk.CounterSkill)
		}
		if sk.Name != name {
			t.Errorf("技「%s」のNameが「%s」", name, sk.Name)
		}
	}
}

// fixedRoll は、いつも v を出す(範囲をこえるときは、いちばん大きい目)。
func fixedRoll(v int) func(int) int {
	return func(n int) int { return min(v, n-1) }
}

// 確率どおりに技を選び、残りは通常攻撃。
func TestPickEnemySkill(t *testing.T) {
	skills := []EnemySkill{{Name: "a", Chance: 70}, {Name: "b", Chance: 20}}
	for _, c := range []struct{ roll, want int }{{0, 1}, {69, 1}, {70, 2}, {89, 2}, {90, 0}, {99, 0}} {
		if got := pickEnemySkill(&EnemyUnit{HP: 10, MaxHP: 10, Skills: skills}, fixedRoll(c.roll)); got != c.want {
			t.Errorf("pickEnemySkill(roll=%d) = %d, want %d", c.roll, got, c.want)
		}
	}
	if got := pickEnemySkill(&EnemyUnit{HP: 10, MaxHP: 10}, fixedRoll(0)); got != 0 {
		t.Errorf("技なし = %d", got)
	}
}

// 敵全員を回復するだけの技は、だれかのHPが減っているときだけ使う。全員満タンなら、
// その分の確率は通常攻撃になる。倒れた敵は数えない。
func TestTeamHealOnlyWhenHurt(t *testing.T) {
	for _, name := range []string{"書き起こす", "読了", "生命記述"} {
		heal := enemySkillTable[name]
		heal.Chance = 100
		for _, c := range []struct {
			label        string
			self, others int
			want         int
		}{
			{"全員満タン", 100, 100, 0},
			{"自分だけ減っている", 99, 100, 1},
			{"仲間だけ減っている", 100, 99, 1},
			{"仲間が倒れている", 100, 0, 0},
		} {
			s := &BattleScene{game: &Game{}, enemies: []EnemyUnit{
				{HP: c.self, MaxHP: 100, Skills: []EnemySkill{heal}}, {HP: c.others, MaxHP: 100}}}
			if s.chooseEnemyAction(); s.enemyChosenSkill != c.want {
				t.Errorf("%s・%s: 技%d, want %d", name, c.label, s.enemyChosenSkill, c.want)
			}
		}
	}
	both := EnemySkill{Name: "a", Chance: 100, Power: 100, TeamHealPercent: 30}
	if got := pickEnemySkill(&EnemyUnit{HP: 10, MaxHP: 10, Skills: []EnemySkill{both}}, fixedRoll(0)); got != 1 {
		t.Errorf("攻撃もする技 = %d, want 1", got)
	}
}

// ボスが前の番と同じ技を引いたら、ほかの技から確率の割合で選び直す。通常攻撃の
// 分(100%に足りない分)は変わらない。
func TestBossPicksAnotherSkill(t *testing.T) {
	boss := &EnemyUnit{HP: 10, MaxHP: 10, NoRepeatSkill: true, LastSkill: 1,
		Skills: []EnemySkill{{Name: "a", Chance: 40}, {Name: "b", Chance: 30}, {Name: "c", Chance: 10}}}
	for _, c := range []struct{ first, second, want int }{
		{0, 0, 2}, {39, 29, 2}, {39, 30, 3}, {39, 39, 3}, // 選び直し
		{40, 0, 2}, {70, 0, 3}, {80, 0, 0}, // そのまま
	} {
		rolls := []int{c.first, c.second}
		got := pickEnemySkill(boss, func(n int) int {
			r := rolls[0]
			if want := map[int]int{2: 100, 1: 40}[len(rolls)]; n != want {
				t.Errorf("roll(%d), want %d", n, want)
			}
			rolls = rolls[1:]
			return r
		})
		if got != c.want {
			t.Errorf("%d → %d: 技%d, want %d", c.first, c.second, got, c.want)
		}
	}
}

// 今のボスは、残りHPのどこでも同じ技を続けない(抵抗だけは続ける)。通常攻撃は、
// そのHPで使える技の確率の合計が100%に足りないときだけ出る。
func TestBossesNeverRepeat(t *testing.T) {
	for key, b := range BossDatabase {
		e := newEnemyUnit(&Game{}, key, b)
		e.MaxHP = 100
		last := ""
		for turn := range 5000 {
			e.HP = 100 - turn/50
			e.LastSkill = pickEnemySkill(&e, rand.Intn)
			if e.LastSkill == 0 {
				total := 0
				for _, sk := range e.Skills {
					if sk.random() && sk.usableAt(e.HP, e.MaxHP) {
						total += sk.Chance
					}
				}
				if total >= 100 {
					t.Fatalf("%s: 残りHP%d%%で通常攻撃(前の技は%s)", key, e.HP, last)
				}
				last = ""
				continue
			}
			name := e.Skills[e.LastSkill-1].Name
			if name == last && name != "抵抗" {
				t.Fatalf("%s: 残りHP%d%%で「%s」が続いた", key, e.HP, name)
			}
			last = name
		}
	}
}

// 敵の技は、その敵の技の列の確率を使う。
func TestEnemySkillListUsesEnemyChance(t *testing.T) {
	var name string
	for n := range enemySkillTable {
		name = n
		break
	}
	got := enemySkillList([]EnemySkillUse{{Name: name, Chance: 42}, {Name: "無い技", Chance: 10}})
	if len(got) != 1 || got[0].Name != name || got[0].Chance != 42 {
		t.Errorf("enemySkillList = %+v", got)
	}
}

// ボスは同じ技を2回続けて使わない。雑魚は続けて使う。ほかに技が無ければボスも続ける。
func TestBossDoesNotRepeatSkill(t *testing.T) {
	strong, weak := EnemySkill{Name: "強打", Power: 1, Chance: 100}, EnemySkill{Name: "弱打", Power: 1, Chance: 1}
	for _, c := range []struct {
		boss   bool
		skills []EnemySkill
		want   []int
	}{
		{true, []EnemySkill{strong, weak}, []int{1, 2, 1}},
		{true, []EnemySkill{strong}, []int{1, 1, 1}},
		{false, []EnemySkill{strong, weak}, []int{1, 1, 1}},
	} {
		s, _ := newBalanceTestBattle(balanceSetup{Level: 50, SkillLv: 1, Enemies: []string{EnemyDatabase[0].Name}})
		e := &s.enemies[0]
		e.Skills = c.skills
		e.NoRepeatSkill = c.boss
		s.actingEnemySlot = 0
		var picks []int
		for range 3 {
			s.chooseEnemyAction()
			picks = append(picks, s.enemyChosenSkill)
		}
		if !slices.Equal(picks, c.want) {
			t.Errorf("boss=%v 技%d個: picks = %v, want %v", c.boss, len(c.skills), picks, c.want)
		}
	}
}

// 「もう1回この技をやる」技は、2回続けて出し、3回目は無い。
func TestEnemySkillRepeat(t *testing.T) {
	s, _ := newBalanceTestBattle(balanceSetup{Level: 50, SkillLv: 1, Enemies: []string{EnemyDatabase[0].Name}})
	e := &s.enemies[0]
	e.Skills = []EnemySkill{{Name: "二連", Power: 1, Repeat: true, Chance: 100, Knockback: 10, ReturnPosition: 40}}
	s.actingEnemySlot = 0
	s.enemyIsActing = true

	s.chooseEnemyAction()
	if s.enemyChosenSkill != 1 {
		t.Fatalf("技を選ばない: %d", s.enemyChosenSkill)
	}
	s.rollEnemyAction()
	if s.pendingEnemySkillName != "二連" || s.pendingEnemyKnockback != 10 {
		t.Errorf("1回目: 技 = %q, ノックバック = %v", s.pendingEnemySkillName, s.pendingEnemyKnockback)
	}
	if !s.startEnemyRepeat() || s.enemyWindupTimer <= 0 {
		t.Fatal("2回目の構えに入らない")
	}
	s.rollEnemyAction()
	if s.pendingEnemySkillName != "二連" {
		t.Errorf("2回目: 技 = %q", s.pendingEnemySkillName)
	}
	if s.startEnemyRepeat() {
		t.Error("3回目に入った")
	}
}

// 技を使ったあとの戻り位置は 100 - CT。
func TestEnemySkillReturnPositionFromCT(t *testing.T) {
	for name, sk := range enemySkillTable {
		if sk.ReturnPosition < 0 || sk.ReturnPosition > 100 {
			t.Errorf("技「%s」の戻り位置 %v", name, sk.ReturnPosition)
		}
		if strings.ContainsAny(name, "、, /") {
			t.Errorf("技「%s」の名前に区切りの文字がある", name)
		}
	}
}

// bossPicks は、ボスの残りHPを1000分のhpにして1回ずつ番を回し、出した技の名前を返す。
func bossPicks(t *testing.T, key string, hps []int, roll int) []string {
	t.Helper()
	e := newEnemyUnit(&Game{}, key, BossDatabase[key])
	e.MaxHP = 1000
	var out []string
	for _, hp := range hps {
		e.HP = hp
		e.LastSkill = pickEnemySkill(&e, fixedRoll(roll))
		name := ""
		if e.LastSkill > 0 {
			name = e.Skills[e.LastSkill-1].Name
		}
		out = append(out, name)
	}
	return out
}

// 続きの技は、元の技の次の番に必ず出る。
func TestBossSkillChains(t *testing.T) {
	for _, c := range []struct {
		boss string
		roll int
		want []string
	}{
		{"boss_1", 0, []string{"一度目のノック", "二度目のノック", "三度目のノック", "一度目のノック"}},
		{"boss_2", 20, []string{"胃液生産", "胃液放射", "胃液生産"}},
		{"boss_3", 50, []string{"運命の宣告", "運命の呪音", "運命の宣告"}},
	} {
		if got := bossPicks(t, c.boss, slices.Repeat([]int{1000}, len(c.want)), c.roll); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.boss, got, c.want)
		}
	}
}

// ボス4は残りHPで使う技が変わる。
func TestBoss4Phases(t *testing.T) {
	for _, c := range []struct {
		name string
		hps  []int
		roll int
		want []string
	}{
		{"段階の境目", []int{1000, 799, 599, 399}, 0, []string{"スマッシュ=Ω", "ヒャッコルマジック=Ω", "エレクトロパンチ=Ω", "アックスメテオ=Ω"}},
		{"ちょうど80%・60%・40%・20%", []int{800, 600, 400, 200}, 0, []string{"スマッシュ=Ω", "ヒャッコルマジック=Ω", "エレクトロパンチ=Ω", "アックスメテオ=Ω"}},
		{"カウントダウン", []int{199, 190, 180, 170, 160, 150, 140, 130}, 99, []string{"空白の時間", "5", "4", "3", "2", "1", "万物を裏返す禁断の鏡世界", "5"}},
		{"6%ちょうどはまだ前の段階", []int{199, 60, 59}, 0, []string{"空白の時間", "絶望の硝子", "鏡が割れた…！"}},
		{"カウントダウンの途中で6%未満", []int{199, 190, 180, 50, 40, 30}, 99, []string{"空白の時間", "5", "4", "鏡が割れた…！", "抵抗", "抵抗"}},
		{"一気に6%未満なら空白の時間はとばす", []int{300, 50, 40, 100, 30}, 0, []string{"アックスメテオ=Ω", "鏡が割れた…！", "抵抗", "絶望の硝子", "抵抗"}},
		{"同じ技は続けて使わない", []int{1000, 1000, 1000}, 0, []string{"スマッシュ=Ω", "クラッシュサークル=Ω", "スマッシュ=Ω"}},
	} {
		if got := bossPicks(t, "boss_4", c.hps, c.roll); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
