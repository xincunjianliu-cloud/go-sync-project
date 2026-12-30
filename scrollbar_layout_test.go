package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestSaveScrollBarCenteredOnScreen(t *testing.T) {
	bar := (&slotList{}).scrollBar()
	if center := bar.y + bar.h/2; center != gameHeight/2 {
		t.Errorf("save scrollbar center = %.1f, want %d", center, gameHeight/2)
	}
}

func TestSaveSlotListOmitsAutoButLoadListKeepsIt(t *testing.T) {
	save, load := &slotList{saveMode: true}, &slotList{}
	if save.first() != 1 || save.count() != maxSaveSlots {
		t.Errorf("save list = %d slots from %d, want %d from 1", save.count(), save.first(), maxSaveSlots)
	}
	if load.first() != 0 || load.count() != saveSlotCount {
		t.Errorf("load list = %d slots from %d, want %d from 0 (auto)", load.count(), load.first(), saveSlotCount)
	}
	save.index = maxSaveSlots
	save.jumpToIndex()
	if want := save.maxScroll(); save.scroll.offset != want {
		t.Errorf("scroll for last save slot = %v, want %v", save.scroll.offset, want)
	}
	save.scroll.jumpTo(0)

	frame := ebiten.NewImage(100, 50)
	defer frame.Deallocate()
	game := &Game{SaveThumbFrameImg: frame}
	top := touchPoint{10, slotCardStartY + 10}
	if got, ok := save.hitTest(game, top); !ok || got != 1 {
		t.Errorf("first save card tap = (%d, %t), want (1, true)", got, ok)
	}
	if got, ok := load.hitTest(game, top); !ok || got != 0 {
		t.Errorf("first load card tap = (%d, %t), want auto slot (0, true)", got, ok)
	}
	save.scroll.jumpTo(0.5)
	if got, ok := save.hitTest(game, touchPoint{10, slotCardStartY + 40}); !ok || got != 2 {
		t.Errorf("fractionally scrolled second save card tap = (%d, %t), want (2, true)", got, ok)
	}
}

// ログのスクロールバーは、一覧と同じ高さで画面の縦の真ん中にある。
func TestLogScrollBarTrackMatchesListAndIsCentered(t *testing.T) {
	img := ebiten.NewImage(1, 89)
	defer img.Deallocate()
	game := &Game{LogEntryImg: img}

	track := logScrollBar(game, 12)
	if track.h != 461 {
		t.Errorf("log scrollbar track height = %.1f, want 461", track.h)
	}
	if center := track.y + track.h/2; center != gameHeight/2 {
		t.Errorf("log scrollbar center = %.1f, want %d", center, gameHeight/2)
	}
}
