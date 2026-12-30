package main

import (
	"cmp"
	"fmt"
	"slices"
)

type ObjectiveLocation struct {
	MapPath string
	X, Y    float64
}

// objectiveDef は目的地1件分の定義。専用のしかけは無く、ボスや会話などのしかけの
// 欄に書くと目的地になる(BuildObjectiveAndMapIndexが読み取る):
//   - 目的地の名前  目的地のID。空なら目的地にしない
//   - 目的地の順番  小さいほど先に目的地になる
//   - 達成するボス  選ぶと、そのボスを倒すまでが達成条件になる
//
// 達成するボスが無ければ、一度調べるか話せば(SeenEvents)達成になる。
type objectiveDef struct {
	ID      string
	Order   int
	BossID  int
	HasBoss bool
	SeenKey string
}

func (def objectiveDef) isComplete(g *Game) bool {
	if def.HasBoss {
		return isBossDefeated(g, def.BossID)
	}
	return g.SeenEvents[def.SeenKey]
}

func (g *Game) UpdateObjective() {
	for _, def := range objectiveDefs {
		if !def.isComplete(g) {
			g.CurrentObjectiveID = def.ID
			return
		}
	}
	g.CurrentObjectiveID = ""
}

func (g *Game) markEventSeen(key string) {
	g.SeenEvents[key] = true
	g.UpdateObjective()
}

func (g *Game) setObjectiveProgress(bossFlags [bossCount]bool, seenEvents map[string]bool) {
	g.BossDefeatedFlags = bossFlags
	g.SeenEvents = seenEvents
	g.UpdateObjective()
}

func (g *Game) CurrentObjectiveLocation() (ObjectiveLocation, bool) {
	loc, ok := objectiveLocationIndex[g.CurrentObjectiveID]
	return loc, ok
}

var objectiveDefs []objectiveDef
var objectiveLocationIndex = map[string]ObjectiveLocation{}

type mapDoor struct {
	ToMap        string
	DoorX, DoorY float64 // ドアの真ん中
}

var mapConnectionGraph = map[string][]mapDoor{}

// allMapPaths はゲーム内に存在する全マップのパス一覧。ハードコードされた
// 一覧ではなく、BuildObjectiveAndMapIndexがstartMapPathから"targetmap"
// プロパティ(ワープ・ドア)をたどって到達できるマップを自動的に集めた結果。
// 新しいマップを追加するときは、既存のどこかのマップから"targetmap"で
// リンクしさえすれば、ここにも自動的に加わる(コード側の登録は不要)。
var allMapPaths []string

func BuildObjectiveAndMapIndex() error {
	objectiveLocationIndex = map[string]ObjectiveLocation{}
	mapConnectionGraph = map[string][]mapDoor{}
	objectiveDefs = nil
	allMapPaths = nil

	visited := map[string]bool{}
	queue := []string{startMapPath}

	for len(queue) > 0 {
		mapPath := queue[0]
		queue = queue[1:]
		if visited[mapPath] {
			continue
		}
		visited[mapPath] = true
		allMapPaths = append(allMapPaths, mapPath)

		tmap, err := loadTiledMap(mapPath)
		if err != nil {
			return fmt.Errorf("マップ読み込み失敗 %s: %w", mapPath, err)
		}
		yieldToBrowser()

		for obj, p := range eventObjects(tmap.Layers) {
			objectiveID := p["objectiveid"]
			targetMap := p["targetmap"]
			order, _ := objPropInt(obj, "objectiveorder")
			bossID, hasBoss := objPropInt(obj, "bossid")

			if objectiveID != "" {
				objectiveLocationIndex[objectiveID] = ObjectiveLocation{
					MapPath: mapPath,
					X:       obj.X + obj.Width/2,
					Y:       obj.Y + obj.Height/2,
				}
				objectiveDefs = append(objectiveDefs, objectiveDef{
					ID:      objectiveID,
					Order:   order,
					BossID:  bossID,
					HasBoss: hasBoss,
					SeenKey: chestKey(mapPath, obj),
				})
			}

			if targetMap != "" {
				mapConnectionGraph[mapPath] = append(mapConnectionGraph[mapPath], mapDoor{
					ToMap: targetMap,
					DoorX: obj.X + obj.Width/2,
					DoorY: obj.Y + obj.Height/2,
				})
				if !visited[targetMap] {
					queue = append(queue, targetMap)
				}
			}
		}
	}

	slices.SortStableFunc(objectiveDefs, func(a, b objectiveDef) int { return cmp.Compare(a.Order, b.Order) })
	return nil
}

func FindNextDoorTowards(fromMap, targetMap string) (door mapDoor, ok bool) {
	if fromMap == targetMap {
		return mapDoor{}, false
	}

	type queueItem struct {
		mapPath   string
		firstDoor mapDoor
	}
	visited := map[string]bool{fromMap: true}
	queue := []queueItem{}

	for _, d := range mapConnectionGraph[fromMap] {
		queue = append(queue, queueItem{mapPath: d.ToMap, firstDoor: d})
		visited[d.ToMap] = true
	}

	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]

		if item.mapPath == targetMap {
			return item.firstDoor, true
		}
		for _, d := range mapConnectionGraph[item.mapPath] {
			if !visited[d.ToMap] {
				visited[d.ToMap] = true
				queue = append(queue, queueItem{mapPath: d.ToMap, firstDoor: item.firstDoor})
			}
		}
	}
	return mapDoor{}, false
}
