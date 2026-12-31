package main

import "github.com/hajimehoshi/ebiten/v2"

const (
	menuStateMain               = "main"
	menuStateSkillCharSel       = "skillCharSel"
	menuStateSkillSub           = "skillSub"
	menuStateHealTarget         = "healTarget"
	menuStateItemList           = "itemList"
	menuStateItemTarget         = "itemTarget"
	menuStateStatus             = "status"
	menuStateSaveSlot           = "saveSlot"
	menuStateLoadSlot           = "loadSlot"
	menuStateSaveConfirm        = "saveConfirm"
	menuStateLoadConfirm        = "loadConfirm"
	menuStateSaveDone           = "saveDone"
	menuStateOption             = "option"
	menuStateOptionResetConfirm = "optionResetConfirm"
	menuStateOptionResetDone    = "optionResetDone"
)

// メニューの左に並ぶコマンド。
const (
	menuCmdItem = iota
	menuCmdSkill
	menuCmdStatus
	menuCmdSave
	menuCmdLoad
	menuCmdOption
	menuCmdTitle
)

var menuCommands = [...]struct{ name, description string }{
	menuCmdItem:   {"アイテム", "所持しているアイテムを使用・確認できます"},
	menuCmdSkill:  {"スキル", "スキルの使用・確認・強化ができます"},
	menuCmdStatus: {"ステータス", "キャラクターの詳細なステータスを確認できます"},
	menuCmdSave:   {"セーブ", "現在の状況をセーブします"},
	menuCmdLoad:   {"ロード", "セーブデータをロードします"},
	menuCmdOption: {"オプション", "ゲームを遊びやすいように設定できます"},
	menuCmdTitle:  {"タイトルに戻る", "タイトル画面に戻ります"},
}

type MenuScene struct {
	game         *Game
	backScene    Scene
	titleOptions bool  // タイトル画面から開いた、オプションだけの画面
	nextScene    Scene // 次の画面。ミニマップができるのを待って移る

	menuState       string
	menuIndex       int
	statusCharIndex int
	targetIndex     int // スキル・アイテムを使う相手(全員ならpartySize)

	skillCharIndex   int
	skillSubIndex    int
	skillLevelCursor int
	upgradeProgress  float64
	upgradeHoldArmed bool
	upgradeMsg       string    // 強化したときの知らせ。空でなければ、閉じるまでほかの操作を止める
	shake            menuShake // スキルレベル強化のときの画面の揺れ（menu_shake.go）

	itemListIndex  int
	itemListScroll scrollView

	optionIndex       int
	optionScroll      scrollView
	previewTicks      int
	volumeDragActive  bool
	volumeDragRow     int
	volumeKeysChanged bool

	slots         slotList
	saveResultMsg string

	confirmIndex           int
	showReturnTitleConfirm bool
	inputLockTicks         int

	// tapArmed は、相手選びで1回目のタップを済ませたか(1回目は選ぶだけ、
	// 2回目で決定)。menuStateが変わったら戻す(tapArmStateは、そのとき
	// 見ていたmenuState)。autoHealArmed は全快ボタンの同じ印。
	tapArmed      bool
	tapArmState   string
	autoHealArmed bool
}

func NewMenuScene(game *Game, backScene Scene) *MenuScene {
	m := &MenuScene{
		game:          game,
		backScene:     backScene,
		menuIndex:     game.rememberedIndex(game.LastMenuIndex),
		menuState:     menuStateMain,
		itemListIndex: game.rememberedIndex(game.LastItemListIndex),
	}
	if field := m.field(); field != nil {
		field.startMinimapBuild()
	}
	return m
}

// field はメニューを開いたフィールド。タイトルのオプションではnil。
func (m *MenuScene) field() *FieldScene {
	field, _ := m.backScene.(*FieldScene)
	return field
}

// readyToReveal は、ミニマップができたか。作っている間はフィールドの中身を
// 読んでいるので、できるまで画面を移らない。
func (m *MenuScene) readyToReveal() bool {
	field := m.field()
	return field == nil || field.finishMinimapBuild()
}

func (m *MenuScene) Update(dt float64) Scene {
	m.previewTicks++
	m.updateShake(dt)
	if m.nextScene == nil {
		m.updateInput(dt)
	}
	if m.readyToReveal() && m.nextScene != nil {
		return m.nextScene
	}
	return m
}

func (m *MenuScene) updateInput(dt float64) {
	if m.menuState != m.tapArmState {
		m.tapArmState = m.menuState
		m.tapArmed = false
	}
	if m.updateAutoHeal() {
		return
	}
	if !m.isModalMenuState() && m.menuState != menuStateMain && m.tapCommand() {
		return
	}
	if m.showReturnTitleConfirm {
		m.updateReturnTitleConfirm()
		return
	}
	if m.upgradeMsg != "" {
		m.updateUpgradeMsg()
		return
	}

	switch m.menuState {
	case menuStateMain:
		m.updateMain()
	case menuStateSkillCharSel:
		m.updateSkillCharSel()
	case menuStateSkillSub:
		m.updateSkillSub()
	case menuStateHealTarget:
		m.updateHealTarget()
	case menuStateItemList:
		m.updateItemList(dt)
	case menuStateItemTarget:
		m.updateItemTarget(dt)
	case menuStateStatus:
		m.updateStatus()
	case menuStateSaveSlot, menuStateLoadSlot:
		m.updateSlot(dt)
	case menuStateSaveConfirm:
		m.updateSaveConfirm()
	case menuStateLoadConfirm:
		m.updateLoadConfirm()
	case menuStateSaveDone:
		m.updateSaveDone()
	case menuStateOption:
		m.updateOption(dt)
	case menuStateOptionResetConfirm:
		m.updateOptionResetConfirm()
	case menuStateOptionResetDone:
		m.updateOptionResetDone()
	}
}

// openDialog は確認などの窓を開く。はじめは「いいえ」を選んでいる。
func (m *MenuScene) openDialog(state string) {
	m.menuState = state
	m.confirmIndex = 1
	lockDialogInput(&m.inputLockTicks)
}

func (m *MenuScene) hitTestMainCommandList() (int, bool) {
	if m.titleOptions {
		return 0, false // コマンドは出していない
	}
	var rects [len(menuCommands)]tapRect
	for i := range rects {
		y := cmdListStartY + float64(i)*cmdListRowGapY
		rects[i] = tapRect{x: cmdListStartX - 4, y: y - 4, w: menuFrameDividerX - cmdListStartX, h: cmdListRowGapY}
	}
	return hitTestTapRects(rects[:])
}

const (
	partyRowHitX = menuStatusOffsetX - 70
	partyRowHitW = 290
)

func (m *MenuScene) allTargetRowRect() tapRect {
	return tapRect{x: partyRowHitX, y: drawAllTargetRowBoxY - 5, w: partyRowHitW, h: 60}
}

func (m *MenuScene) hitTestPartyRows(allowAll bool) (int, bool) {
	rects := make([]tapRect, 0, partySize+1)
	for i := range partySize {
		itemY := menuStatusStartY + float64(i)*menuStatusSpacingY
		rects = append(rects, tapRect{x: partyRowHitX, y: itemY - 20, w: partyRowHitW, h: 100})
	}
	if allowAll {
		rects = append(rects, m.allTargetRowRect())
	}
	return hitTestTapRects(rects)
}

func (m *MenuScene) updateMain() {
	if isBackPressed() || isMenuCloseKeyPressed() {
		m.game.Audio.PlaySEByKey("menu_close")
		m.nextScene = m.backScene
		return
	}
	if moveListIndex(&m.menuIndex, menuStepY(), len(menuCommands)) {
		m.game.LastMenuIndex = m.menuIndex
		m.game.Audio.PlaySEByKey("cursor")
	}
	if !m.tapCommand() && isConfirmKeyPressed() {
		m.enterCommand(m.menuIndex)
	}
}

// tapCommand は、左のコマンドを押したら、そこを開いてtrueを返す。
func (m *MenuScene) tapCommand() bool {
	idx, ok := m.hitTestMainCommandList()
	if !ok {
		return false
	}
	if idx != m.menuIndex {
		m.game.Audio.PlaySEByKey("cursor")
	}
	m.enterCommand(idx)
	return true
}

func (m *MenuScene) enterCommand(idx int) {
	m.game.Audio.PlaySEByKey("decide")
	m.menuIndex = idx
	m.game.LastMenuIndex = idx
	switch idx {
	case menuCmdItem:
		// 覚えていた場所のアイテムは、使って無くなっていることがある。
		m.itemListIndex = max(0, min(m.itemListIndex, len(m.menuItems())-1))
		m.menuState = menuStateItemList
	case menuCmdSkill:
		m.skillCharIndex = m.game.rememberedIndex(m.game.LastSkillCharIndex)
		m.menuState = menuStateSkillCharSel
	case menuCmdStatus:
		m.statusCharIndex = m.game.rememberedIndex(m.game.LastStatusCharIndex)
		m.game.LastStatusCharIndex = m.statusCharIndex
		m.menuState = menuStateStatus
	case menuCmdSave:
		m.slots.openInMenu(true)
		m.menuState = menuStateSaveSlot
	case menuCmdLoad:
		m.slots.openInMenu(false)
		m.menuState = menuStateLoadSlot
	case menuCmdOption:
		m.optionIndex = optionIdxMaster
		m.menuState = menuStateOption
	case menuCmdTitle:
		m.openDialog(m.menuState) // 下の画面はそのまま
		m.showReturnTitleConfirm = true
		m.slots.ignoreHeldTouch()
	}
}

func (m *MenuScene) hitTestStatusPartyIcons() (int, bool) {
	var rects [partySize]tapRect
	for i := range rects {
		rects[i] = tapRect{x: statusPartyIconX(i) - statusPartyIconGap/2, y: statusPartyIconY - 45, w: statusPartyIconGap, h: 90}
	}
	return hitTestTapRects(rects[:])
}

func (m *MenuScene) updateStatus() {
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.menuState = menuStateMain
		return
	}
	next := m.statusCharIndex
	if tapped, ok := m.hitTestStatusPartyIcons(); ok {
		next = tapped
	}
	step := menuStepX()
	if step == 0 {
		step = charSwitchStep() // スキル画面と同じQ/Eでも切り替える
	}
	leftX, rightX := statusPartyArrowX(m.game)
	if arrowTapped(leftX, statusPartyIconY) {
		step = -1
	} else if arrowTapped(rightX, statusPartyIconY) {
		step = 1
	}
	next = stepListIndex(next, step, partySize)
	if next != m.statusCharIndex {
		m.statusCharIndex = next
		m.game.LastStatusCharIndex = next
		m.game.Audio.PlaySEByKey("cursor")
	}
}

func (m *MenuScene) updateSlot(dt float64) {
	if isBackPressed() {
		m.game.Audio.PlaySEByKey("cancel")
		m.menuState = menuStateMain
		return
	}
	if !m.slots.update(dt, m.game) {
		return
	}
	switch {
	case m.slots.saveMode:
		m.openDialog(menuStateSaveConfirm)
	case m.slots.selected() != nil:
		m.openDialog(menuStateLoadConfirm)
	default:
		m.game.Audio.PlaySEByKey("error")
		return
	}
	m.game.Audio.PlaySEByKey("decide")
}

func (m *MenuScene) updateSaveConfirm() {
	switch m.pollConfirmDialog() {
	case confirmNo:
		m.slots.ignoreHeldTouch()
		m.menuState = menuStateSaveSlot
	case confirmYes:
		m.saveResultMsg = "セーブしました"
		if err := m.field().saveToSlot(m.slots.index); err != nil {
			m.saveResultMsg = "セーブに失敗しました"
		}
		m.openDialog(menuStateSaveDone)
	}
}

func (m *MenuScene) updateReturnTitleConfirm() {
	switch m.pollConfirmDialog() {
	case confirmNo:
		m.showReturnTitleConfirm = false
	case confirmYes:
		m.nextScene = NewTitleScene(m.game)
	}
}

func (m *MenuScene) updateLoadConfirm() {
	switch m.pollConfirmDialog() {
	case confirmNo:
		m.slots.ignoreHeldTouch()
		m.menuState = menuStateLoadSlot
	case confirmYes:
		m.game.resumeFrom(m.slots.selected())
	}
}

func (m *MenuScene) updateSaveDone() {
	if pollMessageDialog(m.game, &m.inputLockTicks) {
		m.slots.load()
		m.slots.ignoreHeldTouch()
		m.menuState = menuStateSaveSlot
	}
}

func (m *MenuScene) Draw(screen *ebiten.Image) {
	m.drawShaken(screen, m.drawContent)
}
