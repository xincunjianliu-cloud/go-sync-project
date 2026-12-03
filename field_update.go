package main

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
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
		s.isMsgActive || s.isChoiceActive || s.isCutscene ||
		s.isMenuActive || s.encounterEffectActive || s.pendingBattleStart != nil ||
		s.pendingAutoHealMessage || s.isItemGetActive || s.wallFadeActive ||
		s.isPushingBlock || s.blockStepActive {
		return
	}

	globalActiveFieldInstanceForSave = s
	if err := SaveGame(0, s.currentMap, s.px, s.py, s.game.PlayerHP); err != nil {
		loadTrace("オートセーブに失敗しました: %v", err)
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
	s.logScrollOffset = 0
	s.logScrollTarget = 0
	s.logCursorIndex = max(len(s.msgLog)-1, 0)
	s.game.Audio.PlaySEByKey("log_open")
}

func (s *FieldScene) moveLogCursor(delta int) bool {
	n := len(s.msgLog)
	if n == 0 {
		return false
	}
	oldIndex := s.logCursorIndex
	s.logCursorIndex = max(0, min(s.logCursorIndex+delta, n-1))
	if s.logCursorIndex == oldIndex {
		return false
	}
	endIndex := n - int(s.logScrollOffset)
	startIndex := max(endIndex-logVisibleCount, 0)
	if s.logCursorIndex < startIndex {
		s.logScrollOffset = max(float64(n-s.logCursorIndex-logVisibleCount), 0)
	} else if s.logCursorIndex > endIndex-1 {
		s.logScrollOffset = max(float64(n-s.logCursorIndex-1), 0)
	}
	s.logScrollTarget = s.logScrollOffset
	return true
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
		s.game.ChangeSceneWithFade(NewEndingScene(s.game, s), fadeTimeBossOut)
		return true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyU) {
		s.skillUpgradeTutorialActive = true
	}
	return false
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
		if isMenuUpRepeat() {
			if s.moveLogCursor(-1) {
				s.game.Audio.PlaySEByKey("cursor")
			}
		}
		if isMenuDownRepeat() {
			if s.moveLogCursor(1) {
				s.game.Audio.PlaySEByKey("cursor")
			}
		}

		maxLogScroll := max(float64(len(s.msgLog)-logVisibleCount), 0)
		s.logScrollTarget = max(0, min(s.logScrollTarget, maxLogScroll))
		s.logScrollOffset = approachScrollPosition(s.logScrollOffset, s.logScrollTarget, dt, maxLogScroll)
		barX, _, barW, _ := logScrollBarRect(s.game, len(s.msgLog))
		_, trackY, trackHeight, thumbH := logScrollBarGeometry(s.game, len(s.msgLog))
		barHitbox := scrollBarHitbox(barX, trackY, barW, trackHeight, scrollBarTouchPad)
		barPosition := maxLogScroll - s.logScrollOffset
		barPosition, changed, _ := updateScrollBarPosition(
			&s.logScrollBarDrag, barHitbox, thumbH, barPosition, maxLogScroll,
		)
		if changed {
			s.logScrollOffset = maxLogScroll - barPosition
			s.logScrollTarget = s.logScrollOffset
		}
		scrollBarHeld := s.logScrollBarDrag.active
		rowPitch := float64(s.game.LogEntryImg.Bounds().Dy()) + logEntryGap
		if wheelY := wheelDeltaInViewport(messageLogViewport(s.game)); wheelY != 0 && !scrollBarHeld && rowPitch > 0 {
			s.logScrollTarget = scrollPositionByWheel(s.logScrollTarget, -wheelY, maxLogScroll, rowPitch)
		}
		if !scrollBarHeld {
			barX, _, _, _ := logScrollBarGeometry(s.game, len(s.msgLog))
			moveAmt := s.logDrag.step(0, 0, barX-scrollBarTouchPad, float64(gameHeight))
			if moveAmt != 0 && rowPitch > 0 {
				s.logScrollOffset = scrollPositionAfterDrag(s.logScrollOffset, moveAmt/rowPitch, 0, maxLogScroll)
				s.logScrollTarget = s.logScrollOffset
			}
			if s.logDrag.justTapped {
				if idx, ok := hitTestLogEntries(s.game, len(s.msgLog), s.logScrollOffset, s.logDrag.tapX, s.logDrag.tapY); ok {
					if idx != s.logCursorIndex {
						s.game.Audio.PlaySEByKey("cursor")
					}
					s.logCursorIndex = idx
				}
			}
		}
		if isConfirmKeyPressed() || isEscapePressed() || isLogTogglePressed() {
			s.isLogActive = false
			s.game.Audio.PlaySEByKey("menu_close")
		}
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
		if moveBinaryChoiceIndex(&s.choiceIndex, isMenuUpPressed(), isMenuDownPressed()) {
			s.game.Audio.PlaySEByKey("cursor")
		}
		if isConfirmKeyPressed() {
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

	if s.skillUpgradeTutorialActive {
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
		s.applyDialogue(bossClearDialogues[s.justDefeatedBoss])
		s.msgIndex = 0
		s.beginMessage()
		s.justDefeatedBoss = 0
		return s
	}

	if s.pendingAutoHealMessage {
		s.pendingAutoHealMessage = false
		s.openCenterMessagePopupTimed(autoHealIntroMessage, autoHealIntroMessageDuration)
		return s
	}

	if s.isCutscene || s.cseFadeMode == 2 || s.cseFadeMode == 3 || s.cseFadeMode == 4 {
		if s.cseFadeMode == 2 {
			s.cseFadeAlpha += s.cseFadeSpeed * dt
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
			s.cseFadeAlpha -= s.cseFadeSpeed * dt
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
			if s.cseDarkElapsed >= s.CseDarkDuration {
				s.cseDarkElapsed = 0
				s.cseFadeMode = 4
				if s.cseFadeInSpeed > 0 {
					s.cseFadeSpeed = s.cseFadeInSpeed
				} else {
					s.cseFadeSpeed = 1.0 / 0.4
				}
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

			if s.cseFadeMode == 1 && s.cseElapsed >= s.CseFadeOutDelay {
				s.cseFadeMode = 2
				s.cseFadeSpeed = 1.0 / 0.4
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
		if s.msgSkipConfirm {
			return s.updateMessageSkipConfirm()
		}

		s.msg.Speed = s.game.MessageSpeedTicks()

		if !s.mapSpeechBubble {
			if isSkipKeyPressed() || isSkipIconJustPressed(s.game) {
				s.msgSkipConfirm = true
				s.msgSkipConfirmIdx = 0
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

	playerFootX := s.px
	playerFootY := s.py

	if isConfirmKeyPressed() {
		if s.isPushingBlock {
			s.endPushingBlock()
			return s
		}

		if s.nearDoorEvent {
			if next := s.triggerDoorWarp(); next != nil {
				return next
			}
		}

		if s.nearBlockID != "" {
			s.beginPushingBlock(s.nearBlockID)
			return s
		}

		for _, layer := range s.tileMap.Layers {
			if !isEventsLayer(layer) {
				continue
			}
			for _, obj := range layer.Objects {
				p := objProps(obj)
				evType := p["type"]
				evText := p["text"]
				isKeyChest := isKeyChestObj(p)
				isItemChest := isItemChestObj(p)
				isChest := isKeyChest || isItemChest
				isLockedWall := isLockedWallObj(p)
				isLeverControlledWall := isLeverControlledWallObj(p)
				isLever := isLeverObj(p)

				if isLockedWall && s.wallIsOpen(obj) {
					continue
				}
				if isLeverControlledWall {
					continue
				}
				if isBlockObj(p) || isBlockSpotObj(p) || isBlockDoorObj(p) {
					continue
				}

				if isChest || isLockedWall || isLever {
					if !objContainsMargin(obj, playerFootX, playerFootY, chestTriggerMargin) {
						continue
					}
				} else if !objContains(obj, playerFootX, playerFootY) {
					continue
				}

				if evType == evTypeEvent && !strings.HasPrefix(evText, bossTextPrefix) {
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
		if s.isDashingNow && !s.dashSEPlayed {
			s.game.Audio.PlaySEByKey("dash")
		}
		s.dashSEPlayed = s.isDashingNow
	} else {
		s.animCount = 0
		s.dashSEPlayed = false
	}
	moved := actualMovedDist > 0

	s.checkDoorProximity()
	s.updateObjectiveGuide()
	s.updateDarkness()
	if !s.isPushingBlock {
		s.updateBlockDoors()
	}
	s.updateScreenShake(dt)

	if inpututil.IsKeyJustPressed(ebiten.KeyM) || fieldTouchMenuPressed() {
		s.game.Audio.PlaySEByKey("menu_open")
		s.requestAutoSave()
		s.updateAutoSave(0)
		if s.autoSaveThumbPending {
			s.game.saveThumbToFile(0)
			s.autoSaveThumbPending = false
		}
		return NewMenuScene(s.game, s)
	}

	if isLogTogglePressed() {
		s.openMessageLog()
		return s
	}

	var targetEnemiesStr string
	targetMaxCount := 1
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

		for _, layer := range s.tileMap.Layers {
			if !isEventsLayer(layer) {
				continue
			}
			for _, obj := range layer.Objects {
				p := objProps(obj)
				evType := p["type"]
				evText := p["text"]
				routeStr := p["route"]

				if isChestObj(p) {
					if !s.game.OpenedChests[chestKey(s.currentMap, obj)] &&
						objContainsMargin(obj, playerFootX, playerFootY, chestTriggerMargin) {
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
					if !exhausted && objContainsMargin(obj, playerFootX, playerFootY, chestTriggerMargin) {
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
							s.pendingCutsceneMsg = fmt.Sprintf("%s%d", bossTextPrefix, bossID)
						} else {
							s.pendingCutsceneMsg = evText
							s.game.markEventSeen(triggerKey)
							s.requestAutoSave()
						}
						s.cutsceneHasBossID = hasBossID

						if routeStr == "" || routeStr == "<nil>" {
							s.cutsceneMessage = s.pendingCutsceneMsg
							s.cseFadeAlpha = 0
							s.cseFadeMode = 2
							s.cseFadeSpeed = 1.0 / 0.4
							s.onDarkCallback = nil
							s.onFadeCompleteCallback = func() {
								s.applyCutsceneMessage()
								s.msgIndex = 0
								s.beginMessage()
							}
							return s
						}

						s.pendingCutsceneRoute = []MoveStep{}

						steps, _ := parseRoute(strings.TrimSuffix(routeStr, "<nil>"))
						if len(steps) > 0 {
							s.pendingCutsceneRoute = append(s.pendingCutsceneRoute, steps...)
						} else {
							s.pendingCutsceneRoute = append(s.pendingCutsceneRoute, MoveStep{Dir: s.dir, Dist: 0})
						}

						totalDist := 0.0
						for _, step := range s.pendingCutsceneRoute {
							totalDist += step.Dist
						}
						s.cseTotalDuration = totalDist / 100.0

						s.isCutscene = true
						s.cutsceneMessage = s.pendingCutsceneMsg
						s.cutsceneRoute = s.pendingCutsceneRoute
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
				s.encounterWeight += 0.01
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
		if r.WalkOnTop && s.coveredAboveRect(r.Layer, max(left, r.X), max(top, r.Y), min(right, r.X+r.Width), min(bottom, r.Y+r.Height), allOpen) {
			continue
		}
		return true
	}

	for _, layer := range s.tileMap.Layers {
		if !isEventsLayer(layer) {
			continue
		}
		for _, obj := range layer.Objects {
			p := objProps(obj)
			switch {
			case isWallObj(p):
				if (allOpen || s.wallIsOpen(obj)) && !isLeverWallVisualOnly(p) {
					continue
				}
			case isBlockDoorObj(p):
				if allOpen || s.blockDoorIsOpen(obj) {
					continue
				}
			default:
				continue
			}
			if rectsOverlap(left, top, right, bottom, obj.X, obj.Y, obj.X+obj.Width, obj.Y+obj.Height) {
				return true
			}
		}
	}

	for _, poly := range s.collisionPolygons {
		if !rectIntersectsPolygon(left, top, right, bottom, poly.Points) {
			continue
		}
		if poly.WalkOnTop {
			polyLeft, polyTop, polyRight, polyBottom, ok := polygonBounds(poly.Points)
			if ok && s.coveredAboveRect(poly.Layer,
				max(left, polyLeft), max(top, polyTop),
				min(right, polyRight), min(bottom, polyBottom), allOpen) {
				continue
			}
		}
		return true
	}

	return false
}

// tileBlocksAt はマスindexの、通れないレイヤーのタイルか wall タイルで通れないか。
// 「上に絵を描いた所は通れる」レイヤーのタイルは、上に絵があれば通れる。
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
		if isBlockingLayer(layer) && !(isWalkOnTopLayer(layer) && s.coveredAbove(li, index, allOpen)) {
			return true
		}
	}
	return false
}

// coveredAbove はマスindexに、layer番目より上・主人公より下のふつうのレイヤーの
// 絵があるか(水の上に描いた床・橋)。非表示のレイヤーと、まだ出ていない
// レバーで出るレイヤーの絵は数えない。allOpen ならレバーの絵は全部出たものとする。
func (s *FieldScene) coveredAbove(layer, index int, allOpen bool) bool {
	layers := s.tileMap.Layers
	for i := layer + 1; i < len(layers); i++ {
		l := layers[i]
		if isPlayerLayer(l) {
			break
		}
		if l.Type != "tilelayer" || isBlockingLayer(l) || index >= len(l.Data) || l.Data[index] == 0 {
			continue
		}
		if isLeverOpenLayer(l) {
			if allOpen || s.leverTileShown(index) {
				return true
			}
			continue
		}
		if l.drawn() {
			return true
		}
	}
	return false
}

// coveredAboveRect は四角の中が全部 coveredAbove か。四隅と、タイル1マスごとの点を調べる。
func (s *FieldScene) coveredAboveRect(layer int, left, top, right, bottom float64, allOpen bool) bool {
	tw, th := s.tileMap.TileWidth, s.tileMap.TileHeight
	for y := top; ; y += float64(th) {
		y = min(y, bottom)
		for x := left; ; x += float64(tw) {
			x = min(x, right)
			tx, ty := int(x)/tw, int(y)/th
			if x < 0 || y < 0 || tx >= s.tileMap.Width || ty >= s.tileMap.Height ||
				!s.coveredAbove(layer, ty*s.tileMap.Width+tx, allOpen) {
				return false
			}
			if x >= right {
				break
			}
		}
		if y >= bottom {
			break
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

	for _, layer := range s.tileMap.Layers {
		if !isEventsLayer(layer) {
			continue
		}
		for _, obj := range layer.Objects {
			if !objContains(obj, px, py) {
				continue
			}
			p := objProps(obj)
			targetMap := p["targetmap"]
			targetPoint := p["targetpoint"]

			if targetMap == "" {
				continue
			}

			if bossID, ok := objPropInt(obj, "requireboss"); ok && bossID > 0 && !isBossDefeated(s.game, bossID) {
				continue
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
// 無ければ、歩行中に流れていたBGMをそのまま継続する(runBGMCommands参照)。
func (s *FieldScene) beginMessage() {
	if len(s.msgTexts) == 0 {
		// 中身の無い会話(全行が空テキストでfilterEmptyCommandsに落とされた
		// プレースホルダー等)。メッセージ欄を開いてもmsgTexts[0]に何も無く
		// 進行できなくなるので、そもそも開かない。
		return
	}
	s.msg.Reset()
	s.isMsgActive = true
	s.runBGMCommands()
	s.msg.Start()
}

// runBGMCommands は現在位置にある SYSTEM_COMMAND のBGM操作を消化する。
// STOP_BGM はフェードアウトして無音に、PLAY_BGM_<キー> はそのBGMへ切り替える
// (会話終了時はマップBGMへ戻る)。
func (s *FieldScene) runBGMCommands() {
	for s.msgIndex < len(s.msgTexts) {
		cmd := s.msgTexts[s.msgIndex]
		if cmd.Speaker != systemSpeaker {
			return
		}
		switch {
		case cmd.Text == cmdStopBGM:
			s.game.Audio.FadeOutBGM(msgBGMFadeOut)
		case strings.HasPrefix(cmd.Text, cmdPlayBGMPrefix):
			if path, ok := resolveBGMKey(strings.TrimPrefix(cmd.Text, cmdPlayBGMPrefix)); ok {
				s.game.Audio.FadeOutThenPlay(path, msgBGMFadeOut, msgBGMFadeIn, false)
			}
		default:
			return
		}
		s.msgIndex++
	}
}

func (s *FieldScene) endMessage() {
	s.game.Audio.PlaySEByKey("dialogue_end")
	s.isMsgActive = false
	s.msgTexts = nil
	s.msgIndex = 0
	s.msgBackground = ""
	s.mapSpeechBubble = false
	s.msgSkipConfirm = false
	s.autoMode = false
	s.autoWaitElapsed = 0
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
	s.runBGMCommands()
	if s.msgIndex < len(s.msgTexts) {
		if s.runSceneChangeCommand(s.msgTexts[s.msgIndex]) {
			return s
		}
		s.game.Audio.PlaySEByKey("decide")
		s.msg.Start()
	}

	if s.msgIndex >= len(s.msgTexts) {
		if s.onChoiceConfirm != nil {
			s.isChoiceActive = true
			s.choiceIndex = 0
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
	bossType, isBattle := strings.CutPrefix(cmd.Text, cmdStartBattlePrefix)
	if !isBattle && cmd.Text != cmdStartEnding {
		return false
	}

	// 先に会話を閉じる(エンディング用サムネイルにメッセージ欄を写さないため)。
	s.isMsgActive = false
	s.msgTexts = nil
	s.msgIndex = 0

	if isBattle {
		s.startEncounterEffect(func() {
			// 戦闘・ボスの画像がまだ読み込み中なら、暗転したまま待ってから始める。
			s.game.ChangeSceneToBossBattle(bossType, func() Scene {
				return NewBattleScene(s.game, s.currentMap, s.px, s.py, s.dir, bossType, nil)
			}, fadeTimeBossIn)
		})
		return true
	}
	s.game.captureFieldThumbnail(s)
	s.game.ChangeSceneWithFade(NewEndingScene(s.game, s), fadeTimeBossOut)
	return true
}

func (s *FieldScene) skipMessage() Scene {
	s.autoMode = false
	s.msgSkipConfirm = false
	if slices.ContainsFunc(s.msgTexts, s.runSceneChangeCommand) {
		return s
	}
	if s.onChoiceConfirm != nil {
		s.isMsgActive = false
		s.isChoiceActive = true
		s.choiceIndex = 0
	} else {
		s.endMessage()
	}
	return s
}

func (s *FieldScene) updateMessageSkipConfirm() Scene {
	if moveBinaryChoiceIndex(&s.msgSkipConfirmIdx, isMenuUpPressed(), isMenuDownPressed()) {
		s.game.Audio.PlaySEByKey("cursor")
	}
	if isEscapePressed() {
		s.msgSkipConfirm = false
		s.game.Audio.PlaySEByKey("cancel")
		return s
	}
	tappedIdx, tappedOk := hitTestConfirmDialog(confirmImageOffsetX)
	tapped := tapSelectOrConfirm(tappedIdx, tappedOk, &s.msgSkipConfirmIdx, s.game.Audio)
	if !isConfirmKeyPressed() && !tapped {
		return s
	}
	if s.msgSkipConfirmIdx == 1 {
		s.msgSkipConfirm = false
		s.game.Audio.PlaySEByKey("cancel")
		return s
	}
	s.game.Audio.PlaySEByKey("decide")
	return s.skipMessage()
}
