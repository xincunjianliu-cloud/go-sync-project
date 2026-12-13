package main

import (
	"image/color"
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
	panelX, panelY, _, _ := battleSubPanelGeometry()
	if allyRect.y+allyRect.h > panelY && allyRect.x+allyRect.w > panelX {
		t.Errorf("味方の「全体」%vがコマンドの枠にかかる", allyRect)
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

// 「全体」の枠には、選択中の「▶」と文字が余白を残して収まる。
func TestAllTargetLabelFits(t *testing.T) {
	face := gameWithFont(t).FontFace(allTargetLabelFontSize)
	left := allTargetRowW/2 - text.Advance("全体", face)/2 - text.Advance("▶ ", face)
	if left < 8 {
		t.Errorf("「▶」の左の余白が%.1fしかない", left)
	}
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
