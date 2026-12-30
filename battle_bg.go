package main

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
)

// 戦闘背景の決め方:
//
//  1. ボス戦で、bossBattleBgにそのボスの専用背景がある → それを使う
//  2. なければ、戦闘が始まったマップの「戦闘背景」("battlebg"プロパティ)を使う
//
// 戦闘背景は、どのマップでも必ず選ぶ(map_check.goが確かめる)。背景は「景色の種類」
// ごとに1枚用意し、似た場所のマップでは同じ名前を指定して使い回す(例: 学校の中の
// マップはどれも"school")。画像は assets/images/battle/bg/<名前>.png に、等倍
// (480×270)で置く。画面にはpixelArtScale倍で描く。

// bossBattleBg は専用の戦闘背景を持つボス(ボス番号。boss_NのN)と、その
// 背景の名前。話の区切りになる大事なボスだけ書く。書いていないボスは、
// いるマップの背景を使う。
//
//	例: 4: "boss_final",  → assets/images/battle/bg/boss_final.png
var bossBattleBg = map[int]string{}

// mapBattleBgKey はマップ全体のカスタムプロパティ"battlebg"の値を返す。
// (Tiledのマッププロパティで、このマップで起きる戦闘の背景を名前で指定する。
// 例: "school")
func (m TiledMap) mapBattleBgKey() (string, bool) { return m.stringProp("battlebg") }

func battleBgImagePath(key string) string {
	return fmt.Sprintf("assets/images/battle/bg/%s.png", key)
}

// bossBattleBgKey はボス(BossImgs等の添字idx)の専用背景の名前を返す。
func bossBattleBgKey(idx int) (string, bool) {
	key, ok := bossBattleBg[idx+1]
	return key, ok && key != ""
}

// battleBgKey はmapPathのマップで起きる、enemyTypeの戦闘の背景の名前を返す
// (無ければ"")。
func battleBgKey(mapPath, enemyType string) string {
	if idx, ok := bossIndexFromEnemyType(enemyType); ok {
		if key, ok := bossBattleBgKey(idx); ok {
			return key
		}
	}
	if tmap, ok := peekTiledMap(mapPath); ok {
		if key, ok := tmap.mapBattleBgKey(); ok {
			return key
		}
	}
	return ""
}

// mapBattleBgKeys はmapPathのマップにいる間に使う背景の名前(ザコ戦と、まだ
// 倒していないボスの専用背景)を返す。
func (g *Game) mapBattleBgKeys(tmap TiledMap) []string {
	var keys []string
	if key, ok := tmap.mapBattleBgKey(); ok {
		keys = append(keys, key)
	}
	for _, idx := range g.mapBossIndices(tmap) {
		if key, ok := bossBattleBgKey(idx); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

// prepareBattleBgs はkeysの背景のうち、まだのものを優先度prioで裏で
// デコードし始め、全部終わって(成功・失敗どちらでも)いるかを返す。
func (g *Game) prepareBattleBgs(keys []string, prio int) bool {
	ready := true
	for _, key := range keys {
		path := battleBgImagePath(key)
		if g.battleBgImgs[key] != nil || g.asyncImageFailed[path] {
			continue
		}
		ready = false
		if g.asyncImagePending[path] {
			assetStore.request(path, prio)
			continue
		}
		g.decodeImageAsync(path, prio, func(img *ebiten.Image) {
			if g.battleBgImgs == nil {
				g.battleBgImgs = map[string]*ebiten.Image{}
			}
			g.battleBgImgs[key] = img
		}, nil)
	}
	return ready
}

// battleBgImage はこの戦闘で描く背景を返す。画像を読めなければnil。
func (s *BattleScene) battleBgImage() *ebiten.Image {
	return s.game.battleBgImgs[battleBgKey(s.originMap, s.enemyType)]
}

// readyToReveal は、背景の画像がそろったか。ふつうはロード地点やボス戦の開始前に読み込み
// 済みで、まだのとき(お試しモードの最初の戦闘など)だけ、暗転したまま待つ。
func (s *BattleScene) readyToReveal() bool {
	key := battleBgKey(s.originMap, s.enemyType)
	return key == "" || s.game.prepareBattleBgs([]string{key}, prioUrgent)
}
