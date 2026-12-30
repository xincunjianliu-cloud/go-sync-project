package main

import (
	"iter"
	"strings"
)

// マップのしかけレイヤーに置かれたオブジェクトのtype/textから種類を
// 判定する処理をここに集約する。同じ文字列比較を複数ファイルにバラバラに
// 書くと、命名規則を変えたときに直し漏れが起きやすいため、
// 「このオブジェクトは宝箱か/壁か/レバーか」の判定はすべてここを経由する。

const (
	evTypeEvent    = "event"
	evTypeTrigger  = "trigger"
	evTypeBoss     = "boss"
	evTypeEnemy    = "enemy"
	evTypeDarkness = "darkness"

	evTextWall      = "event_wall"
	evTextLever     = "event_lever"
	evTextBlock     = "event_block"
	evTextBlockSpot = "event_blockspot"
	evTextBlockDoor = "event_blockdoor"

	chestTextPrefix    = "event_chest_"
	chestKeyTextPrefix = "event_chest_key_"
	storyTextPrefix    = "event_story_"
)

// isBlockingLayer はTiledでクラス「通れないレイヤー」にしたレイヤーか
// (読み込み時に名札 blocking=true に読み替わる)。タイルレイヤーなら描いた
// タイルが、オブジェクトレイヤーなら置いた四角・多角形が通れない。
// 当たり判定(field_update.go / field_scene.go)とミニマップの色分け
// (menu_draw_misc.go)がこれを見る。
func isBlockingLayer(layer TiledLayer) bool { return hasFlag(layer.Properties, "blocking") }

// isPassableLayer はクラス「通れるレイヤー」にしたタイルレイヤーか(名札 passable=true)。
// 描いたマスは、これより下の通れないレイヤー(水など)に関係なく通れる(passableAbove)。
func isPassableLayer(layer TiledLayer) bool {
	return layer.Type == "tilelayer" && hasFlag(layer.Properties, "passable")
}

// isEventsLayer はクラス「しかけレイヤー」にしたオブジェクトレイヤーか
// (名札 eventlayer=true)。宝箱・ドアなどのしかけはここに置いたものだけが動く。
func isEventsLayer(layer TiledLayer) bool { return hasFlag(layer.Properties, "eventlayer") }

// eventObjects はしかけレイヤーに置かれたオブジェクトを、名札(objProps)と一緒に
// 順に返す。
func eventObjects(layers []TiledLayer) iter.Seq2[TiledObject, map[string]string] {
	return func(yield func(TiledObject, map[string]string) bool) {
		for _, layer := range layers {
			if !isEventsLayer(layer) {
				continue
			}
			for _, obj := range layer.Objects {
				if !yield(obj, objProps(obj)) {
					return
				}
			}
		}
	}
}

// isPlayerLayer はクラス「主人公の高さ」にしたレイヤーか(名札 playerlayer=true)。
// 主人公はこのレイヤーの位置(重なり順)で描かれる。
func isPlayerLayer(layer TiledLayer) bool { return hasFlag(layer.Properties, "playerlayer") }

// 会話データ中の演出命令。Speakerがsystemスピーカーの行は台詞ではなく
// Textを命令として解釈する(internal/storysheetが作る文字列と対応)。
const (
	systemSpeaker    = "SYSTEM_COMMAND"
	cmdStopBGM       = "STOP_BGM"
	cmdPlayBGMPrefix = "PLAY_BGM_"
	// 後ろに画像のキーが付く。キーが空ならマップ表示に戻す。
	cmdSetBackgroundPrefix = "SET_BACKGROUND_"
	// 後ろに"boss_N"か、敵の名前(カンマ区切りで複数可)が付く。
	cmdStartBattlePrefix = "START_BATTLE_"
	// 後ろに"<位置>_<話者>"が付く(位置は0=左 1=右 2=真ん中)。その話者は
	// 次に喋るときからその位置に立つ。
	cmdSetSidePrefix = "SET_SIDE_"
	cmdStartEnding   = "START_ENDING"
)

func isKeyChestObj(p map[string]string) bool {
	return p["type"] == evTypeEvent && strings.HasPrefix(p["text"], chestKeyTextPrefix)
}

func isItemChestObj(p map[string]string) bool {
	return p["type"] == evTypeEvent && strings.HasPrefix(p["text"], chestTextPrefix) && !isKeyChestObj(p)
}

func isChestObj(p map[string]string) bool {
	return isKeyChestObj(p) || isItemChestObj(p)
}

// isWallObj は壁オブジェクト(鍵の壁・レバーの壁)か。
func isWallObj(p map[string]string) bool {
	return p["type"] == evTypeEvent && p["text"] == evTextWall
}

// isLeverControlledWallObj はレバーで開閉するタイプの壁(leverプロパティ有り)。
func isLeverControlledWallObj(p map[string]string) bool {
	return isWallObj(p) && p["lever"] != ""
}

// isLockedWallObj は鍵で開けるタイプの壁(leverプロパティ無し)。
func isLockedWallObj(p map[string]string) bool {
	return isWallObj(p) && p["lever"] == ""
}

func isLeverObj(p map[string]string) bool {
	return p["type"] == evTypeEvent && p["text"] == evTextLever
}

func isBlockObj(p map[string]string) bool {
	return p["type"] == evTypeEvent && p["text"] == evTextBlock
}

func isBlockSpotObj(p map[string]string) bool {
	return p["type"] == evTypeEvent && p["text"] == evTextBlockSpot
}

func isBlockDoorObj(p map[string]string) bool {
	return p["type"] == evTypeEvent && p["text"] == evTextBlockDoor
}
