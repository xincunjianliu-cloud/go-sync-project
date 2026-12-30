package main

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	maxSaveSlots  = 20
	saveSlotCount = maxSaveSlots + 1 // 0番はオートセーブ

	slotCardStartX   = 300.0
	slotCardStartY   = 55.0
	slotsPerPageView = 4

	slotNumOffsetX = 53.0
	slotNumSize    = 30.0
	slotAutoSize   = 24.0

	slotThumbOffsetX = 323.5
	slotThumbW       = 113.0
	slotThumbH       = slotThumbW * 9 / 16

	slotTextOffsetX  = 95.0
	slotTextStartY   = 18.0
	slotTextLineGap  = 27.0
	slotTextFontSize = 20.0
	slotTextThumbGap = 20.0

	slotScrollBarOffsetX = 500.0 // 枠の左端から
	slotScrollBarH       = 456.0
	slotScrollBarThumbH  = 129.0
)

// slotList はセーブ枠の一覧。メニュー・タイトル・エンディングの、セーブと
// ロードの画面で使う。
type slotList struct {
	saveMode bool    // セーブするとき。オートセーブの枠は出さない
	x        float64 // 枠の左端
	dragLeft float64 // 指でスクロールできる範囲の左端

	index  int // 選んでいる枠の番号
	scroll scrollView
	data   [saveSlotCount]*SaveData
	thumbs [saveSlotCount]*ebiten.Image
}

// openInMenu はメニューの右側に、openFullScreen は画面の真ん中に、一覧を開く。
func (l *slotList) openInMenu(g *Game, saveMode bool) {
	l.open(g, saveMode, slotCardStartX, menuFrameDividerX)
}

func (l *slotList) openFullScreen(g *Game, saveMode bool) {
	l.open(g, saveMode, slotCardStartX-80, 0)
}

func (l *slotList) open(g *Game, saveMode bool, x, dragLeft float64) {
	*l = slotList{saveMode: saveMode, x: x, dragLeft: dragLeft}
	l.index = l.first()
	l.load(g)
	l.ignoreHeldTouch()
}

// load は枠全部の中身と画像を読む。
func (l *slotList) load(g *Game) {
	for i := range saveSlotCount {
		l.data[i], _ = LoadGame(i)
		g.loadThumb(i, func(img *ebiten.Image) { l.thumbs[i] = img })
	}
}

// ignoreHeldTouch は、今触っている指を離すまで、その指で一覧を動かさない。
func (l *slotList) ignoreHeldTouch() {
	l.scroll.list = dragScrollState{suppressUntilRelease: true}
}

// selected は選んでいる枠の中身。空の枠ならnil。
func (l *slotList) selected() *SaveData { return l.data[l.index] }

// first は一番上の枠の番号、count は枠の数。
func (l *slotList) first() int {
	if l.saveMode {
		return 1
	}
	return 0
}

func (l *slotList) count() int { return saveSlotCount - l.first() }

func (l *slotList) maxScroll() float64 { return float64(l.count() - slotsPerPageView) }

// jumpToIndex は、選んでいる枠が見える所まで一度でスクロールさせる。
func (l *slotList) jumpToIndex() {
	l.scroll.showRow(l.index-l.first(), slotsPerPageView, l.count())
	l.scroll.jumpTo(l.scroll.target)
}

func (l *slotList) scrollBar() scrollBar {
	return scrollBar{x: l.x + slotScrollBarOffsetX, y: (gameHeight - slotScrollBarH) / 2, h: slotScrollBarH, thumbH: slotScrollBarThumbH}
}

// viewport は枠を並べる範囲、cardH は枠1つの高さ。
func (l *slotList) viewport(g *Game) (view tapRect, cardH float64) {
	b := g.SaveThumbFrameImg.Bounds()
	cardH = float64(b.Dy())
	return tapRect{x: l.x, y: slotCardStartY, w: float64(b.Dx()), h: cardH * slotsPerPageView}, cardH
}

// update は一覧の操作。決定したらtrueを返す。
// キーで選んで決定キー、またはスロットを1回タップで決まる。
func (l *slotList) update(dt float64, g *Game) bool {
	moveTo := func(next int) {
		if next != l.index {
			l.index = next
			g.Audio.PlaySEByKey("cursor")
		}
		l.scroll.showRow(next-l.first(), slotsPerPageView, l.count())
	}
	if step := menuStepY(); step != 0 {
		moveTo(l.first() + stepListIndex(l.index-l.first(), step, l.count()))
	}

	view, cardH := l.viewport(g)
	bar := l.scrollBar()
	result := l.scroll.update(dt, scrollArea{
		maxOffset: l.maxScroll(),
		unitPx:    cardH,
		wheel:     view,
		drag:      tapRect{x: l.dragLeft, y: view.y, w: bar.hitbox().x - l.dragLeft, h: view.h},
		bar:       bar,
	})
	if result.moved {
		l.index = l.first() + l.scroll.visibleRow(l.index-l.first(), slotsPerPageView, l.count())
	}
	if result.busy {
		return false
	}
	if result.tapped {
		if tapped, ok := l.hitTest(g, result.tap); ok {
			moveTo(tapped)
			return true
		}
	}
	return isConfirmKeyPressed()
}

// hitTest は、tapの所にある枠の番号。
func (l *slotList) hitTest(g *Game, tap touchPoint) (int, bool) {
	view, cardH := l.viewport(g)
	row := int((tap.y-view.y)/cardH + l.scroll.offset)
	return l.first() + row, view.contains(tap) && row < l.count()
}

func (l *slotList) draw(screen *ebiten.Image, g *Game) {
	view, cardH := l.viewport(g)
	dst := clipRows(screen, view.y, view.y+view.h)
	face := g.FontFace(slotTextFontSize)
	for row := int(l.scroll.offset); row < min(int(l.scroll.offset)+slotsPerPageView+1, l.count()); row++ {
		i := l.first() + row
		y := view.y + (float64(row)-l.scroll.offset)*cardH
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(l.x, y)
		dst.DrawImage(g.SaveThumbFrameImg, op)
		if i == l.index {
			dst.DrawImage(g.SaveThumbFrameSelImg, op)
		}

		label, size := fmt.Sprintf("%02d", i), slotNumSize
		if i == 0 {
			label, size = "AUTO", slotAutoSize
		}
		drawTextAligned(dst, label, g.FontFace(size), l.x+slotNumOffsetX, y+cardH/2, uiColorText, text.AlignCenter, text.AlignCenter)

		thumbX := l.x + slotThumbOffsetX
		if l.thumbs[i] != nil {
			drawImageFit(dst, l.thumbs[i], tapRect{x: thumbX, y: y + (cardH-slotThumbH)/2, w: slotThumbW, h: slotThumbH})
		}
		if d := l.data[i]; d != nil {
			x, line1 := l.x+slotTextOffsetX, y+slotTextStartY
			line2, line3 := line1+slotTextLineGap, line1+slotTextLineGap*2
			drawText(dst, d.LocationName, face, x, line1, uiColorText)
			drawText(dst, fmt.Sprintf("Lv %d", d.PlayerLv[0]), face, x, line2, uiColorText)
			drawText(dst, d.SavedAt, face, x, line3, uiColorText)
			playTime := FormatPlayTime(d.PlayTime)
			drawText(dst, playTime, face, thumbX-slotTextThumbGap-text.Advance(playTime, face), line3, uiColorText)
		}
	}
	l.scrollBar().draw(screen, l.scroll.offset, l.maxScroll(), 1)
}

// drawImageFit は、imgの縦横比を保ったまま、rに収まる大きさで真ん中に描く。
func drawImageFit(dst, img *ebiten.Image, r tapRect) {
	w, h := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	scale := min(r.w/w, r.h/h)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(r.x+(r.w-w*scale)/2, r.y+(r.h-h*scale)/2)
	dst.DrawImage(img, op)
}
