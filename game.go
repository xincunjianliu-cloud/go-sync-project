package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	gameWidth  = 960
	gameHeight = 540
)

const maxPlayerLevel = 50

type Scene interface {
	Update(dt float64) Scene
	Draw(screen *ebiten.Image)
}

var PlayerNames = [partySize]string{
	"史郎",
	"いのり",
	"慎二",
	"凛葉",
}

var BossNames = [4]string{
	"花子さん",
	"人体模型",
	"ボス3",
	"ボス4",
}

type Game struct {
	fontSource   *text.GoTextFaceSource
	currentScene Scene

	PlayerHP             [4]int
	PlayerMaxHP          [4]int
	PlayerMP             [4]int
	PlayerMaxMP          [4]int
	PlayerAtk            [4]int
	PlayerMagicAtk       [4]int
	PlayerDef            [4]int
	PlayerMagicDef       [4]int
	PlayerSpd            [4]int
	PlayerLuck           [4]int
	PlayerSP             [4]int
	PlayerSkillLv        [4][8]int
	PlayerLv             [4]int
	PlayerEXP            [4]int
	PlayerNextEXP        [4]int
	PlayerAttackSprites  [4]*ebiten.Image
	CommandIcons         [4]*ebiten.Image
	CommandIconsSelected [4]*ebiten.Image
	RewindIconImg        *ebiten.Image
	ItemButtonImg        *ebiten.Image
	TimelineIcons        [4]*ebiten.Image
	TimelineIconsLarge   [4]*ebiten.Image
	SkillPanelImg        *ebiten.Image
	MapNameBannerImg     *ebiten.Image

	BossDefeatedFlags  [4]bool
	EnemyImgs          map[string]*ebiten.Image
	EnemyIconImgs      map[string]*ebiten.Image
	EnemyIconLargeImgs map[string]*ebiten.Image
	SpriteSheet        *ebiten.Image
	BossSpriteSheets   [4]*ebiten.Image
	BossImgs           [4]*ebiten.Image
	BossIconImgs       [4]*ebiten.Image
	BossIconLargeImgs  [4]*ebiten.Image
	fadeAlpha          float64
	fadeMode           int
	fadeSpeed          float64
	pendingScene       Scene
	// pendingBuild はChangeSceneWhenReadyで、画像の読み込み完了を待ってから
	// 遷移先シーンを組み立てる場合の組み立て処理(暗転中に呼ばれる)。
	pendingBuild    func() Scene
	pendingDuration float64

	GoalImg  *ebiten.Image
	GaugeImg *ebiten.Image

	BattleBgImg *ebiten.Image
	// battleBgImgs は戦闘背景(assets/images/battle/bg/<名前>.png)の
	// キャッシュ。マップの"battlebg"とbossBattleBgで指定された名前で引く
	// (battle_bg.go)。
	battleBgImgs map[string]*ebiten.Image

	NameImg       *ebiten.Image
	NameMyTurnImg *ebiten.Image
	NameDeadImg   *ebiten.Image

	// StatIconUpImgs/StatIconDownImgs are the battle HUD's per-stat buff/debuff
	// icons, indexed by StatKind (StatAtk, StatMat, StatDef, StatMdf, StatLuk).
	StatIconUpImgs   [5]*ebiten.Image
	StatIconDownImgs [5]*ebiten.Image

	TimelineBarImg     *ebiten.Image
	TimelineBarVertImg *ebiten.Image

	WindowImg *ebiten.Image
	// CharaImgs は立ち絵画像のキャッシュ。基本形は表示名そのものをキーに
	// 持ち(プレイヤー・ボスは起動時に先読み済み)、表情差分は
	// "表示名\x00表情キー" の形でキーを作り、初めて必要になった時点で
	// GetCharaImage が遅延読み込みしてキャッシュする。
	CharaImgs map[string]*ebiten.Image
	// charaSlugs は表示名から立ち絵ファイル名の接頭辞への対応表
	// (例: ボス1の表示名 -> "boss1")。無い場合は表示名をそのまま
	// ファイル名として使う(NPCの立ち絵をassets/images/common/に
	// 置くだけで使えるようにするため)。
	charaSlugs map[string]string
	// charaImgMissing は存在しない立ち絵パスを記録し、毎フレーム同じ
	// 読み込み失敗を繰り返さないようにするためのキャッシュ。
	charaImgMissing map[string]bool

	// bgImgs はBossDialogue.Backgroundで指定された全画面背景画像の
	// キャッシュ(assets/images/backgrounds/<キー>.png)。GetBackgroundImage
	// が初めて必要になった時点で遅延読み込みする。
	bgImgs       map[string]*ebiten.Image
	bgImgMissing map[string]bool

	LogEntryImg *ebiten.Image

	SaveThumbFrameSelImg *ebiten.Image
	SaveThumbFrameImg    *ebiten.Image
	TotalPlayTime        float64
	MenuEntryThumb       *ebiten.Image

	MenuBgImg *ebiten.Image

	TitleBgImg *ebiten.Image

	PartyIconImgs      [4]*ebiten.Image
	StatusPortraitImgs [4]*ebiten.Image

	ExamineIconImg *ebiten.Image

	MessageSpeed int

	LastMenuIndex int

	LastSkillCharIndex   int
	LastSkillSubIndex    int
	LastSkillLevelCursor int
	LastStatusCharIndex  int
	LastItemListIndex    int

	Fullscreen   bool
	WindowWidth  int
	WindowHeight int

	RememberCursor   bool
	AutoSaveEnabled  bool
	ScreenBrightness int

	lastWindowW             int
	lastWindowH             int
	windowResizeSettleTimer int
	fullscreenSyncHold      int
	webFullscreenPending    bool

	CurrentObjectiveID string

	MinimapPlayerIconImg    *ebiten.Image
	MinimapObjectiveIconImg *ebiten.Image

	ChestImg      *ebiten.Image
	KeyChestImg   *ebiten.Image
	LockedWallImg *ebiten.Image
	LeverImg      *ebiten.Image

	BlockImg     *ebiten.Image
	BlockSpotImg *ebiten.Image
	BlockDoorImg *ebiten.Image

	LightMaskImg *ebiten.Image

	Audio                  *AudioManager
	mouseLastX, mouseLastY int
	mouseIdleTime          float64
	cursorHidden           bool

	IsDashing bool

	MobileMode bool

	Inventory     []InventorySlot
	OpenedChests  map[string]bool
	UnlockedWalls map[string]bool
	Keys          map[string]int
	RaisedLevers  map[string]bool

	BlockPositions     map[string][2]float64
	UnlockedBlockDoors map[string]bool

	SeenAutoHealMapIntro     map[string]bool
	SeenEvents               map[string]bool
	SeenBattleTutorial       bool
	SeenGaugeTutorial        bool
	SeenSkillUpgradeTutorial bool

	heavyDecoded     chan decodedHeavyAsset
	heavyAssetsReady bool
	heavyAssetsErr   error
	// heavyTierReady/Total/Done は段階読み込み(assetTier)の進み具合。
	// Readyは段階ごとの完了、Total/Doneは画像の枚数(Loadingの進捗バー用)。
	heavyTierReady [assetTierCount]bool
	heavyTierTotal [assetTierCount]int
	heavyTierDone  [assetTierCount]int
	// pendingPrep は今の切り替えで、暗転中にそろうのを待っているもの
	// (ロード地点かどうかもここで見る)。
	pendingPrep scenePrep
	// loadingWaitStart は暗転したまま待ち始めた時刻(計測ログ用)。
	loadingWaitStart time.Time
	// loadingWaitTicks は暗転したまま待っているフレーム数(ロード地点の最短表示用)。
	loadingWaitTicks int

	// asyncImagePending/Done はdecodeImageAsyncでバックグラウンドデコード中の
	// 画像と、その結果の受け渡し口。
	asyncImagePending map[string]bool
	asyncImageDone    chan asyncImageResult
	// asyncImageFailed はdecodeImageAsyncで読み込めなかったパス。準備を
	// 待っている側が、同じ画像を毎フレーム頼み直して待ち続けないように記録する。
	asyncImageFailed map[string]bool

	// screenScratchImg はscreenScratchが使い回す画面サイズの画像。
	screenScratchImg    *ebiten.Image
	saveThumbSourceImg  *ebiten.Image
	brightnessSourceImg *ebiten.Image

	bootDecoded     chan bootResult
	bootReady       bool
	loadingAnimTime float64
}

// bootResult はloadBootAssetsAsyncが読み込む、起動直後に最低限必要な
// アセット(フォント・タイトル背景・タイトルBGM)の結果をUpdate()側へ渡す。
type bootResult struct {
	fontSource *text.GoTextFaceSource
	titleBg    image.Image
}

const mouseIdleHideDelay = 2.0

const (
	FadeNone = iota
	FadeOut
	FadeIn
	// FadeLoading は暗転しきった後、遷移先に必要な画像・BGMの準備が
	// 終わるまで真っ暗なままLoading表示を出して待っている状態。
	FadeLoading
)

func (g *Game) FontFace(size float64) text.Face {
	if f, ok := multiFaceCache[size]; ok {
		return f
	}
	base := &text.GoTextFace{Source: g.fontSource, Size: size}
	// triangleFallbackFace is listed first so its "▶"/"◀"/"▼" glyphs are
	// always used, even though k8x12.ttf has its own (differently sized)
	// "▼" outline — MultiFace resolves each rune to the first face that
	// claims it.
	mf, err := text.NewMultiFace(triangleFallbackFace(size), base)
	if err != nil {
		panic(err)
	}
	multiFaceCache[size] = mf
	return mf
}

func generateLightMaskImage(size int) *ebiten.Image {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size)/2, float64(size)/2
	maxR := float64(size) / 2

	for y := range size {
		for x := range size {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			t := math.Sqrt(dx*dx+dy*dy) / maxR

			var a float64
			if t < 1 {
				a = 1 - t*t*(3-2*t)
			}
			img.Set(x, y, color.RGBA{255, 255, 255, uint8(a * 255)})
		}
	}
	return ebiten.NewImageFromImage(img)
}

func (g *Game) rememberedIndex(v int) int {
	if !g.RememberCursor {
		return 0
	}
	return v
}

func (g *Game) ResetForNewGame() {
	for i := range partySize {
		st := PlayerStatsByLevel[0][i]
		g.PlayerHP[i], g.PlayerMaxHP[i] = st.HP, st.HP
		g.PlayerMP[i], g.PlayerMaxMP[i] = st.MP, st.MP
		g.PlayerAtk[i] = st.PhysAtk
		g.PlayerMagicAtk[i] = st.MagicAtk
		g.PlayerDef[i] = st.PhysDef
		g.PlayerMagicDef[i] = st.MagicDef
		g.PlayerSpd[i] = st.Spd
		g.PlayerLuck[i] = st.Luck
		g.PlayerSP[i] = 0
		g.PlayerLv[i] = 1
		g.PlayerEXP[i] = 0
		g.PlayerNextEXP[i] = PlayerExpToNextByLevel[0]
	}

	for i := range partySize {
		for j := range len(g.PlayerSkillLv[i]) {
			g.PlayerSkillLv[i][j] = 1
		}
	}

	g.BossDefeatedFlags = [4]bool{}
	g.TotalPlayTime = 0
	g.Inventory = nil
	g.OpenedChests = make(map[string]bool)
	g.UnlockedWalls = make(map[string]bool)
	g.Keys = make(map[string]int)
	g.RaisedLevers = make(map[string]bool)
	g.SeenAutoHealMapIntro = make(map[string]bool)
	g.SeenEvents = make(map[string]bool)
	g.SeenBattleTutorial = false
	g.SeenGaugeTutorial = false
	g.SeenSkillUpgradeTutorial = false
	g.BlockPositions = make(map[string][2]float64)
	g.UnlockedBlockDoors = make(map[string]bool)

	g.LastMenuIndex = 0
	g.LastSkillCharIndex = 0
	g.LastSkillSubIndex = 0
	g.LastSkillLevelCursor = 0
	g.LastStatusCharIndex = 0
	g.LastItemListIndex = 0

	g.UpdateObjective()
}

func NewGame() *Game {
	g := &Game{
		CharaImgs:            make(map[string]*ebiten.Image),
		charaSlugs:           buildCharaSlugs(),
		charaImgMissing:      make(map[string]bool),
		bgImgs:               make(map[string]*ebiten.Image),
		bgImgMissing:         make(map[string]bool),
		OpenedChests:         make(map[string]bool),
		UnlockedWalls:        make(map[string]bool),
		Keys:                 make(map[string]int),
		RaisedLevers:         make(map[string]bool),
		SeenAutoHealMapIntro: make(map[string]bool),
		SeenEvents:           make(map[string]bool),
		BlockPositions:       make(map[string][2]float64),
		UnlockedBlockDoors:   make(map[string]bool),
	}

	g.ResetForNewGame()
	g.MobileMode = detectMobileMode()

	settings := LoadSettings()
	g.MessageSpeed = settings.MessageSpeed
	g.Fullscreen = settings.Fullscreen
	g.WindowWidth = settings.WindowWidth
	g.WindowHeight = settings.WindowHeight
	g.RememberCursor = settings.RememberCursor
	g.AutoSaveEnabled = settings.AutoSaveEnabled
	g.ScreenBrightness = settings.ScreenBrightness

	g.EnemyImgs = make(map[string]*ebiten.Image)
	g.EnemyIconImgs = make(map[string]*ebiten.Image)
	g.EnemyIconLargeImgs = make(map[string]*ebiten.Image)

	g.LightMaskImg = generateLightMaskImage(256)

	g.Audio = NewAudioManager()
	g.Audio.SetVolume(settings.BGMVolume)
	g.Audio.SetSEVolume(settings.SEVolume)
	g.Audio.SetMasterVolume(settings.MasterVolume)

	g.initDisplayMode()
	g.lastWindowW, g.lastWindowH = g.WindowWidth, g.WindowHeight

	// フォント・タイトル背景は起動直後の表示に最低限必要なアセットだが、
	// Web版はすべてネットワーク取得になる。順番に待つとフェッチ回数分の
	// 往復時間が積み重なって初回表示が遅くなるため、並列にバックグラウンドで
	// 取得する。完了までのUpdate/DrawはpumpBootAssets/drawLoadingIndicatorが
	// ローディング表示だけを進める。
	g.bootDecoded = make(chan bootResult, 1)
	go g.loadBootAssetsAsync()

	return g
}

// loadBootAssetsAsync は起動直後に必要なフォント・タイトル背景を並列に
// 先読みし、フォントソースの生成(CPUのみで完結しGPUテクスチャを作らないため
// メインゴルーチン以外でも安全)まで済ませてbootDecodedへ送る。
func (g *Game) loadBootAssetsAsync() {
	defer close(g.bootDecoded)

	// タイトルBGMは画面の表示を待たせないよう、取得だけ並行して始めておき、
	// 届いてデコードできた時点でフェードインさせる(pumpBootAssets)。
	assetStore.request(bgmTitle, prioSoon)
	prefetchAssetBytes([]string{
		"assets/fonts/k8x12.ttf",
		"assets/images/title/title_bg.png",
	})

	fontData, err := loadAssetBytesCached("assets/fonts/k8x12.ttf")
	if err != nil {
		log.Fatal("フォントファイルの読み込みに失敗しました: ", err)
	}
	source, err := text.NewGoTextFaceSource(bytes.NewReader(fontData))
	if err != nil {
		log.Fatal("フォントソースの生成に失敗しました: ", err)
	}

	titleBg, _ := decodeAssetImage("assets/images/title/title_bg.png")

	g.bootDecoded <- bootResult{fontSource: source, titleBg: titleBg}
}

// pumpBootAssets はUpdate()から毎フレーム呼ばれ、起動直後のフォント・
// タイトル背景の読み込み完了を待つ。完了したらタイトル画面を組み立てて
// BGMを再生し、続けて戦闘・メニュー用画像のバックグラウンド読み込みを
// 開始する。
func (g *Game) pumpBootAssets() {
	if g.bootReady || g.bootDecoded == nil {
		return
	}
	select {
	case item, ok := <-g.bootDecoded:
		if !ok {
			return
		}
		g.fontSource = item.fontSource
		if item.titleBg != nil {
			g.TitleBgImg = ebiten.NewImageFromImage(item.titleBg)
		}

		g.currentScene = NewTitleScene(g)
		if balanceMode {
			g.currentScene = newBalanceScene(g)
		} else if *devStartMap != "" {
			g.startDevMap()
		}
		// 曲がまだ届いていなければ、届いてデコードでき次第フェードインする。
		g.Audio.PlayBGMFadeIn(bgmTitle, 2.0)
		g.prewarmSE()
		loadTrace("タイトル画面を表示 (累計取得%.1fMiB)", mib(assetStore.totalFetchedBytes()))

		// フィールド・戦闘・メニューなどタイトル画面自体には不要な画像と
		// データは、タイトル画面を即座に表示できるよう段階的にバックグラウンドで
		// 読み込む。各画面は必要な段階が終わるまで先へ進まない
		// (ChangeScenePrepared)。
		g.heavyDecoded = make(chan decodedHeavyAsset, 32)
		go g.loadHeavyAssetsAsync()

		g.bootReady = true
	default:
	}
}

func (g *Game) Update() error {
	dt := 1.0 / 60.0

	g.loadingAnimTime += dt
	g.pumpBootAssets()
	if !g.bootReady {
		return nil
	}

	g.pumpHeavyAssets()
	g.pumpAsyncImages()

	if inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		g.MobileMode = !g.MobileMode
	}
	_, inFieldScene := g.currentScene.(*FieldScene)
	fieldMobileControlsEnabled = g.MobileMode && inFieldScene
	uiMobileArrowsEnabled = g.MobileMode

	g.updateMouseCursorVisibility(dt)
	g.updateFullscreenShortcut()
	g.updateAutoFullscreen()
	g.syncFullscreenState()
	g.updateWindowSizeTracking()

	g.TotalPlayTime += dt
	g.Audio.Update(dt)

	switch g.fadeMode {
	case FadeOut:
		g.fadeAlpha += g.fadeSpeed * dt
		if g.fadeAlpha >= 1.0 {
			g.fadeAlpha = 1.0
			g.fadeMode = FadeLoading
			g.updateSceneLoading()
		}
		return nil
	case FadeLoading:
		g.updateSceneLoading()
		return nil
	case FadeIn:
		g.fadeAlpha -= g.fadeSpeed * dt
		if g.fadeAlpha <= 0 {
			g.fadeAlpha = 0
			g.fadeMode = FadeNone
		}
		return nil
	}

	if g.currentScene != nil {
		nextScene := g.currentScene.Update(dt)
		if nextScene != nil && nextScene != g.currentScene {
			duration := fadeTimeBattleOut
			if _, fromField := g.currentScene.(*FieldScene); fromField {
				if _, openingMenu := nextScene.(*MenuScene); openingMenu {
					duration = fadeTimeMenuOpen
				}
			}
			g.ChangeSceneWithFade(nextScene, duration)
		}
	}
	return nil
}

// bgmScene は遷移先のシーンが希望するBGMを表す。ChangeSceneWithFade はこれを
// 実装しているシーンに対してのみBGM切り替えを行う。切り替え自体は画面が
// 暗転しきった瞬間に発生するよう、フェードアウトを画面フェードと同じ
// durationSeconds で開始する(Game.Update内で両者は毎フレーム同じdtで
// 進むため、暗転完了と曲の無音化がほぼ同時に起きる)。
type bgmScene interface {
	desiredBGM(transitionDuration float64) (path string, fadeInDuration float64, hardCut bool)
}

type sceneRevealGate interface {
	readyToReveal() bool
}

func (g *Game) ChangeSceneWithFade(nextScene Scene, durationSeconds float64) {
	g.pendingScene = nextScene
	g.pendingBuild = nil
	g.pendingPrep = scenePrep{}
	g.fadeMode = FadeOut
	g.fadeAlpha = 0.0
	g.fadeSpeed = 1.0 / durationSeconds
	if bs, ok := nextScene.(bgmScene); ok {
		path, fadeIn, hardCut := bs.desiredBGM(durationSeconds)
		g.Audio.FadeOutThenPlay(path, durationSeconds, fadeIn, hardCut)
	}
}

// ChangeSceneWhenReady は、フィールド段階の画像が読み込み終わっていないと
// 組み立てられないシーン(ロード画面など)へ遷移する。
func (g *Game) ChangeSceneWhenReady(build func() Scene, durationSeconds float64) {
	g.ChangeSceneWhenTierReady(assetTierField, build, durationSeconds)
}

// assetTierReady は段階tierまでの画像が読み込み終わっているかを返す。
// 段階は小さい順に読み込むので、tierが終わっていればそれより前も終わっている。
func (g *Game) assetTierReady(tier assetTier) bool {
	return g.heavyAssetsReady || g.heavyTierReady[tier]
}

// ChangeSceneWhenTierReady は段階tierの画像が必要なシーンへ遷移する。
func (g *Game) ChangeSceneWhenTierReady(tier assetTier, build func() Scene, durationSeconds float64) {
	g.ChangeScenePrepared(scenePrep{tier: tier}, build, durationSeconds)
}

// ChangeScenePrepared はprepがそろってから組み立てるシーンへ遷移する
// (流れはscene_prep.goの先頭を参照)。準備済みなら通常のChangeSceneWithFadeと
// 同じ。まだなら暗転と同時に準備を始め、そろったところでbuildを呼ぶ。
// ロード地点は準備済みでも必ず暗転中にLoadingを出してから組み立てる。
// buildがnilを返した場合(マップ読み込み失敗など)は元のシーンへ戻る。
func (g *Game) ChangeScenePrepared(prep scenePrep, build func() Scene, durationSeconds float64) {
	g.startScenePrep(prep)
	if !prep.loadPoint && g.scenePrepReady(prep) {
		if next := build(); next != nil {
			g.ChangeSceneWithFade(next, durationSeconds)
		}
		return
	}
	if prep.loadPoint {
		g.fadeOutBGMForLoadPoint(prep.mapPath, durationSeconds)
	}
	g.pendingScene = nil
	g.pendingBuild = build
	g.pendingPrep = prep
	g.pendingDuration = durationSeconds
	g.fadeMode = FadeOut
	g.fadeAlpha = 0.0
	g.fadeSpeed = 1.0 / durationSeconds
}

// fadeOutBGMForLoadPoint はロード地点へ入るとき、今の曲を画面の暗転と一緒に
// フェードアウトさせる(Loading中は無音にし、画面が明けるときに次の曲を鳴らす)。
// 行き先のマップで同じ曲が流れるなら止めずにそのまま流し続ける。
func (g *Game) fadeOutBGMForLoadPoint(mapPath string, durationSeconds float64) {
	if g.Audio == nil {
		return
	}
	if tmap, ok := peekTiledMap(mapPath); ok {
		if p, ok := mapBGMPath(tmap); ok && p == g.Audio.bgmName {
			return
		}
	}
	g.Audio.FadeOutBGM(durationSeconds)
}

// updateSceneLoading は暗転中(FadeLoading)に毎フレーム呼ばれ、遷移先の
// 準備が整ったらシーンを差し替えてフェードインを始める。準備ができるまでは
// 画面を暗転させたままにし、待ちが長引けばDrawがLoading表示を出す。
// 以前はシーンの組み立てやBGMのデコードを1フレーム内で同期的に行っていたため、
// その間ゲーム全体(Loading表示を含む)が固まっていた。
func (g *Game) updateSceneLoading() {
	if g.loadingWaitTicks == 0 {
		g.loadingWaitStart = time.Now()
	}
	g.loadingWaitTicks++
	if g.pendingBuild != nil {
		if !g.scenePrepReady(g.pendingPrep) {
			return
		}
		build := g.pendingBuild
		g.pendingBuild = nil
		next := build()
		if next == nil {
			next = g.currentScene
		}
		g.pendingScene = next
		// BGMは待っている間も流し続け(ロード地点では暗転と一緒にフェード
		// アウト済み)、遷移先が決まった時点で切り替える。
		if bs, ok := next.(bgmScene); ok {
			path, fadeIn, hardCut := bs.desiredBGM(g.pendingDuration)
			g.Audio.FadeOutThenPlay(path, g.pendingDuration, fadeIn, hardCut)
		}
	}
	if g.Audio.IsLoading() {
		return
	}
	if g.pendingPrep.loadPoint {
		// ロード地点は最短表示時間まで出し続け、前の曲がフェードアウトし終えて
		// 次の曲が鳴り始めるのと同時に画面を明ける。
		if g.loadingWaitTicks < loadPointMinTicks || g.Audio.IsSwitching() {
			return
		}
		loadTrace("ロード地点: %.2f秒 (遷移先 %T)", time.Since(g.loadingWaitStart).Seconds(), g.pendingScene)
	} else if waited := time.Since(g.loadingWaitStart); waited >= loadingWaitTraceThreshold {
		// ロード地点以外の待ちは、ロード地点での準備に抜けがあるということ。
		loadTrace("警告: ロード地点以外で暗転中に%.2f秒待機 (遷移先 %T)", waited.Seconds(), g.pendingScene)
	}
	if gate, ok := g.pendingScene.(sceneRevealGate); ok && !gate.readyToReveal() {
		return
	}
	g.loadingWaitTicks = 0
	g.currentScene = g.pendingScene
	g.pendingScene = nil
	g.fadeMode = FadeIn
}

// loadingWaitTraceThreshold より短い暗転中の待ちはログに出さない。
const loadingWaitTraceThreshold = 100 * time.Millisecond

// isLoading はLoading表示を出すべき状態かを返す。タイトル画面では、
// 「はじめから」で先へ進めるようになる(フィールド段階の完了)まで出す。
// 暗転中は、ロード地点(scene_prep.go先頭を参照)のときだけ出す。
func (g *Game) isLoading() bool {
	if !g.assetTierReady(assetTierField) {
		return true
	}
	return g.fadeMode == FadeLoading && g.pendingPrep.loadPoint
}

// loadProgress は今待っている段階の読み込み進捗(0〜1)を返す。段階の読み込みを
// 待っていない(BGMのデコード待ちなど、進み具合が分からない)ときはok=false。
func (g *Game) loadProgress() (progress float64, ok bool) {
	var target assetTier
	switch {
	case g.fadeMode == FadeLoading && g.pendingBuild != nil && !g.assetTierReady(g.pendingPrep.tier):
		target = g.pendingPrep.tier
	case !g.assetTierReady(assetTierField):
		target = assetTierField
	default:
		return 0, false
	}
	total, done := 0, 0
	for t := assetTier(0); t <= target; t++ {
		total += g.heavyTierTotal[t]
		done += g.heavyTierDone[t]
	}
	if total == 0 {
		// 枚数がまだ分からない(マップの解析中)。
		return 0, true
	}
	return min(float64(done)/float64(total), 1), true
}

func (g *Game) Draw(screen *ebiten.Image) {
	if !g.bootReady {
		screen.Fill(color.RGBA{10, 10, 30, 255})
		drawLoadingIndicator(screen, g.loadingAnimTime, 0, false)
		return
	}

	drawTarget := screen
	applyBrightness := g.ScreenBrightness != defaultScreenBrightness
	if applyBrightness {
		if g.brightnessSourceImg == nil {
			g.brightnessSourceImg = ebiten.NewImage(gameWidth, gameHeight)
		} else {
			g.brightnessSourceImg.Clear()
		}
		drawTarget = g.brightnessSourceImg
	}

	if g.currentScene != nil {
		g.currentScene.Draw(drawTarget)
		if field, ok := g.currentScene.(*FieldScene); ok && field.autoSaveThumbPending {
			g.captureFieldThumbnail(field)
			g.saveThumbToFile(0)
			field.autoSaveThumbPending = false
		}
	}

	if g.fadeAlpha > 0 {
		fillRect(drawTarget, 0, 0, float64(gameWidth), float64(gameHeight), color.NRGBA{0, 0, 0, uint8(255 * g.fadeAlpha)})
	}

	if g.isLoading() {
		progress, ok := g.loadProgress()
		drawLoadingIndicator(drawTarget, g.loadingAnimTime, progress, ok)
	}

	if applyBrightness {
		drawWithScreenBrightness(screen, drawTarget, screenBrightnessGammaExponent(g.ScreenBrightness))
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return gameWidth, gameHeight
}

func (g *Game) GetEnemyBattleImage(evType, name string) *ebiten.Image {
	if idx, ok := bossIndexFromEnemyType(evType); ok {
		return g.BossImgs[idx]
	}
	return g.EnemyImgs[name]
}

func (g *Game) GetEnemyTimelineIcon(evType, name string) *ebiten.Image {
	if idx, ok := bossIndexFromEnemyType(evType); ok {
		return g.BossIconImgs[idx]
	}
	return g.EnemyIconImgs[name]
}

func (g *Game) GetEnemyTimelineIconLarge(evType, name string) *ebiten.Image {
	if idx, ok := bossIndexFromEnemyType(evType); ok {
		return g.BossIconLargeImgs[idx]
	}
	return g.EnemyIconLargeImgs[name]
}

// screenScratch は画面全体の写しを一時的に描く先(エンカウント演出や
// エンディングのサムネイル用)を、消去済みで返す。毎回確保すると画面
// サイズのGPUテクスチャが使い捨てになり、スマホでメモリの山と引っかかりの
// 原因になるので1枚を使い回す。次に呼ばれた時点で上書きされるので、
// 使う側は使い終わるまでの間だけ持つこと。
func (g *Game) screenScratch() *ebiten.Image {
	if g.screenScratchImg == nil {
		g.screenScratchImg = ebiten.NewImage(gameWidth, gameHeight)
	} else {
		g.screenScratchImg.Clear()
	}
	return g.screenScratchImg
}

func (g *Game) captureMenuEntryThumb(full *ebiten.Image) {
	if g.MenuEntryThumb == nil {
		g.MenuEntryThumb = ebiten.NewImage(196, 110)
	} else {
		g.MenuEntryThumb.Clear()
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(196.0/float64(gameWidth), 110.0/float64(gameHeight))
	g.MenuEntryThumb.DrawImage(full, op)
}

// captureFieldThumbnail は今のフィールド画面(文字やボタンを除く)を、セーブスロットに
// 出す小さな画像(MenuEntryThumb)に写す。マップ全体を描き直すので、セーブに
// 使う直前(メニューを開く・オートセーブ・エンディング)にだけ呼ぶこと。
func (g *Game) captureFieldThumbnail(field *FieldScene) {
	if g.saveThumbSourceImg == nil {
		g.saveThumbSourceImg = ebiten.NewImage(gameWidth, gameHeight)
	} else {
		g.saveThumbSourceImg.Clear()
	}
	field.drawWorld(g.saveThumbSourceImg)
	g.captureMenuEntryThumb(g.saveThumbSourceImg)
}

func (g *Game) saveThumbToFile(slot int) {
	if g.MenuEntryThumb == nil {
		return
	}
	path := fmt.Sprintf("save_thumb_%d.png", slot)
	bounds := g.MenuEntryThumb.Bounds()
	pixels := make([]byte, 4*bounds.Dx()*bounds.Dy())
	g.MenuEntryThumb.ReadPixels(pixels)
	saveRuntimePNG(path, pixels, bounds.Dx(), bounds.Dy(), func(err error) {
		if err != nil {
			loadTrace("サムネイルの保存に失敗 %s: %v", path, err)
		}
	})
}

func FormatPlayTime(seconds float64) string {
	m := int(seconds) / 60
	h := m / 60
	if h > 999 {
		h = 999
		m = 999*60 + 59
	}
	return fmt.Sprintf("%03d:%02d", h, m%60)
}

func (g *Game) MessageSpeedTicks() int {
	switch g.MessageSpeed {
	case 0:
		return 9
	case 2:
		return 2
	default:
		return 5
	}
}

func (g *Game) updateMouseCursorVisibility(dt float64) {
	x, y := ebiten.CursorPosition()
	if x != g.mouseLastX || y != g.mouseLastY {
		g.mouseLastX, g.mouseLastY = x, y
		g.mouseIdleTime = 0
		if g.cursorHidden {
			ebiten.SetCursorMode(ebiten.CursorModeVisible)
			g.cursorHidden = false
		}
		return
	}

	g.mouseIdleTime += dt
	if !g.cursorHidden && g.mouseIdleTime >= mouseIdleHideDelay {
		ebiten.SetCursorMode(ebiten.CursorModeHidden)
		g.cursorHidden = true
	}
}

// buildCharaSlugs はボス・プレイヤーの表示名から立ち絵ファイル名の
// 接頭辞への対応表を作る(例: ボス1の表示名 -> "boss1")。NPCなど
// この表に無い名前はGetCharaImageが表示名そのものをファイル名として使う。
func buildCharaSlugs() map[string]string {
	m := make(map[string]string, len(BossNames)+partySize)
	for i, name := range BossNames {
		m[name] = fmt.Sprintf("boss%d", i+1)
	}
	for i := range partySize {
		m[PlayerNames[i]] = fmt.Sprintf("player_%d", i+1)
	}
	return m
}

// charaExprSheetFrames はchara_<キャラ>_sheet.pngが横一列に並べて持つ
// 表情差分のコマ数。全キャラ共通で 0=通常 1=笑顔 2=怒り 3=驚き の固定割り当て。
const charaExprSheetFrames = 4

// GetCharaImage は話者の表示名と表情番号(0=通常)から立ち絵画像を返す。
// そのキャラのchara_<キャラ>_sheet.pngが用意されていれば表情差分シートと
// みなして横charaExprSheetFrames等分し、expression番目のコマを切り出す。
// シートが無ければ従来どおり単一画像のchara_<キャラ>.pngを使い、
// (まだ表情差分を作っていないキャラの場合)expressionは無視される。
// どちらの読み込み結果もキャッシュするので、シーン中は毎フレーム
// ディスク(埋め込みアセット)を読みにいかない。
func (g *Game) GetCharaImage(speaker string, expression int) *ebiten.Image {
	if speaker == "" {
		return nil
	}
	sheetPath, basePath := g.charaAssetPaths(speaker)
	if isWebBuild {
		g.prepareSpeaker(speaker)
		if sheet := g.CharaImgs[speaker+"#sheet"]; sheet != nil {
			return charaExpressionFrame(sheet, expression)
		}
		return g.CharaImgs[speaker]
	}
	if sheet := g.lookupCharaAsset(speaker+"#sheet", sheetPath); sheet != nil {
		return charaExpressionFrame(sheet, expression)
	}

	return g.lookupCharaAsset(speaker, basePath)
}

func charaExpressionFrame(sheet *ebiten.Image, expression int) *ebiten.Image {
	idx := expression
	if idx < 0 || idx >= charaExprSheetFrames {
		idx = 0
	}
	frameW := sheet.Bounds().Dx() / charaExprSheetFrames
	rect := image.Rect(idx*frameW, 0, (idx+1)*frameW, sheet.Bounds().Dy())
	return sheet.SubImage(rect).(*ebiten.Image)
}

// charaAssetPaths は話者の表情差分シートと単一の立ち絵のパスを返す。
func (g *Game) charaAssetPaths(speaker string) (sheetPath, basePath string) {
	slug, ok := g.charaSlugs[speaker]
	if !ok {
		slug = speaker
	}
	return fmt.Sprintf("assets/images/common/chara_%s_sheet.png", slug),
		fmt.Sprintf("assets/images/common/chara_%s.png", slug)
}

func (g *Game) lookupCharaAsset(key, path string) *ebiten.Image {
	if img, ok := g.CharaImgs[key]; ok {
		return img
	}
	if g.charaImgMissing[key] {
		return nil
	}

	img, err := loadAssetImage(path)
	if err != nil {
		g.charaImgMissing[key] = true
		return nil
	}
	g.CharaImgs[key] = img
	return img
}

// GetBackgroundImage はBossDialogue.Backgroundで指定されたキーから
// assets/images/backgrounds/<キー>.pngを遅延読み込みして返す。無ければ
// nilを返す(呼び出し側はマップ描画やベタ塗りにフォールバックする)。
func (g *Game) GetBackgroundImage(key string) *ebiten.Image {
	if key == "" {
		return nil
	}
	if img, ok := g.bgImgs[key]; ok {
		return img
	}
	if g.bgImgMissing[key] {
		return nil
	}

	if isWebBuild {
		g.prepareBackgroundImage(key)
		return nil
	}

	img, err := loadAssetImage(backgroundImagePath(key))
	if err != nil {
		g.bgImgMissing[key] = true
		return nil
	}
	g.bgImgs[key] = img
	return img
}

func backgroundImagePath(key string) string {
	return fmt.Sprintf("assets/images/backgrounds/%s.png", key)
}
