package statsheet

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SkillLevels は味方の技のレベルの数(skill.goのMaxSkillLevelと合わせる)。
const SkillLevels = 3

var (
	// 効果2は効果の続き(自分や敵全体への効果を分けて書く用)。読み方は効果と同じ。
	enemySkillColumns = append(cols("技名", "倍率", "対象", "属性", "MP", "CT", "効果"),
		column{key: "効果2", optional: true}, column{key: "発動条件", optional: true})
	partySkillColumns = cols("キャラ", "技名", "技Lv", "習得レベル", "対象", "物魔", "属性",
		"倍率1人", "倍率全員", "回復1人", "回復全員", "MP", "CT", "TP", "必要SP", "ステータス変化", "効果", "説明")
)

// EnemySkill は敵の技のシートの1行。
type EnemySkill struct {
	Name      string
	Power     int  // 倍率(%)。0ならダメージなし(効果だけ・何も起きない技)
	All       bool // 対象が全員
	Magic     bool // 魔攻と魔防で計算する
	MP        int
	CT        int // 使った後、次の番までの重さ(0〜100)
	Knockback int // 当たった味方の行動順を下げる量(0〜100)
	Repeat    bool
	Debuffs   []Debuff

	SealSeconds int  // 当たった味方が「たたかう」しか使えなくなる秒数
	HPToOne     bool // 当たった味方のHPを1にする

	MaxHPPercent int // 当たった味方の最大HPを、戦闘の間だけ元のこの%にする

	DrainNum, DrainDen int // 与えたダメージの DrainNum/DrainDen だけ、使った敵のHPを回復
	DrainMax           int // その上限(0なら無し)

	SelfHealPercent int // 使った敵のHPを最大HPのこの%回復
	SelfLoss        int // 使った敵のHPを減らす量
	SelfLossPercent int // 使った敵のHPを最大HPのこの%減らす
	TeamHealPercent int // 敵全体のHPを、それぞれの最大HPのこの%回復

	Self []StatEffect // 使った敵の能力の上げ下げ
	Team []StatEffect // 敵全体の能力の上げ下げ

	// CounterSeconds の間、使った敵は味方の攻撃に CounterSkill で反撃する
	// (空なら通常攻撃)。CounterBonus はその威力を上げる%。
	CounterSeconds int
	CounterBonus   int
	CounterSkill   string

	InvincibleSeconds int // 使った敵に攻撃が何も効かなくなる秒数

	// WeakSeconds の間、使った敵の物防・魔防が1になり(DefToOne)、受ける
	// ダメージがいつもの DamagePercent%になる(1000なら10倍)。
	WeakSeconds   int
	DefToOne      bool
	DamagePercent int

	GaugeToZero bool // 味方のTPゲージを0にする

	// いつ使うか。残りHPが MinHP%以上 BelowHP%未満のときだけ使う(BelowHP が
	// 0なら上は無し)。OnceBelow は、残りHPがこの%を下回った次の番に、戦闘で
	// 1回だけ使う。After は、この技を使った次の番に必ず使う。
	MinHP, BelowHP int
	OnceBelow      int
	After          string

	// Chance は、敵・ボスの技の列に%を書かなかったときに使う確率(%)。
	// 0 なら決まりの値は無く、技の列に%を書く。
	Chance int
}

// SkillRule は、敵・ボスの技の列を読むときに要る、技のいつ使うかの決まり。
// Chance は発動条件の%(0なら無し)。ほかは EnemySkill と同じ。
type SkillRule struct {
	Chance, MinHP, BelowHP, OnceBelow int
	After                             string
}

func (sk EnemySkill) rule() SkillRule {
	return SkillRule{Chance: sk.Chance, MinHP: sk.MinHP, BelowHP: sk.BelowHP, OnceBelow: sk.OnceBelow, After: sk.After}
}

// random は、確率で選ばれる技か(続きの技と、1回だけの技は確率を使わない)。
func (r SkillRule) random() bool { return r.After == "" && r.OnceBelow == 0 }

func (r SkillRule) usableAt(hpPercent int) bool {
	return hpPercent >= r.MinHP && (r.BelowHP == 0 || hpPercent < r.BelowHP)
}

// Debuff は技が当たった味方の能力を下げる効果。Stat は DebuffStats のどれか。
type Debuff struct {
	Stat             string
	Percent, Seconds int
}

// DebuffStats は効果の列で下げられる能力の名前。攻撃は物攻と魔攻、
// 防御は物防と魔防の両方。
var DebuffStats = []string{"物攻", "魔攻", "攻撃", "物防", "魔防", "防御"}

// BuffStats は味方の技の効果の列で上げられる能力の名前。
var BuffStats = []string{"物攻", "攻撃", "物防", "防御"}

// PartySkill は味方の技1つ(技Lvの行をまとめたもの)。
type PartySkill struct {
	Name        string
	UnlockLevel int
	Levels      [SkillLevels]PartySkillLevel
}

// 対象の列。
const (
	TargetSingle = "single"
	TargetAll    = "all"
	TargetBoth   = "both" // 使うときに1人か全員かを選ぶ
	TargetSelf   = "self"
)

// PartySkillLevel は味方の技のシートの1行(技の1つのレベル)。
type PartySkillLevel struct {
	Target                string // TargetSingle など
	Ally                  bool   // 味方に使う
	Magic                 bool   // 魔攻と魔防で計算する
	Element               string // none / fire / lightning / ice / wind
	PowerSingle, PowerAll int
	HealSingle, HealAll   float64 // 魔攻にかける回復の倍率
	MP, CT, TP, SP        int
	StatBonus             Player // 技Lvを上げたとき、ずっと上がる能力
	Effects               []StatEffect
	Description           string

	Knockback, KnockbackPerTG               int
	TGPowerLevel, TGPowerSingle, TGPowerAll int
	TGMPHealLevel, MPHealSingle, MPHealAll  int
	Scan, NonLethal, CritVsDefDown          bool
	ReviveHPPercent                         int
	DrainPercent, DrainMax                  int // 与えたダメージのこの%のMPを回復(最大DrainMax)
	CoverCount                              int
	CounterSeconds, CounterBonus            int
	GuardHPPercent, GuardCount              int
}

// StatEffect は能力を上げる・下げる効果。Up なら BuffStats、そうでなければ
// DebuffStats のどれか。PercentAll は全員に使ったときの%(0なら Percent)。
// Seconds が0なのは、かばうと一緒に使う(かばい終わるまで続く)ときだけ。
type StatEffect struct {
	Stat                         string
	Up                           bool
	Percent, PercentAll, Seconds int
}

// enemySkills は敵の技のシートを読む。
func (p *parser) enemySkills(s *sheet) []EnemySkill {
	if s == nil {
		return nil
	}
	if len(s.rows) == 0 {
		p.add("%s: 1行もありません", s.name)
		return nil
	}
	seen := map[string]int{}
	var noTarget []string
	out := []EnemySkill{}
	for _, r := range s.rows {
		name := s.get(r, "技名")
		if name == "" {
			p.add("%s %d行目: 技名が空です", s.name, r.line)
			continue
		}
		if strings.ContainsAny(name, ",，、/ 　") {
			p.add("%s %d行目: 技名「%s」に 、 , / 空白 は使えません(敵の技の列の区切りになるため)", s.name, r.line, name)
		}
		if prev := seen[name]; prev != 0 {
			p.add("%s %d行目: 「%s」は%d行目にもあります", s.name, r.line, name, prev)
			continue
		}
		seen[name] = r.line
		if s.table {
			out = append(out, p.checkEnemySkill(s, r, p.enemySkillTable(s, r, name)))
			continue
		}
		sk := EnemySkill{
			Name:  name,
			Power: p.num(s, r, "倍率", name),
			Magic: p.choice(s, r, "属性", name, []string{"物", "物理"}, []string{"魔", "魔法"}),
			MP:    p.num(s, r, "MP", name),
			CT:    p.num(s, r, "CT", name),
		}
		if s.get(r, "対象") != "" {
			sk.All = p.choice(s, r, "対象", name, []string{"単", "単体"}, []string{"全", "全体"})
		} else if enemyScopeRe.MatchString(s.get(r, "効果") + "、" + s.get(r, "効果2")) {
			// 自分や敵全体に使う技は味方を攻撃しないので、倍率は使わない。
			sk.Power = 0
		} else {
			noTarget = append(noTarget, fmt.Sprintf("%d行目(%s)", r.line, name))
		}
		if s.get(r, "発動条件") != "" {
			before := len(p.problems)
			sk.Chance = p.percent(s, r, "発動条件", name)
			if len(p.problems) > before {
				sk.Chance = -1 // 書きまちがい。敵の技の列で「確率がありません」と重ねて言わない
			}
		}
		if sk.Power < 0 {
			p.add("%s %d行目(%s): 倍率は0以上にしてください(0ならダメージなし)", s.name, r.line, name)
		}
		for _, key := range []string{"効果", "効果2"} {
			effectText(p, s, r, name, key, enemyEffectText(s.get(r, key)), enemyEffectRules, &sk)
		}
		if sk.MaxHPPercent > 100 {
			p.add("%s %d行目(%s): 最大HPは元より大きくできません", s.name, r.line, name)
		}
		if sk.WeakSeconds == 0 && (sk.DefToOne || sk.DamagePercent > 0) {
			sk.WeakSeconds = EnemyTimedDefault
		}
		out = append(out, p.checkEnemySkill(s, r, sk))
	}
	if n := len(noTarget); n > 0 {
		// 見出しのまちがいだと何十行も同じことになるので、1つにまとめる。
		if n > 3 {
			noTarget = append(noTarget[:3], fmt.Sprintf("ほか%d行", n-3))
		}
		p.add("%s %s: 対象が空です(単 か 全。自分や敵全体に使う技なら、「効果2」の列に「対象:自分」「対象:敵全体」と書きます。右の列の見出しが「メモ」なら「効果2」に直してください)", s.name, strings.Join(noTarget, "、"))
	}
	for i := range out {
		sk := &out[i]
		if sk.CounterSkill != "" && seen[sk.CounterSkill] == 0 {
			// 「スマッシュ」とだけ書いて「スマッシュ=Ω」を指してもよい。
			for _, other := range out {
				if strings.HasPrefix(other.Name, sk.CounterSkill+"=") {
					sk.CounterSkill = other.Name
					break
				}
			}
		}
		if sk.CounterSkill != "" && seen[sk.CounterSkill] == 0 {
			p.add("%s %d行目(%s): カウンター攻撃の「%s」という技はありません", s.name, seen[sk.Name], sk.Name, sk.CounterSkill)
		}
		if sk.After != "" && seen[sk.After] == 0 {
			p.add("%s %d行目(%s): 続きの技の、元の「%s」という技はありません", s.name, seen[sk.Name], sk.Name, sk.After)
		}
	}
	return out
}

// checkEnemySkill は、どちらの形のシートでも同じ決まりを調べる。
func (p *parser) checkEnemySkill(s *sheet, r row, sk EnemySkill) EnemySkill {
	p.mpCT(s, r, sk.Name, sk.MP, sk.CT)
	if sk.Knockback > 100 {
		p.add("%s %d行目(%s): ノックバックは100までにしてください", s.name, r.line, sk.Name)
	}
	if sk.BelowHP > 0 && sk.MinHP >= sk.BelowHP {
		p.add("%s %d行目(%s): 残りHPの書き方だと、使えるときがありません(%d%%以上%d%%未満)", s.name, r.line, sk.Name, sk.MinHP, sk.BelowHP)
	}
	return sk
}

var (
	// enemyScopeRe は、その列の効果をだれに使うかの書き方。
	enemyScopeRe = regexp.MustCompile(`[/／、]?\s*対象[:：](自分|敵全体)`)

	statNames      = `(?:` + strings.Join(DebuffStats, "|") + `)`
	scopedStatRe   = regexp.MustCompile(`(?:自身の|敵全体の|対象の)?(` + statNames + `(?:・` + statNames + `)*を\d+%)`)
	scopedMaxHPRe  = regexp.MustCompile(`(?:自身の|敵全体の)?最大HP[のを](\d+%)`)
	severalStatsRe = regexp.MustCompile(`(自身の|敵全体の|対象の)?(` + statNames + `(?:・` + statNames + `)+)(を\d+%(?:下げる|ダウン|上げる|アップ)(?:\(\d+秒\))?)`)
)

// enemyEffectText は敵の技の効果の列を、enemyEffectRules の言い方にそろえる。
// 「物防を90%下げる/対象:自分」は「自身の物防を90%下げる」に、「物攻・魔攻・
// 魔防を20%下げる」は1つずつに分ける。
func enemyEffectText(text string) string {
	text = halfWidth.Replace(text)
	if m := enemyScopeRe.FindStringSubmatch(text); m != nil {
		who := "自身の"
		if m[1] == "敵全体" {
			who = "敵全体の"
		}
		text = enemyScopeRe.ReplaceAllString(text, "")
		text = scopedStatRe.ReplaceAllString(text, who+"$1")
		text = scopedMaxHPRe.ReplaceAllString(text, who+"HPを$1")
	}
	text = bothStats.Replace(text)
	return severalStatsRe.ReplaceAllStringFunc(text, func(match string) string {
		m := severalStatsRe.FindStringSubmatch(match)
		stats := strings.Split(m[2], "・")
		for i, stat := range stats {
			stats[i] = m[1] + stat + m[3]
		}
		return strings.Join(stats, "、")
	})
}

func (p *parser) mpCT(s *sheet, r row, label string, mp, ct int) {
	if mp < 0 {
		p.add("%s %d行目(%s): MPはマイナスにできません", s.name, r.line, label)
	}
	if ct < 0 || ct > 100 {
		p.add("%s %d行目(%s): CTは0〜100にしてください(今は%d)", s.name, r.line, label, ct)
	}
}

// partySkills は味方の技のシートを読む。キャラごとに、gameNames の技が
// ちょうど1つずつ、技Lv1〜SkillLevelsの行を持つこと。並びはシートの順。
func (p *parser) partySkills(s *sheet, gameNames [PartySize][]string) [][]PartySkill {
	if s == nil {
		return nil
	}
	out := make([][]PartySkill, PartySize)
	type key struct {
		slot int
		name string
	}
	lvKey, unlockKey := "技Lv", "習得レベル"
	if s.table {
		lvKey, unlockKey = "Lv", "習得"
		fillPartyRows(s)
	}
	index := map[key]int{}  // 技→out[slot]の何番目か
	seen := map[key][]int{} // 技→技Lvごとの行番号
	for _, r := range s.rows {
		slot := p.slot(s, r)
		name := s.get(r, "技名")
		if slot == 0 {
			continue
		}
		if name == "" {
			p.add("%s %d行目: 技名が空です", s.name, r.line)
			continue
		}
		label := SlotNames[slot-1] + "の" + name
		if !slices.Contains(gameNames[slot-1], name) {
			p.add("%s %d行目: %sの技に「%s」はありません(技の名前は絵や音とつながっているので変えられません。今の技: %s)",
				s.name, r.line, SlotNames[slot-1], name, strings.Join(gameNames[slot-1], "・"))
			continue
		}
		lvCell := halfWidth.Replace(s.get(r, lvKey))
		lv, err := strconv.Atoi(lvCell)
		if err != nil || lv < 1 || lv > SkillLevels {
			p.add("%s %d行目(%s): 技Lvの「%s」は1〜%dにしてください", s.name, r.line, label, s.get(r, lvKey), SkillLevels)
			continue
		}
		k := key{slot - 1, name}
		i, ok := index[k]
		if !ok {
			i = len(out[slot-1])
			index[k] = i
			seen[k] = make([]int, SkillLevels)
			out[slot-1] = append(out[slot-1], PartySkill{Name: name})
		}
		if prev := seen[k][lv-1]; prev != 0 {
			p.add("%s %d行目: %s Lv%d は%d行目にもあります", s.name, r.line, label, lv, prev)
			continue
		}
		seen[k][lv-1] = r.line
		label += "Lv" + strconv.Itoa(lv)
		sk := &out[slot-1][i]
		if lv == 1 {
			sk.UnlockLevel = p.num(s, r, unlockKey, label)
			if sk.UnlockLevel < 1 || sk.UnlockLevel > PlayerLevels {
				p.add("%s %d行目(%s): 習得レベルは1〜%dにしてください", s.name, r.line, label, PlayerLevels)
			}
		}
		sk.Levels[lv-1] = p.partySkillLevel(s, r, label)
	}
	for slot, names := range gameNames {
		for _, name := range names {
			lines, ok := seen[key{slot, name}]
			if !ok {
				p.add("%s: %sの「%s」の行がありません", s.name, SlotNames[slot], name)
				continue
			}
			for lv, line := range lines {
				if line == 0 {
					p.add("%s: %sの「%s」の技Lv%d の行がありません", s.name, SlotNames[slot], name, lv+1)
				}
			}
		}
	}
	return out
}

var partyTargets = map[string]struct {
	target string
	ally   bool
}{
	"敵1人": {TargetSingle, false}, "敵全員": {TargetAll, false}, "敵1人か全員": {TargetBoth, false},
	"味方1人": {TargetSingle, true}, "味方全員": {TargetAll, true}, "味方1人か全員": {TargetBoth, true},
	"自分": {TargetSelf, false},
}

// PartyTargetNames は対象の列に書ける言葉(並びは説明用)。
var PartyTargetNames = []string{"敵1人", "敵全員", "敵1人か全員", "味方1人", "味方全員", "味方1人か全員", "自分"}

// PartyStatNames はステータス変化に書く能力の名前。
var PartyStatNames = []string{"HP", "MP", "物攻", "魔攻", "物防", "魔防", "素早さ", "運"}

func (p *parser) partySkillLevel(s *sheet, r row, label string) PartySkillLevel {
	var l PartySkillLevel
	t, ok := partyTargets[s.get(r, "対象")]
	if !ok {
		p.add("%s %d行目(%s): 対象の「%s」がわかりません(%s)", s.name, r.line, label, s.get(r, "対象"), strings.Join(PartyTargetNames, " / "))
	}
	l.Target, l.Ally = t.target, t.ally
	if s.get(r, "物魔") != "" {
		l.Magic = p.choice(s, r, "物魔", label, []string{"物", "物理"}, []string{"魔", "魔法"})
	}
	l.Element = p.element(s, r, label)
	if s.table {
		p.partySkillTable(s, r, label, &l)
	} else {
		p.partySkillText(s, r, label, &l)
	}
	p.mpCT(s, r, label, l.MP, l.CT)
	if strings.HasSuffix(label, "Lv1") {
		if l.SP != 0 {
			p.add("%s %d行目(%s): 必要SPはLv2から書きます(Lv1は覚えたときに使えるため)", s.name, r.line, label)
		}
	} else if l.SP < 1 {
		p.add("%s %d行目(%s): 必要SPを1以上にしてください", s.name, r.line, label)
	}
	for _, e := range l.Effects {
		if e.Seconds == 0 && l.CoverCount == 0 {
			p.add("%s %d行目(%s): 効果の%sに秒数を書いてください", s.name, r.line, label, e.Stat)
		}
	}
	return l
}

// partySkillText は、効果を文で書く形の味方の技のシートの1行を読む。
func (p *parser) partySkillText(s *sheet, r row, label string, l *PartySkillLevel) {
	l.PowerSingle = p.optNum(s, r, "倍率1人", label)
	l.PowerAll = p.optNum(s, r, "倍率全員", label)
	l.HealSingle = p.optFloat(s, r, "回復1人", label)
	l.HealAll = p.optFloat(s, r, "回復全員", label)
	l.MP = p.num(s, r, "MP", label)
	l.CT = p.num(s, r, "CT", label)
	l.TP = p.num(s, r, "TP", label)
	l.SP = p.optNum(s, r, "必要SP", label)
	l.Description = s.get(r, "説明")
	p.statBonus(s, r, label, &l.StatBonus)
	effects(p, s, r, label, "効果", partyEffectRules, l)
}

// optNum は空なら0の整数の列を読む。
func (p *parser) optNum(s *sheet, r row, key, label string) int {
	if s.get(r, key) == "" {
		return 0
	}
	return p.num(s, r, key, label)
}

func (p *parser) optFloat(s *sheet, r row, key, label string) float64 {
	cell := halfWidth.Replace(s.get(r, key))
	if cell == "" {
		return 0
	}
	v, err := strconv.ParseFloat(cell, 64)
	if err != nil || v < 0 {
		p.add("%s %d行目(%s): %s の「%s」は 0.5 のような数にしてください", s.name, r.line, label, key, cell)
	}
	return v
}

// statBonus はステータス変化の列(例: 物攻+20、魔防+10)を読む。
func (p *parser) statBonus(s *sheet, r row, label string, out *Player) {
	fields := map[string]*int{
		"HP": &out.HP, "MP": &out.MP, "物攻": &out.PhysAtk, "魔攻": &out.MagicAtk,
		"物防": &out.PhysDef, "魔防": &out.MagicDef, "素早さ": &out.Spd, "運": &out.Luck,
	}
	cell := halfWidth.Replace(s.get(r, "ステータス変化"))
	for _, part := range strings.FieldsFunc(cell, func(c rune) bool { return strings.ContainsRune("、,/ 　\n", c) }) {
		m := statBonusRe.FindStringSubmatch(part)
		if m == nil || fields[m[1]] == nil {
			p.add("%s %d行目(%s): ステータス変化の「%s」は 物攻+20 のように書いてください(%s)", s.name, r.line, label, part, strings.Join(PartyStatNames, "・"))
			continue
		}
		v, _ := strconv.Atoi(m[2])
		*fields[m[1]] += v
	}
}

var statBonusRe = regexp.MustCompile(`^(.+?)\+(\d+)$`)

// choice は2択の列を読む。second のどれかならtrue。
func (p *parser) choice(s *sheet, r row, key, label string, first, second []string) bool {
	cell := s.get(r, key)
	if slices.Contains(first, cell) {
		return false
	}
	if slices.Contains(second, cell) {
		return true
	}
	p.add("%s %d行目(%s): %sの「%s」がわかりません(%s か %s)", s.name, r.line, label, key, cell, first[0], second[0])
	return false
}

// halfWidth は全角の数字・記号を半角にする(スマホで打つと全角になりやすい)。
var halfWidth = strings.NewReplacer(
	"０", "0", "１", "1", "２", "2", "３", "3", "４", "4",
	"５", "5", "６", "6", "７", "7", "８", "8", "９", "9",
	"％", "%", "（", "(", "）", ")", "，", ",", "＋", "+", "／", "/", "．", ".",
)

// percent は「70%」のような確率(0〜100)を読む。%は付けなくてもよい。
func (p *parser) percent(s *sheet, r row, key, label string) int {
	cell := halfWidth.Replace(s.get(r, key))
	v, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(cell, "%")))
	if err != nil || v < 0 || v > 100 {
		p.add("%s %d行目(%s): %sの「%s」は 70%% のように0〜100%%で書いてください", s.name, r.line, label, key, s.get(r, key))
		return 0
	}
	return v
}

// effectRule は効果の列に書ける言い方の1つ。apply には見つかった言葉
// (w)と、それを数字にしたもの(n、数字でなければ0)を渡す。
type effectRule[T any] struct {
	re    *regexp.Regexp
	apply func(w []string, n []int, sk *T)
}

func rule[T any](pattern string, apply func(w []string, n []int, sk *T)) effectRule[T] {
	return effectRule[T]{regexp.MustCompile(pattern), apply}
}

// bothStats は「物攻・魔攻」のように2つ並べた書き方を、両方を表す1語に直す。
var bothStats = strings.NewReplacer(
	"物攻・魔攻", "攻撃", "魔攻・物攻", "攻撃",
	"物防・魔防", "防御", "魔防・物防", "防御",
)

// effects は効果の列(key)を読む。いくつか書くときは「、」か改行で区切る。
// rules に無い言い方は、ゲームがまだできないものとして p.unsupported に
// 入れる(その効果は無いものとして読み進める)。
func effects[T any](p *parser, s *sheet, r row, label, key string, rules []effectRule[T], sk *T) {
	effectText(p, s, r, label, key, bothStats.Replace(halfWidth.Replace(s.get(r, key))), rules, sk)
}

func effectText[T any](p *parser, s *sheet, r row, label, key, text string, rules []effectRule[T], sk *T) {
	for _, rl := range rules {
		text = rl.re.ReplaceAllStringFunc(text, func(match string) string {
			w := rl.re.FindStringSubmatch(match)
			n := make([]int, len(w))
			for i, v := range w {
				n[i], _ = strconv.Atoi(v)
			}
			rl.apply(w, n, sk)
			return "、"
		})
	}
	for _, rest := range strings.FieldsFunc(text, func(c rune) bool {
		return strings.ContainsRune("、。,. 　\t\r\n・", c)
	}) {
		p.unsupported = append(p.unsupported, s.name+" "+strconv.Itoa(r.line)+"行目("+label+"): "+key+"の「"+rest+"」はゲームがまだできません")
	}
}

var (
	debuffPattern = `(?:対象の)?(` + strings.Join(DebuffStats, "|") + `)を(\d+)%(?:\(全員なら(\d+)%\))?(?:下げる|ダウン)(?:\((\d+)秒\))?`
	buffPattern   = `(?:対象の)?(` + strings.Join(BuffStats, "|") + `)を(\d+)%(?:\(全員なら(\d+)%\))?(?:上げる|アップ)(?:\((\d+)秒\))?`

	// 敵の技だけの言い方。敵が能力を上げるのは自分か敵全体なので、
	// 「自身の」を省いた「上げる」も自分のこと。
	enemyTeamUpPattern   = `敵全体の(` + strings.Join(BuffStats, "|") + `)を(\d+)%(?:上げる|アップ)(?:\((\d+)秒\))?`
	enemySelfUpPattern   = `(?:自身の)?(` + strings.Join(BuffStats, "|") + `)を(\d+)%(?:上げる|アップ)(?:\((\d+)秒\))?`
	enemySelfDownPattern = `自身の(` + strings.Join(DebuffStats, "|") + `)を(\d+)%(?:下げる|ダウン)(?:\((\d+)秒\))?`
)

// EnemyTimedDefault は、敵の技の効果に秒数を書かなかったときの秒数。
const EnemyTimedDefault = 15

func secondsOr(n int) int {
	if n == 0 {
		return EnemyTimedDefault
	}
	return n
}

var enemyEffectRules = []effectRule[EnemySkill]{
	rule(`残りHPが(\d+)%以上(\d+)%未満の時は発動しない`, func(w []string, n []int, sk *EnemySkill) { sk.BelowHP, sk.MinHP = n[1], n[2] }),
	rule(`残りHPが(\d+)%未満の時は発動しない`, func(w []string, n []int, sk *EnemySkill) { sk.MinHP = n[1] }),
	rule(`残りHPが(\d+)%以上の時は発動しない`, func(w []string, n []int, sk *EnemySkill) { sk.BelowHP = n[1] }),
	rule(`残りHPが(\d+)%未満になった時に1回だけ発動`, func(w []string, n []int, sk *EnemySkill) { sk.OnceBelow = n[1] }),
	rule(`([^、,\s]+)の発動後だけ発動`, func(w []string, n []int, sk *EnemySkill) { sk.After = w[1] }),
	rule(`最大HPを(\d+)/(\d+)にする`, func(w []string, n []int, sk *EnemySkill) { sk.MaxHPPercent = n[1] * 100 / max(n[2], 1) }),
	rule(`TPを0にする`, func(w []string, n []int, sk *EnemySkill) { sk.GaugeToZero = true }),
	rule(`(?:自身を)?無敵状態にする(?:\((\d+)秒\))?`, func(w []string, n []int, sk *EnemySkill) { sk.InvincibleSeconds = secondsOr(n[1]) }),
	rule(`(?:自身の)?防御を1にする(?:\((\d+)秒\))?`, func(w []string, n []int, sk *EnemySkill) {
		sk.DefToOne, sk.WeakSeconds = true, max(sk.WeakSeconds, n[1])
	}),
	rule(`受けるダメージが(\d+)倍になる(?:\((\d+)秒\))?`, func(w []string, n []int, sk *EnemySkill) {
		sk.DamagePercent, sk.WeakSeconds = n[1]*100, max(sk.WeakSeconds, n[2])
	}),
	rule(`(\d+)秒カウンター(?:\(威力\+(\d+)%\))?`, func(w []string, n []int, sk *EnemySkill) { sk.CounterSeconds, sk.CounterBonus = n[1], n[2] }),
	rule(`(?:対象を)?(\d+)ノックバック`, func(w []string, n []int, sk *EnemySkill) { sk.Knockback = n[1] }),
	rule(`(?:この技をした直後[、,]?)?もう(?:1|一)回この技を(?:やる|使う)`, func(w []string, n []int, sk *EnemySkill) { sk.Repeat = true }),
	rule(`(?:対象を)?通常攻撃しか使えないようにする(?:\((\d+)秒\))?`, func(w []string, n []int, sk *EnemySkill) { sk.SealSeconds = secondsOr(n[1]) }),
	rule(`(?:対象の)?HPを1にする`, func(w []string, n []int, sk *EnemySkill) { sk.HPToOne = true }),
	rule(`与ダメージの(\d+)%を回復(?:する)?`, func(w []string, n []int, sk *EnemySkill) { sk.DrainNum, sk.DrainDen = n[1], 100 }),
	rule(`(?:与えた)?ダメージの(\d+)/(\d+)のHPを回復(?:する)?(?:\(最大(\d+)\))?`, func(w []string, n []int, sk *EnemySkill) {
		sk.DrainNum, sk.DrainDen, sk.DrainMax = n[1], max(n[2], 1), n[3]
	}),
	rule(`敵全体のHPを(\d+)%回復(?:する)?`, func(w []string, n []int, sk *EnemySkill) { sk.TeamHealPercent = n[1] }),
	rule(`自身のHPを(\d+)%回復(?:する)?`, func(w []string, n []int, sk *EnemySkill) { sk.SelfHealPercent = n[1] }),
	rule(`自身のHP[をの](\d+)%を?(?:下げる|減らす)`, func(w []string, n []int, sk *EnemySkill) { sk.SelfLossPercent = n[1] }),
	rule(`(?:この技を使った直後[、,]?)?自身のHPを(\d+)(?:下げる|減らす)`, func(w []string, n []int, sk *EnemySkill) { sk.SelfLoss = n[1] }),
	rule(`自身をカウンター状態にする(?:\((\d+)秒\))?`, func(w []string, n []int, sk *EnemySkill) { sk.CounterSeconds = secondsOr(n[1]) }),
	rule(`カウンター攻撃は([^、\s]+)で`, func(w []string, n []int, sk *EnemySkill) { sk.CounterSkill = w[1] }),
	rule(enemyTeamUpPattern, func(w []string, n []int, sk *EnemySkill) {
		sk.Team = append(sk.Team, StatEffect{Stat: w[1], Up: true, Percent: n[2], Seconds: secondsOr(n[3])})
	}),
	rule(enemySelfUpPattern, func(w []string, n []int, sk *EnemySkill) {
		sk.Self = append(sk.Self, StatEffect{Stat: w[1], Up: true, Percent: n[2], Seconds: secondsOr(n[3])})
	}),
	rule(enemySelfDownPattern, func(w []string, n []int, sk *EnemySkill) {
		sk.Self = append(sk.Self, StatEffect{Stat: w[1], Percent: n[2], Seconds: secondsOr(n[3])})
	}),
	rule(debuffPattern, func(w []string, n []int, sk *EnemySkill) {
		sk.Debuffs = append(sk.Debuffs, Debuff{Stat: w[1], Percent: n[2], Seconds: secondsOr(n[4])})
	}),
}

var partyEffectRules = []effectRule[PartySkillLevel]{
	rule(`(?:対象を)?(\d+)ノックバック(?:\(TGレベルが1上がるごとに\+(\d+)\))?`, func(w []string, n []int, l *PartySkillLevel) {
		l.Knockback, l.KnockbackPerTG = n[1], n[2]
	}),
	rule(`TGレベル(\d+)以上で倍率1人(\d+)`, func(w []string, n []int, l *PartySkillLevel) { l.TGPowerLevel, l.TGPowerSingle = n[1], n[2] }),
	rule(`TGレベル(\d+)以上で倍率全員(\d+)`, func(w []string, n []int, l *PartySkillLevel) { l.TGPowerLevel, l.TGPowerAll = n[1], n[2] }),
	rule(`TGレベル(\d+)以上でMPも(\d+)回復(?:\(全員なら(\d+)\))?`, func(w []string, n []int, l *PartySkillLevel) {
		l.TGMPHealLevel, l.MPHealSingle, l.MPHealAll = n[1], n[2], n[3]
	}),
	rule(`HPと弱点を調べる`, func(w []string, n []int, l *PartySkillLevel) { l.Scan = true }),
	rule(`倒せない`, func(w []string, n []int, l *PartySkillLevel) { l.NonLethal = true }),
	rule(`HP(\d+)%で復活させる`, func(w []string, n []int, l *PartySkillLevel) { l.ReviveHPPercent = n[1] }),
	rule(`ダメージの1/(\d+)のMPを回復\(最大(\d+)\)`, func(w []string, n []int, l *PartySkillLevel) {
		l.DrainPercent, l.DrainMax = max(100/max(n[1], 1), 1), n[2]
	}),
	rule(`物防が下がった敵には確定クリティカル`, func(w []string, n []int, l *PartySkillLevel) { l.CritVsDefDown = true }),
	rule(`単体攻撃を(\d+)回かばう`, func(w []string, n []int, l *PartySkillLevel) { l.CoverCount = n[1] }),
	rule(`(\d+)秒カウンター(?:\(威力\+(\d+)%\))?`, func(w []string, n []int, l *PartySkillLevel) {
		l.CounterSeconds, l.CounterBonus = n[1], n[2]
	}),
	rule(`HPが(\d+)%以下になる攻撃を(\d+)回無効`, func(w []string, n []int, l *PartySkillLevel) { l.GuardHPPercent, l.GuardCount = n[1], n[2] }),
	rule(debuffPattern, func(w []string, n []int, l *PartySkillLevel) {
		l.Effects = append(l.Effects, StatEffect{Stat: w[1], Percent: n[2], PercentAll: n[3], Seconds: n[4]})
	}),
	rule(buffPattern, func(w []string, n []int, l *PartySkillLevel) {
		l.Effects = append(l.Effects, StatEffect{Stat: w[1], Up: true, Percent: n[2], PercentAll: n[3], Seconds: n[4]})
	}),
}

// EnemyEffectExamples・PartyEffectExamples は、効果を文で書く形の書き方(説明用)。
var (
	EnemyEffectExamples = []string{
		"対象を20ノックバック",
		"この技をした直後、もう1回この技をやる",
		"物防を10%下げる(10秒)  ※物攻・魔攻・攻撃(両方)・物防・魔防・防御(両方)",
		"通常攻撃しか使えないようにする(15秒) / HPを1にする",
		"与ダメージの50%を回復 / 自身のHPを20%回復 / 敵全体のHPを30%回復",
		"自身のHPを200減らす / 自身のHPを10%下げる",
		"自身の物攻を100%上げる(30秒) / 自身の防御を50%下げる(15秒) / 敵全体の攻撃を30%上げる(15秒)",
		"20秒カウンター(威力+25%)カウンター攻撃は剣撃で/対象:自分",
		"物攻・魔攻を30%上げる(15秒)/対象:敵全体 / 最大HPの30%回復/対象:自分  ※「/対象:自分」「/対象:敵全体」でだれに使うかを書く",
		"与えたダメージの1/2のHPを回復(最大100) / 最大HPを3/4にする / TPを0にする",
		"無敵状態にする(20秒)/対象:自分 / 物防・魔防を1にする(20秒)、受けるダメージが10倍になる/対象:自分",
		"剣撃の発動後だけ発動 / 残りHPが80%以上60%未満の時は発動しない / 残りHPが20%未満になった時に1回だけ発動",
	}
	PartyEffectExamples = []string{
		"魔防を10%下げる(10秒) / 魔防を10%(全員なら5%)下げる(10秒)  ※物攻・魔攻・攻撃・物防・魔防・防御",
		"物攻を20%上げる(20秒)  ※物攻・攻撃(両方)・物防・防御(両方)。かばうと一緒なら秒数なし=かばい終わるまで",
		"対象を7ノックバック(TGレベルが1上がるごとに+2)",
		"TGレベル5以上で倍率全員300  ※倍率1人 も可",
		"TGレベル4以上でMPも10回復(全員なら5)",
		"HPと弱点を調べる / 倒せない / 物防が下がった敵には確定クリティカル",
		"HP25%で復活させる",
		"ダメージの1/20のMPを回復(最大10)",
		"単体攻撃を3回かばう",
		"20秒カウンター(威力+25%)",
		"HPが10%以下になる攻撃を1回無効",
	}
)
