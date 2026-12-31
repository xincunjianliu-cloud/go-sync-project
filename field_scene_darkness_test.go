package main

import (
	"slices"
	"testing"
)

func newDarknessTestScene(leverID string) (*FieldScene, TiledObject) {
	props := []TiledProperty{
		{Name: "type", Value: "darkness"},
	}
	if leverID != "" {
		props = append(props, TiledProperty{Name: "lever", Value: leverID})
	}

	zoneObj := TiledObject{
		X: 100, Y: 100, Width: 64, Height: 64,
		Properties: props,
	}

	g := &Game{RaisedLevers: make(map[string]bool)}
	s := &FieldScene{
		game:       g,
		currentMap: "test_map",
		tileMap: TiledMap{
			Width: 100, Height: 100, TileWidth: 16, TileHeight: 16,
			Layers: []TiledLayer{
				{Name: "events", Type: "objectgroup", Properties: eventLayerProps, Objects: []TiledObject{zoneObj}},
			},
		},
	}
	return s, zoneObj
}

func TestUpdateDarknessActivatesInsideZone(t *testing.T) {
	s, zone := newDarknessTestScene("")

	s.px, s.py = zone.X-100, zone.Y-100
	s.updateDarkness()
	if s.isDarknessActive {
		t.Fatal("expected darkness to be inactive outside the zone")
	}

	s.px, s.py = zone.X+zone.Width/2, zone.Y+zone.Height/2
	s.updateDarkness()
	if !s.isDarknessActive {
		t.Fatal("expected darkness to be active inside the zone")
	}
}

// 暗い場所に着いたときは、画面が明ける前から暗いこと。
func TestArrivingInDarknessIsDarkFromTheStart(t *testing.T) {
	tmap, err := loadTiledMap(startMapPath)
	if err != nil {
		t.Fatal(err)
	}
	const path = "assets/maps/test_dark.tmj"
	tmap.Layers = append(slices.Clone(tmap.Layers), TiledLayer{
		Type: "objectgroup", Properties: eventLayerProps,
		Objects: []TiledObject{{
			Width: float64(tmap.Width * tmap.TileWidth), Height: float64(tmap.Height * tmap.TileHeight),
			Properties: []TiledProperty{{Name: "type", Value: evTypeDarkness}, {Name: "lever", Value: "lever_a"}},
		}},
	})
	tiledMapCacheMu.Lock()
	tiledMapCache[path] = tmap
	tiledMapCacheMu.Unlock()
	t.Cleanup(func() {
		tiledMapCacheMu.Lock()
		defer tiledMapCacheMu.Unlock()
		delete(tiledMapCache, path)
	})

	g := &Game{}
	g.ResetForNewGame()
	for _, raised := range []bool{false, true} {
		g.RaisedLevers["lever_a"] = raised
		s, err := NewRoomScene(g, path, 0, 0, "start_point", 0)
		if err != nil {
			t.Fatal(err)
		}
		if s.isDarknessActive == raised {
			t.Errorf("lever raised=%v: isDarknessActive = %v", raised, s.isDarknessActive)
		}
	}
}

func TestUpdateDarknessDisabledByRaisedLever(t *testing.T) {
	s, zone := newDarknessTestScene("lever_a")
	s.px, s.py = zone.X+1, zone.Y+1

	s.updateDarkness()
	if !s.isDarknessActive {
		t.Fatal("expected darkness to be active before the lever is raised")
	}

	s.game.RaisedLevers["lever_a"] = true
	s.updateDarkness()
	if s.isDarknessActive {
		t.Fatal("expected darkness to be disabled once the linked lever is raised")
	}

	s.game.RaisedLevers["lever_a"] = false
	s.updateDarkness()
	if !s.isDarknessActive {
		t.Fatal("expected darkness to reactivate once the lever is lowered again")
	}
}
