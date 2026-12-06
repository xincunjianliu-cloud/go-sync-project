// Package statsheet は強さのスプレッドシート(CSV)を読み取る。取り込み
// (tools/genstats)と、お試しモード(balance_mode.go)の両方が使うので、
// どちらでも同じ決まりでまちがいを見つけられる。
package statsheet

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"

	"strconv"
	"strings"
)

const (
	PlayerLevels = 50 // game.goのmaxPlayerLevelと合わせる
	PartySize    = 4  // battle_types.goのpartySizeと合わせる
)

// Config は4枚のシートの場所(公開したCSVのURLか、ファイルのパス)。
// tools/genstats/config.json の中身。
type Config struct {
	PlayerStatsURL string `json:"playerStatsURL"`
	PlayerExpURL   string `json:"playerExpURL"`
	EnemiesURL     string `json:"enemiesURL"`
	BossesURL      string `json:"bossesURL"`
}

// Player は味方1人の、あるレベルでの能力。
type Player struct {
	HP, MP, PhysAtk, MagicAtk, PhysDef, MagicDef, Spd, Luck int
}

// Enemy は敵かボスの1行。
type Enemy struct {
	Name                      string // 敵の名前。ボスは"boss_N"
	Lv, Exp                   int
	HP, MP, PhysAtk, MagicAtk int
	PhysDef, MagicDef         int
	Spd, SP                   int
	Element                   string // none / fire / lightning / ice / wind
	Resist                    [4]int // 火・雷・氷・風
	Skills                    []string
}

// Data は4枚のシートの中身。
type Data struct {
	Players   [PlayerLevels][PartySize]Player
	ExpToNext [PlayerLevels]int
	Enemies   []Enemy
	Bosses    []Enemy
}

// Problems はシートのまちがいの一覧。1つ目で止めずに全部集めるので、
// 一度にまとめて直せる。
type Problems []string

func (p Problems) Error() string { return strings.Join(p, "\n") }

// column はシートの1列。見出しの「(」から後ろは説明として読み飛ばすので、
// 「火耐性(マイナスで弱点)」のように書ける。ここに無い見出しの列(計算用・
// メモ)は読まない。
type column struct {
	key string
}

func cols(keys ...string) []column {
	out := make([]column, len(keys))
	for i, k := range keys {
		out[i] = column{key: k}
	}
	return out
}

var (
	statKeys      = []string{"HP", "MP", "物攻", "魔攻", "物防", "魔防", "素早さ"}
	enemyKeys     = append(append([]string{"レベル", "経験値"}, statKeys...), "SP", "属性", "火耐性", "雷耐性", "氷耐性", "風耐性", "技")
	playerColumns = cols(append(append([]string{"キャラ", "レベル"}, statKeys...), "運")...)
	expColumns    = cols("レベル", "次のレベルまで")
	enemyColumns  = cols(append([]string{"名前"}, enemyKeys...)...)
	bossColumns   = cols(append([]string{"ボス"}, enemyKeys...)...)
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

// Load は4枚のシートをfetchで取ってきて読み取る。skillIDは技の名前から
// ゲームの技のIDを返す(無ければfalse)。シートの書きまちがいはProblemsで返す。
func Load(cfg Config, fetch func(source string) ([]byte, error), skillID func(name string) (string, bool)) (*Data, error) {
	sources := [4]string{cfg.PlayerStatsURL, cfg.PlayerExpURL, cfg.EnemiesURL, cfg.BossesURL}
	names := [4]string{"味方シート", "経験値シート", "敵シート", "ボスシート"}
	var files [4][]byte
	var errs [4]error
	done := make(chan struct{})
	for i := range sources {
		go func() {
			files[i], errs[i] = fetch(sources[i])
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

	p := &parser{skillID: skillID}
	d := &Data{}
	p.players(p.open(names[0], files[0], playerColumns), d)
	p.exp(p.open(names[1], files[1], expColumns), d)
	d.Enemies = p.enemies(p.open(names[2], files[2], enemyColumns), false)
	d.Bosses = p.enemies(p.open(names[3], files[3], bossColumns), true)
	if len(p.problems) > 0 {
		return nil, p.problems
	}
	return d, nil
}

type parser struct {
	skillID  func(string) (string, bool)
	problems Problems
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
			if c.key != h {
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
		if _, found := s.at[c.key]; !found {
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
			MP:       p.num(s, r, "MP", label),
			PhysAtk:  p.num(s, r, "物攻", label),
			MagicAtk: p.num(s, r, "魔攻", label),
			PhysDef:  p.num(s, r, "物防", label),
			MagicDef: p.num(s, r, "魔防", label),
			Spd:      p.num(s, r, "素早さ", label),
			SP:       p.num(s, r, "SP", label),
			Element:  p.element(s, r, label),
			Skills:   p.skills(s, r, label),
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

// skills は技のマスを技の名前に分け、ゲームの技のIDにする。区切りは
// , ， 、 / と空白。
func (p *parser) skills(s *sheet, r row, label string) []string {
	names := strings.FieldsFunc(s.get(r, "技"), func(c rune) bool {
		return strings.ContainsRune(",，、/ 　\t\n", c)
	})
	var ids []string
	for _, n := range names {
		if id, ok := p.skillID(n); ok {
			ids = append(ids, id)
		} else {
			p.add("%s %d行目(%s): 技の「%s」はありません(技一覧のタブの名前で書きます)", s.name, r.line, label, n)
		}
	}
	return ids
}
