package main

import "slices"

// レバーで出し入れするタイル。
//
// タイルレイヤーにカスタムプロパティ leveropen(bool) = true を付けると、
// そのレイヤーのタイルは「レバー壁(type=event, text=event_wall, lever=<id>)が
// 開いている範囲」でだけ描かれ、当たり判定(wallタイルなど)も持つ。
// 例: 水の上に机の橋を並べたレイヤーにleveropenを付け、同じ範囲にレバー壁を
// 置くと、レバーを上げたときだけ机が現れて渡れるようになる。
// レバー壁が開いたときの見た目は、このレイヤーに描いたタイルだけで決まる(既定の画像は無い)。
// Tiledでの表示/非表示(目のアイコン)はゲームには影響しない。

// isLeverOpenLayer はleveropen=trueのタイルレイヤーか。
func isLeverOpenLayer(layer TiledLayer) bool { return layerFlag(layer, "leveropen") }

// buildLeverTileIndex はleveropenレイヤーのマスとレバー壁の対応を作る。
// leveropenレイヤーが無いマップでは何もしない。
func buildLeverTileIndex(tmap *TiledMap) {
	hasLeverLayer := slices.ContainsFunc(tmap.Layers, func(l TiledLayer) bool {
		return l.Type == "tilelayer" && isLeverOpenLayer(l)
	})
	if !hasLeverLayer || tmap.Width <= 0 || tmap.TileWidth <= 0 || tmap.TileHeight <= 0 {
		return
	}

	cells := make([]string, tmap.Width*tmap.Height)
	for obj, p := range eventObjects(tmap.Layers) {
		if !isLeverControlledWallObj(p) {
			continue
		}
		x0, y0 := int(obj.X)/tmap.TileWidth, int(obj.Y)/tmap.TileHeight
		x1 := (int(obj.X+obj.Width) + tmap.TileWidth - 1) / tmap.TileWidth
		y1 := (int(obj.Y+obj.Height) + tmap.TileHeight - 1) / tmap.TileHeight
		for ty := max(y0, 0); ty < min(y1, tmap.Height); ty++ {
			for tx := max(x0, 0); tx < min(x1, tmap.Width); tx++ {
				i := ty*tmap.Width + tx
				if cells[i] == "" {
					cells[i] = p["lever"]
				}
			}
		}
	}

	tmap.leverCellLevers = cells
}

// leverTileShown はleveropenレイヤーのマスiのタイルを今出すかどうか。
func (s *FieldScene) leverTileShown(i int) bool {
	cells := s.tileMap.leverCellLevers
	if i < 0 || i >= len(cells) || cells[i] == "" {
		return false
	}
	return s.game.RaisedLevers[cells[i]]
}
