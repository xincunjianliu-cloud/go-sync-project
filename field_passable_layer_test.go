package main

import "testing"

// 通れないレイヤーと通れるレイヤーが重なったマスは、上にあるほうが勝つ。
// クラスなしのレイヤーの絵(影・飾り)は、通れるかどうかに関係しない。
func TestPassableLayer(t *testing.T) {
	const w, h = 6, 1
	tiles := func(class string, cells ...int) TiledLayer {
		d := make([]int, w*h)
		for _, i := range cells {
			d[i] = 1
		}
		l := TiledLayer{Type: "tilelayer", Data: d}
		if class != "" {
			l.Properties = []TiledProperty{{Name: class, Type: "bool", Value: true}}
		}
		return l
	}
	s := &FieldScene{tileMap: TiledMap{Width: w, Height: h, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{
		tiles("passable", 4),          // 水より下の床
		tiles("blocking", 0, 1, 2, 4), // 水
		tiles("", 1),                  // 影
		tiles("passable", 2, 3),       // 床
		tiles("blocking", 3),          // 床の上の壁
	}}}
	blocked := func(cell int) bool {
		x := float64(cell * 32)
		return s.rectHitsTerrain(x+6, 8, x+26, 28)
	}
	for i, c := range []struct {
		name string
		want bool
	}{
		{"水", true}, {"水の上の影", true}, {"水の上の床", false},
		{"床の上の壁", true}, {"水の下の床", true}, {"何もない所", false},
	} {
		if got := blocked(i); got != c.want {
			t.Errorf("%s: 通れない=%v, want %v", c.name, got, c.want)
		}
	}
	if !s.rectHitsTerrain(54, 8, 74, 28) {
		t.Error("床から水に半分はみ出せます")
	}

	// オブジェクトの四角で置いた水でも同じ。宝箱(FromLayer=false)は床の上でも通れない。
	s.tileMap.Layers[1].Data = make([]int, w*h)
	s.collisions = []CollisionRect{{Width: 96, Height: 32, FromLayer: true, Layer: 1}}
	if !blocked(1) || blocked(2) {
		t.Error("四角の水の上で、影が通れるか、床が通れません")
	}
	s.collisions = append(s.collisions, CollisionRect{X: 64, Width: 32, Height: 32})
	if !blocked(2) {
		t.Error("床の上の宝箱を通り抜けられます")
	}
}
