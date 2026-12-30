package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"

	"my-rpg/internal/storysheet"
)

type EventCommand struct {
	Speaker    string
	Text       string
	Expression int
}

type BossDialogue struct {
	Commands []EventCommand
	// SpeechBubble はマップ上の直接入力テキストをフィールドの主人公の
	// 右上に吹き出しで表示するかどうか。
	SpeechBubble bool
	// SpeakerSides is an optional "who stands on which side" hint
	// (0=left, 1=right, 2=center). A speaker with no entry here is placed
	// automatically (see MessageSystem.UpdateCharaAnim).
	SpeakerSides map[string]int
	// Background is an optional image key (assets/images/backgrounds/<key>.png)
	// drawn full-screen in place of the map while this dialogue plays
	// (e.g. for an opening/visual-novel-style scene). Empty means "just
	// show the map as usual".
	Background string
}

var bossBattleDialogues = map[int]BossDialogue{}
var bossClearDialogues = map[int]BossDialogue{}

// storyDialogueEntry は1つの会話イベントの初回セリフと2回目以降セリフを
// 1つのJSONオブジェクトにまとめたもの(assets/dialogues/story)。Repeatは任意で、
// 省略された場合はFirstがそのまま繰り返される。
type storyDialogueEntry struct {
	First  BossDialogue
	Repeat BossDialogue
}

var storyDialogues = map[string]storyDialogueEntry{}

var speakerNameMap = buildSpeakerNameMap()

func buildSpeakerNameMap() map[string]string {
	m := make(map[string]string, len(BossNames)+len(PlayerNames))
	for i, name := range BossNames {
		m[fmt.Sprintf("boss%d", i+1)] = name
	}
	for i, name := range PlayerNames {
		m[fmt.Sprintf("player%d", i+1)] = name
	}
	return m
}

// resolveSpeaker はJSON上の話者キーを表示名に変換する。"player1"/"boss1"の
// ようなキーは既知の名前に変換し、それ以外の文字列はNPCの表示名として
// そのまま使う(NPCを増やすたびにGoコード側の対応表を増やす必要がないため)。
func resolveSpeaker(key string) string {
	if name, ok := speakerNameMap[key]; ok {
		return name
	}
	return key
}

// convertBossDialogue は会話ファイルの1つの会話を、ゲームで使う形にする。
// 文章の無い行は除く。
func convertBossDialogue(src *storysheet.Talk) BossDialogue {
	if src == nil {
		return BossDialogue{}
	}

	commands := make([]EventCommand, 0, len(src.Commands))
	for _, c := range src.Commands {
		if c.Text == "" {
			continue
		}
		commands = append(commands, EventCommand{
			Speaker:    resolveSpeaker(c.Speaker),
			Text:       c.Text,
			Expression: c.Expression,
		})
	}

	sides := make(map[string]int, len(src.SpeakerSlots))
	for key, side := range src.SpeakerSlots {
		sides[resolveSpeaker(key)] = side
	}

	return BossDialogue{Commands: commands, SpeakerSides: sides, Background: src.Background}
}

func LoadDialogues(dir string) {
	// Web版は1ファイルずつfetchすると往復時間が積み重なるので、先にまとめて並列取得する。
	bossFiles := make([]string, bossCount)
	for i := range bossFiles {
		bossFiles[i] = path.Join(dir, fmt.Sprintf("boss_%d.json", i+1))
	}
	prefetchAssetBytes(append(bossFiles, path.Join(dir, "story", "_index.json")))

	for i, filePath := range bossFiles {
		data, err := loadAssetBytesCached(filePath)
		if err != nil {
			continue
		}

		var fileJSON storysheet.BossEntry
		if err := json.Unmarshal(data, &fileJSON); err != nil {
			continue
		}

		bossBattleDialogues[i+1] = convertBossDialogue(fileJSON.Battle)
		bossClearDialogues[i+1] = convertBossDialogue(fileJSON.Clear)
	}

	loadStoryDialogues(dir)
}

// loadStoryDialogues はassets/dialogues/story/以下の会話ファイルを読み込む。
// 1ファイルに全イベントをまとめず複数ファイルに分けているのは、
// どこか1箇所のJSON構文ミスがそのファイルだけに影響を留め、他の会話まで
// 巻き添えで読み込み不能にしないため。どのファイルを読むかは
// story/_index.json(ファイル名の配列)で管理する。web版はディレクトリの
// 一覧取得ができない(静的ファイルとしてfetchするだけ)ため、ネイティブ版と
// 挙動を揃えるためにあえてこの一覧ファイルを使っている。
func loadStoryDialogues(dir string) {
	maps.Copy(storyDialogues, readStoryDialogues(dir))
}

// readStoryDialogues は会話ファイルを読んで、新しい一覧で返す(storyDialogues は変えない)。
func readStoryDialogues(dir string) map[string]storyDialogueEntry {
	out := map[string]storyDialogueEntry{}
	storyDir := path.Join(dir, "story")
	indexPath := path.Join(storyDir, "_index.json")

	indexData, err := loadAssetBytesCached(indexPath)
	if err != nil {
		return out
	}

	var files []string
	if err := json.Unmarshal(indexData, &files); err != nil {
		return out
	}

	filePaths := make([]string, len(files))
	for i, file := range files {
		filePaths[i] = path.Join(storyDir, file)
	}
	prefetchAssetBytes(filePaths)

	for _, filePath := range filePaths {
		data, err := loadAssetBytesCached(filePath)
		if err != nil {
			continue
		}

		var fileJSON map[string]storysheet.StoryEntry
		if err := json.Unmarshal(data, &fileJSON); err != nil {
			continue
		}

		for id, entry := range fileJSON {
			out[id] = storyDialogueEntry{
				First:  convertBossDialogue(entry.First),
				Repeat: convertBossDialogue(entry.Repeat),
			}
		}
	}
	return out
}

// GetStoryDialogue は会話データのidに対応する会話を返す。repeatがtrueで
// かつそのidに"repeat"セリフが個別に用意されていればそちらを、
// 無ければ"first"(初回セリフ)をそのまま返す。
func GetStoryDialogue(id string, repeat bool) (BossDialogue, bool) {
	entry, ok := storyDialogues[id]
	if !ok {
		return BossDialogue{}, false
	}
	if repeat && len(entry.Repeat.Commands) > 0 {
		return entry.Repeat, true
	}
	return entry.First, true
}
