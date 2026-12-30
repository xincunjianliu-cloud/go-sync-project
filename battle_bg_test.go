package main

import (
	"testing"
	"time"
)

// useBattleBgMaps は、テストの間だけ、戦闘背景がkeysの値のマップを、keysの名前で置く。
func useBattleBgMaps(t *testing.T, keys map[string]string) {
	t.Helper()
	tiledMapCacheMu.Lock()
	defer tiledMapCacheMu.Unlock()
	for path, key := range keys {
		tiledMapCache[path] = TiledMap{Properties: []TiledProperty{{Name: "battlebg", Value: key}}}
	}
	t.Cleanup(func() {
		tiledMapCacheMu.Lock()
		defer tiledMapCacheMu.Unlock()
		for path := range keys {
			delete(tiledMapCache, path)
		}
	})
}

// 戦闘背景は「ボスの専用背景 → マップの戦闘背景」の順で決まること。
func TestBattleBgPathOrder(t *testing.T) {
	const mapPath = "test/with_bg.tmj"
	useBattleBgMaps(t, map[string]string{mapPath: "school"})
	saved := bossBattleBg
	bossBattleBg = map[int]string{2: "boss_special"}
	t.Cleanup(func() { bossBattleBg = saved })

	cases := []struct {
		mapPath, enemyType, want string
	}{
		{mapPath, "enemy", battleBgImagePath("school")},
		{mapPath, "boss_1", battleBgImagePath("school")},       // 専用背景なし → マップの背景
		{mapPath, "boss_2", battleBgImagePath("boss_special")}, // 専用背景が優先
		{"test/not_loaded.tmj", "enemy", ""},
	}
	for _, c := range cases {
		if got := battleBgPath(c.mapPath, c.enemyType); got != c.want {
			t.Errorf("battleBgPath(%q, %q) = %q, want %q", c.mapPath, c.enemyType, got, c.want)
		}
	}
}

// 背景の画像が届くまで、戦闘の画面を明けない。画像が無いときは、待ち続けない。
func TestBattleWaitsForItsBackground(t *testing.T) {
	const good, missing = "test/good_bg.tmj", "test/missing_bg.tmj"
	useEmptyImageCache(t)
	useBattleBgMaps(t, map[string]string{good: "school", missing: "no_such_picture"})
	for mapPath, hasImage := range map[string]bool{good: true, missing: false} {
		s := &BattleScene{bgPath: battleBgPath(mapPath, "enemy")}
		if s.readyToReveal() {
			t.Errorf("%s: 画像を待たずに明けた", mapPath)
		}
		for range 1000 {
			if gameImages.pump(); s.readyToReveal() {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if !s.readyToReveal() || (gameImages.get(s.bgPath) != nil) != hasImage {
			t.Errorf("%s: 明けたか %v, 画像 %v", mapPath, s.readyToReveal(), gameImages.get(s.bgPath))
		}
	}
}
