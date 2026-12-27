package main

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"my-rpg/internal/statsheet"
)

// keepStatTables はテストで差し替えた数値の表を、終わったら元に戻す。
func keepStatTables(t *testing.T) {
	players, exp, enemies, bosses, skills, party := PlayerStatsByLevel, PlayerExpToNextByLevel, EnemyDatabase, BossDatabase, enemySkillTable, characterSkillSets
	items, eDrops, bDrops, wait := ItemDatabase, enemyDrops, bossDrops, waitAttack
	t.Cleanup(func() {
		PlayerStatsByLevel, PlayerExpToNextByLevel, EnemyDatabase, BossDatabase, enemySkillTable, characterSkillSets = players, exp, enemies, bosses, skills, party
		ItemDatabase, enemyDrops, bossDrops, waitAttack = items, eDrops, bDrops, wait
	})
}

// builtinSheet は今のゲームの数値と同じ中身のシート。
func skillUses(uses []EnemySkillUse) []statsheet.SkillUse {
	if len(uses) == 0 {
		return nil
	}
	out := make([]statsheet.SkillUse, len(uses))
	for i, u := range uses {
		out[i] = statsheet.SkillUse(u)
	}
	return out
}

func builtinSheet() *statsheet.Data {
	names := map[Element]string{}
	for name, e := range sheetElements {
		names[e] = name
	}
	row := func(name string, e EnemyStats) statsheet.Enemy {
		return statsheet.Enemy{
			Name: name, Lv: e.Lv, Exp: e.Exp, HP: e.HP, MP: e.MP, PhysAtk: e.PhysAtk, MagicAtk: e.MagicAtk,
			PhysDef: e.PhysDef, MagicDef: e.MagicDef, Spd: e.Spd, SP: e.SP,
			Element: names[e.Element], Resist: e.ElementResist, Skills: skillUses(e.Skills),
		}
	}
	d := &statsheet.Data{ExpToNext: PlayerExpToNextByLevel}
	for lv := range PlayerStatsByLevel {
		for i, p := range PlayerStatsByLevel[lv] {
			d.Players[lv][i] = statsheet.Player(p)
		}
	}
	for _, e := range EnemyDatabase {
		d.Enemies = append(d.Enemies, row(e.Name, e))
	}
	for _, key := range slices.Sorted(maps.Keys(BossDatabase)) {
		d.Bosses = append(d.Bosses, row(key, BossDatabase[key]))
	}
	stats := map[EffectType]string{}
	for stat, e := range sheetDebuffs {
		stats[e] = stat
	}
	ups := map[EffectType]string{}
	for stat, e := range sheetBuffs {
		ups[e] = stat
	}
	statEffects := func(list []SkillEffect) []statsheet.StatEffect {
		var out []statsheet.StatEffect
		for _, e := range list {
			stat, up := ups[e.Type]
			if !up {
				stat = stats[e.Type]
			}
			out = append(out, statsheet.StatEffect{Stat: stat, Up: up, Percent: e.Percent, Seconds: int(e.Seconds)})
		}
		return out
	}
	for _, name := range slices.Sorted(maps.Keys(enemySkillTable)) {
		sk := enemySkillTable[name]
		row := statsheet.EnemySkill{
			Name: name, Power: sk.Power, All: sk.Target == TargetAll, Magic: sk.Element == ElemMagicNone,
			MP: sk.MPCost, CT: 100 - int(sk.ReturnPosition), Knockback: int(sk.Knockback), Repeat: sk.Repeat,
			SealSeconds: int(sk.SealSeconds), HPToOne: sk.HPToOne, MaxHPPercent: sk.MaxHPPercent,
			DrainNum: sk.DrainNum, DrainDen: sk.DrainDen, DrainMax: sk.DrainMax,
			SelfHealPercent: sk.SelfHealPercent, SelfLoss: sk.SelfLoss, SelfLossPercent: sk.SelfLossPercent,
			TeamHealPercent: sk.TeamHealPercent, Self: statEffects(sk.SelfEffects), Team: statEffects(sk.TeamEffects),
			CounterSeconds: int(sk.CounterSeconds), CounterBonus: sk.CounterBonus, CounterSkill: sk.CounterSkill,
			InvincibleSeconds: int(sk.InvincibleSeconds), WeakSeconds: int(sk.WeakSeconds), DefToOne: sk.DefToOne, DamagePercent: sk.DamagePercent,
			GaugeToZero: sk.GaugeToZero, MinHP: sk.MinHP, BelowHP: sk.BelowHP, OnceBelow: sk.OnceBelow, After: sk.After,
		}
		for _, e := range sk.Effects {
			row.Debuffs = append(row.Debuffs, statsheet.Debuff{Stat: stats[e.Type], Percent: e.Percent, Seconds: int(e.Seconds)})
		}
		d.EnemySkills = append(d.EnemySkills, row)
	}
	return d
}

func TestApplyStatSheet(t *testing.T) {
	keepStatTables(t)
	d := builtinSheet()
	d.PartySkills = loadSeedSheetWithParty(t, partySkillSheetCSV()).PartySkills
	if problems := unknownSheetEnemies(d); len(problems) > 0 {
		t.Fatal(problems)
	}
	// 取り込んだ数値と同じシートなら、変わったことにならない(属性・技・
	// ドロップまで取り込みと同じ形になる)。
	if applyStatSheet(d) {
		t.Error("同じ数値なのに変わったことになった")
	}
	d.Enemies[0].HP += 7
	d.Players[4][1].PhysDef = 99
	wantHP := d.Enemies[0].HP
	if !applyStatSheet(d) {
		t.Error("数値を変えたのに変わったことにならない")
	}
	if got := resolveEnemyStats(d.Enemies[0].Name).HP; got != wantHP {
		t.Errorf("敵のHP = %d, want %d", got, wantHP)
	}
	g := &Game{}
	g.applyBalanceParty(balanceSetup{Level: 5, SkillLv: 1})
	if g.PlayerDef[1] != 99 {
		t.Errorf("味方の防御 = %d, want 99", g.PlayerDef[1])
	}

	d.Enemies[0].Name = "スライムX"
	if problems := unknownSheetEnemies(d); len(problems) != 1 || !strings.Contains(problems[0], "スライムX") {
		t.Errorf("名前を変えた敵のまちがい = %v", problems)
	}
}

func TestBalanceSetup(t *testing.T) {
	b := balanceSetup{Level: 999, SkillLv: 99, Enemies: []string{"いない敵", EnemyDatabase[0].Name}}
	b.normalize()
	if b.Level != maxPlayerLevel || b.SkillLv != maxSkillLevel || len(b.Enemies) != 1 {
		t.Errorf("normalize = %+v", b)
	}
	for range maxEnemies - 1 {
		if !b.addEnemy(EnemyDatabase[1].Name) {
			t.Fatal("足せるはずの敵を足せない")
		}
	}
	if b.addEnemy(EnemyDatabase[1].Name) {
		t.Error("上限を超えて足せた")
	}
	// ボスは1体だけ。ザコを選び直すとボスは外れる。
	b.addEnemy("boss_2")
	if !slices.Equal(b.Enemies, []string{"boss_2"}) || !b.Gauge {
		t.Errorf("ボス2を選んだ後 = %+v", b)
	}
	b.addEnemy("boss_1")
	if b.Gauge {
		t.Error("ボス1はゲージが使えるようになる前の戦い")
	}
	b.addEnemy(EnemyDatabase[0].Name)
	if !slices.Equal(b.Enemies, []string{EnemyDatabase[0].Name}) {
		t.Errorf("ザコを選び直した後 = %v", b.Enemies)
	}
}

// 画面に出す能力と、実際に戦うときの能力が同じ。覚えていない技は上げない。
func TestBalancePartyStats(t *testing.T) {
	setup := balanceSetup{Level: 5, SkillLv: maxSkillLevel}
	g := &Game{}
	g.applyBalanceParty(setup)
	for i := range partySize {
		st := setup.partyStats(i)
		got := PlayerStats{g.PlayerMaxHP[i], g.PlayerMaxMP[i], g.PlayerAtk[i], g.PlayerMagicAtk[i],
			g.PlayerDef[i], g.PlayerMagicDef[i], g.PlayerSpd[i], g.PlayerLuck[i]}
		if got != st {
			t.Errorf("%s: 戦闘 %+v, 画面 %+v", PlayerNames[i], got, st)
		}
		if g.PlayerHP[i] != g.PlayerMaxHP[i] || g.PlayerMP[i] != g.PlayerMaxMP[i] {
			t.Errorf("%s が全回復していない", PlayerNames[i])
		}
		for j := range g.CharacterSkills(i) {
			if !g.IsSkillUnlocked(i, j) && g.PlayerSkillLv[i][j] != 1 {
				t.Errorf("%s: 覚えていない技%dのレベルが%d", PlayerNames[i], j, g.PlayerSkillLv[i][j])
			}
		}
	}
}

// 「アイテム あり」は毎回同じ個数から始まり、「なし」なら何も持たない。
func TestBalanceItems(t *testing.T) {
	g := &Game{}
	setup := balanceSetup{Level: 1, SkillLv: 1, Items: true}
	for range 2 {
		g.applyBalanceParty(setup)
		for _, def := range ItemDatabase {
			if n := g.ItemCount(def.ID); n != balanceItemCount {
				t.Errorf("%sが%d個", def.Name, n)
			}
		}
		g.ConsumeItem("potion", 2)
		g.AddItem("ether", 3)
	}
	setup.Items = false
	g.applyBalanceParty(setup)
	if len(g.Inventory) != 0 {
		t.Errorf("アイテムなしなのに持っている: %v", g.Inventory)
	}
}

func newBalanceTestBattle(setup balanceSetup) (*BattleScene, *BalanceScene) {
	g := &Game{}
	scene := &BalanceScene{game: g, setup: setup}
	g.applyBalanceParty(setup)
	s := NewBattleScene(g, "", 0, 0, 0, "enemy", setup.Enemies)
	s.introActive = false
	s.balance = &balanceRun{scene: scene, setup: setup}
	return s, scene
}

// 勝つと経験値でレベルが上がってHPも増えるが、結果には決着の瞬間の値を残す。
func TestBalanceResultWin(t *testing.T) {
	s, scene := newBalanceTestBattle(balanceSetup{Level: 1, SkillLv: 1, Enemies: []string{EnemyDatabase[0].Name}})
	if s.tutorialActive {
		t.Error("お試しモードで戦闘の説明が出る")
	}
	g := s.game
	g.PlayerHP = [partySize]int{10, 20, 30, 0}
	maxHP := g.PlayerMaxHP
	s.enemies[0].Exp = 99999
	s.enemies[0].HP = 0
	s.balance.tick(s, 12)
	if !s.checkBattleEnd() {
		t.Fatal("決着がつかない")
	}
	s.balance.tick(s, 5)
	if g.PlayerLv[0] == 1 {
		t.Fatal("レベルが上がらず、確かめたい場面になっていない")
	}
	if next := s.balance.exit(); next != Scene(scene) || scene.result == nil {
		t.Fatal("お試しモードの画面に戻らない")
	}
	r := scene.result
	if r.Outcome != balanceWon || r.Seconds != 12 || r.HP != [partySize]int{10, 20, 30, 0} || r.MaxHP != maxHP {
		t.Errorf("結果 = %+v", r)
	}
}

func TestBalanceResultLoseAndFlee(t *testing.T) {
	setup := balanceSetup{Level: 1, SkillLv: 1, Enemies: []string{EnemyDatabase[0].Name, EnemyDatabase[1].Name}}
	s, scene := newBalanceTestBattle(setup)
	s.enemies[0].HP = -3
	s.enemies[1].HP = 5
	s.game.PlayerHP = [partySize]int{}
	s.checkBattleEnd()
	// 「全滅した…」の後は、リトライの選択を出さずに結果へ進む。
	var next Scene = s
	for range 60 * 5 {
		if next = s.Update(1.0 / 60); next != Scene(s) {
			break
		}
	}
	if next != Scene(scene) {
		t.Fatalf("負けた後の画面 = %T", next)
	}
	if r := scene.result; r.Outcome != balanceLost || !slices.Equal(r.EnemyHP, []int{0, 5}) || r.PartyHPRatio != 0 {
		t.Errorf("結果 = %+v", r)
	}

	s, scene = newBalanceTestBattle(setup)
	s.completeFlee()
	for range 60 * 5 {
		if next = s.Update(1.0 / 60); next != Scene(s) {
			break
		}
	}
	if next != Scene(scene) || scene.result.Outcome != balanceFled {
		t.Errorf("逃げた後の画面 = %T, 結果 = %+v", next, scene.result)
	}
}

func TestSheetProblemLines(t *testing.T) {
	if got := sheetProblemLines(statsheet.Problems{"a", "b"}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("まちがいの一覧 = %v", got)
	}
	if got := sheetProblemLines(errors.New("offline")); !slices.Equal(got, []string{"offline"}) {
		t.Errorf("通信の失敗 = %v", got)
	}
}

// ゲームに埋め込んだ設定から、シートの場所が読める。敵の技のシートは
// 空(まだ読まない)でもよい。
func TestStatSheetConfig(t *testing.T) {
	cfg, err := statsheet.LoadConfig(statSheetConfig)
	if err != nil {
		t.Fatal(err)
	}
	urls := []string{cfg.PlayerStatsURL, cfg.PlayerExpURL, cfg.EnemiesURL, cfg.BossesURL}
	for _, u := range []string{cfg.EnemySkillsURL, cfg.PartySkillsURL, cfg.ItemsURL} {
		if u != "" {
			urls = append(urls, u)
		}
	}
	for _, u := range urls {
		if !strings.HasPrefix(u, "https://") {
			t.Errorf("Web版から読めない場所: %q", u)
		}
	}
	if maxPlayerLevel != statsheet.PlayerLevels || partySize != statsheet.PartySize {
		t.Error("statsheetのレベル数・人数がゲームと違う")
	}
}

// 効果の列で下げられる能力は、すべてゲームの効果になる。
func TestSheetDebuffsComplete(t *testing.T) {
	for _, s := range statsheet.DebuffStats {
		if _, ok := sheetDebuffs[s]; !ok {
			t.Errorf("sheetDebuffs に「%s」がない", s)
		}
	}
}

// お試しモードで敵の技のシートを読むと、技の表が差し替わる。
func TestApplyStatSheetSkills(t *testing.T) {
	keepStatTables(t)
	d := builtinSheet()
	d.EnemySkills = append(d.EnemySkills, statsheet.EnemySkill{Name: "新技", Power: 90, All: true, CT: 30, Knockback: 10, Repeat: true})
	if !applyStatSheet(d) {
		t.Error("技を足したのに変わったことにならない")
	}
	want := EnemySkill{Name: "新技", Target: TargetAll, Element: ElemPhysicalNone, Power: 90, ReturnPosition: 70, Knockback: 10, Repeat: true}
	if got := enemySkillTable["新技"]; !reflect.DeepEqual(got, want) {
		t.Errorf("新技 = %+v, want %+v", got, want)
	}
	// シートを読まないとき(場所が空)は今の技のまま。
	d.EnemySkills = nil
	applyStatSheet(d)
	if _, ok := enemySkillTable["新技"]; !ok {
		t.Error("技のシートが無いのに技の表が変わった")
	}
}

// お試しモードで味方の技のシートを読むと、技の数値が差し替わる。
func TestApplyStatSheetPartySkills(t *testing.T) {
	keepStatTables(t)
	sheet := strings.Replace(string(partySkillSheetCSV()), "男1,スマッシュ,1,1,敵1人,物,,150,", "男1,スマッシュ,1,1,敵1人,物,,999,", 1)
	d := builtinSheet()
	d.PartySkills = loadSeedSheetWithParty(t, []byte(sheet)).PartySkills
	if !applyStatSheet(d) {
		t.Error("技の倍率を変えたのに変わったことにならない")
	}
	if got := characterSkillSets[0][0].Levels[0].PowerSingle; got != 999 {
		t.Errorf("スマッシュLv1の倍率 = %d, want 999", got)
	}
	// たいきの行が無いシートなら、ゲームに入っているまま。
	before := waitAttack
	if d.WaitAttack = nil; applyStatSheet(d) || !reflect.DeepEqual(waitAttack, before) {
		t.Error("たいきの行が無いのに、たいきの攻撃が変わった")
	}
	d.WaitAttack = &statsheet.PartySkillLevel{Target: statsheet.TargetAll, Element: "fire", Magic: true, PowerAll: 321, CT: 60}
	if !applyStatSheet(d) || waitAttack.PowerAll != 321 || waitAttack.Element != ElemFire || waitAttack.ReturnPosition != 40 {
		t.Errorf("たいきの行を変えたのに差し替わらない: %+v", waitAttack)
	}
}
