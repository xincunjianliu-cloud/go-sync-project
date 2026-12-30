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
	return layer.Type == "tilelayer" && hasFlag(layer.Properties, "depthsort")
}

// depthBaseRows はマスごとに、そのマスが属する縦のかたまりのすぐ下の行を返す。
// 何も描いていないマスは使わない。マップを読むときに TiledLayer.depthBase に入れておく。
func depthBaseRows(layer TiledLayer, width, height int) []int {
	base := make([]int, width*height)
	for col := range width {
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

// playerFeetY は主人公の足もと(当たり判定の下の端)の高さ。
func (s *FieldScene) playerFeetY() float64 {
	_, _, _, bottom := s.collisionRectAt(s.px, s.py)
	return bottom
}

// behindDepthRow は、足もとが feetY の主人公が、足もとの行が baseRow の
// かたまりより奥にいるか。
func behindDepthRow(feetY float64, baseRow, tileH int) bool {
	return feetY <= float64(baseRow*tileH)+0.5
}

// drawDepthLayer は前後が入れ替わるレイヤーのうち、behind=true なら主人公が
// 奥にいるかたまり(主人公の上に描く分)、false なら手前にいる分を描く。
func (s *FieldScene) drawDepthLayer(screen *ebiten.Image, layer TiledLayer, behind bool, camX, camY float64) {
	feetY, tileH := s.playerFeetY(), s.tileMap.TileHeight
	s.drawTileLayer(screen, layer, pixelArtScale, camX, camY, func(i int) bool {
		return behindDepthRow(feetY, layer.depthBase[i], tileH) == behind
	})
}
