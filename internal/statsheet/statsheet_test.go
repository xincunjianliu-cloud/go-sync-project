package statsheet

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
)

// game はゲームに今入っている技。敵の技は、敵の技のシートを読まないときに使う。
var game = Game{
	EnemySkills: map[string]SkillRule{"体当たり": {}, "噛みつき": {}},
	PartySkills: [PartySize][]string{{"スマッシュ", "みやぶる"}},
}

// enemySkillCell は sheets の敵の技の列。
const enemySkillCell = "体当たり 30%、噛みつき ７０％"

const enemyHeader = "名前,レベル,経験値,HP,物攻,魔攻,物防,魔防,素早さ,SP,火耐性,雷耐性,氷耐性,風耐性,技"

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
			"\nスライム,1,2,30,5,6,7,8,9,10,3,-20,0,0,0,\"体当たり 30%、噛みつき ７０％\"\n,,,,,,,,,,,,,,,,\n",
		"b": "ボス,名前(メモ)," + strings.TrimPrefix(enemyHeader, "名前,") + "\n1,花子さん,1,2,30,5,6,7,8,9,10,0,1,2,3,\n",
		// 全角の数字・記号と、メモの列も入れてある。
		"k": "技名,対象,物魔,倍率,回数,CT(重さ),ノック,効果1,どれだけ1,いつまで1,効果2,どれだけ2,いつまで2,HP以上,HP未満,出し方,メモ\n" +
			"体当たり,味方1人,物,115,,95,,,,,,,,,,,\n" +
			"噛みつき,味方全員,魔法,105,2,60,２０,物防ダウン,１０％,10,,,,,,,x\n",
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
	if len(d.Enemies) != 1 || !reflect.DeepEqual(d.Enemies[0].Skills, []SkillUse{{"体当たり", 30}, {"噛みつき", 70}}) || d.Enemies[0].Resist[0] != -20 {
		t.Errorf("enemies = %+v", d.Enemies)
	}
	if b := d.Bosses[0]; b.Name != "boss_1" || b.Lv != 1 || b.Resist != [4]int{0, 1, 2, 3} || b.Skills != nil {
		t.Errorf("boss = %+v", b)
	}
	want := []EnemySkill{
		{Name: "体当たり", Power: 115, CT: 95},
		{Name: "噛みつき", Power: 105, All: true, Magic: true, CT: 60, Knockback: 20, Repeat: true,
			Debuffs: []StatEffect{{Stat: "物防", Percent: 10, Seconds: 10}}},
	}
	if !reflect.DeepEqual(d.EnemySkills, want) {
		t.Errorf("skills = %+v\nwant %+v", d.EnemySkills, want)
	}
}

// 数字は全角でも読む(スマホで打つと全角になりやすい)。
func TestLoadFullWidthDigits(t *testing.T) {
	files := sheets()
	files["e"] = strings.Replace(files["e"], "スライム,1,2,30", "スライム,１,2,３０", 1)
	files["b"] = strings.Replace(files["b"], "\n1,", "\n１,", 1)
	files["x"] = strings.Replace(files["x"], "\n50,500", "\n５０,５００", 1)
	d, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if e := d.Enemies[0]; e.Lv != 1 || e.HP != 30 || d.Bosses[0].Name != "boss_1" || d.ExpToNext[49] != 500 {
		t.Errorf("敵 = %+v, ボス = %q, 経験値 = %d", e, d.Bosses[0].Name, d.ExpToNext[49])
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
	if d.EnemySkills != nil || !reflect.DeepEqual(d.Enemies[0].Skills, []SkillUse{{"体当たり", 30}, {"噛みつき", 70}}) {
		t.Errorf("skills = %v, enemy skills = %v", d.EnemySkills, d.Enemies[0].Skills)
	}
	files["e"] = strings.Replace(files["e"], "噛みつき", "溶ける", 1)
	if _, err := load(files); err == nil || !strings.Contains(err.Error(), "技の「溶ける」はありません") {
		t.Errorf("err = %v", err)
	}
}

// 敵の技の列に書いた%が、その敵がその技を使う確率になる。
func TestLoadSkillChances(t *testing.T) {
	for _, c := range []struct {
		cell string
		want []SkillUse
	}{
		{"体当たり 20%、噛みつき 10%", []SkillUse{{"体当たり", 20}, {"噛みつき", 10}}},
		{"体当たり20%/噛みつき10%", []SkillUse{{"体当たり", 20}, {"噛みつき", 10}}},
		{"体当たり（２０％）、噛みつき:5", []SkillUse{{"体当たり", 20}, {"噛みつき", 5}}},
		{"体当たり　0%\n噛みつき 100%", []SkillUse{{"体当たり", 0}, {"噛みつき", 100}}},
		{"体当たり 20% 噛みつき 10%", []SkillUse{{"体当たり", 20}, {"噛みつき", 10}}},
		{"体当たり=20%、噛みつき 10", []SkillUse{{"体当たり", 20}, {"噛みつき", 10}}},
		// %の無い技は、後ろの技に書いた%と同じ。
		{"体当たり、噛みつき 50%", []SkillUse{{"体当たり", 50}, {"噛みつき", 50}}},
		{"体当たり 40%、噛みつき、体当たり 30%", []SkillUse{{"体当たり", 40}, {"噛みつき", 30}, {"体当たり", 30}}},
	} {
		files := sheets()
		files["e"] = strings.Replace(files["e"], enemySkillCell, c.cell, 1)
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
		{"数字でない", "e", "スライム,1,2,30,5", "スライム,1,2,30,5o", []string{"敵シート 2行目(スライム): 物攻 の「5o」は整数ではありません"}},
		{"小数", "e", "スライム,1,2,30", "スライム,1,2,30.5", []string{"HP の「30.5」は整数ではありません"}},
		{"空", "p", "白髪女,1,101,10,1", "白髪女,1,101,10,", []string{"味方シート 52行目(白髪女 Lv1): 物攻 が空です"}},
		{"HPが0", "b", "1,花子さん,1,2,30", "1,花子さん,1,2,0", []string{"ボスシート 2行目(ボス1): HP は1以上"}},
		{"知らない技", "e", enemySkillCell, "たいあたり 30%", []string{"技の「たいあたり」はありません"}},
		{"ボスの番号", "b", "1,花子さん", "boss_1,花子さん", []string{"ボスの列は 1 のような番号に"}},
		{"行が減った", "x", "50,500\n", "", []string{"経験値シート: Lv50 の行がありません"}},
		{"同じ行が2つ", "p", "白髪女,1,", "男2,1,", []string{"味方シート 102行目: 男2 Lv1 は52行目にもあります", "行が足りません: 白髪女 Lv1"}},
		{"知らないキャラ", "p", "白髪女,1,", "2,1,", []string{"キャラの「2」がわかりません", "行が足りません: 白髪女 Lv1"}},
		{"英語の見出し", "e", "名前,レベル", "Name,レベル", []string{"1行目に「名前」の列がありません"}},
		{"列が2つ", "e", "名前,レベル", "名前,レベル,レベル", []string{"「レベル」の列が2つあります"}},
		{"公開が止まった", "e", "名前", "<!DOCTYPE html>名前", []string{"ウェブに公開"}},
		{"複数まとめて", "e", "スライム,1,2,30", "スライム,a,b,30", []string{"レベル の「a」", "経験値 の「b」"}},
		{"技の確率が100%こえ", "e", "30%", "31%", []string{"敵シート 2行目(スライム): 技の確率を足すと101%"}},
		{"最後の技の確率が無い", "e", enemySkillCell, "体当たり 30%、噛みつき", []string{"敵シート 2行目(スライム): 技の「噛みつき」の確率がありません"}},
		{"1回だけ書いて100%こえ", "e", enemySkillCell, "体当たり、噛みつき 70%", []string{"技の確率を足すと140%"}},
		{"技の確率が101%", "e", "30%", "101%", []string{"技の確率の「101%」は0〜100%に"}},
		{"確率だけ", "e", "体当たり 30%", "30%", []string{"技の列の「30%」の前に技名がありません"}},
		{"CT", "k", "115,,95,", "115,,120,", []string{"CTは0〜100に"}},
		{"技名がかぶる", "k", "噛みつき,味方全員", "体当たり,味方全員", []string{"「体当たり」は2行目にもあります", "技の「噛みつき」はありません"}},
		{"技のシートの見出しがちがう", "k", "効果1", "効果", []string{"敵の技シート: 1行目に「効果1」の列がありません"}},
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

// 「スマッシュ」は「スマッシュ=Ω」のこと。技名が数字や「=」入りでも、技の列を
// 読める。続きの技と1回だけの技には確率が無く、残りHPで分かれた技の確率は
// 別々に足す。
func TestLoadBossStyleSkills(t *testing.T) {
	files := sheets()
	files["k"] = tableCSV(enemyTableColumns,
		"技名=構え 対象=自分 CT=80 効果1=カウンター:スマッシュ どれだけ1=25 いつまで1=20",
		"技名=スマッシュ=Ω 対象=味方1人 物魔=物 倍率=150 CT=80 HP以上=80",
		"技名=5 対象=自分 CT=40 HP以上=6 HP未満=80",
		"技名=4 対象=自分 CT=40 出し方=5の次",
		"技名=割れた…！ 対象=自分 CT=0 HP未満=6 出し方=1回だけ",
		"技名=抵抗 対象=味方1人 物魔=物 倍率=10 CT=30 HP未満=6")
	files["e"] = strings.Replace(files["e"], enemySkillCell, "スマッシュ=Ω 100%、5 100%、4、割れた…！、抵抗=100%", 1)
	d, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if sk := d.EnemySkills[0]; sk.CounterSkill != "スマッシュ=Ω" || len(d.Unsupported) > 0 {
		t.Errorf("構え = %+v (unsupported %q)", sk, d.Unsupported)
	}
	want := []SkillUse{{"スマッシュ=Ω", 100}, {"5", 100}, {"4", 0}, {"割れた…！", 0}, {"抵抗", 100}}
	if !reflect.DeepEqual(d.Enemies[0].Skills, want) {
		t.Errorf("技の列 = %v, want %v", d.Enemies[0].Skills, want)
	}
	// 続きの技と元の技は、片方だけだと知らせる。
	for cell, want := range map[string]string{
		"スマッシュ=Ω 100%、5 100%、割れた…！": "技の列に「5」があるのに、その次に必ず使う「4」がありません",
		"スマッシュ=Ω 100%、4、割れた…！":      "技の列の「4」は「5」の次にだけ使う技なのに、「5」がありません",
	} {
		broken := maps.Clone(files)
		broken["e"] = strings.Replace(files["e"], "スマッシュ=Ω 100%、5 100%、4、割れた…！", cell, 1)
		if _, err := load(broken); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", cell, err, want)
		}
	}
	// 間の続きの技はとばして、後ろの技の%と同じにする。
	shared := maps.Clone(files)
	shared["e"] = strings.Replace(files["e"], "5 100%、4、割れた…！、抵抗=100%", "5、4 0%、割れた…！、抵抗=100%", 1)
	if d, err := load(shared); err != nil || !reflect.DeepEqual(d.Enemies[0].Skills, want) {
		t.Errorf("%%を1回だけ書いた技の列: %v", err)
	}
	files["e"] = strings.Replace(files["e"], "抵抗=100%", "抵抗 100%、構え 1%", 1)
	if _, err := load(files); err == nil || !strings.Contains(err.Error(), "足すと101%") {
		t.Errorf("同時に使える技の合計が100%%をこえたのに: %v", err)
	}
}
