package main

import (
	"math"
	"slices"
	"testing"
)

// 味方を選ぶ画面の説明は、覚えている一番上のLvではなく、選んだLvのもの。
func TestAllyTargetDescriptionUsesChosenLevel(t *testing.T) {
	s, _ := newBalanceTestBattle(balanceSetup{Level: 50, SkillLv: 3, Enemies: []string{EnemyDatabase[0].Name}})
	for p := range partySize {
		for i, sk := range s.game.CharacterSkills(p) {
			for lv := range sk.Levels {
				s.waitingActor, s.pendingSkill, s.lastSkillLevel[p][i] = p, i+1, lv+1
				if got, want := s.targetSelectDescription(), sk.Levels[lv].Description; got != want {
					t.Errorf("%s Lv%d: %q, want %q", sk.Name, lv+1, got, want)
				}
			}
		}
	}
}

// たいき中に味方が倒されたら、通常攻撃でも技でも、解けた知らせが次の人の番の前に出る。
func TestWaitCancelNoticeIsShown(t *testing.T) {
	const notice = "味方が倒れたため連携待機が解除された"
	for _, skill := range []string{"", "粉砕撃"} {
		s, _ := newBalanceTestBattle(balanceSetup{Level: 50, SkillLv: 1, Enemies: []string{EnemyDatabase[0].Name}})
		s.enterWaitStance(0)
		s.enterWaitStance(1)
		s.waitingActor = -1
		s.battlePhase = phaseATB
		s.enemyIsActing, s.actingEnemySlot = true, 0
		s.pendingEnemySkillName = skill
		s.pendingEnemyHits = []pendingEnemyHit{{target: 1, dmg: s.game.PlayerHP[1]}}
		s.applyEnemyPendingHits()
		if s.battleLog != skill {
			t.Errorf("%q: 当たった直後の表示が%q", skill, s.battleLog)
		}
		shown := 0
		for range 60 * 4 {
			s.step(1.0 / 60)
			if s.battleLog == notice {
				shown++
			} else if shown > 0 {
				break
			} else if s.battlePhase == phasePlayerMenu {
				t.Fatalf("%q: 知らせより先に次の人の番になった", skill)
			}
		}
		if sec := float64(shown) / 60; sec < battleLogDuration-0.1 || sec > battleLogDuration+0.1 {
			t.Errorf("%q: 知らせが出ていたのは%.2f秒", skill, sec)
		}
		if s.waitCancelNotice {
			t.Errorf("%q: 知らせがまだ残っている", skill)
		}
	}
}

// 同じ相手に同時に出る数字は、同じ場所に1つずつ順番に出る。前の数字は次が
// 出たらすぐ消える。ほかの相手の数字は待たせない。
func TestDamagePopsTakeTurns(t *testing.T) {
	s := &BattleScene{}
	for v := 1; v <= 3; v++ {
		s.spawnPartyPop(1, DamagePop{Value: v, IsHeal: v < 3})
	}
	s.spawnPartyPop(2, DamagePop{Value: 9})
	if got := s.damagePops[3].Timer; got != 0 {
		t.Errorf("隣の味方の数字まで遅れた: %v", got)
	}

	shown := map[int]int{} // 数字ごとの、出ていたフレーム数
	var order []int
	both := 0
	for range 60 * 4 {
		s.updateDamagePops(1.0 / 60)
		n := 0
		for _, p := range s.damagePops {
			if p.Timer < 0 || p.Value == 9 {
				continue
			}
			n++
			if shown[p.Value] == 0 {
				order = append(order, p.Value)
			}
			shown[p.Value]++
		}
		if n > 1 {
			both++
		}
	}
	if !slices.Equal(order, []int{1, 2, 3}) {
		t.Errorf("出た順 %v", order)
	}
	if limit := 2 * int(math.Ceil(damagePopReplaceFade*60)+1); both > limit {
		t.Errorf("2つ一緒に見えているのが%dフレーム(%dまで)", both, limit)
	}
	for v := 1; v <= 3; v++ {
		if sec := float64(shown[v]) / 60; sec < damagePopGap {
			t.Errorf("%d番目の数字が%.2f秒しか出ない", v, sec)
		}
	}
	if len(s.damagePops) != 0 {
		t.Errorf("消えない数字がある: %+v", s.damagePops)
	}
}
