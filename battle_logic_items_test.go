package main

import "testing"

func TestFirstValidTarget(t *testing.T) {
	valid := func(i int) bool { return i == 1 || i == 3 }
	if got := firstValidTarget(2, 4, valid); got != 1 {
		t.Errorf("invalid saved target should fall back to top valid target: got %d, want 1", got)
	}
	if got := firstValidTarget(3, 4, valid); got != 3 {
		t.Errorf("valid saved target should be retained: got %d, want 3", got)
	}
}

// スクロールバーは、見えている段の上端から下端までで、画面の中に収まる。
func TestBattleItemScrollBarTrackMatchesVisibleRows(t *testing.T) {
	const count = 10
	_, trackY, trackHeight, _, _, ok := battleSubGrid.scrollBar(count, 0)
	if !ok {
		t.Fatal("scrollbar hidden when items overflow")
	}
	first := battleSubGrid.cellAt(count, 0, 0)
	last := battleSubGrid.cellAt(count, battleSubGrid.visibleLines(count)*battleSubGrid.cols-1, 0)
	if trackY != first.y || trackY+trackHeight != last.y+last.h {
		t.Errorf("battle scrollbar track = y %.1f〜%.1f, want %.1f〜%.1f",
			trackY, trackY+trackHeight, first.y, last.y+last.h)
	}
	if trackY+trackHeight > gameHeight {
		t.Errorf("スクロールバーの下端%.1fが画面の外に出る", trackY+trackHeight)
	}
}

func TestBattleCanUseHPItemAtFullHealth(t *testing.T) {
	g := &Game{}
	for i := range partySize {
		g.PlayerHP[i] = 100
		g.PlayerMaxHP[i] = 100
	}
	potion, ok := GetItemDef("potion")
	if !ok {
		t.Fatal("GetItemDef(potion) failed")
	}

	scene := &BattleScene{game: g}
	if !scene.applyItemToTargetInBattle(potion, 0) {
		t.Fatal("battle HP item at full health = unusable, want usable")
	}
	if g.PlayerHP[0] != 100 {
		t.Fatalf("HP after full-health item use = %d, want 100", g.PlayerHP[0])
	}
	if len(scene.damagePops) != 1 || scene.damagePops[0].Value != 50 {
		t.Fatalf("full-health potion popups = %+v, want one popup with value 50", scene.damagePops)
	}

	if _, _, applied := applyItemEffect(g, potion, 0); applied {
		t.Fatal("field item at full health = applied, want false")
	}
}

// 戦闘中は、MPが満タンの味方にもMP回復アイテムを使える。フィールドでは使えない。
func TestBattleCanUseMPItemAtFullMP(t *testing.T) {
	ether, ok := GetItemDef("ether")
	if !ok {
		t.Fatal("GetItemDef(ether) failed")
	}
	for _, mp := range []int{80, 75} {
		g := &Game{}
		g.PlayerHP[0], g.PlayerMaxHP[0] = 100, 100
		g.PlayerMP[0], g.PlayerMaxMP[0] = mp, 80
		scene := &BattleScene{game: g}
		if !scene.applyItemToTargetInBattle(ether, 0) {
			t.Fatalf("MP %d/80: battle MP item = unusable, want usable", mp)
		}
		if g.PlayerMP[0] != 80 {
			t.Errorf("MP %d/80: MP after use = %d, want 80", mp, g.PlayerMP[0])
		}
		if len(scene.damagePops) != 1 || !scene.damagePops[0].IsMP || scene.damagePops[0].Value != ether.HealMP {
			t.Errorf("MP %d/80: popups = %+v, want one MP popup with value %d", mp, scene.damagePops, ether.HealMP)
		}
	}

	g := &Game{}
	g.PlayerHP[0], g.PlayerMaxHP[0] = 100, 100
	g.PlayerMP[0], g.PlayerMaxMP[0] = 80, 80
	if _, _, applied := applyItemEffect(g, ether, 0); applied {
		t.Error("field MP item at full MP = applied, want false")
	}
	g.PlayerHP[0] = 0
	if (&BattleScene{game: g}).applyItemToTargetInBattle(ether, 0) {
		t.Error("MP item on dead target = usable, want false")
	}
}

func TestBattleItemHPNumberShowsConfiguredAmount(t *testing.T) {
	tests := []struct {
		name        string
		itemID      string
		hp          int
		maxHP       int
		wantDisplay int
		wantHP      int
	}{
		{"partially healed", "potion", 95, 100, 50, 100},
		{"percent heal", "elixir", 90, 100, 100, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &Game{}
			g.PlayerHP[0], g.PlayerMaxHP[0] = tt.hp, tt.maxHP
			def, ok := GetItemDef(tt.itemID)
			if !ok {
				t.Fatalf("GetItemDef(%q) failed", tt.itemID)
			}
			scene := &BattleScene{game: g}
			if !scene.applyItemToTargetInBattle(def, 0) {
				t.Fatal("item use failed")
			}
			if g.PlayerHP[0] != tt.wantHP {
				t.Errorf("HP = %d, want %d", g.PlayerHP[0], tt.wantHP)
			}
			if len(scene.damagePops) != 1 || scene.damagePops[0].Value != tt.wantDisplay {
				t.Errorf("HP popup = %+v, want one popup with value %d", scene.damagePops, tt.wantDisplay)
			}
		})
	}
}

func TestBattleFullHealthItemDoesNotAllowInvalidTargets(t *testing.T) {
	g := &Game{}
	g.PlayerHP[0] = 100
	g.PlayerMaxHP[0] = 100
	revive, ok := GetItemDef("phoenix_down")
	if !ok {
		t.Fatal("GetItemDef(phoenix_down) failed")
	}

	scene := &BattleScene{game: g}
	if scene.applyItemToTargetInBattle(revive, 0) {
		t.Fatal("revive item on living target = usable, want false")
	}
	g.PlayerHP[0] = 0
	potion, ok := GetItemDef("potion")
	if !ok {
		t.Fatal("GetItemDef(potion) failed")
	}
	if scene.applyItemToTargetInBattle(potion, 0) {
		t.Fatal("HP item on dead target = usable, want false")
	}
}

func TestItemRecoveryEffects(t *testing.T) {
	g := &Game{}
	g.PlayerHP[0], g.PlayerMaxHP[0] = 10, 400
	g.PlayerMP[0], g.PlayerMaxMP[0] = 0, 80

	// アイテムの数値はシートで変わるので、ここで決めたアイテムで確かめる。
	bandage := ItemDef{ID: "legendary_bandage", Target: TargetSingle, HealHP: 300}
	hp, _, applied := applyItemEffect(g, bandage, 0)
	if !applied || hp != 300 || g.PlayerHP[0] != 310 {
		t.Fatalf("legendary bandage HP = %d (applied=%t, total=%d), want 300 and 310", hp, applied, g.PlayerHP[0])
	}

	energy := ItemDef{ID: "legendary_energy_drink", Target: TargetSingle, HealMP: 50}
	_, mp, applied := applyItemEffect(g, energy, 0)
	if !applied || mp != 50 || g.PlayerMP[0] != 50 {
		t.Fatalf("legendary energy drink MP = %d (applied=%t, total=%d), want 50 and 50", mp, applied, g.PlayerMP[0])
	}

	revive := ItemDef{ID: "phoenix_down", Target: TargetSingle, HealHPPercent: 25, Revive: true}
	g.PlayerHP[1], g.PlayerMaxHP[1] = 0, 200
	hp, _, applied = applyItemEffect(g, revive, 1)
	if !applied || hp != 50 || g.PlayerHP[1] != 50 {
		t.Fatalf("phoenix revival HP = %d (applied=%t, total=%d), want 50 and 50", hp, applied, g.PlayerHP[1])
	}
}

func TestBattleItemGaugeAndReturnPosition(t *testing.T) {
	g := &Game{Inventory: []InventorySlot{{ItemID: "timer_booster", Count: 1}}}
	scene := &BattleScene{
		game:          g,
		waitingActor:  0,
		gaugeUnlocked: true,
		enemies:       []EnemyUnit{{HP: 1}},
	}
	timerBooster := ItemDef{ID: "timer_booster", Target: TargetOther, GaugePoint: 6, ReturnPosition: 50}
	scene.finishUsingBattleItem(timerBooster, -1)

	if scene.gaugePoint != 6 {
		t.Errorf("gauge points = %d, want 6", scene.gaugePoint)
	}
	if scene.atbGauge[0] != 50 {
		t.Errorf("item return position = %v, want 50", scene.atbGauge[0])
	}
	if g.ItemCount("timer_booster") != 0 {
		t.Errorf("timer boosters remaining = %d, want 0", g.ItemCount("timer_booster"))
	}
}

func TestBattleItemRemainsSelectedOnNextPlayerMenu(t *testing.T) {
	g := &Game{Inventory: []InventorySlot{{ItemID: "potion", Count: 2}}}
	scene := &BattleScene{
		game:         g,
		waitingActor: 0,
	}
	potion, _ := GetItemDef("potion")
	scene.finishUsingBattleItem(potion, -1)

	scene.openPlayerMenu(0)
	if scene.commandIndex != cmdItem {
		t.Fatal("アイテムを使った次のターンで、アイテムが選ばれていない")
	}
}

func TestBattleItemPointHitTestMatchesFractionalScroll(t *testing.T) {
	// 1.5段ぶんスクロールしているので、一覧の上端から0.6段の所は2段目(0.6+1.5=2.1)。
	// 左の列なら4番目、右の列なら5番目。
	vp := battleSubGrid.viewport(12)
	y := vp.y + 0.6*battleSubRowHeight
	if got, ok := battleSubGrid.indexAt(12, 1.5, touchPoint{vp.x + 10, y}); !ok || got != 4 {
		t.Fatalf("fractional-scroll hit (left) = (%d, %t), want (4, true)", got, ok)
	}
	if got, ok := battleSubGrid.indexAt(12, 1.5, touchPoint{vp.x + vp.w - 10, y}); !ok || got != 5 {
		t.Fatalf("fractional-scroll hit (right) = (%d, %t), want (5, true)", got, ok)
	}
}

func TestSpeedBoosterReducesNextTwoActionReturnPositions(t *testing.T) {
	g := &Game{Inventory: []InventorySlot{{ItemID: "speed_booster", Count: 1}}}
	scene := &BattleScene{
		game:         g,
		waitingActor: 0,
		enemies:      []EnemyUnit{{HP: 1}},
	}
	speedBooster, _ := GetItemDef("speed_booster")
	scene.finishUsingBattleItem(speedBooster, 0)

	if scene.atbGauge[0] != 50 {
		t.Fatalf("speed booster action return position = %v, want 50", scene.atbGauge[0])
	}
	if scene.nextActionCTReductions[0] != 2 {
		t.Fatalf("remaining CT reductions = %d, want 2", scene.nextActionCTReductions[0])
	}
	scene.resetPlayerGaugeTo(0, 50)
	if scene.atbGauge[0] != 25 || scene.nextActionCTReductions[0] != 1 {
		t.Errorf("first boosted return = %v, reductions left = %d; want 25 and 1", scene.atbGauge[0], scene.nextActionCTReductions[0])
	}
	scene.resetPlayerGaugeTo(0, 50)
	if scene.atbGauge[0] != 25 || scene.nextActionCTReductions[0] != 0 {
		t.Errorf("second boosted return = %v, reductions left = %d; want 25 and 0", scene.atbGauge[0], scene.nextActionCTReductions[0])
	}
}

func TestExperienceBoosterDoublesOnlyNonBossRewards(t *testing.T) {
	scene := &BattleScene{
		enemies:        []EnemyUnit{{Exp: 40}, {Exp: 10}},
		expBoostActive: true,
	}
	if got := scene.totalBattleExp(); got != 100 {
		t.Errorf("boosted EXP = %d, want 100", got)
	}
	scene.enemyType = "boss_1"
	if got := scene.totalBattleExp(); got != 50 {
		t.Errorf("boss EXP = %d, want 50", got)
	}
}

func TestExperienceBoosterActivatesForBattle(t *testing.T) {
	scene := &BattleScene{game: &Game{}}
	booster, _ := GetItemDef("exp_booster")
	if !scene.applyItemToTargetInBattle(booster, 0) || !scene.expBoostActive {
		t.Fatal("experience booster did not activate")
	}
	scene.enemyType = "boss_1"
	scene.expBoostActive = false
	if scene.applyItemToTargetInBattle(booster, 0) || scene.expBoostActive {
		t.Fatal("experience booster activated in a boss battle")
	}
}

func TestBossBattleHidesDisabledItems(t *testing.T) {
	g := &Game{Inventory: []InventorySlot{
		{ItemID: "exp_booster", Count: 1},
		{ItemID: "smoke_bomb", Count: 1},
	}}
	scene := &BattleScene{game: g, enemyType: "boss_1"}
	if got := len(scene.battleUsableItems()); got != 0 {
		t.Errorf("boss-usable items = %d, want 0", got)
	}
	scene.enemyType = "enemy_1"
	if got := len(scene.battleUsableItems()); got != 2 {
		t.Errorf("normal battle-usable items = %d, want 2", got)
	}
}

func TestSmokeBombGuaranteesBattleEscape(t *testing.T) {
	g := &Game{Inventory: []InventorySlot{{ItemID: "smoke_bomb", Count: 1}}}
	scene := &BattleScene{
		game:         g,
		waitingActor: 0,
		enemies:      []EnemyUnit{{HP: 1}},
	}
	smokeBomb, _ := GetItemDef("smoke_bomb")
	scene.useBattleItemWithoutTarget(smokeBomb)

	if !scene.fleeSucceeded || scene.battlePhase != phaseMessage {
		t.Fatalf("escape state = (flee=%t, phase=%d), want true and phaseMessage", scene.fleeSucceeded, scene.battlePhase)
	}
	if g.ItemCount("smoke_bomb") != 0 {
		t.Errorf("smoke bombs remaining = %d, want 0", g.ItemCount("smoke_bomb"))
	}
}
