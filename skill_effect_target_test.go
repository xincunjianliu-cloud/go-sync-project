package main

import "testing"

// 効果の対象がある効果は、攻撃・補助・自分に使う技のどれでも、技の対象では
// なくその相手にかかる。無敵の敵と倒れた味方にはかからない。
func TestPartySkillEffectTargets(t *testing.T) {
	effects := []SkillEffect{
		{Type: EffectBuffPhysAtkUp, To: EffectToSelf, Percent: 20, Seconds: 10},
		{Type: EffectBuffMagicDefUp, To: EffectToAllies, Percent: 30, Seconds: 10},
		{Type: EffectDebuffMagicAtk, To: EffectToEnemies, Percent: 40, Seconds: 10},
	}
	for name, c := range map[string]struct {
		data SkillLevelData
		own  EffectType // 技の対象にかかる効果
		use  func(s *BattleScene, data SkillLevelData)
	}{
		"攻撃": {SkillLevelData{Target: TargetSingle, PowerSingle: 100}, EffectDebuffPhysicalDef, func(s *BattleScene, _ SkillLevelData) { s.executeAttackSkill(0) }},
		"補助": {SkillLevelData{Target: TargetSingle, Ally: true}, EffectBuffPhysDefUp, func(s *BattleScene, data SkillLevelData) {
			s.healTargetIndex = 1
			if !s.executeAllySkill(0, data) {
				t.Error("補助の技を使えない")
			}
		}},
		"かばう": {SkillLevelData{Target: TargetSelf, CoverCount: 2}, EffectBuffPhysDefUp, func(s *BattleScene, _ SkillLevelData) { s.executeSelfSkill() }},
	} {
		keepStatTables(t)
		s := newAutoTestBattle(t, "enemy")
		s.enemies = append(s.enemies, s.enemies[0])
		s.enemies[2].InvincibleTimer = 10
		s.game.PlayerHP[3] = 0
		c.data.Effects = append([]SkillEffect{{Type: c.own, Percent: 50, Seconds: 10}}, effects...)
		sk := characterSkillSets[0][0]
		sk.Levels = []SkillLevelData{c.data}
		characterSkillSets[0] = append([]SkillDef{sk}, characterSkillSets[0][1:]...)
		s.waitingActor, s.pendingSkill, s.targetIndex = 0, 1, 0
		c.use(s, c.data)

		for i, want := range [partySize][2]int{{20, 30}, {0, 30}, {0, 30}, {0, 0}} {
			if got := [2]int{BuffPercent(s.PlayerBuffs[i], StatAtk), BuffPercent(s.PlayerBuffs[i], StatMdf)}; got != want {
				t.Errorf("%s: %d人目の物攻・魔防 = %v, want %v", name, i, got, want)
			}
		}
		for i, want := range []int{40, 40, 0} {
			if got := DebuffPercent(s.enemies[i].Debuffs, StatMat); got != want {
				t.Errorf("%s: %d体目の魔攻ダウン = %d, want %d", name, i, got, want)
			}
		}
		own := [3]int{DebuffPercent(s.enemies[0].Debuffs, StatDef), BuffPercent(s.PlayerBuffs[1], StatDef), BuffPercent(s.PlayerBuffs[0], StatDef)}
		want := map[string][3]int{"攻撃": {50, 0, 0}, "補助": {0, 50, 0}, "かばう": {0, 0, 50}}[name]
		if own != want || DebuffPercent(s.enemies[1].Debuffs, StatDef) != 0 {
			t.Errorf("%s: 技の対象への効果 = %v, want %v", name, own, want)
		}
		if name == "かばう" { // かばい終わっても、ほかの相手への効果は秒数のまま残る
			s.PlayerBuffs[0] = withoutCoverBuffs(s.PlayerBuffs[0])
			if BuffPercent(s.PlayerBuffs[0], StatDef) != 0 || BuffPercent(s.PlayerBuffs[0], StatAtk) != 20 {
				t.Errorf("かばい終わった後 = %+v", s.PlayerBuffs[0])
			}
		}
	}
	if got := effectText(effects[1]); got != "味方全員の魔防アップ 30％ 10秒" {
		t.Errorf("お試しモードの書き方 = %q", got)
	}
}
