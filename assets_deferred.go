package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// assetTier はタイトル画面の裏で読み込む画像の段階。どのファイルかではなく
// 「どの画面で使うか」で分ける。段階は小さい順に読み込み、各画面は自分が
// 必要な段階が終わった時点で先へ進める（例: 「はじめから」はフィールド段階
// だけ待てばよく、戦闘やボスの画像の読み込みは歩いている間に続く）。
// 新しい画像を追加するときは、使う画面に合わせて段階を選ぶこと。
type assetTier int

const (
	// assetTierField はフィールドを歩く・会話する・メニューを開くのに
	// 必要なもの（最初のマップのタイルセット、立ち絵、メニュー画面など）。
	assetTierField assetTier = iota
	// assetTierBattle は戦闘で使うもの（敵・ボス・戦闘UI）。
	assetTierBattle
	// assetTierRest は今すぐには使わないもの（他のマップのタイルセット）。
	// 間に合わなくても、そのマップに入るときに個別に読み込まれる。
	assetTierRest
	assetTierCount
)

// deferredAsset はバックグラウンドで読み込む画像1枚。起動を速くするため、タイトル
// 画面の表示に不要な画像は、ボスの画像と会話の背景のほかすべてここから読み込む。
type deferredAsset struct {
	path string
	tier assetTier
	// slot は画像を入れるGameのフィールド。nilならgameImagesに置く。
	slot **ebiten.Image
	// optional は読み込めなくてもゲーム全体の読み込みエラーにしないもの。
	optional bool
}

type heavyMsgKind int

const (
	heavyMsgImage heavyMsgKind = iota
	heavyMsgTotals
	heavyMsgTierDone
)

// decodedHeavyAsset はバックグラウンドgoroutineからUpdate()側へ結果を渡すための
// メッセージ。画像デコードまではgoroutine側で行い、ebiten.Imageの生成
// (GPUテクスチャ確保)は必ずUpdate()を呼ぶメインゴルーチン側で行う
// (Ebitengineのグラフィックス関連APIはメインゴルーチン以外からの呼び出しが
// 保証されていないため)。
type decodedHeavyAsset struct {
	kind   heavyMsgKind
	tier   assetTier
	totals [assetTierCount]int
	asset  deferredAsset
	img    image.Image // optionalな画像を読めなければnil
	err    error
	label  string
}

// loadHeavyAssetsAsync はタイトル画面表示後にバックグラウンドで実行され、
// フィールド・戦闘・メニューなど、タイトル画面自体には不要な画像とデータを
// 段階(assetTier)の順に読み込む。各段階が終わるたびにheavyMsgTierDoneを送り、
// 全部終わる(またはエラーで中断する)とg.heavyDecodedを閉じる。
func (g *Game) loadHeavyAssetsAsync() {
	defer close(g.heavyDecoded)

	// 画像のダウンロードは、マップやセリフデータの解析と並行して先に
	// 始めておく（段階ごとの優先度つきで、フィールド用が先に届く）。
	assets := g.deferredAssets()
	for _, a := range assets {
		assetStore.request(a.path, prioTierBase+int(a.tier))
	}

	if err := BuildObjectiveAndMapIndex(); err != nil {
		g.heavyDecoded <- decodedHeavyAsset{err: err, label: "目的地インデックスの構築"}
		return
	}
	g.UpdateObjective()

	LoadDialogues("assets/dialogues")

	tilesets := mapTilesetAssets()
	for _, a := range tilesets {
		assetStore.request(a.path, prioTierBase+int(a.tier))
	}
	assetStore.request(fieldPlayerConfigPath, prioTierBase+int(assetTierField))

	var byTier [assetTierCount][]deferredAsset
	var totals [assetTierCount]int
	for _, a := range append(assets, tilesets...) {
		byTier[a.tier] = append(byTier[a.tier], a)
		totals[a.tier]++
	}
	g.heavyDecoded <- decodedHeavyAsset{kind: heavyMsgTotals, totals: totals}

	for tier := range assetTierCount {
		for _, a := range byTier[tier] {
			img, err := decodeAssetImage(a.path)
			if a.optional {
				err = nil
			}
			g.heavyDecoded <- decodedHeavyAsset{kind: heavyMsgImage, tier: tier, asset: a, img: img, err: err, label: a.path}
			yieldToBrowser()
		}
		g.heavyDecoded <- decodedHeavyAsset{kind: heavyMsgTierDone, tier: tier}
	}
}

// mapTilesetAssets はBuildObjectiveAndMapIndexが見つけた全マップの
// タイルセット画像を、先に読んでおくための一覧を返す。これが無いと、
// 初めて入るマップのタイルセット画像をドア移動やロードの瞬間に同期デコード
// することになり、画面が固まる。最初のマップのものはフィールド段階、それ以外は
// 後回しの段階にする。読み込めなくても、そのマップに入った時点でNewRoomSceneが
// 改めて読み込み、エラーを出す。
func mapTilesetAssets() []deferredAsset {
	seen := map[string]bool{}
	var out []deferredAsset
	// 複数のマップが同じ画像を使うので、最初のマップを先に見てフィールド段階に入れる。
	for _, mapPath := range append([]string{startMapPath}, allMapPaths...) {
		tmap, err := loadTiledMap(mapPath)
		if err != nil {
			continue
		}
		tier := assetTierRest
		if mapPath == startMapPath {
			tier = assetTierField
		}
		for _, p := range mapTilesetImagePaths(tmap) {
			if !seen[p] {
				seen[p] = true
				out = append(out, deferredAsset{path: p, tier: tier, optional: true})
			}
		}
	}
	return out
}

// heavyPumpFrameBudget は1フレームのうちpumpHeavyAssetsがGPUテクスチャ
// 生成に使ってよい時間。溜まった画像を1フレームで全部処理すると、
// その1フレームが長引いてLoading表示やタイトル画面がカクつく。
const heavyPumpFrameBudget = 6 * time.Millisecond

// pumpHeavyAssets はUpdate()から毎フレーム呼ばれ、バックグラウンドで
// デコード済みの画像をebiten.Imageへ変換してGameへ反映する。
// チャンネルに溜まっている分をheavyPumpFrameBudgetの範囲で処理し、
// 送信側(loadHeavyAssetsAsync)がネットワーク待ちで詰まっている間は
// defaultに抜けてブロックしない。
func (g *Game) pumpHeavyAssets() {
	if g.heavyAssetsReady || g.heavyDecoded == nil {
		return
	}
	start := time.Now()
	for time.Since(start) < heavyPumpFrameBudget {
		select {
		case item, ok := <-g.heavyDecoded:
			if !ok {
				g.finishHeavyAssets()
				return
			}
			g.applyHeavyMsg(item)
		default:
			return
		}
	}
}

func (g *Game) applyHeavyMsg(item decodedHeavyAsset) {
	switch item.kind {
	case heavyMsgTotals:
		g.heavyTierTotal = item.totals
	case heavyMsgTierDone:
		g.heavyTierReady[item.tier] = true
		g.onTierReady(item.tier)
	default:
		g.heavyTierDone[item.tier]++
		if item.err != nil {
			if g.heavyAssetsErr == nil {
				g.heavyAssetsErr = fmt.Errorf("%sに失敗しました: %w", item.label, item.err)
			}
			return
		}
		switch {
		case item.img == nil:
		case item.asset.slot != nil:
			*item.asset.slot = ebiten.NewImageFromImage(item.img)
		default:
			gameImages.put(item.asset.path, item.img)
		}
	}
}

// finishHeavyAssets は読み込み用goroutineが終わった(全段階完了、または
// エラーで中断した)ときに呼ばれる。中断した場合も待っている画面が
// 永久に止まらないよう、全段階を完了扱いにする（エラーはheavyAssetsErrで
// 呼び出し側が判断する）。
func (g *Game) finishHeavyAssets() {
	g.heavyAssetsReady = true
	for t := range assetTierCount {
		if !g.heavyTierReady[t] {
			g.heavyTierReady[t] = true
			g.onTierReady(t)
		}
	}
}

// onTierReady は段階の読み込みが終わったときに、その段階の後で使い始める
// 音をバックグラウンドで先に準備しておく。
func (g *Game) onTierReady(tier assetTier) {
	switch tier {
	case assetTierField:
		// 「はじめから」で最初に流れる曲。
		if tmap, err := loadTiledMap(startMapPath); err == nil {
			g.Audio.Prewarm(prioSoon, mapBGMPath(tmap))
		}
	case assetTierBattle:
		// 最初の戦闘開始・勝利で待ちが出ないように。
		g.Audio.Prewarm(prioTierBase+int(assetTierRest), bgmBattleNormal, bgmVictoryIntro, bgmVictoryLoop, bgmGameOver)
	case assetTierRest:
		// まだ用意していないボスの画像も、ほかが全部終わった後に読んでおく。
		all := make([]int, bossCount)
		for i := range all {
			all[i] = i
		}
		prepareBossImages(all, prioAudioPrefetch)
	}
}

// battlerImagePaths は敵1体の戦闘の絵・行動順のアイコン・大きいアイコンの場所。
func battlerImagePaths(evType, name string) [3]string {
	base := "assets/images/battle/enemies/" + name
	if strings.HasPrefix(evType, "boss_") {
		base = "assets/images/battle/bosses/" + evType
	}
	return [3]string{base + ".png", base + "_icon.png", base + "_icon_large.png"}
}

// bossImagePaths はボス(0から数えた番号idx)の戦闘で使う画像(専用の戦闘背景が
// あればそれも)の場所。
func bossImagePaths(idx int) []string {
	evType := fmt.Sprintf("boss_%d", idx+1)
	images := battlerImagePaths(evType, "")
	paths := images[:]
	if key, ok := bossBattleBgKey(idx); ok {
		paths = append(paths, battleBgImagePath(key))
	}
	return paths
}

// prepareBossImages はbossesのボスの画像の、gameImages.prepare。ボスの画像は段階
// 読み込みに入れず、そのボスがいるマップのロード地点や、ボス戦が始まる会話の開始
// 時点で、ボスごとに読み込む。こうしておくと、ボスを増やしてもロード地点の待ちは
// そのマップにいるボスの分しか増えない。
func prepareBossImages(bosses []int, prio int) bool {
	ready := true
	for _, idx := range bosses {
		ready = gameImages.prepare(prio, bossImagePaths(idx)...) && ready
	}
	return ready
}

// prewarmSE は全効果音をバックグラウンドで先にデコードしておく。
// タイトル画面が出た直後に呼ぶ（カーソル移動や決定の音が最初から鳴るように）。
func (g *Game) prewarmSE() {
	paths := make([]string, 0, len(seByKey))
	for _, p := range seByKey {
		paths = append(paths, p)
	}
	g.Audio.Prewarm(prioSoon, paths...)
}

// deferredAssets はバックグラウンドで読み込む画像の一覧(タイルセットのほか)を返す。
// ボスの画像は入れず、ボスごとに必要になった時点で読み込む(prepareBossImages)。
func (g *Game) deferredAssets() []deferredAsset {
	var list []deferredAsset
	tier := assetTierField
	add := func(path string, slot **ebiten.Image) {
		list = append(list, deferredAsset{path: path, tier: tier, slot: slot})
	}

	// ---- フィールド段階: 歩く・会話・メニュー ----
	add("assets/images/field/characters/player_walk.png", &g.SpriteSheet)
	for i := range g.BossSpriteSheets {
		add(fmt.Sprintf("assets/images/field/characters/boss_field_%d.png", i+1), &g.BossSpriteSheets[i])
	}
	add("assets/images/field/ui/map_name_banner.png", &g.MapNameBannerImg)
	add("assets/images/talk/window.png", &g.WindowImg)
	add("assets/images/talk/log_entry_box.png", &g.LogEntryImg)
	add("assets/images/field/ui/examine_prompt.png", &g.ExamineIconImg)
	add("assets/images/menu/ui/minimap_player.png", &g.MinimapPlayerIconImg)
	add("assets/images/menu/ui/minimap_objective.png", &g.MinimapObjectiveIconImg)
	add("assets/images/field/objects/chest.png", &g.ChestImg)
	add("assets/images/field/objects/key_chest.png", &g.KeyChestImg)
	add("assets/images/field/objects/locked_wall.png", &g.LockedWallImg)
	add("assets/images/field/objects/lever.png", &g.LeverImg)
	add("assets/images/field/objects/push_block.png", &g.BlockImg)
	add("assets/images/field/objects/push_block_spot.png", &g.BlockSpotImg)
	add("assets/images/field/objects/block_door.png", &g.BlockDoorImg)

	for _, name := range slices.Concat(BossNames[:], PlayerNames[:]) {
		_, portrait := charaImagePaths(name)
		add(portrait, nil)
	}

	add("assets/images/menu/ui/menu_bg.png", &g.MenuBgImg)
	add("assets/images/menu/ui/caster_mark.png", &g.MenuCasterMarkImg)
	add("assets/images/menu/ui/caster_select.png", &g.MenuCasterSelectImg)
	add("assets/images/menu/ui/skill_lock.png", &g.SkillLockImg)
	for i := range partySize {
		add(fmt.Sprintf("assets/images/menu/party/player_icon_%d.png", i+1), &g.PartyIconImgs[i])
	}
	for i := range partySize {
		add(fmt.Sprintf("assets/images/menu/party/player_status_%d.png", i+1), &g.StatusPortraitImgs[i])
	}
	add("assets/images/menu/ui/save_slot_selected.png", &g.SaveThumbFrameSelImg)
	add("assets/images/menu/ui/save_slot.png", &g.SaveThumbFrameImg)

	// ---- 戦闘段階 ----
	tier = assetTierBattle
	for _, enemy := range EnemyDatabase {
		for _, p := range battlerImagePaths("enemy", enemy.Name) {
			add(p, nil)
		}
	}
	for i := range partySize {
		add(fmt.Sprintf("assets/images/battle/players/player_attack_%d.png", i+1), &g.PlayerAttackSprites[i])
	}
	for i := range partySize {
		add(fmt.Sprintf("assets/images/battle/timeline/timeline_p%d.png", i+1), &g.TimelineIcons[i])
		add(fmt.Sprintf("assets/images/battle/timeline/timeline_p%d_large.png", i+1), &g.TimelineIconsLarge[i])
	}
	add("assets/images/battle/timeline/timeline_bar.png", &g.TimelineBarImg)
	add("assets/images/battle/ui/gauge.png", &g.GaugeImg)
	add("assets/images/battle/timeline/goal.png", &g.GoalImg)
	add("assets/images/battle/timeline/timeline_bar_vertical.png", &g.TimelineBarVertImg)
	for stat, tag := range [statKindCount]string{StatAtk: "atk", StatMat: "mat", StatDef: "def", StatMdf: "mdf"} {
		add(fmt.Sprintf("assets/images/battle/stat_icons/stat_%s_up.png", tag), &g.StatIconUpImgs[stat])
		add(fmt.Sprintf("assets/images/battle/stat_icons/stat_%s_down.png", tag), &g.StatIconDownImgs[stat])
	}
	add("assets/images/battle/ui/name_normal.png", &g.NameImg)
	add("assets/images/battle/ui/name_myturn.png", &g.NameMyTurnImg)
	add("assets/images/battle/ui/name_dead.png", &g.NameDeadImg)

	return list
}
