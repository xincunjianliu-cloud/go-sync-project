package main

import (
	"image/color"
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// settleLoading は、ロード地点の真っ暗な間に、遊んでいる途中で画面が一瞬止まる元を
// 片づけておく。
func (g *Game) settleLoading() {
	if !g.warmedUp {
		g.warmedUp = true
		g.warmUpShaders()
	}
	// マップに入ったときのオートセーブ。歩き始めてからだと、スマホで一瞬止まる。
	if field, ok := g.pendingScene.(*FieldScene); ok {
		field.updateAutoSave(0)
	}
	// 読み込みで出たゴミを、遊び始める前に捨てる。
	runtime.GC()
}

// warmUpShaders は、途中で初めて使う描き方を1回ずつ使っておく。GPUのプログラムは
// 初めて使うときに作られるので、戦闘に入る演出や攻撃が当たった所で引っかかる。
func (g *Game) warmUpShaders() {
	dst := g.screenScratch()
	drawWithHitFlash(dst, whitePixel, ebiten.GeoM{}, 0.5)
	dst.DrawImage(whitePixel, &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear})

	var path vector.Path
	path.MoveTo(0, 0)
	path.QuadTo(20, 0, 20, 20)
	path.LineTo(0, 20)
	path.Close()
	fillPath(dst, &path, color.White)
	vector.StrokePath(dst, &path, &vector.StrokeOptions{Width: 2}, &vector.DrawPathOptions{AntiAlias: true})
	vector.FillPath(dst, &path, &vector.FillOptions{FillRule: vector.FillRuleEvenOdd}, &vector.DrawPathOptions{AntiAlias: true})
}
