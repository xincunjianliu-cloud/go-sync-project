package main

import "testing"

// 戦闘から戻ったときは、地名を出さず、自動回復もしない。
// ドアなどで入ったときは両方する。
func TestRoomSceneAfterBattleSkipsBannerAndAutoHeal(t *testing.T) {
	tmap, err := loadTiledMap(startMapPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tmap.mapDisplayName(); !ok || !tmap.mapAutoHeal() {
		t.Skip("開始マップに displayname と autoheal が無いので確かめられない")
	}

	g := &Game{}
	g.ResetForNewGame()
	g.PlayerHP[0] = 1
	field, err := NewRoomSceneAfterBattle(g, startMapPath, 224, 640, 0)
	if err != nil {
		t.Fatal(err)
	}
	if field.mapNameBannerActive {
		t.Error("戦闘から戻ったのに地名が出ます")
	}
	if g.PlayerHP[0] != 1 {
		t.Errorf("戦闘から戻ったのに回復しました(HP=%d)", g.PlayerHP[0])
	}

	g.lastAreaName = "" // ほかの地名の場所から来たことにする
	field, err = NewRoomScene(g, startMapPath, 0, 0, "start_point", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !field.mapNameBannerActive {
		t.Error("マップに入ったのに地名が出ません")
	}
	if g.PlayerHP[0] == 1 {
		t.Error("autohealのマップに入ったのに回復しません")
	}
}

// Tiledで種類をstringのまま書いた数字やtrue/falseも読めること。
func TestPropIntAndBoolAcceptStrings(t *testing.T) {
	for _, c := range []struct {
		v    any
		want int
		ok   bool
	}{{float64(3), 3, true}, {"3", 3, true}, {" 4 ", 4, true}, {"abc", 0, false}, {true, 0, false}} {
		if got, ok := propInt(c.v); got != c.want || ok != c.ok {
			t.Errorf("propInt(%#v) = %d, %v", c.v, got, ok)
		}
	}
	for _, c := range []struct {
		v      any
		want   bool
		wantOK bool
	}{{true, true, true}, {"true", true, true}, {"True", true, true}, {"false", false, true}, {"yes", false, false}, {float64(1), false, false}} {
		if got, ok := propBool(c.v); got != c.want || ok != c.wantOK {
			t.Errorf("propBool(%#v) = %v, %v", c.v, got, ok)
		}
	}
}

// 入ると全回復は、ちがう地名の場所から入ったときだけ。同じ地名のマップ
// どうし(ダンジョンの階)を行き来しても回復しない。
func TestAutoHealOnlyWhenAreaNameChanges(t *testing.T) {
	heal := TiledMap{Properties: []TiledProperty{{Name: "autoheal", Value: true}, {Name: "displayname", Value: "ダンジョン"}}}
	if got := areaName(heal, "a.tmj"); got != "ダンジョン" {
		t.Fatalf("地名: %q", got)
	}
	if got := areaName(TiledMap{}, "b.tmj"); got != "b.tmj" {
		t.Errorf("地名が無いときはファイル名: %q", got)
	}

	g := &Game{}
	g.ResetForNewGame()
	var dungeon, other string
	for _, mp := range []string{"assets/maps/dungeon_1_a.tmj", "assets/maps/dungeon_1_c.tmj"} {
		tm, err := loadTiledMap(mp)
		if err != nil {
			t.Skip(err)
		}
		if tm.mapAutoHeal() {
			dungeon = mp
		}
	}
	other = startMapPath
	if dungeon == "" {
		t.Skip("入ると全回復のマップが無い")
	}

	// 回復したかを返す。地名が出たかどうかも、回復と同じになるはず。
	enter := func(mp string) bool {
		g.PlayerHP[0] = 1
		s, err := NewRoomScene(g, mp, 0, 0, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		healed := g.PlayerHP[0] != 1
		if mp == dungeon && s.mapNameBannerActive != healed {
			t.Errorf("%s: 地名の表示=%v 回復=%v(同じになるはず)", mp, s.mapNameBannerActive, healed)
		}
		return healed
	}
	if !enter(dungeon) {
		t.Error("ほかの場所から入ったのに回復しない")
	}
	if enter(dungeon) {
		t.Error("同じ地名のまま入り直したのに回復した")
	}
	enter(other)
	if !enter(dungeon) {
		t.Error("一度外に出てから入ったのに回復しない")
	}
}
