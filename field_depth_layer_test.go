package main

import "testing"

func TestDepthBaseRows(t *testing.T) {
	// 幅1・高さ6。1〜2行目にロッカーの上の段、4行目に別のかたまり。
	layer := TiledLayer{Type: "tilelayer", Data: []int{0, 5, 5, 0, 7, 0}}
	base := depthBaseRows(layer, 1, 6)
	if base[1] != 3 || base[2] != 3 {
		t.Errorf("ロッカーの足もとは3行目のはず: %v", base)
	}
	if base[4] != 5 {
		t.Errorf("下のかたまりの足もとは5行目のはず: %v", base)
	}
	if b := depthBaseRows(TiledLayer{Data: []int{1, 1}}, 1, 2); b[1] != 2 {
		t.Errorf("マップの一番下まで続くときはマップの外が足もと: %v", b)
	}
}

func TestPlayerBehindDepthSwitchesAtBase(t *testing.T) {
	cfg := DefaultFieldPlayerConfig()
	s := &FieldScene{playerCfg: cfg, tileMap: TiledMap{TileWidth: 32, TileHeight: 32}}
	base := []int{3} // 足もと(当たり判定のある段)は3行目 = y 96〜128
	_, _, _, b := cfg.CollisionRectForDirAt(0, 0, 0)

	s.py = 96 - b // 足が足もとの段の上の端にぴったり(上から来た)
	if !s.playerBehindDepth(base, 0) {
		t.Error("上から来たときは奥(ロッカーが主人公の上)のはず")
	}
	s.py = 128 - b + 1 // 足もとの段より下(下から来た)
	if s.playerBehindDepth(base, 0) {
		t.Error("下から来たときは手前(主人公がロッカーの上)のはず")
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
