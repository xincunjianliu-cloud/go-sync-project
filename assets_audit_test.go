//go:build !js

package main

import (
	"io/fs"
	"maps"
	"slices"
	"sort"
	"strings"
	"testing"
)

// 素材の登録のチェック。素材を追加・差し替えるたびにgo testで確かめられる
// ように、ファイル名ではなく「どこから読む決まりか」から確かめる。

// String は、チェックに引っかかった段階を日本語で出すためのもの。
func (t assetTier) String() string {
	return [assetTierCount]string{"フィールド", "戦闘", "その他"}[t]
}

// 段階読み込みの一覧の画像は、すべて存在し、二重に登録されていないこと。
func TestDeferredAssetsExistAndAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range deferredAssetAssignments() {
		if seen[a.path] {
			t.Errorf("二重に登録されています: %s", a.path)
		}
		seen[a.path] = true
		if _, err := embeddedAssets.ReadFile(a.path); err != nil && !a.optional {
			t.Errorf("ファイルがありません: %s (段階: %s)", a.path, a.tier)
		}
	}
}

// ボスの画像(ボスごとに読み込む)がすべて存在すること。
func TestBossImageAssetsExist(t *testing.T) {
	g := &Game{}
	for idx := range g.BossImgs {
		for _, a := range g.bossImageAssets(idx) {
			if _, err := embeddedAssets.ReadFile(a.path); err != nil {
				t.Errorf("ボス%dの画像がありません: %s", idx+1, a.path)
			}
		}
	}
}

// bossBattleBgで指定した、ボスの専用の戦闘背景が、すべて存在すること
// (マップの戦闘背景はmap_check.goが確かめる)。
func TestBossBattleBgsExist(t *testing.T) {
	for n, key := range bossBattleBg {
		if _, err := embeddedAssets.ReadFile(battleBgImagePath(key)); err != nil {
			t.Errorf("ボス%dの専用背景がありません: %s", n, battleBgImagePath(key))
		}
	}
}

// 画像を先に読んでおくタイルセットが、マップに描くタイル(動くタイルのコマも)の
// ものとちょうど同じこと。足りないとマップに入った瞬間に画面が止まり、余ると遅くなる。
func TestMapTilesetImagesAreOnlyUsedOnes(t *testing.T) {
	paths, err := fs.Glob(embeddedAssets, "assets/maps/*.tmj")
	if err != nil || len(paths) == 0 {
		t.Fatal("マップがありません", err)
	}
	for _, p := range paths {
		tmap, err := loadTiledMap(p)
		if err != nil {
			t.Fatal(err)
		}
		drawn := map[string]bool{}
		draw := func(gid int) {
			if ts, ok := findTileset(tmap.tilesets, gid); ok {
				drawn[ts.imagePath] = true
			}
		}
		for _, layer := range tmap.Layers {
			for _, v := range layer.Data {
				gid := v &^ gidFlagMask
				draw(gid)
				for _, f := range tmap.tileAnims[gid] {
					draw(f.GID)
				}
			}
		}
		got := mapTilesetImagePaths(tmap)
		slices.Sort(got)
		if want := slices.Sorted(maps.Keys(drawn)); !slices.Equal(got, want) {
			t.Errorf("%s: 先に読む画像 %v, 描く画像 %v", p, got, want)
		}
	}
}

// どこからも読まれない画像を一覧する(失敗にはしない。go test -v で見える)。
// 公開フォルダに入るので、使わない画像はダウンロードの容量だけを増やす。
func TestListUnreferencedImages(t *testing.T) {
	if err := BuildObjectiveAndMapIndex(); err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{"assets/images/title/title_logo.png": true, selectCursorPath: true}
	for _, a := range deferredAssetAssignments() {
		used[a.path] = true
	}
	g := &Game{}
	for idx := range g.BossImgs {
		for _, a := range g.bossImageAssets(idx) {
			used[a.path] = true
		}
	}
	for _, mapPath := range allMapPaths {
		if tmap, err := loadTiledMap(mapPath); err == nil {
			for _, p := range mapTilesetImagePaths(tmap) {
				used[p] = true
			}
			if key, ok := tmap.mapBattleBgKey(); ok {
				used[battleBgImagePath(key)] = true
			}
		}
	}
	for _, key := range bossBattleBg {
		used[battleBgImagePath(key)] = true
	}
	// 名前から実行中に決まるもの(立ち絵・会話の背景)。
	dynamic := func(p string) bool {
		return strings.HasPrefix(p, "assets/images/talk/portraits/chara_") ||
			strings.HasPrefix(p, "assets/images/backgrounds/")
	}

	var unused []string
	err := fs.WalkDir(embeddedAssets, "assets/images", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".png") {
			return err
		}
		if !used[p] && !dynamic(p) {
			unused = append(unused, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(unused)
	for _, p := range unused {
		t.Logf("どこからも読まれていない画像: %s", p)
	}
}
