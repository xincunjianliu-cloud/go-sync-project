package main

import "fmt"

// 屋上のカギ:ボス1〜3がひとつずつ持っていて、倒すと(撃破後の会話のあとに)
// 手に入る。3つそろうと、Tiledのクラス「屋上のドア」が通れるようになる。
//
// カギを持っているかはボスを倒したか(BossDefeatedFlags)から決めるので、
// セーブデータに別の項目は増やさない(前からのセーブでも数が合う)。

const (
	rooftopKeyName   = "屋上のカギ"
	rooftopDoorProp  = "rooftopdoor"
	rooftopDoorClass = "屋上のドア"
)

// rooftopKeyBosses は屋上のカギを持っているボスの番号。
var rooftopKeyBosses = []int{1, 2, 3}

func isRooftopKeyBoss(bossID int) bool {
	for _, b := range rooftopKeyBosses {
		if b == bossID {
			return true
		}
	}
	return false
}

// rooftopKeysOwned は手に入れた屋上のカギの数。
func rooftopKeysOwned(g *Game) int {
	n := 0
	for _, b := range rooftopKeyBosses {
		if isBossDefeated(g, b) {
			n++
		}
	}
	return n
}

func hasAllRooftopKeys(g *Game) bool { return rooftopKeysOwned(g) >= len(rooftopKeyBosses) }

func isRooftopDoorObj(p map[string]string) bool {
	b, _ := propBool(p[rooftopDoorProp])
	return b
}

// rooftopKeySubLabel はカギを手に入れたときの小さい文字。
func rooftopKeySubLabel(g *Game) string {
	if left := len(rooftopKeyBosses) - rooftopKeysOwned(g); left > 0 {
		return fmt.Sprintf("残り%d個", left)
	}
	return "全部そろった！"
}

// showRooftopKeyGet はボスの撃破後の会話が終わったところで呼ぶ。
func (s *FieldScene) showRooftopKeyGet() {
	s.openItemGetPopup(rooftopKeyName, rooftopKeySubLabel(s.game))
}

// examineLockedRooftopDoor はカギがそろう前に屋上のドアを調べたとき。
func (s *FieldScene) examineLockedRooftopDoor() {
	s.game.Audio.PlaySEByKey("error")
	left := len(rooftopKeyBosses) - rooftopKeysOwned(s.game)
	s.openCenterMessagePopup("カギがかかっている")
	s.itemGetSubLabel = fmt.Sprintf("%sがあと%d個必要なようだ", rooftopKeyName, left)
}
