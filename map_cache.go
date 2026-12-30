package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
)

var (
	tiledMapCache   = map[string]TiledMap{}
	tiledMapCacheMu sync.Mutex
)

// loadTiledMap は.tmjを読み込んでパースした結果をパスごとにキャッシュする。
// マップのJSONは数百KBあり、ドア移動・セーブ・ロード・戦闘からの復帰の
// たびに取得とjson.Unmarshalをやり直すと、その分だけ画面が固まる。
// 起動時のBuildObjectiveAndMapIndex(バックグラウンド)が到達可能な全マップを
// ここ経由で読むので、ゲーム中の呼び出しは通常キャッシュから即座に返る。
// 返り値のスライス類はキャッシュと共有しているため、呼び出し側で書き換えないこと。
func loadTiledMap(path string) (TiledMap, error) {
	tiledMapCacheMu.Lock()
	if m, ok := tiledMapCache[path]; ok {
		tiledMapCacheMu.Unlock()
		return m, nil
	}
	tiledMapCacheMu.Unlock()

	data, err := loadAssetBytesCached(path)
	if err != nil {
		return TiledMap{}, err
	}
	var tmap TiledMap
	err = json.Unmarshal(data, &tmap)
	// パース結果はキャッシュするので、元のJSONのバイト列は手放す。
	assetStore.release(path)
	if err != nil {
		return TiledMap{}, fmt.Errorf("マップ解析失敗 %s: %w", path, err)
	}
	tmap.Layers = flattenLayerGroups(tmap.Layers)
	scaleMapToScreen(&tmap)
	applyTiledClasses(&tmap, path)
	cacheObjProps(tmap.Layers)
	tmap.tilesets, err = resolveMapTilesets(path, tmap.Tilesets)
	if err != nil {
		return TiledMap{}, fmt.Errorf("マップのタイルセット読み込み失敗 %s: %w", path, err)
	}
	renumberTilesets(tmap.tilesets, tmap.Layers)
	markUsedTilesets(tmap.tilesets, tmap.Layers)
	tmap.wallGIDs = tilesetWallGIDs(tmap.tilesets)
	tmap.tileAnims = tilesetAnimations(tmap.tilesets)
	buildLeverTileIndex(&tmap)
	for i, layer := range tmap.Layers {
		if isDepthLayer(layer) {
			tmap.Layers[i].depthBase = depthBaseRows(layer, tmap.Width, tmap.Height)
		}
	}

	tiledMapCacheMu.Lock()
	tiledMapCache[path] = tmap
	tiledMapCacheMu.Unlock()
	return tmap, nil
}

// tileIDs はタイルレイヤーの、マスごとのタイル番号。全部のマップを合わせると百万個以上あり、
// jsonの普通の読み方だとスマホで何秒もかかるので、自分で読む。
type tileIDs []int

func (t *tileIDs) UnmarshalJSON(data []byte) error {
	ids := make([]int, 0, bytes.Count(data, []byte(","))+1)
	id, inNumber := 0, false
	for _, c := range data {
		if c >= '0' && c <= '9' {
			id, inNumber = id*10+int(c-'0'), true
			continue
		}
		if inNumber {
			ids = append(ids, id)
		}
		id, inNumber = 0, false
		switch c {
		case '[', ']', ',', ' ', '\t', '\r', '\n':
		default:
			return fmt.Errorf("タイル番号に使えない文字 %q", c)
		}
	}
	*t = ids
	return nil
}

// 1マスの大きさ。マップを作る道具(tools/newmap)の tileSize も mapFileTileSize と同じにする。
const (
	mapFileTileSize = 16                              // マップとタイル画像に保存する大きさ(等倍)
	screenTileSize  = mapFileTileSize * pixelArtScale // ゲームの画面での大きさ
)

// scaleMapToScreen はマップの大きさと位置を、画面の大きさ(pixelArtScale倍)に直す。
// マップは絵と同じ等倍(1マス mapFileTileSize)で保存してある。読み込むときにここで1回だけ
// 直すので、歩く速さ・当たり判定・カメラなどは全部、画面の大きさで計算してよい。
func scaleMapToScreen(tmap *TiledMap) {
	tmap.TileWidth *= pixelArtScale
	tmap.TileHeight *= pixelArtScale
	for li := range tmap.Layers {
		objs := tmap.Layers[li].Objects
		for oi := range objs {
			o := &objs[oi]
			o.X *= pixelArtScale
			o.Y *= pixelArtScale
			o.Width *= pixelArtScale
			o.Height *= pixelArtScale
			for pi := range o.Polygon {
				o.Polygon[pi].X *= pixelArtScale
				o.Polygon[pi].Y *= pixelArtScale
			}
		}
	}
}

// cacheObjProps は全オブジェクトの名札を先に作っておく。しかけの判定は毎フレーム
// 何度も名札を見るので、そのつど作り直すとゴミが大量に出て重い。
func cacheObjProps(layers []TiledLayer) {
	for li := range layers {
		objs := layers[li].Objects
		for oi := range objs {
			objs[oi].props = objProps(objs[oi])
		}
	}
}

// peekTiledMap はパース済みのマップがキャッシュにあれば返す。loadTiledMapと
// 違って取得しに行かないので、メインゴルーチンから呼んでも待たされない。
func peekTiledMap(path string) (TiledMap, bool) {
	tiledMapCacheMu.Lock()
	defer tiledMapCacheMu.Unlock()
	m, ok := tiledMapCache[path]
	return m, ok
}
