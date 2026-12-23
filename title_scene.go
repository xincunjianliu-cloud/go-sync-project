package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	fadeTimeNewGame  = 1.5
	fadeTimeContinue = 1.0
)

type TitleScene struct {
	game           *Game
	menuIndex      int
	hasSaveFile    bool
	confirmExit    bool
	exitConfirmIdx int
	inputLockTicks int
	// menuTapArmed は、メニューを1回タップして選んだか(1回目は選ぶだけ、2回目で決定)。
	menuTapArmed bool
}

func NewTitleScene(game *Game) *TitleScene {
	hasSave := hasSaveData()

	initialIndex := 0
	if hasSave {
		initialIndex = 1
	}

	return &TitleScene{
		game:        game,
		menuIndex:   initialIndex,
		hasSaveFile: hasSave,
	}
}

// hasSaveData は「つづきから」で読み込めるものがあるか。手動セーブをしていなくても、
// 読めるオートセーブがあれば続きから遊べる。
func hasSaveData() bool {
	for i := 1; i <= maxSaveSlots; i++ {
		if runtimeFileExists(saveFilePath(i)) {
			return true
		}
	}
	_, err := LoadGame(0)
	return err == nil
}

// desiredBGM はゲームオーバーからタイトルに戻る場合など、画面フェードを
// 伴う遷移でタイトルBGMをフェードインさせる。起動直後の初回表示は
// game.go側で直接PlayBGMFadeInしているため、ここは通らない。
func (s *TitleScene) desiredBGM(transitionDuration float64) (string, float64, bool) {
	return bgmTitle, transitionDuration, false
}

func (s *TitleScene) Update(dt float64) Scene {
	if s == nil {
		return s
	}

	if s.confirmExit {
		switch pollYesNoDialog(s.game, &s.exitConfirmIdx, &s.inputLockTicks, true) {
		case confirmYes:
			os.Exit(0)
		case confirmNo:
			s.confirmExit = false
		}
		return s
	}

	menuCount := 3
	if s.hasExitOption() {
		menuCount++
	}
	if moveListIndex(&s.menuIndex, menuStepY(), menuCount) {
		s.game.Audio.PlaySEByKey("cursor")
	}

	tappedIdx, tappedOk := s.hitTestMainMenu()
	tapped := tapArmSelectOrConfirm(tappedIdx, tappedOk, &s.menuIndex, &s.menuTapArmed, s.game.Audio)

	if isConfirmKeyPressed() || tapped {
		// オプションや終了の確認から戻ったときも、1回目のタップは選ぶだけ。
		s.menuTapArmed = false
		switch s.menuIndex {
		case 0:
			if s.game.heavyAssetsErr != nil {
				s.game.Audio.PlaySEByKey("error")
				return s
			}
			s.game.Audio.PlaySEByKey("game_start")
			// ロード地点。最初のマップで使う画像と曲をそろえてから組み立てる。
			s.game.ChangeSceneAtLoadPoint(startMapPath, func() Scene {
				s.game.ResetForNewGame()
				field, err := NewRoomScene(s.game, startMapPath, 0, 0, "start_point", 0)
				if err != nil {
					return nil
				}
				field.applyDialogue(resolveEventDialogue(storyTextPrefix+"opening", "", false))
				field.msgIndex = 0
				field.beginMessage()
				return field
			}, fadeTimeNewGame)
			return s

		case 1:
			if !s.hasSaveFile {
				s.game.Audio.PlaySEByKey("error")
				return s
			}
			if s.game.heavyAssetsErr != nil {
				s.game.Audio.PlaySEByKey("error")
				return s
			}
			s.game.Audio.PlaySEByKey("game_start")
			s.game.ChangeSceneWhenReady(func() Scene {
				return NewLoadSlotScene(s.game, s)
			}, fadeTimeBattleOut)
			return s
		case 2:
			s.game.Audio.PlaySEByKey("decide")
			s.game.Audio.PlaySEByKey("menu_open")
			options := NewMenuScene(s.game, s)
			options.menuState = menuStateOption
			options.titleOptions = true
			return options
		case 3:
			if !s.hasExitOption() {
				return s
			}
			s.game.Audio.PlaySEByKey("decide")
			s.confirmExit = true
			s.exitConfirmIdx = 1
			lockDialogInput(&s.inputLockTicks)
		}
	}
	return s
}

func (s *TitleScene) hasExitOption() bool {
	return runtime.GOOS != "js"
}

// タイトル画面のメニュー(はじめから など)の文字の大きさと並び。
const (
	titleMenuFontSize   = 28.0
	titleMenuStepY      = 50.0
	titleMenuTapHeight  = 38.0
	titleMenuStartY     = 345.0 // 「ゲームを終了する」が無いとき(ブラウザ版)
	titleMenuStartYExit = 300.0 // 「ゲームを終了する」があるとき
)

func (s *TitleScene) menuStartY() float64 {
	if s.hasExitOption() {
		return titleMenuStartYExit
	}
	return titleMenuStartY
}

func (s *TitleScene) hitTestMainMenu() (int, bool) {
	face := s.game.FontFace(titleMenuFontSize)
	centerX := float64(gameWidth) / 2
	startY := s.menuStartY()
	rects := []tapRect{
		centeredTextRect(centerX, startY, "はじめから", face, titleMenuTapHeight),
		centeredTextRect(centerX, startY+titleMenuStepY, "つづきから", face, titleMenuTapHeight),
		centeredTextRect(centerX, startY+titleMenuStepY*2, "オプション", face, titleMenuTapHeight),
	}
	if s.hasExitOption() {
		rects = append(rects, centeredTextRect(centerX, startY+titleMenuStepY*3, "ゲームを終了する", face, titleMenuTapHeight))
	}
	return hitTestTapRects(rects)
}

// タイトル画面下部の「ホーム画面に追加」案内（showInstallHint参照）。
const (
	titleInstallHintY        = 498.0
	titleInstallHintFontSize = 16.0
	titleMenuHeadingX        = 8.0
	titleMenuHeadingY        = 8.0
	titleMenuHeadingFontSize = 30.0
)

// titleBackgroundColor はタイトル画面と、そこから開くオプション画面・ロード画面で共有する背景色（少し明るい黒）。
var titleBackgroundColor = color.RGBA{28, 28, 28, 255}

// titleLogoOffsetY はタイトル画面でロゴを画面中央から上へずらす量（下にメニューを置くため）。
const titleLogoOffsetY = -120.0

// drawTitleLogo は背景が透明なロゴ画像を画面中央に描く。offsetYで縦にだけずらせる。
// エンディングの最後でも使う。
func drawTitleLogo(screen, logo *ebiten.Image, offsetY, alpha float64) {
	if logo == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(
		float64((gameWidth-logo.Bounds().Dx())/2),
		float64((gameHeight-logo.Bounds().Dy())/2)+offsetY,
	)
	op.ColorScale.ScaleAlpha(float32(alpha))
	screen.DrawImage(logo, op)
}

func (s *TitleScene) Draw(screen *ebiten.Image) {
	screen.Fill(titleBackgroundColor)
	drawTitleLogo(screen, s.game.TitleLogoImg, titleLogoOffsetY, 1)

	titleMenuFace := s.game.FontFace(titleMenuFontSize)
	startY := s.menuStartY()
	drawTitleMenuOption := func(label string, y float64, selected bool) {
		centerX := float64(gameWidth) / 2
		col := uiColorText
		if selected {
			col = uiColorSelect
			labelW := text.Advance(label, titleMenuFace)
			drawSelectCursor(screen, titleMenuFace, centerX-labelW/2-text.Advance("▶ ", titleMenuFace), y, col)
		}
		drawTextAligned(screen, label, titleMenuFace, centerX, y, col, text.AlignCenter, text.AlignStart)
	}

	drawTitleMenuOption("はじめから", startY, s.menuIndex == 0)
	drawTitleMenuOption("つづきから", startY+titleMenuStepY, s.hasSaveFile && s.menuIndex == 1)
	drawTitleMenuOption("オプション", startY+titleMenuStepY*2, s.menuIndex == 2)
	if s.hasExitOption() {
		drawTitleMenuOption("ゲームを終了する", startY+titleMenuStepY*3, s.menuIndex == 3)
	}

	if s.game.showInstallHint() {
		drawTextAligned(screen, "ホーム画面に追加すると全画面で遊べます", s.game.FontFace(titleInstallHintFontSize), float64(gameWidth)/2, titleInstallHintY, uiColorDisabled, text.AlignCenter, text.AlignStart)
	}

	if s.confirmExit {
		drawConfirmDialog(screen, s.game, "ゲームを終了しますか？", s.exitConfirmIdx, confirmImageOffsetX)
	}
}

type SaveData struct {
	SlotID         int       `json:"slot_id"`
	LocationName   string    `json:"location_name"`
	CurrentMap     string    `json:"current_map"`
	PlayerX        float64   `json:"player_x"`
	PlayerY        float64   `json:"player_y"`
	PlayerDir      int       `json:"player_dir"`
	PlayerHP       [4]int    `json:"player_hp"`
	PlayerMaxHP    [4]int    `json:"player_max_hp"`
	PlayerMP       [4]int    `json:"player_mp"`
	PlayerMaxMP    [4]int    `json:"player_max_mp"`
	PlayerAtk      [4]int    `json:"player_atk"`
	PlayerMagicAtk [4]int    `json:"player_magic_atk"`
	PlayerDef      [4]int    `json:"player_def"`
	PlayerMagicDef [4]int    `json:"player_magic_def"`
	PlayerSpd      [4]int    `json:"player_spd"`
	PlayerLuck     [4]int    `json:"player_luck"`
	PlayerSP       [4]int    `json:"player_sp"`
	PlayerSkillLv  [4][8]int `json:"player_skill_lv"`
	// PlayerSkillLvByName はスキル名→レベル。読み込み時はこちらを優先し、
	// スキルの並び順が変わってもレベルがずれないようにする。
	PlayerSkillLvByName [4]map[string]int `json:"player_skill_lv_by_name,omitempty"`
	PlayerLv            [4]int            `json:"player_lv"`
	PlayerEXP           [4]int            `json:"player_exp"`
	PlayerNextEXP       [4]int            `json:"player_next_exp"`
	BossDefeatedFlags   [4]bool           `json:"boss_defeated_flags"`
	PlayTime            float64           `json:"play_time"`
	SavedAt             string            `json:"saved_at"`
	AutoSaveGeneration  uint64            `json:"auto_save_generation,omitempty"`
	AutoSaveChecksum    string            `json:"auto_save_checksum,omitempty"`

	Inventory                []InventorySlot       `json:"inventory"`
	OpenedChests             map[string]bool       `json:"opened_chests"`
	UnlockedWalls            map[string]bool       `json:"unlocked_walls"`
	Keys                     map[string]int        `json:"keys"`
	RaisedLevers             map[string]bool       `json:"raised_levers"`
	SeenAutoHealMapIntro     map[string]bool       `json:"seen_auto_heal_map_intro"`
	SeenEvents               map[string]bool       `json:"seen_events"`
	SeenBattleTutorial       bool                  `json:"seen_battle_tutorial"`
	SeenGaugeTutorial        bool                  `json:"seen_gauge_tutorial"`
	SeenSkillUpgradeTutorial bool                  `json:"seen_skill_upgrade_tutorial"`
	BlockPositions           map[string][2]float64 `json:"block_positions"`
	UnlockedBlockDoors       map[string]bool       `json:"unlocked_block_doors"`

	// spawnPoint は読み込み後の再開位置をスポーン地点名で指すとき(削除したマップに
	// いたセーブなど)に入る。空ならPlayerX/PlayerYから再開する。保存はしない。
	spawnPoint string
}

func saveFilePath(slot int) string {
	return fmt.Sprintf("save_%d.json", slot)
}

const autoSaveBackupCount uint64 = 3

func autoSaveBackupPath(generation uint64) string {
	return fmt.Sprintf("save_auto_%d.json", generation%autoSaveBackupCount)
}

func thumbFilePath(slot int) string {
	return fmt.Sprintf("save_thumb_%d.png", slot)
}

// applySaveData はセーブデータの中身をゲームの状態に写す。
func (g *Game) applySaveData(d *SaveData) {
	g.TotalPlayTime = d.PlayTime
	g.PlayerHP = d.PlayerHP
	g.PlayerMaxHP = d.PlayerMaxHP
	g.PlayerMP = d.PlayerMP
	g.PlayerMaxMP = d.PlayerMaxMP
	g.PlayerAtk = d.PlayerAtk
	g.PlayerMagicAtk = d.PlayerMagicAtk
	g.PlayerDef = d.PlayerDef
	g.PlayerMagicDef = d.PlayerMagicDef
	g.PlayerSpd = d.PlayerSpd
	g.PlayerLuck = d.PlayerLuck
	g.PlayerSP = d.PlayerSP
	g.PlayerSkillLv = d.PlayerSkillLv
	g.setObjectiveProgress(d.BossDefeatedFlags, d.SeenEvents)
	g.PlayerLv = d.PlayerLv
	g.PlayerEXP = d.PlayerEXP
	g.PlayerNextEXP = d.PlayerNextEXP
	g.Inventory = d.Inventory
	g.OpenedChests = d.OpenedChests
	g.UnlockedWalls = d.UnlockedWalls
	g.Keys = d.Keys
	g.RaisedLevers = d.RaisedLevers
	g.SeenAutoHealMapIntro = d.SeenAutoHealMapIntro
	g.lastAreaName = ""
	g.SeenBattleTutorial = d.SeenBattleTutorial
	g.SeenGaugeTutorial = d.SeenGaugeTutorial
	g.SeenSkillUpgradeTutorial = d.SeenSkillUpgradeTutorial
	g.BlockPositions = d.BlockPositions
	g.UnlockedBlockDoors = d.UnlockedBlockDoors
}

func LoadGame(slot int) (*SaveData, error) {
	if slot == 0 {
		return loadAutoSave()
	}
	return loadGameFile(saveFilePath(slot))
}

func loadAutoSave() (*SaveData, error) {
	paths := []string{saveFilePath(0)}
	for generation := range autoSaveBackupCount {
		paths = append(paths, autoSaveBackupPath(generation))
	}

	var candidates []*SaveData
	var lastErr error
	for _, path := range paths {
		if !runtimeFileExists(path) {
			continue
		}
		data, err := loadGameFile(path)
		if err != nil {
			lastErr = err
			continue
		}
		if data.CurrentMap == "" {
			lastErr = fmt.Errorf("%s: current map is missing", path)
			continue
		}
		candidates = append(candidates, data)
	}
	if latest := newestAutoSave(candidates); latest != nil {
		return latest, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("auto save not found")
	}
	return nil, lastErr
}

func newestAutoSave(candidates []*SaveData) *SaveData {
	var latest *SaveData
	for _, candidate := range candidates {
		if candidate != nil && (latest == nil || candidate.AutoSaveGeneration > latest.AutoSaveGeneration) {
			latest = candidate
		}
	}
	return latest
}

func marshalAutoSaveData(data SaveData) ([]byte, error) {
	data.AutoSaveChecksum = ""
	content, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, err
	}
	checksum := sha256.Sum256(content)
	data.AutoSaveChecksum = hex.EncodeToString(checksum[:])
	return json.MarshalIndent(data, "", "  ")
}

func verifyAutoSaveChecksum(data SaveData) error {
	if data.AutoSaveChecksum == "" {
		return nil
	}
	expected, err := hex.DecodeString(data.AutoSaveChecksum)
	if err != nil {
		return fmt.Errorf("invalid checksum encoding: %w", err)
	}
	data.AutoSaveChecksum = ""
	content, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	actual := sha256.Sum256(content)
	if !bytes.Equal(expected, actual[:]) {
		return fmt.Errorf("checksum mismatch")
	}
	return nil
}

func loadGameFile(path string) (*SaveData, error) {
	file, err := readRuntimeFile(path)
	if err != nil {
		return nil, err
	}
	var data SaveData
	if err := json.Unmarshal(file, &data); err != nil {
		return nil, err
	}
	if err := verifyAutoSaveChecksum(data); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(file, &raw); err != nil {
		return nil, err
	}
	if _, ok := raw["player_magic_atk"]; !ok {
		for i := range partySize {
			level := data.PlayerLv[i]
			if level < 1 || level > len(PlayerStatsByLevel) {
				level = 1
			}
			st := PlayerStatsByLevel[level-1][i]
			data.PlayerMagicAtk[i] = st.MagicAtk
			data.PlayerDef[i] = st.PhysDef
			data.PlayerMagicDef[i] = st.MagicDef
			data.PlayerSpd[i] = st.Spd
			data.PlayerLuck[i] = st.Luck
		}
	}
	if _, ok := raw["player_skill_lv"]; !ok {
		for i := range partySize {
			for j := range len(data.PlayerSkillLv[i]) {
				data.PlayerSkillLv[i][j] = 1
			}
		}
	}
	if _, ok := raw["player_skill_lv_by_name"]; ok {
		data.PlayerSkillLv = skillLevelsFromNames(data.PlayerSkillLvByName)
	} else if _, ok := raw["player_skill_lv"]; ok {
		// スキルを技表の順に並べ替える前のセーブは、古い並びの位置で持っている。
		data.PlayerSkillLv = skillLevelsFromNames(skillLevelsByName(data.PlayerSkillLv, legacySkillOrderOf))
	}
	migrateSaveMapPaths(&data)
	return &data, nil
}

func LoadThumb(slot int) *ebiten.Image {
	img, err := loadRuntimeImage(thumbFilePath(slot))
	if err != nil {
		return nil
	}
	return img
}

func (g *Game) loadThumb(slot int, assign func(*ebiten.Image)) {
	path := thumbFilePath(slot)
	if isWebBuild {
		// 空きスロットの画像は、セーブ画面を開いた時点ではまだ無いので読み込みに
		// 失敗した印が残る。そのままだとセーブ後に画像ができても読み直されず、
		// 手動セーブのスロットだけ画像が出なくなるので、読むたびに印を消す。
		delete(g.asyncImageFailed, "runtime:"+path)
		g.decodeRuntimeImageAsync(path, assign)
		return
	}
	assign(LoadThumb(slot))
}

type LoadSlotScene struct {
	game       *Game
	backScene  Scene
	slotIndex  int
	slotScroll scrollView
	slotData   [saveSlotCount]*SaveData
	slotThumbs [saveSlotCount]*ebiten.Image
}

func NewLoadSlotScene(game *Game, backScene Scene) *LoadSlotScene {
	s := &LoadSlotScene{
		game:      game,
		backScene: backScene,
		slotIndex: 0,
	}
	loadSlots(game, &s.slotData, &s.slotThumbs)
	for i := range saveSlotCount {
		if s.slotData[i] != nil {
			s.slotIndex = i
			break
		}
	}
	showSlotAtOnce(&s.slotScroll, s.slotIndex, false)
	return s
}

func (s *LoadSlotScene) Update(dt float64) Scene {
	if isBackPressed() {
		s.game.Audio.PlaySEByKey("cancel")
		return s.backScene
	}
	if updateSlotSelection(dt, s.game, &s.slotScroll, &s.slotIndex, slotCardStartX-80, slotCardStartY, 0, false) {
		d := s.slotData[s.slotIndex]
		if d == nil {
			s.game.Audio.PlaySEByKey("error")
			return s
		}
		s.game.Audio.PlaySEByKey("game_start")
		s.game.applySaveData(d)

		s.game.ChangeSceneAtLoadPoint(d.CurrentMap, func() Scene {
			field, err := NewRoomScene(s.game, d.CurrentMap, d.PlayerX, d.PlayerY, d.spawnPoint, d.PlayerDir)
			if err != nil {
				return nil
			}
			return field
		}, fadeTimeContinue)
		return s
	}

	return s
}

func (s *LoadSlotScene) Draw(screen *ebiten.Image) {
	screen.Fill(titleBackgroundColor)
	drawText(screen, "ロードメニュー", s.game.FontFace(titleMenuHeadingFontSize), titleMenuHeadingX, titleMenuHeadingY, uiColorText)
	drawSlotList(screen, s.game, s.slotIndex, s.slotData, s.slotThumbs, s.slotScroll.offset, slotCardStartX-80, slotCardStartY, false)
	drawBackButton(screen, s.game)

	desc := menuCommandDescriptions["ロード"]
	if desc != "" {
		x := float64(gameWidth) - menuDescOffsetX
		y := float64(gameHeight) - menuDescOffsetY
		drawTextAligned(screen, desc, s.game.FontFace(14), x, y, uiColorText, text.AlignEnd, text.AlignStart)
	}
}
