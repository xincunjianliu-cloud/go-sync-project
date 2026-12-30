package main

import "fmt"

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

// bossBattleBgKey はボス(0から数えた番号idx)の専用背景の名前を返す。
func bossBattleBgKey(idx int) (string, bool) {
	key, ok := bossBattleBg[idx+1]
	return key, ok && key != ""
}

// battleBgPath はmapPathのマップで起きる、enemyTypeの戦闘の背景の画像の場所を返す
// (無ければ"")。
func battleBgPath(mapPath, enemyType string) string {
	if idx, ok := bossIndexFromEnemyType(enemyType); ok {
		if key, ok := bossBattleBgKey(idx); ok {
			return battleBgImagePath(key)
		}
	}
	if tmap, ok := peekTiledMap(mapPath); ok {
		if key, ok := tmap.mapBattleBgKey(); ok {
			return battleBgImagePath(key)
		}
	}
	return ""
}

// readyToReveal は、背景の画像がそろったか。ふつうはロード地点やボス戦の開始前に読み込み
// 済みで、まだのとき(お試しモードの最初の戦闘など)だけ、暗転したまま待つ。
func (s *BattleScene) readyToReveal() bool {
	return gameImages.prepare(prioUrgent, s.bgPath)
}
