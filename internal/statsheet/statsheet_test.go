package statsheet

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// game はゲームに今入っている技。敵の技は、敵の技のシートを読まないときに使う。
var game = Game{
	EnemySkills: map[string]SkillRule{"体当たり": {Chance: 30}, "噛みつき": {Chance: 30}},
	PartySkills: [PartySize][]string{{"スマッシュ", "みやぶる"}},
}

const enemyHeader = "名前,レベル,経験値,HP,MP,物攻,魔攻,物防,魔防,素早さ,SP,属性,火耐性,雷耐性,氷耐性,風耐性,技"

// sheets は正しい5枚のシート。テストごとに1か所だけ書き換えて使う。
// キャラごとの並び、メモの列、説明つきの見出しも入れてある。
func sheets() map[string]string {
	var players, exp strings.Builder
	players.WriteString("キャラ,レベル,HP,MP,物攻,魔攻,物防,魔防,素早さ,運,メモ\n")
	exp.WriteString("レベル,次のレベルまで\n")
	for slot := range PartySize {
		for lv := 1; lv <= PlayerLevels; lv++ {
			fmt.Fprintf(&players, "%s,%d,%d,10,1,2,3,4,5,6,=X\n", SlotNames[slot], lv, 100+slot)
		}
	}
	for lv := 1; lv <= PlayerLevels; lv++ {
		fmt.Fprintf(&exp, "%d,%d\n", lv, lv*10)
	}
	return map[string]string{
		"p": players.String(),
		"x": exp.String(),
		"e": strings.Replace(enemyHeader, ",火耐性", ",撃破に必要な回数(計算),火耐性(マイナスで弱点)", 1) +
			"\nスライム,1,2,30,4,5,6,7,8,9,10,なし,3,-20,0,0,0,\"体当たり、噛みつき\"\n,,,,,,,,,,,,,,,,,\n",
		"b": "ボス,名前(メモ)," + strings.TrimPrefix(enemyHeader, "名前,") + "\n1,花子さん,1,2,30,4,5,6,7,8,9,10,火,0,1,2,3,\n",
		// 全角の数字・記号、2つ以上の効果(改行も)、メモの列も入れてある。
		"k": "技名,倍率,対象,属性,MP,CT(重さ),効果,発動条件,メモ\n" +
			"体当たり,115,単,物,0,95,,30%,\n" +
			"噛みつき,105,全体,魔法,3,60,\"対象を２０ノックバック、物防を10%下げる（10秒）\nこの技をした直後、もう1回この技をやる\",７０％,x\n",
	}
}

func load(files map[string]string) (*Data, error) {
	cfg := Config{PlayerStatsURL: "p", PlayerExpURL: "x", EnemiesURL: "e", BossesURL: "b"}
	if _, ok := files["k"]; ok {
		cfg.EnemySkillsURL = "k"
	}
	if _, ok := files["s"]; ok {
		cfg.PartySkillsURL = "s"
	}
	return Load(cfg, func(src string) ([]byte, error) { return []byte(files[src]), nil }, game)
}

func TestLoad(t *testing.T) {
	d, err := load(sheets())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.Players[49][3], (Player{103, 10, 1, 2, 3, 4, 5, 6}); got != want {
		t.Errorf("player = %+v, want %+v", got, want)
	}
	if d.ExpToNext[49] != 500 {
		t.Errorf("exp = %d, want 500", d.ExpToNext[49])
	}
	// 空の行は飛ばす。間の計算用の列は読まない。
	if len(d.Enemies) != 1 || !reflect.DeepEqual(d.Enemies[0].Skills, []SkillUse{{"体当たり", 30}, {"噛みつき", 70}}) || d.Enemies[0].Resist[0] != -20 || d.Enemies[0].Element != "none" {
		t.Errorf("enemies = %+v", d.Enemies)
	}
	if b := d.Bosses[0]; b.Name != "boss_1" || b.Lv != 1 || b.Element != "fire" || b.Resist != [4]int{0, 1, 2, 3} || b.Skills != nil {
		t.Errorf("boss = %+v", b)
	}
	want := []EnemySkill{
		{Name: "体当たり", Power: 115, CT: 95, Chance: 30},
		{Name: "噛みつき", Power: 105, All: true, Magic: true, MP: 3, CT: 60, Knockback: 20, Repeat: true,
			Debuffs: []Debuff{{Stat: "物防", Percent: 10, Seconds: 10}}, Chance: 70},
	}
	if !reflect.DeepEqual(d.EnemySkills, want) {
		t.Errorf("skills = %+v\nwant %+v", d.EnemySkills, want)
	}
}

// 敵の技のシートの場所が空なら、技の列はゲームの技と照らし合わせる。
func TestLoadWithoutSkillSheet(t *testing.T) {
	files := sheets()
	delete(files, "k")
	d, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if d.EnemySkills != nil || !reflect.DeepEqual(d.Enemies[0].Skills, []SkillUse{{"体当たり", 30}, {"噛みつき", 30}}) {
		t.Errorf("skills = %v, enemy skills = %v", d.EnemySkills, d.Enemies[0].Skills)
	}
	files["e"] = strings.Replace(files["e"], "体当たり、噛みつき", "体当たり、溶ける", 1)
	if _, err := load(files); err == nil || !strings.Contains(err.Error(), "技の「溶ける」はありません") {
		t.Errorf("err = %v", err)
	}
}

// 敵の技の列に書いた%は、その敵だけの確率になる(書かない技は発動条件)。
func TestLoadSkillChances(t *testing.T) {
	for _, c := range []struct {
		cell string
		want []SkillUse
	}{
		{"体当たり 20%、噛みつき 10%", []SkillUse{{"体当たり", 20}, {"噛みつき", 10}}},
		{"体当たり20%/噛みつき", []SkillUse{{"体当たり", 20}, {"噛みつき", 70}}},
		{"体当たり（２０％）、噛みつき:5", []SkillUse{{"体当たり", 20}, {"噛みつき", 5}}},
		{"体当たり　0%\n噛みつき 100%", []SkillUse{{"体当たり", 0}, {"噛みつき", 100}}},
		{"体当たり 20% 噛みつき 10%", []SkillUse{{"体当たり", 20}, {"噛みつき", 10}}},
		{"体当たり=20%、噛みつき 10", []SkillUse{{"体当たり", 20}, {"噛みつき", 10}}},
	} {
		files := sheets()
		files["e"] = strings.Replace(files["e"], "体当たり、噛みつき", c.cell, 1)
		d, err := load(files)
		if err != nil {
			t.Errorf("%q: %v", c.cell, err)
			continue
		}
		if !reflect.DeepEqual(d.Enemies[0].Skills, c.want) {
			t.Errorf("%q: skills = %v, want %v", c.cell, d.Enemies[0].Skills, c.want)
		}
	}
}

func TestLoadProblems(t *testing.T) {
	cases := []struct {
		name, sheet, old, new string
		want                  []string
	}{
		{"数字でない", "e", "スライム,1,2,30,4,5", "スライム,1,2,30,4,5o", []string{"敵シート 2行目(スライム): 物攻 の「5o」は整数ではありません"}},
		{"小数", "e", "スライム,1,2,30", "スライム,1,2,30.5", []string{"HP の「30.5」は整数ではありません"}},
		{"空", "p", "白髪女,1,101,10,1", "白髪女,1,101,10,", []string{"味方シート 52行目(白髪女 Lv1): 物攻 が空です"}},
		{"HPが0", "b", "1,花子さん,1,2,30", "1,花子さん,1,2,0", []string{"ボスシート 2行目(ボス1): HP は1以上"}},
		{"知らない技", "e", "体当たり、噛みつき", "たいあたり", []string{"技の「たいあたり」はありません"}},
		{"英語の属性", "b", ",火,", ",fire,", []string{"属性の「fire」は使えません"}},
		{"ボスの番号", "b", "1,花子さん", "boss_1,花子さん", []string{"ボスの列は 1 のような番号に"}},
		{"行が減った", "x", "50,500\n", "", []string{"経験値シート: Lv50 の行がありません"}},
		{"同じ行が2つ", "p", "白髪女,1,", "男2,1,", []string{"味方シート 102行目: 男2 Lv1 は52行目にもあります", "行が足りません: 白髪女 Lv1"}},
		{"知らないキャラ", "p", "白髪女,1,", "2,1,", []string{"キャラの「2」がわかりません", "行が足りません: 白髪女 Lv1"}},
		{"英語の見出し", "e", "名前,レベル", "Name,レベル", []string{"1行目に「名前」の列がありません"}},
		{"列が2つ", "e", "名前,レベル", "名前,レベル,レベル", []string{"「レベル」の列が2つあります"}},
		{"公開が止まった", "e", "名前", "<!DOCTYPE html>名前", []string{"ウェブに公開"}},
		{"複数まとめて", "e", "スライム,1,2,30", "スライム,a,b,30", []string{"レベル の「a」", "経験値 の「b」"}},
		{"技の確率が100%こえ", "k", "30%,", "31%,", []string{"敵シート 2行目(スライム): 技の確率を足すと101%"}},
		{"対象", "k", "115,単,", "115,横,", []string{"対象の「横」がわかりません(単 か 全)"}},
		{"属性", "k", "単,物,", "単,火,", []string{"属性の「火」がわかりません(物 か 魔)"}},
		{"対象が空", "k", "115,単,", "115,,", []string{"(体当たり): 対象が空です"}},
		{"続きの技の元が無い", "k", "0,95,,", "0,95,無い技の発動後だけ発動,", []string{"「無い技」という技はありません"}},
		{"使えるときが無い", "k", "0,95,,", "0,95,残りHPが20%以上80%未満の時は発動しない,", []string{"残りHPの書き方だと、使えるときがありません"}},
		{"発動条件", "k", "30%,", "たまに,", []string{"発動条件の「たまに」は 70% のように"}},
		{"CT", "k", "0,95,", "0,120,", []string{"CTは0〜100に"}},
		{"倍率がマイナス", "k", "体当たり,115", "体当たり,-1", []string{"倍率は0以上に"}},
		{"カウンターの技が無い", "k", "0,95,,", "0,95,カウンター攻撃は無い技で,", []string{"カウンター攻撃の「無い技」という技はありません"}},
		{"技名がかぶる", "k", "噛みつき,105", "体当たり,105", []string{"「体当たり」は2行目にもあります", "技の「噛みつき」はありません"}},
		{"発動条件の列が無い", "k", "発動条件", "確率", []string{"敵シート 2行目(スライム): 技の「体当たり」の確率がありません", "技の「噛みつき」の確率がありません"}},
		{"敵の技の列の確率", "e", "体当たり、噛みつき", "体当たり 101%、噛みつき", []string{"技の確率の「101%」は0〜100%に"}},
		{"確率だけ", "e", "体当たり、噛みつき", "30%、体当たり", []string{"技の列の「30%」の前に技名がありません"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := sheets()
			if !strings.Contains(files[c.sheet], c.old) {
				t.Fatalf("%q が見つからない", c.old)
			}
			files[c.sheet] = strings.Replace(files[c.sheet], c.old, c.new, 1)
			_, err := load(files)
			var problems Problems
			if !errors.As(err, &problems) {
				t.Fatalf("err = %v, want Problems", err)
			}
			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%q が出ていない:\n%v", want, err)
				}
			}
			if len(problems) > len(c.want) {
				t.Errorf("余計なまちがいも出ている:\n%v", err)
			}
		})
	}
}

func TestLoadFetchError(t *testing.T) {
	_, err := Load(Config{}, func(string) ([]byte, error) { return nil, errors.New("offline") }, game)
	var problems Problems
	if err == nil || errors.As(err, &problems) || !strings.Contains(err.Error(), "offline") {
		t.Errorf("err = %v, want a plain fetch error", err)
	}
}

// partySheet は男1の技2つ(スマッシュ・みやぶる)の正しい味方の技のシート。
// 並べ替え、見出しの説明、全角、ふつうでない効果をいろいろ入れてある。
func partySheet() string {
	return "キャラ,技名,技Lv,習得レベル(Lv1の行だけ),対象,物魔,属性,倍率1人,倍率全員,回復1人,回復全員,MP,CT,TP,必要SP,ステータス変化,効果,説明,メモ\n" +
		"男1,みやぶる,1,1,敵1人,魔,,,,,,5,50,3,,,HPと弱点を調べる,調べる,\n" +
		"男1,スマッシュ,1,1,敵1人か全員,物,火,150,100,,,6,50,2,,,\"魔防を10%(全員なら5%)下げる(10秒)\",パンチ,\n" +
		"男1,スマッシュ,2,,敵1人,物,,200,,,,12,65,2,100,\"物攻+20、素早さ+5\",対象を７ノックバック（TGレベルが1上がるごとに+2）,,\n" +
		"男1,スマッシュ,3,,自分,,,,,,,20,80,3,300,,\"単体攻撃を3回かばう、物防を20%上げる\n20秒カウンター(威力+25%)\",,\n" +
		"男1,みやぶる,3,,味方1人か全員,魔,,,,1.5,0.5,15,50,4,100,,\"TGレベル4以上でMPも10回復(全員なら5)、倒せない\",,\n" +
		"男1,みやぶる,2,,味方1人,,,,,,,8,50,3,50,,\"HP25%で復活させる、ダメージの1/20のMPを回復(最大10)、HPが10%以下になる攻撃を1回無効、物防が下がった敵には確定クリティカル、TGレベル5以上で倍率全員300\",,\n"
}

func TestLoadPartySkills(t *testing.T) {
	files := sheets()
	files["s"] = partySheet()
	d, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Unsupported) > 0 {
		t.Errorf("unsupported = %v", d.Unsupported)
	}
	p := d.PartySkills[0]
	if len(p) != 2 || p[0].Name != "みやぶる" || p[1].Name != "スマッシュ" || p[1].UnlockLevel != 1 {
		t.Fatalf("skills = %+v", p)
	}
	sm := p[1].Levels
	want1 := PartySkillLevel{Target: TargetBoth, Element: "fire", PowerSingle: 150, PowerAll: 100, MP: 6, CT: 50, TP: 2,
		Effects: []StatEffect{{Stat: "魔防", Percent: 10, PercentAll: 5, Seconds: 10}}, Description: "パンチ"}
	if !reflect.DeepEqual(sm[0], want1) {
		t.Errorf("Lv1 = %+v\nwant %+v", sm[0], want1)
	}
	if l := sm[1]; l.Knockback != 7 || l.KnockbackPerTG != 2 || l.StatBonus != (Player{PhysAtk: 20, Spd: 5}) || l.SP != 100 {
		t.Errorf("Lv2 = %+v", l)
	}
	if l := sm[2]; l.Target != TargetSelf || l.CoverCount != 3 || l.CounterSeconds != 20 || l.CounterBonus != 25 ||
		!reflect.DeepEqual(l.Effects, []StatEffect{{Stat: "物防", Up: true, Percent: 20}}) {
		t.Errorf("Lv3 = %+v", l)
	}
	my := p[0].Levels
	if l := my[0]; !l.Scan || !l.Magic || l.Target != TargetSingle || l.Ally {
		t.Errorf("みやぶるLv1 = %+v", l)
	}
	if l := my[1]; !l.Ally || l.ReviveHPPercent != 25 || l.DrainPercent != 5 || l.DrainMax != 10 || l.GuardHPPercent != 10 ||
		l.GuardCount != 1 || !l.CritVsDefDown || l.TGPowerLevel != 5 || l.TGPowerAll != 300 {
		t.Errorf("みやぶるLv2 = %+v", l)
	}
	if l := my[2]; l.HealSingle != 1.5 || l.HealAll != 0.5 || l.TGMPHealLevel != 4 || l.MPHealSingle != 10 || l.MPHealAll != 5 || !l.NonLethal {
		t.Errorf("みやぶるLv3 = %+v", l)
	}
}

// 敵の技だけの効果(使った敵・敵全体・金縛りなど)と、効果2の列、倍率0。
func TestLoadEnemySkillEffects(t *testing.T) {
	for _, c := range []struct {
		text string
		want EnemySkill
	}{
		{"物防・魔防を50%下げる(7秒)", EnemySkill{Debuffs: []Debuff{{"防御", 50, 7}}}},
		{"与ダメージの50%を回復", EnemySkill{DrainNum: 50, DrainDen: 100}},
		{"通常攻撃しか使えないようにする", EnemySkill{SealSeconds: EnemyTimedDefault}},
		{"通常攻撃しか使えないようにする(8秒)", EnemySkill{SealSeconds: 8}},
		{"自身のHPを200減らす", EnemySkill{SelfLoss: 200}},
		{"自身のHPを10%下げる", EnemySkill{SelfLossPercent: 10}},
		{"自身のHPを7%回復する", EnemySkill{SelfHealPercent: 7}},
		{"敵全体のHPを30%回復", EnemySkill{TeamHealPercent: 30}},
		{"HPを1にする", EnemySkill{HPToOne: true}},
		{"敵全体の物攻・魔攻を30%上げる(15秒)", EnemySkill{Team: []StatEffect{{Stat: "攻撃", Up: true, Percent: 30, Seconds: 15}}}},
		{"自身の物防・魔防を1000%下げる(15秒)", EnemySkill{Self: []StatEffect{{Stat: "防御", Percent: 1000, Seconds: 15}}}},
		{"自身の物攻を100%上げる(30秒)、自身のHPの30%を減らす",
			EnemySkill{SelfLossPercent: 30, Self: []StatEffect{{Stat: "物攻", Up: true, Percent: 100, Seconds: 30}}}},
		{"自身をカウンター状態にする、物攻を50%上げる(15秒)カウンター攻撃は噛みつきで",
			EnemySkill{CounterSeconds: EnemyTimedDefault, CounterSkill: "噛みつき", Self: []StatEffect{{Stat: "物攻", Up: true, Percent: 50, Seconds: 15}}}},
		{"与えたダメージの1/2のHPを回復(最大100)", EnemySkill{DrainNum: 1, DrainDen: 2, DrainMax: 100}},
		{"対象を通常攻撃しか使えないようにする(60秒)", EnemySkill{SealSeconds: 60}},
		{"この技を使った直後、自身のHPを999減らす/対象:自分", EnemySkill{SelfLoss: 999}},
		{"物攻・魔攻を60%上げる(15秒)/対象:敵全体", EnemySkill{Team: []StatEffect{{Stat: "攻撃", Up: true, Percent: 60, Seconds: 15}}}},
		{"最大HPの30%回復する/対象:自分", EnemySkill{SelfHealPercent: 30}},
		{"最大HPの30%回復／対象：敵全体", EnemySkill{TeamHealPercent: 30}},
		{"最大HPの10%下げる/対象:自分", EnemySkill{SelfLossPercent: 10}},
		{"対象:自分", EnemySkill{}},
		{"物攻を50%下げる", EnemySkill{Debuffs: []Debuff{{"物攻", 50, EnemyTimedDefault}}}},
		{"物攻・魔攻・魔防を20%下げる(15秒)", EnemySkill{Debuffs: []Debuff{{"攻撃", 20, 15}, {"魔防", 20, 15}}}},
		{"20秒カウンター(威力+25%)カウンター攻撃は噛みつきで/対象:自分", EnemySkill{CounterSeconds: 20, CounterBonus: 25, CounterSkill: "噛みつき"}},
		{"物防・魔防を1にする(20秒)、受けるダメージが10倍になる/対象:自分", EnemySkill{WeakSeconds: 20, DefToOne: true, DamagePercent: 1000}},
		{"無敵状態にする(20秒)/対象:自分", EnemySkill{InvincibleSeconds: 20}},
		{"噛みつきの発動後だけ発動、最大HPを3/4にする", EnemySkill{After: "噛みつき", MaxHPPercent: 75}},
		{"残りHPが80%未満の時は発動しない", EnemySkill{MinHP: 80}},
		{"残りHPが80%以上60%未満の時は発動しない", EnemySkill{MinHP: 60, BelowHP: 80}},
		{"残りHPが6%以上の時は発動しない", EnemySkill{BelowHP: 6}},
		{"残りHPが20%未満になった時に1回だけ発動、TPを0にする、物防・魔防を30%上げる(180秒)/対象:自分",
			EnemySkill{OnceBelow: 20, GaugeToZero: true, Self: []StatEffect{{Stat: "防御", Up: true, Percent: 30, Seconds: 180}}}},
	} {
		files := sheets()
		files["k"] = "技名,倍率,対象,属性,MP,CT,効果,効果2\n体当たり,0,単,物,0,95,対象を5ノックバック," + c.text + "\n噛みつき,1,単,物,0,0,,\n"
		files["e"] = strings.Replace(files["e"], "体当たり、噛みつき", "体当たり 1%", 1)
		d, err := load(files)
		if err != nil {
			t.Errorf("%s: %v", c.text, err)
			continue
		}
		c.want.Name, c.want.CT, c.want.Knockback = "体当たり", 95, 5
		if len(d.Unsupported) > 0 || !reflect.DeepEqual(d.EnemySkills[0], c.want) {
			t.Errorf("%s: %+v\nwant %+v (unsupported %q)", c.text, d.EnemySkills[0], c.want, d.Unsupported)
		}
	}
}

// 「対象」が空で「対象:自分」とある技は味方を攻撃しない(倍率は0になる)。
// 「スマッシュ」は「スマッシュ=Ω」のこと。技名が数字や「=」入りでも、技の列を
// 読める。続きの技と1回だけの技には%が要らず、残りHPで分かれた技の確率は
// 別々に足す。
func TestLoadBossStyleSkills(t *testing.T) {
	files := sheets()
	files["k"] = "技名,倍率,対象,属性,MP,CT,効果,効果2\n" +
		"構え,200,,物,0,80,,20秒カウンター(威力+25%)カウンター攻撃はスマッシュで/対象:自分\n" +
		"スマッシュ=Ω,150,単,物,0,80,,残りHPが80%未満の時は発動しない\n" +
		"5,0,,物,0,40,,残りHPが80%以上6%未満の時は発動しない/対象:自分\n" +
		"4,0,,物,0,40,,5の発動後だけ発動/対象:自分\n" +
		"割れた…！,0,,物,0,0,,残りHPが6%未満になった時に1回だけ発動/対象:自分\n" +
		"抵抗,10,単,物,0,30,,残りHPが6%以上の時は発動しない\n"
	files["e"] = strings.Replace(files["e"], "体当たり、噛みつき", "スマッシュ=Ω 100%、5 100%、4、割れた…！、抵抗=100%", 1)
	d, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if sk := d.EnemySkills[0]; sk.Power != 0 || sk.CounterSkill != "スマッシュ=Ω" || len(d.Unsupported) > 0 {
		t.Errorf("構え = %+v (unsupported %q)", sk, d.Unsupported)
	}
	want := []SkillUse{{"スマッシュ=Ω", 100}, {"5", 100}, {"4", 0}, {"割れた…！", 0}, {"抵抗", 100}}
	if !reflect.DeepEqual(d.Enemies[0].Skills, want) {
		t.Errorf("技の列 = %v, want %v", d.Enemies[0].Skills, want)
	}
	files["e"] = strings.Replace(files["e"], "抵抗=100%", "抵抗 100%、構え 1%", 1)
	if _, err := load(files); err == nil || !strings.Contains(err.Error(), "足すと101%") {
		t.Errorf("同時に使える技の合計が100%%をこえたのに: %v", err)
	}
}

// ゲームがまだできない効果は、まちがいにせず Unsupported に出し、
// 読める効果はそのまま読む。
func TestLoadUnsupportedEffects(t *testing.T) {
	files := sheets()
	files["k"] = strings.Replace(files["k"], ",,30%", ",毒にする、対象を5ノックバック,30%", 1)
	files["s"] = strings.Replace(partySheet(), "HPと弱点を調べる", "HPと弱点を調べる、魔攻を10%上げる(10秒)", 1)
	d, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"敵の技シート 2行目(体当たり): 効果の「毒にする」はゲームがまだできません",
		"味方の技シート 2行目(男1のみやぶるLv1): 効果の「魔攻を10%上げる(10秒)」はゲームがまだできません",
	}
	if !reflect.DeepEqual(d.Unsupported, want) {
		t.Errorf("unsupported = %q", d.Unsupported)
	}
	if d.EnemySkills[0].Knockback != 5 {
		t.Errorf("読める効果が読まれていない: %+v", d.EnemySkills[0])
	}
}

func TestLoadPartySkillProblems(t *testing.T) {
	cases := []struct {
		name, old, new string
		want           []string
	}{
		{"名前を変えた", "男1,みやぶる,1", "男1,よく見る,1", []string{"男1の技に「よく見る」はありません", "「みやぶる」の技Lv1 の行がありません"}},
		{"レベルの行が無い", "男1,みやぶる,3,", "男1,みやぶる,2,", []string{"男1のみやぶる Lv2 は", "「みやぶる」の技Lv3 の行がありません"}},
		{"技Lv", "男1,みやぶる,3,", "男1,みやぶる,4,", []string{"技Lvの「4」は1〜3", "技Lv3 の行がありません"}},
		{"対象", "敵1人か全員,物,火", "みんな,物,火", []string{"対象の「みんな」がわかりません"}},
		{"必要SPが無い", "12,65,2,100,", "12,65,2,,", []string{"(男1のスマッシュLv2): 必要SPを1以上に"}},
		{"Lv1に必要SP", "6,50,2,,", "6,50,2,30,", []string{"必要SPはLv2から"}},
		{"ステータス変化", "物攻+20、素早さ+5", "攻撃力+20", []string{"ステータス変化の「攻撃力+20」は"}},
		{"秒数が無い", "(10秒)\"", "\"", []string{"効果の魔防に秒数を書いてください"}},
		{"回復", "1.5,0.5", "たくさん,0.5", []string{"回復1人 の「たくさん」は 0.5 のような数に"}},
		{"習得レベル", "男1,みやぶる,1,1,", "男1,みやぶる,1,,", []string{"(男1のみやぶるLv1): 習得レベル が空です"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := sheets()
			files["s"] = partySheet()
			if !strings.Contains(files["s"], c.old) {
				t.Fatalf("%q が見つからない", c.old)
			}
			files["s"] = strings.Replace(files["s"], c.old, c.new, 1)
			_, err := load(files)
			if err == nil {
				t.Fatal("まちがいが出ない")
			}
			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%q が出ていない:\n%v", want, err)
				}
			}
		})
	}
}
