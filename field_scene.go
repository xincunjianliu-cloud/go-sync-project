package main

import (
	"encoding/json"
	"fmt"
	"math"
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
	if name, ok := m.mapDisplayName(); ok && name != "" {
		return name
	}
	return mapPath
}

// mapAutoHeal はマップ全体のカスタムプロパティ"autoheal"(bool)の値を返す。
// trueにすると、ちがう地名の場所からこのマップに入ったときにパーティが
// 全回復する(ダンジョンの入り口などに使う想定。newRoomScene)。省略時はfalse。
func (m TiledMap) mapAutoHeal() bool {
	for _, p := range m.Properties {
		if strings.EqualFold(p.Name, "autoheal") {
			b, _ := propBool(p.Value)
			return b
		}
	}
	return false
}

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
	// Layers はグループレイヤー(Tiledのフォルダ)の中身。読み込み時に
	// flattenLayerGroups で平らに並べ直すので、ゲームの処理では空。
	Layers []TiledLayer `json:"layers"`
}

// flattenLayerGroups はグループレイヤーの中身を、Tiledの重なり順のまま
// 1列に並べ直す。グループを非表示にすると中も非表示、不透明度は掛け合わせる
// (Tiledの見た目と同じ)。
func flattenLayerGroups(layers []TiledLayer) []TiledLayer {
	hasGroup := false
	for _, l := range layers {
		if l.Type == "group" {
			hasGroup = true
			break
		}
	}
	if !hasGroup {
		return layers
	}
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
	// 入る。読み込み時に従来の名札に読み替える(tiled_classes.go)。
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
	Type  string `json:"type"`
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

// objPropInt と propBool は、Tiledで種類をstringのまま数字や"true"を
// 書いた場合も受け付ける(名札を足したときの既定がstringのため)。
func objPropInt(obj TiledObject, name string) (int, bool) {
	name = strings.ToLower(name)
	for _, p := range obj.Properties {
		if strings.ToLower(p.Name) == name {
			return propInt(p.Value)
		}
	}
	return 0, false
}

func propInt(v any) (int, bool) {
	switch v := v.(type) {
	case float64:
		return int(v), true
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n, true
		}
	}
	return 0, false
}

func propBool(v any) (bool, bool) {
	switch v := v.(type) {
	case bool:
		return v, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

func objContains(obj TiledObject, x, y float64) bool {
	return x >= obj.X && x <= obj.X+obj.Width && y >= obj.Y && y <= obj.Y+obj.Height
}

func objContainsMargin(obj TiledObject, x, y, margin float64) bool {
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
// 2回目以降用のセリフ(event_story_系なら"<id>_repeat"、直書きテキスト系なら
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

func (s *FieldScene) applyDialogue(bd BossDialogue) {
	s.msgTexts = bd.Commands
	s.msg.SpeakerSides = bd.SpeakerSides
	s.msgBackground = bd.Background
	s.msgBGM = ""
	s.mapSpeechBubble = bd.SpeechBubble
	s.game.prefetchDialogueAssets(bd)
}

func (s *FieldScene) applyCutsceneMessage() {
	if s.cutsceneHasBossID {
		bd := GetEventCommands(s.cutsceneMessage, s.game)
		bossType := strings.TrimPrefix(s.cutsceneMessage, "event_")
		bd.Commands = append(bd.Commands, EventCommand{
			Speaker: systemSpeaker,
			Text:    cmdStartBattlePrefix + bossType,
		})
		s.applyDialogue(bd)
		return
	}
	// トリガー型の演出は一度発火したら二度と発火しない(呼び出し元でSeenEvents
	// により再発火自体をブロックしている)ので、2回目以降セリフの分岐は不要。
	s.applyDialogue(resolveEventDialogue(s.cutsceneMessage, "", false))
}

// イベントの暗転の長さ(秒)と速さ(1秒あたりの濃さ)。
const (
	cseFadeOutDelay = 0.3
	cseDarkDuration = 1.0
	cseFadeSpeed    = 1.0 / 0.4
)

type EnemyField struct {
	x, y float64
	Type string
}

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
	game    *Game
	tileMap TiledMap
	// depthBaseCache は前後が入れ替わるレイヤーの足もとの行(field_depth_layer.go)。
	depthBaseCache map[int][]int
	// tileImgs はGID(反転フラグを除く)ごとのタイル画像。使われていないGIDはnil。
	tileImgs []*ebiten.Image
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
	enemies           []*EnemyField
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
	cutsceneMessage          string
	cutsceneHasBossID        bool
	cutsceneRoute            []MoveStep
	routeIndex               int
	currentStepDist          float64
	justDefeatedBoss         int
	msg                      MessageSystem

	pendingAutoHealMessage       string // 空でなければ出す入ると全回復の案内
	skillUpgradeTutorialActive   bool
	skillUpgradeTutorialPage     int
	skillUpgradeTutorialSceneImg *ebiten.Image
	skillUpgradeTutorialOverlay  *ebiten.Image

	// skillUpgradeTutorialMockBattle is the throwaway BattleScene the level-
	// switch page (drawBattleLevelSwitchMockup) reuses across frames so its
	// drawSkillSubMenu's own scratch buffer (skillSubMenuImg) isn't
	// reallocated - a fresh GPU texture - every single Draw call.
	skillUpgradeTutorialMockBattle *BattleScene

	touchStickActive   bool
	touchStickDX       float64
	touchStickDY       float64
	touchStickOriginX  float64
	touchStickOriginY  float64
	touchStickTouchID  ebiten.TouchID
	touchStickUseMouse bool
	isDashingNow       bool
	dashSEPlayed       bool
	dashIdleTime       float64 // ダッシュしていない時間（秒）。短い途切れでは効果音を鳴らし直さない

	cseFadeAlpha float64
	cseFadeMode  int

	cseElapsed     float64
	cseDarkElapsed float64

	isChoiceActive  bool
	choiceQuestion  string
	choiceOptions   []string
	choiceIndex     int
	choiceTapArmed  bool // 選択肢を1回タップして選んだか(2回目で決定)
	onChoiceConfirm func(selected int)
	choiceAnchorX   float64
	choiceAnchorY   float64

	isItemGetActive       bool
	itemGetName           string
	itemGetSubLabel       string
	itemGetPlainMessage   bool
	itemGetAutoCloseOnly  bool
	itemGetAutoCloseTimer float64

	wallFadeActive bool
	wallFadeKey    string
	wallFadeAlpha  float64
	wallAnimTick   int

	isDarknessActive bool
	darknessRadius   float64
	darknessOverlay  *ebiten.Image

	onDarkCallback         func()
	onFadeCompleteCallback func()
	nearExamineEvent       bool
	nearDoorEvent          bool
	// nearLockedRooftopDoor はカギがそろう前の屋上のドアの前にいる(rooftop_key.go)。
	nearLockedRooftopDoor bool
	// pendingRooftopKey はボスの撃破後の会話が終わったら屋上のカギを見せる。
	pendingRooftopKey bool
	pendingDoorMap    string
	// preparedDoorMap は近づいたドアの行き先として準備(prepareMap)を始めたマップ。
	preparedDoorMap  string
	pendingDoorPoint string
	pendingDoorX     float64
	pendingDoorY     float64
	pendingDoorDir   int

	objectiveDoorX   float64
	objectiveDoorY   float64
	hasObjectiveDoor bool

	blocks         []*FieldBlock
	isPushingBlock bool
	pushingBlockID string
	nearBlockID    string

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

	screenShakeX      float64
	screenShakeY      float64
	screenShakeTimer  float64
	screenShakeMaxDur float64
	screenShakePower  float64

	mapNameBannerActive  bool
	mapNameBannerText    string
	mapNameBannerElapsed float64
}

func NewRoomScene(game *Game, mapPath string, startX, startY float64, targetSpawnName string, startDir int) (*FieldScene, error) {
	return newRoomScene(game, mapPath, startX, startY, targetSpawnName, startDir, false)
}

// NewRoomSceneAfterBattle は戦闘からフィールドへ戻るときに使う。マップに
// 「入った」わけではないので、地名の表示と自動回復(autoheal)はしない。
func NewRoomSceneAfterBattle(game *Game, mapPath string, x, y float64, dir int) (*FieldScene, error) {
	return newRoomScene(game, mapPath, x, y, "", dir, true)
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

	var roomEnemies []*EnemyField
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

		if bossID, ok := objPropInt(obj, "bossid"); ok && p["type"] == "boss" && !isBossDefeated(game, bossID) {
			roomEnemies = append(roomEnemies, &EnemyField{
				x:    obj.X,
				y:    obj.Y,
				Type: fmt.Sprintf("boss_%d", bossID),
			})
		}
	}

	collisionRects, collisionPolygons := mapCollisions(tmap)

	var blocks []*FieldBlock
	for obj, p := range eventObjects(tmap.Layers) {
		if isBlockObj(p) && p["id"] != "" {
			bx, by := obj.X, obj.Y
			if pos, ok := game.BlockPositions[blockKey(mapPath, p["id"])]; ok {
				bx, by = pos[0], pos[1]
			}
			blocks = append(blocks, &FieldBlock{ID: p["id"], X: bx, Y: by, Width: obj.Width, Height: obj.Height})
		}
	}

	if targetSpawnName != "" && !spawnFound {
		spawnX = 190
		spawnY = 320
	}

	tileImgs, err := buildMapTileImages(tmap)
	if err != nil {
		return nil, fmt.Errorf("タイルセット画像の読み込みに失敗しました(%s): %w", mapPath, err)
	}

	playerCfg, playerSheet, err := LoadFieldPlayerConfig(fieldPlayerConfigPath)
	if err != nil {
		return nil, err
	}
	game.SpriteSheet = playerSheet

	scene := &FieldScene{
		game:              game,
		tileMap:           tmap,
		tileImgs:          tileImgs,
		playerCfg:         playerCfg,
		px:                spawnX,
		py:                spawnY,
		dir:               spawnDir,
		enemies:           roomEnemies,
		currentMap:        mapPath,
		safetyDistance:    64.0,
		autoSaveElapsed:   autoSaveIntervalSeconds,
		collisions:        collisionRects,
		collisionPolygons: collisionPolygons,
		touchStickTouchID: touchStickNoTouch,
		touchStickOriginX: touchPadCenterX,
		touchStickOriginY: touchPadCenterY,
		blocks:            blocks,
	}

	scene.msg.WindowImg = game.WindowImg

	scene.mapBGM, _ = mapBGMPath(tmap)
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
		scene.healParty()
		if game.SeenAutoHealMapIntro == nil {
			game.SeenAutoHealMapIntro = make(map[string]bool)
		}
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
func (s *FieldScene) desiredBGM(transitionDuration float64) (string, float64, bool) {
	return s.currentBGM(), transitionDuration, false
}

var globalActiveFieldInstanceForSave *FieldScene

// autoHealIntroMessage は入ると全回復のマップに初めて入ったときの案内。
// 地名が無いマップは「ここ」と言う。
func autoHealIntroMessage(tmap TiledMap) string {
	name, ok := tmap.mapDisplayName()
	if !ok || name == "" {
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

// locationNameFromMap はセーブデータに記録する地名を返す。マップ全体の
// カスタムプロパティ"displayname"があればそれを使い、無ければマップの
// パスをそのまま表示名として使う。
func locationNameFromMap(mapPath string) string {
	tmap, err := loadTiledMap(mapPath)
	if err != nil {
		return mapPath
	}
	if name, ok := tmap.mapDisplayName(); ok {
		return name
	}
	return mapPath
}

func isBossDefeated(g *Game, bossID int) bool {
	if bossID < 1 || bossID > 4 {
		return false
	}
	return g.BossDefeatedFlags[bossID-1]
}

func bossIndexFromEnemyType(enemyType string) (int, bool) {
	numStr, ok := strings.CutPrefix(enemyType, "boss_")
	bossNum, err := strconv.Atoi(numStr)
	if !ok || err != nil || bossNum < 1 || bossNum > 4 {
		return -1, false
	}
	return bossNum - 1, true
}

func SaveGame(slot int, mapPath string, x, y float64, hp [4]int) error {
	if globalActiveFieldInstanceForSave == nil || globalActiveFieldInstanceForSave.game == nil {
		return fmt.Errorf("game instance not found")
	}
	g := globalActiveFieldInstanceForSave.game

	data := SaveData{
		SlotID:                   slot,
		LocationName:             locationNameFromMap(mapPath),
		CurrentMap:               mapPath,
		PlayerX:                  x,
		PlayerY:                  y,
		PlayerDir:                globalActiveFieldInstanceForSave.dir,
		PlayerHP:                 hp,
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
		PlayerSkillLvByName:      skillLevelsByName(g.PlayerSkillLv, currentSkillOrder),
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

	path := saveFilePath(slot)
	if slot == 0 {
		if latest, err := LoadGame(0); err == nil {
			if latest.AutoSaveGeneration == ^uint64(0) {
				return fmt.Errorf("auto save generation exhausted")
			}
			data.AutoSaveGeneration = latest.AutoSaveGeneration + 1
		} else {
			data.AutoSaveGeneration = 1
		}
	}
	var file []byte
	var err error
	if slot == 0 {
		file, err = marshalAutoSaveData(data)
		if err != nil {
			return err
		}
		path = autoSaveBackupPath(data.AutoSaveGeneration)
	} else {
		file, err = json.MarshalIndent(data, "", "  ")
		if err != nil {
			return err
		}
	}
	if err := writeRuntimeFileAtomic(path, file); err != nil {
		return err
	}
	if slot == 0 {
		saved, err := loadGameFile(path)
		if err != nil {
			return fmt.Errorf("verify auto save: %w", err)
		}
		if saved.AutoSaveGeneration != data.AutoSaveGeneration {
			return fmt.Errorf("verify auto save: generation mismatch")
		}
	}
	return nil
}

func (s *FieldScene) cameraPosition() (camX, camY float64) {
	anchorX, anchorY := s.playerCfg.CameraAnchorAt(s.px, s.py)

	camX = float64(gameWidth)/2 - anchorX
	camY = float64(gameHeight)/2 - anchorY

	mapPxW := float64(s.tileMap.Width * s.tileMap.TileWidth)
	mapPxH := float64(s.tileMap.Height * s.tileMap.TileHeight)

	if mapPxW > float64(gameWidth) {
		minCamX := float64(gameWidth) - mapPxW
		maxCamX := 0.0
		if camX > maxCamX {
			camX = maxCamX
		}
		if camX < minCamX {
			camX = minCamX
		}
	} else {
		camX = (float64(gameWidth) - mapPxW) / 2
	}

	if mapPxH > float64(gameHeight) {
		minCamY := float64(gameHeight) - mapPxH
		maxCamY := 0.0
		if camY > maxCamY {
			camY = maxCamY
		}
		if camY < minCamY {
			camY = minCamY
		}
	} else {
		camY = (float64(gameHeight) - mapPxH) / 2
	}

	camX = math.Floor(camX + 0.5)
	camY = math.Floor(camY + 0.5)

	return camX, camY
}

func (s *FieldScene) healParty() {
	for i := range 4 {
		s.game.PlayerHP[i] = s.game.PlayerMaxHP[i]
		s.game.PlayerMP[i] = s.game.PlayerMaxMP[i]
	}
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
	if s.game.OpenedChests == nil {
		s.game.OpenedChests = make(map[string]bool)
	}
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
	s.msgTexts = []EventCommand{{Text: "何も入っていなかった"}}
	s.msgIndex = 0
	s.beginMessage()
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
	s.itemGetName = itemName
	s.itemGetSubLabel = subLabel
	s.itemGetPlainMessage = false
	s.isItemGetActive = true
	s.game.Audio.PlaySEByKey("item_get")
}

func (s *FieldScene) openCenterMessagePopup(message string) {
	s.itemGetName = message
	s.itemGetSubLabel = ""
	s.itemGetPlainMessage = true
	s.itemGetAutoCloseOnly = false
	s.itemGetAutoCloseTimer = 0
	s.isItemGetActive = true
}

// openCenterMessagePopupTimed is like openCenterMessagePopup but ignores all
// player input (decide key, escape, tap) and instead closes itself once
// duration seconds have passed, so the player can't accidentally blow past
// the message out of habit (e.g. mashing the action key while walking).
func (s *FieldScene) openCenterMessagePopupTimed(message string, duration float64) {
	s.openCenterMessagePopup(message)
	s.itemGetAutoCloseOnly = true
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

	if s.game.Keys == nil {
		s.game.Keys = make(map[string]int)
	}
	s.game.Keys[keyName]++
	s.requestAutoSave()

	subLabel := ""
	if names, ok := loadWallKeyGroups()[keyName]; ok {
		subLabel = fmt.Sprintf("残り%d個", remainingKeysInGroup(names, s.game.Keys))
	}
	s.openItemGetPopup(keyName, subLabel)
}

const wallFadeDuration = 0.5

func (s *FieldScene) examineWall(obj TiledObject) {
	if s.game.UnlockedWalls == nil {
		s.game.UnlockedWalls = make(map[string]bool)
	}

	key := chestKey(s.currentMap, obj)
	if s.game.UnlockedWalls[key] {
		return
	}

	names := splitKeyNames(objProps(obj)["keys"])
	missing := remainingKeysInGroup(names, s.game.Keys)

	s.nearExamineEvent = false

	if missing > 0 {
		s.game.Audio.PlaySEByKey("error")
		s.openCenterMessagePopup("ここから先に進むには鍵が必要なようだ")
		return
	}

	s.wallFadeActive = true
	s.wallFadeKey = key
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
	if s.game.RaisedLevers == nil {
		s.game.RaisedLevers = make(map[string]bool)
	}

	id := objProps(obj)["id"]

	s.nearExamineEvent = false
	if objProps(obj)["oneway"] == "true" && s.game.RaisedLevers[id] {
		s.game.Audio.PlaySEByKey("error")
		return
	}
	s.game.RaisedLevers[id] = !s.game.RaisedLevers[id]
	s.requestAutoSave()
	s.invalidateMinimap()
	s.game.Audio.PlaySEByKey("switch")
}

// 宝箱の絵(chest.png・key_chest.png)の1コマの大きさ。絵の全部が見えている。
const chestFrameW, chestFrameH = 40, 32

const (
	// chestReachMargin は、主人公の足もとが宝箱の絵からこれだけ離れていても開けられる。
	// 隣の8マスの真ん中からは、どの向きでも届く(要るのは最大12px)。
	// 2マス離れると届かない(24px以上要る)。その間の真ん中(半マス)にしている。
	chestReachMargin = 16.0
	// leverSideMargin は、足もとの真ん中がレバーの列から左右にこれだけ外れていても引ける。
	// 隣の列の真ん中までは16px、2つ隣の列の真ん中までは48px。その間の真ん中(1マス)にして、
	// 宝箱と同じく斜め下のマスからも引けるようにしている(2つ隣の列からは引けない)。
	leverSideMargin = 32.0
	// leverBelowMargin は、レバーの下の床のマスから、これだけ下にいても引ける。
	leverBelowMargin = 4.0
)

// chestBodyRect は宝箱の絵が見えている四角。ここは通れない。
func (s *FieldScene) chestBodyRect(obj TiledObject) (left, top, right, bottom float64) {
	x, y := s.objImageTopLeft(obj, chestFrameW, chestFrameH)
	return x, y, x + chestFrameW, y + chestFrameH
}

// playerCanReachChest は、主人公の足もとが宝箱のすぐそばにあるか。
func (s *FieldScene) playerCanReachChest(obj TiledObject) bool {
	l, t, r, b := s.collisionRectAt(s.px, s.py)
	cl, ct, cr, cb := s.chestBodyRect(obj)
	m := chestReachMargin
	return rectsOverlap(l, t, r, b, cl-m, ct-m, cr+m, cb+m)
}

// playerCanReachLever は、主人公がレバーの下の床(leverReachObj)か、その左右のマス
// (斜め下)に立っているか。2つ隣の列や、もう1マス下からは引けない。
// 足もとの四角は向きで横にずれる(右向きで10px)ので、向きによらない下向きの四角で
// 測る。ずれたままだと、2つ左の列から右を向くだけで引けてしまう。
func (s *FieldScene) playerCanReachLever(obj TiledObject) bool {
	reach := s.leverReachObj(obj)
	l, t, r, b := s.playerCfg.CollisionRectForDirAt(0, s.px, s.py)
	cx := (l + r) / 2
	return cx >= reach.X-leverSideMargin && cx <= reach.X+reach.Width+leverSideMargin &&
		t < reach.Y+reach.Height+leverBelowMargin && b > reach.Y
}

// leverMaxWallTiles は、壁のレバーの下に続く壁を何マスまでたどるか。
const leverMaxWallTiles = 4

// leverReachObj はレバーを調べられる範囲(これに chestTriggerMargin を足す)。
// 壁に付いたレバーは、下に続く壁をたどって最初の床のマスまで広げる。
// 壁の高さにかかわらず、レバーの下の床に立てば調べられる。
func (s *FieldScene) leverReachObj(obj TiledObject) TiledObject {
	th := float64(s.tileMap.TileHeight)
	if th <= 0 || s.tileMap.TileWidth <= 0 {
		return obj
	}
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
	if s == nil || s.minimapImg != nil || s.minimapBuild != nil ||
		s.tileMap.Width <= 0 || s.tileMap.Height <= 0 ||
		s.tileMap.TileWidth <= 0 || s.tileMap.TileHeight <= 0 {
		return
	}
	s.minimapBuild = make(chan []byte, 1)
	go func() {
		s.minimapBuild <- buildMinimapPixels(s)
		close(s.minimapBuild)
	}()
}

func (s *FieldScene) finishMinimapBuild() bool {
	if s == nil || s.minimapImg != nil ||
		s.tileMap.Width <= 0 || s.tileMap.Height <= 0 ||
		s.tileMap.TileWidth <= 0 || s.tileMap.TileHeight <= 0 {
		return true
	}
	if s.minimapBuild == nil {
		return false
	}
	select {
	case pixels, ok := <-s.minimapBuild:
		if !ok {
			s.minimapBuild = nil
			return false
		}
		s.minimapImg = ebiten.NewImage(s.tileMap.Width, s.tileMap.Height)
		s.minimapImg.WritePixels(pixels)
		s.minimapBuild = nil
		return true
	default:
		return false
	}
}

const defaultDarknessRadius = 110.0

func (s *FieldScene) updateDarkness() {
	s.isDarknessActive = false

	for obj, p := range eventObjects(s.tileMap.Layers) {
		if p["type"] != "darkness" {
			continue
		}
		if leverID := p["lever"]; leverID != "" && s.game.RaisedLevers[leverID] {
			continue
		}
		if !objContains(obj, s.px, s.py) {
			continue
		}

		s.isDarknessActive = true
		s.darknessRadius = defaultDarknessRadius
		return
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
	if loc.MapPath == s.currentMap {
		return
	}

	door, ok := FindNextDoorTowards(s.currentMap, loc.MapPath)
	if !ok {
		return
	}
	s.objectiveDoorX = door.DoorX
	s.objectiveDoorY = door.DoorY
	s.hasObjectiveDoor = true
}
