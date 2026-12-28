package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
// 画面は balance_scene.go と balance_views.go、戦闘の記録は balance_run.go、
// 自動でくり返す戦闘は balance_sim.go・balance_sweep.go・balance_roster.go、味方の技の一覧は
// balance_party_skills.go、変わった数値は balance_changes.go、結果の保存は
// balance_history.go。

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
	data, err := statsheet.Load(cfg, fetchStatSheet, gameSheetInfo())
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
	items, enemyDropTable, bossDropTable := ItemDatabase, enemyDrops, bossDrops
	if data.Items != nil {
		items = sheetItems(data.Items)
	}
	if data.Drops != nil {
		enemyDropTable, bossDropTable = sheetDrops(data.Drops)
	}
	enemies := make([]EnemyStats, len(data.Enemies))
	for i, e := range data.Enemies {
		enemies[i] = sheetEnemyStats(e, e.Name, enemyDropTable[e.Name])
	}
	bosses := make(map[string]EnemyStats, len(data.Bosses))
	for _, b := range data.Bosses {
		idx, ok := bossIndexFromEnemyType(b.Name)
		if !ok {
			continue
		}
		bosses[b.Name] = sheetEnemyStats(b, BossNames[idx], bossDropTable[b.Name])
	}

	skills := enemySkillTable
	if data.EnemySkills != nil {
		skills = make(map[string]EnemySkill, len(data.EnemySkills))
		for _, sk := range data.EnemySkills {
			skills[sk.Name] = sheetEnemySkill(sk)
		}
	}
	party := characterSkillSets
	if data.PartySkills != nil {
		for i := range party {
			party[i] = sheetPartySkills(data.PartySkills[i])
		}
	}

	wait := waitAttack
	if data.WaitAttack != nil {
		wait = sheetPartySkillLevel(*data.WaitAttack)
	}

	changed = players != PlayerStatsByLevel || data.ExpToNext != PlayerExpToNextByLevel ||
		!reflect.DeepEqual(enemies, EnemyDatabase) || !reflect.DeepEqual(bosses, BossDatabase) ||
		!reflect.DeepEqual(skills, enemySkillTable) || !reflect.DeepEqual(party, characterSkillSets) ||
		!reflect.DeepEqual(items, ItemDatabase) || !reflect.DeepEqual(wait, waitAttack)
	PlayerStatsByLevel = players
	PlayerExpToNextByLevel = data.ExpToNext
	EnemyDatabase = enemies
	BossDatabase = bosses
	enemySkillTable = skills
	characterSkillSets = party
	waitAttack = wait
	ItemDatabase = items
	enemyDrops, bossDrops = enemyDropTable, bossDropTable
	return changed
}

var sheetItemTargets = map[string]SkillTarget{
	statsheet.TargetSingle: TargetSingle,
	statsheet.TargetAll:    TargetAll,
	statsheet.TargetBoth:   TargetBoth,
	statsheet.TargetNone:   TargetOther,
}

// sheetItems はアイテムのシートの行をゲームのアイテムにする。tools/genstats
// が items_generated.go に書くものと同じになること(TestItemSheetRoundTrip)。
func sheetItems(rows []statsheet.Item) []ItemDef {
	out := make([]ItemDef, len(rows))
	for i, it := range rows {
		out[i] = ItemDef{
			ID: it.ID, Name: it.Name, Description: it.Description, Target: sheetItemTargets[it.Target],
			HealHP: it.HealHP, HealHPPercent: it.HealHPPercent, HealMP: it.HealMP, HealMPPercent: it.HealMPPercent,
			Revive: it.Revive, CureDebuff: it.CureDebuff, GaugePoint: it.TP, ReturnPosition: atbMax - float64(it.CT),
			DoubleEXP: it.DoubleEXP, GuaranteedEscape: it.Escape, NextActionCTReduction: it.CTHalf,
			UsableInField: it.Field, UsableInBattle: it.Battle,
		}
	}
	return out
}

// sheetDrops はドロップのシートを、敵の名前→ドロップと "boss_N"→ドロップに分ける。
func sheetDrops(rows map[string][]statsheet.Drop) (enemy, boss map[string][]ItemDrop) {
	enemy, boss = map[string][]ItemDrop{}, map[string][]ItemDrop{}
	for key, list := range rows {
		drops := make([]ItemDrop, len(list))
		for i, d := range list {
			drops[i] = ItemDrop{ItemID: d.ItemID, Percent: d.Percent, MinCount: d.Min, MaxCount: d.Max}
		}
		if _, ok := bossIndexFromEnemyType(key); ok {
			boss[key] = drops
		} else {
			enemy[key] = drops
		}
	}
	return enemy, boss
}

// builtinItems はゲームに入っているアイテム。シートの名前にIDを当てはめるのに
// 使う。セーブデータに残っているので、お試しモードでもシートから消せない。
var builtinItems = func() []statsheet.GameItem {
	out := make([]statsheet.GameItem, len(ItemDatabase))
	for i, it := range ItemDatabase {
		out[i] = statsheet.GameItem{ID: it.ID, Name: it.Name}
	}
	return out
}()

func sheetEnemyStats(e statsheet.Enemy, name string, drops []ItemDrop) EnemyStats {
	return EnemyStats{
		Name: name, Lv: e.Lv, Exp: e.Exp, HP: e.HP,
		PhysAtk: e.PhysAtk, MagicAtk: e.MagicAtk, PhysDef: e.PhysDef, MagicDef: e.MagicDef,
		Spd: e.Spd, SP: e.SP, ElementResist: e.Resist,
		Drops: drops, Skills: sheetSkillUses(e.Skills),
	}
}

// sheetSkillUses は敵・ボスの技の列を、取り込みと同じ形にする。
func sheetSkillUses(uses []statsheet.SkillUse) []EnemySkillUse {
	if len(uses) == 0 {
		return nil
	}
	out := make([]EnemySkillUse, len(uses))
	for i, u := range uses {
		out[i] = EnemySkillUse(u)
	}
	return out
}

// sheetDebuffs は効果の列で下げる能力(statsheet.DebuffStats)の、ゲームでの効果。
var sheetDebuffs = map[string]EffectType{
	"物攻": EffectDebuffPhysAtk,
	"魔攻": EffectDebuffMagicAtk,
	"攻撃": EffectDebuffAtk,
	"物防": EffectDebuffPhysicalDef,
	"魔防": EffectDebuffMagicDef,
	"防御": EffectDebuffDefBoth,
}

// sheetBuffs は効果の列で上げる能力(statsheet.BuffStats)の、ゲームでの効果。
var sheetBuffs = map[string]EffectType{
	"物攻": EffectBuffPhysAtkUp,
	"魔攻": EffectBuffMagicAtkUp,
	"攻撃": EffectBuffAtkUp,
	"物防": EffectBuffPhysDefUp,
	"魔防": EffectBuffMagicDefUp,
	"防御": EffectBuffDefBothUp,
}

var sheetTargets = map[string]SkillTarget{
	statsheet.TargetSingle: TargetSingle,
	statsheet.TargetAll:    TargetAll,
	statsheet.TargetBoth:   TargetBoth,
	statsheet.TargetSelf:   TargetSelf,
}

var sheetEffectTargets = map[string]EffectTarget{
	statsheet.EffectSelf:    EffectToSelf,
	statsheet.EffectAllies:  EffectToAllies,
	statsheet.EffectEnemies: EffectToEnemies,
}

// sheetPartySkills は味方の技のシートの1キャラ分を、取り込み
// (tools/genstats)と同じ形の技にする。
func sheetPartySkills(rows []statsheet.PartySkill) []SkillDef {
	out := make([]SkillDef, len(rows))
	for i, sk := range rows {
		out[i] = SkillDef{Name: sk.Name, UnlockLevel: sk.UnlockLevel, Levels: make([]SkillLevelData, len(sk.Levels))}
		for lv, l := range sk.Levels {
			out[i].Levels[lv] = sheetPartySkillLevel(l)
		}
	}
	return out
}

func sheetPartySkillLevel(l statsheet.PartySkillLevel) SkillLevelData {
	d := SkillLevelData{
		Description: l.Description, Target: sheetTargets[l.Target],
		PowerSingle: l.PowerSingle, PowerAll: l.PowerAll,
		HealMultiplierSingle: l.HealSingle, HealMultiplierAll: l.HealAll,
		MPCost: l.MP, ReturnPosition: atbMax - float64(l.CT), GaugePoint: l.TP, UpgradeSP: l.SP,
		StatBonus: PlayerStats(l.StatBonus),
		Knockback: float64(l.Knockback), KnockbackPerTG: float64(l.KnockbackPerTG),
		TGPowerLevel: l.TGPowerLevel, TGPowerSingle: l.TGPowerSingle, TGPowerAll: l.TGPowerAll,
		TGMPHealLevel: l.TGMPHealLevel, MPHealSingle: l.MPHealSingle, MPHealAll: l.MPHealAll,
		Scan: l.Scan, NonLethal: l.NonLethal, CritVsDefDown: l.CritVsDefDown,
		ReviveHPPercent: l.ReviveHPPercent, DrainPercent: l.DrainPercent, DrainMax: l.DrainMax,
		CoverCount: l.CoverCount, CounterSeconds: float64(l.CounterSeconds), CounterBonus: l.CounterBonus,
		GuardHPPercent: l.GuardHPPercent, GuardCount: l.GuardCount,
	}
	d.IsHeal = l.HealSingle > 0 || l.HealAll > 0
	// 回復と復活は、味方を選ぶのがその技の決まり。
	d.Ally = l.Ally && !d.IsHeal && l.ReviveHPPercent == 0
	d.Element = sheetElements[l.Element]
	switch {
	case d.Element != ElemPhysicalNone:
		d.Physical = !l.Magic
	case l.Magic:
		d.Element = ElemMagicNone
	}
	d.Effects = sheetStatEffects(l.Effects)
	return d
}

// sheetStatEffects は能力の上げ下げを、ゲームの効果にする。無ければnil。
func sheetStatEffects(list []statsheet.StatEffect) []SkillEffect {
	var out []SkillEffect
	for _, e := range list {
		t := sheetDebuffs[e.Stat]
		if e.Up {
			t = sheetBuffs[e.Stat]
		}
		out = append(out, SkillEffect{Type: t, To: sheetEffectTargets[e.To], Percent: e.Percent, PercentAll: e.PercentAll, Seconds: float64(e.Seconds)})
	}
	return out
}

// sheetEnemySkill は敵の技のシートの1行を、取り込み(tools/genstats)と同じ
// 形の技にする。
func sheetEnemySkill(sk statsheet.EnemySkill) EnemySkill {
	out := EnemySkill{
		Name: sk.Name, Target: TargetSingle, Element: ElemPhysicalNone,
		Power: sk.Power, ReturnPosition: float64(100 - sk.CT),
		Knockback: float64(sk.Knockback), Repeat: sk.Repeat,
		SealSeconds: float64(sk.SealSeconds), HPToOne: sk.HPToOne,
		MaxHPPercent: sk.MaxHPPercent, DrainNum: sk.DrainNum, DrainDen: sk.DrainDen, DrainMax: sk.DrainMax,
		SelfHealPercent: sk.SelfHealPercent,
		SelfLoss:        sk.SelfLoss, SelfLossPercent: sk.SelfLossPercent, SelfEffects: sheetStatEffects(sk.Self),
		TeamHealPercent: sk.TeamHealPercent, TeamEffects: sheetStatEffects(sk.Team),
		PartyEffects:   sheetStatEffects(sk.Party),
		CounterSeconds: float64(sk.CounterSeconds), CounterBonus: sk.CounterBonus, CounterSkill: sk.CounterSkill,
		InvincibleSeconds: float64(sk.InvincibleSeconds),
		GaugeToZero:       sk.GaugeToZero,
		MinHP:             sk.MinHP, BelowHP: sk.BelowHP, OnceBelow: sk.OnceBelow, After: sk.After,
	}
	if sk.All {
		out.Target = TargetAll
	}
	if sk.Magic {
		out.Element = ElemMagicNone
	}
	for _, d := range sk.Debuffs {
		out.Effects = append(out.Effects, SkillEffect{Type: sheetDebuffs[d.Stat], Percent: d.Percent, Seconds: float64(d.Seconds)})
	}
	return out
}

// balanceSetup は戦う条件。シートを直しにアプリを切り替えるとブラウザが
// ページを読み直すことがあるので、保存しておいて次も同じ条件から始める。
type balanceSetup struct {
	Level   int      `json:"level"`
	SkillLv int      `json:"skill_lv"` // 覚えている技すべてのレベル
	Gauge   bool     `json:"gauge"`    // シナジーゲージが使える(ボス1を倒した後)か
	Items   bool     `json:"items"`    // アイテムを持って戦うか
	Enemies []string `json:"enemies"`  // 敵の名前。ボス戦は"boss_N"が1つだけ
	// Zone はマップの「敵が出る場所」。選んでいれば、戦うたびにここから敵を
	// 選び直し、Enemiesは出る敵の種類になる。nilなら、Enemiesの全員と戦う。
	Zone   *balanceZone `json:"zone,omitempty"`
	Rounds int          `json:"rounds"` // 全回復なしで続けて戦う回数

	// 仮の数値。シートの数値の何%にするか。
	EnemyHP  int `json:"enemy_hp"`
	EnemyAtk int `json:"enemy_atk"` // 物攻と魔攻
	EnemyDef int `json:"enemy_def"` // 物防と魔防

	StartHP    int    `json:"start_hp"`    // 敵の最初のHP(最大HPの何%か)
	FirstSkill string `json:"first_skill"` // 敵が最初の番に使う技。空ならふだん通り

	SimCount  int  `json:"sim_count"`  // 自動でくり返す回数
	SimSkills bool `json:"sim_skills"` // 自動で戦うとき、技も使うか
	SweepStep int  `json:"sweep_step"` // 「レベルごと」で調べるレベルの間隔

	RosterCount int `json:"roster_count"` // 「全部の敵の表」で、敵1体につきくり返す回数
}

const (
	balanceMaxRounds  = 5
	balanceMinPercent = 10
	balanceMaxPercent = 500
)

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
	if len(b.Enemies) == 0 {
		b.Zone = nil
	}
	b.Rounds = max(1, min(b.Rounds, balanceMaxRounds))
	for _, v := range []*int{&b.EnemyHP, &b.EnemyAtk, &b.EnemyDef} {
		if *v == 0 {
			*v = 100
		}
		*v = max(balanceMinPercent, min(*v, balanceMaxPercent))
	}
	if b.StartHP <= 0 || b.StartHP > 100 {
		b.StartHP = 100
	}
	if !slices.Contains(balanceSimCounts, b.SimCount) {
		b.SimCount = balanceSimCounts[0]
	}
	if !slices.Contains(balanceSweepSteps, b.SweepStep) {
		b.SweepStep = balanceSweepSteps[0]
	}
	if !slices.Contains(balanceRosterCounts, b.RosterCount) {
		b.RosterCount = balanceRosterCount
	}
	b.checkFirstSkill()
}

// sameFight は、味方のレベルとくり返す回数のほかが、oと同じ条件か。
func (b balanceSetup) sameFight(o balanceSetup) bool {
	for _, v := range []*balanceSetup{&b, &o} {
		v.Level, v.SimCount, v.SweepStep, v.RosterCount = 0, 0, 0, 0
	}
	return reflect.DeepEqual(b, o)
}

// checkFirstSkill は、選んだ技を使う敵がもういなければ、選ぶのをやめる。
func (b *balanceSetup) checkFirstSkill() {
	for _, name := range b.Enemies {
		if e, _ := balanceEnemyStats(name); e.hasSkill(b.FirstSkill) {
			return
		}
	}
	b.FirstSkill = ""
}

func (e EnemyStats) hasSkill(name string) bool {
	return slices.ContainsFunc(e.Skills, func(u EnemySkillUse) bool { return u.Name == name })
}

// tweaked は、敵の数値を仮のものに変えているか。
func (b *balanceSetup) tweaked() bool {
	for _, v := range []int{b.EnemyHP, b.EnemyAtk, b.EnemyDef, b.StartHP} {
		if v != 0 && v != 100 {
			return true
		}
	}
	return false
}

// enemyStats は、敵の数値に仮の倍率をかけたもの(戦闘で使う値)。
func (b *balanceSetup) enemyStats(name string) (EnemyStats, bool) {
	e, ok := balanceEnemyStats(name)
	scale := func(v *int, percent int) {
		if percent != 0 {
			*v = (*v*percent + 50) / 100
		}
	}
	scale(&e.HP, b.EnemyHP)
	scale(&e.PhysAtk, b.EnemyAtk)
	scale(&e.MagicAtk, b.EnemyAtk)
	scale(&e.PhysDef, b.EnemyDef)
	scale(&e.MagicDef, b.EnemyDef)
	e.HP = max(e.HP, 1)
	return e, ok
}

// balanceEnemyByName は、戦闘での敵の名前(ボスは「花子さん」など)から数値を引く。
func balanceEnemyByName(name string) (EnemyStats, bool) {
	for i, boss := range BossNames {
		if boss == name {
			return balanceEnemyStats(fmt.Sprintf("boss_%d", i+1))
		}
	}
	return balanceEnemyStats(name)
}

// removeEnemy はi番目の相手を外す。マップの相手は、まとめて外す。
func (b *balanceSetup) removeEnemy(i int) {
	if b.Zone != nil {
		b.Zone, b.Enemies = nil, nil
	} else {
		b.Enemies = slices.Delete(b.Enemies, i, i+1)
	}
	b.checkFirstSkill()
}

// tweakLabel は、ふだんと違う細かい条件を並べたもの。無ければ空。
func (b *balanceSetup) tweakLabel() string {
	var parts []string
	for _, p := range []struct {
		name  string
		value int
	}{{"敵のHP", b.EnemyHP}, {"敵の攻撃", b.EnemyAtk}, {"敵の防御", b.EnemyDef}, {"敵の最初のHP", b.StartHP}} {
		if p.value != 0 && p.value != 100 {
			parts = append(parts, fmt.Sprintf("%s%d％", p.name, p.value))
		}
	}
	if b.FirstSkill != "" {
		parts = append(parts, "最初に"+b.FirstSkill)
	}
	return strings.Join(parts, " ")
}

// summary は条件を1行にまとめたもの。
func (b *balanceSetup) summary() string {
	return fmt.Sprintf("Lv%d ", b.Level) + b.summaryNoLevel()
}

func (b *balanceSetup) summaryNoLevel() string {
	parts := []string{fmt.Sprintf("技%d", b.SkillLv)}
	if b.Gauge {
		parts = append(parts, "ゲージ")
	}
	if b.Items {
		parts = append(parts, "アイテム")
	}
	if b.Zone != nil {
		parts = append(parts, b.Zone.Place+b.Zone.countLabel())
	} else {
		var names []string
		count := map[string]int{}
		for _, name := range b.Enemies {
			if count[name]++; count[name] == 1 {
				names = append(names, name)
			}
		}
		for _, name := range names {
			e, _ := balanceEnemyStats(name)
			label := e.Name
			if count[name] > 1 {
				label += fmt.Sprintf("×%d", count[name])
			}
			parts = append(parts, label)
		}
	}
	if b.Rounds > 1 {
		parts = append(parts, fmt.Sprintf("%d連戦", b.Rounds))
	}
	if t := b.tweakLabel(); t != "" {
		parts = append(parts, t)
	}
	return strings.Join(parts, " ")
}

// setZone は、戦う相手をマップの「敵が出る場所」にする。
func (b *balanceSetup) setZone(z balanceZone) {
	b.Zone, b.Enemies = &z, z.candidates()
	b.checkFirstSkill()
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
		b.Zone, b.Enemies = nil, []string{name}
		// 本編どおり、ゲージはボス1を倒すと使えるようになる。
		b.Gauge = idx > 0
		b.checkFirstSkill()
		return true
	}
	if b.Zone != nil || len(b.Enemies) == 1 && strings.HasPrefix(b.Enemies[0], "boss_") {
		b.Zone, b.Enemies = nil, nil
		defer b.checkFirstSkill()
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
// prevがあれば連戦の続きで、その残りHP・MPと持ち物から始める。
func (g *Game) startBalanceBattle(scene *BalanceScene, setup balanceSetup, prev *balanceResult) {
	// 初めての戦闘では画像がまだ届いていないことがあるので、Loadingを出して待つ。
	prep := scenePrep{tier: assetTierBattle, loadPoint: !g.assetTierReady(assetTierBattle)}
	if idx, ok := bossIndexFromEnemyType(setup.Enemies[0]); ok {
		prep.bosses = []int{idx}
	}
	g.ChangeScenePrepared(prep, func() Scene {
		g.applyBalanceParty(setup)
		round := 1
		if prev != nil {
			g.carryOver(prev)
			round = prev.Round + 1
		}
		battle := newBalanceBattle(g, setup)
		battle.balance = &balanceRun{scene: scene, setup: setup, round: round}
		return battle
	}, fadeTimeBattleOut)
}

// newBalanceBattle は、setupの相手・仮の数値・最初の技で戦闘を作る。
func newBalanceBattle(g *Game, setup balanceSetup) *BattleScene {
	evType, names := "enemy", setup.Enemies
	if setup.Zone != nil {
		names = rollEncounter(setup.Zone.Names, setup.Zone.Max)
	} else if _, ok := bossIndexFromEnemyType(names[0]); ok {
		evType, names = names[0], nil
	}
	s := NewBattleScene(g, "", 0, 0, 0, evType, names)
	for i := range s.enemies {
		e := &s.enemies[i]
		name := evType
		if names != nil {
			name = names[i]
		}
		st, ok := setup.enemyStats(name)
		if !ok {
			continue
		}
		e.HP, e.MaxHP, e.PhysAtk, e.MagicAtk, e.Def, e.MagicDef = st.HP, st.HP, st.PhysAtk, st.MagicAtk, st.PhysDef, st.MagicDef
		if setup.StartHP > 0 {
			e.HP = max(e.MaxHP*setup.StartHP/100, 1)
		}
		e.FirstSkill = 1 + slices.IndexFunc(e.Skills, func(sk EnemySkill) bool { return sk.Name == setup.FirstSkill })
	}
	return s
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

// gameSheetInfo はゲームに今入っている技。シートと照らし合わせるのに使う。
// 味方の技の名前は、絵と音の表(partySkillSpriteRow)にあるもの。
func gameSheetInfo() statsheet.Game {
	game := statsheet.Game{EnemySkills: make(map[string]statsheet.SkillRule, len(enemySkillTable)), Items: builtinItems}
	for name, sk := range enemySkillTable {
		game.EnemySkills[name] = statsheet.SkillRule{MinHP: sk.MinHP, BelowHP: sk.BelowHP, OnceBelow: sk.OnceBelow, After: sk.After}
	}
	for i, rows := range partySkillSpriteRow {
		names := slices.Collect(maps.Keys(rows))
		slices.SortFunc(names, func(a, b string) int { return rows[a] - rows[b] })
		game.PartySkills[i] = names
	}
	return game
}
