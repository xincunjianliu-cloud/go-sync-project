package statsheet

import (
	"reflect"
	"strings"
	"testing"
)

// tableCSV は、列の名前と中身を「見出し=中身」で並べた行から、CSVを作る。
func tableCSV(columns []column, rows ...string) string {
	var b strings.Builder
	for i, c := range columns {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(c.key)
	}
	for _, r := range rows {
		cells := map[string]string{}
		for _, f := range strings.Fields(r) {
			key, v, _ := strings.Cut(f, "=")
			cells[key] = v
		}
		b.WriteString("\n")
		for i, c := range columns {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(cells[c.key])
		}
	}
	return b.String() + "\n"
}

// enemyTable は rows を敵の技のシートにして読む。2つ目の技はいつも噛みつき。
func enemyTable(row string) (*Data, error) {
	files := sheets()
	files["k"] = tableCSV(enemyTableColumns, "技名=体当たり CT=95 "+row, "技名=噛みつき 対象=味方1人 CT=0")
	files["e"] = strings.Replace(files["e"], enemySkillCell, "体当たり 1%、噛みつき 1%", 1)
	return load(files)
}

func TestLoadEnemySkillTable(t *testing.T) {
	for _, c := range []struct {
		row  string
		want EnemySkill
	}{
		{"対象=味方1人 物魔=物 倍率=150 回数=1", EnemySkill{Power: 150}},
		{"対象=味方全員 物魔=魔 倍率=１５０％ 回数=2 ノック=20", EnemySkill{Power: 150, All: true, Magic: true, Repeat: true, Knockback: 20}},
		{"対象=味方全員", EnemySkill{All: true}},
		{"対象=味方1人 効果1=物攻ダウン どれだけ1=30% いつまで1=15 効果2=魔防ダウン どれだけ2=20 いつまで2=5",
			EnemySkill{Debuffs: []Debuff{{"物攻", 30, 15}, {"魔防", 20, 5}}}},
		{"対象=味方全員 効果1=物攻・魔攻・物防・魔防ダウン どれだけ1=30 いつまで1=20 効果2=HPを1にする",
			EnemySkill{All: true, HPToOne: true, Debuffs: []Debuff{{"攻撃", 30, 20}, {"防御", 30, 20}}}},
		{"対象=自分 効果1=物防・魔防ダウン どれだけ1=90 いつまで1=戦闘が終わるまで", EnemySkill{Self: []StatEffect{{Stat: "防御", Percent: 90, Seconds: UntilBattleEnd}}}},
		{"対象=自分 効果1=物防・魔防ダウン どれだけ1=90 いつまで1=999", EnemySkill{Self: []StatEffect{{Stat: "防御", Percent: 90, Seconds: 999}}}},
		{"対象=敵全員 効果1=物攻・魔攻アップ どれだけ1=30 いつまで1=15", EnemySkill{Team: []StatEffect{{Stat: "攻撃", Up: true, Percent: 30, Seconds: 15}}}},
		// 攻撃しながら、自分や敵全員にも使う。
		{"対象=味方1人 効果1=物防・魔防アップ 効果1の対象=敵全員 どれだけ1=20 いつまで1=5", EnemySkill{Team: []StatEffect{{Stat: "防御", Up: true, Percent: 20, Seconds: 5}}}},
		{"対象=味方1人 物魔=物 倍率=100 効果1=物攻アップ 効果1の対象=自分 どれだけ1=50 いつまで1=10 効果2=HP回復 効果2の対象=敵全員 どれだけ2=5%",
			EnemySkill{Power: 100, TeamHealPercent: 5, Self: []StatEffect{{Stat: "物攻", Up: true, Percent: 50, Seconds: 10}}}},
		// 効果の対象には、技の対象と同じことを書いてもよい。
		{"対象=味方1人 物魔=物 倍率=100 効果1=物攻ダウン 効果1の対象=味方全員 どれだけ1=50 いつまで1=10 効果2=物防ダウン 効果2の対象=味方1人 どれだけ2=5 いつまで2=5",
			EnemySkill{Power: 100, Party: []StatEffect{{Stat: "物攻", Percent: 50, Seconds: 10}}, Debuffs: []Debuff{{"物防", 5, 5}}}},
		{"対象=味方全員 効果1=物攻・魔攻・物防・魔防ダウン 効果1の対象=味方全員 どれだけ1=30 いつまで1=20 効果2=無敵 効果2の対象=自分 いつまで2=5",
			EnemySkill{All: true, InvincibleSeconds: 5, Debuffs: []Debuff{{"攻撃", 30, 20}, {"防御", 30, 20}}}},
		{"対象=自分 効果1=ゲージを0にする 効果1の対象=味方全員 効果2=物攻・魔攻ダウン 効果2の対象=味方全員 どれだけ2=30 いつまで2=20",
			EnemySkill{GaugeToZero: true, Party: []StatEffect{{Stat: "攻撃", Percent: 30, Seconds: 20}}}},
		{"対象=自分 効果1=魔攻アップ どれだけ1=30 いつまで1=5 効果2=魔防アップ どれだけ2=20 いつまで2=5",
			EnemySkill{Self: []StatEffect{{Stat: "魔攻", Up: true, Percent: 30, Seconds: 5}, {Stat: "魔防", Up: true, Percent: 20, Seconds: 5}}}},
		{"対象=自分 効果1=HP回復 どれだけ1=30%", EnemySkill{SelfHealPercent: 30}},
		{"対象=敵全員 効果1=HP回復 どれだけ1=30", EnemySkill{TeamHealPercent: 30}},
		// HPを減らすは%でもHPの量でもよい。
		{"対象=自分 効果1=HPを減らす どれだけ1=10%", EnemySkill{SelfLossPercent: 10}},
		{"対象=自分 効果1=HPを減らす どれだけ1=９９９HP", EnemySkill{SelfLoss: 999}},
		{"対象=自分 効果1=HPを減らす どれだけ1=999HP%", EnemySkill{SelfLoss: 999}},
		{"対象=味方1人 物魔=魔 倍率=150 効果1=与えたダメージでHP回復 どれだけ1=50% いつまで1=100HPまで",
			EnemySkill{Power: 150, Magic: true, DrainNum: 1, DrainDen: 2, DrainMax: 100}},
		{"対象=味方1人 物魔=物 倍率=150 効果1=与えたダメージでHP回復 効果1の対象=自分 どれだけ1=50% いつまで1=80HP",
			EnemySkill{Power: 150, DrainNum: 1, DrainDen: 2, DrainMax: 80}},
		{"対象=味方1人 物魔=物 倍率=150 効果1=与えたダメージでHP回復 どれだけ1=33.3%", EnemySkill{Power: 150, DrainNum: 1, DrainDen: 3}},
		{"対象=味方1人 物魔=物 倍率=150 効果1=与えたダメージでHP回復 どれだけ1=12.5", EnemySkill{Power: 150, DrainNum: 1, DrainDen: 8}},
		{"対象=味方全員 効果1=最大HPダウン どれだけ1=25% 出し方=噛みつきの次", EnemySkill{All: true, MaxHPPercent: 75, After: "噛みつき"}},
		{"対象=味方1人 効果1=金縛り(たたかうだけ) いつまで1=60", EnemySkill{SealSeconds: 60}},
		{"対象=味方1人 効果1=金縛り（たたかうだけ） いつまで1=60", EnemySkill{SealSeconds: 60}},
		{"対象=味方1人 効果1=たたかうしか使えない いつまで1=60", EnemySkill{SealSeconds: 60}},
		{"対象=自分 効果1=無敵 いつまで1=20", EnemySkill{InvincibleSeconds: 20}},
		{"対象=自分 効果1=物防・魔防ダウン どれだけ1=100% いつまで1=15", EnemySkill{Self: []StatEffect{{Stat: "防御", Percent: 100, Seconds: 15}}}},
		{"対象=自分 効果1=カウンター：噛みつき どれだけ1=25 いつまで1=20", EnemySkill{CounterSeconds: 20, CounterBonus: 25, CounterSkill: "噛みつき"}},
		{"対象=味方1人 HP以上=60 HP未満=80 出し方=確率", EnemySkill{MinHP: 60, BelowHP: 80}},
		{"対象=自分 HP未満=20 出し方=１回だけ 効果1=ゲージを0にする 効果1の対象=味方全員 効果3=物防・魔防アップ どれだけ3=30 いつまで3=180",
			EnemySkill{OnceBelow: 20, GaugeToZero: true, Self: []StatEffect{{Stat: "防御", Up: true, Percent: 30, Seconds: 180}}}},
	} {
		d, err := enemyTable(c.row)
		if err != nil {
			t.Errorf("%s: %v", c.row, err)
			continue
		}
		c.want.Name, c.want.CT = "体当たり", 95
		if len(d.Unsupported) > 0 || !reflect.DeepEqual(d.EnemySkills[0], c.want) {
			t.Errorf("%s: %+v\nwant %+v (unsupported %q)", c.row, d.EnemySkills[0], c.want, d.Unsupported)
		}
	}
}

func TestLoadEnemySkillTableProblems(t *testing.T) {
	for _, c := range []struct{ row, want string }{
		{"対象=単", "対象の「単」がわかりません(味方1人 / 味方全員 / 自分 / 敵全員)"},
		{"対象=味方1人 倍率=100", "物魔の「」がわかりません"},
		{"対象=味方1人 物魔=物 倍率=百", "倍率 の「百」は0以上の整数に"},
		{"対象=味方1人 物魔=物 倍率=100 回数=3", "回数は1か2に"},
		{"対象=自分 物魔=物 倍率=100", "対象が自分の技に倍率は使えません"},
		{"対象=敵全員 ノック=10", "対象が敵全員の技にノックは使えません"},
		{"対象=味方1人 ノック=101", "ノックバックは100までに"},
		{"対象=味方1人 効果1=物攻ダウン いつまで1=10", "「物攻ダウン」の どれだけ1 を1以上に"},
		{"対象=味方1人 効果1=物攻ダウン どれだけ1=10", "「物攻ダウン」の いつまで1 を1以上に"},
		{"対象=自分 効果2=HP回復 どれだけ2=10 いつまで2=10", "「HP回復」に いつまで2 は使いません"},
		{"対象=自分 効果2=HP回復 どれだけ2=10 いつまで2=戦闘が終わるまで", "いつまで2 の「戦闘が終わるまで」は0以上の整数に"},
		{"対象=味方1人 どれだけ2=10", "効果2が空なのに、どれだけ2 に「10」とあります"},
		{"対象=味方1人 効果1=物攻アップ どれだけ1=10 いつまで1=10", "「物攻アップ」は、味方1人には使えません(効果1の対象 を 自分 か 敵全員 に"},
		{"対象=味方1人 効果1=HP回復 どれだけ1=10", "「HP回復」は、味方1人には使えません(効果1の対象 を 自分 か 敵全員 に"},
		// 効果の対象。
		{"対象=味方1人 効果1=物攻ダウン 効果1の対象=みんな どれだけ1=10 いつまで1=10", "効果1の対象 の「みんな」がわかりません(自分 / 味方全員 / 敵全員。空なら技の対象と同じ)"},
		{"対象=自分 効果1=物攻ダウン 効果1の対象=味方1人 どれだけ1=10 いつまで1=10", "「味方1人」と書けるのは、技の対象も味方1人のときだけです"},
		{"対象=味方1人 効果2=無敵 効果2の対象=敵全員 いつまで2=10", "「無敵」は、いつも自分にかかります(効果2の対象 を「自分」に"},
		{"対象=味方1人 効果1=金縛り(たたかうだけ) 効果1の対象=味方全員 いつまで1=10", "「金縛り(たたかうだけ)」は、技の対象にだけかかります"},
		{"対象=味方1人 効果1=HPを減らす どれだけ1=10%", "「HPを減らす」は、自分にかかります(効果1の対象 に「自分」と書いて"},
		{"対象=自分 効果1=ゲージを0にする", "「ゲージを0にする」は、味方全員にかかります(効果1の対象 に「味方全員」と書いて"},
		{"対象=自分 効果1=物攻アップ 効果1の対象=味方全員 どれだけ1=10 いつまで1=10", "「物攻アップ」は、味方全員には使えません"},
		{"対象=味方1人 効果2の対象=自分", "効果2が空なのに、効果2の対象 に「自分」とあります"},
		{"対象=敵全員 効果1=HPを1にする", "「HPを1にする」は、対象が敵全員だと使えません"},
		{"対象=味方1人 効果1=与えたダメージでHP回復 どれだけ1=50", "倍率のある技で"},
		// 単位が、その効果のものとちがう。
		{"対象=自分 効果1=HPを減らす どれだけ1=999", "「HPを減らす」の どれだけ1 は「999%」か「999HP」のように、単位も"},
		{"対象=自分 効果1=HPを減らす どれだけ1=5MP", "「HPを減らす」の どれだけ1 は「5MP」ではなく「5%」のように"},
		{"対象=自分 効果1=HPを減らす", "「HPを減らす」の どれだけ1 を1以上に"},
		{"対象=味方1人 物魔=物 倍率=150 効果1=与えたダメージでHP回復 どれだけ1=50% いつまで1=10秒", "「与えたダメージでHP回復」の いつまで1 は「10秒」ではなく「10HP」のように"},
		{"対象=味方1人 物魔=物 倍率=150 効果1=与えたダメージでHP回復 どれだけ1=50% いつまで1=戦闘が終わるまで", "いつまで1 の「戦闘が終わるまで」は0以上の整数に"},
		{"対象=自分 効果1=無敵 いつまで1=2回", "「無敵」の いつまで1 は「2回」ではなく「2秒」のように"},
		{"対象=自分 効果1=カウンター:無い技 いつまで1=10", "「無い技」という技はありません"},
		{"対象=味方1人 出し方=無い技の次", "「無い技」という技はありません"},
		{"対象=味方1人 出し方=たまに", "出し方の「たまに」がわかりません"},
		{"対象=味方1人 出し方=1回だけ", "HP未満だけを書いて"},
		{"対象=味方1人 HP以上=80 HP未満=60", "使えるときがありません"},
	} {
		_, err := enemyTable(c.row)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v\nwant %q", c.row, err, c.want)
		} else if n := strings.Count(err.Error(), "\n"); n > 0 {
			t.Errorf("%s: 余計なまちがいも出ている:\n%v", c.row, err)
		}
	}
}

func partyTable(lv1, lv2, lv3 string) string {
	return tableCSV(partyTableColumns, "キャラ=男1 技名=スマッシュ Lv=1 習得=1 CT=50 "+lv1, "Lv=2 CT=60 SP=100 "+lv2, "Lv=3 CT=70 SP=300 "+lv3,
		"技名=みやぶる Lv=1 習得=5 対象=敵1人 CT=0 効果1=HPと弱点を調べる", "Lv=2 対象=自分 CT=0 SP=1", "Lv=3 対象=自分 CT=0 SP=1")
}

// 上と同じキャラと技名は空でよい。説明の〈 〉は、その行の数字から決まる。
func TestLoadPartySkillTable(t *testing.T) {
	files := sheets()
	files["s"] = partyTable(
		"対象=敵1人か全員 物魔=魔 属性=火 1人の倍率=170 全員の倍率=120 MP=11 ゲージ=2 効果1=魔防ダウン どれだけ1=30% 全員にはどれだけ1=5% いつまで1=10 効果2=ゲージLvごとにノック+ どれだけ2=2 説明=〈威力〉で魔防を〈強さ1〉ダウン〈いつまで1〉秒",
		"対象=味方1人か全員 1人の倍率=50 全員の倍率=30 HP+=30 素早さ+=5 運+=1 効果1=ゲージLv4以上でMP回復 どれだけ1=10MP 全員にはどれだけ1=5MP 説明=〈回復〉回復。ゲージ〈ゲージLv1〉以上ならMPも",
		"対象=味方1人 物魔=物 ノック=7 効果1=かばう いつまで1=3回 効果2=物防アップ どれだけ2=20 いつまで2=かばい終わるまで 説明=〈いつまで1〉回かばい〈強さ2〉アップ")
	d, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Unsupported) > 0 {
		t.Errorf("unsupported = %q", d.Unsupported)
	}
	p := d.PartySkills[0]
	if len(p) != 2 || p[0].Name != "スマッシュ" || p[1].Name != "みやぶる" || p[1].UnlockLevel != 5 || !p[1].Levels[0].Scan {
		t.Fatalf("skills = %+v", p)
	}
	want := [SkillLevels]PartySkillLevel{
		{Target: TargetBoth, Magic: true, Element: "fire", PowerSingle: 170, PowerAll: 120, MP: 11, CT: 50, TP: 2, KnockbackPerTG: 2,
			Effects: []StatEffect{{Stat: "魔防", Percent: 30, PercentAll: 5, Seconds: 10}}, Description: "中で魔防を中ダウン10秒"},
		{Target: TargetBoth, Ally: true, Element: "none", HealSingle: 0.5, HealAll: 0.3, CT: 60, SP: 100, StatBonus: Player{HP: 30, Spd: 5, Luck: 1},
			TGMPHealLevel: 4, MPHealSingle: 10, MPHealAll: 5, Description: "小回復。ゲージ4以上ならMPも"},
		{Target: TargetSingle, Ally: true, Element: "none", CT: 70, SP: 300, Knockback: 7, CoverCount: 3,
			Effects: []StatEffect{{Stat: "物防", Up: true, Percent: 20}}, Description: "3回かばい小アップ"},
	}
	for lv := range want {
		if !reflect.DeepEqual(p[0].Levels[lv], want[lv]) {
			t.Errorf("Lv%d = %+v\nwant %+v", lv+1, p[0].Levels[lv], want[lv])
		}
	}
}

// 上で使っていない味方の技の効果。
func TestLoadPartySkillTableEffects(t *testing.T) {
	for _, c := range []struct {
		row  string
		want PartySkillLevel
	}{
		{"対象=自分 効果1=カウンター どれだけ1=25% いつまで1=20 効果2=かばう いつまで2=3回", PartySkillLevel{Target: TargetSelf, CounterSeconds: 20, CounterBonus: 25, CoverCount: 3}},
		{"対象=味方1人 効果1=このHPで復活 どれだけ1=25% 効果2=物攻アップ どれだけ2=30 いつまで2=10", PartySkillLevel{Target: TargetSingle, Ally: true, ReviveHPPercent: 25,
			Effects: []StatEffect{{Stat: "物攻", Up: true, Percent: 30, Seconds: 10}}}},
		{"対象=敵1人 物魔=物 1人の倍率=200 効果1=与えたダメージでMP回復 どれだけ1=5% いつまで1=10MPまで", PartySkillLevel{Target: TargetSingle, PowerSingle: 200, DrainPercent: 5, DrainMax: 10}},
		// 攻撃しながら、自分や味方全員の能力を上げる。
		{"対象=敵1人 物魔=物 1人の倍率=200 効果1=物攻アップ 効果1の対象=自分 どれだけ1=20% いつまで1=20 効果2=物防アップ 効果2の対象=味方全員 どれだけ2=10% いつまで2=15", PartySkillLevel{Target: TargetSingle, PowerSingle: 200,
			Effects: []StatEffect{{Stat: "物攻", Up: true, To: EffectSelf, Percent: 20, Seconds: 20}, {Stat: "物防", Up: true, To: EffectAllies, Percent: 10, Seconds: 15}}}},
		{"対象=味方1人 効果1=物攻ダウン 効果1の対象=敵全員 どれだけ1=20% いつまで1=20 効果2=物防アップ 効果2の対象=味方1人 どれだけ2=10% いつまで2=15", PartySkillLevel{Target: TargetSingle, Ally: true,
			Effects: []StatEffect{{Stat: "物攻", To: EffectEnemies, Percent: 20, Seconds: 20}, {Stat: "物防", Up: true, Percent: 10, Seconds: 15}}}},
		{"対象=敵1人 物魔=物 1人の倍率=200 効果1=与えたダメージでMP回復 効果1の対象=自分 どれだけ1=5% いつまで1=10MP", PartySkillLevel{Target: TargetSingle, PowerSingle: 200, DrainPercent: 5, DrainMax: 10}},
		{"対象=自分 効果1=HPがこれ以下になる攻撃を無効 どれだけ1=10% いつまで1=1回", PartySkillLevel{Target: TargetSelf, GuardHPPercent: 10, GuardCount: 1}},
		{"対象=敵全員 物魔=魔 全員の倍率=200 効果1=ゲージLv5以上で倍率 全員にはどれだけ1=300% 効果2=HPを必ず1残す", PartySkillLevel{Target: TargetAll, Magic: true, PowerAll: 200,
			TGPowerLevel: 5, TGPowerAll: 300, NonLethal: true}},
		{"対象=敵1人 物魔=物 1人の倍率=100 効果1=物防ダウン中ならクリティカル 効果2=HPと弱点を調べる", PartySkillLevel{Target: TargetSingle, PowerSingle: 100, CritVsDefDown: true, Scan: true}},
	} {
		files := sheets()
		files["s"] = partyTable("対象=自分", "対象=自分", c.row)
		d, err := load(files)
		if err != nil {
			t.Errorf("%s: %v", c.row, err)
			continue
		}
		c.want.Element, c.want.CT, c.want.SP = "none", 70, 300
		if got := d.PartySkills[0][0].Levels[2]; len(d.Unsupported) > 0 || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v\nwant %+v (unsupported %q)", c.row, got, c.want, d.Unsupported)
		}
	}
}

// 技の名前とLvの行は、ゲームの技とちょうど合っていること。
func TestLoadPartySkillRows(t *testing.T) {
	for _, c := range []struct {
		old, new string
		want     []string
	}{
		{",みやぶる,1,", ",よく見る,1,", []string{"男1の技に「よく見る」はありません", "男1の「みやぶる」の行がありません"}},
		{",,3,", ",,2,", []string{"男1のスマッシュ Lv2 は3行目にもあります", "「スマッシュ」の Lv3 の行がありません"}},
		{",,3,", ",,4,", []string{"Lvの「4」は1〜3に", "「スマッシュ」の Lv3 の行がありません"}},
	} {
		files := sheets()
		sheet := partyTable("対象=自分", "対象=自分", "対象=自分")
		if !strings.Contains(sheet, c.old) {
			t.Fatalf("%q が見つからない", c.old)
		}
		files["s"] = strings.Replace(sheet, c.old, c.new, 1)
		_, err := load(files)
		if err == nil {
			t.Errorf("%q → %q: まちがいが出ない", c.old, c.new)
			continue
		}
		for _, want := range c.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%q が出ていない:\n%v", want, err)
			}
		}
	}
}

func TestLoadPartySkillTableProblems(t *testing.T) {
	const lv1, lv2, lv3 = "対象=敵1人 物魔=物 1人の倍率=100", "対象=敵全員 物魔=物 全員の倍率=100", "対象=自分"
	for _, c := range []struct{ lv1, lv2, lv3, want string }{
		{"対象=敵 物魔=物 1人の倍率=100", lv2, lv3, "対象の「敵」がわかりません"},
		{"対象=敵1人 物魔=物 全員の倍率=100", lv2, lv3, "(男1のスマッシュLv1): 対象が1人の技に「全員の倍率」は使えません"},
		{lv1, "対象=敵全員 物魔=物 1人の倍率=100", lv3, "対象が全員の技に「1人の倍率」は使えません"},
		{lv1, "対象=敵1人か全員 物魔=物 1人の倍率=100", lv3, "「1人の倍率」と「全員の倍率」の両方に"},
		{lv1, "対象=敵1人 1人の倍率=100", lv3, "物魔が空です"},
		{lv1 + " SP=30", lv2, lv3, "(男1のスマッシュLv1): SPはLv2から"},
		{lv1, lv2 + " SP=", lv3, "(男1のスマッシュLv2): SPを1以上に"},
		{lv1 + " 習得=", lv2, lv3, "(男1のスマッシュLv1): 習得 が空です"},
		{lv1 + " 習得=51", lv2, lv3, "習得は1〜50に"},
		{lv1, lv2, "対象=敵1人 効果1=物防ダウン どれだけ1=10", "効果の物防の いつまで に秒数を"},
		{lv1, lv2, "対象=敵1人 効果1=物防・魔防ダウン どれだけ1=10", "効果の物防・魔防の いつまで に秒数を"},
		{lv1, lv2, "対象=敵1人 効果1=与えたダメージでMP回復 どれだけ1=5", "与えたダメージでMP回復 は、どれだけ(5% など)と いつまで(10MPまで など)の両方を"},
		{lv1, lv2, "対象=敵1人 効果1=ゲージLvごとにノック+ どれだけ1=2%", "「ゲージLvごとにノック+」の どれだけ1 は「2%」ではなく「2」のように"},
		{lv1, lv2, "対象=自分 効果1=かばう いつまで1=3秒", "「かばう」の いつまで1 は「3秒」ではなく「3回」のように"},
		{lv1, lv2, "対象=味方1人 効果1=物防アップ どれだけ1=10 いつまで1=かばい終わるまで", "効果の物防の いつまで に秒数を"},
		{lv1, lv2, "対象=敵1人 効果1=物攻アップ どれだけ1=10 いつまで1=10", "「物攻アップ」は、敵には使えません"},
		{lv1, lv2, "対象=自分 効果1=物攻・魔攻アップ 効果1の対象=敵全員 どれだけ1=10 いつまで1=10", "「物攻・魔攻アップ」は、敵には使えません"},
		{lv1, lv2, "対象=敵1人か全員 効果1=物攻アップ 効果1の対象=自分 どれだけ1=10 全員にはどれだけ1=5 いつまで1=10", "効果1の対象 がある効果に、全員にはどれだけ1 は使いません"},
		{lv1, lv2, "対象=自分 効果1=かばう いつまで1=3回 効果2=物防アップ 効果2の対象=味方全員 どれだけ2=10", "効果の物防の いつまで に秒数を"},
		{lv1, lv2, "対象=自分 説明=〈威力〉ダメージ", "説明の「〈威力〉」に入れる数がこの行にありません"},
		{lv1, lv2, "対象=自分 説明=〈いりょく〉", "説明の「〈いりょく〉」に"},
	} {
		files := sheets()
		files["s"] = partyTable(c.lv1, c.lv2, c.lv3)
		_, err := load(files)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("err = %v\nwant %q", err, c.want)
		} else if n := strings.Count(err.Error(), "\n"); n > 0 {
			t.Errorf("%q: 余計なまちがいも出ている:\n%v", c.want, err)
		}
	}
}

// 「全員」の「たいき」の行。無ければnil。使えない書き方は、まちがいになる。
func TestLoadWaitAttack(t *testing.T) {
	read := func(rows ...string) (*Data, error) {
		files := sheets()
		party := partyTable("対象=自分", "対象=自分", "対象=自分")
		_, extra, _ := strings.Cut(tableCSV(partyTableColumns, rows...), "\n")
		files["s"] = party + extra
		return load(files)
	}
	d, err := read()
	if err != nil || d.WaitAttack != nil {
		t.Fatalf("行が無いとき: %+v, %v", d, err)
	}
	const head = "キャラ=全員 技名=たいき "
	for _, c := range []struct {
		row  string
		want PartySkillLevel
	}{
		{"対象=敵1人 物魔=物 1人の倍率=200 CT=95 説明=〈威力〉", PartySkillLevel{Target: TargetSingle, Element: "none", PowerSingle: 200, CT: 95, Description: "大"}},
		{"対象=敵全員 物魔=魔 属性=火 全員の倍率=150 CT=80 ゲージ=3 ノック=10 効果1=物防・魔防ダウン どれだけ1=20% いつまで1=15 効果2=ゲージLv5以上で倍率 どれだけ2=300%",
			PartySkillLevel{Target: TargetAll, Magic: true, Element: "fire", PowerAll: 150, CT: 80, TP: 3, Knockback: 10,
				Effects: []StatEffect{{Stat: "防御", Percent: 20, Seconds: 15}}, TGPowerLevel: 5, TGPowerAll: 300}},
	} {
		d, err := read(head + c.row)
		if err != nil {
			t.Errorf("%s: %v", c.row, err)
		} else if d.WaitAttack == nil || !reflect.DeepEqual(*d.WaitAttack, c.want) {
			t.Errorf("%s: %+v\nwant %+v", c.row, d.WaitAttack, c.want)
		}
	}
	const ok = "対象=敵1人 物魔=物 1人の倍率=200 CT=95"
	for _, c := range []struct {
		rows []string
		want string
	}{
		{[]string{"キャラ=全員 技名=合体 " + ok}, "技名は「たいき」にしてください"},
		{[]string{head + "対象=自分 CT=95"}, "対象は 敵1人 か 敵全員 に"},
		{[]string{head + "対象=敵1人か全員 物魔=物 1人の倍率=200 全員の倍率=100 CT=95"}, "対象は 敵1人 か 敵全員 に"},
		{[]string{head + "対象=敵1人 CT=95"}, "「1人の倍率」(敵全員なら「全員の倍率」)を1以上に"},
		{[]string{head + ok + " MP=5"}, "MP は使いません"},
		{[]string{head + ok + " Lv=1"}, "Lv は使いません"},
		{[]string{head + ok + " 効果1=HPを必ず1残す"}, "たいきで使える効果は"},
		{[]string{head + ok + " 効果1=攻撃アップ どれだけ1=10 いつまで1=10"}, "たいきで使える効果は"},
		{[]string{head + ok + " 効果1=物防ダウン 効果1の対象=敵全員 どれだけ1=10 いつまで1=10"}, "たいきの効果は、技の対象にだけかかります"},
		{[]string{head + ok, head + ok}, "全員の行は8行目にもあります"},
	} {
		_, err := read(c.rows...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err = %v\nwant %q", c.rows, err, c.want)
		} else if n := strings.Count(err.Error(), "\n"); n > 0 {
			t.Errorf("%q: 余計なまちがいも出ている:\n%v", c.rows, err)
		}
	}
}

// ゲームがまだできない効果は、まちがいにせず Unsupported に出して読み進める。
func TestTableUnsupportedEffects(t *testing.T) {
	d, err := enemyTable("対象=味方1人 ノック=5 効果1=毒 どれだけ1=10 いつまで1=5 効果2=素早さアップ どれだけ2=10 いつまで2=5")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"敵の技シート 2行目(体当たり): 効果1の「毒」はゲームがまだできません",
		"敵の技シート 2行目(体当たり): 効果2の「素早さアップ」はゲームがまだできません",
	}
	if !reflect.DeepEqual(d.Unsupported, want) || d.EnemySkills[0].Knockback != 5 {
		t.Errorf("unsupported = %q, skill = %+v", d.Unsupported, d.EnemySkills[0])
	}

	files := sheets()
	files["s"] = partyTable("対象=自分", "対象=自分", "対象=自分 効果1=素早さアップ どれだけ1=10 いつまで1=10")
	if d, err = load(files); err != nil {
		t.Fatal(err)
	}
	if want := []string{"味方の技シート 4行目(男1のスマッシュLv3): 効果1の「素早さアップ」はゲームがまだできません"}; !reflect.DeepEqual(d.Unsupported, want) {
		t.Errorf("unsupported = %q", d.Unsupported)
	}
}

// 名前を変える前の見出しと効果の書き方も、同じ意味で読める。
func TestLoadSkillTableOldNames(t *testing.T) {
	sameEnemy := func(now, old string) {
		a, errA := enemyTable(now)
		b, errB := enemyTable(old)
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if len(b.Unsupported) > 0 || !reflect.DeepEqual(a.EnemySkills, b.EnemySkills) {
			t.Errorf("%s: %+v\nwant %+v (unsupported %q)", old, b.EnemySkills[0], a.EnemySkills[0], b.Unsupported)
		}
	}
	sameEnemy("対象=味方全員 効果1=物攻・魔攻・物防・魔防ダウン どれだけ1=30 いつまで1=20", "対象=味方全員 効果1=全能力ダウン どれだけ1=30 いつまで1=20")
	// 前の名前には、だれにかかるかが書いてあるので、効果の対象は空でよい。
	for _, name := range []string{"自分のHPを減らす", "自分のHP減"} {
		sameEnemy("対象=味方1人 効果1=HPを減らす 効果1の対象=自分 どれだけ1=10% 効果2=ゲージを0にする 効果2の対象=味方全員", "対象=味方1人 効果1="+name+" どれだけ1=10% 効果2=味方のゲージを0にする")
	}
	for _, name := range []string{"与えたダメージでHP回復", "HP吸収"} {
		sameEnemy("対象=味方1人 物魔=魔 倍率=150 効果1=与えたダメージでHP回復 どれだけ1=33.3% いつまで1=80HPまで",
			"対象=味方1人 物魔=魔 倍率=150 効果1="+name+" どれだけ1=33.3% 効果2="+name+"の上限 どれだけ2=80HP")
	}
	const drain = "対象=敵1人 物魔=物 1人の倍率=120 "
	var levels [3][]PartySkill
	for i, row := range []string{drain + "効果1=与えたダメージでMP回復 どれだけ1=5% いつまで1=10MPまで",
		drain + "効果1=与えたダメージでMP回復 どれだけ1=5% 効果2=与えたダメージでMP回復の上限 どれだけ2=10MP",
		drain + "効果1=MP吸収 どれだけ1=5% 効果2=MP吸収の上限 どれだけ2=10MP"} {
		f := sheets()
		f["s"] = partyTable(row, row, row)
		d, err := load(f)
		if err != nil || len(d.Unsupported) > 0 {
			t.Fatal(err, d.Unsupported)
		}
		levels[i] = d.PartySkills[0]
	}
	if !reflect.DeepEqual(levels[0], levels[1]) || !reflect.DeepEqual(levels[0], levels[2]) || levels[0][0].Levels[0].DrainMax != 10 {
		t.Errorf("前の名前のMP回復: %+v\nwant %+v", levels[1:], levels[0])
	}

	files := sheets()
	files["k"] = tableCSV(enemyTableColumns, "技名=体当たり 対象=味方1人 CT=95 効果1=物攻ダウン どれだけ1=30% いつまで1=15秒", "技名=噛みつき 対象=味方1人 CT=0")
	files["s"] = partyTable(
		"対象=敵1人か全員 物魔=魔 1人の倍率=170 全員の倍率=120 効果1=物防・魔防ダウン どれだけ1=30% 全員にはどれだけ1=5% いつまで1=10",
		"対象=味方1人 素早さ+=5 効果1=このHPで復活 どれだけ1=25% 効果2=物防・魔防アップ どれだけ2=20 いつまで2=10",
		"対象=敵全員 物魔=魔 全員の倍率=250 効果1=ゲージLv5以上で倍率 どれだけ1=300% 効果2=HPを必ず1残す")
	now, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	head, rows, _ := strings.Cut(files["s"], "\n")
	head = strings.NewReplacer("全員にはどれだけ", "全員の数", "どれだけ", "数", "いつまで", "秒・回").Replace(head)
	files["k"] = strings.NewReplacer("どれだけ", "数", "いつまで", "秒").Replace(files["k"])
	files["s"] = head + "\n" + strings.NewReplacer("物防・魔防", "防御", "このHPで復活", "復活HP", "HPを必ず1残す", "HPを1残す", "以上で倍率", "で倍率").Replace(rows)
	old, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if len(old.Unsupported) > 0 || !reflect.DeepEqual(old.PartySkills, now.PartySkills) {
		t.Errorf("前の見出し: %+v\nwant %+v (unsupported %q)", old.PartySkills[0], now.PartySkills[0], old.Unsupported)
	}
	if !reflect.DeepEqual(old.EnemySkills, now.EnemySkills) || len(now.EnemySkills[0].Debuffs) != 1 {
		t.Errorf("前の見出しの敵の技: %+v\nwant %+v", old.EnemySkills, now.EnemySkills)
	}
	if l := now.PartySkills[0][0].Levels[2]; l.TGPowerAll != 300 || l.TGPowerSingle != 0 {
		t.Errorf("敵全員の技のゲージLv5以上で倍率: %+v", l)
	}
}
