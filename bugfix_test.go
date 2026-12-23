package main

import (
	"math"
	"testing"
)

// カウンターの反撃で最後の敵が倒れても、戦闘が終わってリザルトに進む。
// 前は、敵の行動の待ち時間が切れたときに段階が戻り、逃げられないボス戦だと
// そこで進めなくなっていた。
func TestCounterKillEndsBattle(t *testing.T) {
	for _, evType := range []string{"enemy", "boss_test"} {
		s := newAutoTestBattle(t, evType)
		s.enemies = s.enemies[:1]
		s.enemies[0].HP = 1
		s.actingEnemySlot = 0
		s.counterTimer[0] = 30
		s.pendingEnemyHits = []pendingEnemyHit{{target: 0, dmg: 1}}
		s.pendingEnemyHitTier = hitTierWeak
		s.applyEnemyPendingHits()
		if s.enemies[0].HP != 0 || !s.isWon {
			t.Fatalf("%s: 反撃で倒せていない(HP=%d)", evType, s.enemies[0].HP)
		}
		for range 60 * 3 {
			s.Update(1.0 / 60)
			if s.battlePhase != phaseBattleEnd {
				t.Fatalf("%s: 勝った後に段階が%vに戻った", evType, s.battlePhase)
			}
		}
	}
}

// 歩く道順が暗転の始まる時間より短くても、イベントの会話まで進む。
func TestShortCutsceneRouteReachesMessage(t *testing.T) {
	for _, dist := range []float64{0, 8, 32, 200} {
		s := &FieldScene{game: &Game{}, playerCfg: DefaultFieldPlayerConfig()}
		s.isCutscene = true
		s.cutsceneRoute = []MoveStep{{Dir: 0, Dist: dist}}
		s.cutsceneMessage = "テスト"
		s.cseFadeMode = 1
		for range 60 * 10 {
			s.Update(1.0 / 60)
			if s.isMsgActive {
				break
			}
		}
		if !s.isMsgActive {
			t.Errorf("道順%vピクセルで会話が始まらない(isCutscene=%v, cseFadeMode=%d)", dist, s.isCutscene, s.cseFadeMode)
		}
	}
}

// ボスに勝って戻った直後は、勝った後の会話が始まる前なので自動で保存しない。
// そこで保存すると、読み込んだときに会話もその先の話も見られなくなる。
func TestAutoSaveWaitsForBossClearTalk(t *testing.T) {
	s := &FieldScene{game: &Game{AutoSaveEnabled: true}, justDefeatedBoss: 1, autoSaveElapsed: autoSaveIntervalSeconds}
	s.updateAutoSave(1.0 / 60)
	if s.autoSaveElapsed < autoSaveIntervalSeconds {
		t.Error("会話の前に保存した(または保存しようとした)")
	}
	s.justDefeatedBoss = 0
	s.pendingRooftopKey = true
	s.updateAutoSave(1.0 / 60)
	if s.autoSaveElapsed < autoSaveIntervalSeconds {
		t.Error("鍵をもらう前に保存した(または保存しようとした)")
	}
}

// マップの左端・上端の外(座標がマイナス)も壁にする。
func TestOutsideMapIsWall(t *testing.T) {
	s := &FieldScene{tileMap: TiledMap{Width: 10, Height: 10, TileWidth: 32, TileHeight: 32}}
	for _, r := range [][4]float64{{-20, 40, 4, 60}, {40, -20, 60, 4}, {300, 40, 330, 60}, {40, 300, 60, 330}} {
		if !s.rectHitsTerrain(r[0], r[1], r[2], r[3]) {
			t.Errorf("マップの外にはみ出す%vが通れる", r)
		}
	}
	if s.rectHitsTerrain(0, 0, 20, 20) {
		t.Error("左上のすみに立てない")
	}
}

// 全体に使う回復で、倒れている味方には何も起きない(回復の数字も出ない)。
func TestPartyItemSkipsDefeatedMembers(t *testing.T) {
	def := ItemDef{ID: "x", HealHPPercent: 30, CureDebuff: true}
	s := newAutoTestBattle(t, "enemy")
	s.game.PlayerHP[1] = 0
	if s.applyItemToTargetInBattle(def, 1) || s.game.PlayerHP[1] != 0 || len(s.damagePops) != 0 {
		t.Errorf("倒れた味方に効いた(HP=%d, 数字=%d個)", s.game.PlayerHP[1], len(s.damagePops))
	}
	s.PlayerDebuffs[0] = []Debuff{{Type: StatAtk, Percent: 10, Seconds: 10}}
	if !s.applyItemToTargetInBattle(def, 0) || len(s.PlayerDebuffs[0]) != 0 {
		t.Error("生きている味方の弱体が治らない")
	}
}

// 攻撃で倒れた味方に、その攻撃の弱体は付かない。
func TestEnemySkillDebuffSkipsDefeated(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	s.game.PlayerHP[0] = 1
	s.actingEnemySlot = 0
	s.pendingEnemySkillEffects = []SkillEffect{{Type: EffectDebuffDefBoth, Percent: 20, Seconds: 10}}
	s.pendingEnemyHits = []pendingEnemyHit{{target: 0, dmg: 5}, {target: 1, dmg: 1}}
	s.applyEnemyPendingHits()
	if len(s.PlayerDebuffs[0]) != 0 {
		t.Error("倒れた味方に弱体が付いた")
	}
	if len(s.PlayerDebuffs[1]) == 0 {
		t.Error("生きている味方に弱体が付かない")
	}
}

// 最大レベルのステータス画面は「123/0」ではなくMAXと出す。
func TestStatusExpTextAtMaxLevel(t *testing.T) {
	g := &Game{}
	g.PlayerLv[0], g.PlayerEXP[0], g.PlayerNextEXP[0] = 1, 3, 10
	g.PlayerLv[1] = maxPlayerLevel
	if got := statusExpText(g, 0); got != "3/10" {
		t.Errorf("ふつうのレベル: %q", got)
	}
	if got := statusExpText(g, 1); got != "MAX" {
		t.Errorf("最大レベル: %q", got)
	}
}

// 薄くした色は、光らずに本当に薄くなる(R・G・BがAを超えない)。
func TestScaleAlphaKeepsPremultiplied(t *testing.T) {
	for _, f := range []float64{0, 0.25, 0.5, 1} {
		c := scaleAlpha(popColorCrit, f)
		if c.R > c.A || c.G > c.A || c.B > c.A {
			t.Errorf("%v倍: %v", f, c)
		}
	}
	if got := scaleAlpha(popColorCrit, 1); got != popColorCrit {
		t.Errorf("1倍で色が変わった: %v", got)
	}
}

// 設定ファイルの数字がおかしくても、決まった範囲に直して読む。
func TestLoadSettingsClampsValues(t *testing.T) {
	old, readErr := readRuntimeFile(settingsFilePath)
	t.Cleanup(func() {
		if readErr == nil {
			_ = writeRuntimeFile(settingsFilePath, old)
		}
	})
	if err := writeRuntimeFile(settingsFilePath, []byte(`{"messageSpeed":9,"bgmVolume":7,"seVolume":-1,"masterVolume":3}`)); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings()
	if s.MessageSpeed < 0 || s.MessageSpeed > 2 {
		t.Errorf("文字の速さが%d", s.MessageSpeed)
	}
	for _, v := range []float64{s.BGMVolume, s.SEVolume, s.MasterVolume} {
		if v < 0 || v > 1 || math.IsNaN(v) {
			t.Errorf("音量が%v", v)
		}
	}
}
