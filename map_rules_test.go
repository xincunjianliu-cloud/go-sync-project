//go:build !js

package main

import (
	"reflect"
	"slices"
	"testing"
)

// マップの書き間違いのチェック。中身は map_check.go にあり、Tiled の F5
// (試し遊び)でも同じチェックが動く。ここでは go test から呼ぶ。

func runMapCheck(t *testing.T, fn func(*mapChecker)) {
	t.Helper()
	c := &mapChecker{}
	fn(c)
	for _, issue := range c.issues {
		t.Errorf("%s: %s", issue.Path, issue.Msg)
	}
}

func TestMapSettings(t *testing.T)     { runMapCheck(t, checkMapSettings) }
func TestMapObjects(t *testing.T)      { runMapCheck(t, checkMapObjects) }
func TestMapTilesets(t *testing.T)     { runMapCheck(t, checkMapTilesets) }
func TestTilesetFiles(t *testing.T)    { runMapCheck(t, checkTilesetFiles) }
func TestMapWarps(t *testing.T)        { runMapCheck(t, checkMapWarps) }
func TestMapLeverObjects(t *testing.T) { runMapCheck(t, checkMapLeverObjects) }

// 宝箱・レバー・鍵の壁・会話・ドアなどの、調べられる範囲が重なっていないこと。
func TestExamineRangesDoNotOverlap(t *testing.T) { runMapCheck(t, checkExamineOverlap) }

// レバーの壁が開いたときの見た目が「レバーで出るレイヤー」に描いてあること。
func TestLeverWallsHaveOpenTiles(t *testing.T) { runMapCheck(t, checkLeverWallsHaveOpenTiles) }

// マップの大きさと位置が、多角形の角も含めて全部2倍になること。タイルの数は変わらない。
func TestScaleMapToScreen(t *testing.T) {
	tmap := TiledMap{Width: 9, Height: 7, TileWidth: 16, TileHeight: 16, Layers: []TiledLayer{
		{Objects: []TiledObject{{ID: 1, X: 16, Y: 32, Width: 48, Height: 8}}},
		{Objects: []TiledObject{{ID: 2, X: 5, Y: 6, Polygon: []TiledPoint{{X: 0, Y: 0}, {X: 10, Y: -3}, {X: 4.5, Y: 7}}}}},
	}}
	want := TiledMap{Width: 9, Height: 7, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{
		{Objects: []TiledObject{{ID: 1, X: 32, Y: 64, Width: 96, Height: 16}}},
		{Objects: []TiledObject{{ID: 2, X: 10, Y: 12, Polygon: []TiledPoint{{X: 0, Y: 0}, {X: 20, Y: -6}, {X: 9, Y: 14}}}}},
	}}
	scaleMapToScreen(&tmap)
	if !reflect.DeepEqual(tmap, want) {
		t.Errorf("2倍にしたマップ = %+v\nwant %+v", tmap, want)
	}
}

// 読み込んだマップの1マスが、道順などで使う画面の1マスと同じ大きさであること。
func TestLoadedMapsUseScreenTileSize(t *testing.T) {
	for _, p := range mapFilePaths() {
		tmap, err := loadTiledMap(p)
		if err != nil {
			t.Fatal(err)
		}
		if tmap.TileWidth != screenTileSize || tmap.TileHeight != screenTileSize {
			t.Errorf("%s: 1マス %d×%d、want %d", p, tmap.TileWidth, tmap.TileHeight, screenTileSize)
		}
	}
}

// 「歩く道順」のマス数が、画面の大きさ(1マス32)の距離になること。
func TestParseRoute(t *testing.T) {
	got, err := parseRoute("上4、右２マス, 下0.5")
	if err != "" {
		t.Fatal(err)
	}
	want := []MoveStep{{Dir: 3, Dist: 128}, {Dir: 2, Dist: 64}, {Dir: 0, Dist: 16}}
	if !slices.Equal(got, want) {
		t.Errorf("道順 = %v, want %v", got, want)
	}
	if steps, err := parseRoute(""); err != "" || steps != nil {
		t.Error("空の道順を間違いと判定しました")
	}
	// up128 は、ピクセルで書く前の書き方。今は使えない。
	for _, bad := range []string{"up128", "上", "前4"} {
		if _, err := parseRoute(bad); err == "" {
			t.Errorf("間違った道順 %q を見逃しました", bad)
		}
	}
}

func ensureStoryDialoguesLoaded() {
	if len(storyDialogues) == 0 {
		loadStoryDialogues("assets/dialogues")
	}
}

func TestOnOneTile(t *testing.T) {
	tmap := TiledMap{TileWidth: 32, TileHeight: 32}
	for _, c := range []struct {
		o    TiledObject
		want bool
	}{
		{TiledObject{X: 64, Y: 96, Width: 32, Height: 32}, true},
		{TiledObject{X: 65, Y: 96, Width: 32, Height: 32}, false},
		{TiledObject{X: 64, Y: 96, Width: 40, Height: 32}, false},
		{TiledObject{X: 64, Y: 96, Width: 12, Height: 48}, false},
	} {
		if got := onOneTile(c.o, tmap); got != c.want {
			t.Errorf("%+v: %v(%vのはず)", c.o, got, c.want)
		}
	}
}

// 1マスで置くか確かめるしかけの名前は、Tiledのクラスの一覧にあること(違うと何も確かめない)。
func TestOneTileClassesExist(t *testing.T) {
	for name := range oneTileObjectClasses {
		if _, ok := findTiledClass(name, "object"); !ok {
			t.Errorf("クラス「%s」がTiledの一覧に無い", name)
		}
	}
}

// 空のままだと働かない欄は、置いたままだとまちがいとして出て、書けば出なくなる。
func TestEmptyRequiredField(t *testing.T) {
	for class, f := range requiredFields {
		c, ok := findTiledClass(class, "object")
		if _, has := c.member(f.label); !ok || !has {
			t.Errorf("クラス「%s」の欄「%s」がTiledの一覧に無い", class, f.label)
			continue
		}
		check := func(value string) string {
			obj := TiledObject{Class: class}
			obj.Properties = classProperties(c, []TiledProperty{{Name: f.label, Value: value}}, "assets/maps/a.tmj")
			return emptyRequiredField(obj, objProps(obj))
		}
		if got := check(""); got != f.label {
			t.Errorf("「%s」の「%s」が空なのに、まちがいとして出ない(%q)", class, f.label, got)
		}
		if got := check("b"); got != "" {
			t.Errorf("「%s」の「%s」を書いたのに、空として出る", class, got)
		}
	}
}

// クラスの欄に無いプロパティは、まちがいとして出る。
func TestUnusedProps(t *testing.T) {
	tag := func(name string) []TiledProperty { return []TiledProperty{{Name: name, Value: true}} }
	for _, c := range []struct{ class, useAs, name string }{
		{"マップ設定", "map", "autoheal"}, {blockingLayerClass, "layer", "blocking"}, {"", "layer", "blocking"},
		{"宝箱", "object", "text"}, {"", "object", "type"},
	} {
		if got := unusedProps(c.class, c.useAs, tag(c.name)); len(got) != 1 {
			t.Errorf("%q に書いた %q が、使われないプロパティとして出ない", c.class, c.name)
		}
	}
	if got := unusedProps("宝箱", "object", tag("中身")); len(got) != 0 {
		t.Errorf("宝箱の欄「中身」が、使われないプロパティになっている: %q", got)
	}
}
