package statsheet

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

var testSkills = map[string]string{"体当たり": "tackle", "噛みつき": "bite"}

func skillID(name string) (string, bool) {
	id, ok := testSkills[name]
	return id, ok
}

const enemyHeader = "名前,レベル,経験値,HP,MP,物攻,魔攻,物防,魔防,素早さ,SP,属性,火耐性,雷耐性,氷耐性,風耐性,技"

// sheets は正しい4枚のシート。テストごとに1か所だけ書き換えて使う。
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
	}
}

func load(files map[string]string) (*Data, error) {
	cfg := Config{PlayerStatsURL: "p", PlayerExpURL: "x", EnemiesURL: "e", BossesURL: "b"}
	return Load(cfg, func(src string) ([]byte, error) { return []byte(files[src]), nil }, skillID)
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
	if len(d.Enemies) != 1 || strings.Join(d.Enemies[0].Skills, "|") != "tackle|bite" || d.Enemies[0].Resist[0] != -20 || d.Enemies[0].Element != "none" {
		t.Errorf("enemies = %+v", d.Enemies)
	}
	if b := d.Bosses[0]; b.Name != "boss_1" || b.Lv != 1 || b.Element != "fire" || b.Resist != [4]int{0, 1, 2, 3} || b.Skills != nil {
		t.Errorf("boss = %+v", b)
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
	_, err := Load(Config{}, func(string) ([]byte, error) { return nil, errors.New("offline") }, skillID)
	var problems Problems
	if err == nil || errors.As(err, &problems) || !strings.Contains(err.Error(), "offline") {
		t.Errorf("err = %v, want a plain fetch error", err)
	}
}
