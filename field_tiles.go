package main

import (
	"image"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
)

// マップのタイルは十数枚のレイヤーに重なっていて、1画面に千枚以上ある。毎フレーム
// 1枚ずつ描くとスマホで重いので、間に人やしかけが入らないレイヤーをまとめて、見えて
// いる所より少し広く1枚の画像(tileSheet)に描いておき、歩いてはみ出したときと、
// アニメーションのコマやレバーで絵が変わったときだけ描き直す。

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
		sheet, err := gameImages.load(ts.imagePath)
		if err != nil {
			return nil, err
		}
		rect := image.Rect(ts.tileRect(gid - ts.firstGID)).Intersect(sheet.Bounds())
		tiles[gid] = mapTile{sheet: sheet, rect: rect, anim: tmap.tileAnims[gid]}
	}
	return tiles, nil
}

// tileSheetMargin は、まとめて描いておく範囲が、見えている所からどれだけ広いか(マス)。
// 広いほど描き直しは減るが、1回の描き直しは重くなる。
const (
	tileSheetMarginX = 6
	tileSheetMarginY = 4
)

// tileSheet は、続けて描くタイルレイヤーをまとめて描いた画像の、中身と範囲。画像は
// 等倍で、Game.tileSheetImages の slot 番目を使う。
type tileSheet struct {
	slot   int
	layers []TiledLayer
	area   image.Rectangle // 描いてある範囲(マップの左上からの、等倍での位置)

	// 絵が変わるもの。長さの違うアニメーションごとの今のコマと、レバーの上げ下げ。
	timelines [][]animFrame
	frames    []int
	levers    []string
	raised    []bool
}

// tileSheetImage は、マップを移っても使い回す、tileSheetの画像。
type tileSheetImage struct {
	img   *ebiten.Image
	owner *tileSheet // 今描いてあるもの
}

// newTileSheet は、layersをまとめて描くtileSheetを作る。
func (s *FieldScene) newTileSheet(slot int, layers []TiledLayer) *tileSheet {
	t := &tileSheet{slot: slot, layers: layers}
	sameTiming := func(a, b animFrame) bool { return a.Duration == b.Duration }
	for _, layer := range layers {
		for i, id := range layer.Data {
			if id == 0 {
				continue
			}
			anim := s.tiles[id&^gidFlagMask].anim
			if len(anim) > 1 && !slices.ContainsFunc(t.timelines, func(o []animFrame) bool { return slices.EqualFunc(o, anim, sameTiming) }) {
				t.timelines = append(t.timelines, anim)
			}
			if isLeverOpenLayer(layer) {
				if lever := s.tileMap.leverCellLevers[i]; lever != "" && !slices.Contains(t.levers, lever) {
					t.levers = append(t.levers, lever)
				}
			}
		}
	}
	t.frames = make([]int, len(t.timelines))
	t.raised = make([]bool, len(t.levers))
	return t
}

// updateLook は、アニメーションのコマとレバーを今のものにして、変わったかを返す。
func (t *tileSheet) updateLook(s *FieldScene) bool {
	changed := false
	for i, frames := range t.timelines {
		if f := animFrameIndex(frames, int64(s.tileAnimMs)); f != t.frames[i] {
			t.frames[i], changed = f, true
		}
	}
	for i, lever := range t.levers {
		if up := s.game.RaisedLevers[lever]; up != t.raised[i] {
			t.raised[i], changed = up, true
		}
	}
	return changed
}

// drawTileSheet は、まとめて描いてあるtを画面に描く。
func (s *FieldScene) drawTileSheet(screen *ebiten.Image, t *tileSheet, camX, camY float64) {
	const cell = mapFileTileSize
	const w, h = gameWidth/pixelArtScale + 2*tileSheetMarginX*cell, gameHeight/pixelArtScale + 2*tileSheetMarginY*cell
	images := &s.game.tileSheetImages
	for len(*images) <= t.slot {
		// 描き直しながら使う画像なので、ほかの絵と同じテクスチャに混ぜない。
		img := ebiten.NewImageWithOptions(image.Rect(0, 0, w, h), &ebiten.NewImageOptions{Unmanaged: true})
		*images = append(*images, tileSheetImage{img: img})
	}
	sheet := &(*images)[t.slot]

	left, top := int(math.Floor(-camX/pixelArtScale)), int(math.Floor(-camY/pixelArtScale))
	view := image.Rect(left, top, left+gameWidth/pixelArtScale+1, top+gameHeight/pixelArtScale+1)
	if changed := t.updateLook(s); changed || sheet.owner != t || !view.In(t.area) {
		sheet.owner = t
		t.area = image.Rect(0, 0, w, h).Add(image.Pt(left-tileSheetMarginX*cell, top-tileSheetMarginY*cell))
		sheet.img.Clear()
		for _, layer := range t.layers {
			s.drawTileLayer(sheet.img, layer, 1, -float64(t.area.Min.X), -float64(t.area.Min.Y), nil)
		}
	}
	drawFieldObject(screen, sheet.img, float64(t.area.Min.X*pixelArtScale)+camX, float64(t.area.Min.Y*pixelArtScale)+camY)
}

// drawTileLayer は、layerのタイルをscale倍で、マップの左上を(originX, originY)にして
// 描く。keep がtrueを返すマス(番号 row*幅+col)だけを描き、nil なら全部描く。
func (s *FieldScene) drawTileLayer(dst *ebiten.Image, layer TiledLayer, scale int, originX, originY float64, keep func(i int) bool) {
	leverOnly := isLeverOpenLayer(layer)
	cellW, cellH := s.tileMap.TileWidth/pixelArtScale*scale, s.tileMap.TileHeight/pixelArtScale*scale
	maxTileW, maxTileH := cellW, cellH
	for _, ts := range s.tileMap.tilesets {
		size := max(ts.def.TileWidth, ts.def.TileHeight) * scale
		maxTileW, maxTileH = max(maxTileW, size), max(maxTileH, size)
	}
	dstW, dstH := float64(dst.Bounds().Dx()), float64(dst.Bounds().Dy())
	minCol, maxCol := visibleTileRange(originX, dstW, cellW, maxTileW, s.tileMap.Width)
	minRow, maxRow := visibleTileRange(originY, dstH, cellH, maxTileH, s.tileMap.Height)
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
				tile = s.tiles[tile.anim[animFrameIndex(tile.anim, int64(s.tileAnimMs))].GID]
			}
			if tile.sheet == nil {
				continue
			}
			w, h := float64(tile.rect.Dx()*scale), float64(tile.rect.Dy()*scale)
			// マップのマスより大きいタイルは、Tiledと同じくマスの左下にそろえる。
			x := originX + float64(col*cellW)
			y := originY + float64((row+1)*cellH) - h
			if id&gidFlipD != 0 { // 縦横が入れ替わる(真ん中の位置は同じ)
				x, y, w, h = x+(w-h)/2, y+(h-w)/2, h, w
			}
			if x+w <= 0 || x >= dstW || y+h <= 0 || y >= dstH {
				continue
			}
			s.tileBatch.add(dst, tile.sheet, tileCorners(tile.rect, id), x, y, w, h, alpha)
		}
	}
	s.tileBatch.flush(dst)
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
func (b *tileBatch) add(dst, sheet *ebiten.Image, corners [4]image.Point, x, y, w, h float64, alpha float32) {
	if sheet != b.sheet {
		b.flush(dst)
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

func (b *tileBatch) flush(dst *ebiten.Image) {
	if len(b.indices) > 0 {
		dst.DrawTriangles32(b.vertices, b.indices, b.sheet, nil)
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
