package main

import "slices"

// レバーで出し入れするタイル。
//
// タイルレイヤーのクラスを「レバーで出るレイヤー」にすると、そのレイヤーの
// タイルは「レバーの壁」の、レバーが上がっている範囲でだけ描かれる
// (wallタイルは当たり判定も持つ)。
// 例: 水の上に机の橋を並べたレイヤーを「レバーで出るレイヤー」にし、同じ範囲に
// 「レバーの壁」を置くと、レバーを上げたときだけ机が現れて渡れるようになる。
// レバー壁が開いたときの見た目は、このレイヤーに描いたタイルだけで決まる(既定の画像は無い)。
// 通れるか通れないかは、絵やレイヤーではなく「レバーの壁」の欄「レバーを上げると」
// だけで決まる(名札 levermode)。
// Tiledでの表示/非表示(目のアイコン)はゲームには影響しない。

// isLeverOpenLayer はクラス「レバーで出るレイヤー」にしたレイヤーか(名札 leveropen=true)。
func isLeverOpenLayer(layer TiledLayer) bool { return hasFlag(layer.Properties, "leveropen") }

// 「レバーの壁」の動き(名札 levermode)。名札が無ければ leverModeOpens。
const (
	leverModeOpens  = ""       // 通れない → 通れる(橋)。既定
	leverModeCloses = "closes" // 通れる → 通れない(現れる壁・水)
	leverModeNever  = "never"  // ずっと通れない
	leverModeAlways = "always" // ずっと通れる
)

// leverModeLabels はTiledの一覧に出る名前。最初が既定値。
var leverModeLabels = []struct{ Label, Mode string }{
	{"通れない → 通れる", leverModeOpens},
	{"通れる → 通れない", leverModeCloses},
	{"ずっと通れない", leverModeNever},
	{"ずっと通れる", leverModeAlways},
}

// leverPassCell は、下の水・壁(通れないレイヤー)に関係なくマスを通れるようにする
// レバー壁。opens は「通れない → 通れる」、closes は「通れる → 通れない」の壁の
// レバーID、always は「ずっと通れる」壁。
type leverPassCell struct {
	opens, closes string
	always        bool
}

// leverPassAt は、マスiがレバー壁のおかげで、通れないレイヤーの上でも今通れるか。
// allOpen(いつか行ける場所)では、レバーは通れるほうにしてあるものとする。
func (s *FieldScene) leverPassAt(i int, allOpen bool) bool {
	if s.leverBridgeAt(i, allOpen) {
		return true
	}
	if s.tileMap.leverPassCells == nil {
		return false
	}
	lever := s.tileMap.leverPassCells[i].closes
	return lever != "" && (allOpen || !s.game.RaisedLevers[lever])
}

// leverBridgeAt は、マスiに今渡れる橋(「通れない → 通れる」でレバーが上がっている、
// または「ずっと通れる」)があるか。
func (s *FieldScene) leverBridgeAt(i int, allOpen bool) bool {
	if s.tileMap.leverPassCells == nil {
		return false
	}
	c := s.tileMap.leverPassCells[i]
	return c.always || (c.opens != "" && (allOpen || s.game.RaisedLevers[c.opens]))
}

// leverWallBlocks は、レバー壁objが四角の範囲を今ふさいでいるか。現れた水の上に
// 橋が重なっている所は、橋(leverBridgeAt)が勝つ。
func (s *FieldScene) leverWallBlocks(obj TiledObject, p map[string]string, left, top, right, bottom float64, allOpen bool) bool {
	raised := s.game.RaisedLevers[p["lever"]]
	switch p["levermode"] {
	case leverModeNever:
		return true
	case leverModeAlways:
		return false
	case leverModeCloses:
		// レバーを戻せば通れるので、allOpen では数えない。
		return raised && !allOpen && !s.allCellsInRect(
			max(left, obj.X), max(top, obj.Y), min(right, obj.X+obj.Width), min(bottom, obj.Y+obj.Height),
			func(i int) bool { return s.leverBridgeAt(i, allOpen) })
	}
	return !raised && !allOpen
}

// objCellRange はオブジェクトの四角にかかるマスの範囲(x1,y1は含まない)。
func (m TiledMap) objCellRange(obj TiledObject) (x0, y0, x1, y1 int) {
	x0, y0 = int(obj.X)/m.TileWidth, int(obj.Y)/m.TileHeight
	x1 = (int(obj.X+obj.Width) + m.TileWidth - 1) / m.TileWidth
	y1 = (int(obj.Y+obj.Height) + m.TileHeight - 1) / m.TileHeight
	return max(x0, 0), max(y0, 0), min(x1, m.Width), min(y1, m.Height)
}

// buildLeverTileIndex はleveropenレイヤーのマスとレバー壁の対応を作る。
// leveropenレイヤーが無いマップでは何もしない。
func buildLeverTileIndex(tmap *TiledMap) {
	if !slices.ContainsFunc(tmap.Layers, isLeverOpenLayer) {
		return
	}

	cells := make([]string, tmap.Width*tmap.Height)
	pass := make([]leverPassCell, len(cells))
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
				switch p["levermode"] {
				case leverModeAlways:
					pass[i].always = true
				case leverModeOpens:
					if pass[i].opens == "" {
						pass[i].opens = p["lever"]
					}
				case leverModeCloses:
					if pass[i].closes == "" {
						pass[i].closes = p["lever"]
					}
				}
			}
		}
	}

	tmap.leverCellLevers = cells
	tmap.leverPassCells = pass
}

// leverTileShown はleveropenレイヤーのマスiのタイルを今出すかどうか。
func (s *FieldScene) leverTileShown(i int) bool {
	lever := s.tileMap.leverCellLevers[i]
	return lever != "" && s.game.RaisedLevers[lever]
}
