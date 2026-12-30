package main

import "testing"

// bossTestScene は、(128,128)の1マスに、ボス2と、そのボス戦のイベントを重ねて置いたマップ。
func bossTestScene(t *testing.T) (s *FieldScene, event TiledObject) {
	t.Helper()
	obj := func(class, field string) TiledObject {
		return TiledObject{X: 128, Y: 128, Width: 32, Height: 32, Class: class, Properties: []TiledProperty{{Name: field, Value: "2"}}}
	}
	tmap := TiledMap{Width: 10, Height: 10, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{{
		Type: "objectgroup", Class: eventsLayerClass,
		Objects: []TiledObject{obj("ボス", "ボス番号"), obj("イベント", "ボス戦")},
	}}}
	applyTiledClasses(&tmap, "assets/maps/test.tmj")
	return &FieldScene{game: &Game{}, playerCfg: gamePlayerConfig(t), tileMap: tmap}, tmap.Layers[0].Objects[1]
}

// マップに立つボスの四角は通れず、倒すと通れる。
func TestStandingBossBlocksUntilDefeated(t *testing.T) {
	s, _ := bossTestScene(t)
	if !s.rectHitsTerrain(130, 130, 150, 150) {
		t.Error("ボスを通り抜けられる")
	}
	if s.rectHitsTerrain(100, 130, 128, 150) {
		t.Error("ボスのとなりを通れない")
	}
	if s.rectHitsTerrainWith(130, 130, 150, 150, true) {
		t.Error("ボスの所が、いつまでも行けない場所になっている")
	}
	s.game.BossDefeatedFlags[1] = true
	if s.rectHitsTerrain(130, 130, 150, 150) {
		t.Error("倒したボスの所を通れない")
	}
}

// ボスに重ねて置いたイベントは、どの向きから、どんな速さで、どんな半端な位置からぶつかっても
// 始まる。
func TestBumpingIntoBossStartsItsEvent(t *testing.T) {
	for dir := range 4 {
		for _, speed := range []float64{1.3, 3, 4.5} {
			for _, gap := range []float64{60, 60.25, 60.5, 60.9} {
				s, event := bossTestScene(t)
				s.dir = dir
				dx, dy := dirVector(dir)
				l, top, r, b := s.collisionRectAt(0, 0)
				s.px, s.py = 144-dx*gap-(l+r)/2, 144-dy*gap-(top+b)/2
				started, moved := false, true
				for moved && !started {
					x, y := s.px, s.py
					s.moveAxis(dx*speed, true)
					s.moveAxis(dy*speed, false)
					moved = s.px != x || s.py != y
					started = s.hitsTrigger(event, x, y, dir)
				}
				if !started {
					t.Errorf("向き%d 速さ%v 距離%v: ぶつかって止まってもイベントが始まらない(%v, %v)", dir, speed, gap, s.px, s.py)
				}
			}
		}
	}
}
