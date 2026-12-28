// Package statsheet は強さのスプレッドシート(CSV)を読み取る。取り込み
// (tools/genstats)と、お試しモード(balance_mode.go)の両方が使うので、
// どちらでも同じ決まりでまちがいを見つけられる。
package statsheet

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	PlayerLevels = 50 // game.goのmaxPlayerLevelと合わせる
	PartySize    = 4  // battle_types.goのpartySizeと合わせる
)

// Config はシートの場所(公開したCSVのURLか、ファイルのパス)。
// tools/genstats/config.json の中身。EnemySkillsURL・PartySkillsURL・
// ItemsURL が空のあいだは、そのシートを読まず、ゲームに今入っているもののまま。
type Config struct {
	PlayerStatsURL string `json:"playerStatsURL"`
	PlayerExpURL   string `json:"playerExpURL"`
	EnemiesURL     string `json:"enemiesURL"`
	BossesURL      string `json:"bossesURL"`
	EnemySkillsURL string `json:"enemySkillsURL"`
	PartySkillsURL string `json:"partySkillsURL"`
	ItemsURL       string `json:"itemsURL"`
}

// Player は味方1人の、あるレベルでの能力。
type Player struct {
	HP, MP, PhysAtk, MagicAtk, PhysDef, MagicDef, Spd, Luck int
}

// Enemy は敵かボスの1行。
type Enemy struct {
	Name                  string // 敵の名前。ボスは"boss_N"
	Lv, Exp               int
	HP, PhysAtk, MagicAtk int
	PhysDef, MagicDef     int
	Spd, SP               int
	Resist                [4]int     // 火・雷・氷・風
	Skills                []SkillUse // 使う技
	Drops                 []Drop     // 倒したときに落とすアイテム
}

// SkillUse は敵・ボスの技の列の1つ: 技の名前と、その敵の番でその技を
// 使う確率(%)。
type SkillUse struct {
	Name   string
	Chance int
}

// Data はシートの中身。EnemySkills・PartySkills・Items は、そのシートを
// 読まなかったときnil。Drops は、敵・ボスのシートにドロップの列が無いときnil。
type Data struct {
	Players     [PlayerLevels][PartySize]Player
	ExpToNext   [PlayerLevels]int
	Enemies     []Enemy
	Bosses      []Enemy
	EnemySkills []EnemySkill
	PartySkills [][]PartySkill // キャラごと(SlotNamesの順)
	// WaitAttack は4人全員が「たいき」したときの攻撃。味方の技のシートに行が
	// 無ければnil(ゲームに入っているまま)。
	WaitAttack *PartySkillLevel
	Items      []Item
	Drops      map[string][]Drop // 敵の名前か"boss_N"→落とすアイテム(シートの順)
	// Unsupported は効果の列の、ゲームがまだできない書き方。まちがい
	// (Problems)とちがって読むのは止めない。お試しモードでは知らせるだけで
	// その効果は無いものとして戦え、取り込みでは止める。
	Unsupported []string
}

// Game はゲームに今入っているもの。技のシートを照らし合わせるのに使う。
type Game struct {
	// EnemySkills は敵の技の名前→いつ使うかの決まり。敵の技のシートを読まない
	// とき、敵とボスの技の列をこれと照らし合わせる。
	EnemySkills map[string]SkillRule
	// PartySkills はキャラごとの技の名前。技の絵・音・セーブデータが名前で
	// つながっているので、味方の技のシートはちょうどこの技を並べる。
	PartySkills [PartySize][]string
	// Items はアイテム(並びはゲームの順)。アイテムのシートの名前をこれと
	// 照らし合わせてIDを当てはめる。アイテムのシートを読まないときは、
	// ドロップの列のアイテムをこれと照らし合わせる。
	Items []GameItem
}

// Problems はシートのまちがいの一覧。1つ目で止めずに全部集めるので、
// 一度にまとめて直せる。
type Problems []string

func (p Problems) Error() string { return strings.Join(p, "\n") }

// column はシートの1列。見出しの「(」から後ろは説明として読み飛ばすので、
// 「火耐性(マイナスで弱点)」のように書ける。ここに無い見出しの列(計算用・
// メモ)は読まない。
type column struct {
	key      string
	optional bool   // 無くてもよい列
	old      string // 前の見出し(まだ直していないシートも読めるように)
}

func cols(keys ...string) []column {
	out := make([]column, len(keys))
	for i, k := range keys {
		out[i] = column{key: k}
	}
	return out
}

var (
	// 敵とボスにはMPも属性も無い(弱点は耐性の列で決まる)。
	enemyKeys     = []string{"レベル", "経験値", "HP", "物攻", "魔攻", "物防", "魔防", "素早さ", "SP", "火耐性", "雷耐性", "氷耐性", "風耐性", "技"}
	playerColumns = cols("キャラ", "レベル", "HP", "MP", "物攻", "魔攻", "物防", "魔防", "素早さ", "運")
	expColumns    = cols("レベル", "次のレベルまで")
	// ドロップの列が無い敵・ボスのシートは、ゲームに今入っているドロップのまま。
	dropColumns  = []column{{key: "ドロップ", optional: true}, {key: "ドロップ確率", optional: true}, {key: "ドロップ個数", optional: true}}
	enemyColumns = append(cols(append([]string{"名前"}, enemyKeys...)...), dropColumns...)
	bossColumns  = append(cols(append([]string{"ボス"}, enemyKeys...)...), dropColumns...)
)

// SlotNames はキャラの列に書く名前(パーティの1人目から順に)。
var SlotNames = [PartySize]string{"男1", "白髪女", "男2", "紫女"}

// ElementNames はシートに書く属性の名前と、ゲームでの名前。空はなし。
var ElementNames = []struct{ Sheet, Game string }{
	{"なし", "none"}, {"火", "fire"}, {"雷", "lightning"}, {"氷", "ice"}, {"風", "wind"},
}

// LoadConfig はconfig.jsonの中身を読む。
func LoadConfig(data []byte) (Config, error) {
	var cfg Config
	err := json.Unmarshal(data, &cfg)
	return cfg, err
}

// Load はシートをfetchで取ってきて読み取る。gameはゲームに今入っている
// もので、技のシートと照らし合わせる。シートの書きまちがいはProblemsで返す。
func Load(cfg Config, fetch func(source string) ([]byte, error), game Game) (*Data, error) {
	sources := []string{cfg.PlayerStatsURL, cfg.PlayerExpURL, cfg.EnemiesURL, cfg.BossesURL, cfg.EnemySkillsURL, cfg.PartySkillsURL, cfg.ItemsURL}
	names := []string{"味方シート", "経験値シート", "敵シート", "ボスシート", "敵の技シート", "味方の技シート", "アイテムシート"}
	files := make([][]byte, len(sources))
	errs := make([]error, len(sources))
	done := make(chan struct{})
	for i := range sources {
		go func() {
			if sources[i] != "" || i < 4 {
				files[i], errs[i] = fetch(sources[i])
			}
			done <- struct{}{}
		}()
	}
	for range sources {
		<-done
	}
	for i, err := range errs {
		if err != nil {
			return nil, fmt.Errorf("%sを取ってこられません: %w", names[i], err)
		}
	}

	p := &parser{skillRules: game.EnemySkills}
	d := &Data{}
	if cfg.EnemySkillsURL != "" {
		d.EnemySkills = p.enemySkills(p.open(names[4], files[4], enemyTableColumns))
		p.skillRules = map[string]SkillRule{}
		for _, sk := range d.EnemySkills {
			p.skillRules[sk.Name] = sk.rule()
		}
		if d.EnemySkills == nil {
			p.skillsBroken = true
		}
	}
	if cfg.PartySkillsURL != "" {
		d.PartySkills, d.WaitAttack = p.partySkills(p.open(names[5], files[5], partyTableColumns), game.PartySkills)
	}
	p.players(p.open(names[0], files[0], playerColumns), d)
	p.exp(p.open(names[1], files[1], expColumns), d)
	// ドロップのアイテムは、アイテムのシート(読まないときはゲームのアイテム)と
	// 照らし合わせるので、敵より先に読む。
	items := game.Items
	if cfg.ItemsURL != "" {
		d.Items = p.items(p.open(names[6], files[6], itemColumns), game.Items)
		items = nil
		for _, it := range d.Items {
			items = append(items, GameItem{ID: it.ID, Name: it.Name})
		}
		p.itemsBroken = d.Items == nil
	}
	p.itemIDs = map[string]string{}
	for _, it := range items {
		p.itemIDs[it.ID], p.itemIDs[it.Name] = it.ID, it.ID
	}
	enemySheet := p.open(names[2], files[2], enemyColumns)
	bossSheet := p.open(names[3], files[3], bossColumns)
	d.Enemies = p.enemies(enemySheet, false)
	d.Bosses = p.enemies(bossSheet, true)
	d.Drops = p.dropTable(enemySheet, bossSheet, d)
	if len(p.problems) > 0 {
		return nil, p.problems
	}
	d.Unsupported = p.unsupported
	return d, nil
}

type parser struct {
	skillRules map[string]SkillRule // 技の名前→いつ使うかの決まり
	// skillsBroken は敵の技のシートそのものが読めなかったとき。技の列の
	// 名前を1つずつ「ありません」と言わないようにする。
	skillsBroken bool
	itemsBroken  bool              // アイテムのシートが読めなかった(ドロップのアイテムを調べない)
	itemIDs      map[string]string // アイテムの名前かID → ID
	problems     Problems
	unsupported  []string
}

type sheet struct {
	name string
	at   map[string]int // column.key → 列の番号
	rows []row
}

type row struct {
	line  int // シートでの行番号(見出しが1行目)
	cells []string
}

// has はkeyの列があるか(無くてもよい列のとき)。
func (s *sheet) has(key string) bool {
	_, ok := s.at[key]
	return ok
}

// get はkeyの列のマスを返す。列が無い(技の列)・マスが無いときは"" 。
func (s *sheet) get(r row, key string) string {
	i, ok := s.at[key]
	if !ok || i >= len(r.cells) {
		return ""
	}
	return r.cells[i]
}

func (p *parser) add(format string, args ...any) {
	p.problems = append(p.problems, fmt.Sprintf(format, args...))
}

// headerName は見出しから説明(「(」から後ろ)と空白を取ったもの。
func headerName(h string) string {
	if i := strings.IndexAny(h, "(（"); i >= 0 {
		h = h[:i]
	}
	return strings.Join(strings.Fields(h), "")
}

// open はCSVを行に分け、見出しから列の場所を探す。使えない(まちがいを
// 記録した)ときはnilを返す。
func (p *parser) open(name string, data []byte, columns []column) *sheet {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
		p.add("%s: 表ではないものが届きました(シートの「ウェブに公開」が止まっているかもしれません)", name)
		return nil
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		p.add("%s: 表として読めません: %v", name, err)
		return nil
	}
	if len(records) == 0 {
		p.add("%s: 空です", name)
		return nil
	}
	s := &sheet{name: name, at: map[string]int{}}
	ok := true
	for i, h := range records[0] {
		h = headerName(h)
		for _, c := range columns {
			if c.key != h && (c.old == "" || c.old != h) {
				continue
			}
			if j, dup := s.at[c.key]; dup {
				p.add("%s: 「%s」の列が2つあります(%d列目と%d列目)", name, c.key, j+1, i+1)
				ok = false
			}
			s.at[c.key] = i
		}
	}
	for _, c := range columns {
		if _, found := s.at[c.key]; !found && !c.optional {
			p.add("%s: 1行目に「%s」の列がありません(見出しの名前を確かめてください)", name, c.key)
			ok = false
		}
	}
	if !ok {
		return nil
	}
	for i, rec := range records[1:] {
		cells := make([]string, len(rec))
		blank := true
		for j, c := range rec {
			cells[j] = strings.TrimSpace(c)
		}
		for _, j := range s.at {
			if j < len(cells) && cells[j] != "" {
				blank = false
			}
		}
		if !blank {
			s.rows = append(s.rows, row{line: i + 2, cells: cells})
		}
	}
	return s
}

// num はkeyの列の整数を読む。label(敵の名前など)はまちがいの説明に付ける。
func (p *parser) num(s *sheet, r row, key, label string) int {
	cell := s.get(r, key)
	v, err := strconv.Atoi(cell)
	if err == nil {
		return v
	}
	if label != "" {
		label = "(" + label + ")"
	}
	if cell == "" {
		p.add("%s %d行目%s: %s が空です", s.name, r.line, label, key)
	} else {
		p.add("%s %d行目%s: %s の「%s」は整数ではありません", s.name, r.line, label, key, cell)
	}
	return 1 // HPの確認で同じマスを二重に数えないための仮の値
}

// hp はHPの列を読む。0以下だと戦闘が成り立たない。
func (p *parser) hp(s *sheet, r row, label string) int {
	v := p.num(s, r, "HP", label)
	if v < 1 {
		p.add("%s %d行目(%s): HP は1以上にしてください(今は%d)", s.name, r.line, label, v)
	}
	return v
}

// level はレベルの列を1〜PlayerLevelsとして読む。だめなら0。
func (p *parser) level(s *sheet, r row) int {
	cell := s.get(r, "レベル")
	lv, err := strconv.Atoi(cell)
	if err != nil || lv < 1 || lv > PlayerLevels {
		p.add("%s %d行目: レベルの「%s」は1〜%dの整数にしてください", s.name, r.line, cell, PlayerLevels)
		return 0
	}
	return lv
}

// slot はキャラの列(SlotNamesの名前)を読んで1〜を返す。だめなら0。
func (p *parser) slot(s *sheet, r row) int {
	cell := s.get(r, "キャラ")
	for i, n := range SlotNames {
		if cell == n {
			return i + 1
		}
	}
	p.add("%s %d行目: キャラの「%s」がわかりません(%s)", s.name, r.line, cell, strings.Join(SlotNames[:], " / "))
	return 0
}

// players は味方シートを読む。行はどの順番でもよい(キャラごとでも
// レベルごとでも)が、全レベル×全員がちょうど1行ずつ要る。
func (p *parser) players(s *sheet, d *Data) {
	if s == nil {
		return
	}
	var seen [PlayerLevels][PartySize]int
	for _, r := range s.rows {
		lv, slot := p.level(s, r), p.slot(s, r)
		if lv == 0 || slot == 0 {
			continue
		}
		label := fmt.Sprintf("%s Lv%d", SlotNames[slot-1], lv)
		if prev := seen[lv-1][slot-1]; prev != 0 {
			p.add("%s %d行目: %s は%d行目にもあります", s.name, r.line, label, prev)
			continue
		}
		seen[lv-1][slot-1] = r.line
		d.Players[lv-1][slot-1] = Player{
			HP:       p.hp(s, r, label),
			MP:       p.num(s, r, "MP", label),
			PhysAtk:  p.num(s, r, "物攻", label),
			MagicAtk: p.num(s, r, "魔攻", label),
			PhysDef:  p.num(s, r, "物防", label),
			MagicDef: p.num(s, r, "魔防", label),
			Spd:      p.num(s, r, "素早さ", label),
			Luck:     p.num(s, r, "運", label),
		}
	}
	var missing []string
	for slot := range PartySize {
		for lv := range PlayerLevels {
			if seen[lv][slot] == 0 {
				missing = append(missing, fmt.Sprintf("%s Lv%d", SlotNames[slot], lv+1))
			}
		}
	}
	if len(missing) > 0 {
		if len(missing) > 5 {
			missing = append(missing[:5], fmt.Sprintf("ほか%d行", len(missing)-5))
		}
		p.add("%s: 行が足りません: %s", s.name, strings.Join(missing, "、"))
	}
}

func (p *parser) exp(s *sheet, d *Data) {
	if s == nil {
		return
	}
	var seen [PlayerLevels]int
	for _, r := range s.rows {
		lv := p.level(s, r)
		if lv == 0 {
			continue
		}
		if prev := seen[lv-1]; prev != 0 {
			p.add("%s %d行目: Lv%d は%d行目にもあります", s.name, r.line, lv, prev)
			continue
		}
		seen[lv-1] = r.line
		d.ExpToNext[lv-1] = p.num(s, r, "次のレベルまで", fmt.Sprintf("Lv%d", lv))
	}
	for lv, line := range seen {
		if line == 0 {
			p.add("%s: Lv%d の行がありません", s.name, lv+1)
		}
	}
}

func (p *parser) enemies(s *sheet, boss bool) []Enemy {
	if s == nil {
		return nil
	}
	if len(s.rows) == 0 {
		p.add("%s: 1行もありません", s.name)
		return nil
	}
	seen := map[string]int{}
	var out []Enemy
	for _, r := range s.rows {
		var name string
		if boss {
			name = p.bossKey(s, r)
		} else if name = s.get(r, "名前"); name == "" {
			p.add("%s %d行目: 名前が空です", s.name, r.line)
		}
		label := name
		if boss {
			label = "ボス" + s.get(r, "ボス")
		}
		e := Enemy{
			Name:     name,
			Lv:       p.num(s, r, "レベル", label),
			Exp:      p.num(s, r, "経験値", label),
			HP:       p.hp(s, r, label),
			PhysAtk:  p.num(s, r, "物攻", label),
			MagicAtk: p.num(s, r, "魔攻", label),
			PhysDef:  p.num(s, r, "物防", label),
			MagicDef: p.num(s, r, "魔防", label),
			Spd:      p.num(s, r, "素早さ", label),
			SP:       p.num(s, r, "SP", label),
			Skills:   p.skills(s, r, label),
		}
		if s.has("ドロップ") {
			e.Drops = p.enemyDrops(s, r, label)
		}
		for i, key := range []string{"火耐性", "雷耐性", "氷耐性", "風耐性"} {
			e.Resist[i] = p.num(s, r, key, label)
		}
		if name != "" {
			if prev := seen[name]; prev != 0 {
				p.add("%s %d行目: 「%s」は%d行目にもあります", s.name, r.line, label, prev)
			}
			seen[name] = r.line
		}
		out = append(out, e)
	}
	return out
}

// bossKey はボスの列(1〜)を読んで "boss_N" にする。だめなら""。
func (p *parser) bossKey(s *sheet, r row) string {
	cell := s.get(r, "ボス")
	n, err := strconv.Atoi(cell)
	if err != nil || n < 1 {
		p.add("%s %d行目: ボスの列は 1 のような番号にしてください(今は「%s」)", s.name, r.line, cell)
		return ""
	}
	return "boss_" + strconv.Itoa(n)
}

func (p *parser) element(s *sheet, r row, label string) string {
	cell := s.get(r, "属性")
	if cell == "" {
		return "none"
	}
	var names []string
	for _, e := range ElementNames {
		if cell == e.Sheet {
			return e.Game
		}
		names = append(names, e.Sheet)
	}
	p.add("%s %d行目(%s): 属性の「%s」は使えません(%s)", s.name, r.line, label, cell, strings.Join(names, " / "))
	return "none"
}

var (
	skillChanceRe       = regexp.MustCompile(`^(\d+)%?$`)
	skillWithChanceRe   = regexp.MustCompile(`^(.+?)(\d+)%$`)
	skillCellSeparators = " 　\t:：()"
)

// skills は技のマスを読む。技名の後ろに、その敵がその技を使う確率を
// 「粉砕撃 30%、火炎放射 15%」のように書く。区切りは , ， 、 / と空白。
// 「粉砕撃30%」「粉砕撃(30%)」「粉砕撃:30%」でもよい。同じ確率の技が
// 並ぶときは、「粉砕撃、火炎放射 15%」のように最後に1回だけ書けば、どちらも
// 15%になる。続きの技と1回だけの技は確率を使わないので、%は無くてよい。確率を足して100をこえると、通常攻撃の分が無くなるのでまちがい(残りHPで使う技が変わるなら、同時に使える技だけを足す)。
func (p *parser) skills(s *sheet, r row, label string) []SkillUse {
	type entry struct {
		name   string
		chance int // -1 なら%を書いていない
	}
	var entries []entry
	cell := halfWidth.Replace(s.get(r, "技"))
	for _, chunk := range strings.FieldsFunc(cell, func(c rune) bool { return strings.ContainsRune(",、/\n", c) }) {
		words := strings.FieldsFunc(chunk, func(c rune) bool { return strings.ContainsRune(skillCellSeparators, c) })
		for i, w := range words {
			if m := skillChanceRe.FindStringSubmatch(w); m != nil {
				waiting := len(entries) > 0 && entries[len(entries)-1].chance < 0
				if waiting && (i > 0 || strings.HasSuffix(w, "%")) {
					entries[len(entries)-1].chance = p.skillPercent(s, r, label, m[1])
					continue
				}
				// 「5」のような数字だけの技名もある。
				if _, known := p.skillRules[w]; !known {
					p.add("%s %d行目(%s): 技の列の「%s」の前に技名がありません(「粉砕撃 30%%」のように書きます)", s.name, r.line, label, w)
					continue
				}
			} else if m := skillWithChanceRe.FindStringSubmatch(w); m != nil {
				entries = append(entries, entry{strings.TrimRight(m[1], "="), p.skillPercent(s, r, label, m[2])})
				continue
			}
			entries = append(entries, entry{strings.TrimRight(w, "="), -1})
		}
	}

	var out []SkillUse
	var rules []SkillRule
	// %の無い技は、後ろの技に書いた%と同じにする。
	next := -1
	for i := len(entries) - 1; i >= 0; i-- {
		if rule, ok := p.skillRules[entries[i].name]; ok && !rule.random() {
			continue
		}
		if entries[i].chance < 0 {
			entries[i].chance = next
		}
		next = entries[i].chance
	}
	for _, e := range entries {
		rule, ok := p.skillRules[e.name]
		if !ok {
			if !p.skillsBroken {
				p.add("%s %d行目(%s): 技の「%s」はありません(敵の技のタブの技名で書きます)", s.name, r.line, label, e.name)
			}
			continue
		}
		chance := e.chance
		if !rule.random() {
			chance = 0
		} else if chance < 0 {
			p.add("%s %d行目(%s): 技の「%s」の確率がありません(「%s 30%%」のように書きます。同じ確率の技が並ぶときは、最後の技に1回だけでもかまいません)", s.name, r.line, label, e.name, e.name)
			continue
		}
		out = append(out, SkillUse{Name: e.name, Chance: chance})
		rules = append(rules, rule)
	}
	p.checkChains(s, r, label, out)
	total := 0
	for hp := 1; hp <= 100; hp++ {
		sum := 0
		for i, rule := range rules {
			if rule.usableAt(hp) {
				sum += out[i].Chance
			}
		}
		total = max(total, sum)
	}
	if total > 100 {
		p.add("%s %d行目(%s): 技の確率を足すと%d%%で、100%%をこえています(残りが通常攻撃になります)", s.name, r.line, label, total)
	}
	return out
}

// checkChains は、続きの技(〇〇の次)と元の技が、技の列に両方あるかを調べる。
// 片方だけだと、続きの技が何も言わずに出なくなる。
func (p *parser) checkChains(s *sheet, r row, label string, uses []SkillUse) {
	if p.skillsBroken {
		return
	}
	has := func(name string) bool {
		return slices.ContainsFunc(uses, func(u SkillUse) bool { return u.Name == name })
	}
	for _, next := range slices.Sorted(maps.Keys(p.skillRules)) {
		first := p.skillRules[next].After
		if _, known := p.skillRules[first]; !known || has(first) == has(next) {
			continue
		}
		if has(first) {
			p.add("%s %d行目(%s): 技の列に「%s」があるのに、その次に必ず使う「%s」がありません(「、%s」を足してください。%%は要りません)", s.name, r.line, label, first, next, next)
		} else {
			p.add("%s %d行目(%s): 技の列の「%s」は「%s」の次にだけ使う技なのに、「%s」がありません", s.name, r.line, label, next, first, first)
		}
	}
}

// skillPercent は技の列に書いた確率の数字(0〜100)を読む。
func (p *parser) skillPercent(s *sheet, r row, label, digits string) int {
	v, err := strconv.Atoi(digits)
	if err != nil || v > 100 {
		p.add("%s %d行目(%s): 技の確率の「%s%%」は0〜100%%にしてください", s.name, r.line, label, digits)
		return 0
	}
	return v
}
