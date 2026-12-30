package main

import (
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	logBottomMargin = 12.0

	logEntryGap  = 35.0
	logTextLineH = 20.0

	logImageStartX = 200.0
	logImageStartY = 30.0

	// 名前は、箱の絵の上にある平行四辺形の札の左端に、高さは札の真ん中にそろえて描く。
	logNameOffsetX  = 190.0
	logNameCenterY  = 10.0
	logNameFontSize = 20.0

	logTextOffsetX  = 180.0
	logTextOffsetY  = 30.0
	logTextFontSize = 16.0
	// 箱の右端はななめで、下の行ほどせまい。3行目でもはみ出さない幅で折り返す。
	logTextMaxWidth   = 288.0
	logMaxLines       = 3
	logTextTightLineH = 17.0

	logVisibleCount = 4
	logScrollBarX   = 816.0

	logSelectPulseSpeed = 3.0
)

// selectedLogPulseColor は選んでいるログの色。明るい赤と暗い赤の間をゆっくり行き来する。
func selectedLogPulseColor(elapsed float64) color.NRGBA {
	t := (math.Sin(elapsed*logSelectPulseSpeed) + 1) / 2
	gb := uint8(lerp(140, 80, t))
	return color.NRGBA{uint8(lerp(255, 190, t)), gb, gb, 255}
}

// logEntryLines はログの箱に入るように折り返した文章。会話の改行を残すと
// logMaxLines 行をこえるときは、改行をつめて折り返し直す。
func logEntryLines(s string, face text.Face) []string {
	lines := wrapMapBubbleText(s, face, logTextMaxWidth)
	if len(lines) > logMaxLines {
		lines = wrapByWidth(strings.ReplaceAll(s, "\n", ""), face, logTextMaxWidth)
	}
	if len(lines) > logMaxLines {
		lines = lines[:logMaxLines]
		last := []rune(lines[logMaxLines-1])
		lines[logMaxLines-1] = string(last[:len(last)-1]) + "…"
	}
	return lines
}

// logLineHeight は1行の高さ。3行のときだけ、箱に入るように行の間をつめる。
func logLineHeight(lineCount int) float64 {
	if lineCount >= logMaxLines {
		return logTextTightLineH
	}
	return logTextLineH
}

// messageLogViewport はログの箱を並べる範囲。
func messageLogViewport(game *Game) tapRect {
	b := game.LogEntryImg.Bounds()
	return tapRect{
		x: logImageStartX,
		y: logImageStartY,
		w: float64(b.Dx()),
		h: float64(logVisibleCount*b.Dy()) + (logVisibleCount-1)*logEntryGap,
	}
}

// logEntryRect は、count個のログをいちばん下からscroll行だけ上へスクロールしたときの、
// idx番目の箱。
func logEntryRect(game *Game, count, idx int, scroll float64) tapRect {
	b := game.LogEntryImg.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	row := float64(idx-(count-logVisibleCount)) + scroll
	return tapRect{x: logImageStartX, y: logImageStartY + row*(h+logEntryGap), w: w, h: h}
}

func drawMessageLog(screen *ebiten.Image, game *Game, log []EventCommand, scroll float64, cursorIndex int) {
	fillRect(screen, 0, 0, gameWidth, gameHeight, uiColorVeil)
	drawText(screen, "EVENT LOG", game.FontFace(30), logBottomMargin, logBottomMargin, uiColorText)

	view := messageLogViewport(game)
	dst := clipRows(screen, view.y, view.y+view.h)
	nameFace, textFace := game.FontFace(logNameFontSize), game.FontFace(logTextFontSize)
	for i, cmd := range log {
		r := logEntryRect(game, len(log), i, scroll)
		if r.y+r.h <= view.y || r.y >= view.y+view.h {
			continue
		}
		imgOp := &ebiten.DrawImageOptions{}
		imgOp.GeoM.Translate(r.x, r.y)
		if i == cursorIndex {
			imgOp.ColorScale.ScaleWithColor(selectedLogPulseColor(game.TotalPlayTime))
		}
		dst.DrawImage(game.LogEntryImg, imgOp)

		speaker := cmd.Speaker
		if speaker == "" {
			speaker = "・・・"
		}
		drawTextAligned(dst, speaker, nameFace, r.x+logNameOffsetX, r.y+logNameCenterY, uiColorBlack, text.AlignStart, text.AlignCenter)

		lines := logEntryLines(cmd.Text, textFace)
		for li, line := range lines {
			drawText(dst, line, textFace, r.x+logTextOffsetX, r.y+logTextOffsetY+float64(li)*logLineHeight(len(lines)), uiColorBlack)
		}
	}

	maxScroll := float64(len(log) - logVisibleCount)
	logScrollBar(game, len(log)).draw(screen, maxScroll-scroll, maxScroll, 1)
}

// logScrollBar はログのスクロールバー。全部見えていれば空。
func logScrollBar(game *Game, entryCount int) scrollBar {
	if entryCount <= logVisibleCount {
		return scrollBar{}
	}
	h := messageLogViewport(game).h
	return newScrollBar(logScrollBarX, (gameHeight-h)/2, h, logVisibleCount/float64(entryCount))
}

// hitTestLogEntries はtapが当たったログの番号を返す。
func hitTestLogEntries(game *Game, entryCount int, scroll float64, tap touchPoint) (int, bool) {
	if messageLogViewport(game).contains(tap) {
		for i := range entryCount {
			if logEntryRect(game, entryCount, i, scroll).contains(tap) {
				return i, true
			}
		}
	}
	return -1, false
}
