package statsheet

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// アイテムのシートにIDの列は無い(IDはゲームの中だけのもの。assignItemIDs)。
var itemColumns = cols("名前", "対象", "HP回復", "MP回復", "ゲージ", "CT", "使える場所", "効果", "説明")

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

// GameItem はゲームに今入っているアイテム。IDはセーブデータに残るもので、
// シートには書かない(assignItemIDs が名前から当てはめる)。
type GameItem struct{ ID, Name string }

// items はアイテムのシートを読む。gameItems はセーブデータに残っているので、
// どれも消せない(名前は1つずつ変えられる)。
func (p *parser) items(s *sheet, gameItems []GameItem) []Item {
	if s == nil {
		return nil
	}
	if len(s.rows) == 0 {
		p.add("%s: 1行もありません", s.name)
		return nil
	}
	names := map[string]int{}
	namesOK := true
	out := []Item{}
	for _, r := range s.rows {
		it := Item{Name: s.get(r, "名前"), Description: s.get(r, "説明")}
		label := it.Name
		switch {
		case it.Name == "":
			p.add("%s %d行目: 名前が空です", s.name, r.line)
			namesOK = false
		case names[it.Name] != 0:
			p.add("%s %d行目: 名前の「%s」は%d行目にもあります", s.name, r.line, it.Name, names[it.Name])
			namesOK = false
		case strings.ContainsAny(it.Name, itemNameSeparators):
			p.add("%s %d行目: 名前の「%s」に 、 , / は使えません(ドロップでアイテムを区切る文字です)", s.name, r.line, it.Name)
		case utf8.RuneCountInString(it.Name) > ItemNameMaxLen:
			p.add("%s %d行目: 名前の「%s」は%d文字です。戦闘の画面に入るのは%d文字までです", s.name, r.line, it.Name, utf8.RuneCountInString(it.Name), ItemNameMaxLen)
		}
		names[it.Name] = r.line

		it.Target = p.itemTarget(s, r, label)
		it.HealHP, it.HealHPPercent = p.heal(s, r, "HP回復", label)
		it.HealMP, it.HealMPPercent = p.heal(s, r, "MP回復", label)
		if s.get(r, "ゲージ") != "" {
			it.TP = p.num(s, r, "ゲージ", label)
		}
		it.CT = p.num(s, r, "CT", label)
		p.checkCT(s, r, label, it.CT)
		it.Field, it.Battle = p.itemPlace(s, r, label)
		p.itemEffects(s, r, label, &it)
		if it.Target == TargetNone && (it.HealHP+it.HealHPPercent+it.HealMP+it.HealMPPercent+it.CTHalf > 0 || it.Revive || it.CureDebuff) {
			p.add("%s %d行目(%s): 味方に効くアイテムの対象は、「選ばない」にできません", s.name, r.line, label)
		}
		out = append(out, it)
	}
	if namesOK {
		p.assignItemIDs(s.name, out, gameItems)
	}
	return out
}

// assignItemIDs はシートの行に、名前でIDを当てはめる。ゲームに無い名前は、
// 消えた名前と1つずつなら名前の変更(IDはそのまま)、消えた名前が無ければ
// 新しいアイテム(IDは item_14 のように付ける)。どれの名前を変えたのか
// 決められないときは、持ち物が入れかわらないように止める。
func (p *parser) assignItemIDs(sheetName string, items []Item, gameItems []GameItem) {
	ids, used := map[string]string{}, map[string]bool{}
	for _, g := range gameItems {
		ids[g.Name], used[g.ID] = g.ID, true
	}
	var added []*Item
	var addedNames, gone []string
	for i := range items {
		it := &items[i]
		if it.ID = ids[it.Name]; it.ID == "" {
			added = append(added, it)
			addedNames = append(addedNames, it.Name)
		}
		delete(ids, it.Name)
	}
	for _, g := range gameItems {
		if ids[g.Name] != "" {
			gone = append(gone, g.Name)
		}
	}
	switch {
	case len(gone) == 0:
		n := len(gameItems)
		for _, it := range added {
			for it.ID == "" || used[it.ID] {
				n++
				it.ID = fmt.Sprintf("item_%d", n)
			}
			used[it.ID] = true
		}
	case len(added) == 0:
		p.add("%s: 「%s」の行がありません。前からあるアイテムはセーブデータに残っているので消せません(名前は変えられます)",
			sheetName, strings.Join(gone, "」「"))
	case len(gone) == 1 && len(added) == 1:
		added[0].ID = ids[gone[0]]
	default:
		p.add("%s: 前からある「%s」が無くなって、「%s」が増えています。どれの名前を変えたのか分からないので、いったん元の名前に戻して、1つ変えるごとに取り込んでください(新しいアイテムを足すのも別に)",
			sheetName, strings.Join(gone, "」「"), strings.Join(addedNames, "」「"))
	}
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

// itemEffectRules は効果の列に書ける言い方。num は ( ) の中の数字(無ければ0)。
var itemEffectRules = []struct {
	re    *regexp.Regexp
	apply func(it *Item, num int)
}{
	{regexp.MustCompile(`戦闘不能から復活(?:させる)?`), func(it *Item, num int) { it.Revive = true }},
	{regexp.MustCompile(`(?:弱体|下がった能力)を(?:治す|なおす)`), func(it *Item, num int) { it.CureDebuff = true }},
	{regexp.MustCompile(`(?:この戦闘の)?経験値が2倍`), func(it *Item, num int) { it.DoubleEXP = true }},
	{regexp.MustCompile(`確実に(?:戦闘から)?逃げる`), func(it *Item, num int) { it.Escape = true }},
	{regexp.MustCompile(`次の行動のCTが(?:半分|1/2)\((\d+)回\)`), func(it *Item, num int) { it.CTHalf = num }},
}

// itemEffects は、文で書いた効果の列を読む。いくつか書くときは「、」か改行で
// 区切る。itemEffectRules に無い言い方は、ゲームがまだできないものとして
// p.unsupported に入れる(その効果は無いものとして読み進める)。
func (p *parser) itemEffects(s *sheet, r row, label string, it *Item) {
	text := halfWidth.Replace(s.get(r, "効果"))
	for _, rule := range itemEffectRules {
		text = rule.re.ReplaceAllStringFunc(text, func(match string) string {
			w := rule.re.FindStringSubmatch(match)
			num, _ := strconv.Atoi(w[len(w)-1])
			rule.apply(it, num)
			return "、"
		})
	}
	for _, rest := range strings.FieldsFunc(text, func(c rune) bool {
		return strings.ContainsRune("、。,. 　\t\r\n・", c)
	}) {
		p.unsupported = append(p.unsupported, fmt.Sprintf("%s %d行目(%s): 効果の「%s」はゲームがまだできません", s.name, r.line, label, rest))
	}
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
	percent := p.dropPercent(s, r, label)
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

// dropPercent は「70%」のような確率(0〜100)を読む。%は付けなくてもよい。
func (p *parser) dropPercent(s *sheet, r row, label string) int {
	cell := halfWidth.Replace(s.get(r, "ドロップ確率"))
	v, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(cell, "%")))
	if err != nil || v < 0 || v > 100 {
		p.add("%s %d行目(%s): ドロップ確率の「%s」は 70%% のように0〜100%%で書いてください", s.name, r.line, label, s.get(r, "ドロップ確率"))
		return 0
	}
	return v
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
