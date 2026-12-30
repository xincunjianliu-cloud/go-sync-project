package main

import (
	"fmt"
	"strings"
)

// 先読み(prefetch)は「もうすぐ使いそう」と分かった時点で、取得だけを
// 低めの優先度で始めておく仕組み。実際に使う瞬間には手元にあるので、
// ネットワーク待ちの暗転や、会話中の一瞬の固まりが起きにくくなる。
// 対象を決めるのはファイル名ではなくゲームの状況(隣のマップ、これから
// 始まる会話)なので、素材を差し替えても作り直しはいらない。

// prefetchAroundMap はマップに入るときに呼ばれ、このマップから行ける
// 隣のマップのBGMと、このマップにいるボスとの戦闘BGMのmp3を先に取得しておく。
// （デコードは実際に流すときに行う。mp3のままならメモリをあまり使わない）
func (g *Game) prefetchAroundMap(mapPath string, tmap TiledMap) {
	if g.Audio == nil {
		return
	}
	var paths []string
	for _, door := range mapConnectionGraph[mapPath] {
		next, err := loadTiledMap(door.ToMap)
		if err != nil {
			continue
		}
		paths = append(paths, mapBGMPath(next))
	}
	paths = append(paths, g.mapBossBGMs(tmap)...)
	g.Audio.PrefetchBGM(paths...)
}

// mapBossBGMs はマップにいる、まだ倒していないボスとの戦闘BGMを返す。
func (g *Game) mapBossBGMs(tmap TiledMap) []string {
	var paths []string
	for _, idx := range g.mapBossIndices(tmap) {
		paths = append(paths, bossBattleBGM(fmt.Sprintf("boss_%d", idx+1)))
	}
	return paths
}

// mapBossIndices はマップにいる、まだ倒していないボス(0から数えた番号)を返す。
func (g *Game) mapBossIndices(tmap TiledMap) []int {
	var out []int
	for _, p := range eventObjects(tmap.Layers) {
		if bossID, ok := g.standingBoss(p); ok {
			out = append(out, bossID-1)
		}
	}
	return out
}

// mapBGMPath はマップで流すBGMのパスを返す(NewRoomSceneと同じ決め方)。
func mapBGMPath(tmap TiledMap) string {
	key, _ := tmap.mapBGMKey()
	if p, ok := bgmByKey[key]; ok {
		return p
	}
	return bgmField1
}

// prefetchDialogueAssets は会話が始まるときに呼ばれ、登場する話者の立ち絵・
// 背景画像と、会話中に切り替えるBGMを裏でデコードしておく(BGMはPLAY_BGMの
// 瞬間にデコードを始めると、終わるまで無音の間が空く)。会話の最後にボス戦が
// 始まる場合は、ボス戦の曲とボスの画像も用意しておく(戦闘開始の暗転が延びない
// ように)。エンディングの曲とスタッフロールも同じ。立ち絵は会話中に初めて表示
// する瞬間に必要になる(GetCharaImage)ので、先に用意できていればその瞬間の
// 引っかかりがなくなる。
func (g *Game) prefetchDialogueAssets(bd BossDialogue) {
	seen := map[string]bool{}
	var bgm []string
	for _, cmd := range bd.Commands {
		if cmd.Speaker == systemSpeaker {
			switch {
			case strings.HasPrefix(cmd.Text, cmdPlayBGMPrefix):
				if p, ok := bgmByKey[strings.TrimPrefix(cmd.Text, cmdPlayBGMPrefix)]; ok {
					bgm = append(bgm, p)
				}
			case strings.HasPrefix(cmd.Text, cmdSetBackgroundPrefix):
				gameImages.prepare(prioSoon, backgroundImagePath(strings.TrimPrefix(cmd.Text, cmdSetBackgroundPrefix)))
			case strings.HasPrefix(cmd.Text, cmdStartBattlePrefix):
				evType := strings.TrimPrefix(cmd.Text, cmdStartBattlePrefix)
				g.Audio.Prewarm(prioSoon, bossBattleBGM(evType))
				if idx, ok := bossIndexFromEnemyType(evType); ok {
					prepareBossImages([]int{idx}, prioSoon)
				}
			case cmd.Text == cmdStartEnding:
				g.Audio.Prewarm(prioSoon, bgmEnding)
				assetStore.request(creditsPath, prioSoon)
			}
			continue
		}
		if cmd.Speaker == "" || seen[cmd.Speaker] {
			continue
		}
		seen[cmd.Speaker] = true
		prepareSpeaker(cmd.Speaker)
	}
	gameImages.prepare(prioSoon, backgroundImagePath(bd.Background))
	g.Audio.Prewarm(prioSoon, bgm...)
}

// prepareSpeaker は話者の立ち絵を裏で読み始める。GetCharaImageと同じく表情差分
// シートを優先し、シートが無いと分かったときだけ単一の立ち絵を用意する。
func prepareSpeaker(speaker string) {
	sheet, base := charaImagePaths(speaker)
	gameImages.prepareOr(sheet, prioSoon, func() { gameImages.prepare(prioSoon, base) })
}

// bossBattleBGM はボス戦(evTypeは"boss_N")の曲を返す(NewBattleSceneと同じ決め方)。
func bossBattleBGM(evType string) string {
	if evType == lastBossEventType {
		return bgmBattleLastBoss
	}
	return bgmBattleBoss
}
