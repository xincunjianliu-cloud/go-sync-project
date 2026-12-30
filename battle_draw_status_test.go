package main

import (
	"image/color"
	"slices"
	"testing"
)

// アイコンは上げ下げの差で出す。
func TestStatNet(t *testing.T) {
	buffs := []Buff{{Type: StatAtk, Percent: 30, Seconds: 5}, {Type: StatDef, Percent: 20, Seconds: 5}}
	debuffs := []Debuff{{Type: StatDef, Percent: 20, Seconds: 5}, {Type: StatMat, Percent: 10, Seconds: 5}}
	if got, want := statNet(buffs, debuffs), [statKindCount]int{30, -10, 0, 0}; got != want {
		t.Errorf("上げ下げの差 = %v, want %v", got, want)
	}
}

// もうすぐ切れるか弱まるものだけ点滅する。
func TestStatEnding(t *testing.T) {
	atk := func(percent int, seconds float64) Buff {
		return Buff{Type: StatAtk, Percent: percent, Seconds: seconds}
	}
	down := func(percent int, seconds float64) Debuff {
		return Debuff{Type: StatAtk, Percent: percent, Seconds: seconds}
	}
	for _, c := range []struct {
		name    string
		buffs   []Buff
		debuffs []Debuff
		want    bool
	}{
		{"まだ長い", []Buff{atk(50, 5.1)}, nil, false},
		{"もうすぐ切れる", []Buff{atk(50, 5)}, nil, true},
		{"かけ直した", []Buff{atk(50, 3), atk(50, 30)}, nil, false},
		{"弱いほうだけ切れる", []Buff{atk(20, 3), atk(50, 30)}, nil, false},
		{"強いほうが切れて弱まる", []Buff{atk(50, 3), atk(20, 30)}, nil, true},
		{"かばうは秒数で切れない", []Buff{{Type: StatAtk, Percent: 50, Cover: true}}, nil, false},
		{"デバフがもうすぐ切れる", nil, []Debuff{down(30, 2)}, true},
		{"デバフが先に切れてもっと上がる", []Buff{atk(50, 30)}, []Debuff{down(20, 2)}, false},
		{"バフが先に切れて下がる側になる", []Buff{atk(50, 2)}, []Debuff{down(20, 30)}, true},
		{"何も無い", nil, nil, false},
	} {
		if got := statEnding(c.buffs, c.debuffs); got != [statKindCount]bool{StatAtk: c.want} {
			t.Errorf("%s: 点滅 = %v, want 攻撃だけ%v", c.name, got, c.want)
		}
	}
}

// 点滅は、はっきり見える所と薄い所を行き来し、消えきらない。
func TestStatBlinkAlpha(t *testing.T) {
	if a := statBlinkAlpha(0); a != 1 {
		t.Errorf("始まりの濃さ = %v, want 1", a)
	}
	if a := statBlinkAlpha(statBlinkPeriod / 2); a < statBlinkMinAlpha-1e-9 || a > statBlinkMinAlpha+1e-9 {
		t.Errorf("いちばん薄いとき = %v, want %v", a, statBlinkMinAlpha)
	}
}

func TestHPValueColor(t *testing.T) {
	for _, c := range []struct {
		hp   int
		want color.RGBA
	}{{200, uiColorText}, {51, uiColorText}, {50, uiColorDanger}, {1, uiColorDanger}, {0, uiColorText}} {
		if got := hpValueColor(c.hp, 200, uiColorText); got != c.want {
			t.Errorf("HP %d/200 の色 = %v, want %v", c.hp, got, c.want)
		}
	}
}

// 弱点の属性の技で当てたときだけ、弱点に当たったことにする。
func TestWeaknessHit(t *testing.T) {
	for _, resist := range []int{-20, 0, 20} {
		s := newAutoTestBattle(t, "enemy")
		p, skill := 0, slices.IndexFunc(s.game.CharacterSkills(0), func(k SkillDef) bool { return k.Levels[0].Element == ElemFire })
		if skill < 0 {
			t.Fatal("史郎に炎の技が無い")
		}
		s.enemies[0].ElementResist = [elementalTypeCount]int{resist, 0, 0, 0}
		s.waitingActor, s.targetIndex, s.pendingSkill, s.lastSkillLevel[p][skill] = p, 0, skill+1, 1
		s.game.PlayerMP[p] = 999
		s.executeAttackSkill(p)
		if got, want := s.pendingPlayerHits[0].weak, resist < 0; got != want {
			t.Errorf("耐性%d: 弱点 = %v, want %v", resist, got, want)
		}
	}
}

// 薄いアイコンの出る所と、行動の後に本当に戻る所は同じ。
func TestNextTurnPreviewMatchesLanding(t *testing.T) {
	setup := func(p int) *BattleScene {
		s := newAutoTestBattle(t, "enemy")
		s.game.PlayerHP[p] = max(s.game.PlayerHP[p], 1)
		s.waitingActor, s.battlePhase, s.commandIndex = p, phasePlayerMenu, cmdNormalAttack
		s.atbGauge[p] = atbMax
		return s
	}
	check := func(name string, s *BattleScene, returnPos float64) {
		t.Helper()
		p := s.waitingActor
		want, ok := s.nextTurnPreview()
		if !ok {
			t.Errorf("%s: 戻る位置が出ない", name)
			return
		}
		s.resetPlayerGaugeTo(p, returnPos)
		if s.atbGauge[p] != want {
			t.Errorf("%s: 予想 %v, 実際 %v", name, want, s.atbGauge[p])
		}
	}
	for p := range partySize {
		check("たたかう", setup(p), normalAttackReturnPosition)
		for i, sk := range setup(p).game.CharacterSkills(p) {
			for lv := range sk.Levels {
				s := setup(p)
				s.game.PlayerLv[p], s.game.PlayerSkillLv[p][i] = 99, lv+1
				s.battlePhase, s.skillIndex, s.skillLevelCursors[p][i] = phaseSkillMenu, i, lv+1
				check(sk.Name, s, sk.Levels[lv].ReturnPosition)

				s = setup(p)
				s.battlePhase, s.pendingSkill, s.lastSkillLevel[p][i] = phaseTargetSelect, i+1, lv+1
				check(sk.Name+"の相手選び", s, sk.Levels[lv].ReturnPosition)
			}
		}
	}
	s := setup(0)
	def, _ := GetItemDef("potion")
	s.battlePhase, s.pendingItemID = phaseItemTarget, def.ID
	check(def.Name, s, def.ReturnPosition)

	for _, cmd := range []int{cmdWait, cmdFlee, cmdSkill, cmdItem, cmdRewind} {
		s := setup(0)
		s.commandIndex = cmd
		if _, ok := s.nextTurnPreview(); ok {
			t.Errorf("コマンド%dで戻る位置が出る", cmd)
		}
	}
}
