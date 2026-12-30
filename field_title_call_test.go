package main

import (
	"math"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// runTitleCall はタイトルコールの時間だけ進める(途中でボタンを押しても飛ばない)。
func runTitleCall(s *FieldScene) {
	for s.isMsgActive {
		if _, ok := titleCallText(s.msgTexts[s.msgIndex]); !ok {
			return
		}
		s.Update(0.1)
	}
}

// タイトルコールを見せ終わると、暗転の間に背景を切り替えて会話の続きへ進む。
func TestTitleCallContinuesTalk(t *testing.T) {
	s := talkField(
		EventCommand{Text: "1"},
		sys(cmdTitleCallPrefix+"第二章\n水底の都"), sys(cmdSetBackgroundPrefix+"bg_b"),
		EventCommand{Text: "2"},
	)
	s.advanceMessage()
	if title, ok := titleCallText(s.msgTexts[s.msgIndex]); !ok || title != "第二章\n水底の都" {
		t.Fatalf("タイトルコールにならない: %+v", s.msgTexts[s.msgIndex])
	}
	s.Update(titleCallDuration / 2)
	if _, ok := titleCallText(s.msgTexts[s.msgIndex]); !ok || s.msgBackground != "bg_a" {
		t.Fatal("タイトルの途中で進んだか、背景が先に変わった")
	}
	// 前の場面が見えないよう、明るくなり始めるときにはもう切り替わっている。
	s.Update(titleCallDuration/2 - titleCallDarkOut + 0.01)
	if _, ok := titleCallText(s.msgTexts[s.msgIndex]); !ok || s.msgBackground != "bg_b" {
		t.Fatalf("暗い間に背景が切り替わっていない: %q", s.msgBackground)
	}
	runTitleCall(s)
	if !s.isMsgActive || s.msgTexts[s.msgIndex].Text != "2" || s.msgBackground != "bg_b" {
		t.Fatalf("会話の続きに戻らない: %d %q", s.msgIndex, s.msgBackground)
	}
	if s.titleCallElapsed != 0 {
		t.Fatal("次のタイトルコールのための時間が戻っていない")
	}
}

// 会話の最初や最後のタイトルコールも出て、最後なら会話が終わる。
func TestTitleCallAtEdges(t *testing.T) {
	s := talkField(sys(cmdTitleCallPrefix + "序章"))
	if !s.isMsgActive {
		t.Fatal("タイトルコールだけの会話が開かない")
	}
	runTitleCall(s)
	if s.isMsgActive {
		t.Fatal("最後のタイトルコールの後に会話が終わらない")
	}
}

// スキップしたときはタイトルコールも飛ばす。
func TestSkipPassesTitleCall(t *testing.T) {
	s := talkField(EventCommand{Text: "1"}, sys(cmdTitleCallPrefix+"終章"), EventCommand{Text: "2"})
	s.skipMessage()
	if s.isMsgActive {
		t.Fatal("スキップでタイトルコールに止まった")
	}
}

func TestTitleCallAlphas(t *testing.T) {
	for _, c := range []struct {
		t          float64
		dark, text float64
	}{
		{0, 0, 0},
		{titleCallDarkIn, 1, 0},
		{titleCallDarkIn + titleCallTextIn + titleCallHold/2, 1, 1},
		{titleCallDuration - titleCallDarkOut, 1, 0},
		{titleCallDuration, 0, 0},
	} {
		dark, txt := titleCallAlphas(c.t)
		if math.Abs(dark-c.dark) > 1e-9 || math.Abs(txt-c.text) > 1e-9 {
			t.Errorf("%.2f秒: 黒さ%.2f 文字%.2f, 期待 %.2f %.2f", c.t, dark, txt, c.dark, c.text)
		}
	}
}

// シートで書ける一番長いタイトル(1段18文字、storysheetのmaxTitleWidth)も
// 画面に収まる。
func TestTitleCallFits(t *testing.T) {
	g := gameWithFont(t)
	line := strings.Repeat("湖", 18)
	for _, size := range []float64{titleCallSubFontSize, titleCallMainFontSize} {
		if w := text.Advance(line, g.FontFace(size)); w > float64(gameWidth)-32 {
			t.Errorf("%v: 幅%.0fが画面に収まらない", size, w)
		}
	}
}
