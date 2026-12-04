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

// isLeverBlockLayer はレバーで出るレイヤーで「出ている間は通れない」にチェックしたものか
// (名札 leverblock=true)。出ている絵のマスは通れない。
func isLeverBlockLayer(layer TiledLayer) bool {
	return isLeverOpenLayer(layer) && layerFlag(layer, "leverblock")
}

// leverWallAppears は、レバーを上げると通れない絵が現れるレバー壁か(範囲のどこかに
// isLeverBlockLayer の絵がある)。ふつうのレバー壁と逆に、上げる前は壁として働かず、
// 上げたあとは絵のあるマスだけが通れない。
func (tmap *TiledMap) leverWallAppears(obj TiledObject) bool {
	if tmap.TileWidth <= 0 || tmap.TileHeight <= 0 {
		return false
	}
	x0, y0, x1, y1 := tmap.objCellRange(obj)
	for _, layer := range tmap.Layers {
		if !isLeverBlockLayer(layer) {
			continue
		}
		for ty := y0; ty < y1; ty++ {
			for tx := x0; tx < x1; tx++ {
				if i := ty*tmap.Width + tx; i < len(layer.Data) && layer.Data[i] != 0 {
					return true
				}
			}
		}
	}
	return false
}

// objCellRange はオブジェクトの四角にかかるマスの範囲(x1,y1は含まない)。
func (tmap *TiledMap) objCellRange(obj TiledObject) (x0, y0, x1, y1 int) {
	x0, y0 = int(obj.X)/tmap.TileWidth, int(obj.Y)/tmap.TileHeight
	x1 = (int(obj.X+obj.Width) + tmap.TileWidth - 1) / tmap.TileWidth
	y1 = (int(obj.Y+obj.Height) + tmap.TileHeight - 1) / tmap.TileHeight
	return max(x0, 0), max(y0, 0), min(x1, tmap.Width), min(y1, tmap.Height)
}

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
		x0, y0, x1, y1 := tmap.objCellRange(obj)
		for ty := y0; ty < y1; ty++ {
			for tx := x0; tx < x1; tx++ {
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
