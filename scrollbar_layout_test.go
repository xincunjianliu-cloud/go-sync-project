package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestSaveScrollBarTrackCenteredInViewport(t *testing.T) {
	trackY := slotScrollBarTop(slotCardStartY)
	if trackY+scrollBarTrackHeight/2 != float64(gameHeight)/2 {
		t.Errorf("save scrollbar center = %.1f, want %.1f",
			trackY+scrollBarTrackHeight/2, float64(gameHeight)/2)
	}
}

func TestSaveSlotListOmitsAutoButLoadListKeepsIt(t *testing.T) {
	if got := slotIndexAtListPosition(true, 0); got != 1 {
		t.Errorf("first save slot = %d, want 1", got)
	}
	if got := slotIndexAtListPosition(true, maxSaveSlots-1); got != maxSaveSlots {
		t.Errorf("last save slot = %d, want %d", got, maxSaveSlots)
	}
	if got := slotIndexAtListPosition(false, 0); got != 0 {
		t.Errorf("first load slot = %d, want auto slot 0", got)
	}

	if got := stepSlotIndex(1, -1, true); got != 1 {
		t.Errorf("moving up from first save slot = %d, want 1", got)
	}
	if got := stepSlotIndex(maxSaveSlots, 1, true); got != maxSaveSlots {
		t.Errorf("moving down from last save slot = %d, want %d", got, maxSaveSlots)
	}
	var view scrollView
	showSlotAtOnce(&view, maxSaveSlots, true)
	if want := float64(slotListMaxScrollTop(true)); view.offset != want || view.target != want {
		t.Errorf("scroll for last save slot = %v/%v, want %v", view.offset, view.target, want)
	}

	frame := ebiten.NewImage(100, 50)
	defer frame.Deallocate()
	game := &Game{SaveThumbFrameImg: frame}
	if got, ok := hitTestSlotList(game, touchPoint{10, 10}, 0, 0, 0, true); !ok || got != 1 {
		t.Errorf("first save card tap = (%d, %t), want (1, true)", got, ok)
	}
	if got, ok := hitTestSlotList(game, touchPoint{10, 10}, 0, 0, 0, false); !ok || got != 0 {
		t.Errorf("first load card tap = (%d, %t), want auto slot (0, true)", got, ok)
	}
	if got, ok := hitTestSlotList(game, touchPoint{10, 40}, 0.5, 0, 0, true); !ok || got != 2 {
		t.Errorf("fractionally scrolled second save card tap = (%d, %t), want (2, true)", got, ok)
	}
}

func TestLogScrollBarTrackUsesConfiguredLengthAndIsCentered(t *testing.T) {
	img := ebiten.NewImage(1, 89)
	defer img.Deallocate()
	game := &Game{LogEntryImg: img}

	_, trackY, trackHeight, _ := logScrollBarGeometry(game, 12)
	if trackHeight != logScrollBarTrackH {
		t.Errorf("log scrollbar track height = %.1f, want %.1f", trackHeight, logScrollBarTrackH)
	}
	if trackY+trackHeight/2 != float64(gameHeight)/2 {
		t.Errorf("log scrollbar center = %.1f, want %.1f",
			trackY+trackHeight/2, float64(gameHeight)/2)
	}
}
