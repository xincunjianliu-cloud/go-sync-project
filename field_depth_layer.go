package main

import "github.com/hajimehoshi/ebiten/v2"

// 「前後が入れ替わるレイヤー」:ロッカーや棚の上の段のように、主人公が
// 奥(上)にいるときは主人公の上に、手前(下)にいるときは主人公の下に描く。
//
// 縦につながって描かれたタイルをひとかたまりとみなし、そのすぐ下のマス
// (ふつうは当たり判定のある一番下の段)を「足もと」とする。主人公の足もとが
// その足もとのマスより上にあれば奥、そうでなければ手前。
// レイヤーの重なり順(主人公の高さより上か下か)は関係ない。

const depthLayerClass = "前後が入れ替わるレイヤー"

func isDepthLayer(layer TiledLayer) bool {
	return layer.Type == "tilelayer" && layerFlag(layer, "depthsort")
}

// depthBaseRows はマスごとに、そのマスが属する縦のかたまりのすぐ下の行を返す。
// 何も描いていないマスは使わない。
func depthBaseRows(layer TiledLayer, width, height int) []int {
	base := make([]int, width*height)
	for col := 0; col < width; col++ {
		below := height // 下に続くかたまりの「すぐ下の行」
		for row := height - 1; row >= 0; row-- {
			i := row*width + col
			if i >= len(layer.Data) || layer.Data[i] == 0 {
				below = row
				continue
			}
			base[i] = below
		}
	}
	return base
}

// depthBases は前後が入れ替わるレイヤーの depthBaseRows(レイヤーの番号ごと)。
func (s *FieldScene) depthBases(layerIdx int) []int {
	if b, ok := s.depthBaseCache[layerIdx]; ok {
		return b
	}
	if s.depthBaseCache == nil {
		s.depthBaseCache = map[int][]int{}
	}
	b := depthBaseRows(s.tileMap.Layers[layerIdx], s.tileMap.Width, s.tileMap.Height)
	s.depthBaseCache[layerIdx] = b
	return b
}

// playerBehindDepth は、マスiのかたまりより主人公が奥にいるか。
func (s *FieldScene) playerBehindDepth(base []int, i int) bool {
	_, _, _, bottom := s.collisionRectAt(s.px, s.py)
	return bottom <= float64(base[i]*s.tileMap.TileHeight)+0.5
}

// drawDepthLayer は前後が入れ替わるレイヤーのうち、behind=true なら主人公が
// 奥にいるかたまり(主人公の上に描く分)、false なら手前にいる分を描く。
func (s *FieldScene) drawDepthLayer(screen *ebiten.Image, layerIdx int, behind bool, camX, camY float64) {
	base := s.depthBases(layerIdx)
	s.drawTileLayerFiltered(screen, s.tileMap.Layers[layerIdx], camX, camY, func(i int) bool {
		return s.playerBehindDepth(base, i) == behind
	})
}
