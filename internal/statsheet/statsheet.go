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

var (
	playerColumns = []string{"Level", "Slot", "HP", "MP", "PhysAtk", "MagicAtk", "PhysDef", "MagicDef", "Spd", "Luck"}
	expColumns    = []string{"Level", "ExpToNext"}
	enemyColumns  = []string{"Name", "Lv", "Exp", "HP", "MP", "PhysAtk", "MagicAtk", "PhysDef", "MagicDef", "Spd", "SP",
		"Element", "ResistFire", "ResistLightning", "ResistIce", "ResistWind"}
	bossColumns = append([]string{"Key"}, enemyColumns[1:]...)
)

// skillsColumn は敵とボスのシートの17列目(Skills)。使う技のIDを
// "tackle,bite" のように書く。列が無い・空なら通常攻撃だけ。
const skillsColumn = 16

// LoadConfig はconfig.jsonの中身を読む。
func LoadConfig(data []byte) (Config, error) {
	var cfg Config
	err := json.Unmarshal(data, &cfg)
	return cfg, err
}

// Load は4枚のシートをfetchで取ってきて読み取る。knownSkillは技のIDが
// ゲームにあるかを返す。シートの書きまちがいはProblemsで返す。
func Load(cfg Config, fetch func(source string) ([]byte, error), knownSkill func(id string) bool) (*Data, error) {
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

	p := &parser{knownSkill: knownSkill}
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
	knownSkill func(string) bool
	problems   Problems
}

type sheet struct {
	name    string
	columns []string
	rows    []row
}

type row struct {
	line  int // シートでの行番号(見出しが1行目)
	cells []string
}

func (p *parser) add(format string, args ...any) {
	p.problems = append(p.problems, fmt.Sprintf(format, args...))
}

// open はCSVを行に分け、見出しの並びを確かめる。使えない(まちがいを
// 記録した)ときはnilを返す。
func (p *parser) open(name string, data []byte, columns []string) *sheet {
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
	ok := true
	for i, want := range columns {
		got := ""
		if i < len(records[0]) {
			got = strings.TrimSpace(records[0][i])
		}
		if !strings.EqualFold(got, want) {
			p.add("%s: 1行目の%d列目が「%s」ではなく「%s」です(列を足す・消す・並べ替えるはできません)", name, i+1, want, got)
			ok = false
		}
	}
	if !ok {
		return nil
	}
	s := &sheet{name: name, columns: columns}
	for i, rec := range records[1:] {
		cells := make([]string, max(len(rec), len(columns)))
		blank := true
		for j, c := range rec {
			cells[j] = strings.TrimSpace(c)
			if j < len(columns) && cells[j] != "" {
				blank = false
			}
		}
		if !blank {
			s.rows = append(s.rows, row{line: i + 2, cells: cells})
		}
	}
	return s
}

// num はcol列目の整数を読む。label(敵の名前など)はまちがいの説明に付ける。
func (p *parser) num(s *sheet, r row, col int, label string) int {
	cell := r.cells[col]
	v, err := strconv.Atoi(cell)
	if err == nil {
		return v
	}
	if label != "" {
		label = "(" + label + ")"
	}
	if cell == "" {
		p.add("%s %d行目%s: %s が空です", s.name, r.line, label, s.columns[col])
	} else {
		p.add("%s %d行目%s: %s の「%s」は整数ではありません", s.name, r.line, label, s.columns[col], cell)
	}
	return 1 // HPの確認で同じマスを二重に数えないための仮の値
}

// hp はHPの列を読む。0以下だと戦闘が成り立たない。
func (p *parser) hp(s *sheet, r row, col int, label string) int {
	v := p.num(s, r, col, label)
	if v < 1 {
		p.add("%s %d行目(%s): HP は1以上にしてください(今は%d)", s.name, r.line, label, v)
	}
	return v
}

func (p *parser) players(s *sheet, d *Data) {
	if s == nil {
		return
	}
	if want := PlayerLevels * PartySize; len(s.rows) != want {
		p.add("%s: %d行のはずが%d行あります(%dレベル×%d人。行を足す・消すはできません)", s.name, want, len(s.rows), PlayerLevels, PartySize)
		return
	}
	for i, r := range s.rows {
		lv, slot := i/PartySize, i%PartySize
		label := fmt.Sprintf("Lv%dの%d人目", lv+1, slot+1)
		if r.cells[0] != strconv.Itoa(lv+1) || r.cells[1] != strconv.Itoa(slot+1) {
			p.add("%s %d行目: Level %d・Slot %d のはずが、%s・%s です(行の並べ替えはできません)", s.name, r.line, lv+1, slot+1, r.cells[0], r.cells[1])
			return
		}
		d.Players[lv][slot] = Player{
			HP:       p.hp(s, r, 2, label),
			MP:       p.num(s, r, 3, label),
			PhysAtk:  p.num(s, r, 4, label),
			MagicAtk: p.num(s, r, 5, label),
			PhysDef:  p.num(s, r, 6, label),
			MagicDef: p.num(s, r, 7, label),
			Spd:      p.num(s, r, 8, label),
			Luck:     p.num(s, r, 9, label),
		}
	}
}

func (p *parser) exp(s *sheet, d *Data) {
	if s == nil {
		return
	}
	if len(s.rows) != PlayerLevels {
		p.add("%s: %d行のはずが%d行あります(行を足す・消すはできません)", s.name, PlayerLevels, len(s.rows))
		return
	}
	for i, r := range s.rows {
		d.ExpToNext[i] = p.num(s, r, 1, "")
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
		name := r.cells[0]
		e := Enemy{
			Name:     name,
			Lv:       p.num(s, r, 1, name),
			Exp:      p.num(s, r, 2, name),
			HP:       p.hp(s, r, 3, name),
			MP:       p.num(s, r, 4, name),
			PhysAtk:  p.num(s, r, 5, name),
			MagicAtk: p.num(s, r, 6, name),
			PhysDef:  p.num(s, r, 7, name),
			MagicDef: p.num(s, r, 8, name),
			Spd:      p.num(s, r, 9, name),
			SP:       p.num(s, r, 10, name),
			Element:  p.element(s, r, 11, name),
			Skills:   p.skills(s, r, name),
		}
		for i := range e.Resist {
			e.Resist[i] = p.num(s, r, 12+i, name)
		}
		switch {
		case name == "":
			p.add("%s %d行目: 名前が空です", s.name, r.line)
		case seen[name] != 0:
			p.add("%s %d行目: 「%s」は%d行目にもあります", s.name, r.line, name, seen[name])
		case boss && !isBossKey(name):
			p.add("%s %d行目: Key は boss_1 のように書きます(今は「%s」)", s.name, r.line, name)
		}
		seen[name] = r.line
		out = append(out, e)
	}
	return out
}

func isBossKey(key string) bool {
	num, ok := strings.CutPrefix(key, "boss_")
	n, err := strconv.Atoi(num)
	return ok && err == nil && n >= 1 && "boss_"+strconv.Itoa(n) == key
}

func (p *parser) element(s *sheet, r row, col int, label string) string {
	switch v := strings.ToLower(r.cells[col]); v {
	case "", "none", "physical", "physicalnone":
		return "none"
	case "fire", "lightning", "ice", "wind":
		return v
	}
	p.add("%s %d行目(%s): Element の「%s」は使えません(none / fire / lightning / ice / wind)", s.name, r.line, label, r.cells[col])
	return "none"
}

// skills はSkillsのマスを技のIDに分ける。区切りは , ， 、 / と空白。
func (p *parser) skills(s *sheet, r row, label string) []string {
	if len(r.cells) <= skillsColumn {
		return nil
	}
	ids := strings.FieldsFunc(r.cells[skillsColumn], func(c rune) bool {
		return strings.ContainsRune(",，、/ 　\t\n", c)
	})
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		if !p.knownSkill(id) {
			p.add("%s %d行目(%s): Skills の「%s」という技はありません", s.name, r.line, label, id)
		}
	}
	return ids
}
