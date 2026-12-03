package statsheet

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func known(id string) bool { return id == "tackle" || id == "bite" }

// sheets は正しい4枚のシート。テストごとに1か所だけ書き換えて使う。
func sheets() map[string]string {
	var players, exp strings.Builder
	players.WriteString(strings.Join(playerColumns, ",") + ",名前\n")
	exp.WriteString(strings.Join(expColumns, ",") + "\n")
	for lv := 1; lv <= PlayerLevels; lv++ {
		for slot := 1; slot <= PartySize; slot++ {
			fmt.Fprintf(&players, "%d,%d,100,10,1,2,3,4,5,6,だれか\n", lv, slot)
		}
		fmt.Fprintf(&exp, "%d,%d\n", lv, lv*10)
	}
	return map[string]string{
		"p": players.String(),
		"x": exp.String(),
		"e": strings.Join(enemyColumns, ",") + ",Skills,メモ\nスライム,1,2,30,4,5,6,7,8,9,10,none,-20,0,0,0,\"tackle、bite\",x\n,,,,,,,,,,,,,,,,,\n",
		"b": strings.Join(bossColumns, ",") + "\nboss_1,1,2,30,4,5,6,7,8,9,10,Fire,0,1,2,3\n",
	}
}

func load(files map[string]string) (*Data, error) {
	cfg := Config{PlayerStatsURL: "p", PlayerExpURL: "x", EnemiesURL: "e", BossesURL: "b"}
	return Load(cfg, func(src string) ([]byte, error) { return []byte(files[src]), nil }, known)
}

func TestLoad(t *testing.T) {
	d, err := load(sheets())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.Players[49][3], (Player{100, 10, 1, 2, 3, 4, 5, 6}); got != want {
		t.Errorf("player = %+v, want %+v", got, want)
	}
	if d.ExpToNext[49] != 500 {
		t.Errorf("exp = %d, want 500", d.ExpToNext[49])
	}
	// 空の行は飛ばす。
	if len(d.Enemies) != 1 || strings.Join(d.Enemies[0].Skills, "|") != "tackle|bite" || d.Enemies[0].Resist[0] != -20 {
		t.Errorf("enemies = %+v", d.Enemies)
	}
	if b := d.Bosses[0]; b.Name != "boss_1" || b.Element != "fire" || b.Resist != [4]int{0, 1, 2, 3} || b.Skills != nil {
		t.Errorf("boss = %+v", b)
	}
}

func TestLoadProblems(t *testing.T) {
	cases := []struct {
		name, sheet, old, new string
		want                  []string
	}{
		{"数字でない", "e", "スライム,1,2,30,4,5", "スライム,1,2,30,4,5o", []string{"敵シート 2行目(スライム): PhysAtk の「5o」は整数ではありません"}},
		{"小数", "e", "スライム,1,2,30", "スライム,1,2,30.5", []string{"HP の「30.5」は整数ではありません"}},
		{"空", "p", "1,2,100,10,1", "1,2,100,10,", []string{"味方シート 3行目(Lv1の2人目): PhysAtk が空です"}},
		{"HPが0", "b", "boss_1,1,2,30", "boss_1,1,2,0", []string{"ボスシート 2行目(boss_1): HP は1以上"}},
		{"知らない技", "e", "tackle、bite", "tackel", []string{"「tackel」という技はありません"}},
		{"知らない属性", "b", ",Fire,", ",fier,", []string{"Element の「fier」は使えません"}},
		{"ボスの名前", "b", "boss_1", "ボス1", []string{"Key は boss_1 のように"}},
		{"行が減った", "x", "50,500\n", "", []string{"経験値シート: 50行のはずが49行"}},
		{"並べ替え", "p", "1,2,100", "1,3,100", []string{"味方シート 3行目: Level 1・Slot 2 のはず"}},
		{"列がずれた", "e", "Name,Lv", "Name,メモ,Lv", []string{"2列目が「Lv」ではなく「メモ」"}},
		{"公開が止まった", "e", "Name", "<!DOCTYPE html>Name", []string{"ウェブに公開"}},
		{"複数まとめて", "e", "スライム,1,2,30", "スライム,a,b,30", []string{"Lv の「a」", "Exp の「b」"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := sheets()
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
			if len(problems) > 1 && len(c.want) == 1 && c.name != "列がずれた" {
				t.Errorf("余計なまちがいも出ている:\n%v", err)
			}
		})
	}
}

func TestLoadFetchError(t *testing.T) {
	_, err := Load(Config{}, func(string) ([]byte, error) { return nil, errors.New("offline") }, known)
	var problems Problems
	if err == nil || errors.As(err, &problems) || !strings.Contains(err.Error(), "offline") {
		t.Errorf("err = %v, want a plain fetch error", err)
	}
}
