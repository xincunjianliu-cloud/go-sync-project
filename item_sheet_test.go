package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"my-rpg/internal/statsheet"
)

// itemSheetCSV は今のゲームのアイテムを、アイテムのシートの形で書く。
func itemSheetCSV() []byte {
	n := func(v int) string {
		if v == 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	heal := func(amount, percent int) string {
		if percent > 0 {
			return strconv.Itoa(percent) + "%"
		}
		return n(amount)
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Write([]string{"名前", "対象", "HP回復", "MP回復", "ゲージ", "CT", "使える場所", "効果", "説明"})
	for _, it := range ItemDatabase {
		target := ""
		for _, t := range statsheet.ItemTargetNames {
			if sheetItemTargets[t.Target] == it.Target {
				target = t.Sheet
			}
		}
		place := ""
		for _, pl := range statsheet.ItemPlaceNames {
			if pl.Field == it.UsableInField && pl.Battle == it.UsableInBattle {
				place = pl.Sheet
			}
		}
		var eff []string
		if it.Revive {
			eff = append(eff, "戦闘不能から復活")
		}
		if it.CureDebuff {
			eff = append(eff, "弱体を治す")
		}
		if it.DoubleEXP {
			eff = append(eff, "この戦闘の経験値が2倍")
		}
		if it.GuaranteedEscape {
			eff = append(eff, "確実に逃げる")
		}
		if it.NextActionCTReduction > 0 {
			eff = append(eff, fmt.Sprintf("次の行動のCTが半分(%d回)", it.NextActionCTReduction))
		}
		w.Write([]string{it.Name, target, heal(it.HealHP, it.HealHPPercent), heal(it.HealMP, it.HealMPPercent),
			n(it.GaugePoint), strconv.Itoa(int(atbMax - it.ReturnPosition)), place, strings.Join(eff, "、"), it.Description})
	}
	w.Flush()
	return buf.Bytes()
}

// dropCell は敵・ボスの行のドロップ・ドロップ確率・ドロップ個数のマス。
type dropCell [3]string

// gameDropCells は今のゲームのドロップを、敵の名前か"boss_N"→マスにする。
// 1体のドロップはどれも同じ確率・個数(シートの1行で書けるもの)のはず。
func gameDropCells() map[string]dropCell {
	out := map[string]dropCell{}
	for _, table := range []map[string][]ItemDrop{enemyDrops, bossDrops} {
		for key, drops := range table {
			if len(drops) == 0 {
				continue
			}
			var names []string
			for _, d := range drops {
				def, _ := GetItemDef(d.ItemID)
				names = append(names, def.Name)
			}
			d := drops[0]
			count := ""
			switch {
			case d.MinCount == 0 && d.MaxCount == 0:
			case d.MinCount == d.MaxCount:
				count = strconv.Itoa(d.MinCount)
			default:
				count = fmt.Sprintf("%d〜%d", d.MinCount, d.MaxCount)
			}
			out[key] = dropCell{strings.Join(names, "、"), strconv.Itoa(d.Percent) + "%", count}
		}
	}
	return out
}

// sheetWithDrops は種の敵(ボス)のCSVのドロップの列を、dropsで書きかえる。
// dropsがnilならドロップの列を消す。
func sheetWithDrops(t *testing.T, file string, drops map[string]dropCell) []byte {
	t.Helper()
	data, err := os.ReadFile("tools/genstats/seed/" + file)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var keep []int
	for i, h := range rows[0] {
		if !strings.HasPrefix(h, "ドロップ") {
			keep = append(keep, i)
		}
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for n, r := range rows {
		var out []string
		for _, i := range keep {
			out = append(out, r[i])
		}
		if drops != nil {
			if n == 0 {
				out = append(out, "ドロップ", "ドロップ確率", "ドロップ個数")
			} else {
				key := r[0]
				if strings.HasPrefix(rows[0][0], "ボス") {
					key = "boss_" + r[0]
				}
				c := drops[key]
				out = append(out, c[:]...)
			}
		}
		w.Write(out)
	}
	w.Flush()
	return buf.Bytes()
}

// loadSeedSheetWithItems は種のCSVと、itemsをアイテムのシート、enemies・
// bossesを敵・ボスのシートとして読む。gameItemsはゲームに入っていることにする
// アイテム(シートの名前にIDを当てはめる元)。
func loadSeedSheetWithItems(t *testing.T, gameItems []statsheet.GameItem, items, enemies, bosses []byte) (*statsheet.Data, error) {
	t.Helper()
	seed := map[string]string{"p": "player_stats.csv", "x": "player_exp.csv"}
	cfg := statsheet.Config{PlayerStatsURL: "p", PlayerExpURL: "x", EnemiesURL: "e", BossesURL: "b", ItemsURL: "i"}
	game := gameSheetInfo()
	game.Items = gameItems
	return statsheet.Load(cfg, func(src string) ([]byte, error) {
		switch src {
		case "i":
			return items, nil
		case "e":
			return enemies, nil
		case "b":
			return bosses, nil
		}
		return os.ReadFile("tools/genstats/seed/" + seed[src])
	}, game)
}

// 今のアイテムとドロップをシートに書いて読み直すと、同じものになる。
// 取り込み(tools/genstats が書いた items_generated.go・drops_generated.go)と、
// お試しモードの読み方(sheetItems・sheetDrops)が食い違っていないことの
// 確認にもなる。
func TestItemSheetRoundTrip(t *testing.T) {
	drops := gameDropCells()
	data, err := loadSeedSheetWithItems(t, builtinItems, itemSheetCSV(), sheetWithDrops(t, "enemies.csv", drops), sheetWithDrops(t, "bosses.csv", drops))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Unsupported) > 0 {
		t.Fatal(data.Unsupported)
	}
	if got := sheetItems(data.Items); !reflect.DeepEqual(got, ItemDatabase) {
		for i := range got {
			if i < len(ItemDatabase) && got[i] != ItemDatabase[i] {
				t.Errorf("シート %+v\nゲーム %+v", got[i], ItemDatabase[i])
			}
		}
		t.Error("シートから読んだアイテムがゲームと違う")
	}
	enemy, boss := sheetDrops(data.Drops)
	if !reflect.DeepEqual(enemy, enemyDrops) || !reflect.DeepEqual(boss, bossDrops) {
		t.Errorf("ドロップがゲームと違う\nシート %v %v\nゲーム %v %v", enemy, boss, enemyDrops, bossDrops)
	}
}

// seedItems は、種のCSVのアイテムのうちゲームに入っていることにするもの
// (残りは新しいアイテムになる)。本物のシートで名前を変えてもテストは変わらない。
var seedItems = []statsheet.GameItem{{ID: "potion", Name: "絆創膏"}, {ID: "ether", Name: "エナドリ"}, {ID: "elixir", Name: "絆創膏ドリンク"}}

func seedCSV(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("tools/genstats/seed/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

// 種のCSV(tools/genstats/seed)のアイテムと、敵・ボスのドロップもそのまま読める。
func TestItemSeedLoads(t *testing.T) {
	data, err := loadSeedSheetWithItems(t, seedItems, seedCSV(t, "items.csv"), seedCSV(t, "enemies.csv"), seedCSV(t, "bosses.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Unsupported) > 0 || data.Drops == nil {
		t.Fatalf("unsupported %v, drops %v", data.Unsupported, data.Drops)
	}
}

// ドロップの列が無い敵・ボスのシート(前の形)は、ゲームのドロップのまま。
func TestSheetWithoutDropColumns(t *testing.T) {
	data, err := loadSeedSheetWithItems(t, builtinItems, itemSheetCSV(), sheetWithDrops(t, "enemies.csv", nil), sheetWithDrops(t, "bosses.csv", nil))
	if err != nil {
		t.Fatal(err)
	}
	if data.Drops != nil {
		t.Errorf("ドロップの列が無いのに %v", data.Drops)
	}
}

func TestItemSheetProblems(t *testing.T) {
	keepStatTables(t)
	items := string(seedCSV(t, "items.csv"))
	// ゲームのドロップは取り込みで変わるので、テスト用に決めたものを使う。
	drops := map[string]dropCell{"スライム1": {"絆創膏", "100%", ""}, "boss_1": {"絆創膏", "100%", ""}}
	enemies, bosses := string(sheetWithDrops(t, "enemies.csv", drops)), string(sheetWithDrops(t, "bosses.csv", drops))
	for _, tt := range []struct {
		name                   string
		items, enemies, bosses string
		want                   string
	}{
		{"同じ名前", strings.Replace(items, "\nすごい絆創膏,", "\n絆創膏,", 1), "", "", "2行目にもあります"},
		{"名前が空", strings.Replace(items, "\n絆創膏,", "\n,", 1), "", "", "名前が空です"},
		{"対象", strings.Replace(items, ",味方1人,", ",だれか,", 1), "", "", "対象の「だれか」"},
		{"対象を選ばない回復", strings.Replace(items, ",味方1人,", ",選ばない,", 1), "", "", "「選ばない」にできません"},
		{"HP回復", strings.Replace(items, ",50,", ",たくさん,", 1), "", "", "HP回復の「たくさん」"},
		{"使える場所", strings.Replace(items, ",どこでも,", ",家,", 1), "", "", "使える場所の「家」"},
		{"名前が長い", strings.Replace(items, "\n絆創膏ドリンク,", "\nとてもすごい絆創膏ドリンク,", 1), "", "", "13文字です"},
		{"名前に区切り文字", strings.Replace(items, "\n絆創膏ドリンク,", "\n絆創膏、ドリンク,", 1), "", "", "使えません"},
		{"ドロップのアイテム", "", strings.Replace(enemies, ",絆創膏,100%,", ",やくそう,100%,", 1), "", "ドロップの「やくそう」"},
		{"ドロップ個数", "", "", strings.Replace(bosses, ",100%,\n", ",100%,たくさん\n", 1), "ドロップ個数の「たくさん」"},
		{"ドロップ確率", "", strings.Replace(enemies, ",絆創膏,100%,", ",絆創膏,,", 1), "", "ドロップ確率の「」"},
		{"ボスにだけドロップの列が無い", "", "", string(sheetWithDrops(t, "bosses.csv", nil)), "片方にだけ"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pick := func(s, def string) []byte {
				if s == "" {
					return []byte(def)
				}
				return []byte(s)
			}
			_, err := loadSeedSheetWithItems(t, seedItems, pick(tt.items, items), pick(tt.enemies, enemies), pick(tt.bosses, bosses))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want 「%s」", err, tt.want)
			}
		})
	}
}

// アイテムのシートにはIDが無いので、名前でIDを当てはめる。
func TestItemIDsFromNames(t *testing.T) {
	game := []statsheet.GameItem{{ID: "potion", Name: "絆創膏"}, {ID: "ether", Name: "エナドリ"}, {ID: "item_4", Name: "おにぎり"}}
	for _, tt := range []struct {
		name  string
		names string // シートの名前(上から順に)
		want  string // 当てはめたID、またはまちがいの文の一部
		bad   bool
	}{
		{"そのまま", "絆創膏 エナドリ おにぎり", "potion ether item_4", false},
		{"並べかえ", "おにぎり 絆創膏 エナドリ", "item_4 potion ether", false},
		{"1つの名前を変えた", "絆創膏 栄養ドリンク おにぎり", "potion ether item_4", false},
		{"名前を変えて並べかえた", "おにぎり 栄養ドリンク 絆創膏", "item_4 ether potion", false},
		{"新しいアイテム2つ(使われている番号はとばす)", "絆創膏 パン エナドリ おにぎり ケーキ", "potion item_5 ether item_4 item_6", false},
		{"2つの名前を変えた", "ばんそうこう 栄養ドリンク おにぎり", "「絆創膏」「エナドリ」が無くなって、「ばんそうこう」「栄養ドリンク」が増えています", true},
		{"名前を変えて新しいアイテムも足した", "ばんそうこう エナドリ おにぎり パン", "1つ変えるごとに", true},
		{"行を消した", "絆創膏 おにぎり", "「エナドリ」の行がありません", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			csv := "名前,対象,HP回復,MP回復,ゲージ,CT,使える場所,効果,説明\n"
			for _, n := range strings.Fields(tt.names) {
				csv += n + ",味方1人,50,,1,50,どこでも,,説明\n"
			}
			data, err := loadSeedSheetWithItems(t, game, []byte(csv), sheetWithDrops(t, "enemies.csv", nil), sheetWithDrops(t, "bosses.csv", nil))
			if tt.bad {
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Errorf("err = %v, want 「%s」", err, tt.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, it := range data.Items {
				ids = append(ids, it.ID)
			}
			if got := strings.Join(ids, " "); got != tt.want {
				t.Errorf("ID = %s, want %s", got, tt.want)
			}
		})
	}
}

// 前の形のシート(IDの列がある)も、IDの列は読まずに同じように読める。
func TestItemSheetIgnoresIDColumn(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(string(itemSheetCSV())), "\n")
	for i := range lines {
		lines[i] = "x," + lines[i]
	}
	lines[0] = "ID," + strings.TrimPrefix(lines[0], "x,")
	data, err := loadSeedSheetWithItems(t, builtinItems, []byte(strings.Join(lines, "\n")), sheetWithDrops(t, "enemies.csv", nil), sheetWithDrops(t, "bosses.csv", nil))
	if err != nil {
		t.Fatal(err)
	}
	if got := sheetItems(data.Items); !reflect.DeepEqual(got, ItemDatabase) {
		t.Errorf("IDの列があると違うものになる: %+v", got)
	}
}

// 新しいアイテムを足して、お試しモードで持たせたり落とさせたりできる。1つのマスに
// 2つ書いたアイテム(プルダウンの複数選択)は、どちらも同じ確率・個数で落とす。
func TestApplyStatSheetNewItem(t *testing.T) {
	keepStatTables(t)
	items := string(seedCSV(t, "items.csv")) + "メガばんそう,味方全員,30%,,2,60,戦闘だけ,弱体を治す,全員のHPを30%回復\n"
	drops := map[string]dropCell{"スライム1": {"メガばんそう, エナドリ", "50%", "1〜3"}, "boss_2": {"絆創膏", "100%", "2"}}
	data, err := loadSeedSheetWithItems(t, seedItems, []byte(items), sheetWithDrops(t, "enemies.csv", drops), sheetWithDrops(t, "bosses.csv", drops))
	if err != nil {
		t.Fatal(err)
	}
	applyStatSheet(data)
	def := ItemDatabase[len(ItemDatabase)-1]
	want := ItemDef{ID: def.ID, Name: "メガばんそう", Description: "全員のHPを30%回復", Target: TargetAll,
		HealHPPercent: 30, CureDebuff: true, GaugePoint: 2, ReturnPosition: 40, UsableInBattle: true}
	if !strings.HasPrefix(def.ID, "item_") || def != want {
		t.Errorf("新しいアイテム = %+v, want %+v", def, want)
	}
	if got := EnemyDatabase[0].Drops; !reflect.DeepEqual(got, []ItemDrop{{ItemID: def.ID, Percent: 50, MinCount: 1, MaxCount: 3}, {ItemID: "ether", Percent: 50, MinCount: 1, MaxCount: 3}}) {
		t.Errorf("スライム1のドロップ = %+v", got)
	}
	if got := EnemyDatabase[1].Drops; got != nil {
		t.Errorf("ドロップが空の敵が %+v を落とす", got)
	}
	if got := BossDatabase["boss_2"].Drops; !reflect.DeepEqual(got, []ItemDrop{{ItemID: "potion", Percent: 100, MinCount: 2, MaxCount: 2}}) {
		t.Errorf("ボス2のドロップ = %+v", got)
	}
}
