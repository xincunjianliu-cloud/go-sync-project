//go:build !js

package main

import (
	"math"
)

// 調べるボタンで調べるしかけ(宝箱・レバー・鍵の壁・会話など)とドアの、調べられる
// 範囲が重なっていないかのチェック。重なっていると、そこで調べたときにどちらが
// 反応するかがマップでの並び順で決まってしまう。
//
// 判定はゲームと同じ関数(examineReach・objContains)を使い、主人公が立てる場所を
// 2px おき・4つの向きで調べる。

// examineSpot は調べられるしかけ1つ。
type examineSpot struct {
	obj   TiledObject
	label string
	reach func() bool
	// x0..y1 は、主人公の位置(s.px, s.py)がこの外なら届かない、という目安の四角。
	x0, y0, x1, y1 float64
}

// examineScanMargin は、しかけの四角から主人公の位置がどこまで離れていたら必ず届かないか。
// 一番広い鍵の壁(chestTriggerMargin=32)と、足もとの四角の大きさ・向きのずれより大きい。
const examineScanMargin = 64.0

// examineScanStep は調べる間隔。奇数の位置から始め、しかけの端(整数)ちょうどを避ける。
const examineScanStep = 2.0

func checkExamineOverlap(c *mapChecker) {
	cfg, err := readFieldPlayerConfig(fieldPlayerConfigPath)
	if err != nil {
		c.add(fieldPlayerConfigPath, "読めません: %v", err)
		return
	}
	mapPaths, maps := loadMapsForCheck(c)
	for _, mapPath := range mapPaths {
		for _, o := range examineOverlaps(mapPath, maps[mapPath], cfg) {
			c.add(mapPath, "「%s」(id%d)と「%s」(id%d)を調べられる場所が重なっています(マス x%d y%d あたりで両方が反応します)。どちらが反応するか決まらないので、離して置いてください(宝箱は隣の8マス、レバーは下と斜め下の3マスから調べられる。宝箱どうし・レバーどうしは間を2マス空ける)",
				o.a.label, o.a.obj.ID, o.b.label, o.b.obj.ID, o.tileX, o.tileY)
		}
	}
}

type examineOverlap struct {
	a, b         examineSpot
	tileX, tileY int
}

// examineOverlaps は1つのマップの、調べられる範囲が重なっている組を返す。
func examineOverlaps(mapPath string, tmap TiledMap, cfg FieldPlayerConfig) []examineOverlap {
	if tmap.TileWidth <= 0 || tmap.TileHeight <= 0 {
		return nil
	}
	g := &Game{}
	g.ResetForNewGame()
	rects, polys := mapCollisions(tmap)
	s := &FieldScene{game: g, tileMap: tmap, playerCfg: cfg, currentMap: mapPath,
		collisions: rects, collisionPolygons: polys}

	var spots []examineSpot
	// 開くと通れる壁(鍵の壁・ブロック扉)。開いていればその中に立てるが、そのときは
	// 壁はもう調べられないので、中に立った位置は数えない。
	var closables []TiledObject
	for obj, p := range eventObjects(tmap.Layers) {
		if isLockedWallObj(p) || isBlockDoorObj(p) {
			closables = append(closables, obj)
		}
		box := obj
		var reach func() bool
		if target, _ := s.examineReach(obj, p); target {
			switch {
			case isChestObj(p):
				l, t, r, b := s.chestBodyRect(obj)
				box = TiledObject{X: l, Y: t, Width: r - l, Height: b - t}
			case isLeverObj(p):
				box = s.leverReachObj(obj)
			}
			reach = func() bool { _, ok := s.examineReach(obj, p); return ok }
		} else if p["targetmap"] != "" {
			reach = func() bool { return objContains(obj, s.px, s.py) }
		} else {
			continue
		}
		label := obj.Class
		if label == "" {
			label = "しかけ"
		}
		m := examineScanMargin
		spots = append(spots, examineSpot{obj: obj, label: label, reach: reach,
			x0: box.X - m, y0: box.Y - m, x1: box.X + box.Width + m, y1: box.Y + box.Height + m})
	}

	standable := func() bool {
		l, t, r, b := s.collisionRectAt(s.px, s.py)
		if !s.rectHitsTerrainWith(l, t, r, b, false) {
			return true
		}
		// レバーを上げたり鍵を開けたりすると立てるようになる場所。
		if s.rectHitsTerrainWith(l, t, r, b, true) {
			return false
		}
		for _, w := range closables {
			if rectsOverlap(l, t, r, b, w.X, w.Y, w.X+w.Width, w.Y+w.Height) {
				return false
			}
		}
		return true
	}

	var out []examineOverlap
	for i := range spots {
		for j := i + 1; j < len(spots); j++ {
			a, b := spots[i], spots[j]
			x0, y0 := math.Max(a.x0, b.x0), math.Max(a.y0, b.y0)
			x1, y1 := math.Min(a.x1, b.x1), math.Min(a.y1, b.y1)
			if x0 >= x1 || y0 >= y1 {
				continue
			}
			if px, py, dir, ok := findExamineOverlap(s, a, b, x0, y0, x1, y1, standable); ok {
				// 足もとの四角の真ん中があるマス。
				l, t, r, bt := cfg.CollisionRectForDirAt(dir, px, py)
				out = append(out, examineOverlap{a: a, b: b,
					tileX: int(math.Floor((l + r) / 2 / float64(tmap.TileWidth))),
					tileY: int(math.Floor((t + bt) / 2 / float64(tmap.TileHeight)))})
			}
		}
	}
	return out
}

// findExamineOverlap は、aとbの両方を調べられて主人公が立てる位置を1つ探す。
func findExamineOverlap(s *FieldScene, a, b examineSpot, x0, y0, x1, y1 float64, standable func() bool) (px, py float64, dir int, ok bool) {
	for py := math.Floor(y0) + 1; py < y1; py += examineScanStep {
		for px := math.Floor(x0) + 1; px < x1; px += examineScanStep {
			for dir := range 4 {
				s.px, s.py, s.dir = px, py, dir
				if a.reach() && b.reach() && standable() {
					return px, py, dir, true
				}
			}
		}
	}
	return 0, 0, 0, false
}
