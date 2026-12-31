package main

import "testing"

func TestCollisionRectAt(t *testing.T) {
	cfg := gamePlayerConfig(t)
	left, top, right, bottom := cfg.CollisionRectForDirAt(0, 100, 200)
	if left >= right || top >= bottom {
		t.Fatalf("invalid rect: %v %v %v %v", left, top, right, bottom)
	}
}

func TestResolveEmbeddedPositionEscapesWall(t *testing.T) {
	cfg := gamePlayerConfig(t)
	s := &FieldScene{
		px:        20,
		py:        20,
		playerCfg: cfg,
		tileMap:   TiledMap{Width: 100, Height: 100, TileWidth: 16, TileHeight: 16},
		collisions: []CollisionRect{{
			X: 10, Y: 10, Width: 20, Height: 20,
		}},
	}

	if !s.isWall(s.px, s.py) {
		t.Fatal("expected starting position to be inside the wall collision")
	}

	s.resolveEmbeddedPosition()
	if s.isWall(s.px, s.py) {
		t.Fatalf("player should escape wall collision after resolve; px=%v py=%v", s.px, s.py)
	}
	if s.px == 20 && s.py == 20 {
		t.Fatal("resolveEmbeddedPosition should move player out of the wall")
	}
}

// どのマップのどの着地点に着いても、着いた時点で壁に重なっていないこと
// (重なっていると、画面に映ってから主人公がずれる)。
func TestSpawnPointsAreOutsideWalls(t *testing.T) {
	if err := BuildObjectiveAndMapIndex(); err != nil {
		t.Fatal(err)
	}
	g := newAutoHealTestGame()
	g.SeenAutoHealMapIntro = map[string]bool{}
	for _, mapPath := range allMapPaths {
		tmap, err := loadTiledMap(mapPath)
		if err != nil {
			t.Fatal(err)
		}
		for obj, p := range eventObjects(tmap.Layers) {
			if obj.Name == "" || p["targetmap"] != "" {
				continue
			}
			for dir := range 4 {
				s, err := NewRoomScene(g, mapPath, 0, 0, obj.Name, dir)
				if err != nil {
					t.Fatal(err)
				}
				if s.isWall(s.px, s.py) {
					t.Errorf("%s の着地点 %q に着くと、壁に重なります", mapPath, obj.Name)
				}
			}
		}
	}
}

func TestPolygonCollisionDetectsCrossingWithoutContainedCorners(t *testing.T) {
	s := &FieldScene{
		tileMap: TiledMap{Width: 20, Height: 20, TileWidth: 16, TileHeight: 16},
		collisionPolygons: []CollisionPolygon{{
			Points: []TiledPoint{
				{X: 50, Y: 60},
				{X: 110, Y: 64},
				{X: 110, Y: 68},
				{X: 50, Y: 64},
			},
		}},
	}

	if !s.rectHitsTerrain(75, 55, 85, 75) {
		t.Fatal("a rectangle crossing a thin polygon should collide even when all four corners are outside")
	}
}

func TestRectIntersectsPolygonWhenPolygonIsInsideRect(t *testing.T) {
	poly := []TiledPoint{{X: 4, Y: 4}, {X: 6, Y: 4}, {X: 6, Y: 6}, {X: 4, Y: 6}}
	if !rectIntersectsPolygon(0, 0, 10, 10, poly) {
		t.Fatal("polygon fully enclosed by rectangle should count as an intersection")
	}
	if rectIntersectsPolygon(11, 11, 12, 12, poly) {
		t.Fatal("separated rectangle should not intersect polygon")
	}
}

// Tiledで線だけ引いた(行って戻る、厚みの無い)多角形も壁になること。
// マスの境目にぴったり引いた横線・縦線で確かめる。
func TestLinePolygonBlocks(t *testing.T) {
	s := &FieldScene{
		tileMap: TiledMap{Width: 8, Height: 8, TileWidth: 32, TileHeight: 32,
			Layers: []TiledLayer{{Type: "objectgroup", Properties: []TiledProperty{{Name: "blocking", Value: true}}}}},
		collisionPolygons: []CollisionPolygon{
			{Points: []TiledPoint{{X: 64, Y: 64}, {X: 160, Y: 64}, {X: 64, Y: 64}}},
			{Points: []TiledPoint{{X: 192, Y: 96}, {X: 192, Y: 192}, {X: 192, Y: 96}}},
		},
	}
	if !s.rectHitsTerrain(100, 55, 120, 75) {
		t.Error("横線の壁を通り抜けられます")
	}
	if !s.rectHitsTerrain(182, 130, 202, 150) {
		t.Error("縦線の壁を通り抜けられます")
	}
	if s.rectHitsTerrain(100, 70, 120, 90) {
		t.Error("線に触れていないのに通れません")
	}
}
