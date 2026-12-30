//go:build !js

package main

import "testing"

// 調べられる範囲の重なりチェックが、重なる置き方だけを見つけること。
func TestExamineOverlapPlacements(t *testing.T) {
	cfg := gamePlayerConfig(t)
	at := func(class string, id, col, row int, props ...TiledProperty) TiledObject {
		return TiledObject{ID: id, Class: class, X: float64(col * 32), Y: float64(row * 32), Width: 32, Height: 32, Properties: props}
	}
	chest := func(id, col, row int) TiledObject { return at("宝箱", id, col, row) }
	lever := func(id, col int, name string) TiledObject {
		return at("レバー", id, col, 0, TiledProperty{Name: "レバーの名前", Value: name})
	}
	talk := func(id, col, row int) TiledObject {
		return at("会話", id, col, row, TiledProperty{Name: "セリフ", Value: "こんにちは"})
	}

	cases := []struct {
		name string
		objs []TiledObject
		want bool
	}{
		{"宝箱の間が1マス(縦)", []TiledObject{chest(1, 4, 3), chest(2, 4, 5)}, true},
		{"宝箱の間が2マス(縦)", []TiledObject{chest(1, 4, 3), chest(2, 4, 6)}, false},
		{"宝箱の間が1マス(横)", []TiledObject{chest(1, 4, 3), chest(2, 6, 3)}, true},
		{"宝箱の間が2マス(横)", []TiledObject{chest(1, 4, 3), chest(2, 7, 3)}, false},
		{"レバーの下の床が宝箱の斜め隣", []TiledObject{lever(1, 4, "a"), chest(2, 5, 2)}, true},
		{"レバーと宝箱が離れている", []TiledObject{lever(1, 4, "a"), chest(2, 6, 3)}, false},
		{"会話が宝箱の斜め隣", []TiledObject{talk(1, 4, 4), chest(2, 5, 5)}, true},
		{"会話と宝箱が離れている", []TiledObject{talk(1, 4, 4), chest(2, 6, 6)}, false},
		{"会話の2つ右が宝箱", []TiledObject{talk(1, 4, 4), chest(2, 6, 4)}, false},
		{"会話の2つ左が宝箱", []TiledObject{talk(1, 4, 4), chest(2, 2, 4)}, false},
		{"レバーが隣どうし", []TiledObject{lever(1, 3, "a"), lever(2, 4, "b")}, true},
		{"レバーの間が1マス", []TiledObject{lever(1, 3, "a"), lever(2, 5, "b")}, true},
		{"レバーの間が2マス", []TiledObject{lever(1, 3, "a"), lever(2, 6, "b")}, false},
		{"レバーの斜め下が宝箱の斜め隣", []TiledObject{lever(1, 4, "a"), chest(2, 6, 2)}, true},
		{"レバーの斜め下と宝箱の隣が並ぶ", []TiledObject{lever(1, 4, "a"), chest(2, 7, 2)}, false},
	}
	for _, c := range cases {
		// 10×10。いちばん上の行だけ壁(レバーはそこに付ける)。
		ground := make([]int, 100)
		for x := range 10 {
			ground[x] = 1
		}
		tmap := TiledMap{Width: 10, Height: 10, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{
			{Type: "tilelayer", Class: blockingLayerClass, Data: ground},
			{Type: "objectgroup", Class: eventsLayerClass, Objects: c.objs},
		}}
		applyTiledClasses(&tmap, "assets/maps/x.tmj")
		buildLeverTileIndex(&tmap)
		got := len(examineOverlaps("assets/maps/x.tmj", tmap, cfg)) > 0
		if got != c.want {
			t.Errorf("%s: 重なり %v(%vのはず)", c.name, got, c.want)
		}
	}
}
