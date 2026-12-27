package statsheet

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	itemColumns = cols("ID", "名前", "対象", "HP回復", "MP回復", "ゲージ", "CT", "使える場所", "効果", "説明")
)

// ItemNameMaxLen はアイテムの名前の文字数の上限。戦闘の画面は、全角でこの文字数が
// 縮めずに入るように作ってある。
const ItemNameMaxLen = 10

// TargetNone はアイテムの対象の列の「選ばない」(使う人を選ばない)。
const TargetNone = "none"

// ItemTargetNames はアイテムの対象の列に書ける言葉と、その意味。
var ItemTargetNames = []struct{ Sheet, Target string }{
	{"味方1人", TargetSingle}, {"味方全員", TargetAll}, {"味方1人か全員", TargetBoth}, {"選ばない", TargetNone},
}

// ItemPlaceNames は使える場所の列に書ける言葉(フィールド・戦闘の順)。
var ItemPlaceNames = []struct {
	Sheet         string
	Field, Battle bool
}{
	{"どこでも", true, true}, {"戦闘だけ", false, true}, {"フィールドだけ", true, false},
}

// Item はアイテムのシートの1行。
type Item struct {
	ID, Name, Description string
	Target                string // TargetSingle・TargetAll・TargetBoth・TargetNone
	HealHP, HealHPPercent int
	HealMP, HealMPPercent int
	TP, CT                int
	Field, Battle         bool // フィールド・戦闘で使える

	Revive, CureDebuff, DoubleEXP, Escape bool
	CTHalf                                int // 次の行動のCTが半分になる回数
}

// Drop は敵を倒したときに手に入るアイテム1つ。Min・Max が0なら1個。
type Drop struct {
	ItemID            string
	Percent, Min, Max int
}

// GameItem はゲームに今入っているアイテム。
type GameItem struct{ ID, Name string }

var itemIDRe = regexp.MustCompile(`^[a-z0-9_]+$`)

// items はアイテムのシートを読む。gameItems のIDはセーブデータや宝箱と
// つながっているので、どれも消せない(名前は変えられる)。
func (p *parser) items(s *sheet, gameItems []GameItem) []Item {
	if s == nil {
		return nil
	}
	if len(s.rows) == 0 {
		p.add("%s: 1行もありません", s.name)
		return nil
	}
	ids, names := map[string]int{}, map[string]int{}
	out := []Item{}
	for _, r := range s.rows {
		it := Item{ID: s.get(r, "ID"), Name: s.get(r, "名前"), Description: s.get(r, "説明")}
		label := it.Name
		switch {
		case it.ID == "":
			p.add("%s %d行目: IDが空です", s.name, r.line)
		case !itemIDRe.MatchString(it.ID):
			p.add("%s %d行目: IDの「%s」は英小文字・数字・_ で書いてください(例: super_potion)", s.name, r.line, it.ID)
		case ids[it.ID] != 0:
			p.add("%s %d行目: IDの「%s」は%d行目にもあります", s.name, r.line, it.ID, ids[it.ID])
		}
		ids[it.ID] = r.line
		switch {
		case it.Name == "":
			p.add("%s %d行目: 名前が空です", s.name, r.line)
			label = it.ID
		case names[it.Name] != 0:
			p.add("%s %d行目: 名前の「%s」は%d行目にもあります", s.name, r.line, it.Name, names[it.Name])
		case strings.ContainsAny(it.Name, itemNameSeparators):
			p.add("%s %d行目: 名前の「%s」に 、 , / は使えません(ドロップでアイテムを区切る文字です)", s.name, r.line, it.Name)
		case utf8.RuneCountInString(it.Name) > ItemNameMaxLen:
			p.add("%s %d行目: 名前の「%s」は%d文字です。戦闘の画面に入るのは%d文字までです", s.name, r.line, it.Name, utf8.RuneCountInString(it.Name), ItemNameMaxLen)
		}
		names[it.Name] = r.line

		it.Target = p.itemTarget(s, r, label)
		it.HealHP, it.HealHPPercent = p.heal(s, r, "HP回復", label)
		it.HealMP, it.HealMPPercent = p.heal(s, r, "MP回復", label)
		it.TP = p.optNum(s, r, "ゲージ", label)
		it.CT = p.num(s, r, "CT", label)
		p.mpCT(s, r, label, 0, it.CT)
		it.Field, it.Battle = p.itemPlace(s, r, label)
		effects(p, s, r, label, "効果", itemEffectRules, &it)
		out = append(out, it)
	}
	for _, g := range gameItems {
		if ids[g.ID] == 0 {
			p.add("%s: IDが「%s」(今の名前: %s)の行がありません。IDはセーブデータや宝箱とつながっているので消せません(名前は変えられます)",
				s.name, g.ID, g.Name)
		}
	}
	return out
}

func (p *parser) itemTarget(s *sheet, r row, label string) string {
	cell := s.get(r, "対象")
	var names []string
	for _, t := range ItemTargetNames {
		if cell == t.Sheet {
			return t.Target
		}
		names = append(names, t.Sheet)
	}
	p.add("%s %d行目(%s): 対象の「%s」がわかりません(%s)", s.name, r.line, label, cell, strings.Join(names, " / "))
	return TargetSingle
}

func (p *parser) itemPlace(s *sheet, r row, label string) (field, battle bool) {
	cell := s.get(r, "使える場所")
	var names []string
	for _, pl := range ItemPlaceNames {
		if cell == pl.Sheet {
			return pl.Field, pl.Battle
		}
		names = append(names, pl.Sheet)
	}
	p.add("%s %d行目(%s): 使える場所の「%s」がわかりません(%s)", s.name, r.line, label, cell, strings.Join(names, " / "))
	return false, false
}

// heal は回復の列を読む。50 なら50回復、25% なら最大の25%回復。空なら0。
func (p *parser) heal(s *sheet, r row, key, label string) (amount, percent int) {
	cell := strings.TrimSpace(halfWidth.Replace(s.get(r, key)))
	if cell == "" {
		return 0, 0
	}
	isPercent := strings.HasSuffix(cell, "%")
	v, err := strconv.Atoi(strings.TrimSuffix(cell, "%"))
	if err != nil || v < 0 || (isPercent && v > 100) {
		p.add("%s %d行目(%s): %sの「%s」は 50(50回復)か 25%%(最大の25%%回復)のように書いてください", s.name, r.line, label, key, s.get(r, key))
		return 0, 0
	}
	if isPercent {
		return 0, v
	}
	return v, 0
}

var itemEffectRules = []effectRule[Item]{
	rule(`戦闘不能から復活(?:させる)?`, func(w []string, n []int, it *Item) { it.Revive = true }),
	rule(`(?:弱体|下がった能力)を(?:治す|なおす)`, func(w []string, n []int, it *Item) { it.CureDebuff = true }),
	rule(`(?:この戦闘の)?経験値が2倍`, func(w []string, n []int, it *Item) { it.DoubleEXP = true }),
	rule(`確実に(?:戦闘から)?逃げる`, func(w []string, n []int, it *Item) { it.Escape = true }),
	rule(`次の行動のCTが(?:半分|1/2)\((\d+)回\)`, func(w []string, n []int, it *Item) { it.CTHalf = n[1] }),
}

// ItemEffectExamples はアイテムの効果の列の書き方(説明用)。
var ItemEffectExamples = []string{
	"戦闘不能から復活",
	"弱体を治す",
	"この戦闘の経験値が2倍  ※ボス戦では使えない",
	"確実に逃げる  ※ボス戦など逃げられない戦いでは使えない",
	"次の行動のCTが半分(2回)",
}

// enemyDrops は敵・ボスの行のドロップの列を読む。ドロップの列に書いた
// アイテムは、どれも同じ確率(ドロップ確率)・個数(ドロップ個数)で落とす。
func (p *parser) enemyDrops(s *sheet, r row, label string) []Drop {
	names := splitItemNames(s.get(r, "ドロップ"))
	if len(names) == 0 {
		return nil
	}
	if !s.has("ドロップ確率") {
		p.add("%s: 1行目に「ドロップ確率」の列がありません(ドロップの列といっしょに要ります)", s.name)
		return nil
	}
	percent := p.percent(s, r, "ドロップ確率", label)
	lo, hi := p.count(s, r, label)
	var out []Drop
	for _, name := range names {
		id, ok := p.itemIDs[name]
		if !ok && !p.itemsBroken {
			p.add("%s %d行目(%s): ドロップの「%s」というアイテムはありません(アイテムのタブの名前で書きます)", s.name, r.line, label, name)
		}
		out = append(out, Drop{ItemID: id, Percent: percent, Min: lo, Max: hi})
	}
	return out
}

// dropTable は敵とボスのドロップを、敵の名前か"boss_N"→ドロップにまとめる。
// どちらのシートにもドロップの列が無ければnil(ゲームに今入っているまま)。
func (p *parser) dropTable(enemies, bosses *sheet, d *Data) map[string][]Drop {
	if enemies == nil || bosses == nil {
		return nil
	}
	switch e, b := enemies.has("ドロップ"), bosses.has("ドロップ"); {
	case !e && !b:
		return nil
	case !e || !b:
		p.add("敵シートとボスシートの片方にだけドロップの列があります。両方に足してください")
		return nil
	}
	out := map[string][]Drop{}
	for _, e := range append(append([]Enemy{}, d.Enemies...), d.Bosses...) {
		if len(e.Drops) > 0 {
			out[e.Name] = e.Drops
		}
	}
	return out
}

// itemNameSeparators はドロップの列で、アイテムを区切る文字。
// スプレッドシートのプルダウンで複数選ぶと「絆創膏, エナドリ」になる。
const itemNameSeparators = ",，、/\n"

func splitItemNames(cell string) []string {
	var out []string
	for _, n := range strings.FieldsFunc(cell, func(c rune) bool { return strings.ContainsRune(itemNameSeparators, c) }) {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

var countRangeRe = regexp.MustCompile(`^(\d+)\s*[~〜～-]\s*(\d+)$`)

// count はドロップ個数の列を読む。空なら1個(0, 0)、2 なら2個、1〜3 なら1〜3個。
func (p *parser) count(s *sheet, r row, label string) (lo, hi int) {
	cell := strings.TrimSpace(halfWidth.Replace(s.get(r, "ドロップ個数")))
	if cell == "" {
		return 0, 0
	}
	if v, err := strconv.Atoi(cell); err == nil && v > 0 {
		return v, v
	}
	if m := countRangeRe.FindStringSubmatch(cell); m != nil {
		lo, _ = strconv.Atoi(m[1])
		hi, _ = strconv.Atoi(m[2])
		if lo > 0 && hi >= lo {
			return lo, hi
		}
	}
	p.add("%s %d行目(%s): ドロップ個数の「%s」は 2 か 1〜3 のように書いてください(空なら1個)", s.name, r.line, label, s.get(r, "ドロップ個数"))
	return 0, 0
}
