package main

import "testing"

func TestRooftopDoorOpensWithAllBossKeys(t *testing.T) {
	tmap := TiledMap{Width: 10, Height: 10, TileWidth: 32, TileHeight: 32, Layers: []TiledLayer{{
		Type:       "objectgroup",
		Properties: []TiledProperty{{Name: "eventlayer", Value: true}},
		Objects: []TiledObject{{
			X: 0, Y: 0, Width: 64, Height: 64, Class: rooftopDoorClass,
			Properties: []TiledProperty{{Name: "行き先マップ", Value: "rooftop.tmj"}},
		}},
	}}}
	applyTiledClasses(&tmap, "assets/maps/test.tmj")

	g := &Game{}
	s := &FieldScene{game: g, tileMap: tmap, px: 16, py: 16, preparedDoorMap: "assets/maps/rooftop.tmj"}

	for n := 0; n < len(rooftopKeyBosses); n++ {
		if got := rooftopKeysOwned(g); got != n {
			t.Fatalf("カギの数 %d(%dのはず)", got, n)
		}
		s.checkDoorProximity()
		if s.nearDoorEvent || !s.nearLockedRooftopDoor {
			t.Fatalf("カギ%d個でドアが開いている", n)
		}
		if s.promptLabel() != "▼ 調べる" {
			t.Errorf("閉じたドアの前の文字: %q", s.promptLabel())
		}
		g.BossDefeatedFlags[rooftopKeyBosses[n]-1] = true
	}
	if rooftopKeySubLabel(g) != "全部そろった！" {
		t.Errorf("そろったときの文字: %q", rooftopKeySubLabel(g))
	}
	s.checkDoorProximity()
	if !s.nearDoorEvent || s.nearLockedRooftopDoor || s.pendingDoorMap != "assets/maps/rooftop.tmj" {
		t.Errorf("カギがそろってもドアが開かない: near=%v locked=%v map=%q", s.nearDoorEvent, s.nearLockedRooftopDoor, s.pendingDoorMap)
	}
	if isRooftopKeyBoss(4) {
		t.Error("ラスボスはカギを持っていないはず")
	}
}
