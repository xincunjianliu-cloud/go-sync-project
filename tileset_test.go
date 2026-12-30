package main

import (
	"fmt"
	"image"
	"slices"
	"testing"
)

const testTSX = `<?xml version="1.0" encoding="UTF-8"?>
<tileset version="1.10" tiledversion="1.12.1" name="t" tilewidth="32" tileheight="32" spacing="2" margin="1" tilecount="4" columns="2">
 <image source="../images/tiles/t.png" width="68" height="68"/>
 <tile id="3">
  <properties>
   <property name="wall" type="bool" value="true"/>
  </properties>
 </tile>
</tileset>`

func TestParseTSX(t *testing.T) {
	def, err := parseTSX([]byte(testTSX))
	if err != nil {
		t.Fatal(err)
	}
	ts := mapTileset{firstGID: 10, def: def}
	if !ts.contains(10) || !ts.contains(13) || ts.contains(14) || ts.contains(9) {
		t.Errorf("contains: firstgid 10, tilecount 4 で 10〜13 だけを含むこと")
	}
	// 4番目(localID 3)は2列目・2行目。margin 1 + (32+spacing 2)。
	if x0, y0, x1, y1 := ts.tileRect(3); x0 != 35 || y0 != 35 || x1 != 67 || y1 != 67 {
		t.Errorf("tileRect(3) = %d,%d,%d,%d", x0, y0, x1, y1)
	}
	walls := tilesetWallGIDs([]mapTileset{ts})
	if !walls[13] || len(walls) != 1 {
		t.Errorf("wall=true のタイル(GID 13)だけが壁になること: %v", walls)
	}
	if got := resolveRelativeAssetPath("assets/tilesets/t.tsx", def.Image); got != "assets/images/tiles/t.png" {
		t.Errorf("画像パス = %s", got)
	}
}

// wall=true のタイルは、kabe以外のレイヤーに置いても(反転していても)通れないこと。
func TestWallTilePropertyBlocks(t *testing.T) {
	s := &FieldScene{
		tileMap: TiledMap{
			Width: 2, Height: 1, TileWidth: 32, TileHeight: 32,
			Layers:   []TiledLayer{{Name: "水", Type: "tilelayer", Data: []int{0, 5 | gidFlipH}}},
			wallGIDs: map[int]bool{5: true},
		},
	}
	if s.rectHitsObstacles(4, 4, 28, 28, nil) {
		t.Error("何も無いマスが壁になっている")
	}
	if !s.rectHitsObstacles(36, 4, 60, 28, nil) {
		t.Error("wall=true のタイルを通り抜けられる")
	}
}

// タイル画像に行を足して前のタイルセットのタイルが増えても、保存し直していない
// マップの絵が変わらないこと(反転も残る)。
func TestRenumberTilesetsAfterGrowth(t *testing.T) {
	sets := func(grown int) []mapTileset {
		return []mapTileset{
			{firstGID: 1, def: tilesetDef{Name: "school", TileCount: grown}},
			{firstGID: 11, def: tilesetDef{Name: "desk", TileCount: 1}},
			{firstGID: 12, def: tilesetDef{Name: "water", TileCount: 4}},
		}
	}
	data := []int{0, 1, 10, 11, 12 | gidFlipH, 15}
	for _, count := range []int{10, 14, 30} {
		s := sets(count)
		layers := []TiledLayer{{Data: append([]int(nil), data...)}}
		renumberTilesets(s, layers)
		var got []string
		for _, v := range layers[0].Data {
			ts, ok := findTileset(s, v&^gidFlagMask)
			if !ok {
				got = append(got, "-")
				continue
			}
			got = append(got, fmt.Sprintf("%s%d", ts.def.Name, v&^gidFlagMask-ts.firstGID))
		}
		if want := []string{"-", "school0", "school9", "desk0", "water0", "water3"}; !slices.Equal(got, want) {
			t.Errorf("タイル数%d: %v, want %v", count, got, want)
		}
		if layers[0].Data[4]&gidFlagMask != gidFlipH {
			t.Errorf("タイル数%d: 反転が消えた", count)
		}
	}
	// 減ったタイルの番号は、となりのタイルに化けず「どこにも無い」のまま。
	s := []mapTileset{{firstGID: 1, def: tilesetDef{TileCount: 5}}, {firstGID: 11, def: tilesetDef{TileCount: 9}}, {firstGID: 12, def: tilesetDef{TileCount: 4}}}
	layers := []TiledLayer{{Data: []int{8}}}
	renumberTilesets(s, layers)
	if _, ok := findTileset(s, layers[0].Data[0]); ok {
		t.Error("無くなったタイルが別のタイルになった")
	}
}

// Tiledのタイルアニメーションを読み、時間に合わせてコマが進むこと。
func TestTileAnimation(t *testing.T) {
	def, err := parseTSX([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<tileset name="water" tilewidth="32" tileheight="32" tilecount="4" columns="2">
 <image source="../images/tiles/water.png" width="64" height="64"/>
 <tile id="0">
  <animation>
   <frame tileid="0" duration="200"/>
   <frame tileid="1" duration="300"/>
  </animation>
 </tile>
</tileset>`))
	if err != nil {
		t.Fatal(err)
	}
	anims := tilesetAnimations([]mapTileset{{firstGID: 10, def: def}})
	frames := anims[10]
	if len(frames) != 2 || frames[0].GID != 10 || frames[1].GID != 11 {
		t.Fatalf("コマ = %+v", frames)
	}
	for ms, want := range map[int64]int{0: 10, 199: 10, 200: 11, 499: 11, 500: 10, 700: 11} {
		if got := frames[animFrameIndex(frames, ms)].GID; got != want {
			t.Errorf("%dミリ秒のコマ = %d, want %d", ms, got, want)
		}
	}
}

// タイルの反転・回転は、Tiledと同じ見た目になる(画面の左上・右上・左下・右下に来る角)。
func TestTileCorners(t *testing.T) {
	r := image.Rect(0, 0, 1, 1)
	for _, c := range []struct {
		flags int
		want  string
	}{
		{0, "(0,0)(1,0)(0,1)(1,1)"},
		{gidFlipH, "(1,0)(0,0)(1,1)(0,1)"},
		{gidFlipV, "(0,1)(1,1)(0,0)(1,0)"},
		{gidFlipH | gidFlipV, "(1,1)(0,1)(1,0)(0,0)"},
		{gidFlipD, "(0,0)(0,1)(1,0)(1,1)"},
		{gidFlipD | gidFlipH, "(0,1)(0,0)(1,1)(1,0)"}, // 右に90度
		{gidFlipD | gidFlipV, "(1,0)(1,1)(0,0)(0,1)"}, // 左に90度
		{gidFlipD | gidFlipH | gidFlipV, "(1,1)(1,0)(0,1)(0,0)"},
	} {
		got := ""
		for _, p := range tileCorners(r, 5|c.flags) {
			got += p.String()
		}
		if got != c.want {
			t.Errorf("%#x: %s, want %s", c.flags, got, c.want)
		}
	}
}
