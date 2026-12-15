package main

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (s *FieldScene) Draw(screen *ebiten.Image) {
	if s == nil {
		return
	}

	if s.encounterEffectActive {
		if s.encounterSnapshotPending {
			s.drawBackdrop(screen)
			s.encounterSnapshot = s.game.screenScratch()
			s.encounterSnapshot.DrawImage(screen, nil)
			s.encounterSnapshotPending = false
		}
		s.drawEncounterEffect(screen)
		return
	}

	s.drawBackdrop(screen)

	if s.isMsgActive {
		if !s.mapSpeechBubble {
			s.msg.DrawChara(screen, s.game)
		}
	}

	if s.isMsgActive && s.msgIndex >= 0 && s.msgIndex < len(s.msgTexts) && s.msgTexts[s.msgIndex].Speaker != systemSpeaker {
		if s.mapSpeechBubble {
			s.drawMapSpeechBubble(screen, s.msgTexts[s.msgIndex], 28)
		} else {
			s.msg.Draw(screen, s.msgTexts[s.msgIndex], s.game, msgFontSize)
		}
	}

	if s.isMsgActive && !s.mapSpeechBubble {
		drawMessageControlPanel(screen, s.game, s.autoMode)
	}

	if s.msgSkipConfirm {
		drawConfirmDialog(screen, s.game,
			"テキストをスキップしますか？\n※未読の会話もスキップされます。",
			s.msgSkipConfirmIdx, confirmImageOffsetX)
	}

	s.drawMapNameBanner(screen)

	if label := s.promptLabel(); label != "" {
		s.drawPrompt(screen, label)
	}

	if s.cseFadeAlpha > 0 {
		fillRect(screen, 0, 0,
			float64(gameWidth), float64(gameHeight),
			scaleAlpha(color.RGBA{0, 0, 0, 255}, s.cseFadeAlpha))
	}

	s.drawTitleCall(screen)

	if s.isChoiceActive {
		camX, camY := s.cameraPosition()
		s.drawChoiceUI(screen, camX+s.screenShakeX, camY+s.screenShakeY)
	}

	if s.isItemGetActive {
		s.drawItemGetPopup(screen)
	}

	if s.isLogActive {
		drawMessageLog(screen, s.game, s.msgLog, s.logScrollFromBottom(), s.logCursorIndex)
		drawBackButton(screen, s.game)
	}

	showTouchPad := !s.isMsgActive && !s.isChoiceActive && !s.isCutscene && !s.isItemGetActive && !s.isLogActive && !s.wallFadeActive && !s.skillUpgradeTutorialActive
	if s.game.MobileMode {
		showActionButton := !s.isMsgActive && !s.isItemGetActive && !s.wallFadeActive && !s.skillUpgradeTutorialActive
		s.drawTouchControls(screen, showTouchPad, showActionButton)
	}
	if showTouchPad {
		drawHamburgerMenuButton(screen, s.game)
	}

	if s.skillUpgradeTutorialActive && !s.isMsgActive {
		s.drawSkillUpgradeTutorial(screen)
	}
}

// drawBackdrop は会話の背景画像(指定が無ければマップ)を描く。戦闘に入る演出の
// 間は会話を閉じているが、会話の背景のまま演出を見せる。
func (s *FieldScene) drawBackdrop(screen *ebiten.Image) {
	if s.msgBackground == "" || !(s.isMsgActive || s.encounterEffectActive) {
		s.drawWorld(screen)
		return
	}
	if bg := s.game.GetBackgroundImage(s.msgBackground); bg != nil {
		screen.DrawImage(bg, nil)
	} else {
		screen.Fill(color.RGBA{0, 0, 0, 255})
	}
}

func (s *FieldScene) drawWorld(screen *ebiten.Image) {
	screen.Fill(color.RGBA{30, 30, 30, 255})
	camX, camY := s.cameraPosition()
	camX += s.screenShakeX
	camY += s.screenShakeY

	// events/playerレイヤーの位置はTiled側のレイヤー順で決まる。マップ制作者が
	// レイヤーパネルで並べ替えるだけで、装飾タイルと設置物・プレイヤーの
	// 前後関係を変更できるようにするため、タイル描画ループの中で
	// これらのレイヤーに到達したタイミングで対応する内容を描画する。
	eventsLayerIdx, playerLayerIdx := -1, -1
	for i, layer := range s.tileMap.Layers {
		if layer.Type != "objectgroup" {
			continue
		}
		if eventsLayerIdx == -1 && isEventsLayer(layer) {
			eventsLayerIdx = i
		}
		if isPlayerLayer(layer) {
			playerLayerIdx = i
		}
	}

	// 主人公の高さが無いマップは、主人公を最後(一番上)に描く。
	playerAt := playerLayerIdx
	if playerAt < 0 {
		playerAt = len(s.tileMap.Layers)
	}
	isDepth := func(j int) bool {
		l := s.tileMap.Layers[j]
		return isDepthLayer(l) && l.drawn()
	}
	// 前後が入れ替わるレイヤー(field_depth_layer.go)は、主人公が手前にいる
	// かたまりを主人公より先に、奥にいるかたまりを主人公より後に描く。
	drawPlayer := func() {
		for j := playerAt + 1; j < len(s.tileMap.Layers); j++ {
			if isDepth(j) {
				s.drawDepthLayer(screen, j, false, camX, camY)
			}
		}
		s.drawEnemiesAndPlayer(screen, camX, camY)
		for j := 0; j < playerAt && j < len(s.tileMap.Layers); j++ {
			if isDepth(j) {
				s.drawDepthLayer(screen, j, true, camX, camY)
			}
		}
	}

	eventsDrawn, playerDrawn := false, false
	for i, layer := range s.tileMap.Layers {
		if layer.Type == "tilelayer" && layer.drawn() {
			if isDepth(i) {
				// 主人公より下の重なり順なら手前の分、上なら奥の分だけをここで描く。
				s.drawDepthLayer(screen, i, i > playerAt, camX, camY)
			} else {
				s.drawTileLayer(screen, layer, camX, camY)
			}
		}
		if i == eventsLayerIdx {
			s.drawMapEvents(screen, camX, camY)
			eventsDrawn = true
		}
		if i == playerLayerIdx {
			drawPlayer()
			playerDrawn = true
		}
	}
	if !eventsDrawn {
		s.drawMapEvents(screen, camX, camY)
	}
	if !playerDrawn {
		drawPlayer()
	}

	s.drawDarkness(screen, camX, camY)
}

// drawEncounterEffect はエンカウント発生時、startEncounterEffectで
// 捕えたフィールドの静止画をカメラが回転しながらズームインしていくように
// 描画する。プレイヤーは画面中央に固定されているため、画面中心を軸に
// 回転・拡大するだけで「カメラが回り込みながら迫る」演出になる。
func (s *FieldScene) drawEncounterEffect(screen *ebiten.Image) {
	screen.Fill(color.RGBA{0, 0, 0, 255})
	if s.encounterSnapshot == nil {
		return
	}

	t := s.encounterEffectTimer / encounterEffectDuration
	if t > 1 {
		t = 1
	}
	eased := t * t // 徐々に加速しながら迫ってくる感じにするための ease-in

	scale := 1.0 + eased*(encounterEffectZoomEnd-1.0)
	rotation := eased * encounterEffectSpin

	w := s.encounterSnapshot.Bounds().Dx()
	h := s.encounterSnapshot.Bounds().Dy()

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-float64(w)/2, -float64(h)/2)
	op.GeoM.Rotate(rotation)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(gameWidth)/2, float64(gameHeight)/2)
	op.Filter = ebiten.FilterLinear
	screen.DrawImage(s.encounterSnapshot, op)

	if t > 0.6 {
		darken := (t - 0.6) / 0.4
		fillRect(screen, 0, 0, float64(gameWidth), float64(gameHeight), color.NRGBA{0, 0, 0, uint8(220 * darken)})
	}
}

// buildMapTileImages はマップで使われているタイルを、GIDごとにタイルセット
// 画像から切り出しておく。描画のたびにSubImageを作らずに済む。
func buildMapTileImages(tmap TiledMap) ([]*ebiten.Image, error) {
	// 置かれているタイルと、そのアニメーションのコマを全部切り出す。
	needed := map[int]bool{}
	maxGID := 0
	for _, layer := range tmap.Layers {
		for _, id := range layer.Data {
			gid := id &^ gidFlagMask
			if gid == 0 || needed[gid] {
				continue
			}
			needed[gid] = true
			maxGID = max(maxGID, gid)
			for _, f := range tmap.tileAnims[gid] {
				needed[f.GID] = true
				maxGID = max(maxGID, f.GID)
			}
		}
	}
	tiles := make([]*ebiten.Image, maxGID+1)
	sheets := map[string]*ebiten.Image{}
	for gid := range needed {
		ts, ok := findTileset(tmap.tilesets, gid)
		if !ok || ts.imagePath == "" {
			// どのタイルセットにも属さない番号(テストで検出する)は描かない。
			continue
		}
		sheet, ok := sheets[ts.imagePath]
		if !ok {
			img, err := loadTilesetImage(ts.imagePath)
			if err != nil {
				return nil, err
			}
			sheet = img
			sheets[ts.imagePath] = img
		}
		x0, y0, x1, y1 := ts.tileRect(gid - ts.firstGID)
		tiles[gid] = sheet.SubImage(image.Rect(x0, y0, x1, y1)).(*ebiten.Image)
	}
	return tiles, nil
}

func (s *FieldScene) drawTileLayer(screen *ebiten.Image, layer TiledLayer, camX, camY float64) {
	s.drawTileLayerFiltered(screen, layer, camX, camY, nil)
}

// drawTileLayerFiltered は keep がtrueを返すマス(番号 row*幅+col)だけを描く。
// keep が nil なら全部描く。
func (s *FieldScene) drawTileLayerFiltered(screen *ebiten.Image, layer TiledLayer, camX, camY float64, keep func(i int) bool) {
	op := &ebiten.DrawImageOptions{}
	if a := layer.opacity(); a < 1 {
		op.ColorScale.ScaleAlpha(a)
	}
	leverOnly := isLeverOpenLayer(layer)
	maxTileW, maxTileH := s.tileMap.TileWidth, s.tileMap.TileHeight
	for _, ts := range s.tileMap.tilesets {
		maxTileW = max(maxTileW, ts.def.TileWidth, ts.def.TileHeight)
		maxTileH = max(maxTileH, ts.def.TileWidth, ts.def.TileHeight)
	}
	minCol, maxCol := visibleTileRange(camX, float64(gameWidth), s.tileMap.TileWidth, maxTileW, s.tileMap.Width)
	minRow, maxRow := visibleTileRange(camY, float64(gameHeight), s.tileMap.TileHeight, maxTileH, s.tileMap.Height)
	for row := minRow; row < maxRow; row++ {
		for col := minCol; col < maxCol; col++ {
			i := row*s.tileMap.Width + col
			if i >= len(layer.Data) {
				continue
			}
			id := layer.Data[i]
			if id == 0 {
				continue
			}
			if leverOnly && !s.leverTileShown(i) {
				continue
			}
			if keep != nil && !keep(i) {
				continue
			}
			gid := id &^ gidFlagMask
			if frames, ok := s.tileMap.tileAnims[gid]; ok {
				gid = animFrameGID(frames, int64(s.tileAnimMs))
			}
			if gid >= len(s.tileImgs) || s.tileImgs[gid] == nil {
				continue
			}
			tile := s.tileImgs[gid]
			tw, th := float64(tile.Bounds().Dx()), float64(tile.Bounds().Dy())
			tx := float64(col * s.tileMap.TileWidth)
			ty := float64(row * s.tileMap.TileHeight)
			drawX, drawY := tx+camX, ty+camY+float64(s.tileMap.TileHeight)-th
			boundsW, boundsH := tw, th
			if id&gidFlipD != 0 {
				boundsW, boundsH = th, tw
			}
			boundsX := drawX + (tw-boundsW)/2
			boundsY := drawY + (th-boundsH)/2
			if boundsX+boundsW <= 0 || boundsX >= float64(gameWidth) || boundsY+boundsH <= 0 || boundsY >= float64(gameHeight) {
				continue
			}

			op.GeoM.Reset()
			if id&(gidFlipH|gidFlipV|gidFlipD) != 0 {
				// Tiledと同じ順(対角線→左右→上下)で、タイルの中心を軸に反転する。
				op.GeoM.Translate(-tw/2, -th/2)
				if id&gidFlipD != 0 {
					var swap ebiten.GeoM
					swap.SetElement(0, 0, 0)
					swap.SetElement(0, 1, 1)
					swap.SetElement(1, 0, 1)
					swap.SetElement(1, 1, 0)
					op.GeoM.Concat(swap)
				}
				if id&gidFlipH != 0 {
					op.GeoM.Scale(-1, 1)
				}
				if id&gidFlipV != 0 {
					op.GeoM.Scale(1, -1)
				}
				op.GeoM.Translate(tw/2, th/2)
			}
			// マップのマスより大きいタイルは、Tiledと同じくマスの左下にそろえる。
			op.GeoM.Translate(drawX, drawY)
			screen.DrawImage(tile, op)
		}
	}
}

func visibleTileRange(cameraOffset, screenSize float64, cellSize, maxTileSize, cellCount int) (int, int) {
	if cellSize <= 0 || cellCount <= 0 {
		return 0, 0
	}
	cell := float64(cellSize)
	overhang := float64(maxTileSize - cellSize)
	start := int(math.Floor((-cameraOffset - float64(maxTileSize)) / cell))
	end := int(math.Ceil((screenSize-cameraOffset+overhang)/cell)) + 1
	return min(cellCount, max(0, start)), min(cellCount, max(0, end))
}

func (s *FieldScene) drawMapEvents(screen *ebiten.Image, camX, camY float64) {
	s.drawChests(screen, camX, camY)
	s.drawLockedWalls(screen, camX, camY)
	s.drawLevers(screen, camX, camY)
	s.drawBlockSpots(screen, camX, camY)
	s.drawBlocks(screen, camX, camY)
	s.drawBlockDoors(screen, camX, camY)
}

func (s *FieldScene) drawEnemiesAndPlayer(screen *ebiten.Image, camX, camY float64) {
	for _, e := range s.enemies {
		if idx, ok := bossIndexFromEnemyType(e.Type); ok {
			// スプライトシートを左右に二等分し、左半分と右半分を交互に出す。
			sheet := s.game.BossSpriteSheets[idx]
			bossFrame := int((ebiten.Tick() / 20) % 2)
			b := sheet.Bounds()
			bossW := b.Dx() / 2
			bossSx := b.Min.X + bossFrame*bossW
			rect := image.Rect(bossSx, b.Min.Y, bossSx+bossW, b.Max.Y)

			opB := &ebiten.DrawImageOptions{}
			opB.GeoM.Translate(e.x+camX, (e.y-16)+camY)

			screen.DrawImage(sheet.SubImage(rect).(*ebiten.Image), opB)
		}
	}

	state := MoveStateIdle
	if s.animCount > 0 {
		if s.isDashingNow {
			state = MoveStateDash
		} else {
			state = MoveStateWalk
		}
	}
	frame := s.playerCfg.AnimFrame(s.dir, s.animCount)
	sx, sy, fw, fh := s.playerCfg.SourceRect(s.dir, state, frame)
	drawX, drawY := s.playerCfg.DrawTopLeftAt(s.px, s.py)

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(s.playerCfg.Scale, s.playerCfg.Scale)
	op.GeoM.Translate(drawX+camX, drawY+camY)

	rect := image.Rect(sx, sy, sx+fw, sy+fh)
	screen.DrawImage(s.game.SpriteSheet.SubImage(rect).(*ebiten.Image), op)
}

func (s *FieldScene) drawChests(screen *ebiten.Image, camX, camY float64) {

	for obj, p := range eventObjects(s.tileMap.Layers) {
		if !isChestObj(p) {
			continue
		}

		frame := 0
		if s.game.OpenedChests[chestKey(s.currentMap, obj)] {
			frame = 1
		}

		chestImg := s.game.ChestImg
		if isKeyChestObj(p) && s.game.KeyChestImg != nil {
			chestImg = s.game.KeyChestImg
		}

		sx := frame * chestFrameW
		rect := image.Rect(sx, 0, sx+chestFrameW, chestFrameH)

		x, y := s.objImageTopLeft(obj, chestFrameW, chestFrameH)
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x+camX, y+camY)
		screen.DrawImage(chestImg.SubImage(rect).(*ebiten.Image), op)
	}
}

// objImageTopLeft は宝箱の絵(レバーは横位置だけ)を描く左上。置いた四角の真ん中に絵を置く
// (1マスの四角で置けば、マスの真ん中に来る。map_check.go が1マスか確かめる)。
func (s *FieldScene) objImageTopLeft(obj TiledObject, imgW, imgH int) (x, y float64) {
	return obj.X + (obj.Width-float64(imgW))/2, obj.Y + (obj.Height-float64(imgH))/2
}

// lockedWallFrameCount/lockedWallTicksPerFrame は施錠された壁(レバー式を除く)の
// アニメーション設定。常に揺らめいて見えるよう、開錠前は無条件で再生し続ける。
const (
	lockedWallFrameCount    = 4
	lockedWallTicksPerFrame = 8
)

func (s *FieldScene) drawLockedWalls(screen *ebiten.Image, camX, camY float64) {
	for obj, p := range eventObjects(s.tileMap.Layers) {
		if !isLockedWallObj(p) {
			continue
		}
		if s.wallIsOpen(obj) {
			continue
		}

		img := s.game.LockedWallImg
		if img == nil {
			continue
		}

		frameW := float64(img.Bounds().Dx()) / lockedWallFrameCount
		frameH := float64(img.Bounds().Dy())
		frame := (s.wallAnimTick / lockedWallTicksPerFrame) % lockedWallFrameCount
		if frameW <= 0 || frameH <= 0 {
			continue
		}
		sx := frame * int(frameW)
		srcRect := image.Rect(sx, 0, sx+int(frameW), int(frameH))

		op := &ebiten.DrawImageOptions{}
		if obj.Width > 0 && obj.Height > 0 {
			op.GeoM.Scale(obj.Width/frameW, obj.Height/frameH)
		}
		op.GeoM.Translate(obj.X+camX, obj.Y+camY)

		if s.wallFadeActive && chestKey(s.currentMap, obj) == s.wallFadeKey {
			op.ColorScale.ScaleAlpha(float32(s.wallFadeAlpha))
		}

		screen.DrawImage(img.SubImage(srcRect).(*ebiten.Image), op)
	}
}

// leverFrameCount は lever.png に横に並ぶコマの数(下げた・上げた)。
// コマの大きさは画像の大きさから決まるので、画像を差し替えるだけで大きさを変えられる。
const leverFrameCount = 2

func (s *FieldScene) drawLevers(screen *ebiten.Image, camX, camY float64) {
	img := s.game.LeverImg
	if img == nil {
		return
	}
	frameW, frameH := img.Bounds().Dx()/leverFrameCount, img.Bounds().Dy()

	for obj, p := range eventObjects(s.tileMap.Layers) {
		if !isLeverObj(p) {
			continue
		}

		frame := 0
		if s.game.RaisedLevers[p["id"]] {
			frame = 1
		}

		sx := frame * frameW
		rect := image.Rect(sx, 0, sx+frameW, frameH)

		// 横は四角の真ん中、縦は絵の下端を四角の下端にそろえる(マスより高い絵は上にはみ出す)。
		x, _ := s.objImageTopLeft(obj, frameW, frameH)
		y := obj.Y + obj.Height - float64(frameH)
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x+camX, y+camY)
		screen.DrawImage(img.SubImage(rect).(*ebiten.Image), op)
	}
}

func (s *FieldScene) drawBlockSpots(screen *ebiten.Image, camX, camY float64) {
	img := s.game.BlockSpotImg
	imgW := float64(img.Bounds().Dx())
	imgH := float64(img.Bounds().Dy())

	for obj, p := range eventObjects(s.tileMap.Layers) {
		if !isBlockSpotObj(p) {
			continue
		}

		op := &ebiten.DrawImageOptions{}
		if obj.Width > 0 && obj.Height > 0 {
			op.GeoM.Scale(obj.Width/imgW, obj.Height/imgH)
		}
		op.GeoM.Translate(obj.X+camX, obj.Y+camY)
		screen.DrawImage(img, op)
	}
}

func (s *FieldScene) drawBlocks(screen *ebiten.Image, camX, camY float64) {
	img := s.game.BlockImg
	imgW := float64(img.Bounds().Dx())
	imgH := float64(img.Bounds().Dy())

	for _, b := range s.blocks {
		op := &ebiten.DrawImageOptions{}
		if b.Width > 0 && b.Height > 0 {
			op.GeoM.Scale(b.Width/imgW, b.Height/imgH)
		}
		op.GeoM.Translate(b.X+camX, b.Y+camY)
		screen.DrawImage(img, op)
	}
}

func (s *FieldScene) drawBlockDoors(screen *ebiten.Image, camX, camY float64) {
	img := s.game.BlockDoorImg
	if img == nil {
		return
	}
	imgW := float64(img.Bounds().Dx())
	imgH := float64(img.Bounds().Dy())
	if imgW <= 0 || imgH <= 0 {
		return
	}

	for obj, p := range eventObjects(s.tileMap.Layers) {
		if !isBlockDoorObj(p) {
			continue
		}
		if s.blockDoorIsOpen(obj) {
			continue
		}

		op := &ebiten.DrawImageOptions{}
		if obj.Width > 0 && obj.Height > 0 {
			op.GeoM.Scale(obj.Width/imgW, obj.Height/imgH)
		}
		op.GeoM.Translate(obj.X+camX, obj.Y+camY)
		screen.DrawImage(img, op)
	}
}

func (s *FieldScene) drawDarkness(screen *ebiten.Image, camX, camY float64) {
	if !s.isDarknessActive {
		return
	}
	mask := s.game.LightMaskImg
	if mask == nil {
		return
	}

	if s.darknessOverlay == nil {
		s.darknessOverlay = ebiten.NewImage(gameWidth, gameHeight)
	}
	overlay := s.darknessOverlay
	overlay.Fill(color.RGBA{0, 0, 0, 255})

	drawX, drawY := s.playerCfg.DrawTopLeftAt(s.px, s.py)
	spriteW := float64(s.playerCfg.FrameWidth) * s.playerCfg.Scale
	spriteH := float64(s.playerCfg.FrameHeight) * s.playerCfg.Scale
	centerX := drawX + spriteW/2 + camX
	centerY := drawY + spriteH/2 + camY

	maskW := float64(mask.Bounds().Dx())
	scale := (s.darknessRadius * 2) / maskW

	holeOp := &ebiten.DrawImageOptions{}
	holeOp.GeoM.Scale(scale, scale)
	holeOp.GeoM.Translate(centerX-s.darknessRadius, centerY-s.darknessRadius)
	holeOp.Blend = ebiten.BlendDestinationOut
	overlay.DrawImage(mask, holeOp)

	screen.DrawImage(overlay, &ebiten.DrawImageOptions{})
}

// mapNameBannerAlpha はマップ名バナーの不透明度を返す。表示開始からしばらくは
// 不透明のまま静止させ、その後mapNameBannerFadeDuration秒かけて0まで
// フェードアウトさせる。
func (s *FieldScene) mapNameBannerAlpha() float64 {
	if !s.mapNameBannerActive {
		return 0
	}
	if s.mapNameBannerElapsed < mapNameBannerShowDuration {
		return 1
	}
	fadeT := (s.mapNameBannerElapsed - mapNameBannerShowDuration) / mapNameBannerFadeDuration
	if fadeT >= 1 {
		return 0
	}
	return 1 - fadeT
}

const (
	mapNameBannerMarginY  = 16.0
	mapNameBannerPadX     = 24.0
	mapNameBannerFontSize = 32.0
)

// drawMapNameBanner はバナー画像を反転せずそのまま、左端を画面左端に
// そろえて描画する。濃い端が画面左端に接し、そこから右へ伸びて丸く
// フェードしていく見た目になる。地名は左寄せで重ねる。
func (s *FieldScene) drawMapNameBanner(screen *ebiten.Image) {
	alpha := s.mapNameBannerAlpha()
	banner := s.game.MapNameBannerImg
	if alpha <= 0 || banner == nil {
		return
	}

	boxY := mapNameBannerMarginY

	imgOp := &ebiten.DrawImageOptions{}
	imgOp.GeoM.Translate(0, boxY)
	imgOp.ColorScale.ScaleAlpha(float32(alpha))
	screen.DrawImage(banner, imgOp)

	bannerH := float64(banner.Bounds().Dy())
	face := s.game.FontFace(mapNameBannerFontSize)
	_, textH := text.Measure(s.mapNameBannerText, face, 0)

	op := &text.DrawOptions{}
	op.GeoM.Translate(mapNameBannerPadX, boxY+(bannerH-textH)/2)
	op.ColorScale.ScaleWithColor(uiColorText)
	op.ColorScale.ScaleAlpha(float32(alpha))
	text.Draw(screen, s.mapNameBannerText, face, op)
}

// promptLabel は画面下に出す「調べる」などの文字。出さないときは空。
// 決定を押したときに起きることと同じ順で選ぶ。
func (s *FieldScene) promptLabel() string {
	if s.isMsgActive || s.isChoiceActive || s.isCutscene || s.isItemGetActive ||
		s.wallFadeActive || s.skillUpgradeTutorialActive {
		return ""
	}
	switch {
	case s.isPushingBlock:
		return "▼ はなす"
	case s.nearDoorEvent:
		return "▼ 進む"
	case s.nearExamineEvent, s.nearLockedRooftopDoor:
		return "▼ 調べる"
	}
	return ""
}

// promptRect は「調べる」などの背景画像を描く四角。タップの判定にも使う。
func (s *FieldScene) promptRect() tapRect {
	if s.game.ExamineIconImg == nil {
		return tapRect{}
	}
	b := s.game.ExamineIconImg.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	return tapRect{x: gameWidth/2 - w/2, y: gameHeight - 32 - h/2, w: w, h: h}
}

func (s *FieldScene) drawPrompt(screen *ebiten.Image, label string) {
	r := s.promptRect()
	if r.w == 0 {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(r.x, r.y)
	screen.DrawImage(s.game.ExamineIconImg, op)

	face := s.game.FontFace(20)
	textW, textH := text.Measure(label, face, 0)
	drawText(screen, label, face, r.x+(r.w-textW)/2, r.y+(r.h-textH)/2, uiColorText)
}

const (
	enemyBaseX = 170.0
	partyBaseY = 115.0

	// 味方は左上から右下へ斜めに並ぶ。partyBaseX/Yがいちばん上の人の枠の左上で、
	// 1人ごとにpartyStepX・partyStepYずつずらす。いちばん下の人の足元(400)は、
	// 右下のコマンドの箱の上端(battleCommandGrid、400)と同じ高さ(かからない)。
	// それより下には下げられないので、全体を下げるときは縦の間隔を詰める。
	partyBaseX = 640.0
	partyStepX = 32.0
	partyStepY = 63.0

	enemyZigzagSpacingX = 45.0

	enemyCenterRefX = enemyBaseX
	// 敵の縦の並びは味方と同じ間隔(partyStepY)。4体なら足元が味方4人の足元と
	// それぞれ同じ高さになり、3体以下はその4段の真ん中に寄せる。
	enemyCenterRefY = partyBaseY + float64(maxEnemies-1)/2.0*partyStepY + spriteFrameH
)

func (s *BattleScene) enemyDrawRect(slot int) (x, y, w, h float64) {
	n := len(s.enemies)
	if slot < 0 || slot >= n || s.enemies[slot].Image == nil {
		return enemyCenterRefX, enemyCenterRefY, 0, 0
	}
	img := s.enemies[slot].Image
	w = float64(img.Bounds().Dx())
	h = float64(img.Bounds().Dy())

	var groundY float64
	if n == 1 && strings.HasPrefix(s.enemyType, "boss_") {
		// ボス単体の時は縦位置を一番下の味方の足元に合わせる。
		groundY = partyBaseY + float64(partySize-1)*partyStepY + spriteFrameH
	} else {
		// Vertical position still follows the party's diagonal spacing reference.
		offsetY := float64(slot) - float64(n-1)/2.0
		groundY = enemyCenterRefY + offsetY*partyStepY
	}
	y = groundY - h

	// Horizontal position alternates left/right to form a zigzag row.
	xOffset := enemyZigzagSpacingX
	if slot%2 == 1 {
		xOffset = -xOffset
	}
	x = enemyCenterRefX + xOffset

	return x, y, w, h
}

func (s *BattleScene) enemyCenter(slot int) (float64, float64) {
	x, y, w, h := s.enemyDrawRect(slot)
	return x + w/2, y + h/2
}

func (s *FieldScene) drawItemGetPopup(screen *ebiten.Image) {
	const (
		boxW, boxH  = 420.0, 130.0
		borderWidth = 3.0
	)
	labelFontSize := 20.0
	subLabelFontSize := 15.0
	if !s.itemGetPlainMessage {
		labelFontSize = 26.0
		subLabelFontSize = 18.0
	}

	bx := float64(gameWidth)/2 - boxW/2
	by := float64(gameHeight)/2 - boxH/2

	label := s.itemGetName
	if !s.itemGetPlainMessage {
		label += "を手に入れた！"
	}
	labelFace := s.game.FontFace(labelFontSize)
	textW, textH := text.Measure(label, labelFace, 0)

	var subW, subH float64
	if s.itemGetSubLabel != "" {
		subW, subH = text.Measure(s.itemGetSubLabel, s.game.FontFace(subLabelFontSize), 0)
	}

	fillRect(screen, bx, by, boxW, boxH, uiColorText)
	fillRect(screen, bx+borderWidth, by+borderWidth, boxW-borderWidth*2, boxH-borderWidth*2, uiColorPanelBg)

	blockH := textH
	if s.itemGetSubLabel != "" {
		blockH += subH + 6
	}
	topY := by + boxH/2 - blockH/2

	drawText(screen, label, labelFace, bx+boxW/2-textW/2, topY, uiColorText)

	if s.itemGetSubLabel != "" {
		drawText(screen, s.itemGetSubLabel, s.game.FontFace(subLabelFontSize), bx+boxW/2-subW/2, topY+textH+6, uiColorText)
	}
}

const (
	choiceBoxW, choiceBoxH = 160.0, 90.0
	choiceRowStartY        = 40.0 // 選択肢の1行目の、箱の上端からの位置
	choiceRowGapY          = 24.0
)

// choiceBoxPos は選択肢の箱の左上(画面の位置)。
func (s *FieldScene) choiceBoxPos(camX, camY float64) (bx, by float64) {
	bx = s.choiceAnchorX + camX - choiceBoxW/2
	by = s.choiceAnchorY + camY - choiceBoxH - 10
	bx = max(4, min(bx, gameWidth-4-choiceBoxW))
	by = max(by, 4)
	return bx, by
}

// choiceRowRects は、選択肢1つずつを指で押せる範囲。
func (s *FieldScene) choiceRowRects() []tapRect {
	bx, by := s.choiceBoxPos(s.cameraPosition())
	rects := make([]tapRect, len(s.choiceOptions))
	for i := range rects {
		rects[i] = tapRect{x: bx, y: by + choiceRowStartY + float64(i)*choiceRowGapY - choiceRowGapY/4, w: choiceBoxW, h: choiceRowGapY}
	}
	return rects
}

func (s *FieldScene) drawChoiceUI(screen *ebiten.Image, camX, camY float64) {
	bx, by := s.choiceBoxPos(camX, camY)
	boxW, boxH := choiceBoxW, choiceBoxH

	fillRect(screen, bx, by, boxW, boxH, uiColorPanelBg)

	face := s.game.FontFace(14)

	drawText(screen, s.choiceQuestion, face, bx+10, by+10, uiColorText)

	choiceArrowGap := text.Advance("▶ ", face)
	for i, opt := range s.choiceOptions {
		baseX, baseY := bx+10, by+choiceRowStartY+float64(i)*choiceRowGapY
		if i == s.choiceIndex {
			drawSelectCursor(screen, face, baseX, baseY, uiColorText)
		}
		drawText(screen, opt, face, baseX+choiceArrowGap, baseY, uiColorText)
	}
}
