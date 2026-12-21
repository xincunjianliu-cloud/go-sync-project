package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const chestTriggerMargin = 32
const autoSaveIntervalSeconds = 180.0
const autoSaveRetrySeconds = 30.0

func (s *FieldScene) updateAutoSave(dt float64) {
	if s.game == nil || !s.game.AutoSaveEnabled {
		s.autoSaveElapsed = 0
		return
	}
	s.autoSaveElapsed += dt
	if s.autoSaveElapsed < autoSaveIntervalSeconds ||
		s.isMsgActive || s.isChoiceActive || s.isCutscene || s.cseFadeMode != 0 ||
		s.encounterEffectActive || s.pendingBattleStart != nil ||
		s.pendingAutoHealMessage != "" || s.isItemGetActive || s.wallFadeActive ||
		s.isPushingBlock || s.blockStepActive {
		return
	}

	globalActiveFieldInstanceForSave = s
	if err := SaveGame(0, s.currentMap, s.px, s.py, s.game.PlayerHP); err != nil {
		s.autoSaveElapsed = autoSaveIntervalSeconds - autoSaveRetrySeconds
		return
	}
	s.autoSaveElapsed = 0
	s.autoSaveThumbPending = true
}

func (s *FieldScene) requestAutoSave() {
	if s.game == nil || !s.game.AutoSaveEnabled {
		s.autoSaveElapsed = 0
		return
	}
	s.autoSaveElapsed = autoSaveIntervalSeconds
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
	if isConfirmKeyPressed() || isBackPressed() || isLogTogglePressed() {
		s.isLogActive = false
		s.game.Audio.PlaySEByKey("menu_close")
		return
	}
	if step := menuStepY(); step != 0 && s.moveLogCursor(step) {
		s.game.Audio.PlaySEByKey("cursor")
	}

	barX, _, barW, _ := logScrollBarRect(s.game, len(s.msgLog))
	_, trackY, trackHeight, thumbH := logScrollBarGeometry(s.game, len(s.msgLog))
	scroll := s.logScroll.update(dt, scrollArea{
		maxOffset: s.maxLogScroll(),
		unitPx:    float64(s.game.LogEntryImg.Bounds().Dy()) + logEntryGap,
		wheel:     messageLogViewport(s.game),
		drag:      tapRect{w: barX, h: float64(gameHeight)},
		bar:       tapRect{x: barX, y: trackY, w: barW, h: trackHeight},
		thumbH:    thumbH,
	})
	if scroll.moved {
		s.logCursorIndex = s.logScroll.visibleRow(s.logCursorIndex, logVisibleCount, len(s.msgLog))
	}
	if scroll.tapped {
		if idx, ok := hitTestLogEntries(s.game, len(s.msgLog), s.logScrollFromBottom(), scroll.tap.x, scroll.tap.y); ok {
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
	if !debugModeEnabled {
		return false
	}
	if !ebiten.IsKeyPressed(ebiten.KeyShift) {
		return false
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyE) {
		s.game.captureFieldThumbnail(s)
		s.game.ChangeSceneWithFade(NewEndingScene(s.game, s), fadeTimeBossOut)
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
	if s == nil {
		return s
	}
	s.tileAnimMs += dt * 1000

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
		if s.encounterEffectTimer >= encounterEffectDuration && s.pendingBattleStart != nil {
			s.encounterEffectTimer = encounterEffectDuration
			startBattle := s.pendingBattleStart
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

	currentSpeaker := ""
	currentExpression := 0
	if s.isMsgActive && s.msgIndex < len(s.msgTexts) {
		currentSpeaker = s.msgTexts[s.msgIndex].Speaker
		currentExpression = s.msgTexts[s.msgIndex].Expression
		s.msg.Speed = s.game.MessageSpeedTicks()
		s.msg.Tick()
		s.msg.UpdateCharaAnim(currentSpeaker, currentExpression)
	}
	if s.isChoiceActive {
		if moveListIndex(&s.choiceIndex, menuStepY(), 2) {
			s.game.Audio.PlaySEByKey("cursor")
		}
		tappedIdx, tappedOk := hitTestTapRects(s.choiceRowRects())
		tapped := tapArmSelectOrConfirm(tappedIdx, tappedOk, &s.choiceIndex, &s.choiceTapArmed, s.game.Audio)
		if isConfirmKeyPressed() || tapped {
			s.game.Audio.PlaySEByKey("decide")
			cb := s.onChoiceConfirm
			selected := s.choiceIndex
			s.isChoiceActive = false
			s.choiceOptions = nil
			s.onChoiceConfirm = nil
			if cb != nil {
				cb(selected)
			}
			s.requestAutoSave()
		}
		return s
	}

	if s.wallFadeActive {
		s.updateWallFade(dt)
		return s
	}

	if s.isItemGetActive {
		dismissed := false
		if s.itemGetAutoCloseOnly {
			s.itemGetAutoCloseTimer -= dt
			dismissed = s.itemGetAutoCloseTimer <= 0
		} else {
			dismissed = isConfirmKeyPressed() || isEscapePressed() || len(justPressedTouchPoints()) > 0
		}
		if dismissed {
			s.isItemGetActive = false
			s.itemGetName = ""
			s.itemGetSubLabel = ""
			s.itemGetPlainMessage = false
			s.itemGetAutoCloseOnly = false
			s.itemGetAutoCloseTimer = 0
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
		s.applyDialogue(bossClearDialogues[s.justDefeatedBoss])
		s.msgIndex = 0
		s.beginMessage()
		s.justDefeatedBoss = 0
		return s
	}

	if s.pendingAutoHealMessage != "" {
		msg := s.pendingAutoHealMessage
		s.pendingAutoHealMessage = ""
		s.openCenterMessagePopupTimed(msg, autoHealIntroMessageDuration)
		return s
	}

	if s.isCutscene || s.cseFadeMode == 2 || s.cseFadeMode == 3 || s.cseFadeMode == 4 {
		if s.cseFadeMode == 2 {
			s.cseFadeAlpha += cseFadeSpeed * dt
			if s.cseFadeAlpha >= 1.0 {
				s.cseFadeAlpha = 1.0
				s.cseFadeMode = 3
				if s.onDarkCallback != nil {
					cb := s.onDarkCallback
					s.onDarkCallback = nil
					cb()
				}

			}
		}

		if s.cseFadeMode == 4 {
			s.cseFadeAlpha -= cseFadeSpeed * dt
			if s.cseFadeAlpha <= 0 {
				s.cseFadeAlpha = 0
				s.cseFadeMode = 0
				if !s.isCutscene {
					if s.onFadeCompleteCallback != nil {
						cb := s.onFadeCompleteCallback
						s.onFadeCompleteCallback = nil
						cb()
					} else {
						s.beginMessage()
					}
				}
			}
			if !s.isCutscene {
				return s
			}
		}

		if s.cseFadeMode == 3 {
			s.cseDarkElapsed += dt
			if s.cseDarkElapsed >= cseDarkDuration {
				s.cseDarkElapsed = 0
				s.cseFadeMode = 4
			}
		}

		if s.isCutscene {
			cutsceneSpeed := 100.0 * dt
			movedThisFrame := false
			s.cseElapsed += dt

			if s.routeIndex < len(s.cutsceneRoute) {
				step := s.cutsceneRoute[s.routeIndex]
				moveDist := cutsceneSpeed

				if s.currentStepDist+moveDist > step.Dist {
					moveDist = step.Dist - s.currentStepDist
				}

				s.dir = step.Dir
				switch step.Dir {
				case 0:
					s.py += moveDist
				case 1:
					s.px -= moveDist
				case 2:
					s.px += moveDist
				case 3:
					s.py -= moveDist
				}

				s.currentStepDist += moveDist
				movedThisFrame = true

				if s.currentStepDist >= step.Dist {
					s.routeIndex++
					s.currentStepDist = 0
				}
			}
			if movedThisFrame {
				s.animCount++
			} else {
				s.animCount = 0
			}

			if s.cseFadeMode == 1 && s.cseElapsed >= cseFadeOutDelay {
				s.cseFadeMode = 2
			}

			if s.routeIndex >= len(s.cutsceneRoute) {
				s.isCutscene = false
				s.animCount = 0

				s.px = math.Floor(s.px/16) * 16
				s.py = math.Floor(s.py/16) * 16
				if s.cutsceneMessage != "" {
					s.applyCutsceneMessage()
					s.msgIndex = 0
				}

				if s.cseFadeMode == 0 {
					s.beginMessage()
				} else if s.cseFadeMode != 4 {
					s.cseDarkElapsed = 0
				}
			}
		}
		return s
	}

	if s.isMsgActive {
		// 会話が戦闘などの命令から始まるとき(戦闘後の続きがすぐ次の戦闘など)。
		if s.runSceneChangeCommand(s.msgTexts[s.msgIndex]) {
			return s
		}
		// タイトルコールの間はボタンを受け付けない(短いので飛ばせない)。
		if next, ok := s.updateTitleCall(dt); ok {
			return next
		}
		// 会話の「間」も同じく、ボタンでは飛ばせない。
		if next, ok := s.updateWait(dt); ok {
			return next
		}

		if s.msgSkipConfirm {
			return s.updateMessageSkipConfirm()
		}

		s.msg.Speed = s.game.MessageSpeedTicks()

		if !s.mapSpeechBubble {
			if isSkipKeyPressed() || isSkipIconJustPressed(s.game) {
				s.msgSkipConfirm = true
				s.msgSkipConfirmIdx = 1 // ほかの確認と同じく「いいえ」から
				lockDialogInput(&s.msgSkipLockTicks)
				s.game.Audio.PlaySEByKey("decide")
				return s
			}
			if isAutoTogglePressed() || isAutoIconJustPressed(s.game) {
				s.autoMode = !s.autoMode
				s.autoWaitElapsed = 0
			}
			if isLogTogglePressed() || isLogIconJustPressed(s.game) {
				s.openMessageLog()
				return s
			}
		}

		finished := s.msg.IsFinished(s.msgTexts[s.msgIndex])

		advancePressed := isMessageAdvancePressed() || (s.mapSpeechBubble && len(justPressedTouchPoints()) > 0)
		if advancePressed {
			if !finished {
				s.msg.SkipToEnd(s.msgTexts[s.msgIndex])
				return s
			}
			return s.advanceMessage()
		}

		if !s.mapSpeechBubble && s.autoMode && finished {
			s.autoWaitElapsed += dt
			if s.autoWaitElapsed >= autoWaitDuration(s.msgTexts[s.msgIndex]) {
				s.autoWaitElapsed = 0
				return s.advanceMessage()
			}
		} else {
			s.autoWaitElapsed = 0
		}

		return s
	}

	// ボスの撃破後の会話が終わったところで、屋上のカギを見せる。
	if s.pendingRooftopKey {
		s.pendingRooftopKey = false
		s.showRooftopKeyGet()
		return s
	}

	playerFootX := s.px
	playerFootY := s.py

	if isConfirmKeyPressed() || s.promptPressed() {
		if s.isPushingBlock {
			s.endPushingBlock()
			return s
		}

		if s.nearDoorEvent {
			if next := s.triggerDoorWarp(); next != nil {
				return next
			}
		}
		if s.nearLockedRooftopDoor {
			s.examineLockedRooftopDoor()
			return s
		}

		if s.nearBlockID != "" {
			s.beginPushingBlock(s.nearBlockID)
			return s
		}

		for obj, p := range eventObjects(s.tileMap.Layers) {
			evText := p["text"]
			isKeyChest := isKeyChestObj(p)
			isItemChest := isItemChestObj(p)
			isLockedWall := isLockedWallObj(p)
			isLever := isLeverObj(p)

			if target, reach := s.examineReach(obj, p); !target || !reach {
				continue
			}

			if isKeyChest {
				s.openKeyChest(obj, strings.TrimPrefix(evText, chestKeyTextPrefix))
				return s
			} else if isItemChest {
				s.openChest(obj, strings.TrimPrefix(evText, chestTextPrefix))
				return s
			} else if isLockedWall {
				s.examineWall(obj)
				return s
			} else if isLever {
				s.pullLever(obj)
				return s
			} else if evText != "" {
				key := chestKey(s.currentMap, obj)
				seen := s.game.SeenEvents[key]
				s.applyDialogue(resolveEventDialogue(evText, p["repeattext"], seen))
				s.game.markEventSeen(key)
				s.requestAutoSave()
			} else {
				s.applyDialogue(BossDialogue{Commands: []EventCommand{{Speaker: "", Text: "調べるとなにかあるかもしれない"}}})
			}

			s.msgIndex = 0
			s.beginMessage()
			return s
		}
	}

	if isDashTogglePressed() {
		s.game.IsDashing = !s.game.IsDashing
	}

	s.isDashingNow = s.game.IsDashing || s.touchStickDash()

	perFrame := s.playerCfg.MoveSpeed * dt
	if s.isDashingNow && !s.isPushingBlock {
		perFrame *= s.playerCfg.DashSpeedMultiplier
	}
	touchDx, touchDy := s.touchMoveDir()
	touchScale := s.touchStickSpeedScale()

	// Keyboard input always moves at full speed; the touch stick scales
	// smoothly from a light tap up to full speed as it's pushed further,
	// giving analog-feeling precision instead of an all-or-nothing snap.
	prevDir := s.dir
	moveX, moveY := 0.0, 0.0
	if ebiten.IsKeyPressed(ebiten.KeyW) || ebiten.IsKeyPressed(ebiten.KeyUp) {
		moveY = -perFrame
		s.dir = 3
	} else if touchDy < 0 {
		moveY = -perFrame * touchScale
		s.dir = 3
	}
	if ebiten.IsKeyPressed(ebiten.KeyS) || ebiten.IsKeyPressed(ebiten.KeyDown) {
		moveY = perFrame
		s.dir = 0
	} else if touchDy > 0 {
		moveY = perFrame * touchScale
		s.dir = 0
	}
	if ebiten.IsKeyPressed(ebiten.KeyA) || ebiten.IsKeyPressed(ebiten.KeyLeft) {
		moveX = -perFrame
		s.dir = 1
	} else if touchDx < 0 {
		moveX = -perFrame * touchScale
		s.dir = 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyD) || ebiten.IsKeyPressed(ebiten.KeyRight) {
		moveX = perFrame
		s.dir = 2
	} else if touchDx > 0 {
		moveX = perFrame * touchScale
		s.dir = 2
	}

	prevPx, prevPy := s.px, s.py

	actualMovedDist := 0.0
	if s.isPushingBlock {
		actualMovedDist += s.updateBlockPush(dt, moveX != 0 || moveY != 0)
	} else if moveX != 0 && moveY != 0 {
		actualMovedDist += s.moveBoth(moveX, moveY)
	} else {
		actualMovedDist += s.moveAxis(moveX, true)
		actualMovedDist += s.moveAxis(moveY, false)
	}

	encounterMovedDist := math.Hypot(s.px-prevPx, s.py-prevPy)
	if !s.isPushingBlock && s.isWall(s.px, s.py) {
		s.resolveEmbeddedPosition()
	}

	if actualMovedDist > 0 {
		s.animCount++
	} else {
		s.animCount = 0
	}
	s.updateDashSE(dt, s.isDashingNow && (moveX != 0 || moveY != 0))
	moved := actualMovedDist > 0

	s.checkDoorProximity()
	s.updateDarkness()
	if !s.isPushingBlock {
		s.updateBlockDoors()
	}
	s.updateScreenShake(dt)

	if isFieldMenuOpenKeyPressed() || fieldTouchMenuPressed() {
		s.game.Audio.PlaySEByKey("menu_open")
		s.requestAutoSave()
		s.updateAutoSave(0)
		s.game.captureFieldThumbnail(s)
		if s.autoSaveThumbPending {
			s.game.saveThumbToFile(0)
			s.autoSaveThumbPending = false
		}
		s.updateObjectiveGuide()
		return NewMenuScene(s.game, s)
	}

	if isLogTogglePressed() {
		s.openMessageLog()
		return s
	}

	var targetEnemiesStr string
	targetMaxCount := 1
	targetRate := encounterRateDefault
	s.nearExamineEvent = false
	s.nearBlockID = ""

	if !s.isPushingBlock {
		for _, b := range s.blocks {
			if s.blockIsLocked(b) {
				continue
			}
			if blockNear(b, playerFootX, playerFootY) {
				s.nearBlockID = b.ID
				s.nearExamineEvent = true
				break
			}
		}

		for obj, p := range eventObjects(s.tileMap.Layers) {
			evType := p["type"]
			evText := p["text"]
			routeStr := p["route"]

			if isChestObj(p) {
				if !s.game.OpenedChests[chestKey(s.currentMap, obj)] && s.playerCanReachChest(obj) {
					s.nearExamineEvent = true
				}
			} else if isLockedWallObj(p) {
				if !s.wallIsOpen(obj) &&
					objContainsMargin(obj, playerFootX, playerFootY, chestTriggerMargin) {
					s.nearExamineEvent = true
				}
			} else if isLeverControlledWallObj(p) {
			} else if isLeverObj(p) {
				exhausted := p["oneway"] == "true" && s.game.RaisedLevers[p["id"]]
				if !exhausted && s.playerCanReachLever(obj) {
					s.nearExamineEvent = true
				}
			} else if isBlockObj(p) || isBlockSpotObj(p) || isBlockDoorObj(p) {
			} else if evType == evTypeEvent && objContains(obj, playerFootX, playerFootY) {
				s.nearExamineEvent = true
			}

			if evType == evTypeTrigger {
				bossID, hasBossID := objPropInt(obj, "bossid")

				if hasBossID && isBossDefeated(s.game, bossID) {
					continue
				}

				// ボスID無しのトリガーは1回きりの演出として扱う。踏むたびに
				// 同じ台詞が流れるのは不自然なので、2回目以降セリフに切り替える
				// のではなく、一度発火したら二度と発火しないようにする。
				var triggerKey string
				if !hasBossID {
					triggerKey = chestKey(s.currentMap, obj)
					if s.game.SeenEvents[triggerKey] {
						continue
					}
				}

				if s.bodySweepHitsRect(prevPx, prevPy, prevDir, obj.X, obj.Y, obj.Width, obj.Height) {

					if hasBossID {
						s.cutsceneMessage = fmt.Sprintf("%s%d", bossTextPrefix, bossID)
					} else {
						s.cutsceneMessage = evText
						s.game.markEventSeen(triggerKey)
						s.requestAutoSave()
					}
					s.cutsceneHasBossID = hasBossID

					if routeStr == "" || routeStr == "<nil>" {
						s.cseFadeAlpha = 0
						s.cseFadeMode = 2
						s.onDarkCallback = nil
						s.onFadeCompleteCallback = func() {
							s.applyCutsceneMessage()
							s.msgIndex = 0
							s.beginMessage()
						}
						return s
					}

					steps, _ := parseRoute(strings.TrimSuffix(routeStr, "<nil>"))
					if len(steps) == 0 {
						steps = []MoveStep{{Dir: s.dir, Dist: 0}}
					}

					s.isCutscene = true
					s.cutsceneRoute = steps
					s.routeIndex = 0
					s.currentStepDist = 0
					s.cseElapsed = 0
					s.cseFadeAlpha = 0
					s.cseFadeMode = 1
					return s
				}
			}

			if evType == evTypeEnemy && objContains(obj, playerFootX, playerFootY) {
				targetEnemiesStr = evText
				targetMaxCount = 1
				if n, ok := objPropInt(obj, "maxcount"); ok && n > 1 {
					targetMaxCount = min(n, maxEnemies)
				}
				targetRate = encounterRateDefault
				if n, ok := objPropInt(obj, "rate"); ok && n > 0 {
					targetRate = n
				}
			}
		}
	}

	if moved && actualMovedDist > 0 {
		if s.safetyDistance > 0 {
			s.safetyDistance -= encounterMovedDist
		} else if targetEnemiesStr != "" && !*devNoEncounter {
			// 戦闘の画像はロード地点で読み込み済み(scene_prep.go先頭を参照)。
			s.walkCooldown += encounterMovedDist
			if s.walkCooldown >= 32.0 {
				s.walkCooldown = 0
				// 出やすさ(%)の分だけ、確率の上がり方が変わる。
				s.encounterWeight += encounterWeightStep * float64(targetRate) / 100.0
				if rand.Float64()*100.0 < s.encounterWeight {
					s.encounterWeight = 0.0
					allowedEnemies := strings.Split(targetEnemiesStr, ",")
					count := 1 + rand.Intn(targetMaxCount)
					chosenEnemyNames := make([]string, count)
					for i := range count {
						chosenEnemyNames[i] = strings.TrimSpace(allowedEnemies[rand.Intn(len(allowedEnemies))])
					}
					s.game.Audio.PlaySEByKey("encounter")
					s.startEncounterEffect(func() {
						battleScene := NewBattleScene(s.game, s.currentMap, s.px, s.py, s.dir, "enemy", chosenEnemyNames)
						s.game.ChangeSceneWithFade(battleScene, fadeTimeBattleIn)
					})
					return s
				}
			}
		} else {
			s.walkCooldown = 0
			s.encounterWeight = 0.0
		}
	}
	return s
}

// startEncounterEffect は現在のフィールド画面を静止画として捉え、
// カメラが回転しながらズームインしていく演出を開始する。演出が終わると
// Update側でstartBattleを実行する。
func (s *FieldScene) startEncounterEffect(startBattle func()) {
	s.encounterEffectActive = true
	s.encounterSnapshotPending = true
	s.encounterEffectTimer = 0
	s.pendingBattleStart = startBattle
}

// examineReach は、objが調べるボタンで調べるしかけか(target)と、主人公が今それを
// 調べられる位置にいるか(reach)。ドアとブロックは別に扱う(checkDoorProximity・blockNear)。
// マップのチェック(map_check_examine.go)も、これで調べられる範囲の重なりを探す。
func (s *FieldScene) examineReach(obj TiledObject, p map[string]string) (target, reach bool) {
	if p["type"] != evTypeEvent || strings.HasPrefix(p["text"], bossTextPrefix) {
		return false, false
	}
	switch {
	case isLeverControlledWallObj(p), isBlockObj(p), isBlockSpotObj(p), isBlockDoorObj(p):
		return false, false
	case isLockedWallObj(p):
		if s.wallIsOpen(obj) {
			return false, false
		}
		return true, objContainsMargin(obj, s.px, s.py, chestTriggerMargin)
	case isLeverObj(p):
		return true, s.playerCanReachLever(obj)
	case isChestObj(p):
		return true, s.playerCanReachChest(obj)
	}
	return true, objContains(obj, s.px, s.py)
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
		t := q[i] / p[i]
		if p[i] < 0 {
			if t > tMax {
				return false
			}
			if t > tMin {
				tMin = t
			}
		} else {
			if t < tMin {
				return false
			}
			if t < tMax {
				tMax = t
			}
		}
	}
	return true
}

// bodySweepHitsRect は、このフレームにプレイヤーの当たり判定矩形が
// (prevX,prevY)から現在位置まで移動する間に矩形rと重なったかを返す。
// 足元の1点だけで判定すると、左向きの当たり判定オフセットのせいで壁沿いを
// 斜め移動したときに通路幅ぴったりのトリガーを1px外れて素通りできてしまう
// ため、体の矩形ぶんトリガーを広げてから移動線分と交差判定する。
// 向きで矩形のオフセットが変わるので、前後フレームの向きの和集合を使う。
func (s *FieldScene) bodySweepHitsRect(prevX, prevY float64, prevDir int, rx, ry, rw, rh float64) bool {
	l1, t1, r1, b1 := s.playerCfg.CollisionRectForDirAt(prevDir, 0, 0)
	l2, t2, r2, b2 := s.playerCfg.CollisionRectForDirAt(s.dir, 0, 0)
	left, top := math.Min(l1, l2), math.Min(t1, t2)
	right, bottom := math.Max(r1, r2), math.Max(b1, b2)
	return segmentIntersectsRect(prevX, prevY, s.px, s.py,
		rx-right, ry-bottom, rw+(right-left), rh+(bottom-top))
}

func (s *FieldScene) collisionRectAt(x, y float64) (left, top, right, bottom float64) {
	return s.playerCfg.CollisionRectForDirAt(s.dir, x, y)
}

func (s *FieldScene) isWall(x, y float64) bool {
	if s.tileMap.TileWidth == 0 || s.tileMap.TileHeight == 0 {
		return true
	}
	left, top, right, bottom := s.collisionRectAt(x, y)
	return s.rectHitsObstacles(left, top, right, bottom, "")
}

func (s *FieldScene) rectHitsObstacles(left, top, right, bottom float64, excludeBlockID string) bool {
	if s.rectHitsTerrain(left, top, right, bottom) {
		return true
	}
	for _, b := range s.blocks {
		if b.ID == excludeBlockID {
			continue
		}
		if rectsOverlap(left, top, right, bottom, b.X, b.Y, b.X+b.Width, b.Y+b.Height) {
			return true
		}
	}
	return false
}

// rectHitsTerrain は押せるブロック以外(壁タイル・見えない壁・閉じたレバー壁や
// ブロック扉・多角形)に当たるかを返す。ミニマップの塗り分けもこれを使う。
func (s *FieldScene) rectHitsTerrain(left, top, right, bottom float64) bool {
	return s.rectHitsTerrainWith(left, top, right, bottom, false)
}

// rectHitsTerrainWith は rectHitsTerrain と同じ。allOpen なら、レバー壁・鍵の壁・
// ブロック扉が全部開いたものとして判定する(いつか行ける場所を調べる用)。
func (s *FieldScene) rectHitsTerrainWith(left, top, right, bottom float64, allOpen bool) bool {
	checkPoints := [][2]float64{{left, top}, {right, top}, {left, bottom}, {right, bottom}}
	for _, pt := range checkPoints {
		tileX := int(pt[0] / float64(s.tileMap.TileWidth))
		tileY := int(pt[1] / float64(s.tileMap.TileHeight))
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
			cl, ct, cr, cb := s.chestBodyRect(obj)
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
		}
	}

	for _, poly := range s.collisionPolygons {
		if !rectIntersectsPolygon(left, top, right, bottom, poly.Points) {
			continue
		}
		polyLeft, polyTop, polyRight, polyBottom, ok := polygonBounds(poly.Points)
		if ok && s.walkableOverRect(poly.Layer,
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
	n := len(poly)
	if n < 3 {
		return false
	}
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := poly[i].X, poly[i].Y
		xj, yj := poly[j].X, poly[j].Y
		if ((yi > y) != (yj > y)) &&
			(x < (xj-xi)*(y-yi)/(yj-yi)+xi) {
			inside = !inside
		}
	}
	return inside
}

func rectIntersectsPolygon(left, top, right, bottom float64, poly []TiledPoint) bool {
	if len(poly) < 3 {
		return false
	}
	for _, corner := range [][2]float64{{left, top}, {right, top}, {right, bottom}, {left, bottom}} {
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

func polygonBounds(poly []TiledPoint) (left, top, right, bottom float64, ok bool) {
	if len(poly) == 0 {
		return 0, 0, 0, 0, false
	}
	left, right = poly[0].X, poly[0].X
	top, bottom = poly[0].Y, poly[0].Y
	for _, point := range poly[1:] {
		left = min(left, point.X)
		right = max(right, point.X)
		top = min(top, point.Y)
		bottom = max(bottom, point.Y)
	}
	return left, top, right, bottom, true
}

func (s *FieldScene) resolveEmbeddedPosition() {
	if s == nil {
		return
	}
	if !s.isWall(s.px, s.py) {
		return
	}

	bestX, bestY := s.px, s.py
	bestDist := math.Inf(1)
	for step := 1; step <= 32; step++ {
		for _, axis := range []struct {
			dx float64
			dy float64
		}{
			{dx: -1, dy: 0},
			{dx: 1, dy: 0},
			{dx: 0, dy: -1},
			{dx: 0, dy: 1},
			{dx: -1, dy: -1},
			{dx: 1, dy: -1},
			{dx: -1, dy: 1},
			{dx: 1, dy: 1},
		} {
			nx := s.px + axis.dx*float64(step)
			ny := s.py + axis.dy*float64(step)
			if !s.isWall(nx, ny) {
				dist := math.Hypot(nx-s.px, ny-s.py)
				if dist < bestDist {
					bestX, bestY = nx, ny
					bestDist = dist
				}
			}
		}
	}
	if math.IsInf(bestDist, 1) {
		return
	}
	s.px, s.py = bestX, bestY
}

func (s *FieldScene) moveAxis(delta float64, isX bool) float64 {
	if delta == 0 {
		return 0
	}
	step := 1.0
	if delta < 0 {
		step = -1.0
	}
	remaining := math.Abs(delta)
	moved := 0.0
	for remaining > 0 {
		amt := math.Min(remaining, 1.0)
		nx, ny := s.px, s.py
		if isX {
			nx += step * amt
		} else {
			ny += step * amt
		}
		if !s.isWall(nx, ny) {
			if isX {
				s.px += step * amt
			} else {
				s.py += step * amt
			}
			moved += amt
		} else {
			break
		}
		remaining -= amt
	}
	return moved
}

func (s *FieldScene) moveBoth(dx, dy float64) float64 {
	if dx == 0 && dy == 0 {
		return 0
	}
	steps := int(math.Ceil(math.Max(math.Abs(dx), math.Abs(dy))))
	if steps <= 0 {
		steps = 1
	}
	stepX := dx / float64(steps)
	stepY := dy / float64(steps)
	moved := 0.0
	for i := 0; i < steps; i++ {
		nx := s.px + stepX
		ny := s.py + stepY
		if !s.isWall(nx, ny) {
			s.px, s.py = nx, ny
			moved += math.Abs(stepX) + math.Abs(stepY)
		} else {
			if !s.isWall(s.px+stepX, s.py) {
				s.px += stepX
				moved += math.Abs(stepX)
			}
			if !s.isWall(s.px, s.py+stepY) {
				s.py += stepY
				moved += math.Abs(stepY)
			}
		}
	}
	return moved
}

func (s *FieldScene) checkDoorProximity() {
	px, py := s.px, s.py
	s.nearDoorEvent = false
	s.nearLockedRooftopDoor = false

	for obj, p := range eventObjects(s.tileMap.Layers) {
		if !objContains(obj, px, py) {
			continue
		}
		targetMap := p["targetmap"]
		targetPoint := p["targetpoint"]

		if targetMap == "" {
			continue
		}

		if bossID, ok := objPropInt(obj, "requireboss"); ok && bossID > 0 && !isBossDefeated(s.game, bossID) {
			continue
		}
		if isRooftopDoorObj(p) && !hasAllRooftopKeys(s.game) {
			s.nearLockedRooftopDoor = true
			return
		}

		s.nearDoorEvent = true
		s.pendingDoorMap = targetMap
		if s.preparedDoorMap != targetMap {
			// ドアの前に立った時点で行き先の画像とBGMを準備し始め、
			// 実際に移動するときの暗転が延びないようにする。
			s.preparedDoorMap = targetMap
			s.game.prepareMap(targetMap)
		}
		s.pendingDoorPoint = targetPoint
		s.pendingDoorX = s.px
		s.pendingDoorY = s.py
		s.pendingDoorDir = s.dir
		return
	}
}

func (s *FieldScene) triggerDoorWarp() Scene {
	if !s.nearDoorEvent {
		return nil
	}
	targetMap, x, y, point, dir := s.pendingDoorMap, s.pendingDoorX, s.pendingDoorY, s.pendingDoorPoint, s.pendingDoorDir
	if _, err := loadTiledMap(targetMap); err != nil {
		return nil
	}
	s.game.Audio.PlaySEByKey("map_move")
	build := func() Scene {
		nextRoom, err := NewRoomScene(s.game, targetMap, x, y, point, dir)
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
	return s
}

// beginMessage は会話を開始する。会話データにBGM操作(STOP_BGM/PLAY_BGM_)が
// 無ければ、歩行中に流れていたBGMをそのまま継続する(applyStageCommands参照)。
func (s *FieldScene) beginMessage() {
	if !hasDialogueContent(s.msgTexts) {
		// 中身の無い会話(全行が空テキストでfilterEmptyCommandsに落とされた
		// プレースホルダー等)。メッセージ欄を開いても進行できなくなるので、
		// そもそも開かない。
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
	s.game.Audio.FadeOutThenPlay(s.mapBGM, msgBGMFadeOut, msgBGMFadeIn, false)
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
	return autoBaseSeconds + float64(len([]rune(cmd.Text)))*autoPerCharSeconds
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

func (s *FieldScene) advanceMessage() Scene {
	if !s.mapSpeechBubble {
		s.appendMessageLog(s.msgTexts[s.msgIndex])
	}
	s.msgIndex++
	return s.continueMessage(true)
}

// continueMessage は1つ進めた後の行から会話を続ける(曲・背景の切り替え、
// 戦闘などのシーン切り替え、会話の終わりを処理する)。
func (s *FieldScene) continueMessage(playSE bool) Scene {
	s.runStageCommands()
	if s.msgIndex < len(s.msgTexts) {
		if s.runSceneChangeCommand(s.msgTexts[s.msgIndex]) {
			return s
		}
		if playSE {
			s.game.Audio.PlaySEByKey("decide")
		}
		s.msg.Start()
	}

	if s.msgIndex >= len(s.msgTexts) {
		if s.onChoiceConfirm != nil {
			s.isChoiceActive = true
			s.choiceIndex = 0
			s.choiceTapArmed = false
		} else {
			s.endMessage()
		}
	}
	return s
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
	s.game.captureFieldThumbnail(s)
	s.game.ChangeSceneWithFade(NewEndingScene(s.game, s), fadeTimeBossOut)
	return true
}

func (s *FieldScene) skipMessage() Scene {
	s.autoMode = false
	s.msgSkipConfirm = false
	// 途中の曲や背景の切り替えは、戦闘後に会話の続きへ戻るときのために
	// 反映だけしておく(曲は鳴らさない)。
	for s.applyStageCommands(); s.msgIndex < len(s.msgTexts); s.applyStageCommands() {
		if s.runSceneChangeCommand(s.msgTexts[s.msgIndex]) {
			return s
		}
		s.msgIndex++
	}
	if s.onChoiceConfirm != nil {
		s.isMsgActive = false
		s.isChoiceActive = true
		s.choiceIndex = 0
		s.choiceTapArmed = false
	} else {
		s.endMessage()
	}
	return s
}

func (s *FieldScene) updateMessageSkipConfirm() Scene {
	switch pollYesNoDialog(s.game, &s.msgSkipConfirmIdx, &s.msgSkipLockTicks, true) {
	case confirmPending:
		return s
	case confirmNo:
		s.msgSkipConfirm = false
		return s
	}
	return s.skipMessage()
}
