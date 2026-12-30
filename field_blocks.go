package main

import (
	"math"
	"math/rand"
	"slices"
)

type FieldBlock struct {
	ID            string
	X, Y          float64
	Width, Height float64
}

func blockKey(mapPath, id string) string {
	return mapPath + "|" + id
}

// nearToBlock は、主人公がブロックbをつかめる所にいるか。
func (s *FieldScene) nearToBlock(b *FieldBlock) bool {
	return s.feetIn(TiledObject{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}, examineMargin)
}

func (s *FieldScene) beginPushingBlock(b *FieldBlock) {
	s.pushingBlock = b
	s.nearExamineEvent = false
	s.nearBlock = nil
}

func (s *FieldScene) endPushingBlock() {
	if s.blockStepActive {
		s.finishBlockStep()
	}
	s.pushingBlock = nil
	s.updateBlockDoors()
}

const blockStepDuration = 0.16

// dirVector は向き(0=下 1=左 2=右 3=上)に1進むときの縦と横。
func dirVector(dir int) (dx, dy float64) {
	switch dir {
	case 1:
		return -1, 0
	case 2:
		return 1, 0
	case 3:
		return 0, -1
	}
	return 0, 1
}

// updateBlockPush はブロックを押して1マスずつ動かす。
func (s *FieldScene) updateBlockPush(dt float64, inputHeld bool) {
	block := s.pushingBlock
	if s.blockStepActive {
		s.blockStepElapsed += dt
		t := s.blockStepElapsed / blockStepDuration
		if t >= 1 {
			s.finishBlockStep()
			return
		}
		s.px = lerp(s.blockStepStartPX, s.blockStepTargetPX, t)
		s.py = lerp(s.blockStepStartPY, s.blockStepTargetPY, t)
		block.X = lerp(s.blockStepStartBX, s.blockStepTargetBX, t)
		block.Y = lerp(s.blockStepStartBY, s.blockStepTargetBY, t)
		return
	}
	if !inputHeld {
		return
	}

	dirX, dirY := dirVector(s.dir)
	stepX, stepY := dirX*float64(s.tileMap.TileWidth), dirY*float64(s.tileMap.TileHeight)
	targetPX, targetPY := s.px+stepX, s.py+stepY
	targetBX, targetBY := block.X+stepX, block.Y+stepY
	left, top, right, bottom := s.collisionRectAt(targetPX, targetPY)
	if s.rectHitsObstacles(targetBX, targetBY, targetBX+block.Width, targetBY+block.Height, block) ||
		s.rectHitsObstacles(left, top, right, bottom, block) {
		return
	}

	s.blockStepActive = true
	s.blockStepElapsed = 0
	s.blockStepStartPX, s.blockStepStartPY = s.px, s.py
	s.blockStepTargetPX, s.blockStepTargetPY = targetPX, targetPY
	s.blockStepStartBX, s.blockStepStartBY = block.X, block.Y
	s.blockStepTargetBX, s.blockStepTargetBY = targetBX, targetBY
}

func (s *FieldScene) finishBlockStep() {
	block := s.pushingBlock
	s.px, s.py = s.blockStepTargetPX, s.blockStepTargetPY
	block.X, block.Y = s.blockStepTargetBX, s.blockStepTargetBY
	s.blockStepActive = false
	s.game.BlockPositions[blockKey(s.currentMap, block.ID)] = [2]float64{block.X, block.Y}
	s.requestAutoSave()
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

const blockSpotTolerance = 4.0

func blockOnSpot(b *FieldBlock, spot TiledObject) bool {
	return math.Abs(b.X-spot.X) <= blockSpotTolerance && math.Abs(b.Y-spot.Y) <= blockSpotTolerance
}

// blockSpotFilled は、ブロックを置く場所spotIDにブロックが乗っているか。
func (s *FieldScene) blockSpotFilled(spotID string) bool {
	for obj, p := range eventObjects(s.tileMap.Layers) {
		if isBlockSpotObj(p) && p["id"] == spotID {
			return slices.ContainsFunc(s.blocks, func(b *FieldBlock) bool { return blockOnSpot(b, obj) })
		}
	}
	return false
}

func (s *FieldScene) blockDoorIsOpen(obj TiledObject) bool {
	return s.game.UnlockedBlockDoors[chestKey(s.currentMap, obj)]
}

func (s *FieldScene) spotBelongsToOpenDoor(spotID string) bool {
	for obj, p := range eventObjects(s.tileMap.Layers) {
		if isBlockDoorObj(p) && s.blockDoorIsOpen(obj) && slices.Contains(splitKeyNames(p["spots"]), spotID) {
			return true
		}
	}
	return false
}

// blockIsLocked は、ブロックが置く場所に乗って扉を開けたあとか(もう押せない)。
func (s *FieldScene) blockIsLocked(b *FieldBlock) bool {
	for obj, p := range eventObjects(s.tileMap.Layers) {
		if isBlockSpotObj(p) && blockOnSpot(b, obj) && s.spotBelongsToOpenDoor(p["id"]) {
			return true
		}
	}
	return false
}

// updateBlockDoors は、置く場所が全部うまったブロックの扉を開ける。
func (s *FieldScene) updateBlockDoors() {
	for obj, p := range eventObjects(s.tileMap.Layers) {
		if !isBlockDoorObj(p) || s.blockDoorIsOpen(obj) {
			continue
		}
		spotIDs := splitKeyNames(p["spots"])
		unfilled := func(id string) bool { return !s.blockSpotFilled(id) }
		if len(spotIDs) == 0 || slices.ContainsFunc(spotIDs, unfilled) {
			continue
		}
		s.game.UnlockedBlockDoors[chestKey(s.currentMap, obj)] = true
		s.invalidateMinimap()
		s.screenShakeTimer = doorOpenShakeDuration
	}
}

// ブロックの扉が開いたときの画面のゆれの、長さ(秒)と大きさ。
const (
	doorOpenShakeDuration = 0.4
	doorOpenShakePower    = 6.0
)

func (s *FieldScene) updateScreenShake(dt float64) {
	if s.screenShakeTimer <= 0 {
		return
	}
	s.screenShakeTimer -= dt
	if s.screenShakeTimer <= 0 {
		s.screenShakeX, s.screenShakeY = 0, 0
		return
	}
	power := doorOpenShakePower * math.Sin(s.screenShakeTimer/doorOpenShakeDuration*math.Pi)
	s.screenShakeX = (rand.Float64()*2.0 - 1.0) * power
	s.screenShakeY = (rand.Float64()*2.0 - 1.0) * power
}
