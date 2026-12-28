package main

import (
	"fmt"
	"slices"
	"strings"
)

// お試しモードの「マップ」: Tiledで置いた「敵が出る場所」を選ぶと、本編と
// 同じ決め方で、戦うたびに敵を選び直す。

// balanceZone はマップの「敵が出る場所」1つ。同じマップの同じ中身の場所は
// 1つにまとめる。
type balanceZone struct {
	Key   string // 保存した条件から探すための名前
	Place string // 地名
	Names []string
	Max   int // 一度に出る最大数
}

// loadedTiledMaps は、読み込みの済んだマップを名前の順に返す。
func loadedTiledMaps() (paths []string, maps map[string]TiledMap) {
	tiledMapCacheMu.Lock()
	defer tiledMapCacheMu.Unlock()
	maps = make(map[string]TiledMap, len(tiledMapCache))
	for p, m := range tiledMapCache {
		paths = append(paths, p)
		maps[p] = m
	}
	slices.Sort(paths)
	return paths, maps
}

func loadedTiledMapCount() int {
	tiledMapCacheMu.Lock()
	defer tiledMapCacheMu.Unlock()
	return len(tiledMapCache)
}

// findBalanceZones は、読み込みの済んだマップの「敵が出る場所」を集める。
func findBalanceZones() []balanceZone {
	var zones []balanceZone
	seen := map[string]bool{}
	paths, maps := loadedTiledMaps()
	for _, path := range paths {
		tmap := maps[path]
		for obj, p := range eventObjects(tmap.Layers) {
			if p["type"] != evTypeEnemy {
				continue
			}
			var names []string
			for name := range strings.SplitSeq(p["text"], ",") {
				if name = strings.TrimSpace(name); name != "" {
					names = append(names, name)
				}
			}
			if len(names) == 0 {
				continue
			}
			z := balanceZone{Place: areaName(tmap, path), Names: names, Max: encounterMaxCount(obj)}
			z.Key = fmt.Sprintf("%s|%s|%d", path, strings.Join(names, ","), z.Max)
			if !seen[z.Key] {
				seen[z.Key] = true
				zones = append(zones, z)
			}
		}
	}
	return zones
}

// countLabel は一度に出る数。
func (z balanceZone) countLabel() string {
	if z.Max <= 1 {
		return "1体"
	}
	return fmt.Sprintf("1〜%d体", z.Max)
}

// candidates は出る敵の種類。画面の一覧に入る数までにする。
func (z balanceZone) candidates() []string {
	var out []string
	for _, name := range z.Names {
		if _, ok := balanceEnemyStats(name); ok && !slices.Contains(out, name) && len(out) < maxEnemies {
			out = append(out, name)
		}
	}
	return out
}
