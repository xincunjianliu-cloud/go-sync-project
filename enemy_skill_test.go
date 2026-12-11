package main

import (
	"strings"
	"testing"
)

// 敵・ボスの技(スプレッドシートの技の列)が、すべてenemySkillTableにあり、
// 発動条件を足しても100%をこえないこと。
func TestEnemySkillNamesExist(t *testing.T) {
	check := func(owner string, names []string) {
		total := 0
		for _, name := range names {
			sk, ok := enemySkillTable[name]
			if !ok {
				t.Errorf("%s の技「%s」がenemySkillTableにありません", owner, name)
			}
			total += sk.Chance
		}
		if total > 100 {
			t.Errorf("%s の技の発動条件の合計が%d%%", owner, total)
		}
	}
	for _, e := range EnemyDatabase {
		check(e.Name, e.Skills)
	}
	for key, b := range BossDatabase {
		check(key, b.Skills)
	}
}

// 敵の技は必ずダメージを持つこと(威力0だと「0」のダメージ表示が出る)。
func TestEnemySkillsDealDamage(t *testing.T) {
	for name, sk := range enemySkillTable {
		if sk.Power <= 0 {
			t.Errorf("技「%s」の威力が0以下です", name)
		}
		if sk.Name != name {
			t.Errorf("技「%s」のNameが「%s」", name, sk.Name)
		}
	}
}

// 発動条件の%どおりに技を選び、残りは通常攻撃。MPが足りない技は通常攻撃。
func TestPickEnemySkill(t *testing.T) {
	skills := []EnemySkill{{Name: "a", Chance: 70}, {Name: "b", Chance: 20, MPCost: 5}}
	for _, c := range []struct{ mp, roll, want int }{
		{0, 0, 1}, {0, 69, 1}, {5, 70, 2}, {5, 89, 2}, {5, 90, 0}, {5, 99, 0},
		{4, 70, 0}, // MP不足
	} {
		if got := pickEnemySkill(skills, c.mp, c.roll); got != c.want {
			t.Errorf("pickEnemySkill(mp=%d, roll=%d) = %d, want %d", c.mp, c.roll, got, c.want)
		}
	}
	if got := pickEnemySkill(nil, 0, 0); got != 0 {
		t.Errorf("技なし = %d", got)
	}
}

// 「もう1回この技をやる」技は、MPを1回分だけ使って2回続けて出し、
// 2回目からはもう繰り返さない。
func TestEnemySkillRepeat(t *testing.T) {
	s, _ := newBalanceTestBattle(balanceSetup{Level: 50, SkillLv: 1, Enemies: []string{EnemyDatabase[0].Name}})
	e := &s.enemies[0]
	e.Skills = []EnemySkill{{Name: "二連", Power: 1, Repeat: true, Chance: 100, MPCost: 5, Knockback: 10, ReturnPosition: 40}}
	e.MP = 7
	s.actingEnemySlot = 0
	s.enemyIsActing = true

	s.chooseEnemyAction()
	if s.enemyChosenSkill != 1 {
		t.Fatalf("技を選ばない: %d", s.enemyChosenSkill)
	}
	s.rollEnemyAction()
	if e.MP != 2 || s.pendingEnemySkillName != "二連" || s.pendingEnemyKnockback != 10 {
		t.Errorf("1回目: MP = %d, 技 = %q, ノックバック = %v", e.MP, s.pendingEnemySkillName, s.pendingEnemyKnockback)
	}
	if !s.startEnemyRepeat() || s.enemyWindupTimer <= 0 {
		t.Fatal("2回目の構えに入らない")
	}
	s.rollEnemyAction()
	if e.MP != 2 || s.pendingEnemySkillName != "二連" {
		t.Errorf("2回目: MP = %d, 技 = %q", e.MP, s.pendingEnemySkillName)
	}
	if s.startEnemyRepeat() {
		t.Error("3回目に入った")
	}

	// MPが足りないと通常攻撃。
	s.chooseEnemyAction()
	if s.enemyChosenSkill != 0 {
		t.Errorf("MP %d で技を選んだ", e.MP)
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
