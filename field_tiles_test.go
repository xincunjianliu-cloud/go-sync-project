package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// まとめて描いたタイルは、アニメーションのコマかレバーが変わったときだけ描き直す。
func TestTileSheetLook(t *testing.T) {
	still, moving := mapTile{}, mapTile{anim: []animFrame{{GID: 2, Duration: 100}, {GID: 3, Duration: 100}}}
	s := &FieldScene{game: &Game{RaisedLevers: map[string]bool{}}, tiles: []mapTile{{}, still, moving, still}}
	s.tileMap.leverCellLevers = []string{"", "レバーA", ""}

	if plain := s.newTileSheet(0, []TiledLayer{{Data: []int{1, 0, 3}}}); len(plain.timelines) != 0 || len(plain.levers) != 0 {
		t.Errorf("動かないレイヤーなのに、コマ%v・レバー%vを見ている", plain.timelines, plain.levers)
	}

	leverLayer := TiledLayer{Properties: []TiledProperty{{Name: "leveropen", Value: true}}, Data: []int{0, 1, 0}}
	sheet := s.newTileSheet(0, []TiledLayer{{Data: []int{2, 2, 1}}, leverLayer})
	if len(sheet.timelines) != 1 || !slices.Equal(sheet.levers, []string{"レバーA"}) {
		t.Fatalf("アニメーション%d種類・レバー%v, want 1種類・レバーA", len(sheet.timelines), sheet.levers)
	}
	for _, step := range []struct {
		name    string
		ms      float64
		raised  bool
		changed bool
	}{
		{"はじめのコマ", 0, false, false},
		{"同じコマ", 99, false, false},
		{"次のコマ", 100, false, true},
		{"レバーを上げた", 150, true, true},
		{"上げたまま", 160, true, false},
		{"はじめのコマに戻った", 200, true, true},
	} {
		s.tileAnimMs = step.ms
		s.game.RaisedLevers["レバーA"] = step.raised
		if got := sheet.updateLook(s); got != step.changed {
			t.Errorf("%s: 描き直すか = %v, want %v", step.name, got, step.changed)
		}
	}
}

func TestTileIDsUnmarshal(t *testing.T) {
	for in, want := range map[string][]int{
		"[]":                       {},
		"[7]":                      {7},
		"[0, 12,\r\n 3221225473 ]": {0, 12, 3221225473},
	} {
		var got tileIDs
		if err := json.Unmarshal([]byte(in), &got); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q = %v (%v), want %v", in, got, err, want)
		}
	}
	for _, in := range []string{`"eJztwTEB"`, "[1.5]", "[-1]"} {
		if err := json.Unmarshal([]byte(in), new(tileIDs)); err == nil {
			t.Errorf("%s を読めてしまった", in)
		}
	}
}

type drawCounter struct{ draws int }

func (d *drawCounter) Update(float64) Scene { return d }
func (d *drawCounter) Draw(*ebiten.Image)   { d.draws++ }

// 画面の更新が1秒に60回より多くても、描くのはUpdate1回につき1回だけ。
func TestDrawOncePerUpdate(t *testing.T) {
	scene := &drawCounter{}
	g := newLoadingTestGame(scene)
	g.ScreenBrightness = defaultScreenBrightness
	screen := ebiten.NewImage(gameWidth, gameHeight)
	for range 2 {
		if err := g.Update(); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			g.Draw(screen)
		}
	}
	if scene.draws != 2 {
		t.Errorf("Update 2回で%d回描いた, want 2回", scene.draws)
	}
}
