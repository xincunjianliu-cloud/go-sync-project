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

// 通れるかどうかは「レバーの壁」の「レバーを上げると」だけで決まること。
// 通れる所では、下が壁や四角でも通れる。重なったら通れるほうが勝つ
// (現れた水の上の橋)。「ずっと通れない」だけは何にも負けない。
func TestLeverWallModes(t *testing.T) {
	wall := func(id int, col float64, mode string) TiledObject {
		props := []TiledProperty{{Name: "レバーの名前", Type: "string", Value: "a"}}
		if mode != "" {
			props = append(props, TiledProperty{Name: "レバーを上げると", Type: "string", Value: mode})
		}
		return TiledObject{ID: id, Class: "レバーの壁", X: col * 32, Width: 32, Height: 32, Properties: props}
	}
	cases := []struct {
		name                   string
		modes                  []string
		ground                 int  // 1=下が壁のタイル 2=下が見えない壁の四角
		before, after, allOpen bool // 通れないか
	}{
		{"橋(既定)", []string{""}, 0, true, false, false},
		{"壁の上の橋", []string{"通れない → 通れる"}, 1, true, false, false},
		{"四角の上の橋", []string{""}, 2, true, false, false},
		{"現れる壁", []string{"通れる → 通れない"}, 0, false, true, false},
		{"壁の上の現れる壁", []string{"通れる → 通れない"}, 1, false, true, false},
		{"四角の上の現れる壁", []string{"通れる → 通れない"}, 2, false, true, false},
		{"ずっと通れない", []string{"ずっと通れない"}, 0, true, true, true},
		{"ずっと通れる", []string{"ずっと通れる"}, 0, false, false, false},
		{"壁の上のずっと通れる", []string{"ずっと通れる"}, 1, false, false, false},
		{"現れる水と橋", []string{"通れる → 通れない", ""}, 1, true, false, false},
		{"ずっと通れないと橋", []string{"ずっと通れない", ""}, 0, true, true, true},
	}
	n := len(cases)
	ground, art := make([]int, n), make([]int, n)
	var walls []TiledObject
	s := &FieldScene{game: &Game{RaisedLevers: map[string]bool{}}}
	for i, c := range cases {
		art[i] = 1
		for _, m := range c.modes {
			walls = append(walls, wall(len(walls)+1, float64(i), m))
		}
		switch c.ground {
		case 1:
			ground[i] = 1
		case 2:
			s.collisions = append(s.collisions, CollisionRect{X: float64(i) * 32, Width: 32, Height: 32, FromLayer: true})
		}
	}
	tmap := TiledMap{Width: n, Height: 1, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{
		{Type: "tilelayer", Class: blockingLayerClass, Data: ground},
		{Type: "tilelayer", Class: "レバーで出るレイヤー", Data: art},
		{Type: "objectgroup", Class: eventsLayerClass, Objects: walls},
	}}
	applyTiledClasses(&tmap, "assets/maps/x.tmj")
	buildLeverTileIndex(&tmap)
	s.tileMap = tmap

	for i, c := range cases {
		x := float64(i) * 32
		hits := func(raised, allOpen bool) bool {
			s.game.RaisedLevers["a"] = raised
			return s.rectHitsTerrainWith(x+6, 6, x+26, 26, allOpen)
		}
		if got := hits(false, false); got != c.before {
			t.Errorf("%s: 上げる前 通れない=%v, want %v", c.name, got, c.before)
		}
		if got := hits(true, false); got != c.after {
			t.Errorf("%s: 上げたあと 通れない=%v, want %v", c.name, got, c.after)
		}
		if got := hits(false, true); got != c.allOpen {
			t.Errorf("%s: いつか行ける場所 通れない=%v, want %v", c.name, got, c.allOpen)
		}
	}
}
