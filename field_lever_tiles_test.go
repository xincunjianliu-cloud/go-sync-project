package main

import (
	"strings"
	"testing"
)

// water_bの机レイヤー(leveropen)は、対応するレバーを上げたときだけ出る。
func TestLeverOpenTilesFollowLever(t *testing.T) {
	tmap, err := loadTiledMap("assets/maps/water_b.tmj")
	if err != nil {
		t.Fatal(err)
	}
	var desk TiledLayer
	for _, layer := range tmap.Layers {
		if isLeverOpenLayer(layer) {
			desk = layer
		}
	}
	if desk.Data == nil {
		t.Fatal("leveropenレイヤーがありません")
	}

	s := &FieldScene{game: &Game{RaisedLevers: map[string]bool{}}, tileMap: tmap}
	cell := -1
	for i, id := range desk.Data {
		if id != 0 {
			cell = i
			break
		}
	}
	lever := tmap.leverCellLevers[cell]
	if s.leverTileShown(cell) {
		t.Errorf("レバー%sを上げる前から机が出ています", lever)
	}
	s.game.RaisedLevers[lever] = true
	if !s.leverTileShown(cell) {
		t.Errorf("レバー%sを上げても机が出ません", lever)
	}
}

// Tiledで非表示にしたレイヤーはゲームでも描かない。leveropenレイヤーだけは
// レバーで出し入れするので、非表示でも描く。
func TestHiddenLayersAreNotDrawn(t *testing.T) {
	no, yes := false, true
	if (TiledLayer{Visible: &no}).drawn() {
		t.Error("非表示のレイヤーが描かれます")
	}
	if !(TiledLayer{Visible: &yes}).drawn() || !(TiledLayer{}).drawn() {
		t.Error("表示のレイヤーが描かれません")
	}
	lever := TiledLayer{Visible: &no, Properties: []TiledProperty{{Name: "leveropen", Value: true}}}
	if !lever.drawn() {
		t.Error("非表示のleveropenレイヤーが描かれません")
	}
}

// グループレイヤー(Tiledのフォルダ)の中のレイヤーも、順番どおりに使われる。
// グループの非表示・不透明度は中のレイヤーに引き継がれる。
func TestFlattenLayerGroups(t *testing.T) {
	no := false
	half := 0.5
	layers := flattenLayerGroups([]TiledLayer{
		{Name: "床", Type: "tilelayer"},
		{Name: "グループ", Type: "group", Opacity: &half, Layers: []TiledLayer{
			{Name: "events", Type: "objectgroup", Properties: eventLayerProps},
			{Name: "中のグループ", Type: "group", Visible: &no, Layers: []TiledLayer{{Name: "影", Type: "tilelayer"}}},
		}},
		{Name: "屋根", Type: "tilelayer"},
	})
	var names []string
	for _, l := range layers {
		names = append(names, l.Name)
	}
	if got := strings.Join(names, ","); got != "床,events,影,屋根" {
		t.Fatalf("並び = %s", got)
	}
	if layers[2].drawn() {
		t.Error("非表示のグループの中のレイヤーが描かれます")
	}
	if a := layers[2].opacity(); a != 0.5 {
		t.Errorf("不透明度 = %v(グループの0.5を引き継ぐはず)", a)
	}
}

// eventLayerProps は、クラス「しかけレイヤー」を読み替えたあとの名札(テスト用)。
var eventLayerProps = []TiledProperty{{Name: "eventlayer", Type: "string", Value: "true"}}

// 「出ている間は通れない」レイヤーの絵は、レバーを上げている間だけ通れない。
// チェックが無ければ、これまでどおり上げると通れる。
func TestLeverBlockLayer(t *testing.T) {
	flag := func(names ...string) []TiledProperty {
		var ps []TiledProperty
		for _, n := range names {
			ps = append(ps, TiledProperty{Name: n, Type: "string", Value: "true"})
		}
		return ps
	}
	wall := func(id int, x float64, visualOnly bool) TiledObject {
		props := []TiledProperty{{Name: "レバーの名前", Type: "string", Value: "a"}}
		if visualOnly {
			props = append(props, TiledProperty{Name: "見た目だけ", Type: "bool", Value: true})
		}
		return TiledObject{ID: id, Class: "レバーの壁", X: x, Width: 32, Height: 64, Properties: props}
	}
	// 4列2行。列0: 現れる棚(上のマスは後ろを歩ける) 列1: 橋 列2: 見た目だけ 列3: 水の上に現れる棚
	tmap := TiledMap{Width: 4, Height: 2, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{
		{Type: "tilelayer", Data: []int{0, 0, 0, 1, 0, 0, 0, 1}, Properties: flag("blocking", "walkontop")},
		{Type: "tilelayer", Class: "レバーで出るレイヤー", Data: []int{0, 0, 0, 1, 1, 0, 1, 1},
			Properties: []TiledProperty{{Name: leverBlockMember, Type: "bool", Value: true}}},
		{Type: "tilelayer", Class: "レバーで出るレイヤー", Data: []int{1, 1, 1, 0, 0, 1, 0, 0}},
		{Type: "objectgroup", Class: eventsLayerClass, Objects: []TiledObject{
			wall(1, 0, false), wall(2, 32, false), wall(3, 64, true), wall(4, 96, false)}},
	}}
	applyTiledClasses(&tmap, "assets/maps/x.tmj")
	buildLeverTileIndex(&tmap)
	s := &FieldScene{game: &Game{RaisedLevers: map[string]bool{}}, tileMap: tmap}

	check := func(label string, allOpen bool, want [8]bool) {
		t.Helper()
		for i, w := range want {
			x, y := float64(i%4)*32, float64(i/4)*32
			if got := s.rectHitsTerrainWith(x+6, y+6, x+26, y+26, allOpen); got != w {
				t.Errorf("%s: マス%d 通れない=%v, want %v", label, i, got, w)
			}
		}
	}
	check("上げる前", false, [8]bool{false, true, true, true, false, true, true, true})
	s.game.RaisedLevers["a"] = true
	check("上げたあと", false, [8]bool{false, false, true, true, true, false, true, true})
	check("いつか行ける場所", true, [8]bool{false, false, true, true, false, false, true, true})
}
