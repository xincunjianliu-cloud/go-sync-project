package main

import (
	"math"
	"math/rand"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// examineMargin は、鍵の壁とブロックに、どれだけ離れた所から手が届くか(1マス)。
const examineMargin = screenTileSize

const autoSaveIntervalSeconds = 180.0
const autoSaveRetrySeconds = 30.0

func (s *FieldScene) updateAutoSave(dt float64) {
	if !s.game.AutoSaveEnabled {
		s.autoSaveElapsed = 0
		return
	}
	s.autoSaveElapsed += dt
	if s.autoSaveElapsed < autoSaveIntervalSeconds ||
		s.isMsgActive || s.inCutscene() ||
		s.encounterEffectActive || s.pendingAutoHealMessage != "" ||
		s.isItemGetActive || s.wallFadeActive || s.pushingBlock != nil ||
		// ボスを倒した後の会話と屋上のカギ・スキル強化の説明がまだのとき。ここで
		// 保存すると、読み込んだときに会話や説明を見られず、カギももらえない。
		s.justDefeatedBoss > 0 || s.pendingRooftopKey || s.skillUpgradeTutorialActive {
		return
	}

	if err := s.save(0); err != nil {
		s.autoSaveElapsed = autoSaveIntervalSeconds - autoSaveRetrySeconds
		return
	}
	s.autoSaveElapsed = 0
	s.autoSaveThumbPending = true
}

// requestAutoSave は、次に保存できるときにすぐオートセーブする。
func (s *FieldScene) requestAutoSave() {
	if s.game.AutoSaveEnabled {
		s.autoSaveElapsed = autoSaveIntervalSeconds
	}
}

func (s *FieldScene) openMessageLog() {
	s.isLogActive = true
	s.logScroll = scrollView{}
	s.logScroll.jumpTo(s.maxLogScroll())
	s.logCursorIndex = max(len(s.msgLog)-1, 0)
	s.game.Audio.PlaySEByKey("log_open")
}

func (s *FieldScene) maxLogScroll() float64 {
	return max(float64(len(s.msgLog)-logVisibleCount), 0)
}

// logScrollFromBottom は、いちばん新しい行から数えたログの表示位置。
func (s *FieldScene) logScrollFromBottom() float64 {
	return s.maxLogScroll() - s.logScroll.offset
}

func (s *FieldScene) moveLogCursor(delta int) bool {
	moved := moveListIndex(&s.logCursorIndex, delta, len(s.msgLog))
	s.logScroll.showRow(s.logCursorIndex, logVisibleCount, len(s.msgLog))
	return moved
}

func (s *FieldScene) updateMessageLog(dt float64) {
	// スクロールバーの下の方は右下の丸いボタンと重なるので、ログの間はボタンを使わない。
	if isConfirmKeyboardPressed() || isBackPressed() || isLogTogglePressed() {
		s.isLogActive = false
		s.game.Audio.PlaySEByKey("menu_close")
		return
	}
	if step := menuStepY(); step != 0 && s.moveLogCursor(step) {
		s.game.Audio.PlaySEByKey("cursor")
	}

	scroll := s.logScroll.update(dt, scrollArea{
		maxOffset: s.maxLogScroll(),
		unitPx:    float64(s.game.LogEntryImg.Bounds().Dy()) + logEntryGap,
		wheel:     messageLogViewport(s.game),
		drag:      tapRect{w: logScrollBarX - scrollBarTouchPad, h: gameHeight},
		bar:       logScrollBar(s.game, len(s.msgLog)),
	})
	if scroll.moved {
		s.logCursorIndex = s.logScroll.visibleRow(s.logCursorIndex, logVisibleCount, len(s.msgLog))
	}
	if scroll.tapped {
		if idx, ok := hitTestLogEntries(s.game, len(s.msgLog), s.logScrollFromBottom(), scroll.tap); ok {
			if idx != s.logCursorIndex {
				s.game.Audio.PlaySEByKey("cursor")
			}
			s.logCursorIndex = idx
		}
	}
}

// applyFieldDebugCheats mirrors BattleScene.applyDebugCheats (Shift+key,
// gated by debugModeEnabled) for field-scene tutorials and ending checks.
func (s *FieldScene) applyFieldDebugCheats() bool {
	if !debugModeEnabled || !ebiten.IsKeyPressed(ebiten.KeyShift) {
		return false
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyE) {
		s.startEnding()
		return true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyU) {
		s.skillUpgradeTutorialActive = true
	}
	return false
}

// dashSERearmDelay: ダッシュがこれより長く途切れたら、次のダッシュで効果音をもう一度鳴らす。
// スマホのスティックを切り返すと一瞬中心を通ってダッシュが切れるので、その程度では鳴らし直さない。
const dashSERearmDelay = 0.5

// updateDashSE はダッシュの始まりにだけ効果音を鳴らす。
func (s *FieldScene) updateDashSE(dt float64, dashing bool) {
	if dashing {
		if !s.dashSEPlayed {
			s.game.Audio.PlaySEByKey("dash")
			s.dashSEPlayed = true
		}
		s.dashIdleTime = 0
		return
	}
	s.dashIdleTime += dt
	if s.dashIdleTime >= dashSERearmDelay {
		s.dashSEPlayed = false
	}
}

func (s *FieldScene) Update(dt float64) Scene {
	s.tileAnimMs += dt * 1000
	s.updateScreenShake(dt)

	if s.applyFieldDebugCheats() {
		return s
	}
	s.updateAutoSave(dt)

	if s.mapNameBannerActive {
		s.mapNameBannerElapsed += dt
		if s.mapNameBannerElapsed >= mapNameBannerShowDuration+mapNameBannerFadeDuration {
			s.mapNameBannerActive = false
		}
	}

	if s.encounterEffectActive {
		s.encounterEffectTimer += dt
		if startBattle := s.pendingBattleStart; startBattle != nil && s.encounterEffectTimer >= encounterEffectDuration {
			s.pendingBattleStart = nil
			startBattle()
		}
		return s
	}

	s.updateTouchStick()
	s.wallAnimTick++

	if s.isLogActive {
		s.updateMessageLog(dt)
		return s
	}

	if s.isMsgActive {
		s.tickMessage()
	}

	if s.wallFadeActive {
		s.updateWallFade(dt)
		return s
	}

	if s.isItemGetActive {
		if s.itemGetAutoCloseTimer > 0 {
			s.itemGetAutoCloseTimer -= dt
			s.isItemGetActive = s.itemGetAutoCloseTimer > 0
		} else if isConfirmKeyPressed() || isEscapePressed() || len(justPressedTouchPoints()) > 0 {
			s.isItemGetActive = false
		}
		return s
	}

	if s.skillUpgradeTutorialActive && !s.isMsgActive {
		if isConfirmKeyPressed() || len(justPressedTouchPoints()) > 0 {
			s.game.Audio.PlaySEByKey("decide")
			s.skillUpgradeTutorialPage++
			if s.skillUpgradeTutorialPage >= skillUpgradeTutorialPageCount {
				s.skillUpgradeTutorialActive = false
				s.skillUpgradeTutorialPage = 0
			}
		}
		return s
	}

	if s.justDefeatedBoss > 0 {
		s.pendingRooftopKey = isRooftopKeyBoss(s.justDefeatedBoss)
		s.startDialogue(bossClearDialogues[s.justDefeatedBoss])
		s.justDefeatedBoss = 0
		return s
	}

	if s.pendingAutoHealMessage != "" {
		s.openCenterMessagePopupTimed(s.pendingAutoHealMessage, autoHealIntroMessageDuration)
		s.pendingAutoHealMessage = ""
		return s
	}

	if s.inCutscene() {
		s.updateCutscene(dt)
		return s
	}

	if s.isMsgActive {
		s.updateMessage(dt)
		return s
	}

	// ボスの撃破後の会話が終わったところで、屋上のカギを見せる。
	if s.pendingRooftopKey {
		s.pendingRooftopKey = false
		s.showRooftopKeyGet()
		return s
	}

	if (isConfirmKeyPressed() || s.promptPressed()) && s.confirmAction() {
		return s
	}
	return s.updateWalk(dt)
}

// inCutscene はイベントの演出(決まった道を歩く・暗転)の途中か。歩けないし、メニューも
// 開けない。
func (s *FieldScene) inCutscene() bool {
	return s.isCutscene || s.cseFadeMode != cseFadeNone
}

// updateCutscene はイベントの演出を進める。歩き終わって暗転も明けたら、startTriggerで
// 決めておいた会話を始める。
func (s *FieldScene) updateCutscene(dt float64) {
	if s.cseFadeMode == cseFadeDarken {
		s.cseFadeAlpha += cseFadeSpeed * dt
		if s.cseFadeAlpha >= 1 {
			s.cseFadeAlpha = 1
			s.cseFadeMode = cseFadeHold
		}
	}
	if s.cseFadeMode == cseFadeBrighten {
		s.cseFadeAlpha -= cseFadeSpeed * dt
		if s.cseFadeAlpha <= 0 {
			s.cseFadeAlpha = 0
			s.cseFadeMode = cseFadeNone
			if !s.isCutscene {
				s.beginMessage()
			}
		}
	}
	if s.cseFadeMode == cseFadeHold {
		s.cseDarkElapsed += dt
		if s.cseDarkElapsed >= cseDarkDuration {
			s.cseDarkElapsed = 0
			s.cseFadeMode = cseFadeBrighten
		}
	}
	if s.isCutscene {
		s.walkCutsceneRoute(dt)
	}
}

// walkCutsceneRoute は演出の道順(cutsceneRoute。歩いた分は前から消していく)を歩く。
func (s *FieldScene) walkCutsceneRoute(dt float64) {
	s.cseElapsed += dt

	step := s.cutsceneRoute[0]
	dist := min(cutsceneWalkSpeed*dt, step.Dist-s.currentStepDist)
	dx, dy := dirVector(step.Dir)
	s.dir = step.Dir
	s.px += dx * dist
	s.py += dy * dist
	s.animCount++
	s.currentStepDist += dist
	if s.currentStepDist >= step.Dist {
		s.cutsceneRoute = s.cutsceneRoute[1:]
		s.currentStepDist = 0
	}
	arrived := len(s.cutsceneRoute) == 0

	// 道順が短くて待つ時間より先に歩き終わったら、すぐ暗転を始める
	// (始めないと、会話に進まないまま終わってしまう)。
	if s.cseFadeMode == cseFadeWait && (arrived || s.cseElapsed >= cseFadeOutDelay) {
		s.cseFadeMode = cseFadeDarken
	}
	if !arrived {
		return
	}

	s.isCutscene = false
	s.animCount = 0
	s.px = math.Floor(s.px/16) * 16
	s.py = math.Floor(s.py/16) * 16
	s.cseDarkElapsed = 0
	if s.cseFadeMode == cseFadeNone {
		s.beginMessage()
	}
}

// tickMessage は、表示中の会話の字と立ち絵を1フレーム進める。
func (s *FieldScene) tickMessage() {
	line := s.msgTexts[s.msgIndex]
	s.msg.Speed = s.game.MessageSpeedTicks()
	s.msg.Tick()
	s.msg.UpdateCharaAnim(line.Speaker, line.Expression)
}

// updateMessage は表示中の会話を進める。
func (s *FieldScene) updateMessage(dt float64) {
	line := s.msgTexts[s.msgIndex]
	// 会話が戦闘などの命令から始まるとき(戦闘後の続きがすぐ次の戦闘など)。
	if s.runSceneChangeCommand(line) {
		return
	}
	// タイトルコールと会話の「間」は、ボタンを受け付けない(短いので飛ばせない)。
	if s.updateTitleCall(dt) || s.updateWait(dt) {
		return
	}

	if s.msgSkipConfirm {
		s.updateMessageSkipConfirm()
		return
	}

	if !s.mapSpeechBubble {
		if isSkipKeyPressed() || msgSkipControl.justPressed(s.game) {
			s.msgSkipConfirm = true
			s.msgSkipConfirmIdx = 1 // ほかの確認と同じく「いいえ」から
			lockDialogInput(&s.msgSkipLockTicks)
			s.game.Audio.PlaySEByKey("decide")
			return
		}
		if isAutoTogglePressed() || msgAutoControl.justPressed(s.game) {
			s.autoMode = !s.autoMode
			s.autoWaitElapsed = 0
		}
		if isLogTogglePressed() || msgLogControl.justPressed(s.game) {
			s.openMessageLog()
			return
		}
	}

	finished := s.msg.IsFinished(line)

	if isMessageAdvancePressed() || (s.mapSpeechBubble && len(justPressedTouchPoints()) > 0) {
		if finished {
			s.advanceMessage()
		} else {
			s.msg.SkipToEnd(line)
		}
		return
	}

	if !s.autoMode || !finished {
		s.autoWaitElapsed = 0
		return
	}
	s.autoWaitElapsed += dt
	if s.autoWaitElapsed >= autoWaitDuration(line) {
		s.autoWaitElapsed = 0
		s.advanceMessage()
	}
}

// confirmAction は歩いているときに決定を押した動き(調べる・進むなど)。
// することが無ければfalse。画面下の文字(promptLabel)と同じ順で選ぶ。
func (s *FieldScene) confirmAction() bool {
	switch {
	case s.pushingBlock != nil:
		s.endPushingBlock()
		return true
	case s.nearDoorEvent && s.triggerDoorWarp():
		return true
	case s.nearLockedRooftopDoor:
		s.examineLockedRooftopDoor()
		return true
	case s.nearBlock != nil:
		s.beginPushingBlock(s.nearBlock)
		return true
	}
	for obj, p := range eventObjects(s.tileMap.Layers) {
		if _, reach := s.examineReach(obj, p); reach {
			s.examine(obj, p)
			return true
		}
	}
	return false
}

// examine はしかけobjを調べる。
func (s *FieldScene) examine(obj TiledObject, p map[string]string) {
	text := p["text"]
	switch {
	case isKeyChestObj(p):
		s.openKeyChest(obj, strings.TrimPrefix(text, chestKeyTextPrefix))
	case isItemChestObj(p):
		s.openChest(obj, strings.TrimPrefix(text, chestTextPrefix))
	case isLockedWallObj(p):
		s.examineWall(obj)
	case isLeverObj(p):
		s.pullLever(obj)
	case text != "":
		key := chestKey(s.currentMap, obj)
		talk := resolveEventDialogue(text, p["repeattext"], s.game.SeenEvents[key])
		s.game.markEventSeen(key)
		s.requestAutoSave()
		s.startDialogue(talk)
	default:
		s.startDialogue(BossDialogue{Commands: []EventCommand{{Text: "調べるとなにかあるかもしれない"}}})
	}
}

// moveInput はこのフレームに歩く長さを返し、向きを変える。perFrameは1フレームに
// 歩く長さ。キーはいつも同じ速さで、スティックは倒し方が浅いとゆっくり歩く。
func (s *FieldScene) moveInput(perFrame float64) (moveX, moveY float64) {
	stickSpeed := perFrame * s.touchStickSpeedScale()
	for _, m := range [...]struct {
		dir      int
		key, alt ebiten.Key
		stick    bool
	}{
		{3, ebiten.KeyW, ebiten.KeyUp, s.stickDY < -stickDeadzone},
		{0, ebiten.KeyS, ebiten.KeyDown, s.stickDY > stickDeadzone},
		{1, ebiten.KeyA, ebiten.KeyLeft, s.stickDX < -stickDeadzone},
		{2, ebiten.KeyD, ebiten.KeyRight, s.stickDX > stickDeadzone},
	} {
		speed := stickSpeed
		if ebiten.IsKeyPressed(m.key) || ebiten.IsKeyPressed(m.alt) {
			speed = perFrame
		} else if !m.stick {
			continue
		}
		s.dir = m.dir
		if dx, dy := dirVector(m.dir); dx != 0 {
			moveX = dx * speed
		} else {
			moveY = dy * speed
		}
	}
	return moveX, moveY
}

// updateWalk は、会話も演出も無いときの1フレーム(歩く・メニューを開く・イベントや
// 敵に出会う)。
func (s *FieldScene) updateWalk(dt float64) Scene {
	if isDashTogglePressed() {
		s.game.IsDashing = !s.game.IsDashing
	}
	// ブロックを押している間はダッシュしない。
	s.isDashingNow = s.pushingBlock == nil && (s.game.IsDashing || s.touchStickDash())

	perFrame := s.playerCfg.MoveSpeed * dt
	if s.isDashingNow {
		perFrame *= s.playerCfg.DashSpeedMultiplier
	}
	prevDir := s.dir
	prevPx, prevPy := s.px, s.py
	moveX, moveY := s.moveInput(perFrame)
	hasInput := moveX != 0 || moveY != 0

	if s.pushingBlock != nil {
		s.updateBlockPush(dt, hasInput)
	} else if moveX != 0 && moveY != 0 {
		s.moveBoth(moveX, moveY)
	} else {
		s.moveAxis(moveX, true)
		s.moveAxis(moveY, false)
	}
	movedDist := math.Hypot(s.px-prevPx, s.py-prevPy)
	if s.pushingBlock == nil {
		s.resolveEmbeddedPosition()
	}

	if movedDist > 0 {
		s.animCount++
	} else {
		s.animCount = 0
	}
	s.updateDashSE(dt, s.isDashingNow && hasInput)

	s.checkDoorProximity()
	s.updateDarkness()
	if s.pushingBlock == nil {
		s.updateBlockDoors()
	}

	if isFieldMenuOpenKeyPressed() || fieldTouchMenuPressed() {
		if s.blockStepActive { // マスの途中のままセーブしないように、動かし終える
			s.finishBlockStep()
		}
		s.game.Audio.PlaySEByKey("menu_open")
		s.requestAutoSave()
		s.updateAutoSave(0)
		s.game.captureFieldThumbnail(s)
		if s.autoSaveThumbPending {
			s.game.saveThumbToFile(0)
			s.autoSaveThumbPending = false
		}
		s.updateObjectiveGuide()
		// メニューの間に指が離れても気づけないので、スティックはここで離したことにする。
		s.releaseStick()
		return NewMenuScene(s.game, s)
	}

	if isLogTogglePressed() {
		s.openMessageLog()
		return s
	}

	s.nearExamineEvent = false
	s.nearBlock = nil
	var enemyZone TiledObject // 今いる「敵が出る場所」と、そこに出る敵
	zoneEnemies := ""

	if s.pushingBlock == nil {
		for _, b := range s.blocks {
			if s.nearToBlock(b) && !s.blockIsLocked(b) {
				s.nearBlock = b
				s.nearExamineEvent = true
				break
			}
		}

		for obj, p := range eventObjects(s.tileMap.Layers) {
			if _, reach := s.examineReach(obj, p); reach && !s.examinedOut(obj, p) {
				s.nearExamineEvent = true
			}
			switch p["type"] {
			case evTypeTrigger:
				if !s.triggerDone(obj) && s.hitsTrigger(obj, prevPx, prevPy, prevDir) {
					s.startTrigger(obj, p)
					return s
				}
			case evTypeEnemy:
				if s.feetIn(obj, 0) {
					enemyZone, zoneEnemies = obj, p["text"]
				}
			}
		}
	}

	if movedDist > 0 && s.pushingBlock == nil {
		s.updateEncounter(movedDist, enemyZone, zoneEnemies)
	}
	return s
}

// triggerDone は、踏むと始まるイベントobjがもう始まらないか。ボスの前のイベントは
// ボスを倒すまで何度でも、ほかは1回だけ始まる。
func (s *FieldScene) triggerDone(obj TiledObject) bool {
	if bossID, ok := objPropInt(obj, "bossid"); ok {
		return isBossDefeated(s.game, bossID)
	}
	return s.game.SeenEvents[chestKey(s.currentMap, obj)]
}

// startTrigger は踏んだイベントobjを始める。「歩く道順」があれば歩きながら、
// 無ければその場で暗転して、明けたら会話になる。
func (s *FieldScene) startTrigger(obj TiledObject, p map[string]string) {
	if bossID, ok := objPropInt(obj, "bossid"); ok {
		s.applyDialogue(bossIntroDialogue(bossID))
	} else {
		if text := p["text"]; text != "" {
			s.applyDialogue(resolveEventDialogue(text, "", false))
		}
		s.game.markEventSeen(chestKey(s.currentMap, obj))
		s.requestAutoSave()
	}

	steps, _ := parseRoute(p["route"])
	if len(steps) == 0 {
		s.cseFadeMode = cseFadeDarken
		return
	}
	s.isCutscene = true
	s.cutsceneRoute = steps
	s.cseElapsed = 0
	s.cseFadeMode = cseFadeWait
}

// updateEncounter は、歩いた長さdistの分だけ敵に出会いやすくし、出会ったら戦闘に入る。
// zoneは今いる「敵が出る場所」、enemiesはそこに出る敵(いなければ空)。
func (s *FieldScene) updateEncounter(dist float64, zone TiledObject, enemies string) {
	if s.safetyDistance > 0 {
		s.safetyDistance -= dist
		return
	}
	if enemies == "" || *devNoEncounter {
		s.walkCooldown = 0
		s.encounterWeight = 0
		return
	}
	s.walkCooldown += dist
	if s.walkCooldown < encounterCheckDistance {
		return
	}
	s.walkCooldown = 0
	// 出やすさ(%)の分だけ、確率の上がり方が変わる。
	rate := encounterRateDefault
	if n, ok := objPropInt(zone, "rate"); ok && n > 0 {
		rate = n
	}
	s.encounterWeight += encounterWeightStep * float64(rate) / 100.0
	if rand.Float64()*100.0 >= s.encounterWeight {
		return
	}
	s.encounterWeight = 0
	names := rollEncounter(splitKeyNames(enemies), encounterMaxCount(zone))
	if len(names) == 0 {
		return
	}
	s.game.Audio.PlaySEByKey("encounter")
	// 戦闘の画像はロード地点で読み込み済み(scene_prep.go先頭を参照)。
	s.startEncounterEffect(func() {
		battle := NewBattleScene(s.game, s.currentMap, s.px, s.py, s.dir, "enemy", names)
		s.game.ChangeSceneWithFade(battle, fadeTimeBattleIn)
	})
}

// encounterMaxCount は「敵が出る場所」objで、一度に出る最大数。
func encounterMaxCount(obj TiledObject) int {
	if n, ok := objPropInt(obj, "maxcount"); ok && n > 1 {
		return min(n, maxEnemies)
	}
	return 1
}

// rollEncounter は、namesの敵から1〜maxCount体を選ぶ。
func rollEncounter(names []string, maxCount int) []string {
	if len(names) == 0 {
		return nil
	}
	chosen := make([]string, 1+rand.Intn(maxCount))
	for i := range chosen {
		chosen[i] = names[rand.Intn(len(names))]
	}
	return chosen
}

// startEncounterEffect は現在のフィールド画面を静止画として捉え、
// カメラが回転しながらズームインしていく演出を開始する。演出が終わると
// Update側でstartBattleを実行する。
func (s *FieldScene) startEncounterEffect(startBattle func()) {
	s.encounterEffectActive = true
	s.encounterSnapshotPending = true
	s.pendingBattleStart = startBattle
}

// examineReach は、objが調べるボタンで調べるしかけか(target)と、主人公が今それを
// 調べられる位置にいるか(reach)。ドアとブロックは別に扱う(checkDoorProximity・nearToBlock)。
// マップのチェック(map_check_examine.go)も、これで調べられる範囲の重なりを探す。
func (s *FieldScene) examineReach(obj TiledObject, p map[string]string) (target, reach bool) {
	if p["type"] != evTypeEvent {
		return false, false
	}
	switch {
	case isLeverControlledWallObj(p), isBlockObj(p), isBlockSpotObj(p), isBlockDoorObj(p):
		return false, false
	case isLockedWallObj(p):
		if s.wallIsOpen(obj) {
			return false, false
		}
		return true, s.feetIn(obj, examineMargin)
	case isLeverObj(p):
		return true, s.playerCanReachLever(obj)
	case isChestObj(p):
		return true, s.playerCanReachChest(obj)
	}
	return true, s.feetIn(obj, 0)
}

// examinedOut は、もう調べることの無いしかけか(開けた宝箱・上げたら戻せないレバー)。
func (s *FieldScene) examinedOut(obj TiledObject, p map[string]string) bool {
	if isLeverObj(p) {
		return p["oneway"] == "true" && s.game.RaisedLevers[p["id"]]
	}
	return isChestObj(p) && s.game.OpenedChests[chestKey(s.currentMap, obj)]
}

func rectsOverlap(ax1, ay1, ax2, ay2, bx1, by1, bx2, by2 float64) bool {
	return ax1 < bx2 && ax2 > bx1 && ay1 < by2 && ay2 > by1
}

func segmentIntersectsRect(x1, y1, x2, y2, rx, ry, rw, rh float64) bool {
	dx := x2 - x1
	dy := y2 - y1
	p := [4]float64{-dx, dx, -dy, dy}
	q := [4]float64{x1 - rx, rx + rw - x1, y1 - ry, ry + rh - y1}
	tMin, tMax := 0.0, 1.0
	for i := range 4 {
		if p[i] == 0 {
			if q[i] < 0 {
				return false
			}
			continue
		}
		if t := q[i] / p[i]; p[i] < 0 {
			tMin = max(tMin, t)
		} else {
			tMax = min(tMax, t)
		}
	}
	return tMin <= tMax
}

// triggerTouch は、イベントがどれだけ離れた所から始まるか。壁やボスに当たって止まると、
// 1px未満のすき間が残ることがあるので、ボスに重ねて置いたイベントも、ぶつかれば始まる
// ようにする。
const triggerTouch = 1.0

// hitsTrigger は、このフレームにプレイヤーの当たり判定矩形が(prevX,prevY)から
// 現在位置まで移動する間に、踏むと始まるイベントobjに触れたかを返す。
// 足元の1点だけで判定すると、左向きの当たり判定オフセットのせいで壁沿いを
// 斜め移動したときに通路幅ぴったりのトリガーを1px外れて素通りできてしまう
// ため、体の矩形ぶんトリガーを広げてから移動線分と交差判定する。
// 向きで矩形のオフセットが変わるので、前後フレームの向きの和集合を使う。
func (s *FieldScene) hitsTrigger(obj TiledObject, prevX, prevY float64, prevDir int) bool {
	l1, t1, r1, b1 := s.playerCfg.CollisionRectForDirAt(prevDir, 0, 0)
	l2, t2, r2, b2 := s.playerCfg.CollisionRectForDirAt(s.dir, 0, 0)
	left, top := min(l1, l2)-triggerTouch, min(t1, t2)-triggerTouch
	right, bottom := max(r1, r2)+triggerTouch, max(b1, b2)+triggerTouch
	return segmentIntersectsRect(prevX, prevY, s.px, s.py,
		obj.X-right, obj.Y-bottom, obj.Width+(right-left), obj.Height+(bottom-top))
}

func (s *FieldScene) collisionRectAt(x, y float64) (left, top, right, bottom float64) {
	return s.playerCfg.CollisionRectForDirAt(s.dir, x, y)
}

func (s *FieldScene) isWall(x, y float64) bool {
	left, top, right, bottom := s.collisionRectAt(x, y)
	return s.rectHitsObstacles(left, top, right, bottom, nil)
}

// rectHitsObstacles は四角が壁などやブロックに当たるか。excludeのブロックは数えない。
func (s *FieldScene) rectHitsObstacles(left, top, right, bottom float64, exclude *FieldBlock) bool {
	return s.rectHitsTerrain(left, top, right, bottom) ||
		slices.ContainsFunc(s.blocks, func(b *FieldBlock) bool {
			return b != exclude && rectsOverlap(left, top, right, bottom, b.X, b.Y, b.X+b.Width, b.Y+b.Height)
		})
}

// rectHitsTerrain は押せるブロック以外(壁タイル・見えない壁・閉じたレバー壁や
// ブロック扉・立っているボス・多角形)に当たるかを返す。ミニマップの塗り分けもこれを使う。
func (s *FieldScene) rectHitsTerrain(left, top, right, bottom float64) bool {
	return s.rectHitsTerrainWith(left, top, right, bottom, false)
}

// rectHitsTerrainWith は rectHitsTerrain と同じ。allOpen なら、レバー壁・鍵の壁・
// ブロック扉が全部開いて、ボスも倒したものとして判定する(いつか行ける場所を調べる用)。
func (s *FieldScene) rectHitsTerrainWith(left, top, right, bottom float64, allOpen bool) bool {
	for _, pt := range [4][2]float64{{left, top}, {right, top}, {left, bottom}, {right, bottom}} {
		// intだけだと0の方へ切り捨てるので、左と上は1マス外まで通れてしまう。
		tileX := int(math.Floor(pt[0] / float64(s.tileMap.TileWidth)))
		tileY := int(math.Floor(pt[1] / float64(s.tileMap.TileHeight)))
		if tileX < 0 || tileY < 0 || tileX >= s.tileMap.Width || tileY >= s.tileMap.Height {
			return true
		}
		if s.tileBlocksAt(tileY*s.tileMap.Width+tileX, allOpen) {
			return true
		}
	}

	for _, r := range s.collisions {
		if !rectsOverlap(left, top, right, bottom, r.X, r.Y, r.X+r.Width, r.Y+r.Height) {
			continue
		}
		if r.FromLayer && s.walkableOverRect(r.Layer, max(left, r.X), max(top, r.Y), min(right, r.X+r.Width), min(bottom, r.Y+r.Height), allOpen) {
			continue
		}
		return true
	}

	for obj, p := range eventObjects(s.tileMap.Layers) {
		// 宝箱は、置いた四角ではなく見えている絵の大きさで通れない。
		if isChestObj(p) {
			cl, ct, cr, cb := chestBodyRect(obj)
			if rectsOverlap(left, top, right, bottom, cl, ct, cr, cb) {
				return true
			}
			continue
		}
		if !rectsOverlap(left, top, right, bottom, obj.X, obj.Y, obj.X+obj.Width, obj.Y+obj.Height) {
			continue
		}
		switch {
		case isLeverControlledWallObj(p):
			if s.leverWallBlocks(obj, p, left, top, right, bottom, allOpen) {
				return true
			}
		case isWallObj(p):
			if !allOpen && !s.wallIsOpen(obj) {
				return true
			}
		case isBlockDoorObj(p):
			if !allOpen && !s.blockDoorIsOpen(obj) {
				return true
			}
		case p["type"] == evTypeBoss:
			if _, standing := s.game.standingBoss(p); standing && !allOpen {
				return true
			}
		}
	}

	for _, poly := range s.collisionPolygons {
		if !rectIntersectsPolygon(left, top, right, bottom, poly.Points) {
			continue
		}
		polyLeft, polyTop, polyRight, polyBottom := polygonBounds(poly.Points)
		if s.walkableOverRect(poly.Layer,
			max(left, polyLeft), max(top, polyTop),
			min(right, polyRight), min(bottom, polyBottom), allOpen) {
			continue
		}
		return true
	}

	return false
}

// tileBlocksAt はマスindexの、通れないレイヤーのタイルか wall タイルで通れないか。
// 通れないレイヤーでも通れる所は walkableOver を参照。
func (s *FieldScene) tileBlocksAt(index int, allOpen bool) bool {
	for li, layer := range s.tileMap.Layers {
		if index >= len(layer.Data) || layer.Data[index] == 0 {
			continue
		}
		if isLeverOpenLayer(layer) && !s.leverTileShown(index) {
			continue
		}
		if s.tileMap.wallGIDs[layer.Data[index]&^gidFlagMask] {
			return true
		}
		if isBlockingLayer(layer) && !s.walkableOver(li, index, allOpen) {
			return true
		}
	}
	return false
}

// walkableOver は、通れないレイヤー(layer番目)がふさいでいるマスindexを、それでも
// 通れるか。レバーの壁で通れる所か、上に「通れるレイヤー」(床・橋)を描いた所。
func (s *FieldScene) walkableOver(layer, index int, allOpen bool) bool {
	return s.leverPassAt(index, allOpen) || s.passableAbove(layer, index)
}

// passableAbove はマスindexに、layer番目より上の「通れるレイヤー」の絵があるか。
// 通れないレイヤーと重なった所は上にあるほうが勝つ。表示・非表示や主人公との
// 上下は見ない(通れないレイヤーと同じ)。
func (s *FieldScene) passableAbove(layer, index int) bool {
	for i := layer + 1; i < len(s.tileMap.Layers); i++ {
		l := s.tileMap.Layers[i]
		if isPassableLayer(l) && index < len(l.Data) && l.Data[index] != 0 {
			return true
		}
	}
	return false
}

// walkableOverRect は四角にかかるマスが全部 walkableOver か。
func (s *FieldScene) walkableOverRect(layer int, left, top, right, bottom float64, allOpen bool) bool {
	return s.allCellsInRect(left, top, right, bottom, func(i int) bool { return s.walkableOver(layer, i, allOpen) })
}

// allCellsInRect は四角にかかるマスが全部 ok か。マップの外は ok でないとする。
// 厚みの無い四角(線だけの多角形)は、線の両側のマスを見る。
func (s *FieldScene) allCellsInRect(left, top, right, bottom float64, ok func(index int) bool) bool {
	if right <= left {
		left, right = left-0.5, left+0.5
	}
	if bottom <= top {
		top, bottom = top-0.5, top+0.5
	}
	tw, th := float64(s.tileMap.TileWidth), float64(s.tileMap.TileHeight)
	for ty := int(math.Floor(top / th)); float64(ty)*th < bottom; ty++ {
		for tx := int(math.Floor(left / tw)); float64(tx)*tw < right; tx++ {
			if tx < 0 || ty < 0 || tx >= s.tileMap.Width || ty >= s.tileMap.Height || !ok(ty*s.tileMap.Width+tx) {
				return false
			}
		}
	}
	return true
}

func pointInPolygon(x, y float64, poly []TiledPoint) bool {
	inside := false
	prev := poly[len(poly)-1]
	for _, p := range poly {
		if (p.Y > y) != (prev.Y > y) && x < (prev.X-p.X)*(y-p.Y)/(prev.Y-p.Y)+p.X {
			inside = !inside
		}
		prev = p
	}
	return inside
}

func rectIntersectsPolygon(left, top, right, bottom float64, poly []TiledPoint) bool {
	if len(poly) < 3 {
		return false
	}
	for _, corner := range [4][2]float64{{left, top}, {right, top}, {right, bottom}, {left, bottom}} {
		if pointInPolygon(corner[0], corner[1], poly) {
			return true
		}
	}
	for i, point := range poly {
		if point.X >= left && point.X <= right && point.Y >= top && point.Y <= bottom {
			return true
		}
		next := poly[(i+1)%len(poly)]
		if segmentIntersectsRect(point.X, point.Y, next.X, next.Y, left, top, right-left, bottom-top) {
			return true
		}
	}
	return false
}

func polygonBounds(poly []TiledPoint) (left, top, right, bottom float64) {
	left, right = poly[0].X, poly[0].X
	top, bottom = poly[0].Y, poly[0].Y
	for _, point := range poly[1:] {
		left = min(left, point.X)
		right = max(right, point.X)
		top = min(top, point.Y)
		bottom = max(bottom, point.Y)
	}
	return left, top, right, bottom
}

// resolveEmbeddedPosition は、主人公が壁に埋まっていたら、いちばん近い空いた所へ出す。
func (s *FieldScene) resolveEmbeddedPosition() {
	if !s.isWall(s.px, s.py) {
		return
	}

	bestX, bestY, bestDist := s.px, s.py, math.Inf(1)
	for step := 1.0; step <= 32; step++ {
		for _, d := range [8][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
			nx, ny := s.px+d[0]*step, s.py+d[1]*step
			if dist := math.Hypot(nx-s.px, ny-s.py); dist < bestDist && !s.isWall(nx, ny) {
				bestX, bestY, bestDist = nx, ny, dist
			}
		}
	}
	s.px, s.py = bestX, bestY
}

// moveAxis は縦か横にdeltaだけ、壁に当たるまで1pxずつ進む。
func (s *FieldScene) moveAxis(delta float64, isX bool) {
	for rest := math.Abs(delta); rest > 0; rest-- {
		step := math.Copysign(min(rest, 1), delta)
		nx, ny := s.px, s.py
		if isX {
			nx += step
		} else {
			ny += step
		}
		if s.isWall(nx, ny) {
			return
		}
		s.px, s.py = nx, ny
	}
}

// moveBoth は斜めに進む。壁に当たったら、縦か横の進めるほうにだけ進む。
func (s *FieldScene) moveBoth(dx, dy float64) {
	steps := math.Ceil(max(math.Abs(dx), math.Abs(dy)))
	stepX, stepY := dx/steps, dy/steps
	for range int(steps) {
		if !s.isWall(s.px+stepX, s.py+stepY) {
			s.px += stepX
			s.py += stepY
			continue
		}
		if !s.isWall(s.px+stepX, s.py) {
			s.px += stepX
		}
		if !s.isWall(s.px, s.py+stepY) {
			s.py += stepY
		}
	}
}

func (s *FieldScene) checkDoorProximity() {
	s.nearDoorEvent = false
	s.nearLockedRooftopDoor = false

	for obj, p := range eventObjects(s.tileMap.Layers) {
		targetMap := p["targetmap"]
		if targetMap == "" || !s.feetIn(obj, 0) {
			continue
		}
		if bossID, ok := objPropInt(obj, "requireboss"); ok && bossID > 0 && !isBossDefeated(s.game, bossID) {
			continue
		}
		if isRooftopDoorObj(p) && rooftopKeysLeft(s.game) > 0 {
			s.nearLockedRooftopDoor = true
			return
		}

		s.nearDoorEvent = true
		s.pendingDoorMap = targetMap
		s.pendingDoorPoint = p["targetpoint"]
		if s.preparedDoorMap != targetMap {
			// ドアの前に立った時点で行き先の画像とBGMを準備し始め、
			// 実際に移動するときの暗転が延びないようにする。
			s.preparedDoorMap = targetMap
			s.game.prepareMap(targetMap)
		}
		return
	}
}

// triggerDoorWarp は今いるドアの行き先へ移動する。行き先が読めなければfalse。
func (s *FieldScene) triggerDoorWarp() bool {
	targetMap := s.pendingDoorMap
	if _, err := loadTiledMap(targetMap); err != nil {
		return false
	}
	s.game.Audio.PlaySEByKey("map_move")
	build := func() Scene {
		nextRoom, err := NewRoomScene(s.game, targetMap, s.px, s.py, s.pendingDoorPoint, s.dir)
		if err != nil {
			return nil
		}
		return nextRoom
	}
	// 別のマップへの移動はロード地点。行き先の準備はドアに近づいた時点で
	// 始めている(checkDoorProximity)ので、Loadingの待ちは短く済む。
	if targetMap != s.currentMap {
		s.game.ChangeSceneAtLoadPoint(targetMap, build, fadeTimeDoor)
	} else {
		s.game.ChangeSceneToMap(targetMap, build, fadeTimeDoor)
	}
	return true
}

// beginMessage は会話を開始する。会話データにBGM操作(STOP_BGM/PLAY_BGM_)が
// 無ければ、歩行中に流れていたBGMをそのまま継続する(applyStageCommands参照)。
func (s *FieldScene) beginMessage() {
	if !hasDialogueContent(s.msgTexts) {
		// 中身の無い会話(全部の行が空など)。メッセージ欄を開いても進行できなく
		// なるので、そもそも開かない。
		s.msgBackground = "" // 残すと、次に敵と出会う演出の後ろに出てしまう
		return
	}
	s.msg.Reset()
	s.isMsgActive = true
	s.runStageCommands()
	s.msg.Start()
}

func (s *FieldScene) endMessage() {
	s.game.Audio.PlaySEByKey("dialogue_end")
	s.isMsgActive = false
	s.msgTexts = nil
	s.msgIndex = 0
	s.msgBackground = ""
	s.msgBGM = ""
	s.mapSpeechBubble = false
	s.msgSkipConfirm = false
	s.autoMode = false
	s.autoWaitElapsed = 0
	s.titleCallElapsed = 0
	s.waitElapsed = 0
	s.nearExamineEvent = false
	s.game.Audio.FadeOutThenPlay(s.mapBGM, msgBGMFadeOut, msgBGMFadeIn)
}

// 会話中のBGM切り替えは画面の暗転を伴わないため、音だけで短くクロスフェード
// させて曲の切り替わりを自然に見せる。
const (
	msgBGMFadeOut = 0.4
	msgBGMFadeIn  = 0.6
)

const (
	autoBaseSeconds    = 0.4
	autoPerCharSeconds = 0.06
	msgLogMaxEntries   = 30
)

func autoWaitDuration(cmd EventCommand) float64 {
	return autoBaseSeconds + float64(utf8.RuneCountInString(cmd.Text))*autoPerCharSeconds
}

func (s *FieldScene) appendMessageLog(cmd EventCommand) {
	if cmd.Speaker == systemSpeaker || cmd.Text == "" {
		return
	}
	s.msgLog = append(s.msgLog, cmd)
	if len(s.msgLog) > msgLogMaxEntries {
		s.msgLog = s.msgLog[len(s.msgLog)-msgLogMaxEntries:]
	}
}

func (s *FieldScene) advanceMessage() {
	if !s.mapSpeechBubble {
		s.appendMessageLog(s.msgTexts[s.msgIndex])
	}
	s.msgIndex++
	s.continueMessage(true)
}

// continueMessage は1つ進めた後の行から会話を続ける(曲・背景の切り替え、
// 戦闘などのシーン切り替え、会話の終わりを処理する)。
func (s *FieldScene) continueMessage(playSE bool) {
	s.runStageCommands()
	if s.msgIndex >= len(s.msgTexts) {
		s.endMessage()
		return
	}
	if s.runSceneChangeCommand(s.msgTexts[s.msgIndex]) {
		return
	}
	if playSE {
		s.game.Audio.PlaySEByKey("decide")
	}
	s.msg.Start()
}

// runSceneChangeCommand はcmdが戦闘開始/エンディング開始の命令なら会話を閉じて
// シーン遷移を始め、trueを返す。それ以外の行なら何もせずfalseを返す。
func (s *FieldScene) runSceneChangeCommand(cmd EventCommand) bool {
	if cmd.Speaker != systemSpeaker {
		return false
	}
	enemyType, isBattle := strings.CutPrefix(cmd.Text, cmdStartBattlePrefix)
	if !isBattle && cmd.Text != cmdStartEnding {
		return false
	}
	isBossBattle := strings.HasPrefix(enemyType, "boss_")
	var talk *talkResume
	if isBattle && !isBossBattle {
		talk = s.saveTalk()
	}

	// 先に会話を閉じる(エンディング用サムネイルにメッセージ欄を写さないため)。
	s.isMsgActive = false
	s.msgTexts = nil
	s.msgIndex = 0

	switch {
	case isBossBattle:
		s.startEncounterEffect(func() {
			// 戦闘・ボスの画像がまだ読み込み中なら、暗転したまま待ってから始める。
			s.game.ChangeSceneToBossBattle(enemyType, func() Scene {
				return NewBattleScene(s.game, s.currentMap, s.px, s.py, s.dir, enemyType, nil)
			}, fadeTimeBossIn)
		})
		return true
	case isBattle:
		s.game.Audio.PlaySEByKey("encounter")
		s.startEncounterEffect(func() {
			s.game.ChangeSceneWhenTierReady(assetTierBattle, func() Scene {
				battle := NewBattleScene(s.game, s.currentMap, s.px, s.py, s.dir, "enemy", strings.Split(enemyType, ","))
				battle.talk = talk
				return battle
			}, fadeTimeBattleIn)
		})
		return true
	}
	s.msgBackground = ""
	s.msgBGM = ""
	s.startEnding()
	return true
}

// startEnding はエンディングへ移る。
func (s *FieldScene) startEnding() {
	s.game.captureFieldThumbnail(s)
	s.game.ChangeSceneWithFade(NewEndingScene(s.game, s), fadeTimeBossOut)
}

func (s *FieldScene) skipMessage() {
	s.autoMode = false
	s.msgSkipConfirm = false
	// 途中の曲や背景の切り替えは、戦闘後に会話の続きへ戻るときのために
	// 反映だけしておく(曲は鳴らさない)。
	for s.applyStageCommands(); s.msgIndex < len(s.msgTexts); s.applyStageCommands() {
		if s.runSceneChangeCommand(s.msgTexts[s.msgIndex]) {
			return
		}
		s.msgIndex++
	}
	s.endMessage()
}

func (s *FieldScene) updateMessageSkipConfirm() {
	switch pollYesNoDialog(s.game, &s.msgSkipConfirmIdx, &s.msgSkipLockTicks, true) {
	case confirmNo:
		s.msgSkipConfirm = false
	case confirmYes:
		s.skipMessage()
	}
}
