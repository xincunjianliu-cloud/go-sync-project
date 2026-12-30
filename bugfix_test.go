package main

import (
	"math"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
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
		s := &FieldScene{game: &Game{}, playerCfg: gamePlayerConfig(t)}
		s.isCutscene = true
		s.cutsceneRoute = []MoveStep{{Dir: 0, Dist: dist}}
		s.applyDialogue(BossDialogue{Commands: []EventCommand{{Text: "テスト"}}})
		s.cseFadeMode = cseFadeWait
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
	s.pendingRooftopKey = false
	s.skillUpgradeTutorialActive = true
	s.updateAutoSave(1.0 / 60)
	if s.autoSaveElapsed < autoSaveIntervalSeconds {
		t.Error("スキル強化の説明を見る前に保存した(または保存しようとした)")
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
	up := StatMod{Stat: StatAtk, Percent: 10, Seconds: 10}
	s.PlayerMods[0] = []StatMod{{Stat: StatAtk, Percent: -10, Seconds: 10}, up}
	if !s.applyItemToTargetInBattle(def, 0) || !slices.Equal(s.PlayerMods[0], []StatMod{up}) {
		t.Errorf("弱体だけが治っていない: %+v", s.PlayerMods[0])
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
	if len(s.PlayerMods[0]) != 0 {
		t.Error("倒れた味方に弱体が付いた")
	}
	if len(s.PlayerMods[1]) == 0 {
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

// たいき中に倒れた味方は、技で生き返ってもアイテムで生き返っても、行動順に戻って
// ゲージが進む。前は、アイテムだとアイコンが左端に止まったままだった。
func TestReviveAfterWaitDeathReturnsToTimeline(t *testing.T) {
	item, ok := GetItemDef("phoenix_down")
	if !ok {
		t.Fatal("復活のアイテムが無い")
	}
	for name, revive := range map[string]func(s *BattleScene){
		"技":    func(s *BattleScene) { s.revivePlayer(1, 25) },
		"アイテム": func(s *BattleScene) { s.applyItemToTargetInBattle(item, 1) },
	} {
		s := newAutoTestBattle(t, "enemy")
		s.enterWaitStance(1)
		s.applyEnemyHit(pendingEnemyHit{target: 1, dmg: 99999}, &enemyHitSounds{})
		if !s.deadWaitStuck[1] {
			t.Fatalf("%s: たいき中に倒れた扱いになっていない", name)
		}
		revive(s)
		if s.game.PlayerHP[1] <= 0 || !s.actorOnTrack(1) || s.playerPose[1] == poseDead {
			t.Errorf("%s: 行動順に戻っていない(HP=%d, 左端に固定=%v, 姿=%d)", name, s.game.PlayerHP[1], s.deadWaitStuck[1], s.playerPose[1])
		}
	}
}

// たいきしていた時点に巻き戻しても、巻き戻しをした本人のたいきは解けていて、
// また番が回ってくる。ほかの人のたいきは元に戻る。
func TestRewindReleasesActorsOwnWait(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	s.enterWaitStance(1)
	s.enterWaitStance(2)
	s.captureRewindSnapshot()
	s.rewindSnapshot.valid = true
	s.startAutoBattle() // オートにすると、たいきが解ける。
	s.game.BattleAuto = false
	s.openPlayerMenu(1)
	s.executeRewind()
	if s.waitStance[1] || len(s.waitOrder) != 1 || s.waitOrder[0] != 2 || !s.waitStance[2] {
		t.Fatalf("たいきの状態がおかしい: %v 順番%v", s.waitStance, s.waitOrder)
	}
	before := s.atbGauge[1]
	s.tickATB(0.1)
	if s.atbGauge[1] <= before {
		t.Errorf("巻き戻しをした味方のゲージが進まない(%v)", s.atbGauge[1])
	}
}

// 全滅したら、最後の攻撃で倒れた味方も倒れた姿になる。
func TestDefeatShowsEveryoneFallen(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	s.game.PlayerHP = [partySize]int{}
	s.checkBattleEnd()
	s.Update(1.0 / 60)
	for i, pose := range s.playerPose {
		if pose != poseDead {
			t.Errorf("%sが倒れた姿になっていない(姿=%d)", PlayerNames[i], pose)
		}
	}
}

// 鍵の宝箱ができる前のセーブ(keysが無い)から始めても、鍵の宝箱を開けられる。
func TestOldSaveCanOpenKeyChest(t *testing.T) {
	const path = "save_test_old_keys.json"
	if err := writeRuntimeFile(path, []byte(`{"current_map":"`+startMapPath+`","player_lv":[1,1,1,1]}`)); err != nil {
		t.Fatal(err)
	}
	data, err := loadGameFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &FieldScene{game: &Game{}, currentMap: startMapPath}
	s.game.applySaveData(data)
	s.openKeyChest(TiledObject{ID: 1}, "鍵a")
	if s.game.Keys["鍵a"] != 1 {
		t.Errorf("鍵 = %v", s.game.Keys)
	}
}

// たいきが解けて止まっている味方は、止まる時間がちょうど0になったときも、行動順の左端に戻る。
func TestWaitCancelHoldEndsExactlyAtZero(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	s.enterWaitStance(1)
	s.cancelWaitAfterDeath()
	s.waitCancelHold[1] = 0.5
	s.Update(0.5)
	if s.waitCancelHold[1] != 0 || s.atbGauge[1] >= atbMax {
		t.Errorf("止まる時間 = %v, ゲージ = %v", s.waitCancelHold[1], s.atbGauge[1])
	}
}

// 扉が開いた揺れは、知らせの窓が出ている間も止まり、画面がずれたままにならない。
func TestScreenShakeEndsBehindPopup(t *testing.T) {
	s := &FieldScene{game: &Game{}, screenShakeTimer: doorOpenShakeDuration}
	s.openCenterMessagePopupTimed("テスト", 10)
	for range 60 {
		s.Update(1.0 / 60)
	}
	if s.screenShakeX != 0 || s.screenShakeY != 0 || s.screenShakeTimer > 0 {
		t.Errorf("揺れが残っている(x%v y%v 残り%v秒)", s.screenShakeX, s.screenShakeY, s.screenShakeTimer)
	}
}

// イベントの暗転の間は、歩き終わっていても「調べる」のボタンを出さない。
func TestNoPromptDuringEventFade(t *testing.T) {
	s := &FieldScene{game: &Game{}, nearExamineEvent: true}
	if s.promptLabel() == "" {
		t.Fatal("ふだんは出る")
	}
	for _, mode := range []int{cseFadeWait, cseFadeDarken, cseFadeHold, cseFadeBrighten} {
		s.cseFadeMode = mode
		if got := s.promptLabel(); got != "" {
			t.Errorf("暗転(%d)の間に「%s」が出ている", mode, got)
		}
	}
}

// ミニマップの案内は、ドアの四角の真ん中を指す(目的地の印と同じ)。
func TestObjectiveDoorIsCenterOfDoor(t *testing.T) {
	if err := BuildObjectiveAndMapIndex(); err != nil {
		t.Fatal(err)
	}
	tmap, err := loadTiledMap(startMapPath)
	if err != nil {
		t.Fatal(err)
	}
	var want []mapDoor
	for obj, p := range eventObjects(tmap.Layers) {
		if to := p["targetmap"]; to != "" {
			want = append(want, mapDoor{to, obj.X + obj.Width/2, obj.Y + obj.Height/2})
		}
	}
	if got := mapConnectionGraph[startMapPath]; len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("ドア = %v, want %v", got, want)
	}
}

// 「敵が出る場所」の敵は、マップのチェックと同じ区切り(「、」「，」でもよい)で読む。
func TestEncounterNamesAcceptFullWidthComma(t *testing.T) {
	names := splitKeyNames("スライム1、スライム2， スライム3")
	for range 50 {
		for _, name := range rollEncounter(names, 3) {
			if !slices.Contains(names, name) || len(names) != 3 {
				t.Fatalf("%q が出た(%q から)", name, names)
			}
		}
	}
	if got := rollEncounter(splitKeyNames("、"), 3); got != nil {
		t.Errorf("敵がいない場所から %q が出た", got)
	}
}

// 小数の計算の誤差で、1少なく切り捨てない。
func TestPercentMathDoesNotLoseOne(t *testing.T) {
	if got := modifiedStat(100, []StatMod{{Stat: StatAtk, Percent: 15}}, StatAtk); got != 115 {
		t.Errorf("100の15%%アップ = %d", got)
	}
	if got := (SkillLevelData{HealMultiplierSingle: 0.7}).healAmount(90, false); got != 63 {
		t.Errorf("90の0.7倍の回復 = %d", got)
	}
	for n := range 101 {
		if got := percent(float64(n) / 100); got != n {
			t.Errorf("%d/100 = %d％", n, got)
		}
	}
}

// 全体に使っても、その前に1人を選んだときの相手は忘れない。
func TestAllTargetKeepsLastSingleTarget(t *testing.T) {
	s := newAutoTestBattle(t, "enemy")
	data := SkillLevelData{Target: TargetBoth, Ally: true}
	s.waitingActor, s.pendingSkill = 0, 1
	for _, c := range []struct{ choose, want int }{{2, 2}, {partySize, 2}, {1, 1}} {
		s.healTargetIndex = c.choose
		if !s.executeAllySkill(0, data) {
			t.Fatal("技を使えない")
		}
		s.waitingActor = 0
		if got := s.lastHealTarget[0]; got != c.want {
			t.Errorf("%dを選んだ後に覚えている相手 = %d, want %d", c.choose, got, c.want)
		}
	}
}

// 背景だけで中身の無い会話は開かず、背景も残さない(残ると、敵と出会う演出の後ろに出る)。
func TestEmptyTalkLeavesNoBackground(t *testing.T) {
	s := &FieldScene{game: &Game{}}
	s.startDialogue(BossDialogue{Background: "黒背景", Commands: []EventCommand{{Speaker: systemSpeaker, Text: cmdStopBGM}}})
	if s.isMsgActive || s.msgBackground != "" {
		t.Errorf("開いた = %v, 背景 = %q", s.isMsgActive, s.msgBackground)
	}
}

// メニューを開くと、スティックから指を離したことになる。
func TestReleaseStickForgetsTouch(t *testing.T) {
	s := &FieldScene{stickPointer: &pointer{touchID: 3}, stickDX: 50}
	s.releaseStick()
	if s.stickDX != 0 || s.stickDY != 0 || s.stickPointer != nil {
		t.Error("スティックが倒れたままになっている")
	}
}

// エンディングで終わる会話が始まったら、スタッフロールを先に読み込んでおく。
func TestEndingPreparedDuringTalk(t *testing.T) {
	assetStore.release(creditsPath)
	defer assetStore.release(creditsPath)
	g := &Game{}
	g.prefetchDialogueAssets(BossDialogue{Commands: []EventCommand{{Speaker: systemSpeaker, Text: cmdStartEnding}}})
	assetStore.mu.Lock()
	defer assetStore.mu.Unlock()
	if assetStore.jobs[creditsPath] == nil {
		t.Error("会話の間に読み込みが始まっていない")
	}
}

// drawCached は、中身か場所が変わったときだけ描き直す。
func TestDrawCachedRedrawsOnlyOnChange(t *testing.T) {
	screen, slot := ebiten.NewImage(100, 100), drawSlot{name: "テスト"}
	defer delete(cachedDrawings, slot)
	drawn := 0
	for i, c := range []struct {
		area  tapRect
		state int
		want  int
	}{
		{tapRect{x: 10, y: 20, w: 30, h: 40}, 1, 1},
		{tapRect{x: 10, y: 20, w: 30, h: 40}, 1, 1},
		{tapRect{x: 10, y: 20, w: 30, h: 40}, 2, 2},
		{tapRect{x: 10.5, y: 20, w: 30, h: 40}, 2, 3},
		{tapRect{x: 10.5, y: 20, w: 30, h: 40}, 2, 3},
	} {
		drawCached(screen, slot, c.area, c.state, func(dst *ebiten.Image) {
			drawn++
			if b := dst.Bounds(); b.Min.X != 10 || b.Min.Y != 20 || b.Max.X != int(math.Ceil(c.area.x+c.area.w)) || b.Max.Y != 60 {
				t.Errorf("%d回目: 描く範囲 = %v", i, b)
			}
		})
		if drawn != c.want {
			t.Errorf("%d回目までに描いた回数 = %d, want %d", i+1, drawn, c.want)
		}
	}
}

// 巻き戻し中の2回目は、1回目で倒れた敵には当てない(数字も出さない)。ほかに生きて
// いる敵がいれば、その敵にだけ当てる。
func TestRewindSecondHitSkipsDefeatedEnemy(t *testing.T) {
	for _, c := range []struct {
		name     string
		hp       [2]int
		attacks  bool // 2回目の攻撃をするか
		wantLeft int  // 2体目の残りHP(1回目の後)
	}{
		{"2体とも倒れた", [2]int{5, 5}, false, 0},
		{"1体だけ倒れた", [2]int{5, 100}, true, 90},
	} {
		s := newAutoTestBattle(t, "enemy")
		s.enemies = []EnemyUnit{s.enemies[0], s.enemies[0]}
		hits := func() (out []pendingPlayerHit) {
			for i := range s.enemies {
				s.enemies[i].HP = c.hp[i]
				out = append(out, pendingPlayerHit{slot: i, dmg: 10})
			}
			return out
		}
		s.waitingActor = 0
		s.pendingPlayerHits, s.pendingPlayerHits2 = hits(), hits()
		s.hitStopTimer = 0.01
		s.Update(1.0 / 60)
		if got := s.activeAttacker >= 0; got != c.attacks || s.enemies[1].HP != c.wantLeft {
			t.Errorf("%s: 2回目の攻撃 = %v, 2体目のHP = %d", c.name, got, s.enemies[1].HP)
		}
		for _, hit := range s.pendingPlayerHits {
			if s.enemies[hit.slot].HP <= 0 {
				t.Errorf("%s: 倒れた敵%dにもう1回当てようとしている", c.name, hit.slot)
			}
		}
	}
}

// ブロックを押している間は、ダッシュにならず、敵の出やすさも元に戻らない。
func TestPushingBlockIsNotDash(t *testing.T) {
	s := &FieldScene{game: &Game{IsDashing: true}, playerCfg: gamePlayerConfig(t), encounterWeight: 0.5}
	s.tileMap = TiledMap{Width: 10, Height: 10, TileWidth: 32, TileHeight: 32}
	b := &FieldBlock{ID: "a", X: 128, Y: 128, Width: 32, Height: 32}
	s.blocks, s.px, s.py = []*FieldBlock{b}, 128, 124
	s.beginPushingBlock(b)
	s.updateBlockPush(1.0/60, true)
	if !s.blockStepActive {
		t.Fatal("ブロックが動かない")
	}
	s.updateWalk(1.0 / 60)
	if s.isDashingNow || s.encounterWeight != 0.5 {
		t.Errorf("ダッシュ = %v, 敵の出やすさ = %v", s.isDashingNow, s.encounterWeight)
	}
}
