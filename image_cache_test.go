package main

import (
	"image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// useEmptyImageCache は、テストの間だけ、画像をまだ何も読んでいないことにする。
func useEmptyImageCache(t *testing.T) {
	t.Helper()
	saved := gameImages
	gameImages = newImageCache()
	t.Cleanup(func() { gameImages = saved })
}

// prepare は、読めない画像でも待ち続けず、読めたものだけを置く。同じ画像を何度
// 頼んでも1回しか読まない。
func TestImageCachePrepare(t *testing.T) {
	useEmptyImageCache(t)
	_, portrait := charaImagePaths(PlayerNames[0])
	paths := []string{portrait, "assets/images/no_such_picture.png", ""}
	failed := 0
	if gameImages.prepare(prioUrgent, paths...) || gameImages.prepareOr(paths[1], prioUrgent, func() { failed++ }) {
		t.Fatal("読む前から、そろったことになっている")
	}
	for range 1000 {
		if gameImages.pump(); gameImages.prepare(prioUrgent, paths...) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !gameImages.prepare(prioUrgent, paths...) || gameImages.get(portrait) == nil || gameImages.get(paths[1]) != nil {
		t.Errorf("画像 %v, 無い画像 %v", gameImages.get(portrait), gameImages.get(paths[1]))
	}
	gameImages.prepareOr(paths[1], prioUrgent, func() { failed++ })
	if failed != 1 {
		t.Errorf("読めないと分かった後のonFailが%d回", failed)
	}
}

// 立ち絵は、表情差分シートがあればそのコマを、無ければ単一の画像を出す。知らない
// 話者ならnil。
func TestGetCharaImage(t *testing.T) {
	useEmptyImageCache(t)
	if GetCharaImage(BossNames[0], 2) == nil {
		t.Error("シートの無いボスの立ち絵(chara_boss_1.png)が出ない")
	}
	if got := GetCharaImage("存在しないNPC", 0); got != nil {
		t.Errorf("立ち絵の無い話者に %v が出た", got)
	}

	sheet, _ := charaImagePaths("テスト")
	gameImages.images[sheet] = ebiten.NewImage(charaExprSheetFrames*100, 150)
	for expression, want := range map[int]image.Rectangle{2: image.Rect(200, 0, 300, 150), 99: image.Rect(0, 0, 100, 150)} {
		if got := GetCharaImage("テスト", expression); got == nil || got.Bounds() != want {
			t.Errorf("表情%d = %v, want %v", expression, got, want)
		}
	}
}
