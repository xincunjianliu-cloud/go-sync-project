package main

import (
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// 会話の途中に入る章のタイトルコール(「第二章／水底の都」など)。画面を暗くして
// タイトルを出し、少し見せてから会話の続きに戻る。短いので飛ばせない。

// cmdTitleCallPrefix の後ろがタイトルの文字。"\n"の前が小さい上の段(第二章)、
// 後ろが大きい下の段(サブタイトル)。1行だけなら大きい段だけ出す。
const cmdTitleCallPrefix = "TITLE_CALL_"

const (
	titleCallDarkIn   = 0.3 // 画面が暗くなる
	titleCallTextIn   = 0.4 // 文字が出てくる
	titleCallHold     = 1.2 // 文字を見せる
	titleCallTextOut  = 0.4 // 文字が消える
	titleCallDarkOut  = 0.3 // 画面が明るくなる
	titleCallDuration = titleCallDarkIn + titleCallTextIn + titleCallHold + titleCallTextOut + titleCallDarkOut

	titleCallSubFontSize  = 26.0
	titleCallMainFontSize = 48.0
	titleCallLineGap      = 18.0
)

// titleCallText はcmdがタイトルコールの命令なら、その文字を返す。
func titleCallText(cmd EventCommand) (string, bool) {
	if cmd.Speaker != systemSpeaker {
		return "", false
	}
	return strings.CutPrefix(cmd.Text, cmdTitleCallPrefix)
}

// titleCallLines はタイトルを上の段(無ければ"")と下の段に分ける。
func titleCallLines(title string) (sub, main string) {
	if before, after, ok := strings.Cut(title, "\n"); ok {
		return before, after
	}
	return "", title
}

// updateTitleCall は現在の行がタイトルコールなら進めてtrueを返す。見せ終わったら
// 会話の続きへ進む。
func (s *FieldScene) updateTitleCall(dt float64) bool {
	if _, ok := titleCallText(s.msgTexts[s.msgIndex]); !ok {
		return false
	}
	prev := s.titleCallElapsed
	s.titleCallElapsed += dt
	// 暗くなりきって文字が出始めるところで効果音を鳴らす。
	if prev < titleCallDarkIn && s.titleCallElapsed >= titleCallDarkIn {
		s.game.Audio.PlaySEByKey("title_call")
	}
	// 画面が明るくなり始める前に、この行の曲と背景に切り替える。
	if lift := titleCallDuration - titleCallDarkOut; prev < lift && s.titleCallElapsed >= lift {
		title := s.msgIndex
		s.msgIndex++
		s.runStageCommands()
		s.msgIndex, s.titleCallNext = title, s.msgIndex
	}
	if s.titleCallElapsed >= titleCallDuration {
		s.titleCallElapsed = 0
		s.msgIndex = s.titleCallNext
		s.continueMessage(false)
	}
	return true
}

// titleCallAlphas は画面を覆う黒さと文字の濃さ(0〜1)を返す。
func titleCallAlphas(t float64) (dark, txt float64) {
	ramp := func(x, d float64) float64 { return min(max(x/d, 0), 1) }
	textOutStart := titleCallDarkIn + titleCallTextIn + titleCallHold
	darkOutStart := textOutStart + titleCallTextOut
	dark = ramp(t, titleCallDarkIn) - ramp(t-darkOutStart, titleCallDarkOut)
	txt = ramp(t-titleCallDarkIn, titleCallTextIn) - ramp(t-textOutStart, titleCallTextOut)
	return dark, txt
}

func (s *FieldScene) drawTitleCall(screen *ebiten.Image) {
	title, ok := titleCallText(s.msgTexts[s.msgIndex])
	if !ok {
		return
	}
	dark, txt := titleCallAlphas(s.titleCallElapsed)
	fillRect(screen, 0, 0, gameWidth, gameHeight, scaleAlpha(uiColorBlack, dark))
	if txt <= 0 {
		return
	}

	sub, main := titleCallLines(title)
	mainFace := s.game.FontFace(titleCallMainFontSize)
	_, mainH := text.Measure(main, mainFace, 0)
	drawLine := func(str string, face text.Face, y float64) {
		op := &text.DrawOptions{}
		op.GeoM.Translate((gameWidth-text.Advance(str, face))/2, y)
		op.ColorScale.ScaleWithColor(uiColorText)
		op.ColorScale.ScaleAlpha(float32(txt))
		text.Draw(screen, str, face, op)
	}
	y := (gameHeight - mainH) / 2
	if sub != "" {
		subFace := s.game.FontFace(titleCallSubFontSize)
		_, subH := text.Measure(sub, subFace, 0)
		y = (gameHeight - (mainH + subH + titleCallLineGap)) / 2
		drawLine(sub, subFace, y)
		y += subH + titleCallLineGap
	}
	drawLine(main, mainFace, y)
}
