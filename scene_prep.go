package main

// 画面切り替えの流れ（すべての遷移で共通）:
//
//  1. 暗転を始めると同時に、次の画面に必要なもの(scenePrep)の準備を始める。
//  2. 暗転しきったら、準備が終わるまで暗いまま待つ。
//  3. 準備ができたら次の画面を組み立て、BGMのデコードを待って画面を明ける。
//
// Loading表示を出すのは「ロード地点」(scenePrep.loadPoint)だけ:
//   - はじめから／つづきから(セーブデータのロード)
//   - 別のマップ(.tmj)へ移るとき
//
// ロード地点では、そのマップで遊び終えるまでに使うもの(段階読み込みの画像の全部、
// タイルセット、戦闘背景、マップ・戦闘・勝利・ボス戦のBGM、全部の効果音)をすべて
// そろえてから画面を明ける。準備が済んでいても毎回Loadingを出し、loadPointMinTicksは表示して
// 区切りとして見せる。それ以外の切り替え(同じマップ内の移動、戦闘、メニュー
// など)ではLoadingを出さない。ロード地点でそろえてあるので、ふつうは待ちも
// 起きない。万一待ちが起きたら、暗転のまま黙って待つ。
//
// さらに「もうすぐ使う」と分かった時点(ドアに近づいた、ボスとの会話が
// 始まった)で準備を先に始めておくので、ロード地点の待ちも短くなる。

// scenePrep は次の画面を見せる前にそろえておくもの。
type scenePrep struct {
	// tier はこの段階(assetTier)までの画像の読み込み完了を待つ。
	tier assetTier
	// mapPath はフィールド画面へ切り替えるときの行き先のマップ。そのマップの
	// タイルセット画像(複数あれば全部)を先に読んでおく。
	mapPath string
	// loadPoint ならロード地点として扱う。Loadingを出し、mapPathのマップで
	// 使うBGM(loadPointBGM)と、そのマップにいるボスの画像もそろえる。
	loadPoint bool
	// bosses はそろえておくボスの画像(0から数えたボスの番号)。ボスの画像は
	// 段階読み込みに入れず、ボスごとに必要になった時点で読み込む。
	bosses []int
}

// loadPointMinTicks はロード地点でLoadingを表示し続ける最短のフレーム数
// (0.6秒)。準備が一瞬で終わっても、毎回同じ間で区切りを見せる。
const loadPointMinTicks = 36

// scenePrepReady はprepの準備が終わっているかを返す。まだ始めていない準備が
// あれば(段階の読み込みが終わってマップが分かった時点など)ここで始める。
// ボスの画像は段階に入っていないので、段階の読み込みを待っている間も
// 並行して進める。
func (g *Game) scenePrepReady(prep scenePrep) bool {
	ready := prepareBossImages(prep.bosses, prioUrgent)
	if prep.mapPath == "" {
		return g.assetTierReady(prep.tier) && ready
	}
	// マップはフィールド段階の読み込みで全部パース済みになるので、
	// キャッシュだけを見る(メインゴルーチンで取得を待たない)。無ければ
	// NewRoomSceneがその場で読み込み、エラーを出す。
	tmap, ok := peekTiledMap(prep.mapPath)
	if ok && prep.loadPoint && !prepareBossImages(g.mapBossIndices(tmap), prioUrgent) {
		ready = false
	}
	if !g.assetTierReady(prep.tier) {
		return false
	}
	if !ok {
		return ready
	}
	images := mapTilesetImagePaths(tmap)
	if prep.loadPoint {
		images = append(images, battleBgPath(prep.mapPath, "enemy"))
	}
	// タイルセットを読めなければ、NewRoomSceneがその場で読み直してエラーを出す。
	if !gameImages.prepare(prioUrgent, images...) {
		ready = false
	}
	if prep.loadPoint {
		bgm := g.loadPointBGM(tmap)
		g.Audio.PinBGM(bgm)
		if !g.prepareSounds(bgm) || !g.prepareSounds(allSEPaths()) {
			ready = false
		}
		// 先読みの途中の画像も終わらせて、遊んでいる間にデコードが走らないようにする。
		ready = ready && len(gameImages.pending) == 0
	}
	return ready
}

// loadPointBGM はロード地点でそろえておく曲を返す。そのマップの曲と、
// そのマップで起きる戦闘(ザコ戦・勝利・まだ倒していないボス戦)の曲。
func (g *Game) loadPointBGM(tmap TiledMap) []string {
	paths := []string{bgmBattleNormal, bgmVictoryIntro, bgmVictoryLoop, mapBGMPath(tmap)}
	return append(paths, g.mapBossBGMs(tmap)...)
}

// prepareSounds はpathsの曲・効果音のうちまだのものを用意し始め、全部終わって
// (成功・失敗どちらでも)いるかを返す。
func (g *Game) prepareSounds(paths []string) bool {
	if g.Audio == nil {
		return true
	}
	ready := true
	for _, p := range paths {
		if !g.Audio.settled(p) {
			g.Audio.Prewarm(prioUrgent, p)
			ready = false
		}
	}
	return ready
}

// ChangeSceneToMap は同じマップの中でフィールド画面を切り替える(ロード地点
// ではないのでLoadingは出さない)。フィールド段階の読み込みと、そのマップの
// タイルセット画像がまだなら、暗転中にそろえてから組み立てる。
func (g *Game) ChangeSceneToMap(mapPath string, build func() Scene, durationSeconds float64) {
	g.ChangeScenePrepared(scenePrep{tier: assetTierField, mapPath: mapPath}, build, durationSeconds)
}

// ChangeSceneAtLoadPoint はロード地点(はじめから・つづきから・別のマップへの
// 移動)としてマップ(mapPath)のフィールド画面へ切り替える。Loadingを出し、
// そのマップで使う画像と曲をすべてそろえてから画面を明ける。
func (g *Game) ChangeSceneAtLoadPoint(mapPath string, build func() Scene, durationSeconds float64) {
	g.ChangeScenePrepared(scenePrep{tier: assetTierRest, mapPath: mapPath, loadPoint: true}, build, durationSeconds)
}

// prepareMap はマップに行きそうだと分かった時点(ドアに近づいたなど)で呼び、
// そのマップのタイルセット・BGM・ボスの画像・戦闘背景を先に準備しておく
// (ボス戦の曲は取得だけ)。実際に移動するときのロード地点の待ちが短くなる。
func (g *Game) prepareMap(mapPath string) {
	tmap, ok := peekTiledMap(mapPath)
	if !ok {
		return
	}
	gameImages.prepare(prioSoon, append(mapTilesetImagePaths(tmap), battleBgPath(mapPath, "enemy"))...)
	g.Audio.Prewarm(prioSoon, mapBGMPath(tmap))
	prepareBossImages(g.mapBossIndices(tmap), prioSoon)
	g.Audio.PrefetchBGM(g.mapBossBGMs(tmap)...)
}

// ChangeSceneToBossBattle はボス戦(evTypeは"boss_N")へ切り替える。戦闘段階の
// 画像とそのボスの画像がそろってから組み立てる(ふつうはロード地点か会話の
// 開始時点でそろっている)。
func (g *Game) ChangeSceneToBossBattle(evType string, build func() Scene, durationSeconds float64) {
	prep := scenePrep{tier: assetTierBattle}
	if idx, ok := bossIndexFromEnemyType(evType); ok {
		prep.bosses = []int{idx}
	}
	g.ChangeScenePrepared(prep, build, durationSeconds)
}
