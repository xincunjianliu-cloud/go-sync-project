package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func sys(text string) EventCommand { return EventCommand{Speaker: systemSpeaker, Text: text} }

func talkField(cmds ...EventCommand) *FieldScene {
	s := &FieldScene{game: &Game{}, mapBGM: "map.mp3"}
	s.applyDialogue(BossDialogue{Commands: cmds, Background: "bg_a", SpeakerSides: map[string]int{"A": 1}})
	s.beginMessage()
	return s
}

// 会話の途中の戦闘に勝つと、次の行から、曲・背景・立ち絵の位置もそのままに続く。
func TestTalkResumesAfterBattle(t *testing.T) {
	s := talkField(
		sys("PLAY_BGM_talk_tense"), EventCommand{Speaker: "A", Text: "来るぞ"},
		sys(cmdStartBattlePrefix+"スライム1"),
		EventCommand{Speaker: "A", Text: "勝った"},
		sys(cmdSetBackgroundPrefix), EventCommand{Text: "マップへ"},
	)
	tense, _ := resolveBGMKey("talk_tense")
	if s.currentBGM() != tense {
		t.Fatalf("曲が切り替わっていない: %q", s.currentBGM())
	}
	s.msg.UpdateCharaAnim("A", 0)
	talk := s.saveTalkAt(2)
	s.advanceMessage()
	if s.isMsgActive || !s.encounterEffectActive || s.pendingBattleStart == nil {
		t.Fatal("セリフの後に戦闘が始まらない")
	}

	after := &FieldScene{game: &Game{}, mapBGM: "map.mp3"}
	after.resumeTalk(talk)
	if !after.isMsgActive || after.msgTexts[after.msgIndex].Text != "勝った" {
		t.Fatalf("会話の続きが始まらない: %+v", after.msgTexts)
	}
	if path, _, _ := after.desiredBGM(1); path != tense || after.msgBackground != "bg_a" {
		t.Fatalf("戦闘前の曲と背景に戻らない: %q %q", path, after.msgBackground)
	}
	if after.msg.slots[1].speaker != "A" {
		t.Fatalf("立ち絵の位置が戻らない: %+v", after.msg.slots)
	}
	after.advanceMessage()
	if after.msgBackground != "" || after.msgTexts[after.msgIndex].Text != "マップへ" {
		t.Fatalf("背景をマップに戻せない: %q", after.msgBackground)
	}
	after.advanceMessage()
	if after.isMsgActive || after.currentBGM() != "map.mp3" {
		t.Fatal("会話の終わりにマップの曲へ戻らない")
	}
}

// saveTalkAt はi番目の命令で戦闘に入ったときの続きを返す(テスト用)。
func (s *FieldScene) saveTalkAt(i int) *talkResume {
	c := *s
	c.msgIndex = i
	return c.saveTalk()
}

// スキップしても戦闘は飛ばさず、済んだ戦闘をもう一度始めることもない。
func TestSkipStopsAtNextBattle(t *testing.T) {
	s := talkField(
		EventCommand{Text: "1"}, sys(cmdStopBGM), EventCommand{Text: "2"},
		sys(cmdStartBattlePrefix+"スライム1"), EventCommand{Text: "3"},
	)
	talk := s.saveTalkAt(3)
	s.skipMessage()
	if !s.encounterEffectActive || s.msgBGM != msgBGMSilent {
		t.Fatal("スキップで戦闘まで進まないか、途中の曲の指定が反映されない")
	}
	after := &FieldScene{game: &Game{}}
	after.resumeTalk(talk)
	after.skipMessage()
	if after.encounterEffectActive || after.isMsgActive {
		t.Fatal("戦闘後のスキップで会話が終わらない")
	}
}

// 続きがすぐ次の戦闘でも、続きが無くても、止まらずに進む。
func TestTalkResumeWithoutLine(t *testing.T) {
	s := &FieldScene{game: &Game{}}
	s.resumeTalk(&talkResume{texts: []EventCommand{sys(cmdStartBattlePrefix + "スライム2")}})
	s.Update(0.01)
	if !s.encounterEffectActive {
		t.Fatal("続けての戦闘が始まらない")
	}
	s = &FieldScene{game: &Game{}}
	s.resumeTalk(&talkResume{texts: []EventCommand{sys(cmdStopBGM)}})
	if s.isMsgActive {
		t.Fatal("続きの無い会話が開いた")
	}
}

func TestTalkBattleCannotBeFled(t *testing.T) {
	s := &BattleScene{game: &Game{}, enemyType: "enemy", talk: &talkResume{}}
	s.enemies = []EnemyUnit{{HP: 1, Lv: 1}}
	s.game.PlayerLv[0] = 50
	if got := s.fleeSuccessRate(); got != 0 {
		t.Fatalf("逃げられる確率が%d%%", got)
	}
	s.game.Inventory = []InventorySlot{}
	for _, def := range ItemDatabase {
		s.game.Inventory = append(s.game.Inventory, InventorySlot{ItemID: def.ID, Count: 1})
	}
	doubleEXP := false
	for _, slot := range s.battleUsableItems() {
		def, _ := GetItemDef(slot.ItemID)
		if def.GuaranteedEscape {
			t.Errorf("逃走用アイテム %s が使える", def.ID)
		}
		doubleEXP = doubleEXP || def.DoubleEXP
	}
	if !doubleEXP {
		t.Error("経験値アイテムまで使えなくなっている")
	}
}

// 会話データの戦闘に書かれた敵は、すべて実在する。
func TestDialogueBattleEnemiesExist(t *testing.T) {
	known := map[string]bool{}
	for _, e := range EnemyDatabase {
		known[e.Name] = true
	}
	for id, entry := range readStoryDialogues(filepath.ToSlash("assets/dialogues")) {
		for _, cmd := range append(append([]EventCommand{}, entry.First.Commands...), entry.Repeat.Commands...) {
			spec, ok := strings.CutPrefix(cmd.Text, cmdStartBattlePrefix)
			if cmd.Speaker != systemSpeaker || !ok || strings.HasPrefix(spec, "boss_") {
				continue
			}
			for _, name := range strings.Split(spec, ",") {
				if !known[name] {
					t.Errorf("会話 %s: 敵 %q がいない", id, name)
				}
			}
		}
	}
}
