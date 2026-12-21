package main

import "testing"

// 間の途中はメッセージ欄を出さずに止まり、秒数が過ぎると次のセリフへ進む。
func TestWaitPausesThenContinues(t *testing.T) {
	s := talkField(EventCommand{Text: "1"}, sys(cmdStopBGM), sys(cmdWaitPrefix+"1.5"), EventCommand{Text: "2"})
	s.advanceMessage()
	if sec, ok := waitSeconds(s.msgTexts[s.msgIndex]); !ok || sec != 1.5 {
		t.Fatalf("間にならない: %+v", s.msgTexts[s.msgIndex])
	}
	if s.msgBGM != msgBGMSilent {
		t.Fatal("同じ行の曲の停止が間より先に起きていない")
	}
	for range 14 {
		s.Update(0.1)
	}
	if _, ok := waitSeconds(s.msgTexts[s.msgIndex]); !ok {
		t.Fatal("1.5秒たつ前に間が終わった")
	}
	s.Update(0.1)
	if !s.isMsgActive || s.msgTexts[s.msgIndex].Text != "2" {
		t.Fatalf("間の後に次のセリフへ進まない: %d", s.msgIndex)
	}
	if s.waitElapsed != 0 {
		t.Fatal("次の間のための時間が戻っていない")
	}
}

// 会話の最後の間(余韻)が終わると会話が閉じる。
func TestWaitAtEndClosesTalk(t *testing.T) {
	s := talkField(EventCommand{Text: "1"}, sys(cmdWaitPrefix+"0.5"))
	s.advanceMessage()
	for range 6 {
		s.Update(0.1)
	}
	if s.isMsgActive {
		t.Fatal("最後の間の後に会話が終わらない")
	}
}

// スキップしたときは間も飛ばす。
func TestSkipPassesWait(t *testing.T) {
	s := talkField(EventCommand{Text: "1"}, sys(cmdWaitPrefix+"3"), EventCommand{Text: "2"})
	s.skipMessage()
	if s.isMsgActive {
		t.Fatal("スキップで会話が終わらない")
	}
}

func TestWaitSeconds(t *testing.T) {
	if _, ok := waitSeconds(EventCommand{Text: cmdWaitPrefix + "1"}); ok {
		t.Error("台詞の行を間とみなした")
	}
	if sec, ok := waitSeconds(sys(cmdWaitPrefix + "x")); !ok || sec != 0 {
		t.Errorf("読めない秒数は0秒の間にする: %v %v", sec, ok)
	}
}
