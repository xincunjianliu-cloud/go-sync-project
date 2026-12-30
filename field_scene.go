package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	fadeTimeDoor      = 0.3
	fadeTimeBattleIn  = 0.4
	fadeTimeBossIn    = 1.2
	fadeTimeBattleOut = 0.4
	fadeTimeMenuOpen  = 0.8
	fadeTimeBossOut   = 1.5
)

// エンカウント時、戦闘シーンへ切り替わる直前にフィールド画面を
// 静止画として捉え、カメラが回転しながら敵へ迫っていくような演出を行う。
const (
	// 32px歩くごとに出る確率(%)がこれだけ上がる(出やすさ100%のとき)。
	encounterWeightStep = 0.01
	// 「敵が出る場所」の「出やすさ」を選ばなかったときの値(%)。
	encounterRateDefault = 100
	encounterRateMax     = 1000
	// 敵に出会うかどうかを決める間隔(歩いた長さ)。
	encounterCheckDistance = 32.0

	encounterEffectDuration = 0.5
	encounterEffectZoomEnd  = 2.4
	encounterEffectSpin     = math.Pi / 5.0
)

type TiledMap struct {
	Width      int             `json:"width"`
	Height     int             `json:"height"`
	TileWidth  int             `json:"tilewidth"`
	TileHeight int             `json:"tileheight"`
	Layers     []TiledLayer    `json:"layers"`
	Properties []TiledProperty `json:"properties"`
	Tilesets   []TiledTileset  `json:"tilesets"`
	// Class はTiledのマップのクラス(マップ設定)。tiled_classes.go 参照。
	Class string `json:"class"`

	// tilesets はTilesetsを解決したもの(外部タイルセットの読み込み済み)。
	// wallGIDs は wall=true のプロパティが付いたタイルのGID。どちらも
	// loadTiledMapが埋める。
	tilesets []mapTileset
	wallGIDs map[int]bool
	// tileAnims はアニメーションの付いたタイル(GID→コマ)。loadTiledMapが埋める。
	tileAnims map[int][]animFrame

	// leverCellLevers はマスの番号ごとに、そのマスを覆うレバー壁のレバーID
	// (覆っていなければ空)。leveropenレイヤーがあるマップでだけ
	// loadTiledMapが埋める(field_lever_tiles.go参照)。
	leverCellLevers []string
	// leverPassCells はマスの番号ごとの、そこを通れるようにするレバー壁。
	leverPassCells []leverPassCell
}

// stringProp はマップ全体のカスタムプロパティ(文字列)の値を返す。空なら無いのと同じ。
func (m TiledMap) stringProp(name string) (string, bool) {
	for _, p := range m.Properties {
		if strings.EqualFold(p.Name, name) {
			if s, ok := p.Value.(string); ok && s != "" {
				return s, true
			}
		}
	}
	return "", false
}

// mapBGMKey はマップ全体のカスタムプロパティ"bgm"の値を返す。
// (Tiledのマッププロパティで、このマップを歩いているときに流す曲を
// bgmByKeyのキー名で指定する。例: "field2")
func (m TiledMap) mapBGMKey() (string, bool) { return m.stringProp("bgm") }

// mapDisplayName はマップ全体のカスタムプロパティ"displayname"の値を返す。
// (セーブスロットやミニマップに表示する地名。省略時はマップファイルの
// パスがそのまま表示名として使われる)
func (m TiledMap) mapDisplayName() (string, bool) { return m.stringProp("displayname") }

// areaName はマップの地名。地名が無ければマップのファイル名で代える。
// 同じ地名のマップは同じ場所(ダンジョンの階など)とみなす。
func areaName(m TiledMap, mapPath string) string {
	if name, ok := m.mapDisplayName(); ok {
		return name
	}
	return mapPath
}

// mapAutoHeal はマップ全体のカスタムプロパティ"autoheal"(bool)の値を返す。
// trueにすると、ちがう地名の場所からこのマップに入ったときにパーティが
// 全回復する(ダンジョンの入り口などに使う想定。newRoomScene)。省略時はfalse。
func (m TiledMap) mapAutoHeal() bool { return hasFlag(m.Properties, "autoheal") }

var tilesetImageCache = map[string]*ebiten.Image{}

// loadTilesetImage はタイルセット画像を読み込む。同じ画像を複数マップが
// 使い回す場合は2回目以降キャッシュから返す。起動時のバックグラウンド
// 読み込みで全マップ分を先にキャッシュへ入れておく(assets_deferred.go参照)
// ので、通常はここで同期デコードは発生しない。
func loadTilesetImage(imgPath string) (*ebiten.Image, error) {
	if img, ok := tilesetImageCache[imgPath]; ok {
		return img, nil
	}

	img, err := loadAssetImage(imgPath)
	if err != nil {
		return nil, err
	}
	tilesetImageCache[imgPath] = img
	return img, nil
}

type TiledLayer struct {
	Data       []int           `json:"data"`
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	Objects    []TiledObject   `json:"objects"`
	Properties []TiledProperty `json:"properties"`
	// Visible/OpacityはTiledの目のアイコンと不透明度。ポインタなのは、
	// 項目が無いとき(古い形式)に「表示・不透明」として扱うため。
	Visible *bool    `json:"visible"`
	Opacity *float64 `json:"opacity"`
	// Class はレイヤーのクラス(レバーで出るレイヤー)。
	Class string `json:"class"`
	// depthBase は前後が入れ替わるレイヤーの、マスごとの足もとの行(field_depth_layer.go)。
	// loadTiledMapが埋める。
	depthBase []int
	// Layers はグループレイヤー(Tiledのフォルダ)の中身。読み込み時に
	// flattenLayerGroups で平らに並べ直すので、ゲームの処理では空。
	Layers []TiledLayer `json:"layers"`
}

// flattenLayerGroups はグループレイヤーの中身を、Tiledの重なり順のまま
// 1列に並べ直す。グループを非表示にすると中も非表示、不透明度は掛け合わせる
// (Tiledの見た目と同じ)。
func flattenLayerGroups(layers []TiledLayer) []TiledLayer {
	var out []TiledLayer
	for _, l := range layers {
		if l.Type != "group" {
			out = append(out, l)
			continue
		}
		for _, child := range flattenLayerGroups(l.Layers) {
			if l.Visible != nil && !*l.Visible {
				hidden := false
				child.Visible = &hidden
			}
			if a := l.opacity(); a < 1 {
				o := float64(a * child.opacity())
				child.Opacity = &o
			}
			out = append(out, child)
		}
	}
	return out
}

// drawn はTiledで表示になっているタイルレイヤーか。非表示のレイヤーは
// ゲームでも描かない(当たり判定は残る。通れないレイヤーを非表示にすると
// 見えない壁になる)。leveropenレイヤーはレバーで出し入れするものなので、
// Tiledで非表示にしていても描く。
func (l TiledLayer) drawn() bool {
	return l.Visible == nil || *l.Visible || isLeverOpenLayer(l)
}

func (l TiledLayer) opacity() float32 {
	if l.Opacity == nil {
		return 1
	}
	return float32(*l.Opacity)
}

type TiledObject struct {
	ID         int             `json:"id"`
	X          float64         `json:"x"`
	Y          float64         `json:"y"`
	Width      float64         `json:"width"`
	Height     float64         `json:"height"`
	Name       string          `json:"name"`
	Polygon    []TiledPoint    `json:"polygon"`
	Properties []TiledProperty `json:"properties"`
	// Class はTiledのオブジェクトのクラス(宝箱・ドアなど)。JSONでは"type"に
	// 入る。読み込み時にゲームの名札に読み替える(tiled_classes.go)。
	Class string `json:"type"`

	// props はPropertiesをobjPropsの形に直したもの。loadTiledMapが埋める。
	props map[string]string
}

type TiledPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type TiledProperty struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// objProps はオブジェクトの名札を、小文字の名前で引ける形で返す。読み込んだ
// マップのものはキャッシュを共有しているので、呼び出し側で書き換えないこと。
func objProps(obj TiledObject) map[string]string {
	if obj.props != nil {
		return obj.props
	}
	m := make(map[string]string, len(obj.Properties))
	for _, p := range obj.Properties {
		m[strings.ToLower(p.Name)] = fmt.Sprintf("%v", p.Value)
	}
	return m
}

// objPropInt は名札の数字を返す。名札が無いか、数字でなければfalse。
func objPropInt(obj TiledObject, name string) (int, bool) {
	return propInt(objProps(obj)[name])
}

// propInt は名札の値(いつも文字列。tiled_classes.go が読み替える)を数字にする。
func propInt(v string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	return n, err == nil
}

// propBool は、名札の"true"か、タイルセットのチェックの欄(bool)を読む。
func propBool(v any) bool {
	switch v := v.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	}
	return false
}

// hasFlag は、propsの中に、trueになっている名札keyがあるか。
func hasFlag(props []TiledProperty, key string) bool {
	return slices.ContainsFunc(props, func(p TiledProperty) bool {
		return strings.EqualFold(p.Name, key) && propBool(p.Value)
	})
}

// feetX は主人公の足もとの真ん中(絵の真ん中)の横の位置。pxはそこよりFootOffsetXだけ左。
func (s *FieldScene) feetX() float64 { return s.px + s.playerCfg.Draw.FootOffsetX }

// feetIn は、主人公の足もとがobjの四角か、そのまわりmarginの中にあるか。会話・ドア・
// 鍵の壁・ブロック・暗い場所・敵が出る場所は、これで決める。
func (s *FieldScene) feetIn(obj TiledObject, margin float64) bool {
	x, y := s.feetX(), s.py
	return x >= obj.X-margin && x <= obj.X+obj.Width+margin &&
		y >= obj.Y-margin && y <= obj.Y+obj.Height+margin
}

func dialoguePagesFromText(text string) []EventCommand {
	pages := strings.Split(text, "|")
	cmds := make([]EventCommand, 0, len(pages))
	for _, pageText := range pages {
		cmds = append(cmds, EventCommand{Speaker: "", Text: pageText})
	}
	return cmds
}

// resolveEventDialogue は会話イベントの表示内容を解決する。seenがtrue
// (=このオブジェクトと過去に一度会話済み)の場合、まず個別に用意された
// 2回目以降用のセリフ(event_story_系なら同じidの"repeat"、直書きテキスト系なら
// repeatText プロパティ)を探し、無ければ通常時のセリフにフォールバックする。
func resolveEventDialogue(text string, repeatText string, seen bool) BossDialogue {
	if id, ok := strings.CutPrefix(text, storyTextPrefix); ok {
		if d, found := GetStoryDialogue(id, seen); found {
			return d
		}
		return BossDialogue{Commands: []EventCommand{{Speaker: "", Text: "……"}}}
	}
	if seen && repeatText != "" {
		return BossDialogue{Commands: dialoguePagesFromText(repeatText), SpeechBubble: true}
	}
	return BossDialogue{Commands: dialoguePagesFromText(text), SpeechBubble: true}
}

// bossIntroDialogue は、ボスの前に出る会話。最後にボス戦が始まる。
func bossIntroDialogue(bossID int) BossDialogue {
	bd := bossBattleDialogues[bossID]
	bd.Commands = append(bd.Commands, EventCommand{
		Speaker: systemSpeaker,
		Text:    fmt.Sprintf("%sboss_%d", cmdStartBattlePrefix, bossID),
	})
	return bd
}

// applyDialogue は次に始める会話をbdにする。始めるのはbeginMessage。
func (s *FieldScene) applyDialogue(bd BossDialogue) {
	s.msgTexts = bd.Commands
	s.msgIndex = 0
	s.msg.SpeakerSides = bd.SpeakerSides
	s.msgBackground = bd.Background
	s.msgBGM = ""
	s.mapSpeechBubble = bd.SpeechBubble
	s.game.prefetchDialogueAssets(bd)
}

// startDialogue は会話bdをすぐに始める。
func (s *FieldScene) startDialogue(bd BossDialogue) {
	s.applyDialogue(bd)
	s.beginMessage()
}

// イベントの暗転の長さ(秒)と速さ(1秒あたりの濃さ)。
const (
	cseFadeOutDelay = 0.3
	cseDarkDuration = 1.0
	cseFadeSpeed    = 1.0 / 0.4

	cutsceneWalkSpeed = 100.0 // 決まった道を歩く速さ(1秒あたり)
)

// イベントの暗転の段階(cseFadeMode)。
const (
	cseFadeNone     = iota
	cseFadeWait     // 歩いている(まだ暗くしない)
	cseFadeDarken   // 暗くなっていく
	cseFadeHold     // 真っ暗で待つ
	cseFadeBrighten // 明るくなっていく
)

type MoveStep struct {
	Dir  int
	Dist float64
}

type CollisionRect struct {
	X, Y, Width, Height float64
	// FromLayer は通れないレイヤーに置いた四角か(宝箱・レバーは false)。
	// レバーで出た橋などの上では通れる(leverPassAt)。
	FromLayer bool
	// Layer はそのレイヤーの番号(walkableOver の起点)。
	Layer int
}

type CollisionPolygon struct {
	Points []TiledPoint
	Layer  int // CollisionRect と同じ
}

type FieldScene struct {
	game      *Game
	tileMap   TiledMap
	tiles     []mapTile // GID(反転フラグを除く)ごとのタイルの絵
	tileBatch tileBatch
	// tileAnimMs はタイルアニメーションの時計(ミリ秒)。
	tileAnimMs        float64
	collisions        []CollisionRect
	collisionPolygons []CollisionPolygon
	minimapImg        *ebiten.Image
	minimapBuild      chan []byte
	playerCfg         FieldPlayerConfig
	px, py            float64
	dir               int
	animCount         int
	currentMap        string
	mapBGM            string
	msgBackground     string
	msgBGM            string // 会話で切り替えた曲(currentBGM参照)
	msgTexts          []EventCommand
	msgIndex          int
	isMsgActive       bool
	mapSpeechBubble   bool
	msgSkipConfirm    bool
	msgSkipConfirmIdx int
	msgSkipLockTicks  int
	autoMode          bool
	autoWaitElapsed   float64
	titleCallElapsed  float64 // 章のタイトルコールを出してからの秒数(field_title_call.go)
	titleCallNext     int     // タイトルコールの後に続く行(曲・背景の切り替えの後ろ)
	waitElapsed       float64 // 会話の「間」に入ってからの秒数(field_wait.go)
	msgLog            []EventCommand
	isLogActive       bool
	logScroll         scrollView
	logCursorIndex    int
	walkCooldown      float64
	safetyDistance    float64
	encounterWeight   float64
	autoSaveElapsed   float64

	encounterEffectActive    bool
	encounterEffectTimer     float64
	encounterSnapshot        *ebiten.Image
	encounterSnapshotPending bool
	pendingBattleStart       func()
	autoSaveThumbPending     bool
	isCutscene               bool
	cutsceneRoute            []MoveStep
	currentStepDist          float64
	justDefeatedBoss         int
	msg                      MessageSystem

	pendingAutoHealMessage       string // 空でなければ出す入ると全回復の案内
	skillUpgradeTutorialActive   bool
	skillUpgradeTutorialPage     int
	skillUpgradeTutorialSceneImg *ebiten.Image
	skillUpgradeTutorialOverlay  *ebiten.Image

	// skillUpgradeTutorialMockBattle is the throwaway BattleScene the level-
	// switch page (drawBattleLevelSwitchMockup) reuses across frames.
	skillUpgradeTutorialMockBattle *BattleScene

	stickPointer     *pointer   // スティックを動かしている指。触っていなければnil
	stickOrigin      touchPoint // スティックの台の真ん中
	stickDX, stickDY float64    // 台の真ん中からの倒し方
	isDashingNow     bool
	dashSEPlayed     bool
	dashIdleTime     float64 // ダッシュしていない時間（秒）。短い途切れでは効果音を鳴らし直さない

	cseFadeAlpha float64
	cseFadeMode  int // cseFadeNone など

	cseElapsed     float64
	cseDarkElapsed float64

	isItemGetActive       bool
	itemGetName           string
	itemGetSubLabel       string
	itemGetPlainMessage   bool
	itemGetAutoCloseTimer float64 // 0より大きければ、この秒数がたつまで閉じない

	wallFadeActive bool
	wallFadeKey    string
	wallFadeAlpha  float64
	wallAnimTick   int

	isDarknessActive bool
	darknessOverlay  *ebiten.Image

	nearExamineEvent bool
	nearDoorEvent    bool
	// nearLockedRooftopDoor はカギがそろう前の屋上のドアの前にいる(rooftop_key.go)。
	nearLockedRooftopDoor bool
	// pendingRooftopKey はボスの撃破後の会話が終わったら屋上のカギを見せる。
	pendingRooftopKey bool
	pendingDoorMap    string
	// preparedDoorMap は近づいたドアの行き先として準備(prepareMap)を始めたマップ。
	preparedDoorMap  string
	pendingDoorPoint string

	objectiveDoorX   float64
	objectiveDoorY   float64
	hasObjectiveDoor bool

	blocks       []*FieldBlock
	pushingBlock *FieldBlock // 今押しているブロック。押していなければnil
	nearBlock    *FieldBlock // すぐそばの、押せるブロック

	blockStepActive   bool
	blockStepElapsed  float64
	blockStepStartPX  float64
	blockStepStartPY  float64
	blockStepTargetPX float64
	blockStepTargetPY float64
	blockStepStartBX  float64
	blockStepStartBY  float64
	blockStepTargetBX float64
	blockStepTargetBY float64

	screenShakeX     float64
	screenShakeY     float64
	screenShakeTimer float64

	mapNameBannerActive  bool
	mapNameBannerText    string
	mapNameBannerElapsed float64
}

func NewRoomScene(game *Game, mapPath string, startX, startY float64, targetSpawnName string, startDir int) (*FieldScene, error) {
	return newRoomScene(game, mapPath, startX, startY, targetSpawnName, startDir, false)
}

// NewRoomSceneAfterBattle は戦闘からフィールドへ戻るときに使う。マップに
// 「入った」わけではないので、地名の表示と自動回復(autoheal)はしない。
func NewRoomSceneAfterBattle(game *Game, mapPath string, x, y float64, dir int) *FieldScene {
	scene, _ := newRoomScene(game, mapPath, x, y, "", dir, true)
	return scene
}

// mapCollisions は、通れないレイヤーの四角・多角形と、宝箱・レバーの四角(通れない)。
// マップのチェック(map_check_examine.go)でも同じものを使う。
func mapCollisions(tmap TiledMap) ([]CollisionRect, []CollisionPolygon) {
	var collisionRects []CollisionRect
	var collisionPolygons []CollisionPolygon
	for li, layer := range tmap.Layers {
		if !isBlockingLayer(layer) || layer.Type != "objectgroup" {
			continue
		}
		for _, obj := range layer.Objects {
			if len(obj.Polygon) > 0 {
				pts := make([]TiledPoint, len(obj.Polygon))
				for i, p := range obj.Polygon {
					pts[i] = TiledPoint{X: obj.X + p.X, Y: obj.Y + p.Y}
				}
				collisionPolygons = append(collisionPolygons, CollisionPolygon{Points: pts, Layer: li})
				continue
			}
			collisionRects = append(collisionRects, CollisionRect{
				X:         obj.X,
				Y:         obj.Y,
				Width:     obj.Width,
				Height:    obj.Height,
				FromLayer: true,
				Layer:     li,
			})
		}
	}
	for obj, p := range eventObjects(tmap.Layers) {
		if isChestObj(p) || isLeverObj(p) {
			collisionRects = append(collisionRects, CollisionRect{
				X:      obj.X,
				Y:      obj.Y,
				Width:  obj.Width,
				Height: obj.Height,
			})
		}
	}
	return collisionRects, collisionPolygons
}

func newRoomScene(game *Game, mapPath string, startX, startY float64, targetSpawnName string, startDir int, fromBattle bool) (*FieldScene, error) {
	tmap, err := loadTiledMap(mapPath)
	if err != nil {
		return nil, err
	}

	var blocks []*FieldBlock
	spawnX, spawnY := startX, startY
	spawnDir := startDir
	spawnFound := false

	for obj, p := range eventObjects(tmap.Layers) {
		if targetSpawnName != "" && obj.Name == targetSpawnName {
			spawnX = obj.X
			spawnY = obj.Y
			spawnFound = true
			if v, ok := objPropInt(obj, "dir"); ok {
				spawnDir = v
			}
			continue
		}

		if isBlockObj(p) && p["id"] != "" {
			bx, by := obj.X, obj.Y
			if pos, ok := game.BlockPositions[blockKey(mapPath, p["id"])]; ok {
				bx, by = pos[0], pos[1]
			}
			blocks = append(blocks, &FieldBlock{ID: p["id"], X: bx, Y: by, Width: obj.Width, Height: obj.Height})
		}
	}

	if targetSpawnName != "" && !spawnFound {
		return nil, fmt.Errorf("着地点 %q が %s にありません", targetSpawnName, mapPath)
	}

	collisionRects, collisionPolygons := mapCollisions(tmap)

	tiles, err := buildMapTiles(tmap)
	if err != nil {
		return nil, fmt.Errorf("タイルセット画像の読み込みに失敗しました(%s): %w", mapPath, err)
	}

	playerCfg, err := loadFieldPlayerConfig()
	if err != nil {
		return nil, err
	}

	scene := &FieldScene{
		game:              game,
		tileMap:           tmap,
		tiles:             tiles,
		playerCfg:         playerCfg,
		px:                spawnX,
		py:                spawnY,
		dir:               spawnDir,
		currentMap:        mapPath,
		safetyDistance:    64.0,
		autoSaveElapsed:   autoSaveIntervalSeconds,
		collisions:        collisionRects,
		collisionPolygons: collisionPolygons,
		blocks:            blocks,
	}

	scene.mapBGM = mapBGMPath(tmap)
	game.prefetchAroundMap(mapPath, tmap)

	// 地名の表示と入ると全回復は、ちがう地名の場所から入ったときだけ
	// (同じダンジョンの階を行き来しても出さない・回復しない)。案内も地名ごとに1回。
	area := areaName(tmap, mapPath)
	newArea := !fromBattle && area != game.lastAreaName

	if name, ok := tmap.mapDisplayName(); ok && newArea {
		scene.mapNameBannerActive = true
		scene.mapNameBannerText = name
	}

	if tmap.mapAutoHeal() && newArea {
		game.PlayerHP, game.PlayerMP = game.PlayerMaxHP, game.PlayerMaxMP
		if !game.SeenAutoHealMapIntro[area] {
			game.SeenAutoHealMapIntro[area] = true
			scene.pendingAutoHealMessage = autoHealIntroMessage(tmap)
		}
	}
	game.lastAreaName = area

	return scene, nil
}

// desiredBGM はシーン切り替えの画面フェードと同じ長さでマップBGMを
// フェードインさせる。ドア移動のような短い暗転(0.3秒)なら曲もさっと
// 切り替わり、タイトルからのニューゲーム(1.5秒)ならゆっくり立ち上がる。
func (s *FieldScene) desiredBGM(transitionDuration float64) (string, float64) {
	return s.currentBGM(), transitionDuration
}

// autoHealIntroMessage は入ると全回復のマップに初めて入ったときの案内。
// 地名が無いマップは「ここ」と言う。
func autoHealIntroMessage(tmap TiledMap) string {
	name, ok := tmap.mapDisplayName()
	if !ok {
		name = "ここ"
	}
	return name + "に入ると自動的に回復します"
}

const autoHealIntroMessageDuration = 2.5

// マップ入場時に左上へ表示する地名バナーの表示時間(フェード開始前)と、
// そこからフェードアウトし切るまでの時間。
const (
	mapNameBannerShowDuration = 2.2
	mapNameBannerFadeDuration = 0.8
)

// standingBoss は、しかけpが、マップに立っている(まだ倒していない)ボスなら、その番号を返す。
func (g *Game) standingBoss(p map[string]string) (bossID int, ok bool) {
	bossID, ok = propInt(p["bossid"])
	return bossID, ok && p["type"] == evTypeBoss && bossID >= 1 && bossID <= bossCount && !isBossDefeated(g, bossID)
}

func isBossDefeated(g *Game, bossID int) bool {
	if bossID < 1 || bossID > bossCount {
		return false
	}
	return g.BossDefeatedFlags[bossID-1]
}

func bossIndexFromEnemyType(enemyType string) (int, bool) {
	numStr, ok := strings.CutPrefix(enemyType, "boss_")
	if !ok {
		return -1, false
	}
	bossNum, err := strconv.Atoi(numStr)
	if err != nil || bossNum < 1 || bossNum > bossCount {
		return -1, false
	}
	return bossNum - 1, true
}

// saveToSlot は、画面で選んだ枠に手動でセーブして、結果の音を鳴らす。
func (s *FieldScene) saveToSlot(slot int) error {
	err := s.save(slot)
	s.game.saveThumbToFile(slot)
	if err != nil {
		s.game.Audio.PlaySEByKey("error")
	} else {
		s.game.Audio.PlaySEByKey("save_done")
	}
	return err
}

// save は今の状態をセーブスロットslotに書く。0はオートセーブ。
func (s *FieldScene) save(slot int) error {
	g := s.game
	data := SaveData{
		SlotID:                   slot,
		LocationName:             areaName(s.tileMap, s.currentMap),
		CurrentMap:               s.currentMap,
		PlayerX:                  s.px,
		PlayerY:                  s.py,
		PlayerDir:                s.dir,
		PlayerHP:                 g.PlayerHP,
		PlayerMaxHP:              g.PlayerMaxHP,
		PlayerMP:                 g.PlayerMP,
		PlayerMaxMP:              g.PlayerMaxMP,
		PlayerAtk:                g.PlayerAtk,
		PlayerMagicAtk:           g.PlayerMagicAtk,
		PlayerDef:                g.PlayerDef,
		PlayerMagicDef:           g.PlayerMagicDef,
		PlayerSpd:                g.PlayerSpd,
		PlayerLuck:               g.PlayerLuck,
		PlayerSP:                 g.PlayerSP,
		PlayerSkillLv:            g.PlayerSkillLv,
		PlayerSkillLvByName:      skillLevelsByName(g.PlayerSkillLv, currentSkillOrder()),
		BossDefeatedFlags:        g.BossDefeatedFlags,
		PlayerLv:                 g.PlayerLv,
		PlayerEXP:                g.PlayerEXP,
		PlayerNextEXP:            g.PlayerNextEXP,
		PlayTime:                 g.TotalPlayTime,
		SavedAt:                  time.Now().Format("2006/01/02"),
		Inventory:                g.Inventory,
		OpenedChests:             g.OpenedChests,
		UnlockedWalls:            g.UnlockedWalls,
		Keys:                     g.Keys,
		RaisedLevers:             g.RaisedLevers,
		SeenAutoHealMapIntro:     g.SeenAutoHealMapIntro,
		SeenEvents:               g.SeenEvents,
		SeenBattleTutorial:       g.SeenBattleTutorial,
		SeenGaugeTutorial:        g.SeenGaugeTutorial,
		SeenSkillUpgradeTutorial: g.SeenSkillUpgradeTutorial,
		BlockPositions:           g.BlockPositions,
		UnlockedBlockDoors:       g.UnlockedBlockDoors,
	}

	if slot == 0 {
		return writeAutoSave(data)
	}
	file, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return writeRuntimeFileAtomic(saveFilePath(slot), file)
}

// writeAutoSave はオートセーブを、前の物を残したまま次の番号のファイルに書いて、
// 正しく読めるか確かめる。
func writeAutoSave(data SaveData) error {
	data.AutoSaveGeneration = 1
	if latest, err := LoadGame(0); err == nil {
		data.AutoSaveGeneration = latest.AutoSaveGeneration + 1
	}
	file, err := marshalAutoSaveData(data)
	if err != nil {
		return err
	}
	path := autoSaveBackupPath(data.AutoSaveGeneration)
	if err := writeRuntimeFileAtomic(path, file); err != nil {
		return err
	}
	saved, err := loadGameFile(path)
	if err != nil {
		return fmt.Errorf("verify auto save: %w", err)
	}
	if saved.AutoSaveGeneration != data.AutoSaveGeneration {
		return fmt.Errorf("verify auto save: generation mismatch")
	}
	return nil
}

func (s *FieldScene) cameraPosition() (camX, camY float64) {
	anchorX, anchorY := s.playerCfg.CameraAnchorAt(s.px, s.py)
	return cameraAxis(anchorX, gameWidth, float64(s.tileMap.Width*s.tileMap.TileWidth)),
		cameraAxis(anchorY, gameHeight, float64(s.tileMap.Height*s.tileMap.TileHeight))
}

// cameraAxis は縦か横の、マップを描く位置。anchorを画面の真ん中に映すが、マップの
// 外は映さない。画面より小さいマップは真ん中に置く。
func cameraAxis(anchor, viewSize, mapSize float64) float64 {
	pos := (viewSize - mapSize) / 2
	if mapSize > viewSize {
		pos = max(viewSize-mapSize, min(viewSize/2-anchor, 0))
	}
	return math.Floor(pos + 0.5)
}

// chestKey はマップ内のオブジェクト1つを一意に識別するキーを返す。
// TiledのIDはレベル調整でオブジェクトを動かしても変わらない安定した
// 識別子なので、あればそれを使う。ID未設定(0)のときだけ従来通り座標に
// フォールバックする(コード内で手動組み立てしたTiledObject向けの保険で、
// Tiledで実際に配置したオブジェクトは常にID>0を持つ)。
func chestKey(mapPath string, obj TiledObject) string {
	if obj.ID != 0 {
		return fmt.Sprintf("%s|id%d", mapPath, obj.ID)
	}
	return fmt.Sprintf("%s|%.1f_%.1f", mapPath, obj.X, obj.Y)
}

// markChestOpened は宝箱を開けたことにする。もう開いていればfalse。
func (s *FieldScene) markChestOpened(obj TiledObject) bool {
	key := chestKey(s.currentMap, obj)
	if s.game.OpenedChests[key] {
		return false
	}
	s.game.OpenedChests[key] = true
	s.requestAutoSave()
	s.nearExamineEvent = false
	s.game.Audio.PlaySEByKey("treasure_open")
	return true
}

func (s *FieldScene) showEmptyChestMessage() {
	s.startDialogue(BossDialogue{Commands: []EventCommand{{Text: "何も入っていなかった"}}})
}

func (s *FieldScene) openChest(obj TiledObject, itemID string) {
	if !s.markChestOpened(obj) {
		return
	}

	def, ok := GetItemDef(itemID)
	if !ok {
		s.showEmptyChestMessage()
		return
	}
	s.game.AddItem(itemID, 1)
	s.openItemGetPopup(def.Name, "")
}

func (s *FieldScene) openItemGetPopup(itemName string, subLabel string) {
	s.openCenterMessagePopup(itemName)
	s.itemGetSubLabel = subLabel
	s.itemGetPlainMessage = false
	s.game.Audio.PlaySEByKey("item_get")
}

func (s *FieldScene) openCenterMessagePopup(message string) {
	s.itemGetName = message
	s.itemGetSubLabel = ""
	s.itemGetPlainMessage = true
	s.itemGetAutoCloseTimer = 0
	s.isItemGetActive = true
}

// openCenterMessagePopupTimed is like openCenterMessagePopup but ignores all
// player input (decide key, escape, tap) and instead closes itself once
// duration seconds have passed, so the player can't accidentally blow past
// the message out of habit (e.g. mashing the action key while walking).
func (s *FieldScene) openCenterMessagePopupTimed(message string, duration float64) {
	s.openCenterMessagePopup(message)
	s.itemGetAutoCloseTimer = duration
}

func (s *FieldScene) openKeyChest(obj TiledObject, keyName string) {
	if !s.markChestOpened(obj) {
		return
	}

	if keyName == "" {
		s.showEmptyChestMessage()
		return
	}

	s.game.Keys[keyName]++

	subLabel := ""
	if names, ok := loadWallKeyGroups()[keyName]; ok {
		subLabel = fmt.Sprintf("残り%d個", remainingKeysInGroup(names, s.game.Keys))
	}
	s.openItemGetPopup(keyName, subLabel)
}

const wallFadeDuration = 0.5

func (s *FieldScene) examineWall(obj TiledObject) {
	s.nearExamineEvent = false

	names := splitKeyNames(objProps(obj)["keys"])
	if remainingKeysInGroup(names, s.game.Keys) > 0 {
		s.game.Audio.PlaySEByKey("error")
		s.openCenterMessagePopup("ここから先に進むには鍵が必要なようだ")
		return
	}

	s.wallFadeActive = true
	s.wallFadeKey = chestKey(s.currentMap, obj)
	s.wallFadeAlpha = 1.0
}

func (s *FieldScene) updateWallFade(dt float64) {
	s.wallFadeAlpha -= dt / wallFadeDuration
	if s.wallFadeAlpha <= 0 {
		s.wallFadeAlpha = 0
		s.wallFadeActive = false
		s.game.UnlockedWalls[s.wallFadeKey] = true
		s.requestAutoSave()
		s.invalidateMinimap()
		s.game.Audio.PlaySEByKey("wall_disappear")
		s.openCenterMessagePopup("閉ざされた壁が解放された！")
	}
}

func (s *FieldScene) wallIsOpen(obj TiledObject) bool {
	if leverID := objProps(obj)["lever"]; leverID != "" {
		return s.game.RaisedLevers[leverID]
	}
	return s.game.UnlockedWalls[chestKey(s.currentMap, obj)]
}

func (s *FieldScene) pullLever(obj TiledObject) {
	s.nearExamineEvent = false
	if s.examinedOut(obj, objProps(obj)) {
		s.game.Audio.PlaySEByKey("error")
		return
	}
	id := objProps(obj)["id"]
	s.game.RaisedLevers[id] = !s.game.RaisedLevers[id]
	s.requestAutoSave()
	s.invalidateMinimap()
	s.game.Audio.PlaySEByKey("switch")
}

// chestFrameW/H は宝箱の絵(chest.png・key_chest.png)の1コマの大きさ(等倍)。
// chestDrawW/H は画面に描く大きさ。絵の全部が見えている。
const (
	chestFrameW, chestFrameH = 20, 16
	chestDrawW, chestDrawH   = chestFrameW * pixelArtScale, chestFrameH * pixelArtScale
)

const (
	// chestReachMargin は、主人公の足もとが宝箱の絵からこれだけ離れていても開けられる。
	// 隣の8マスの真ん中からは届き(要るのは最大10px)、2マス離れると届かない(34px以上要る)。
	chestReachMargin = 16.0
	// leverSideMargin は、足もとの真ん中がレバーの列から左右にこれだけ外れていても引ける。
	// 隣の列の真ん中までは16px、2つ隣の列の真ん中までは48px。その間の真ん中(1マス)にして、
	// 宝箱と同じく斜め下のマスからも引けるようにしている(2つ隣の列からは引けない)。
	leverSideMargin = 32.0
	// leverBelowMargin は、レバーの下の床のマスから、これだけ下にいても引ける。
	leverBelowMargin = 4.0
)

// chestBodyRect は宝箱の絵が見えている四角。ここは通れない。絵は置いた四角の真ん中に
// 置く(1マスの四角で置けば、マスの真ん中に来る。map_check.go が1マスか確かめる)。
func chestBodyRect(obj TiledObject) (left, top, right, bottom float64) {
	x := obj.X + (obj.Width-chestDrawW)/2
	y := obj.Y + (obj.Height-chestDrawH)/2
	return x, y, x + chestDrawW, y + chestDrawH
}

// feetRect は、しかけに手が届くかを測る足もとの四角。当たり判定の四角は向きで横に
// ずれるので、その場で向きを変えただけで届いたりしないように、下向きのものを使う。
func (s *FieldScene) feetRect() (left, top, right, bottom float64) {
	return s.playerCfg.CollisionRectForDirAt(0, s.px, s.py)
}

// playerCanReachChest は、主人公の足もとが宝箱のすぐそばにあるか。
func (s *FieldScene) playerCanReachChest(obj TiledObject) bool {
	l, t, r, b := s.feetRect()
	cl, ct, cr, cb := chestBodyRect(obj)
	m := chestReachMargin
	return rectsOverlap(l, t, r, b, cl-m, ct-m, cr+m, cb+m)
}

// playerCanReachLever は、主人公がレバーの下の床(leverReachObj)か、その左右のマス
// (斜め下)に立っているか。2つ隣の列や、もう1マス下からは引けない。
func (s *FieldScene) playerCanReachLever(obj TiledObject) bool {
	l, t, r, b := s.feetRect()
	cx := (l + r) / 2
	if cx < obj.X-leverSideMargin || cx > obj.X+obj.Width+leverSideMargin || b <= obj.Y {
		return false
	}
	// 下の壁をたどるのは重いので、縦の範囲は最後に調べる。
	reach := s.leverReachObj(obj)
	return t < reach.Y+reach.Height+leverBelowMargin
}

// leverMaxWallTiles は、壁のレバーの下に続く壁を何マスまでたどるか。
const leverMaxWallTiles = 4

// leverReachObj はレバーを引ける範囲(これに leverSideMargin と leverBelowMargin を足す)。
// 壁に付いたレバーは、下に続く壁をたどって最初の床のマスまで広げる。
// 壁の高さにかかわらず、レバーの下の床に立てば調べられる。
func (s *FieldScene) leverReachObj(obj TiledObject) TiledObject {
	th := float64(s.tileMap.TileHeight)
	bottom := obj.Y + obj.Height
	for k := range leverMaxWallTiles {
		// 1マスの内側を少し狭めて、となりのマスの壁を拾わないようにする。
		top := bottom + float64(k)*th
		if !s.rectHitsTerrain(obj.X+1, top+1, obj.X+obj.Width-1, top+th-1) {
			obj.Height = top + th - obj.Y
			return obj
		}
	}
	return obj
}

func (s *FieldScene) invalidateMinimap() {
	s.minimapImg = nil
}

func (s *FieldScene) startMinimapBuild() {
	if s.minimapImg != nil || s.minimapBuild != nil {
		return
	}
	s.minimapBuild = make(chan []byte, 1)
	go func() { s.minimapBuild <- buildMinimapPixels(s) }()
}

// finishMinimapBuild は、ミニマップができていれば画像にする。まだならfalse。
func (s *FieldScene) finishMinimapBuild() bool {
	if s.minimapImg != nil {
		return true
	}
	select {
	case pixels := <-s.minimapBuild:
		s.minimapImg = ebiten.NewImage(s.tileMap.Width, s.tileMap.Height)
		s.minimapImg.WritePixels(pixels)
		s.minimapBuild = nil
		return true
	default:
		return false
	}
}

func (s *FieldScene) updateDarkness() {
	s.isDarknessActive = false
	for obj, p := range eventObjects(s.tileMap.Layers) {
		if p["type"] == evTypeDarkness && !s.game.RaisedLevers[p["lever"]] && s.feetIn(obj, 0) {
			s.isDarknessActive = true
			return
		}
	}
}

// updateObjectiveGuide は次の目的地へ向かうドアの位置を調べる。メニューの
// ミニマップに出すだけなので、メニューを開くときに呼ぶ。
func (s *FieldScene) updateObjectiveGuide() {
	s.hasObjectiveDoor = false

	loc, ok := s.game.CurrentObjectiveLocation()
	if !ok {
		return
	}
	if door, ok := FindNextDoorTowards(s.currentMap, loc.MapPath); ok {
		s.objectiveDoorX, s.objectiveDoorY = door.DoorX, door.DoorY
		s.hasObjectiveDoor = true
	}
}
