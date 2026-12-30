package main

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (s *FieldScene) Draw(screen *ebiten.Image) {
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
		line := s.msgTexts[s.msgIndex]
		if s.mapSpeechBubble {
			s.drawMapSpeechBubble(screen, line)
		} else {
			s.msg.DrawChara(screen, s.game)
			if line.Speaker != systemSpeaker {
				s.msg.Draw(screen, line, s.game)
			}
			drawMessageControlPanel(screen, s.game, s.autoMode)
		}
	}

	if s.msgSkipConfirm {
		drawConfirmDialog(screen, s.game,
			"テキストをスキップしますか？\n※未読の会話もスキップされます。",
			s.msgSkipConfirmIdx)
	}

	s.drawMapNameBanner(screen)

	if label := s.promptLabel(); label != "" {
		s.drawPrompt(screen, label)
	}

	if s.cseFadeAlpha > 0 {
		fillRect(screen, 0, 0, gameWidth, gameHeight, scaleAlpha(uiColorBlack, s.cseFadeAlpha))
	}

	if s.isMsgActive {
		s.drawTitleCall(screen)
	}

	if s.isItemGetActive {
		s.drawItemGetPopup(screen)
	}

	if s.isLogActive {
		drawMessageLog(screen, s.game, s.msgLog, s.logScrollFromBottom(), s.logCursorIndex)
		drawBackButton(screen, s.game)
	}

	// 会話・入手の表示・ログなどが無く、歩いているか、イベントの演出の途中。
	if !s.isMsgActive && !s.isItemGetActive && !s.isLogActive && !s.wallFadeActive && !s.skillUpgradeTutorialActive {
		if s.game.MobileMode {
			s.drawTouchControls(screen, !s.inCutscene())
		}
		if !s.inCutscene() {
			drawHamburgerMenuButton(screen, s.game)
		}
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
		drawPixelBackground(screen, bg)
	} else {
		screen.Fill(uiColorBlack)
	}
}

// worldOffset は、マップを画面のどこに描くか(カメラの位置と画面のゆれ)。
func (s *FieldScene) worldOffset() (camX, camY float64) {
	camX, camY = s.cameraPosition()
	return camX + s.screenShakeX, camY + s.screenShakeY
}

func (s *FieldScene) drawWorld(screen *ebiten.Image) {
	screen.Fill(uiColorBackdrop)
	camX, camY := s.worldOffset()

	// しかけ・主人公の前後の位置はTiled側のレイヤー順で決まる。マップ制作者が
	// レイヤーパネルで並べ替えるだけで、装飾タイルとの前後関係を変更できるように
	// するため、レイヤーを順に描く途中で、その位置に来たら描く。
	// 主人公の高さが無いマップは、主人公を最後(一番上)に描く。
	layers := s.tileMap.Layers
	eventsAt := slices.IndexFunc(layers, isEventsLayer)
	playerAt := len(layers)
	for i, layer := range layers {
		if isPlayerLayer(layer) {
			playerAt = i
		}
	}

	// 前後が入れ替わるレイヤー(field_depth_layer.go)は、主人公が手前にいる
	// かたまりを主人公より先に、奥にいるかたまりを主人公より後に描く。
	drawPlayer := func() {
		for _, layer := range layers[min(playerAt+1, len(layers)):] {
			if isDepthLayer(layer) && layer.drawn() {
				s.drawDepthLayer(screen, layer, false, camX, camY)
			}
		}
		s.drawBosses(screen, false, camX, camY)
		s.drawPlayer(screen, camX, camY)
		s.drawBosses(screen, true, camX, camY)
		for _, layer := range layers[:playerAt] {
			if isDepthLayer(layer) && layer.drawn() {
				s.drawDepthLayer(screen, layer, true, camX, camY)
			}
		}
	}

	for i, layer := range layers {
		if isDepthLayer(layer) && layer.drawn() {
			// 主人公より下の重なり順なら手前の分、上なら奥の分だけをここで描く。
			s.drawDepthLayer(screen, layer, i > playerAt, camX, camY)
		} else if layer.Type == "tilelayer" && layer.drawn() {
			s.drawTileLayer(screen, layer, camX, camY, nil)
		}
		if i == eventsAt {
			s.drawMapEvents(screen, camX, camY)
		}
		if i == playerAt {
			drawPlayer()
		}
	}
	if playerAt == len(layers) {
		drawPlayer()
	}

	s.drawDarkness(screen, camX, camY)
}

// drawEncounterEffect はエンカウント発生時、startEncounterEffectで
// 捕えたフィールドの静止画をカメラが回転しながらズームインしていくように
// 描画する。プレイヤーは画面中央に固定されているため、画面中心を軸に
// 回転・拡大するだけで「カメラが回り込みながら迫る」演出になる。
func (s *FieldScene) drawEncounterEffect(screen *ebiten.Image) {
	screen.Fill(uiColorBlack)

	t := min(s.encounterEffectTimer/encounterEffectDuration, 1)
	eased := t * t // 徐々に加速しながら迫ってくる感じにするための ease-in
	scale := lerp(1, encounterEffectZoomEnd, eased)

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-gameWidth/2, -gameHeight/2)
	op.GeoM.Rotate(eased * encounterEffectSpin)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(gameWidth/2, gameHeight/2)
	op.Filter = ebiten.FilterLinear
	screen.DrawImage(s.encounterSnapshot, op)

	if t > 0.6 {
		darken := (t - 0.6) / 0.4
		fillRect(screen, 0, 0, gameWidth, gameHeight, color.NRGBA{0, 0, 0, uint8(220 * darken)})
	}
}

// mapTile はマップのタイル1つの絵。sheet はタイルセットの画像、rect はその中の場所。
type mapTile struct {
	sheet *ebiten.Image
	rect  image.Rectangle
	anim  []animFrame // アニメーションの付いたタイルなら、そのコマ
}

// buildMapTiles はマップで使われているタイルの絵を、GIDで引ける形で返す。
// 使われていないGIDと、どのタイルセットにも属さない番号(テストで検出する)は、
// sheetがnilで、描かない。
func buildMapTiles(tmap TiledMap) ([]mapTile, error) {
	// 置かれているタイルと、そのアニメーションのコマを全部調べる。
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
	tiles := make([]mapTile, maxGID+1)
	for gid := range needed {
		ts, ok := findTileset(tmap.tilesets, gid)
		if !ok || ts.imagePath == "" {
			continue
		}
		sheet, err := loadTilesetImage(ts.imagePath)
		if err != nil {
			return nil, err
		}
		rect := image.Rect(ts.tileRect(gid - ts.firstGID)).Intersect(sheet.Bounds())
		tiles[gid] = mapTile{sheet: sheet, rect: rect, anim: tmap.tileAnims[gid]}
	}
	return tiles, nil
}

// drawTileLayer は keep がtrueを返すマス(番号 row*幅+col)だけを描く。
// keep が nil なら全部描く。
func (s *FieldScene) drawTileLayer(screen *ebiten.Image, layer TiledLayer, camX, camY float64, keep func(i int) bool) {
	leverOnly := isLeverOpenLayer(layer)
	maxTileW, maxTileH := s.tileMap.TileWidth, s.tileMap.TileHeight
	for _, ts := range s.tileMap.tilesets {
		size := max(ts.def.TileWidth, ts.def.TileHeight) * pixelArtScale
		maxTileW, maxTileH = max(maxTileW, size), max(maxTileH, size)
	}
	minCol, maxCol := visibleTileRange(camX, gameWidth, s.tileMap.TileWidth, maxTileW, s.tileMap.Width)
	minRow, maxRow := visibleTileRange(camY, gameHeight, s.tileMap.TileHeight, maxTileH, s.tileMap.Height)
	alpha := layer.opacity()
	for row := minRow; row < maxRow; row++ {
		for col := minCol; col < maxCol; col++ {
			i := row*s.tileMap.Width + col
			if i >= len(layer.Data) || layer.Data[i] == 0 ||
				(leverOnly && !s.leverTileShown(i)) || (keep != nil && !keep(i)) {
				continue
			}
			id := layer.Data[i]
			tile := s.tiles[id&^gidFlagMask]
			if tile.anim != nil {
				tile = s.tiles[animFrameGID(tile.anim, int64(s.tileAnimMs))]
			}
			if tile.sheet == nil {
				continue
			}
			// タイル画像は等倍(1マス16×16)なので、pixelArtScale倍してマスの大きさにする。
			w, h := float64(tile.rect.Dx()*pixelArtScale), float64(tile.rect.Dy()*pixelArtScale)
			// マップのマスより大きいタイルは、Tiledと同じくマスの左下にそろえる。
			x := camX + float64(col*s.tileMap.TileWidth)
			y := camY + float64((row+1)*s.tileMap.TileHeight) - h
			if id&gidFlipD != 0 { // 縦横が入れ替わる(真ん中の位置は同じ)
				x, y, w, h = x+(w-h)/2, y+(h-w)/2, h, w
			}
			if x+w <= 0 || x >= gameWidth || y+h <= 0 || y >= gameHeight {
				continue
			}
			s.tileBatch.add(screen, tile.sheet, tileCorners(tile.rect, id), x, y, w, h, alpha)
		}
	}
	s.tileBatch.flush(screen)
}

// tileCorners は、画面の左上・右上・左下・右下に来る、タイルの絵の角。
// Tiledと同じ順(対角線→左右→上下)で反転する。
func tileCorners(r image.Rectangle, id int) [4]image.Point {
	c := [4]image.Point{r.Min, {X: r.Max.X, Y: r.Min.Y}, {X: r.Min.X, Y: r.Max.Y}, r.Max}
	if id&gidFlipD != 0 {
		c[1], c[2] = c[2], c[1]
	}
	if id&gidFlipH != 0 {
		c[0], c[1], c[2], c[3] = c[1], c[0], c[3], c[2]
	}
	if id&gidFlipV != 0 {
		c[0], c[1], c[2], c[3] = c[2], c[3], c[0], c[1]
	}
	return c
}

// tileBatch は、同じ画像のタイルが続く間ためておき、まとめて描く。1画面に何百枚も
// あり、1枚ずつ描くとスマホで重い。
type tileBatch struct {
	sheet    *ebiten.Image
	vertices []ebiten.Vertex
	indices  []uint32
}

// add は、画像sheetの四隅cornersの絵を、(x, y)からw×hの大きさで描く分をためる。
func (b *tileBatch) add(screen, sheet *ebiten.Image, corners [4]image.Point, x, y, w, h float64, alpha float32) {
	if sheet != b.sheet {
		b.flush(screen)
		b.sheet = sheet
	}
	n := uint32(len(b.vertices))
	b.indices = append(b.indices, n, n+1, n+2, n+1, n+2, n+3)
	for i, c := range corners {
		b.vertices = append(b.vertices, ebiten.Vertex{
			DstX: float32(x + w*float64(i%2)), DstY: float32(y + h*float64(i/2)),
			SrcX: float32(c.X), SrcY: float32(c.Y),
			ColorR: 1, ColorG: 1, ColorB: 1, ColorA: alpha,
		})
	}
}

func (b *tileBatch) flush(screen *ebiten.Image) {
	if len(b.indices) > 0 {
		screen.DrawTriangles32(b.vertices, b.indices, b.sheet, nil)
	}
	b.vertices, b.indices = b.vertices[:0], b.indices[:0]
}

// visibleTileRange は縦か横の、画面に見えるマスの範囲(endは含まない)。
func visibleTileRange(cameraOffset, screenSize float64, cellSize, maxTileSize, cellCount int) (start, end int) {
	cell := float64(cellSize)
	overhang := float64(maxTileSize - cellSize)
	start = int(math.Floor((-cameraOffset - float64(maxTileSize)) / cell))
	end = int(math.Ceil((screenSize-cameraOffset+overhang)/cell)) + 1
	return min(cellCount, max(0, start)), min(cellCount, max(0, end))
}

// drawFieldObject は等倍の絵1枚を、(x, y)を左上にしてpixelArtScale倍で描く。
func drawFieldObject(screen, img *ebiten.Image, x, y float64) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(pixelArtScale, pixelArtScale)
	op.GeoM.Translate(x, y)
	screen.DrawImage(img, op)
}

// spriteFrame は、同じ大きさの絵が横にframes個並ぶ画像の、frame番目の絵。
func spriteFrame(sheet *ebiten.Image, frames, frame int) *ebiten.Image {
	b := sheet.Bounds()
	w := b.Dx() / frames
	x := b.Min.X + frame*w
	return sheet.SubImage(image.Rect(x, b.Min.Y, x+w, b.Max.Y)).(*ebiten.Image)
}

// standingTopLeft は、等倍でimgW×imgHの絵をpixelArtScale倍で描く左上。横は置いた四角の
// 真ん中、縦は足元(絵の下端)を四角の下端にそろえる(高い絵は上にはみ出す)。
func standingTopLeft(obj TiledObject, imgW, imgH int) (x, y float64) {
	return obj.X + (obj.Width-float64(imgW*pixelArtScale))/2, obj.Y + obj.Height - float64(imgH*pixelArtScale)
}

// drawStanding は、絵imgをobjの四角に立たせて描く。
func drawStanding(screen, img *ebiten.Image, obj TiledObject, camX, camY float64) {
	x, y := standingTopLeft(obj, img.Bounds().Dx(), img.Bounds().Dy())
	drawFieldObject(screen, img, x+camX, y+camY)
}

// drawBosses は、まだ倒していないボスのうち、足もとが主人公より手前(front)か奥のものを
// 描く。画像は左右に2コマ並んでいて、交互に出す。
func (s *FieldScene) drawBosses(screen *ebiten.Image, front bool, camX, camY float64) {
	for obj, p := range eventObjects(s.tileMap.Layers) {
		bossID, ok := s.game.standingBoss(p)
		if !ok || front != (obj.Y+obj.Height > s.playerFeetY()) {
			continue
		}
		img := spriteFrame(s.game.BossSpriteSheets[bossID-1], 2, int(ebiten.Tick()/20%2))
		drawStanding(screen, img, obj, camX, camY)
	}
}

func (s *FieldScene) drawPlayer(screen *ebiten.Image, camX, camY float64) {
	img := s.game.SpriteSheet.SubImage(s.playerCfg.SourceRect(s.dir, s.animCount, s.isDashingNow)).(*ebiten.Image)
	x, y := s.playerCfg.DrawTopLeftAt(s.px, s.py)
	drawFieldObject(screen, img, x+camX, y+camY)
}

// lockedWallFrameCount/lockedWallTicksPerFrame は施錠された壁(レバー式を除く)の
// アニメーション設定。常に揺らめいて見えるよう、開錠前は無条件で再生し続ける。
const (
	lockedWallFrameCount    = 4
	lockedWallTicksPerFrame = 8
)

// drawMapEvents はしかけ(宝箱・鍵の壁・レバー・ブロックなど)を描く。種類ごとに、
// 下のものから順に描く。
func (s *FieldScene) drawMapEvents(screen *ebiten.Image, camX, camY float64) {
	g := s.game
	layers := s.tileMap.Layers
	for obj, p := range eventObjects(layers) {
		if !isChestObj(p) {
			continue
		}
		img, frame := g.ChestImg, 0
		if isKeyChestObj(p) {
			img = g.KeyChestImg
		}
		if g.OpenedChests[chestKey(s.currentMap, obj)] {
			frame = 1
		}
		x, y, _, _ := chestBodyRect(obj)
		drawFieldObject(screen, spriteFrame(img, 2, frame), x+camX, y+camY)
	}

	// 鍵の壁の絵だけは、通れない範囲と絵がずれないよう、置いた四角の大きさに合わせて描く。
	// 画像は等倍なので、4×4マスの四角で置くと、ちょうどpixelArtScale倍になる。
	for obj, p := range eventObjects(layers) {
		if !isLockedWallObj(p) || s.wallIsOpen(obj) {
			continue
		}
		img := spriteFrame(g.LockedWallImg, lockedWallFrameCount, s.wallAnimTick/lockedWallTicksPerFrame%lockedWallFrameCount)
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(obj.Width/float64(img.Bounds().Dx()), obj.Height/float64(img.Bounds().Dy()))
		op.GeoM.Translate(obj.X+camX, obj.Y+camY)
		if s.wallFadeActive && chestKey(s.currentMap, obj) == s.wallFadeKey {
			op.ColorScale.ScaleAlpha(float32(s.wallFadeAlpha))
		}
		screen.DrawImage(img, op)
	}

	// lever.png は下げた絵と上げた絵の2コマ。大きさは画像の大きさから決まるので、
	// 画像を差し替えるだけで変えられる。
	for obj, p := range eventObjects(layers) {
		if isLeverObj(p) {
			frame := 0
			if g.RaisedLevers[p["id"]] {
				frame = 1
			}
			drawStanding(screen, spriteFrame(g.LeverImg, 2, frame), obj, camX, camY)
		}
	}

	for obj, p := range eventObjects(layers) {
		if isBlockSpotObj(p) {
			drawFieldObject(screen, g.BlockSpotImg, obj.X+camX, obj.Y+camY)
		}
	}
	for _, b := range s.blocks {
		drawFieldObject(screen, g.BlockImg, b.X+camX, b.Y+camY)
	}
	for obj, p := range eventObjects(layers) {
		if isBlockDoorObj(p) && !s.blockDoorIsOpen(obj) {
			drawFieldObject(screen, g.BlockDoorImg, obj.X+camX, obj.Y+camY)
		}
	}
}

// darknessRadius は、暗い場所で主人公のまわりの見える範囲。直径224は画面の7マス分。
const darknessRadius = 112.0

func (s *FieldScene) drawDarkness(screen *ebiten.Image, camX, camY float64) {
	if !s.isDarknessActive {
		return
	}
	if s.darknessOverlay == nil {
		s.darknessOverlay = ebiten.NewImage(gameWidth, gameHeight)
	}
	s.darknessOverlay.Fill(uiColorBlack)

	drawX, drawY := s.playerCfg.DrawTopLeftAt(s.px, s.py)
	spriteW, spriteH := s.playerCfg.DrawSize()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(drawX+spriteW/2+camX-darknessRadius, drawY+spriteH/2+camY-darknessRadius)
	op.Blend = ebiten.BlendDestinationOut
	s.darknessOverlay.DrawImage(s.game.LightMaskImg, op)

	screen.DrawImage(s.darknessOverlay, nil)
}

const (
	mapNameBannerMarginY  = 16.0
	mapNameBannerPadX     = 24.0
	mapNameBannerFontSize = 32.0
)

// drawMapNameBanner はバナー画像を反転せずそのまま、左端を画面左端に
// そろえて描画する。濃い端が画面左端に接し、そこから右へ伸びて丸く
// フェードしていく見た目になる。地名は左寄せで重ねる。しばらくそのまま見せてから、
// mapNameBannerFadeDuration秒かけて薄く消す。
func (s *FieldScene) drawMapNameBanner(screen *ebiten.Image) {
	if !s.mapNameBannerActive {
		return
	}
	fade := max((s.mapNameBannerElapsed-mapNameBannerShowDuration)/mapNameBannerFadeDuration, 0)
	alpha := float32(1 - fade)
	banner := s.game.MapNameBannerImg

	imgOp := &ebiten.DrawImageOptions{}
	imgOp.GeoM.Translate(0, mapNameBannerMarginY)
	imgOp.ColorScale.ScaleAlpha(alpha)
	screen.DrawImage(banner, imgOp)

	face := s.game.FontFace(mapNameBannerFontSize)
	_, textH := text.Measure(s.mapNameBannerText, face, 0)
	op := &text.DrawOptions{}
	op.GeoM.Translate(mapNameBannerPadX, mapNameBannerMarginY+(float64(banner.Bounds().Dy())-textH)/2)
	op.ColorScale.ScaleWithColor(uiColorText)
	op.ColorScale.ScaleAlpha(alpha)
	text.Draw(screen, s.mapNameBannerText, face, op)
}

// promptLabel は画面下に出す「調べる」などの文字。出さないときは空。
// 決定を押したときに起きることと同じ順で選ぶ。
func (s *FieldScene) promptLabel() string {
	if s.isMsgActive || s.inCutscene() || s.isItemGetActive ||
		s.wallFadeActive || s.skillUpgradeTutorialActive {
		return ""
	}
	switch {
	case s.pushingBlock != nil:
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
	b := s.game.ExamineIconImg.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	return tapRect{x: gameWidth/2 - w/2, y: gameHeight - 32 - h/2, w: w, h: h}
}

func (s *FieldScene) drawPrompt(screen *ebiten.Image, label string) {
	r := s.promptRect()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(r.x, r.y)
	screen.DrawImage(s.game.ExamineIconImg, op)

	face := s.game.FontFace(20)
	textW, textH := text.Measure(label, face, 0)
	drawText(screen, label, face, r.x+(r.w-textW)/2, r.y+(r.h-textH)/2, uiColorText)
}

// drawItemGetPopup は画面の真ん中の、入手の表示や案内。
func (s *FieldScene) drawItemGetPopup(screen *ebiten.Image) {
	const (
		boxW, boxH  = 420.0, 130.0
		borderWidth = 3.0
		lineGap     = 6.0
	)
	label, labelFace, subFace := s.itemGetName+"を手に入れた！", s.game.FontFace(26), s.game.FontFace(18)
	if s.itemGetPlainMessage {
		label, labelFace, subFace = s.itemGetName, s.game.FontFace(20), s.game.FontFace(15)
	}
	box := tapRect{x: (gameWidth - boxW) / 2, y: (gameHeight - boxH) / 2, w: boxW, h: boxH}
	fillRect(screen, box.x, box.y, box.w, box.h, uiColorBoxFill)
	strokeRectInside(screen, box, borderWidth, uiColorBoxLine)

	_, labelH := text.Measure(label, labelFace, 0)
	y := (gameHeight - labelH) / 2
	if s.itemGetSubLabel != "" {
		_, subH := text.Measure(s.itemGetSubLabel, subFace, 0)
		y -= (subH + lineGap) / 2
		drawTextAligned(screen, s.itemGetSubLabel, subFace, gameWidth/2, y+labelH+lineGap, uiColorText, text.AlignCenter, text.AlignStart)
	}
	drawTextAligned(screen, label, labelFace, gameWidth/2, y, uiColorText, text.AlignCenter, text.AlignStart)
}
