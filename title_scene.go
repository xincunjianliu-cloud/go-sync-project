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
}

func NewTitleScene(game *Game) *TitleScene {
	_, autoSaveErr := LoadGame(0)
	hasSave := autoSaveErr == nil
	for i := 1; !hasSave && i <= maxSaveSlots; i++ {
		if runtimeFileExists(saveFilePath(i)) {
			hasSave = true
			break
		}
	}

	initialIndex := 0
	if hasSave {
		initialIndex = 1
	}
	menuCount := 3
	if runtime.GOOS != "js" {
		menuCount++
	}
	initialIndex = game.rememberedIndex(game.LastTitleMenuIndex)
	if initialIndex < 0 || initialIndex >= menuCount {
		initialIndex = 0
		if hasSave {
			initialIndex = 1
		}
	}
	if initialIndex == 1 && !hasSave {
		initialIndex = 0
	}

	return &TitleScene{
		game:        game,
		menuIndex:   initialIndex,
		hasSaveFile: hasSave,
	}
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
		if consumeDialogInputLock(&s.inputLockTicks) {
			return s
		}
		if isMenuUpPressed() || isMenuDownPressed() {
			s.exitConfirmIdx = 1 - s.exitConfirmIdx
			s.game.Audio.PlaySEByKey("cursor")
		}
		if isEscapePressed() {
			s.game.Audio.PlaySEByKey("cancel")
			s.confirmExit = false
			return s
		}
		tappedIdx, tappedOk := hitTestConfirmDialog(confirmImageOffsetX)
		confirmTapped := tapSelectOrConfirm(tappedIdx, tappedOk, &s.exitConfirmIdx, s.game.Audio)
		if isConfirmKeyPressed() || confirmTapped {
			if s.exitConfirmIdx == 0 {
				os.Exit(0)
			}
			s.game.Audio.PlaySEByKey("cancel")
			s.confirmExit = false
		}
		return s
	}

	menuCount := 3
	if s.hasExitOption() {
		menuCount++
	}
	if isMenuDownPressed() {
		s.menuIndex = (s.menuIndex + 1) % menuCount
		s.game.LastTitleMenuIndex = s.menuIndex
		s.game.Audio.PlaySEByKey("cursor")
	}
	if isMenuUpPressed() {
		s.menuIndex = (s.menuIndex - 1 + menuCount) % menuCount
		s.game.LastTitleMenuIndex = s.menuIndex
		s.game.Audio.PlaySEByKey("cursor")
	}

	tapped := false
	if idx, ok := s.hitTestMainMenu(); ok {
		s.menuIndex = idx
		s.game.LastTitleMenuIndex = s.menuIndex
		tapped = true
	}

	if isConfirmKeyPressed() || tapped {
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

func (s *TitleScene) hitTestMainMenu() (int, bool) {
	face := s.game.FontFace(22)
	centerX := float64(gameWidth) / 2
	startY := 355.0
	if s.hasExitOption() {
		startY = 310
	}
	rects := []tapRect{
		centeredTextRect(centerX, startY, "はじめから", face, 30),
		centeredTextRect(centerX, startY+45, "つづきから", face, 30),
		centeredTextRect(centerX, startY+90, "オプション", face, 30),
	}
	if s.hasExitOption() {
		rects = append(rects, centeredTextRect(centerX, startY+135, "ゲームを終了する", face, 30))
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

func (s *TitleScene) Draw(screen *ebiten.Image) {
	if s.game.TitleBgImg != nil {
		screen.DrawImage(s.game.TitleBgImg, nil)
	} else {
		screen.Fill(color.RGBA{10, 10, 30, 255})
	}

	titleMenuFace := s.game.FontFace(22)
	startY := 355.0
	if s.hasExitOption() {
		startY = 310
	}
	drawTitleMenuOption := func(label string, y float64, selected bool) {
		centerX := float64(gameWidth) / 2
		col := uiColorText
		if selected {
			col = uiColorSelect
			labelW := text.Advance(label, titleMenuFace)
			arrowOp := &text.DrawOptions{}
			arrowOp.GeoM.Translate(centerX-labelW/2-text.Advance("▶ ", titleMenuFace), y)
			arrowOp.ColorScale.ScaleWithColor(col)
			text.Draw(screen, "▶", titleMenuFace, arrowOp)
		}
		op := &text.DrawOptions{}
		op.GeoM.Translate(centerX, y)
		op.PrimaryAlign = text.AlignCenter
		op.ColorScale.ScaleWithColor(col)
		text.Draw(screen, label, titleMenuFace, op)
	}

	drawTitleMenuOption("はじめから", startY, s.menuIndex == 0)
	drawTitleMenuOption("つづきから", startY+45, s.hasSaveFile && s.menuIndex == 1)
	drawTitleMenuOption("オプション", startY+90, s.menuIndex == 2)
	if s.hasExitOption() {
		drawTitleMenuOption("ゲームを終了する", startY+135, s.menuIndex == 3)
	}

	if s.game.showInstallHint() {
		hintOp := &text.DrawOptions{}
		hintOp.GeoM.Translate(float64(gameWidth)/2, titleInstallHintY)
		hintOp.PrimaryAlign = text.AlignCenter
		hintOp.ColorScale.ScaleWithColor(uiColorDisabled)
		text.Draw(screen, "ホーム画面に追加すると全画面で遊べます", s.game.FontFace(titleInstallHintFontSize), hintOp)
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

func LoadGame(slot int) (*SaveData, error) {
	if slot == 0 {
		return loadAutoSave()
	}
	return loadGameFile(saveFilePath(slot))
}

func loadAutoSave() (*SaveData, error) {
	paths := []string{saveFilePath(0)}
	for generation := uint64(0); generation < autoSaveBackupCount; generation++ {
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
			loadTrace("オートセーブ世代を読み込めません (%s): %v", path, err)
			continue
		}
		if data.CurrentMap == "" {
			lastErr = fmt.Errorf("%s: current map is missing", path)
			loadTrace("オートセーブを読み込めません: %v", lastErr)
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
		g.decodeRuntimeImageAsync(path, assign)
		return
	}
	assign(LoadThumb(slot))
}

type LoadSlotScene struct {
	game              *Game
	backScene         Scene
	slotIndex         int
	slotScrollTop     int
	slotData          [saveSlotCount]*SaveData
	slotThumbs        [saveSlotCount]*ebiten.Image
	slotDrag          dragScrollState
	slotScrollBarDrag dragScrollState
	slotDragAccum     float64
}

func NewLoadSlotScene(game *Game, backScene Scene) *LoadSlotScene {
	s := &LoadSlotScene{
		game:      game,
		backScene: backScene,
		slotIndex: 0,
	}
	for i := range saveSlotCount {
		s.slotData[i], _ = LoadGame(i)
		game.loadThumb(i, func(img *ebiten.Image) { s.slotThumbs[i] = img })
	}
	for i := range saveSlotCount {
		if s.slotData[i] != nil {
			s.slotIndex = i
			break
		}
	}
	s.slotScrollTop = clampSlotScrollTop(0, s.slotIndex)
	return s
}

func (s *LoadSlotScene) Update(dt float64) Scene {
	if isEscapePressed() {
		s.game.Audio.PlaySEByKey("cancel")
		return s.backScene
	}
	if isMenuUpPressed() {
		s.slotIndex = (s.slotIndex - 1 + saveSlotCount) % saveSlotCount
		s.slotScrollTop = clampSlotScrollTop(s.slotScrollTop, s.slotIndex)
		s.game.Audio.PlaySEByKey("cursor")
	}
	if isMenuDownPressed() {
		s.slotIndex = (s.slotIndex + 1) % saveSlotCount
		s.slotScrollTop = clampSlotScrollTop(s.slotScrollTop, s.slotIndex)
		s.game.Audio.PlaySEByKey("cursor")
	}
	cardH := float64(s.game.SaveThumbFrameImg.Bounds().Dy())

	barX, barY, barW, barH := slotScrollBarRect(slotCardStartX-80, slotCardStartY)
	if scrollBarMoveAmt := s.slotScrollBarDrag.step(barX, barY, barW, barH); scrollBarMoveAmt != 0 {
		if moveRange := slotScrollBarMoveRange(); moveRange > 0 {
			s.slotScrollBarDrag.stepScrollTop(-scrollBarMoveAmt/moveRange*float64(maxSlotScrollTop)*cardH, cardH, &s.slotScrollTop, maxSlotScrollTop, &s.slotDragAccum)
		}
	}
	scrollBarHeld := s.slotScrollBarDrag.active

	if _, wheelY := ebiten.Wheel(); wheelY != 0 && !scrollBarHeld {
		s.slotDrag.stepScrollTop(wheelY*wheelScrollPxPerNotch, cardH, &s.slotScrollTop, maxSlotScrollTop, &s.slotDragAccum)
	}

	dragArea := cardH * slotsPerPageView
	dragRight := slotScrollBarX(slotCardStartX-80) - scrollBarTouchPad
	moveAmt := s.slotDrag.step(0, slotCardStartY, dragRight, dragArea)

	tapped := false
	if s.slotDrag.justTapped {
		if idx, ok := hitTestSlotList(s.game, s.slotDrag.tapX, s.slotDrag.tapY, s.slotScrollTop, slotCardStartX-80, slotCardStartY); ok {
			s.slotIndex = idx
			tapped = true
		}
	}

	if !scrollBarHeld {
		s.slotDrag.stepScrollTop(moveAmt, cardH, &s.slotScrollTop, maxSlotScrollTop, &s.slotDragAccum)
	}

	if isConfirmKeyPressed() || tapped {
		d := s.slotData[s.slotIndex]
		if d == nil {
			s.game.Audio.PlaySEByKey("error")
			return s
		}
		s.game.TotalPlayTime = d.PlayTime
		s.game.PlayerHP = d.PlayerHP
		s.game.PlayerMaxHP = d.PlayerMaxHP
		s.game.PlayerMP = d.PlayerMP
		s.game.PlayerMaxMP = d.PlayerMaxMP
		s.game.PlayerAtk = d.PlayerAtk
		s.game.PlayerMagicAtk = d.PlayerMagicAtk
		s.game.PlayerDef = d.PlayerDef
		s.game.PlayerMagicDef = d.PlayerMagicDef
		s.game.PlayerSpd = d.PlayerSpd
		s.game.PlayerLuck = d.PlayerLuck
		s.game.PlayerSP = d.PlayerSP
		s.game.PlayerSkillLv = d.PlayerSkillLv
		s.game.setObjectiveProgress(d.BossDefeatedFlags, d.SeenEvents)
		s.game.PlayerLv = d.PlayerLv
		s.game.PlayerEXP = d.PlayerEXP
		s.game.PlayerNextEXP = d.PlayerNextEXP
		s.game.Inventory = d.Inventory
		s.game.OpenedChests = d.OpenedChests
		s.game.UnlockedWalls = d.UnlockedWalls
		s.game.Keys = d.Keys
		s.game.RaisedLevers = d.RaisedLevers
		s.game.SeenAutoHealMapIntro = d.SeenAutoHealMapIntro
		s.game.SeenBattleTutorial = d.SeenBattleTutorial
		s.game.SeenGaugeTutorial = d.SeenGaugeTutorial
		s.game.SeenSkillUpgradeTutorial = d.SeenSkillUpgradeTutorial
		s.game.BlockPositions = d.BlockPositions
		s.game.UnlockedBlockDoors = d.UnlockedBlockDoors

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
	screen.Fill(color.RGBA{0, 0, 0, 255})
	titleOp := &text.DrawOptions{}
	titleOp.GeoM.Translate(titleMenuHeadingX, titleMenuHeadingY)
	titleOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, "ロードメニュー", s.game.FontFace(titleMenuHeadingFontSize), titleOp)
	drawSlotList(screen, s.game, s.slotIndex, s.slotData, s.slotThumbs, s.slotScrollTop, slotCardStartX-80, slotCardStartY, s.slotDragAccum)
	drawBackButton(screen, s.game)

	desc := menuCommandDescriptions["ロード"]
	if desc != "" {
		x := float64(gameWidth) - menuDescOffsetX
		y := float64(gameHeight) - menuDescOffsetY
		descOp := &text.DrawOptions{}
		descOp.GeoM.Translate(x, y)
		descOp.PrimaryAlign = text.AlignEnd
		descOp.ColorScale.ScaleWithColor(uiColorText)
		text.Draw(screen, desc, s.game.FontFace(14), descOp)
	}
}
