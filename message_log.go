package main

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	logColumnWidth  = 640.0
	logBottomMargin = 12.0

	logEntryGap  = 35.0
	logTextLineH = 20.0

	logImageStartX = 200.0
	logImageStartY = 30.0

	logNameOffsetX = 190.0
	logNameOffsetY = 4.0
	logTextOffsetX = 180.0
	logTextOffsetY = 30.0

	logVisibleCount    = 4
	logScrollBarGap    = 16.0
	logScrollBarMinH   = 24.0
	logScrollBarTrackH = 461.0

	logSelectPulseSpeed = 3.0
)

var logTextColor = color.RGBA{0, 0, 0, 255}

func lerpColor(a, b color.NRGBA, t float64) color.NRGBA {
	return color.NRGBA{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
		A: 255,
	}
}

func selectedLogPulseColor(elapsed float64) color.NRGBA {
	lightRed := color.NRGBA{255, 140, 140, 255}
	darkRed := color.NRGBA{190, 80, 80, 255}
	t := (math.Sin(elapsed*logSelectPulseSpeed) + 1) / 2
	return lerpColor(lightRed, darkRed, t)
}

func wrapLines(s string) []string {
	return strings.Split(s, "\n")
}

type logEntryLayout struct {
	cmd   EventCommand
	lines []string
}

func drawMessageLog(screen *ebiten.Image, game *Game, log []EventCommand, scrollOffset float64, cursorIndex int) {
	fillRect(screen, 0, 0, float64(gameWidth), float64(gameHeight), color.NRGBA{0, 0, 0, 170})

	titleFace := game.FontFace(30)
	titleOp := &text.DrawOptions{}
	titleOp.GeoM.Translate(logBottomMargin, logBottomMargin)
	titleOp.ColorScale.ScaleWithColor(uiColorText)
	text.Draw(screen, "EVENT LOG", titleFace, titleOp)

	bounds := game.LogEntryImg.Bounds()
	imgH := float64(bounds.Dy())
	imgStartX := logImageStartX
	imgStartY := logImageStartY
	if len(log) == 0 {
		return
	}

	maxTextLinesF := (imgH - logTextOffsetY) / logTextLineH
	maxTextLines := max(int(maxTextLinesF), 1)
	entries := make([]logEntryLayout, 0, len(log))
	for _, cmd := range log {
		lines := wrapLines(cmd.Text)
		if len(lines) > maxTextLines {
			lines = lines[:maxTextLines]
			last := lines[len(lines)-1]
			lines[len(lines)-1] = last + "…"
		}
		entries = append(entries, logEntryLayout{cmd: cmd, lines: lines})
	}

	maxScroll := float64(len(entries) - logVisibleCount)
	if maxScroll < 0 {
		maxScroll = 0
	}
	intScroll := math.Floor(scrollOffset)
	frac := scrollOffset - intScroll
	endIndex := len(entries) - int(intScroll)
	startIndex := endIndex - logVisibleCount
	rowPitch := imgH + logEntryGap
	imgW := float64(bounds.Dx())
	contentH := float64(logVisibleCount)*imgH + float64(logVisibleCount-1)*logEntryGap
	listRect := image.Rect(int(imgStartX), int(imgStartY), int(imgStartX+imgW), int(imgStartY+contentH))
	dst := screen.SubImage(listRect).(*ebiten.Image)

	for dispIdx := -1; dispIdx <= logVisibleCount; dispIdx++ {
		idx := startIndex + dispIdx
		if idx < 0 || idx >= len(entries) {
			continue
		}
		e := entries[idx]
		imgY := imgStartY + float64(dispIdx)*rowPitch + frac*rowPitch
		imgX := imgStartX
		isSelected := idx == cursorIndex
		imgOp := &ebiten.DrawImageOptions{}
		imgOp.GeoM.Translate(imgX, imgY)
		if isSelected {
			pulse := selectedLogPulseColor(game.TotalPlayTime)
			imgOp.ColorScale.Scale(float32(pulse.R)/255, float32(pulse.G)/255, float32(pulse.B)/255, 1)
		}
		dst.DrawImage(game.LogEntryImg, imgOp)

		speakerLabel := e.cmd.Speaker
		if speakerLabel == "" {
			speakerLabel = "・・・"
		}
		logFace := game.FontFace(16)
		nameOp := &text.DrawOptions{}
		nameOp.GeoM.Translate(imgX+logNameOffsetX, imgY+logNameOffsetY)
		nameOp.ColorScale.ScaleWithColor(logTextColor)
		text.Draw(dst, speakerLabel, logFace, nameOp)

		textX := imgX + logTextOffsetX
		textY := imgY + logTextOffsetY
		for li, line := range e.lines {
			lineOp := &text.DrawOptions{}
			lineOp.GeoM.Translate(textX, textY+float64(li)*logTextLineH)
			lineOp.ColorScale.ScaleWithColor(logTextColor)
			text.Draw(dst, line, logFace, lineOp)
		}
	}

	if maxScroll > 0 {
		barX, trackY, trackHeight, thumbH := logScrollBarGeometry(game, len(entries))
		fillRect(screen, barX, trackY, scrollBarTrackWidth, trackHeight, scrollBarTrackColor)
		thumbY := scrollBarThumbY(trackY, trackHeight, thumbH, maxScroll-scrollOffset, maxScroll)
		fillRect(screen, barX, thumbY, scrollBarCursorWidth, thumbH, scrollBarCursorColor)
	}
}

func messageLogViewport(game *Game) tapRect {
	imgH := float64(game.LogEntryImg.Bounds().Dy())
	contentHeight := float64(logVisibleCount)*imgH + float64(logVisibleCount-1)*logEntryGap
	return tapRect{
		x: logImageStartX,
		y: logImageStartY,
		w: float64(game.LogEntryImg.Bounds().Dx()),
		h: contentHeight,
	}
}

func logScrollBarGeometry(game *Game, entryCount int) (barX, trackY, trackHeight, thumbH float64) {
	imgH := float64(game.LogEntryImg.Bounds().Dy())
	colX := (float64(gameWidth) - logColumnWidth) / 2
	barX = colX + logColumnWidth + logScrollBarGap
	contentHeight := float64(logVisibleCount)*imgH + float64(logVisibleCount-1)*logEntryGap
	trackHeight = min(logScrollBarTrackH, contentHeight)
	trackY = (float64(gameHeight) - trackHeight) / 2
	if entryCount <= 0 {
		entryCount = 1
	}
	thumbH = min(trackHeight, max(logScrollBarMinH, trackHeight*(float64(logVisibleCount)/float64(entryCount))))
	return
}

func logScrollBarRect(game *Game, entryCount int) (x, y, w, h float64) {
	barX, trackY, trackHeight, _ := logScrollBarGeometry(game, entryCount)
	return barX - scrollBarTouchPad, trackY, scrollBarCursorWidth + scrollBarTouchPad*2, trackHeight
}

func hitTestLogEntries(game *Game, entryCount int, scrollOffset, tapX, tapY float64) (int, bool) {
	if entryCount == 0 {
		return -1, false
	}
	bounds := game.LogEntryImg.Bounds()
	imgW := float64(bounds.Dx())
	imgH := float64(bounds.Dy())
	rowPitch := imgH + logEntryGap
	intScroll := math.Floor(scrollOffset)
	frac := scrollOffset - intScroll
	endIndex := entryCount - int(intScroll)
	startIndex := endIndex - logVisibleCount
	p := touchPoint{tapX, tapY}
	for dispIdx := range logVisibleCount {
		idx := startIndex + dispIdx
		if idx < 0 || idx >= entryCount {
			continue
		}
		imgY := logImageStartY + float64(dispIdx)*rowPitch + frac*rowPitch
		if (tapRect{x: logImageStartX, y: imgY, w: imgW, h: imgH}).contains(p) {
			return idx, true
		}
	}
	return -1, false
}
