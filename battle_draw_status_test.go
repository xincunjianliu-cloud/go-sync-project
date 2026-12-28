package main

import (
	"slices"
	"testing"

	"my-rpg/internal/statsheet"
)

// 敵のアイコンは上げ下げの差で出し、防御が1になっている間は必ず下向きにする。
func TestEnemyStatNet(t *testing.T) {
	e := EnemyUnit{
		Buffs:   []Buff{{Type: StatAtk, Percent: 30, Seconds: 5}, {Type: StatDef, Percent: 20, Seconds: 5}},
		Debuffs: []Debuff{{Type: StatDef, Percent: 20, Seconds: 5}, {Type: StatMat, Percent: 10, Seconds: 5}},
	}
	if got, want := e.statNet(), [statKindCount]int{30, -10, 0, 0}; got != want {
		t.Errorf("上げ下げの差 = %v, want %v", got, want)
	}
	e.WeakTimer, e.WeakDefToOne = 5, true
	if got := e.statNet(); got[StatDef] >= 0 || got[StatMdf] >= 0 {
		t.Errorf("防御が1の間のアイコン = %v", got)
	}
}

func TestPartyStatusLabels(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	if got := s.partyStatusLabels(0); len(got) != 0 {
		t.Errorf("何も無いのに %v", got)
	}
	s.sealTimer[0] = 58.2
	s.counterTimer[0] = 0.1
	s.coverCount[0] = 2
	s.guardCount[0] = 1
	want := []partyStatusLabel{{"金縛り 59秒", true}, {"カウンター 1秒", false}, {"かばう 2回", false}, {"守りの祈り 1回", false}}
	if got := s.partyStatusLabels(0); !slices.Equal(got, want) {
		t.Errorf("状態 = %v, want %v", got, want)
	}
	s.sealTimer[0] = statsheet.UntilBattleEnd - 600
	if got := s.partyStatusLabels(0); got[0].text != "金縛り" {
		t.Errorf("戦闘が終わるまでの金縛り = %v", got[0])
	}
	s.game.PlayerHP[0] = 0
	if got := s.partyStatusLabels(0); len(got) != 0 {
		t.Errorf("倒れているのに %v", got)
	}
}

// 状態は4つ並んでも、次の人の行とのあいだ(partyStepY)から大きくはみ出さない。
func TestPartyStatusLabelsFitRow(t *testing.T) {
	if h := 4 * partyStatusLineH; h > partyStepY+partyStatusLineH/2 {
		t.Errorf("4つ並べた高さ%.0fが1人分(%.0f)を大きくこえる", h, partyStepY)
	}
}
