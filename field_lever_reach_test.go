package main

import "testing"

// どのマップのレバーも、まわりの床に立てば調べられること
// (壁のマスに置いたレバーは、下に続く壁をこえて床まで届く: leverReachObj)。
func TestEveryLeverReachableFromFloor(t *testing.T) {
	if err := BuildObjectiveAndMapIndex(); err != nil {
		t.Fatal(err)
	}
	g := &Game{}
	g.ResetForNewGame()
	for _, mp := range allMapPaths {
		s, err := NewRoomScene(g, mp, 0, 0, "", 0)
		if err != nil || s == nil {
			t.Fatalf("%s: %v", mp, err)
		}
		for obj, p := range eventObjects(s.tileMap.Layers) {
			if !isLeverObj(p) {
				continue
			}
			ok := false
			for py := obj.Y - 64; py <= obj.Y+obj.Height+6*32 && !ok; py += 2 {
				for px := obj.X - 64; px <= obj.X+obj.Width+64 && !ok; px += 2 {
					s.px, s.py = px, py
					ok = !s.isWall(px, py) && s.playerCanReachLever(obj)
				}
			}
			if !ok {
				t.Errorf("%s レバー id%d (x%v y%v): 調べられる床がありません", mp, obj.ID, obj.X, obj.Y)
			}
		}
	}
}

func TestLeverReachStopsAtFirstFloor(t *testing.T) {
	// 幅1・高さ6。0〜2行目が壁、3行目から床。レバーは0行目。
	wall := TiledLayer{Type: "tilelayer", Data: []int{1, 1, 1, 0, 0, 0},
		Properties: []TiledProperty{{Name: "blocking", Value: true}}}
	s := &FieldScene{tileMap: TiledMap{Width: 1, Height: 6, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{wall}}}
	r := s.leverReachObj(TiledObject{X: 0, Y: 0, Width: 32, Height: 32})
	if r.Y != 0 || r.Height != 4*32 {
		t.Errorf("3行目の床まで届くはず: y%v 高さ%v", r.Y, r.Height)
	}
}

// どのマップの宝箱も、まわりの床から開けられること。宝箱の絵の上は歩けないこと。
func TestEveryChestReachableAndSolid(t *testing.T) {
	if err := BuildObjectiveAndMapIndex(); err != nil {
		t.Fatal(err)
	}
	g := &Game{}
	g.ResetForNewGame()
	for _, mp := range allMapPaths {
		s, err := NewRoomScene(g, mp, 0, 0, "", 0)
		if err != nil || s == nil {
			t.Fatalf("%s: %v", mp, err)
		}
		for obj, p := range eventObjects(s.tileMap.Layers) {
			if !isChestObj(p) {
				continue
			}
			cl, ct, cr, cb := chestBodyRect(obj)
			if !s.rectHitsTerrain(cl+1, ct+1, cr-1, cb-1) {
				t.Errorf("%s 宝箱 id%d の上を歩けます", mp, obj.ID)
			}
			ok := false
			for py := obj.Y - 64; py <= obj.Y+96 && !ok; py += 2 {
				for px := obj.X - 64; px <= obj.X+96 && !ok; px += 2 {
					s.px, s.py = px, py
					ok = !s.isWall(px, py) && s.playerCanReachChest(obj)
				}
			}
			if !ok {
				t.Errorf("%s 宝箱 id%d (x%v y%v): 開けられる床がありません", mp, obj.ID, obj.X, obj.Y)
			}
		}
	}
}

// gamePlayerConfig は field_player.json の設定(向きごとの足もとのずれも含む)。
func gamePlayerConfig(t *testing.T) FieldPlayerConfig {
	t.Helper()
	cfg, err := loadFieldPlayerConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// standAt は、下向きのときの足もとの四角の真ん中をマス(col,row)の真ん中に置き、向きをdirにする。
// 向きを変えるだけで立つ位置は変わらない(ゲームと同じ)。
func standAt(s *FieldScene, col, row, dir int) {
	l, top, r, b := s.playerCfg.CollisionRectForDirAt(0, 0, 0)
	s.px = float64(col*32+16) - (l+r)/2
	s.py = float64(row*32+16) - (top+b)/2
	s.dir = dir
}

// レバーは、下の床のマスと、その斜め下(左右)のマスからどの向きでも引ける。
func TestLeverReachIsTheFloorBelowAndDiagonals(t *testing.T) {
	// 幅5・高さ5。0〜1行目が壁、2行目から床。レバーは真ん中の列の0行目。
	data := []int{
		1, 1, 1, 1, 1,
		1, 1, 1, 1, 1,
		0, 0, 0, 0, 0,
		0, 0, 0, 0, 0,
		0, 0, 0, 0, 0,
	}
	wall := TiledLayer{Type: "tilelayer", Data: data, Properties: []TiledProperty{{Name: "blocking", Value: true}}}
	s := &FieldScene{playerCfg: gamePlayerConfig(t),
		tileMap: TiledMap{Width: 5, Height: 5, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{wall}}}
	lever := TiledObject{X: 64, Y: 0, Width: 32, Height: 32}
	for dir := range 4 {
		for row := 2; row <= 4; row++ {
			for col := 0; col <= 4; col++ {
				standAt(s, col, row, dir)
				want := row == 2 && col >= 1 && col <= 3
				if got := s.playerCanReachLever(lever); got != want {
					t.Errorf("向き%d (%d,%d)のマス: %v(%vのはず)", dir, col, row, got, want)
				}
			}
		}
	}
}

// 宝箱は、まわりの8マスの真ん中からはどの向きでも開けられ、2マス離れると開けられない。
func TestChestReachIsTheEightNeighbors(t *testing.T) {
	s := &FieldScene{playerCfg: gamePlayerConfig(t)}
	chest := TiledObject{X: 64, Y: 64, Width: 32, Height: 32} // (2,2)のマス
	for dir := range 4 {
		for row := 0; row <= 4; row++ {
			for col := 0; col <= 4; col++ {
				if col == 2 && row == 2 {
					continue
				}
				standAt(s, col, row, dir)
				want := col >= 1 && col <= 3 && row >= 1 && row <= 3
				if got := s.playerCanReachChest(chest); got != want {
					t.Errorf("向き%d (%d,%d)のマス: %v(%vのはず)", dir, col, row, got, want)
				}
			}
		}
	}
}

// 会話とドアは、置いた四角のマスに立てばどの向きでも反応し、左右のとなりのマスでは
// 反応しない。鍵の壁とブロックは、まわりの1マスから届く。
func TestTalkReachIsTheRectangle(t *testing.T) {
	s := &FieldScene{playerCfg: gamePlayerConfig(t), game: &Game{}}
	obj := TiledObject{X: 64, Y: 64, Width: 32, Height: 32} // (2,2)のマス
	block := &FieldBlock{X: 64, Y: 64, Width: 32, Height: 32}
	talk := map[string]string{"type": evTypeEvent, "text": "こんにちは"}
	wall := map[string]string{"type": evTypeEvent, "text": evTextWall}
	for dir := range 4 {
		for row := 0; row <= 4; row++ {
			for col := 0; col <= 4; col++ {
				standAt(s, col, row, dir)
				inside := col == 2 && row == 2
				around := col >= 1 && col <= 3 && row >= 1 && row <= 3
				if _, got := s.examineReach(obj, talk); got != inside {
					t.Errorf("会話 向き%d (%d,%d)のマス: %v(%vのはず)", dir, col, row, got, inside)
				}
				if _, got := s.examineReach(obj, wall); got != around {
					t.Errorf("鍵の壁 向き%d (%d,%d)のマス: %v(%vのはず)", dir, col, row, got, around)
				}
				if got := s.nearToBlock(block); got != around {
					t.Errorf("ブロック 向き%d (%d,%d)のマス: %v(%vのはず)", dir, col, row, got, around)
				}
			}
		}
	}
}
