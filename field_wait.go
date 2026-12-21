package main

import (
	"strconv"
	"strings"
)

// 会話の途中に置く「間」。メッセージ欄を消して、決めた秒数だけ何もしない。
// 最後のセリフの前の溜めなどに使う。短いので飛ばせない(タイトルコールと同じ)。

// cmdWaitPrefix の後ろが秒数("1.5"など)。tools/dialoguegen の waitPrefix と同じ。
const cmdWaitPrefix = "WAIT_"

// waitSeconds はcmdが間の命令なら、その秒数を返す。
func waitSeconds(cmd EventCommand) (float64, bool) {
	if cmd.Speaker != systemSpeaker {
		return 0, false
	}
	spec, ok := strings.CutPrefix(cmd.Text, cmdWaitPrefix)
	if !ok {
		return 0, false
	}
	sec, err := strconv.ParseFloat(spec, 64)
	if err != nil || sec < 0 {
		return 0, true // 読めない秒数は間を置かずに進む
	}
	return sec, true
}

// updateWait は現在の行が間なら時間を進めてtrueを返す。置き終わったら
// 会話の続きへ進む。
func (s *FieldScene) updateWait(dt float64) (Scene, bool) {
	sec, ok := waitSeconds(s.msgTexts[s.msgIndex])
	if !ok {
		return nil, false
	}
	s.waitElapsed += dt
	if s.waitElapsed < sec {
		return s, true
	}
	s.waitElapsed = 0
	s.msgIndex++
	return s.continueMessage(false), true
}
