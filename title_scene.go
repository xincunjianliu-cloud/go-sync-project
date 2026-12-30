package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"os"
	"slices"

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
	s := &TitleScene{game: game, hasSaveFile: hasSaveData()}
	if s.hasSaveFile {
		s.menuIndex = 1
	}
	return s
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
// game.go側で直接PlayBGMしているため、ここは通らない。
func (s *TitleScene) desiredBGM(transitionDuration float64) (string, float64) {
	return bgmTitle, transitionDuration
}

func (s *TitleScene) Update(dt float64) Scene {
	if s.confirmExit {
		switch pollYesNoDialog(s.game, &s.exitConfirmIdx, &s.inputLockTicks, true) {
		case confirmYes:
			os.Exit(0)
		case confirmNo:
			s.confirmExit = false
		}
		return s
	}

	if moveListIndex(&s.menuIndex, menuStepY(), len(titleMenuLabels)) {
		s.game.Audio.PlaySEByKey("cursor")
	}

	tappedIdx, tappedOk := s.hitTestMainMenu()
	tapped := tapArmSelectOrConfirm(tappedIdx, tappedOk, &s.menuIndex, &s.menuTapArmed, s.game.Audio)

	if isConfirmKeyPressed() || tapped {
		// オプションや終了の確認から戻ったときも、1回目のタップは選ぶだけ。
		s.menuTapArmed = false
		if !s.canChoose(s.menuIndex) {
			s.game.Audio.PlaySEByKey("error")
			return s
		}
		switch s.menuIndex {
		case 0:
			s.game.Audio.PlaySEByKey("game_start")
			// ロード地点。最初のマップで使う画像と曲をそろえてから組み立てる。
			s.game.ChangeSceneAtLoadPoint(startMapPath, func() Scene {
				s.game.ResetForNewGame()
				field, err := NewRoomScene(s.game, startMapPath, 0, 0, "start_point", 0)
				if err != nil {
					return nil
				}
				field.startDialogue(resolveEventDialogue(storyTextPrefix+"opening", "", false))
				return field
			}, fadeTimeNewGame)
		case 1:
			s.game.Audio.PlaySEByKey("game_start")
			s.game.ChangeSceneWhenTierReady(assetTierField, func() Scene {
				return NewLoadSlotScene(s.game, s)
			}, fadeTimeBattleOut)
		case 2:
			s.game.Audio.PlaySEByKey("decide")
			s.game.Audio.PlaySEByKey("menu_open")
			options := NewMenuScene(s.game, s)
			options.menuState = menuStateOption
			options.titleOptions = true
			return options
		case 3:
			s.game.Audio.PlaySEByKey("decide")
			s.confirmExit = true
			s.exitConfirmIdx = 1
			lockDialogInput(&s.inputLockTicks)
		}
	}
	return s
}

// タイトル画面のメニュー。「ゲームを終了する」はブラウザ版には無く、その分だけ下にずらす。
var (
	titleMenuLabels = []string{"はじめから", "つづきから", "オプション", "ゲームを終了する"}
	titleMenuStartY = 300.0
)

func init() {
	if isWebBuild {
		titleMenuLabels = titleMenuLabels[:3]
		titleMenuStartY = 345
	}
}

const (
	titleMenuFontSize  = 28.0
	titleMenuStepY     = 50.0
	titleMenuTapHeight = 38.0
)

// canChoose は、メニューのi番目を今選べるか。「つづきから」はセーブが無いと選べない。
// ゲームの画像や音が読めなかったときは、「はじめから」も選べない。
func (s *TitleScene) canChoose(i int) bool {
	switch i {
	case 0:
		return s.game.heavyAssetsErr == nil
	case 1:
		return s.game.heavyAssetsErr == nil && s.hasSaveFile
	}
	return true
}

func (s *TitleScene) hitTestMainMenu() (int, bool) {
	face := s.game.FontFace(titleMenuFontSize)
	rects := make([]tapRect, len(titleMenuLabels))
	for i, label := range titleMenuLabels {
		w := text.Advance(label, face) + 20
		rects[i] = tapRect{x: (gameWidth - w) / 2, y: titleMenuStartY + float64(i)*titleMenuStepY - 4, w: w, h: titleMenuTapHeight}
	}
	return hitTestTapRects(rects)
}

// タイトル画面の下に出す案内(TitleScene.note)と、見出しの位置。
const (
	titleNoteY               = 498.0
	titleNoteFontSize        = 16.0
	titleMenuHeadingX        = 8.0
	titleMenuHeadingY        = 8.0
	titleMenuHeadingFontSize = 30.0
)

// titleLogoOffsetY はタイトル画面でロゴを画面中央から上へずらす量（下にメニューを置くため）。
const titleLogoOffsetY = -120.0

// drawTitleLogo は背景が透明なロゴ画像を画面中央に描く。offsetYで縦にだけずらせる。
// エンディングの最後でも使う。
func drawTitleLogo(screen, logo *ebiten.Image, offsetY, alpha float64) {
	if logo == nil { // 読み込めなかった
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

// note は、画面の下に出す案内。
func (s *TitleScene) note() (string, color.Color) {
	switch {
	case s.game.heavyAssetsErr != nil:
		return loadFailedMessage, uiColorDanger
	case s.game.showInstallHint():
		return "ホーム画面に追加すると全画面で遊べます", uiColorText
	}
	return "", nil
}

func (s *TitleScene) Draw(screen *ebiten.Image) {
	screen.Fill(uiColorBackdrop)
	drawTitleLogo(screen, s.game.TitleLogoImg, titleLogoOffsetY, 1)

	face := s.game.FontFace(titleMenuFontSize)
	for i, label := range titleMenuLabels {
		y := titleMenuStartY + float64(i)*titleMenuStepY
		selected := i == s.menuIndex
		col := keyHintColor(selected, s.canChoose(i))
		if selected {
			drawSelectCursor(screen, face, gameWidth/2-text.Advance(label, face)/2-text.Advance("▶ ", face), y, col)
		}
		drawTextAligned(screen, label, face, gameWidth/2, y, col, text.AlignCenter, text.AlignStart)
	}

	if note, col := s.note(); note != "" {
		drawTextAligned(screen, note, s.game.FontFace(titleNoteFontSize), gameWidth/2, titleNoteY, col, text.AlignCenter, text.AlignStart)
	}

	if s.confirmExit {
		drawConfirmDialog(screen, s.game, "ゲームを終了しますか？", s.exitConfirmIdx)
	}
}

type SaveData struct {
	// SlotID は使っていないが、消すと前に作ったオートセーブのチェックサムが合わなくなる。
	SlotID         int               `json:"slot_id"`
	LocationName   string            `json:"location_name"`
	CurrentMap     string            `json:"current_map"`
	PlayerX        float64           `json:"player_x"`
	PlayerY        float64           `json:"player_y"`
	PlayerDir      int               `json:"player_dir"`
	PlayerHP       [partySize]int    `json:"player_hp"`
	PlayerMaxHP    [partySize]int    `json:"player_max_hp"`
	PlayerMP       [partySize]int    `json:"player_mp"`
	PlayerMaxMP    [partySize]int    `json:"player_max_mp"`
	PlayerAtk      [partySize]int    `json:"player_atk"`
	PlayerMagicAtk [partySize]int    `json:"player_magic_atk"`
	PlayerDef      [partySize]int    `json:"player_def"`
	PlayerMagicDef [partySize]int    `json:"player_magic_def"`
	PlayerSpd      [partySize]int    `json:"player_spd"`
	PlayerLuck     [partySize]int    `json:"player_luck"`
	PlayerSP       [partySize]int    `json:"player_sp"`
	PlayerSkillLv  [partySize][8]int `json:"player_skill_lv"`
	// PlayerSkillLvByName はスキル名→レベル。読み込み時はこちらを優先し、
	// スキルの並び順が変わってもレベルがずれないようにする。
	PlayerSkillLvByName [partySize]map[string]int `json:"player_skill_lv_by_name,omitempty"`
	PlayerLv            [partySize]int            `json:"player_lv"`
	PlayerEXP           [partySize]int            `json:"player_exp"`
	PlayerNextEXP       [partySize]int            `json:"player_next_exp"`
	BossDefeatedFlags   [bossCount]bool           `json:"boss_defeated_flags"`
	PlayTime            float64                   `json:"play_time"`
	SavedAt             string                    `json:"saved_at"`
	AutoSaveGeneration  uint64                    `json:"auto_save_generation,omitempty"`
	AutoSaveChecksum    string                    `json:"auto_save_checksum,omitempty"`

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
		if latest == nil || candidate.AutoSaveGeneration > latest.AutoSaveGeneration {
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
			level := max(1, min(data.PlayerLv[i], len(PlayerStatsByLevel)))
			st := PlayerStatsByLevel[level-1][i]
			data.PlayerMagicAtk[i] = st.MagicAtk
			data.PlayerDef[i] = st.PhysDef
			data.PlayerMagicDef[i] = st.MagicDef
			data.PlayerSpd[i] = st.Spd
			data.PlayerLuck[i] = st.Luck
		}
	}
	if _, ok := raw["player_skill_lv_by_name"]; !ok {
		if _, ok := raw["player_skill_lv"]; ok {
			// スキルを技表の順に並べ替える前のセーブは、古い並びの位置で持っている。
			data.PlayerSkillLvByName = skillLevelsByName(data.PlayerSkillLv, legacySkillOrder)
		}
	}
	// 名前の無いスキルはレベル1になる。
	data.PlayerSkillLv = skillLevelsFromNames(data.PlayerSkillLvByName)
	migrateSaveMapPaths(&data)
	if data.Keys == nil { // 鍵の宝箱ができる前のセーブ
		data.Keys = map[string]int{}
	}
	return &data, nil
}

// loadThumb はセーブ枠の画像を読んで、assignに渡す(無ければnil)。
func loadThumb(slot int, assign func(*ebiten.Image)) {
	decode := func() (image.Image, error) { return decodeRuntimeImage(thumbFilePath(slot)) }
	show := func(img image.Image) {
		if img == nil {
			assign(nil)
		} else {
			assign(ebiten.NewImageFromImage(img))
		}
	}
	if isWebBuild {
		gameImages.decode(decode, show)
		return
	}
	img, _ := decode()
	show(img)
}

// resumeFrom は、セーブデータdの続きから始める。
func (g *Game) resumeFrom(d *SaveData) {
	g.Audio.PlaySEByKey("game_start")
	g.applySaveData(d)
	g.ChangeSceneAtLoadPoint(d.CurrentMap, func() Scene {
		field, err := NewRoomScene(g, d.CurrentMap, d.PlayerX, d.PlayerY, d.spawnPoint, d.PlayerDir)
		if err != nil {
			g.Audio.PlaySEByKey("error")
			return nil // 今の画面のままになる
		}
		return field
	}, fadeTimeContinue)
}

// LoadSlotScene は、タイトル画面から開くロード画面。
type LoadSlotScene struct {
	game      *Game
	backScene Scene
	slots     slotList
}

func NewLoadSlotScene(game *Game, backScene Scene) *LoadSlotScene {
	s := &LoadSlotScene{game: game, backScene: backScene}
	s.slots.openFullScreen(false)
	s.slots.index = max(slices.IndexFunc(s.slots.data[:], func(d *SaveData) bool { return d != nil }), 0)
	s.slots.jumpToIndex()
	return s
}

func (s *LoadSlotScene) Update(dt float64) Scene {
	if isBackPressed() {
		s.game.Audio.PlaySEByKey("cancel")
		return s.backScene
	}
	if s.slots.update(dt, s.game) {
		if d := s.slots.selected(); d != nil {
			s.game.resumeFrom(d)
		} else {
			s.game.Audio.PlaySEByKey("error")
		}
	}
	return s
}

func (s *LoadSlotScene) Draw(screen *ebiten.Image) {
	screen.Fill(uiColorBackdrop)
	drawText(screen, "ロードメニュー", s.game.FontFace(titleMenuHeadingFontSize), titleMenuHeadingX, titleMenuHeadingY, uiColorText)
	s.slots.draw(screen, s.game)
	drawBackButton(screen, s.game)

	drawTextAligned(screen, menuCommands[menuCmdLoad].description, s.game.FontFace(14), gameWidth-menuDescOffsetX, gameHeight-menuDescOffsetY, uiColorText, text.AlignEnd, text.AlignStart)
}
