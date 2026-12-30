//go:build !js

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// ドット絵(draw_helpers.goのpixelArtScale)は等倍で保存すること。2倍にして保存すると
// ゲームではさらに2倍に描かれて4倍の大きさになり、メモリも4倍使う。
func TestPixelArtIsSavedAtOriginalSize(t *testing.T) {
	var paths []string
	for _, pattern := range []string{
		"assets/images/battle/players/*.png",
		"assets/images/battle/enemies/*.png",
		"assets/images/battle/bosses/*.png",
		"assets/images/talk/portraits/*.png",
		"assets/images/menu/party/player_status_*.png",
		"assets/images/field/characters/player_walk.png",
		"assets/images/field/characters/boss_field_*.png",
		"assets/images/field/objects/lever.png",
		"assets/images/tiles/*.png",
		selectCursorPath,
	} {
		found, err := fs.Glob(embeddedAssets, pattern)
		if err != nil || len(found) == 0 {
			t.Fatalf("%s: 画像が見つからない(%v)", pattern, err)
		}
		paths = append(paths, found...)
	}
	for _, p := range paths {
		if strings.Contains(path.Base(p), "_icon") {
			continue // 戦闘の順番のアイコンは、画面に出す大きさのまま保存する。
		}
		data, err := embeddedAssets.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if isDoubledPNG(t, p, data) {
			t.Errorf("%s は2倍に拡大して保存されています。等倍(1ドット=1ピクセル)で保存し直してください(ゲームが拡大して描きます)", p)
		}
	}
}

// 戦闘と会話の背景は等倍(480×270)で保存する。もやなどの効果が重なっていると2×2の色が
// 少しずつ違い、isDoubledPNGでは2倍の保存に気づけないので、大きさで確かめる。
func TestBackgroundsAreSavedAtOriginalSize(t *testing.T) {
	var paths []string
	for _, pattern := range []string{"assets/images/battle/bg/*.png", "assets/images/backgrounds/*.png"} {
		found, err := fs.Glob(embeddedAssets, pattern)
		if err != nil || len(found) == 0 {
			t.Fatalf("%s: 背景が見つからない(%v)", pattern, err)
		}
		paths = append(paths, found...)
	}
	for _, p := range paths {
		cfg := pngConfig(t, p)
		if w, h := gameWidth/pixelArtScale, gameHeight/pixelArtScale; cfg.Width != w || cfg.Height != h {
			t.Errorf("%s は%d×%dです。背景は等倍の%d×%dで保存してください(ゲームが%d倍に描きます)", p, cfg.Width, cfg.Height, w, h, pixelArtScale)
		}
	}
}

// 宝箱とブロック類・鍵の壁は等倍で保存する。べた塗りの絵はisDoubledPNGが等倍でも2倍と
// 見まちがえるので、大きさで確かめる。
func TestFieldObjectsAreSavedAtOriginalSize(t *testing.T) {
	const cell = mapFileTileSize
	for _, c := range []struct {
		name string
		w, h int
	}{
		{"chest", chestFrameW * 2, chestFrameH},
		{"key_chest", chestFrameW * 2, chestFrameH},
		{"push_block", cell, cell},
		{"push_block_spot", cell, cell},
		{"block_door", cell, cell},
		{"locked_wall", 4 * cell * lockedWallFrameCount, 4 * cell},
	} {
		p := "assets/images/field/objects/" + c.name + ".png"
		cfg := pngConfig(t, p)
		if cfg.Width != c.w || cfg.Height != c.h {
			t.Errorf("%s は%d×%dです。等倍の%d×%dで保存してください(ゲームが拡大して描きます)", p, cfg.Width, cfg.Height, c.w, c.h)
		}
	}
}

// 能力の上げ下げのアイコンと、戦闘の名前の下の線・自分の番の光は、拡大も縮小もせずに
// 描くので、画面に出す大きさで保存する。大きさが違うと、隣の人にかかったりずれたりする。
func TestBattleStatusImagesAreSavedAtScreenSize(t *testing.T) {
	for _, c := range []struct {
		pattern     string
		count, w, h int
	}{
		{"stat_icons/stat_*.png", int(statKindCount) * 2, statIconW, statIconH},
		{"ui/name_normal.png", 1, 120, 15},
		{"ui/name_dead.png", 1, 120, 15},
		{"ui/name_myturn.png", 1, 160, 150},
	} {
		paths, err := fs.Glob(embeddedAssets, "assets/images/battle/"+c.pattern)
		if err != nil || len(paths) != c.count {
			t.Fatalf("%s: 画像が%d枚、want %d(%v)", c.pattern, len(paths), c.count, err)
		}
		for _, p := range paths {
			cfg := pngConfig(t, p)
			if cfg.Width != c.w || cfg.Height != c.h {
				t.Errorf("%s は%d×%dです。画面に出す大きさの%d×%dで保存してください(ゲームはそのままの大きさで描きます)", p, cfg.Width, cfg.Height, c.w, c.h)
			}
		}
	}
}

// pngConfig はpng画像の大きさなどを読む。
func pngConfig(t *testing.T, p string) image.Config {
	t.Helper()
	data, err := embeddedAssets.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return cfg
}

// isDoubledPNG は、画像のどの2×2ピクセルも同じ色か(=2倍に拡大した絵か)を返す。
func isDoubledPNG(t *testing.T, name string, data []byte) bool {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	b := img.Bounds()
	if b.Dx()%2 != 0 || b.Dy()%2 != 0 {
		return false
	}
	at := func(x, y int) color.RGBA {
		return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
	}
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			c := at(x, y)
			if at(x+1, y) != c || at(x, y+1) != c || at(x+1, y+1) != c {
				return false
			}
		}
	}
	return true
}

// 雑魚もボスも2倍で描き、能力の上げ下げのアイコンは拡大した絵の下の真ん中に出す。
func TestEnemyImageScale(t *testing.T) {
	const scale = pixelArtScale
	for _, evType := range []string{"enemy", "boss_1", "boss_4"} {
		img := ebiten.NewImage(20, 30)
		// テスト中は画像のピクセルを読めないので、見えている範囲(絵の全体)を先に入れておく。
		enemyInkCache[img] = img.Bounds()
		t.Cleanup(func() { delete(enemyInkCache, img) })
		s := &BattleScene{enemyType: evType, enemies: []EnemyUnit{{Image: img}}}
		x, y, w, h := s.enemyDrawRect(0)
		if w != 20*scale || h != 30*scale {
			t.Errorf("%s: 描く大きさ %v×%v、want %v×%v", evType, w, h, 20*scale, 30*scale)
		}
		if ink := s.enemyInkRect(0); ink != (tapRect{x: x, y: y, w: w, h: h}) {
			t.Errorf("%s: 見えている範囲%vが、描く範囲(%v, %v, %v, %v)と違う", evType, ink, x, y, w, h)
		}
		if iconX, iconY := s.enemyStatIconPos(0, 1); iconY < y+h || iconX+statIconW/2 != x+w/2 {
			t.Errorf("%s: アイコン(%v, %v)が敵の足元%vの下の真ん中にない", evType, iconX, iconY, y+h)
		}
	}
}

// フィールドのボスは2倍で描き、置いた四角の横の真ん中に立って、足元が四角の下にそろう。
func TestFieldBossStandsOnItsRect(t *testing.T) {
	for _, c := range []struct{ w, h, wantX, wantY float64 }{{32, 32, 100, 168}, {64, 64, 116, 200}} {
		obj := TiledObject{X: 100, Y: 200, Width: c.w, Height: c.h}
		if x, y := standingTopLeft(obj, 16, 32); x != c.wantX || y != c.wantY {
			t.Errorf("四角%v×%v: 左上(%v, %v)、want (%v, %v)", c.w, c.h, x, y, c.wantX, c.wantY)
		}
	}
}

// 敵の横の位置は絵の真ん中で決まり、絵の大きさが違っても変わらない。
func TestEnemiesAreCenteredHorizontally(t *testing.T) {
	small, large := ebiten.NewImage(20, 30), ebiten.NewImage(80, 60)
	for _, img := range []*ebiten.Image{small, large} {
		boss := &BattleScene{enemyType: "boss_1", enemies: []EnemyUnit{{Image: img}}}
		if x, _ := boss.enemyCenter(0); x != enemyCenterRefX {
			t.Errorf("ボスの真ん中%v、want %v", x, enemyCenterRefX)
		}
		lone := &BattleScene{enemyType: "enemy", enemies: []EnemyUnit{{Image: img}}}
		if x, _ := lone.enemyCenter(0); x != enemyCenterRefX {
			t.Errorf("1体だけの雑魚の真ん中%v、want %v", x, enemyCenterRefX)
		}
		s := &BattleScene{enemyType: "enemy", enemies: []EnemyUnit{{Image: img}, {Image: img}}}
		for slot, want := range []float64{enemyCenterRefX + enemyZigzagSpacingX, enemyCenterRefX - enemyZigzagSpacingX} {
			if x, _ := s.enemyCenter(slot); x != want {
				t.Errorf("雑魚%d体目の真ん中%v、want %v", slot+1, x, want)
			}
		}
	}
}

// 雑魚の絵は、マップで一度に出る数だけ並べても、行動順のアイコンにかからず、上の敵の
// 足元のアイコンが下の敵にかからず、「全体」の箱が前に出た味方にかからない大きさにする。
// まだマップに出していない敵は、1体のときだけ確かめる。
func TestEnemyImagesFitBattleLayout(t *testing.T) {
	loadAllMaps(t)
	most := map[string]int{}
	for _, e := range EnemyDatabase {
		most[e.Name] = 1
	}
	for _, z := range findBalanceZones() {
		for _, name := range z.Names {
			most[name] = max(most[name], z.Max)
		}
	}
	for name, count := range most {
		cfg := pngConfig(t, "assets/images/battle/enemies/"+name+".png")
		if n, problem := enemySizeProblem(cfg.Width, cfg.Height, count); problem != "" {
			t.Errorf("%s.png(%d×%d)は大きすぎます。%d体出ると、%s(大きさの目安は docs/作業の手順.md)", name, cfg.Width, cfg.Height, n, problem)
		}
	}
}

// 手順書に書いた大きさの目安は、並べて確かめても収まる。
func TestEnemySizeGuideFits(t *testing.T) {
	for _, c := range []struct{ w, h, count int }{{80, 100, 1}, {60, 90, 2}, {60, 52, maxEnemies}} {
		if n, problem := enemySizeProblem(c.w, c.h, c.count); problem != "" {
			t.Errorf("%d×%dの敵が%d体出ると、%s", c.w, c.h, n, problem)
		}
	}
	if _, problem := enemySizeProblem(60, 53, maxEnemies); problem == "" {
		t.Error("高さ53の敵が4体でも収まる(手順書の目安が古い)")
	}
}

// ボスの絵は、行動順のアイコンにかからず、攻撃で前に出ても味方にかからない大きさにする。
// 手順書に書いた大きさ(144×144)も確かめる。
func TestBossImagesFitBattleLayout(t *testing.T) {
	sizes := map[string]image.Config{"手順書の大きさ": {Width: 144, Height: 144}}
	for _, n := range []string{"boss_1", "boss_2", "boss_3", "boss_4"} {
		sizes[n+".png"] = pngConfig(t, "assets/images/battle/bosses/"+n+".png")
	}
	for name, cfg := range sizes {
		s := &BattleScene{enemyType: "boss_1", enemies: []EnemyUnit{{Image: ebiten.NewImage(cfg.Width, cfg.Height)}}}
		x, y, w, _ := s.enemyDrawRect(0)
		if x < 0 || y < trackCenterY+iconSize/2 || x+w+actionStepX > partyBaseX {
			t.Errorf("%s(%d×%d)は大きすぎます(大きさの目安は docs/作業の手順.md)", name, cfg.Width, cfg.Height)
		}
	}
}

// enemySizeProblem は、w×hの雑魚を1〜maxCount体並べたとき、最初に収まらなくなる数と
// 困ること。収まるなら空。
func enemySizeProblem(w, h, maxCount int) (count int, problem string) {
	img := ebiten.NewImage(w, h)
	defer img.Deallocate()
	for n := 1; n <= maxCount; n++ {
		s := &BattleScene{enemyType: "enemy"}
		for range n {
			s.enemies = append(s.enemies, EnemyUnit{Image: img})
		}
		for i := range n {
			x, y, ew, eh := s.enemyDrawRect(i)
			if y < trackCenterY+iconSize/2 {
				return n, "行動順のアイコンにかかります"
			}
			if n > 1 && x+ew+allTargetGapX+allTargetRowW > partyBaseX-actionStepX {
				return n, "「全体」の箱が味方にかかります"
			}
			iconW := float64(statKindCount) * statIconW
			icons := tapRect{x: x + ew/2 - iconW/2, y: y + eh + enemyStatIconGap, w: iconW, h: statIconH}
			for j := range n {
				ox, oy, ow, oh := s.enemyDrawRect(j)
				if j != i && tapRectsOverlap(icons, tapRect{x: ox, y: oy, w: ow, h: oh}) {
					return n, "上の敵の能力アイコンが下の敵にかかります"
				}
			}
		}
	}
	return 0, ""
}
