package statsheet

import (
	"cmp"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SkillLevels は味方の技のレベルの数(skill.goのMaxSkillLevelと合わせる)。
const SkillLevels = 3

// EnemySkill は敵の技のシートの1行。
type EnemySkill struct {
	Name      string
	Power     int  // 倍率(%)。0ならダメージなし(効果だけ・何も起きない技)
	All       bool // 対象が全員
	Magic     bool // 魔攻と魔防で計算する
	CT        int  // 使った後、次の番までの重さ(0〜100)
	Knockback int  // 当たった味方の行動順を下げる量(0〜100)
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
	// Party は、技の対象ではなく、味方全員の能力を下げる効果(効果の対象が味方全員)。
	Party []StatEffect

	// CounterSeconds の間、使った敵は味方の攻撃に CounterSkill で反撃する
	// (空なら通常攻撃)。CounterBonus はその威力を上げる%。
	CounterSeconds int
	CounterBonus   int
	CounterSkill   string

	InvincibleSeconds int // 使った敵に攻撃が何も効かなくなる秒数

	GaugeToZero bool // 味方のTPゲージを0にする

	// いつ使うか。残りHPが MinHP%以上 BelowHP%未満のときだけ使う(BelowHP が
	// 0なら上は無し)。OnceBelow は、残りHPがこの%を下回った次の番に、戦闘で
	// 1回だけ使う。After は、この技を使った次の番に必ず使う。
	MinHP, BelowHP int
	OnceBelow      int
	After          string
}

// SkillRule は、敵・ボスの技の列を読むときに要る、技のいつ使うかの決まり。
// 中身は EnemySkill と同じ。
type SkillRule struct {
	MinHP, BelowHP, OnceBelow int
	After                     string
}

func (sk EnemySkill) rule() SkillRule {
	return SkillRule{MinHP: sk.MinHP, BelowHP: sk.BelowHP, OnceBelow: sk.OnceBelow, After: sk.After}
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
var BuffStats = []string{"物攻", "魔攻", "攻撃", "物防", "魔防", "防御"}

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
// To は味方の技だけで、技の対象とちがう相手にかけるときの相手(EffectSelf など)。
type StatEffect struct {
	Stat                         string
	Up                           bool
	To                           string
	Percent, PercentAll, Seconds int
}

// StatEffect.To。空なら技の対象と同じ。
const (
	EffectSelf    = "self"
	EffectAllies  = "allies"  // 味方全員
	EffectEnemies = "enemies" // 敵全員
)

var effectTos = map[string]string{"自分": EffectSelf, "味方全員": EffectAllies, "敵全員": EffectEnemies}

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
		out = append(out, p.checkEnemySkill(s, r, p.enemySkillTable(s, r, name)))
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

// checkEnemySkill は、数の範囲を調べる。
func (p *parser) checkEnemySkill(s *sheet, r row, sk EnemySkill) EnemySkill {
	p.checkCT(s, r, sk.Name, sk.CT)
	if sk.Knockback > 100 {
		p.add("%s %d行目(%s): ノックバックは100までにしてください", s.name, r.line, sk.Name)
	}
	if sk.BelowHP > 0 && sk.MinHP >= sk.BelowHP {
		p.add("%s %d行目(%s): 残りHPの書き方だと、使えるときがありません(%d%%以上%d%%未満)", s.name, r.line, sk.Name, sk.MinHP, sk.BelowHP)
	}
	return sk
}

func (p *parser) checkCT(s *sheet, r row, label string, ct int) {
	if ct < 0 || ct > 100 {
		p.add("%s %d行目(%s): CTは0〜100にしてください(今は%d)", s.name, r.line, label, ct)
	}
}

// WaitWho と WaitName は、4人全員が「たいき」したときの攻撃の行の、キャラと技名。
const (
	WaitWho  = "全員"
	WaitName = "たいき"
)

// partySkills は味方の技のシートを読む。キャラごとに、gameNames の技が
// ちょうど1つずつ、技Lv1〜SkillLevelsの行を持つこと。並びはシートの順。
// wait は「たいき」の攻撃の行(無ければnil)。
func (p *parser) partySkills(s *sheet, gameNames [PartySize][]string) (skills [][]PartySkill, wait *PartySkillLevel) {
	if s == nil {
		return nil, nil
	}
	waitLine := 0
	out := make([][]PartySkill, PartySize)
	type key struct {
		slot int
		name string
	}
	fillPartyRows(s)
	index := map[key]int{}  // 技→out[slot]の何番目か
	seen := map[key][]int{} // 技→技Lvごとの行番号
	for _, r := range s.rows {
		if s.get(r, "キャラ") == WaitWho {
			if waitLine != 0 {
				p.add("%s %d行目: %sの行は%d行目にもあります", s.name, r.line, WaitWho, waitLine)
				continue
			}
			waitLine = r.line
			wait = p.waitAttack(s, r)
			continue
		}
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
		lvCell := halfWidth.Replace(s.get(r, "Lv"))
		lv, err := strconv.Atoi(lvCell)
		if err != nil || lv < 1 || lv > SkillLevels {
			p.add("%s %d行目(%s): Lvの「%s」は1〜%dにしてください", s.name, r.line, label, s.get(r, "Lv"), SkillLevels)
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
			sk.UnlockLevel = p.num(s, r, "習得", label)
			if sk.UnlockLevel < 1 || sk.UnlockLevel > PlayerLevels {
				p.add("%s %d行目(%s): 習得は1〜%dにしてください", s.name, r.line, label, PlayerLevels)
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
					p.add("%s: %sの「%s」の Lv%d の行がありません", s.name, SlotNames[slot], name, lv+1)
				}
			}
		}
	}
	return out, wait
}

// waitAttack は「たいき」の攻撃の行を読む。倍率は、4人の攻撃を足した数にかける。
func (p *parser) waitAttack(s *sheet, r row) *PartySkillLevel {
	label := WaitWho + "の" + WaitName
	bad := func(format string, args ...any) {
		p.add("%s %d行目(%s): "+format, append([]any{s.name, r.line, label}, args...)...)
	}
	if s.get(r, "技名") != WaitName {
		bad("キャラが%sの行の技名は「%s」にしてください", WaitWho, WaitName)
		return nil
	}
	l := p.partySkillRow(s, r, label)
	switch {
	case l.Target == "": // 対象のまちがいは、もう出ている
	case l.Ally || l.Target != TargetSingle && l.Target != TargetAll:
		bad("対象は 敵1人 か 敵全員 にしてください")
	case l.PowerSingle+l.PowerAll == 0:
		bad("「1人の倍率」(敵全員なら「全員の倍率」)を1以上にしてください")
	}
	for _, key := range []string{"Lv", "習得", "MP", "SP", "HP+", "MP+", "物攻+", "魔攻+", "物防+", "魔防+", "素早さ+", "運+"} {
		if s.get(r, key) != "" {
			bad("%s は使いません(空にしてください)", key)
		}
	}
	// 使えるものを全部どけて、何か残れば、たいきでは使えない効果がある。
	rest := l
	rest.Target, rest.Ally, rest.Magic, rest.Element, rest.PowerSingle, rest.PowerAll = "", false, false, "", 0, 0
	rest.HealSingle, rest.HealAll, rest.MP, rest.CT, rest.TP, rest.SP, rest.StatBonus, rest.Description = 0, 0, 0, 0, 0, 0, Player{}, ""
	rest.Knockback, rest.KnockbackPerTG, rest.TGPowerLevel, rest.TGPowerSingle, rest.TGPowerAll = 0, 0, 0, 0, 0
	rest.Effects = nil
	if slices.ContainsFunc(l.Effects, func(e StatEffect) bool { return e.To != "" }) {
		bad("%sの効果は、技の対象にだけかかります(効果の対象は空にしてください)", WaitName)
	}
	if !reflect.DeepEqual(rest, PartySkillLevel{}) || slices.ContainsFunc(l.Effects, func(e StatEffect) bool { return e.Up }) {
		bad("%sで使える効果は、〇〇ダウン・ゲージLvごとにノック+・ゲージLv5以上で倍率 だけです", WaitName)
	}
	return &l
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

func (p *parser) partySkillLevel(s *sheet, r row, label string) PartySkillLevel {
	l := p.partySkillRow(s, r, label)
	if strings.HasSuffix(label, "Lv1") {
		if l.SP != 0 {
			p.add("%s %d行目(%s): SPはLv2から書きます(Lv1は覚えたときに使えるため)", s.name, r.line, label)
		}
	} else if l.SP < 1 {
		p.add("%s %d行目(%s): SPを1以上にしてください", s.name, r.line, label)
	}
	for _, e := range l.Effects {
		atEnemy := e.To == EffectEnemies || e.To == "" && !l.Ally && l.Target != TargetSelf && l.Target != ""
		if e.Up && atEnemy {
			p.add("%s %d行目(%s): 「%sアップ」は、敵には使えません(効果の対象を 自分 か 味方全員 にしてください)", s.name, r.line, label, StatLabel(e.Stat))
		}
	}
	return l
}

// partySkillRow は、SPの決まりのほかを読む。
func (p *parser) partySkillRow(s *sheet, r row, label string) PartySkillLevel {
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
	p.partySkillTable(s, r, label, &l)
	if l.MP < 0 {
		p.add("%s %d行目(%s): MPはマイナスにできません", s.name, r.line, label)
	}
	p.checkCT(s, r, label, l.CT)
	for _, e := range l.Effects {
		if e.Seconds == 0 && (l.CoverCount == 0 || e.To != "") {
			p.add("%s %d行目(%s): 効果の%sの いつまで に秒数を書いてください", s.name, r.line, label, cmp.Or(statPairs[e.Stat], e.Stat))
		}
	}
	return l
}

// optNum は空なら0の整数の列を読む。
func (p *parser) optNum(s *sheet, r row, key, label string) int {
	if s.get(r, key) == "" {
		return 0
	}
	return p.num(s, r, key, label)
}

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

// effects は、文で書いた効果の列(key)を読む。いくつか書くときは「、」か改行で
// 区切る。rules に無い言い方は、ゲームがまだできないものとして p.unsupported に
// 入れる(その効果は無いものとして読み進める)。
func effects[T any](p *parser, s *sheet, r row, label, key string, rules []effectRule[T], sk *T) {
	text := halfWidth.Replace(s.get(r, key))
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
