package main

import (
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

// 敵を選ぶ手の位置と、押したかの判定は、絵の透明でない所で決める。
func TestImageInk(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	src.Set(2, 1, color.NRGBA{R: 255, A: 255})
	src.Set(5, 3, color.NRGBA{A: 1})
	img := newAssetImage("assets/images/battle/enemies/テスト.png", src)
	t.Cleanup(func() { delete(imageInks, img) })
	if got, want := inkBounds(img), image.Rect(2, 1, 6, 4); got != want {
		t.Errorf("透明でない所 = %v, want %v", got, want)
	}
	for _, c := range []struct {
		fromX, toX, y int
		want          bool
	}{{0, 3, 1, true}, {3, 8, 1, false}, {0, 8, 2, false}, {5, 6, 3, true}} {
		if got := inked(img, c.fromX, c.toX, c.y); got != c.want {
			t.Errorf("%d行目の%d〜%d = %v, want %v", c.y, c.fromX, c.toX, got, c.want)
		}
	}
	if other := newAssetImage("assets/images/menu/テスト.png", src); inkBounds(other) != src.Bounds() {
		t.Error("戦闘のキャラではない絵まで調べている")
	}
}

// 敵・ボス・味方の戦闘の絵は、どれも透明でない所が調べてある。
func TestBattleCharactersHaveInk(t *testing.T) {
	useEmptyImageCache(t)
	for _, dir := range []string{"players", "enemies", "bosses"} {
		paths, err := filepath.Glob("assets/images/battle/" + dir + "/*.png")
		if err != nil || len(paths) == 0 {
			t.Fatalf("%s の絵が無い: %v", dir, err)
		}
		for _, path := range paths {
			if strings.Contains(path, "_icon") {
				continue
			}
			img, err := gameImages.load(filepath.ToSlash(path))
			if err != nil {
				t.Fatal(err)
			}
			if imageInks[img].bounds.Empty() {
				t.Errorf("%s の透明でない所を調べていない", path)
			}
		}
	}
}
