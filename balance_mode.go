package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"

	"my-rpg/internal/statsheet"
)

// お試しモード: 強さのスプレッドシートを直したら、取り込み(tools/update)を
// 待たずに、その場で戦って確かめるためのモード。スマホだけで調整できる。
//
//   - Web版: 遊ぶページのURLの最後に ?test=1 を付けて開く
//   - PC版:  go run . -balance
//
// 起動時(と「シートを読み直す」を押したとき)にシートを直接読み、ゲームの
// 数値の表(stats_generated.goの変数)をメモリの上だけで差し替える。ふつうに
// 遊ぶ人の数値には影響しない。フィールドやメニューには行かないので、
// セーブデータにも触らない。
//
// 画面は balance_scene.go。

// balanceMode はお試しモードで起動しているか(main.goで決める)。
var balanceMode bool

//go:embed tools/genstats/config.json
var statSheetConfig []byte

// builtinEnemyNames はゲームに入っている(画像がある)敵の名前。
var builtinEnemyNames = func() map[string]bool {
	names := map[string]bool{}
	for _, e := range EnemyDatabase {
		names[e.Name] = true
	}
	return names
}()

// loadStatSheet はシートを読む。終わるまで待つので、goroutineで呼ぶ。
func loadStatSheet() (*statsheet.Data, error) {
	cfg, err := statsheet.LoadConfig(statSheetConfig)
	if err != nil {
		return nil, err
	}
	data, err := statsheet.Load(cfg, fetchStatSheet, enemySkillIDByName)
	if err != nil {
		return nil, err
	}
	if problems := unknownSheetEnemies(data); len(problems) > 0 {
		return nil, problems
	}
	return data, nil
}

// unknownSheetEnemies はゲームに無い敵を探す。敵の画像は名前で決まるので、
// 名前を変えると戦えない。
func unknownSheetEnemies(data *statsheet.Data) statsheet.Problems {
	var problems statsheet.Problems
	for _, e := range data.Enemies {
		if !builtinEnemyNames[e.Name] {
			problems = append(problems, "敵シート: 「"+e.Name+"」という敵はゲームにいません(名前は変えられません)")
		}
	}
	for _, b := range data.Bosses {
		if _, ok := bossIndexFromEnemyType(b.Name); !ok {
			problems = append(problems, "ボスシート: 「"+b.Name+"」というボスはゲームにいません")
		}
	}
	return problems
}

var sheetElements = map[string]Element{
	"none":      ElemPhysicalNone,
	"fire":      ElemFire,
	"lightning": ElemLightning,
	"ice":       ElemIce,
	"wind":      ElemWind,
}

// applyStatSheet はゲームの数値の表をシートの中身に差し替え、前と変わった
// ところがあったかを返す。
func applyStatSheet(data *statsheet.Data) (changed bool) {
	var players [maxPlayerLevel][partySize]PlayerStats
	for lv := range data.Players {
		for i, p := range data.Players[lv] {
			players[lv][i] = PlayerStats(p)
		}
	}
	enemies := make([]EnemyStats, len(data.Enemies))
	for i, e := range data.Enemies {
		enemies[i] = sheetEnemyStats(e, e.Name, enemyDrops[e.Name])
	}
	bosses := make(map[string]EnemyStats, len(data.Bosses))
	for _, b := range data.Bosses {
		idx, ok := bossIndexFromEnemyType(b.Name)
		if !ok {
			continue
		}
		bosses[b.Name] = sheetEnemyStats(b, BossNames[idx], bossDrops[b.Name])
	}

	changed = players != PlayerStatsByLevel || data.ExpToNext != PlayerExpToNextByLevel ||
		!reflect.DeepEqual(enemies, EnemyDatabase) || !reflect.DeepEqual(bosses, BossDatabase)
	PlayerStatsByLevel = players
	PlayerExpToNextByLevel = data.ExpToNext
	EnemyDatabase = enemies
	BossDatabase = bosses
	return changed
}

func sheetEnemyStats(e statsheet.Enemy, name string, drops []ItemDrop) EnemyStats {
	return EnemyStats{
		Name: name, Lv: e.Lv, Exp: e.Exp, HP: e.HP, MP: e.MP,
		PhysAtk: e.PhysAtk, MagicAtk: e.MagicAtk, PhysDef: e.PhysDef, MagicDef: e.MagicDef,
		Spd: e.Spd, SP: e.SP, Element: sheetElements[e.Element], ElementResist: e.Resist,
		Drops: drops, SkillIDs: e.Skills,
	}
}

// balanceSetup は戦う条件。シートを直しにアプリを切り替えるとブラウザが
// ページを読み直すことがあるので、保存しておいて次も同じ条件から始める。
type balanceSetup struct {
	Level   int      `json:"level"`
	SkillLv int      `json:"skill_lv"` // 覚えている技すべてのレベル
	Gauge   bool     `json:"gauge"`    // シナジーゲージが使える(ボス1を倒した後)か
	Items   bool     `json:"items"`    // アイテムを持って戦うか
	Enemies []string `json:"enemies"`  // 敵の名前。ボス戦は"boss_N"が1つだけ
}

// balanceItemCount は「アイテム あり」のとき、全種類を何個ずつ持つか。
const balanceItemCount = 5

const balanceSetupPath = "balance_test.json"

func loadBalanceSetup() balanceSetup {
	var setup balanceSetup
	if data, err := readRuntimeFile(balanceSetupPath); err == nil {
		_ = json.Unmarshal(data, &setup)
	}
	setup.normalize()
	return setup
}

func (b *balanceSetup) save() {
	if data, err := json.Marshal(b); err == nil {
		_ = writeRuntimeFile(balanceSetupPath, data)
	}
}

// maxSkillLevel は技のレベルの上限(いちばん多い技に合わせる)。
var maxSkillLevel = func() int {
	n := 1
	for _, skills := range characterSkillSets {
		for _, sk := range skills {
			n = max(n, len(sk.Levels))
		}
	}
	return n
}()

// normalize は範囲の外の値や、今の表にいない敵を直す。
func (b *balanceSetup) normalize() {
	b.Level = max(1, min(b.Level, maxPlayerLevel))
	b.SkillLv = max(1, min(b.SkillLv, maxSkillLevel))
	b.Enemies = slices.DeleteFunc(b.Enemies, func(name string) bool {
		_, ok := balanceEnemyStats(name)
		return !ok
	})
	if len(b.Enemies) > maxEnemies {
		b.Enemies = b.Enemies[:maxEnemies]
	}
}

// balanceEnemyStats は敵の名前かボスの"boss_N"から、今の数値を引く。
func balanceEnemyStats(name string) (EnemyStats, bool) {
	if boss, ok := BossDatabase[name]; ok {
		return boss, true
	}
	for _, e := range EnemyDatabase {
		if e.Name == name {
			return e, true
		}
	}
	return EnemyStats{}, false
}

// addEnemy は戦う相手を足す。ボスは1体だけで、ザコとは一緒に出ない。
func (b *balanceSetup) addEnemy(name string) bool {
	if idx, ok := bossIndexFromEnemyType(name); ok {
		b.Enemies = []string{name}
		// 本編どおり、ゲージはボス1を倒すと使えるようになる。
		b.Gauge = idx > 0
		return true
	}
	if len(b.Enemies) == 1 && strings.HasPrefix(b.Enemies[0], "boss_") {
		b.Enemies = nil
	}
	if len(b.Enemies) >= maxEnemies {
		return false
	}
	b.Enemies = append(b.Enemies, name)
	return true
}

// applyBalanceParty は味方を、条件どおりのレベルと技で全回復の状態にする。
// 持ち物も毎回そろえ直すので、前の戦闘で使った分や拾った分は残らない。
func (g *Game) applyBalanceParty(setup balanceSetup) {
	g.ResetForNewGame()
	g.SeenBattleTutorial = true
	g.SeenGaugeTutorial = true
	g.BossDefeatedFlags[0] = setup.Gauge
	for i := range partySize {
		g.PlayerLv[i] = setup.Level
		g.PlayerNextEXP[i] = PlayerExpToNextByLevel[setup.Level-1]
		g.PlayerSkillLv[i] = setup.skillLevels(i)
		g.ApplyLevelUpGrowth(i)
		g.PlayerHP[i] = g.PlayerMaxHP[i]
		g.PlayerMP[i] = g.PlayerMaxMP[i]
	}
	if setup.Items {
		for _, def := range ItemDatabase {
			g.AddItem(def.ID, balanceItemCount)
		}
	}
}

// skillLevels は覚えている技をすべてSkillLvまで上げた(上限がそれより低い技は
// 上限まで)ときの、charIdxの技のレベル。
func (b *balanceSetup) skillLevels(charIdx int) (levels [8]int) {
	for j := range levels {
		levels[j] = 1
	}
	for j, sk := range characterSkillSets[charIdx] {
		if j < len(levels) && b.Level >= sk.UnlockLevel {
			levels[j] = min(b.SkillLv, len(sk.Levels))
		}
	}
	return levels
}

// partyStats はこの条件でのcharIdxの能力(技を上げた分も足したもの)。
func (b *balanceSetup) partyStats(charIdx int) PlayerStats {
	return PlayerStatsByLevel[b.Level-1][charIdx].add(skillStatBonus(charIdx, b.skillLevels(charIdx)))
}

// startBalanceBattle はsetupの条件で戦闘を始める。終わるとsceneへ戻る。
func (g *Game) startBalanceBattle(scene *BalanceScene, setup balanceSetup) {
	evType := "enemy"
	names := slices.Clone(setup.Enemies)
	// 初めての戦闘では画像がまだ届いていないことがあるので、Loadingを出して待つ。
	prep := scenePrep{tier: assetTierBattle, loadPoint: !g.assetTierReady(assetTierBattle)}
	if idx, ok := bossIndexFromEnemyType(names[0]); ok {
		evType, names = names[0], nil
		prep.bosses = []int{idx}
	}
	g.ChangeScenePrepared(prep, func() Scene {
		g.applyBalanceParty(setup)
		battle := NewBattleScene(g, "", 0, 0, 0, evType, names)
		battle.balance = &balanceRun{scene: scene, setup: setup}
		return battle
	}, fadeTimeBattleOut)
}

const (
	balanceWon = iota
	balanceLost
	balanceFled
)

// balanceResult は1回の戦闘の結果。
type balanceResult struct {
	Outcome      int
	Seconds      float64 // 戦闘が始まってから決着まで(コマンドを選ぶ時間も含む)
	Setup        balanceSetup
	HP, MaxHP    [partySize]int
	MP, MaxMP    [partySize]int
	EnemyNames   []string
	EnemyHP      []int
	EnemyMaxHP   []int
	PartyHPRatio float64 // 味方全員を合わせた残りHPの割合(0〜1)
}

// balanceRun はお試しモードの戦闘の記録係。ふつうの戦闘ではnil。
type balanceRun struct {
	scene   *BalanceScene
	setup   balanceSetup
	seconds float64
	result  *balanceResult
}

func (r *balanceRun) tick(s *BattleScene, dt float64) {
	if r != nil && r.result == nil && !s.introActive {
		r.seconds += dt
	}
}

// finish は決着がついた瞬間に呼ぶ。勝つとこの後の処理でレベルが上がって
// HPが増えるので、その前に残りHPを写しておく。
func (r *balanceRun) finish(s *BattleScene, outcome int) {
	if r == nil || r.result != nil {
		return
	}
	g := s.game
	res := &balanceResult{
		Outcome: outcome, Seconds: r.seconds, Setup: r.setup,
		HP: g.PlayerHP, MaxHP: g.PlayerMaxHP, MP: g.PlayerMP, MaxMP: g.PlayerMaxMP,
	}
	hp, maxHP := 0, 0
	for i := range partySize {
		hp += max(res.HP[i], 0)
		maxHP += res.MaxHP[i]
	}
	if maxHP > 0 {
		res.PartyHPRatio = float64(hp) / float64(maxHP)
	}
	for _, e := range s.enemies {
		res.EnemyNames = append(res.EnemyNames, e.Name)
		res.EnemyHP = append(res.EnemyHP, max(e.HP, 0))
		res.EnemyMaxHP = append(res.EnemyMaxHP, e.MaxHP)
	}
	r.result = res
}

// exit は結果を見せる画面へ戻る。
func (r *balanceRun) exit() Scene {
	r.scene.result = r.result
	return r.scene
}

// sheetProblemLines は読み込みの失敗を、画面に出す行に分ける。
func sheetProblemLines(err error) []string {
	var problems statsheet.Problems
	if errors.As(err, &problems) {
		return problems
	}
	return []string{err.Error()}
}

// defaultBalanceEnemy は初めて開いたときの相手。
func defaultBalanceEnemy() string {
	if len(EnemyDatabase) == 0 {
		return ""
	}
	return EnemyDatabase[0].Name
}

// enemySkillIDByName はシートの技の列に書いた技の名前から、技のIDを探す。
func enemySkillIDByName(name string) (string, bool) {
	for id, sk := range enemySkillTable {
		if sk.Name == name {
			return id, true
		}
	}
	return "", false
}
