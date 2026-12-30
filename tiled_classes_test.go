package main

import (
	"encoding/json"
	"testing"
)

// Tiledでクラスを選んで作ったしかけが、ゲームの名札に読み替えられること。
// (Tiledは既定値のままの欄を書かないので、書かれていない欄は既定値になる)
func TestTiledClassesBecomeGameTags(t *testing.T) {
	const tmj = `{
	  "class": "マップ設定",
	  "properties": [
	    {"name": "地名", "type": "string", "value": "森"},
	    {"name": "曲", "type": "string", "propertytype": "曲", "value": "フィールド2"},
	    {"name": "入ると全回復", "type": "bool", "value": true}
	  ],
	  "layers": [
	    {"name": "机", "type": "tilelayer", "class": "レバーで出るレイヤー", "data": []},
	    {"name": "events", "type": "objectgroup", "class": "しかけレイヤー", "objects": [
	      {"id": 1, "type": "宝箱", "properties": [{"name": "中身", "type": "string", "propertytype": "アイテム", "value": "すごい絆創膏"}]},
	      {"id": 2, "type": "ドア", "properties": [
	        {"name": "行き先マップ", "type": "file", "value": "water_b.tmj"},
	        {"name": "着地点", "type": "string", "value": "梯子3"}]},
	      {"id": 3, "type": "レバーの壁", "properties": [
	        {"name": "レバーの名前", "type": "string", "value": "lever_a"},
	        {"name": "レバーを上げると", "type": "string", "propertytype": "レバーの壁の動き", "value": "ずっと通れない"}]},
	      {"id": 4, "type": "レバーの壁", "properties": [{"name": "レバーの名前", "type": "string", "value": "lever_b"}]},
	      {"id": 5, "type": "敵が出る場所", "properties": [{"name": "出る敵", "type": "string", "propertytype": "敵", "value": "スライム1,オーク1"}]},
	      {"id": 6, "type": "会話", "properties": [{"name": "セリフ", "type": "string", "value": "こんにちは"}]},
	      {"id": 7, "type": "会話"},
	      {"id": 8, "type": "着地点", "name": "入口", "properties": [{"name": "向き", "type": "string", "propertytype": "向き", "value": "上"}]},
	      {"id": 9, "type": "ボス", "properties": [
	        {"name": "ボス番号", "type": "string", "propertytype": "ボス", "value": "2"},
	        {"name": "目的地の名前", "type": "string", "value": "ボス2を倒す"},
	        {"name": "目的地の順番", "type": "int", "value": 3}]},
	      {"id": 10, "type": "", "properties": [{"name": "type", "type": "string", "value": "event"}, {"name": "text", "type": "string", "value": "名札を直接書いた"}]},
	      {"id": 11, "type": "敵が出る場所", "properties": [
	        {"name": "出る敵", "type": "string", "propertytype": "敵", "value": "スライム1"},
	        {"name": "出やすさ", "type": "string", "propertytype": "出やすさ", "value": "とても多い"}]}
	    ]}
	  ]
	}`
	var tmap TiledMap
	if err := json.Unmarshal([]byte(tmj), &tmap); err != nil {
		t.Fatal(err)
	}
	applyTiledClasses(&tmap, "assets/maps/forest.tmj")

	if name, _ := tmap.mapDisplayName(); name != "森" {
		t.Errorf("地名 = %q", name)
	}
	if key, _ := tmap.mapBGMKey(); key != "field2" {
		t.Errorf("曲 = %q", key)
	}
	if key, ok := tmap.mapBattleBgKey(); ok {
		t.Errorf("選んでいない戦闘背景が %q になっています", key)
	}
	if !tmap.mapAutoHeal() {
		t.Error("入ると全回復 が効いていません")
	}
	if !isLeverOpenLayer(tmap.Layers[0]) {
		t.Error("レバーで出るレイヤー が leveropen になっていません")
	}

	objs := tmap.Layers[1].Objects
	p := func(i int) map[string]string { return objProps(objs[i]) }
	if got := p(0); !isItemChestObj(got) || got["text"] != "event_chest_hi_potion" {
		t.Errorf("宝箱 → %v", got)
	}
	if got := p(1); got["targetmap"] != "assets/maps/water_b.tmj" || got["targetpoint"] != "梯子3" || got["requireboss"] != "" {
		t.Errorf("ドア → %v", got)
	}
	if got := p(2); !isLeverControlledWallObj(got) || got["levermode"] != leverModeNever || got["lever"] != "lever_a" {
		t.Errorf("ずっと通れないレバーの壁 → %v", got)
	}
	if got := p(3); !isLeverControlledWallObj(got) || got["levermode"] != leverModeOpens {
		t.Errorf("レバーの壁 → %v", got)
	}
	if got := p(4); got["type"] != "enemy" || got["text"] != "スライム1,オーク1" || got["maxcount"] != "1" || got["rate"] != "100" {
		t.Errorf("敵が出る場所 → %v", got)
	}
	if got := p(5); got["type"] != "event" || got["text"] != "こんにちは" {
		t.Errorf("会話 → %v", got)
	}
	if got := p(6); got["type"] != "event" || got["text"] != "" || got["objectiveid"] != "" {
		t.Errorf("空の会話 → %v(「調べるとなにかあるかもしれない」になるはず)", got)
	}
	if dir, ok := objPropInt(objs[7], "dir"); !ok || dir != 3 {
		t.Errorf("着地点の向き = %d, %v", dir, ok)
	}
	if id, ok := objPropInt(objs[8], "bossid"); !ok || id != 2 {
		t.Errorf("ボス番号 = %d, %v", id, ok)
	}
	if got := p(8); got["objectiveid"] != "ボス2を倒す" || got["objectiveorder"] != "3" {
		t.Errorf("ボスの目的地 → %v", got)
	}
	if got := p(9); len(got) != 0 {
		t.Errorf("Tiledに直接書いた名札を読んでいます → %v", got)
	}
	if rate, ok := objPropInt(objs[10], "rate"); !ok || rate != 400 {
		t.Errorf("出やすさ「とても多い」 → rate = %d, %v", rate, ok)
	}
}

// ゲームの名札をTiledに直接書いても読まない。書いてあれば、まちがいとして出す。
func TestTagsWrittenInTiledAreNotRead(t *testing.T) {
	tag := func(name string) []TiledProperty { return []TiledProperty{{Name: name, Value: true}} }
	tmap := TiledMap{Class: "マップ設定", Properties: tag("autoheal"), Layers: []TiledLayer{
		{Type: "tilelayer", Properties: tag("blocking")},
		{Type: "objectgroup", Class: eventsLayerClass, Objects: []TiledObject{{Class: "ドア", Properties: tag("requireboss")}}},
	}}
	applyTiledClasses(&tmap, "assets/maps/x.tmj")
	if tmap.mapAutoHeal() || isBlockingLayer(tmap.Layers[0]) || objProps(tmap.Layers[1].Objects[0])["requireboss"] != "" {
		t.Errorf("直接書いた名札が効いています: %+v", tmap)
	}
}
