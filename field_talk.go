package main

import (
	"slices"
	"strconv"
	"strings"
)

// 会話の途中の演出(曲・背景の切り替え)と、会話の途中で始まる戦闘から会話の
// 続きへ戻る処理。

// msgBGMSilent は会話中に曲を止めていることを表すmsgBGMの値。
const msgBGMSilent = "silent"

// currentBGM は今流すべき曲を返す(無音なら"")。会話中に切り替えていなければ
// マップの曲。
func (s *FieldScene) currentBGM() string {
	switch s.msgBGM {
	case "":
		return s.mapBGM
	case msgBGMSilent:
		return ""
	}
	return s.msgBGM
}

// isStageCommand は曲・背景・立ち位置を切り替える命令かを返す。
func isStageCommand(cmd EventCommand) bool {
	return cmd.Speaker == systemSpeaker &&
		(cmd.Text == cmdStopBGM ||
			strings.HasPrefix(cmd.Text, cmdPlayBGMPrefix) ||
			strings.HasPrefix(cmd.Text, cmdSetBackgroundPrefix) ||
			strings.HasPrefix(cmd.Text, cmdSetSidePrefix))
}

// parseSetSide は"<位置>_<話者>"を読む。話者はJSON上のキー("player1"など)。
func parseSetSide(spec string) (speaker string, side int, ok bool) {
	pos, key, found := strings.Cut(spec, "_")
	if !found || key == "" {
		return "", 0, false
	}
	side, err := strconv.Atoi(pos)
	if err != nil || side < slotLeft || side > slotCenter {
		return "", 0, false
	}
	return resolveSpeaker(key), side, true
}

// hasDialogueContent は台詞か、戦闘・エンディングの開始が1つでもあるかを返す。
func hasDialogueContent(cmds []EventCommand) bool {
	return slices.ContainsFunc(cmds, func(cmd EventCommand) bool { return !isStageCommand(cmd) })
}

// applyStageCommands は現在位置に並んでいる曲・背景の切り替えを、状態にだけ
// 反映して読み進める。曲を実際に切り替えるのはrunStageCommands。
func (s *FieldScene) applyStageCommands() {
	for s.msgIndex < len(s.msgTexts) && isStageCommand(s.msgTexts[s.msgIndex]) {
		text := s.msgTexts[s.msgIndex].Text
		if spec, ok := strings.CutPrefix(text, cmdSetSidePrefix); ok {
			if speaker, side, valid := parseSetSide(spec); valid {
				s.msg.SetSpeakerSide(speaker, side)
			}
		} else if key, ok := strings.CutPrefix(text, cmdSetBackgroundPrefix); ok {
			s.msgBackground = key
		} else if key, ok := strings.CutPrefix(text, cmdPlayBGMPrefix); ok {
			if path, found := resolveBGMKey(key); found {
				s.msgBGM = path
			}
		} else {
			s.msgBGM = msgBGMSilent
		}
		s.msgIndex++
	}
}

// runStageCommands は現在位置に並んでいる曲・背景の切り替えを行う
// (会話が終わるとマップの曲と表示に戻る)。
func (s *FieldScene) runStageCommands() {
	before := s.msgBGM
	s.applyStageCommands()
	if s.msgBGM == before {
		return
	}
	if path := s.currentBGM(); path != "" {
		s.game.Audio.FadeOutThenPlay(path, msgBGMFadeOut, msgBGMFadeIn, false)
	} else {
		s.game.Audio.FadeOutBGM(msgBGMFadeOut)
	}
}

// talkResume は会話の途中で戦闘に入るときに覚えておく、会話の続きと画面の状態。
type talkResume struct {
	texts      []EventCommand
	msg        MessageSystem // 立ち絵の位置と表情も含む
	background string
	bgm        string
	log        []EventCommand
	autoMode   bool
	// skillTutorial は、会話が終わってから出すはずだったスキル強化の説明が
	// 残っているか(1つの会話で何度も戦う場合)。
	skillTutorial bool
}

// saveTalk は今の行(戦闘開始の命令)より後ろの会話を覚える。
func (s *FieldScene) saveTalk() *talkResume {
	return &talkResume{
		texts:         s.msgTexts[min(s.msgIndex+1, len(s.msgTexts)):],
		msg:           s.msg,
		background:    s.msgBackground,
		bgm:           s.msgBGM,
		log:           s.msgLog,
		autoMode:      s.autoMode,
		skillTutorial: s.skillUpgradeTutorialActive,
	}
}

// resumeTalk は戦闘から戻ったフィールドで会話の続きを始める。続きが無ければ
// ふつうにフィールドへ戻る。曲はシーンの切り替え(desiredBGM)で流れる。
func (s *FieldScene) resumeTalk(t *talkResume) {
	s.msgLog = t.log
	s.skillUpgradeTutorialActive = s.skillUpgradeTutorialActive || t.skillTutorial
	if !hasDialogueContent(t.texts) {
		return
	}
	s.msgTexts = t.texts
	s.msgIndex = 0
	s.msg = t.msg
	s.msgBackground = t.background
	s.msgBGM = t.bgm
	s.autoMode = t.autoMode
	s.isMsgActive = true
	s.applyStageCommands()
	s.msg.Start()
}
