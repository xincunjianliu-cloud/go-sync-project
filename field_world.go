package main

import (
	"image"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
)

// worldOffset は、マップを画面のどこに描くか(カメラの位置と画面のゆれ)。
func (s *FieldScene) worldOffset() (camX, camY float64) {
	camX, camY = s.cameraPosition()
	return camX + s.screenShakeX, camY + s.screenShakeY
}

// worldStep は、マップを下から順に描くときの1つ分。
type worldStep func(screen *ebiten.Image, camX, camY float64)

// worldSteps は、このマップを描く順番を組み立てる。
//
// しかけ・主人公の前後の位置はTiled側のレイヤー順で決まる(マップを作る人が
// レイヤーパネルで並べ替えるだけで、装飾タイルとの前後を変えられる)。主人公の高さが
// 無いマップは、主人公を最後(一番上)に描く。
//
// 前後が入れ替わるレイヤー(field_depth_layer.go)は、主人公が手前にいるかたまりを
// 主人公より先に、奥にいるかたまりを主人公より後に描く。
func (s *FieldScene) worldSteps() []worldStep {
	layers := s.tileMap.Layers
	eventsAt := slices.IndexFunc(layers, isEventsLayer)
	playerAt := len(layers)
	for i, layer := range layers {
		if isPlayerLayer(layer) {
			playerAt = i
		}
	}

	var steps []worldStep
	var together []TiledLayer // 続けて描く、まだstepsに入れていないタイルレイヤー
	sheets := 0
	add := func(step worldStep) {
		if len(together) > 0 {
			sheet := s.newTileSheet(sheets, together)
			sheets++
			together = nil
			steps = append(steps, func(screen *ebiten.Image, camX, camY float64) { s.drawTileSheet(screen, sheet, camX, camY) })
		}
		if step != nil {
			steps = append(steps, step)
		}
	}
	addDepth := func(layer TiledLayer, behind bool) {
		add(func(screen *ebiten.Image, camX, camY float64) { s.drawDepthLayer(screen, layer, behind, camX, camY) })
	}
	shown := func(layer TiledLayer) bool {
		return layer.Type == "tilelayer" && layer.drawn() && slices.ContainsFunc(layer.Data, func(id int) bool { return id != 0 })
	}
	addPlayer := func() {
		for _, layer := range layers[min(playerAt+1, len(layers)):] {
			if isDepthLayer(layer) && shown(layer) {
				addDepth(layer, false)
			}
		}
		add(s.drawCharacters)
		for _, layer := range layers[:playerAt] {
			if isDepthLayer(layer) && shown(layer) {
				addDepth(layer, true)
			}
		}
	}

	for i, layer := range layers {
		switch {
		case !shown(layer):
		case isDepthLayer(layer):
			// 主人公より下の重なり順なら手前の分、上なら奥の分だけをここで描く。
			addDepth(layer, i > playerAt)
		default:
			together = append(together, layer)
		}
		if i == eventsAt {
			add(s.newMapEventsStep())
		}
		if i == playerAt {
			addPlayer()
		}
	}
	if playerAt == len(layers) {
		addPlayer()
	}
	add(nil)
	return steps
}

func (s *FieldScene) drawWorld(screen *ebiten.Image) {
	if s.world == nil {
		s.world = s.worldSteps()
	}
	screen.Fill(uiColorBackdrop)
	camX, camY := s.worldOffset()
	for _, step := range s.world {
		step(screen, camX, camY)
	}
	s.drawDarkness(screen, camX, camY)
}

// drawFieldObject は等倍の絵1枚を、(x, y)を左上にしてpixelArtScale倍で描く。画面の外なら
// 描かない。
func drawFieldObject(screen, img *ebiten.Image, x, y float64) {
	b := img.Bounds()
	if x >= gameWidth || y >= gameHeight || x+float64(b.Dx()*pixelArtScale) <= 0 || y+float64(b.Dy()*pixelArtScale) <= 0 {
		return
	}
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

// drawCharacters は主人公と、まだ倒していないボスを、足もとが奥のものから描く。ボスの
// 画像は左右に2コマ並んでいて、交互に出す。
func (s *FieldScene) drawCharacters(screen *ebiten.Image, camX, camY float64) {
	drawBosses := func(front bool) {
		for obj, p := range eventObjects(s.tileMap.Layers) {
			bossID, ok := s.game.standingBoss(p)
			if !ok || front != (obj.Y+obj.Height > s.playerFeetY()) {
				continue
			}
			img := spriteFrame(s.game.BossSpriteSheets[bossID-1], 2, int(ebiten.Tick()/20%2))
			drawStanding(screen, img, obj, camX, camY)
		}
	}
	drawBosses(false)
	img := s.game.SpriteSheet.SubImage(s.playerCfg.SourceRect(s.dir, s.animCount, s.isDashingNow)).(*ebiten.Image)
	x, y := s.playerCfg.DrawTopLeftAt(s.px, s.py)
	drawFieldObject(screen, img, x+camX, y+camY)
	drawBosses(true)
}

// lockedWallFrameCount/lockedWallTicksPerFrame は施錠された壁(レバー式を除く)の
// アニメーション設定。常に揺らめいて見えるよう、開錠前は無条件で再生し続ける。
const (
	lockedWallFrameCount    = 4
	lockedWallTicksPerFrame = 8
)

// mapEvent は、絵のあるしかけ1つ。
type mapEvent struct {
	obj      TiledObject
	key      string // chestKey
	id       string // レバーの名前
	keyChest bool
}

// newMapEventsStep は、しかけ(宝箱・鍵の壁・レバー・ブロックなど)を描く処理を作る。種類
// ごとに、下のものから順に描く。どれがどの種類かは変わらないので、先に分けておく。
func (s *FieldScene) newMapEventsStep() worldStep {
	g := s.game
	var chests, walls, levers, spots, doors []mapEvent
	for obj, p := range eventObjects(s.tileMap.Layers) {
		e := mapEvent{obj: obj, key: chestKey(s.currentMap, obj), id: p["id"], keyChest: isKeyChestObj(p)}
		switch {
		case isChestObj(p):
			chests = append(chests, e)
		case isLockedWallObj(p):
			walls = append(walls, e)
		case isLeverObj(p):
			levers = append(levers, e)
		case isBlockSpotObj(p):
			spots = append(spots, e)
		case isBlockDoorObj(p):
			doors = append(doors, e)
		}
	}
	return func(screen *ebiten.Image, camX, camY float64) {
		for _, e := range chests {
			img, frame := g.ChestImg, 0
			if e.keyChest {
				img = g.KeyChestImg
			}
			if g.OpenedChests[e.key] {
				frame = 1
			}
			x, y, _, _ := chestBodyRect(e.obj)
			drawFieldObject(screen, spriteFrame(img, 2, frame), x+camX, y+camY)
		}

		// 鍵の壁の絵だけは、通れない範囲と絵がずれないよう、置いた四角の大きさに合わせて描く。
		// 画像は等倍なので、4×4マスの四角で置くと、ちょうどpixelArtScale倍になる。
		for _, e := range walls {
			if g.UnlockedWalls[e.key] {
				continue
			}
			img := spriteFrame(g.LockedWallImg, lockedWallFrameCount, s.wallAnimTick/lockedWallTicksPerFrame%lockedWallFrameCount)
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Scale(e.obj.Width/float64(img.Bounds().Dx()), e.obj.Height/float64(img.Bounds().Dy()))
			op.GeoM.Translate(e.obj.X+camX, e.obj.Y+camY)
			if s.wallFadeActive && e.key == s.wallFadeKey {
				op.ColorScale.ScaleAlpha(float32(s.wallFadeAlpha))
			}
			screen.DrawImage(img, op)
		}

		// lever.png は下げた絵と上げた絵の2コマ。大きさは画像の大きさから決まるので、
		// 画像を差し替えるだけで変えられる。
		for _, e := range levers {
			frame := 0
			if g.RaisedLevers[e.id] {
				frame = 1
			}
			drawStanding(screen, spriteFrame(g.LeverImg, 2, frame), e.obj, camX, camY)
		}

		for _, e := range spots {
			drawFieldObject(screen, g.BlockSpotImg, e.obj.X+camX, e.obj.Y+camY)
		}
		for _, b := range s.blocks {
			drawFieldObject(screen, g.BlockImg, b.X+camX, b.Y+camY)
		}
		for _, e := range doors {
			if !g.UnlockedBlockDoors[e.key] {
				drawFieldObject(screen, g.BlockDoorImg, e.obj.X+camX, e.obj.Y+camY)
			}
		}
	}
}

// darknessRadius は、暗い場所で主人公のまわりの見える範囲。直径224は画面の7マス分。
const darknessRadius = 112

// newDarknessImage は、暗い場所の、主人公のまわりだけ見える黒い絵。ふちへ行くほど濃い。
func newDarknessImage() *ebiten.Image {
	const size = darknessRadius * 2
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			t := math.Hypot(float64(x)+0.5-darknessRadius, float64(y)+0.5-darknessRadius) / darknessRadius
			light := 0.0
			if t < 1 {
				light = 1 - t*t*(3-2*t)
			}
			img.Pix[img.PixOffset(x, y)+3] = 255 - uint8(light*255)
		}
	}
	return ebiten.NewImageFromImage(img)
}

// drawDarkness は、暗い場所にいるとき、主人公のまわりを残して真っ黒にする。
func (s *FieldScene) drawDarkness(screen *ebiten.Image, camX, camY float64) {
	if !s.isDarknessActive {
		return
	}
	const size = darknessRadius * 2
	drawX, drawY := s.playerCfg.DrawTopLeftAt(s.px, s.py)
	spriteW, spriteH := s.playerCfg.DrawSize()
	// まわりの黒とすき間ができないよう、位置は整数にする。
	x, y := math.Round(drawX+spriteW/2+camX-darknessRadius), math.Round(drawY+spriteH/2+camY-darknessRadius)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x, y)
	screen.DrawImage(s.game.DarknessImg, op)
	fillRect(screen, 0, 0, gameWidth, y, uiColorBlack)
	fillRect(screen, 0, y+size, gameWidth, gameHeight-y-size, uiColorBlack)
	fillRect(screen, 0, y, x, size, uiColorBlack)
	fillRect(screen, x+size, y, gameWidth-x-size, size, uiColorBlack)
}
