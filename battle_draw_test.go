package main

import (
	"image"
	"image/color"
	_ "image/png"
	"math"
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func TestDamagePopRecoveryColors(t *testing.T) {
	tests := []struct {
		name string
		pop  DamagePop
		want color.RGBA
	}{
		{name: "HP recovery is green", pop: DamagePop{IsHeal: true}, want: popColorHeal},
		{name: "MP recovery is blue", pop: DamagePop{IsHeal: true, IsMP: true}, want: popColorMPHeal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := damagePopColor(tt.pop); got != tt.want {
				t.Errorf("damagePopColor(%+v) = %v, want %v", tt.pop, got, tt.want)
			}
		})
	}
}

// 「全体」の箱は、味方も敵も、その集まりの右上に置く(上端を集まりの上端に、
// 左端を集まりの右端から少し右に)。味方の箱は、パネルや右上のアイコンにかからない。
func TestAllTargetRowsTopRight(t *testing.T) {
	scene := &BattleScene{}

	allyRect := scene.allTargetRowRect()
	partyRight := partyBaseX + spriteFrameW // いちばん上の人の右端
	if allyRect.y != partyBaseY || allyRect.x != partyRight+allTargetGapX || allyRect.h != allTargetRowH {
		t.Errorf("味方の「全体」%vが、味方の右上(上端%v・右端%v)にない", allyRect, partyBaseY, partyRight)
	}
	for _, panel := range []tapRect{battleCommandGrid.panel()} {
		if allyRect.y+allyRect.h > panel.y && allyRect.x+allyRect.w > panel.x {
			t.Errorf("味方の「全体」%vがコマンドの枠%vにかかる", allyRect, panel)
		}
	}
	if allyRect.x+allyRect.w > gameWidth {
		t.Errorf("味方の「全体」%vが画面から出る", allyRect)
	}
	for i := range partySize {
		fx, fy := partyBaseX+float64(i)*partyStepX, partyBaseY+float64(i)*partyStepY
		if allyRect.x < fx+spriteFrameW && fx < allyRect.x+allyRect.w && allyRect.y < fy+spriteFrameH && fy < allyRect.y+allyRect.h {
			t.Errorf("味方の「全体」%vが%d人目の枠に重なる", allyRect, i+1)
		}
	}

	for range maxEnemies {
		scene.enemies = append(scene.enemies, EnemyUnit{Image: ebiten.NewImage(20, 30)})
	}
	enemyRect := scene.enemyAllTargetRowRect()
	right, top := 0.0, 1e9
	for i := range scene.enemies {
		x, y, w, _ := scene.enemyDrawRect(i)
		right, top = max(right, x+w), min(top, y)
	}
	if enemyRect.y != top || enemyRect.x != right+allTargetGapX || enemyRect.h != allTargetRowH {
		t.Errorf("敵の「全体」%vが、敵の右上(上端%v・右端%v)にない", enemyRect, top, right)
	}

	// 大きい敵1体でも、味方にはかからない。
	scene.enemies = []EnemyUnit{{Image: ebiten.NewImage(600, 300)}}
	if r := scene.enemyAllTargetRowRect(); r.x+r.w > partyBaseX {
		t.Errorf("大きい敵の「全体」%vが味方にかかる", r)
	}
}

// 「全体」の箱には、→キーと「全体」が箱からはみ出さずに収まる(→キーがあっても
// なくても。中身は→キーも含めたまとまりで箱の真ん中)。選択中の手は、メニューの
// 箱では箱の中の左、戦闘の箱では箱の左の外のすき間に収まる。
// 手は本物の画像(cursor_hand.png)の大きさで確かめる。
func TestAllTargetBoxContentsFit(t *testing.T) {
	g := gameWithFont(t)
	f, err := os.Open(selectCursorPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	hand, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	prev := selectCursorSrc
	setSelectCursorImage(hand)
	t.Cleanup(func() { setSelectCursorImage(prev) })

	for _, showKey := range []bool{true, false} {
		for _, c := range []struct {
			name string
			boxW float64
			size float64
			// left は描くときと同じ中身の左端、cursorX・cursorAlign は「▶」の位置と寄せ方。
			left        func(contentW float64) float64
			cursorX     func(left float64, face text.Face) float64
			cursorAlign text.Align
		}{
			{"メニュー", drawAllTargetRowBoxW, menuAllTargetLabelFontSize,
				func(w float64) float64 { return drawAllTargetRowBoxW/2 - w/2 },
				func(l float64, _ text.Face) float64 { return l - 6 }, text.AlignEnd},
		} {
			face := g.FontFace(c.size)
			contentW := allTargetContentsWidth(g, c.size, showKey)
			left := c.left(contentW)
			tipX, _, triH, ok := selectCursorAnchor(face, c.cursorX(left, face), 0, c.cursorAlign, text.AlignStart)
			if !ok {
				t.Fatal("「▶」の形が取れない")
			}
			handW := selectCursorImageForHeight(int(math.Round(triH * selectCursorHeightRatio))).Bounds().Dx()
			if m := tipX - float64(handW); m < 6 {
				t.Errorf("%sの箱(→キー%v)で、手の左の余白が%.1fしかない(箱からはみ出す)", c.name, showKey, m)
			}
			if m := c.boxW - (left + contentW); m < 6 {
				t.Errorf("%sの箱(→キー%v)で、「全体」の右の余白が%.1fしかない", c.name, showKey, m)
			}
		}

		// 戦闘の箱: 中身は左右に余白を残して収まり、選択中の手は箱の左の外、
		// 集まりとの間のすき間(allTargetGapX)のあたりに出る。
		face := g.FontFace(allTargetLabelFontSize)
		contentW := allTargetContentsWidth(g, allTargetLabelFontSize, showKey)
		if m := (allTargetRowW - contentW) / 2; m < 8 {
			t.Errorf("戦闘の箱(→キー%v)で、中身の左右の余白が%.1fしかない", showKey, m)
		}
		tipX, _, triH, ok := selectCursorAnchor(face, -allTargetHandGapX, 0, text.AlignEnd, text.AlignStart)
		if !ok {
			t.Fatal("「▶」の形が取れない")
		}
		handW := selectCursorImageForHeight(int(math.Round(triH * selectCursorHeightRatio))).Bounds().Dx()
		if tipX > -2 {
			t.Errorf("戦闘の箱の手の指先%.1fが箱(左端0)にかかる", tipX)
		}
		// 手の左側は、集まりの絵の枠の右の透明な余白に少しかかってよい。
		if left := tipX - float64(handW); left < -allTargetGapX-12 {
			t.Errorf("戦闘の箱の手(左端%.1f)が、すき間(%v)から大きくはみ出して集まりにかかる", left, -allTargetGapX)
		}
	}
}

// 「全体」の枠には、文字が上下に余白を残して収まる。
func TestAllTargetLabelFits(t *testing.T) {
	face := gameWithFont(t).FontFace(allTargetLabelFontSize)
	top, bottom, _ := glyphsInkY(text.AppendGlyphs(nil, "全体", face, nil))
	if margin := (allTargetRowH - (bottom - top)) / 2; margin < 6 {
		t.Errorf("「全体」の上下の余白が%.1fしかない", margin)
	}
}

// 敵の縦の並びは味方と同じ間隔。4体なら、敵の足元が味方4人の足元と
// 上からそれぞれ同じ高さになる。3体以下は、その4段の真ん中に寄せる。
func TestEnemyRowsMatchParty(t *testing.T) {
	scene := &BattleScene{}
	for range maxEnemies {
		scene.enemies = append(scene.enemies, EnemyUnit{Image: ebiten.NewImage(20, 30)})
	}
	for i := range maxEnemies {
		_, y, _, h := scene.enemyDrawRect(i)
		if want := partyBaseY + float64(i)*partyStepY + spriteFrameH; y+h != want {
			t.Errorf("4体の%d体目の足元%v、want 味方%d人目の足元%v", i+1, y+h, i+1, want)
		}
	}
	scene.enemies = scene.enemies[:2]
	_, y0, _, h0 := scene.enemyDrawRect(0)
	_, y1, _, h1 := scene.enemyDrawRect(1)
	if mid := partyBaseY + 1.5*partyStepY + spriteFrameH; (y0+h0+y1+h1)/2 != mid || (y1+h1)-(y0+h0) != partyStepY {
		t.Errorf("2体の足元%v・%vが、4段の真ん中%vに味方の間隔で寄っていない", y0+h0, y1+h1, mid)
	}
}

// メニューの「全快」は、名前の左のHキーも含めたまとまりで箱の真ん中に置き、
// 箱の左右に余白が残る。
func TestAutoHealKeyInsideBox(t *testing.T) {
	g := gameWithFont(t)
	w := keyedLabelWidth(g, "H", ctrlLabelFontSize, "全快", menuAllTargetLabelFontSize, true)
	if m := (drawAllTargetRowBoxW - w) / 2; m < 20 {
		t.Errorf("「H 全快」(幅%.1f)の左右の余白が%.1fしかない", w, m)
	}
	keyW, _ := keyCapSize(g, "H", ctrlLabelFontSize)
	if w <= keyW+keyLabelGapX {
		t.Errorf("PCで「全快」の幅%.1fにHキー(幅%.1f)が入っていない", w, keyW)
	}
}
