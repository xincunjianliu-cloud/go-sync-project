package main

import "testing"

func TestBuildMinimapPixelsReturnsRGBAForEveryTile(t *testing.T) {
	field := &FieldScene{
		tileMap: TiledMap{
			Width:      2,
			Height:     3,
			TileWidth:  32,
			TileHeight: 32,
		},
	}

	pixels := buildMinimapPixels(field)
	if got, want := len(pixels), 2*3*4; got != want {
		t.Fatalf("pixel buffer length = %d, want %d", got, want)
	}
}

// 地図に塗るのは主人公が行ける所だけ。階段の先を細い線の当たり判定で止めた通路や、
// 通路より広くて両わきの壁にかかったドアから、外側へ広がらない。前は、影の絵を
// マップ全体にかぶせたマップで、地図の全部が床の色になっていた。
func TestMinimapStaysInsideWalls(t *testing.T) {
	const w, h, size = 7, 6, 32
	ground, walls := make([]int, w*h), make([]int, w*h)
	for i := range ground {
		ground[i] = 1
		// 通路は x=3 の y=1〜4。上の端(y=1)は壁が無く、細い線だけで止めてある。
		if x, y := i%w, i/w; y >= 1 && (x == 2 || x == 4 || (x == 3 && y == 5)) {
			walls[i] = 1
		}
	}
	field := &FieldScene{
		playerCfg: gamePlayerConfig(t),
		collisionPolygons: []CollisionPolygon{{
			Points: []TiledPoint{{X: 3 * size, Y: size}, {X: 4 * size, Y: size}, {X: 3 * size, Y: size}},
			Layer:  1,
		}},
		tileMap: TiledMap{
			Width: w, Height: h, TileWidth: size, TileHeight: size,
			Layers: []TiledLayer{
				{Type: "tilelayer", Data: ground},
				{Type: "tilelayer", Data: walls, Properties: []TiledProperty{{Name: "blocking", Value: true}}},
				{
					Type:       "objectgroup",
					Properties: []TiledProperty{{Name: "eventlayer", Value: true}},
					Objects: []TiledObject{{
						X: 2 * size, Y: 2 * size, Width: 3 * size, Height: size,
						Properties: []TiledProperty{{Name: "targetmap", Value: "assets/maps/x.tmj"}},
					}},
				},
			},
		},
	}
	field.px, field.py = 3*size, 3*size

	pix := buildMinimapPixels(field)
	painted := func(x, y int) bool { return pix[(y*w+x)*4+3] != 0 }
	for y := 1; y <= 4; y++ {
		if !painted(3, y) {
			t.Errorf("通路のマス(3, %d)が塗られていない", y)
		}
	}
	for _, c := range [][2]int{{3, 0}, {0, 0}, {0, 3}, {6, 3}} {
		if painted(c[0], c[1]) {
			t.Errorf("行けないマス(%d, %d)が塗られている", c[0], c[1])
		}
	}
}
