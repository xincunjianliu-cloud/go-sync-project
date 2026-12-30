package main

import (
	"fmt"
	"strings"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"my-rpg/internal/storysheet"
)

// シナリオのお試しモード: シナリオのスプレッドシートを直したら、取り込み
// (tools/update scenario)を待たずに、その場で会話を見て確かめるためのモード。
// スマホだけで書ける。
//
//   - Web版: 遊ぶページのURLの最後に ?test=2 を付けて開く
//   - PC版:  go run . -scenario
//
// 起動時(と「シートを読み直す」を押したとき)にシートを直接読み、取り込みと同じ決まり
// (internal/storysheet)で会話にして、本編と同じ会話の画面で流す。ゲームの会話の表は
// 変えず、フィールドも歩かないので、セーブデータには触らない。
//
// 画面は scenario_scene.go。ボタンや上の行は、戦闘のお試しモード(balance_scene.go)と
// 同じもの。

// scenarioMode はシナリオのお試しモードで起動しているか(main.goで決める)。
var scenarioMode bool

// scenarioTab はシートのタブ1つ分。
type scenarioTab struct {
	name    string
	talks   []scenarioTalk
	note    string // 気をつけること。無ければ空
	missing bool   // ゲームに出ないところがあるか(noteを赤くする)
}

// scenarioTalk は会話1つ分。同じidの「1回目」と「2回目以降」は別の会話として扱う。
type scenarioTalk struct {
	name, phase string // 会話のid(ボスのタブではボスの名前)と、1回目・撃破後など
	boss        string // ボスのタブなら、ボスの番号
	talk        BossDialogue
}

func (t scenarioTalk) label() string { return t.name + " " + t.phase }

// loadScenarioSheet はシートを読む。終わるまで待つので、goroutineで呼ぶ。まちがい
// (storysheet.Problems)があっても、正しいところは返す。
func loadScenarioSheet() ([]*storysheet.Tab, error) {
	sources, err := storysheet.ParseConfig(scenarioSheetConfig)
	if err != nil {
		return nil, err
	}
	names := storysheet.Names{Speakers: map[string]string{}, Enemies: builtinEnemyNames}
	for key, name := range speakerNameMap {
		names.Speakers[name] = key
	}
	return storysheet.Load(sources, fetchSheet, names)
}

// newScenarioTab は、読んだタブを画面で使う形にする。faceは会話の本文の字。
func newScenarioTab(tab *storysheet.Tab, face text.Face) scenarioTab {
	out := scenarioTab{name: tab.Name}
	var cut []string // 会話の箱に入りきらない行
	add := func(name, phase, boss string, src *storysheet.Talk) {
		if src == nil {
			return
		}
		out.talks = append(out.talks, scenarioTalk{name, phase, boss, convertBossDialogue(src)})
		for _, c := range src.Commands {
			if c.Speaker != systemSpeaker && len(wrapMapBubbleText(c.Text, face, msgTextMaxWidth)) > msgMaxLines {
				cut = append(cut, fmt.Sprint(c.Row))
			}
		}
	}
	for _, id := range tab.IDs {
		add(id, storysheet.StoryPhases[0], "", tab.Story[id].First)
		add(id, storysheet.StoryPhases[1], "", tab.Story[id].Repeat)
	}
	if i, ok := bossIndexFromEnemyType(tab.Name); ok {
		add(BossNames[i], storysheet.BossPhases[0], fmt.Sprint(i+1), tab.Boss.Battle)
		add(BossNames[i], storysheet.BossPhases[1], fmt.Sprint(i+1), tab.Boss.Clear)
	}

	var notes []string
	if len(tab.NoID) > 0 {
		notes = append(notes, fmt.Sprintf("%d行目は上にidが無いので入りません", tab.NoID[0]))
	}
	if len(cut) > 0 {
		notes = append(notes, "2行に入りきらず、後ろが出ない行: "+strings.Join(cut, "・"))
	}
	out.missing = len(notes) > 0
	if len(tab.NPCs) > 0 {
		notes = append(notes, "立ち絵の無い名前: "+strings.Join(tab.NPCs, "・"))
	}
	out.note = strings.Join(notes, "  ")
	return out
}

// scenarioStage は、会話tを流すマップと立つところ。マップのしかけで選んであればそこ、
// まだどのマップにも無ければ、ゲームの始まるところ。
func scenarioStage(t scenarioTalk) (mapPath, spawn string, x, y float64) {
	for _, path := range allMapPaths {
		tmap, _ := peekTiledMap(path)
		for obj, p := range eventObjects(tmap.Layers) {
			if p["text"] == storyTextPrefix+t.name || t.boss != "" && p["bossid"] == t.boss {
				return path, "", obj.X, obj.Y + obj.Height
			}
		}
	}
	return startMapPath, "start_point", 0, 0
}

// withoutBattles は、戦闘とエンディングを始める代わりに、そこで始まることを文字で出す
// 会話にする。
func withoutBattles(bd BossDialogue) BossDialogue {
	var commands []EventCommand
	for _, c := range bd.Commands {
		if c.Speaker == systemSpeaker {
			if names, ok := strings.CutPrefix(c.Text, cmdStartBattlePrefix); ok {
				c = EventCommand{Text: "(ここで戦闘: " + strings.ReplaceAll(names, ",", "・") + ")"}
			} else if c.Text == cmdStartEnding {
				c = EventCommand{Text: "(ここでエンディング)"}
			}
		}
		commands = append(commands, c)
	}
	bd.Commands = commands
	return bd
}
