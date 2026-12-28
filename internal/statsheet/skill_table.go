package statsheet

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// 敵の技・味方の技のシートの1行の読み取り。効果は「効果1・効果1の対象・どれだけ1・
// いつまで1」のように、1マスに1つの数字を単位を付けて書く。効果1の対象は、技の
// 対象とちがう相手にかけるときだけ書く。

var (
	tableEffectSlots = []string{"1", "2", "3"} // 3組目の列は無くてもよい

	enemyTableColumns = withOld(append(cols("技名", "対象", "物魔", "倍率", "回数", "CT", "ノック",
		"効果1", "どれだけ1", "いつまで1", "効果2", "どれだけ2", "いつまで2", "HP以上", "HP未満", "出し方"),
		optionalCols("効果1の対象", "効果2の対象", "効果3", "効果3の対象", "どれだけ3", "いつまで3")...), map[string]string{"どれだけ": "数", "いつまで": "秒"})
	partyTableColumns = withOld(append(cols("キャラ", "技名", "Lv", "習得", "対象", "物魔", "属性", "1人の倍率", "全員の倍率",
		"MP", "CT", "ゲージ", "SP", "ノック", "効果1", "どれだけ1", "全員にはどれだけ1", "いつまで1", "効果2", "どれだけ2", "いつまで2",
		"HP+", "物攻+", "魔攻+", "物防+", "魔防+", "素早さ+", "説明"),
		optionalCols("効果1の対象", "効果2の対象", "全員にはどれだけ2", "効果3", "効果3の対象", "どれだけ3", "全員にはどれだけ3", "いつまで3", "MP+", "運+")...),
		map[string]string{"どれだけ": "数", "全員にはどれだけ": "全員の数", "いつまで": "秒・回"})

	// EnemyTableTargets は敵の技の対象の列に書ける言葉。味方はプレイヤー側、
	// 敵は敵側のことで、味方の技の対象と同じ言い方にそろえてある。
	EnemyTableTargets = []string{"味方1人", "味方全員", "自分", "敵全員"}
)

// withOld は効果の列に前の見出しを付ける(olds は今の見出し→前の見出しで、
// どちらも後ろの番号を取ったもの)。
func withOld(columns []column, olds map[string]string) []column {
	for i := range columns {
		name := strings.TrimRight(columns[i].key, "123")
		if old := olds[name]; old != "" {
			columns[i].old = old + strings.TrimPrefix(columns[i].key, name)
		}
	}
	return columns
}

func optionalCols(keys ...string) []column {
	out := cols(keys...)
	for i := range out {
		out[i].optional = true
	}
	return out
}

// tableNum は空なら0の、0以上の整数の列を読む。「30%」と書いてもよい。
func (p *parser) tableNum(s *sheet, r row, key, label string) int {
	return p.tableInt(s, r, key, label, strings.TrimSuffix(halfWidth.Replace(s.get(r, key)), "%"))
}

// tableInt は、列keyから単位を取った数cellを読む。
func (p *parser) tableInt(s *sheet, r row, key, label, cell string) int {
	if cell == "" {
		return 0
	}
	v, err := strconv.Atoi(cell)
	if err != nil || v < 0 {
		p.add("%s %d行目(%s): %s の「%s」は0以上の整数にしてください", s.name, r.line, label, key, s.get(r, key))
		return 0
	}
	return v
}

// tableUnits は、どれだけ・いつまで の後ろに付く単位。
var tableUnits = []string{"%", "HP", "MP", "秒", "回"}

// tableUnitCell は、効果nameの どれだけ・いつまで のマスを、単位を取って返す。単位は無くても
// よいが、その効果の単位unit(空なら単位なし)とちがうものはまちがいにする。
func (p *parser) tableUnitCell(s *sheet, r row, key, label, name, unit string) string {
	cell := strings.TrimSuffix(halfWidth.Replace(s.get(r, key)), "まで") // 「100HPまで」
	// %の形のマスに「80HP」と打つと、シートが「80HP%」にする。
	if rest, ok := strings.CutSuffix(cell, "%"); ok && strings.TrimLeft(rest, "0123456789. ") != "" {
		cell = rest
	}
	for _, u := range tableUnits {
		num, ok := strings.CutSuffix(cell, u)
		if !ok {
			continue
		}
		num = strings.TrimSpace(num)
		if u != unit {
			p.add("%s %d行目(%s): 「%s」の %s は「%s」ではなく「%s%s」のように書いてください", s.name, r.line, label, name, key, cell, num, unit)
		}
		return num
	}
	return cell
}

// tableNeed は、その効果で どれだけ・いつまで の列を使うか。
type tableNeed int

const (
	unused tableNeed = iota
	optional
	needed
)

// tableKind は効果の名前から決まること。kind は名前から「カウンター:」の後ろ(arg)を
// 取ったもの。
type tableKind struct {
	kind, arg string
	num, sec  tableNeed
	amount    string // 数が%ではない効果の単位(HP・MP・noUnit)
	times     bool   // いつまで の列に、秒ではなく回数を書く
	limit     string // いつまで の列に、秒ではなく「100HPまで」のような上限を書く効果の単位
	either    bool   // 数は%でもHPの量でもよい(わかるように単位が要る)
	fixed     string // 技の対象が何でも、いつもかかる相手(空なら技の対象)
	say       bool   // 名前だけではだれにかかるか分からないので、fixed を書いてもらう
	free      bool   // 効果の対象の列で、かかる相手を選べる
}

const noUnit = "単位なし"

// sealed は、しばらく「たたかう」しか選べなくなる効果。
const sealed = "金縛り(たたかうだけ)"

// untilCovered は、いつまで の列で、かばうを使い切るまで続く上げ下げの書き方。
const untilCovered = "かばい終わるまで"

// untilBattleEnd は、敵の技の いつまで の列で、戦闘が終わるまで続く効果の書き方。
// 秒数は、どの戦闘よりも長い UntilBattleEnd にする。
const untilBattleEnd = "戦闘が終わるまで"

// UntilBattleEnd は、戦闘が終わるまで続く効果の秒数。
const UntilBattleEnd = 99999

// units は、どれだけ と いつまで の列の単位。
func (k tableKind) units() (num, sec string) {
	num, sec = "%", "秒"
	if k.amount == noUnit {
		num = ""
	} else if k.amount != "" {
		num = k.amount
	}
	if k.times {
		sec = "回"
	} else if k.limit != "" {
		sec = k.limit
	}
	return num, sec
}

// tableCell は表の1組の効果。all は全員に使ったときの数。exact は 与えたダメージでHP回復 の
// 小数のままの%(numは切り上げ)。flat は、either の数がHPの量のとき。
type tableCell struct {
	tableKind
	name          string // 効果の列に書いてある名前
	slot          string
	to            string // 効果の対象の列(空なら書いていない)
	num, all, sec int
	exact         float64
	flat          bool
}

var (
	enemyTableKinds = []tableKind{
		{kind: allStatsDown, num: needed, sec: needed, free: true}, {kind: "HP回復", num: needed, free: true},
		{kind: "HPを減らす", num: needed, either: true, fixed: "自分", say: true},
		{kind: "与えたダメージでHP回復", num: needed, sec: optional, limit: "HP", fixed: "自分"},
		{kind: "HPを1にする"}, {kind: "最大HPダウン", num: needed}, {kind: "ゲージを0にする", fixed: "味方全員", say: true},
		{kind: sealed, sec: needed}, {kind: "無敵", sec: needed, fixed: "自分"},
		{kind: "与えたダメージでHP回復の上限", num: needed, amount: "HP", fixed: "自分"}, // 前の書き方
	}
	partyTableKinds = []tableKind{
		{kind: "かばう", sec: needed, times: true, fixed: "自分"}, {kind: "カウンター", num: optional, sec: needed, fixed: "自分"},
		{kind: "このHPで復活", num: needed}, {kind: "与えたダメージでMP回復", num: needed, sec: optional, limit: "MP", fixed: "自分"},
		{kind: "HPがこれ以下になる攻撃を無効", num: needed, sec: needed, times: true},
		{kind: "HPと弱点を調べる"}, {kind: "HPを必ず1残す"}, {kind: "物防ダウン中ならクリティカル"}, {kind: "ゲージLvごとにノック+", num: needed, amount: noUnit},
		{kind: "与えたダメージでMP回復の上限", num: needed, amount: "MP", fixed: "自分"}, // 前の書き方
	}
	tableTGRe = regexp.MustCompile(`^ゲージLv(\d+)(?:以上)?で(倍率|MP回復)$`)
)

// oldKinds は効果の名前の、前の書き方。
var oldKinds = map[string]string{
	"自分のHP減": "HPを減らす", "自分のHPを減らす": "HPを減らす", "味方のゲージを0にする": "ゲージを0にする",
	"たたかうしか使えない": sealed, "金縛り": sealed,
	"復活HP": "このHPで復活", "HPを1残す": "HPを必ず1残す", "敵のHPを必ず1残す": "HPを必ず1残す",
	"物防ダウン中の敵にクリティカル": "物防ダウン中ならクリティカル",
	"HP吸収": "与えたダメージでHP回復", "HP吸収の上限": "与えたダメージでHP回復の上限",
	"MP吸収": "与えたダメージでMP回復", "MP吸収の上限": "与えたダメージでMP回復の上限",
}

func findKind(kinds []tableKind, name string) (tableKind, bool) {
	now := cmp.Or(oldKinds[name], name)
	i := slices.IndexFunc(kinds, func(k tableKind) bool { return k.kind == now })
	if i < 0 {
		return tableKind{}, false
	}
	k := kinds[i]
	k.say = k.say && now == name // 前の名前には、だれにかかるかが書いてある
	return k, true
}

// allStatsDown は攻撃と防御の両方を下げる効果。
const allStatsDown = "物攻・魔攻・物防・魔防ダウン"

// statPairs は2つの能力をまとめた名前の、シートでの書き方。
var statPairs = map[string]string{"攻撃": "物攻・魔攻", "防御": "物防・魔防"}

// StatLabel は、能力の名前の、シートでの書き方。
func StatLabel(stat string) string {
	if pair := statPairs[stat]; pair != "" {
		return pair
	}
	return stat
}

// tableStat は「物攻アップ」「物防・魔防ダウン」のような能力の上げ下げを読む。
// 「防御ダウン」のような前の書き方もよい。
func tableStat(name string) (stat string, up, ok bool) {
	if stat, up = strings.CutSuffix(name, "アップ"); !up {
		stat, ok = strings.CutSuffix(name, "ダウン")
	}
	for short, pair := range statPairs {
		if stat == pair {
			stat = short
		}
	}
	if up {
		return stat, true, slices.Contains(BuffStats, stat)
	}
	return stat, false, ok && slices.Contains(DebuffStats, stat)
}

// freeTargets は、技の対象が何でも、効果の対象の列に書ける相手。ほかの言葉
// (敵1人など)は、技の対象と同じときだけ書ける(その効果のために相手を選ばないため)。
var freeTargets = []string{"自分", "味方全員", "敵全員"}

// effectTarget は、効果cがかかる相手。target は技の対象。効果の対象の列が空なら、
// その効果に決まった相手か、技の対象。書きまちがいを bad に出したら ok はfalse。
func effectTarget(c tableCell, target string, bad func(format string, args ...any)) (who string, ok bool) {
	who = cmp.Or(c.fixed, target)
	key := effectTargetKey(c.slot)
	switch {
	case c.to == "" && c.say && who != target:
		bad("「%s」は、%sにかかります(%s に「%s」と書いてください)", c.name, who, key, who)
	case c.to == "" || c.to == who:
		return who, true
	case !slices.Contains(EnemyTableTargets, c.to) && !slices.Contains(PartyTargetNames, c.to):
		bad("%s の「%s」がわかりません(%s。空なら技の対象と同じ)", key, c.to, strings.Join(freeTargets, " / "))
	case c.fixed != "":
		bad("「%s」は、いつも%sにかかります(%s を「%s」にしてください)", c.name, who, key, who)
	case !c.free:
		bad("「%s」は、技の対象にだけかかります(%s は空にしてください)", c.kind, key)
	case !slices.Contains(freeTargets, c.to):
		bad("%s に「%s」と書けるのは、技の対象も%sのときだけです(%s は、いつでも書けます)", key, c.to, c.to, strings.Join(freeTargets, " / "))
	default:
		return c.to, true
	}
	return who, false
}

func effectTargetKey(slot string) string { return "効果" + slot + "の対象" }

// enemyTableKind は敵の技の効果の名前を読む。
func enemyTableKind(name string) (tableKind, bool) {
	if name == "全能力ダウン" { // 前の書き方
		name = allStatsDown
	}
	if k, ok := findKind(enemyTableKinds, name); ok {
		return k, true
	}
	if arg, ok := strings.CutPrefix(name, "カウンター:"); ok || name == "カウンター" {
		return tableKind{kind: "カウンター", arg: arg, num: optional, sec: needed, fixed: "自分"}, true
	}
	_, _, ok := tableStat(name)
	return tableKind{kind: name, num: needed, sec: needed, free: true}, ok
}

// partyTableKind は味方の技の効果の名前を読む。
func partyTableKind(name string) (tableKind, bool) {
	if k, ok := findKind(partyTableKinds, name); ok {
		return k, true
	}
	if _, _, ok := tableStat(name); ok {
		// いつまで が空なのは、かばうと一緒のときだけよい(partySkillRow で調べる)。
		return tableKind{kind: name, num: needed, sec: optional, free: true}, true
	}
	k := tableKind{kind: name, num: needed}
	if strings.HasSuffix(name, "MP回復") {
		k.amount = "MP"
	}
	return k, tableTGRe.MatchString(name)
}

var tableNameMarks = strings.NewReplacer("：", ":", " ", "", "　", "")

// tableCells は1行の効果の列を全部読む。find が知らない効果は、ゲームがまだ
// できないものとして p.unsupported に入れる(無いものとして読み進める)。wholeBattle なら、
// いつまで の列の秒数に untilBattleEnd と書ける。
func (p *parser) tableCells(s *sheet, r row, label string, find func(string) (tableKind, bool), wholeBattle bool) []tableCell {
	var out []tableCell
	for _, slot := range tableEffectSlots {
		nameKey, numKey, allKey, secKey := "効果"+slot, "どれだけ"+slot, "全員にはどれだけ"+slot, "いつまで"+slot
		name := tableNameMarks.Replace(halfWidth.Replace(s.get(r, nameKey)))
		toKey := effectTargetKey(slot)
		if name == "" {
			for _, key := range []string{toKey, numKey, allKey, secKey} {
				if s.get(r, key) != "" {
					p.add("%s %d行目(%s): %sが空なのに、%s に「%s」とあります", s.name, r.line, label, nameKey, key, s.get(r, key))
				}
			}
			continue
		}
		kind, ok := find(name)
		if !ok {
			p.unsupported = append(p.unsupported, s.name+" "+strconv.Itoa(r.line)+"行目("+label+"): "+nameKey+"の「"+name+"」はゲームがまだできません")
			continue
		}
		numUnit, secUnit := kind.units()
		if num := halfWidth.Replace(s.get(r, numKey)); kind.either && num != "" {
			if strings.HasSuffix(strings.TrimSuffix(num, "%"), "HP") {
				numUnit = "HP"
			} else if _, err := strconv.Atoi(num); err == nil {
				p.add("%s %d行目(%s): 「%s」の %s は「%s%%」か「%sHP」のように、単位も書いてください", s.name, r.line, label, name, numKey, num, num)
				continue
			}
		}
		cell := func(key, unit string) string {
			if key == secKey && kind.sec == optional && kind.limit == "" && s.get(r, key) == untilCovered {
				return "" // 空と同じ。かばうが無ければ partySkillRow でまちがいになる
			}
			if wholeBattle && key == secKey && kind.sec != unused && kind.limit == "" && s.get(r, key) == untilBattleEnd {
				return strconv.Itoa(UntilBattleEnd)
			}
			return p.tableUnitCell(s, r, key, label, name, unit)
		}
		c := tableCell{tableKind: kind, name: name, slot: slot, to: tableNameMarks.Replace(halfWidth.Replace(s.get(r, toKey))), flat: kind.either && numUnit == "HP",
			all: p.tableInt(s, r, allKey, label, cell(allKey, numUnit)), sec: p.tableInt(s, r, secKey, label, cell(secKey, secUnit))}
		if kind.kind == "与えたダメージでHP回復" {
			c.exact = p.tablePercent(s, r, numKey, label, cell(numKey, numUnit))
			c.num = int(math.Ceil(c.exact))
		} else {
			c.num = p.tableInt(s, r, numKey, label, cell(numKey, numUnit))
		}
		if kind.num == needed && c.num == 0 && c.all == 0 {
			p.add("%s %d行目(%s): 「%s」の %s を1以上にしてください", s.name, r.line, label, name, numKey)
		}
		if kind.sec == needed && c.sec == 0 {
			p.add("%s %d行目(%s): 「%s」の %s を1以上にしてください", s.name, r.line, label, name, secKey)
		}
		if kind.num == unused && c.num+c.all > 0 {
			p.add("%s %d行目(%s): 「%s」に %s は使いません(空にしてください)", s.name, r.line, label, name, numKey)
		}
		if kind.sec == unused && c.sec > 0 {
			p.add("%s %d行目(%s): 「%s」に %s は使いません(空にしてください)", s.name, r.line, label, name, secKey)
		}
		out = append(out, c)
	}
	return out
}

// tablePercent は、列keyから単位を取った 33.3 のような小数でもよい%を読む。空なら0。
func (p *parser) tablePercent(s *sheet, r row, key, label, cell string) float64 {
	if cell == "" {
		return 0
	}
	v, err := strconv.ParseFloat(cell, 64)
	if err != nil || !(v >= 0 && v <= 1000) {
		p.add("%s %d行目(%s): %s の「%s」は 50%% か 33.3%% のようにしてください", s.name, r.line, label, key, s.get(r, key))
		return 0
	}
	return v
}

// percentFraction は%を分数にする。33.3 は1/3、66.7 は2/3 のこと。
func percentFraction(v float64) (num, den int) {
	for third := 1; third <= 2; third++ {
		if math.Abs(v-float64(third)*100/3) < 0.05 {
			return third, 3
		}
	}
	num, den = int(math.Round(v*10)), 1000
	for _, f := range []int{2, 5} {
		for num > 0 && num%f == 0 && den%f == 0 {
			num, den = num/f, den/f
		}
	}
	return num, den
}

// enemySkillTable は敵の技のシートの1行を読む。
func (p *parser) enemySkillTable(s *sheet, r row, name string) EnemySkill {
	sk := EnemySkill{
		Name:      name,
		Power:     p.tableNum(s, r, "倍率", name),
		Knockback: p.tableNum(s, r, "ノック", name),
		CT:        p.num(s, r, "CT", name),
		MinHP:     p.tableNum(s, r, "HP以上", name),
		BelowHP:   p.tableNum(s, r, "HP未満", name),
	}
	bad := func(format string, args ...any) {
		p.add("%s %d行目(%s): "+format, append([]any{s.name, r.line, name}, args...)...)
	}
	if s.get(r, "物魔") != "" || sk.Power > 0 {
		sk.Magic = p.choice(s, r, "物魔", name, []string{"物", "物理"}, []string{"魔", "魔法"})
	}
	target := halfWidth.Replace(s.get(r, "対象"))
	if !slices.Contains(EnemyTableTargets, target) {
		bad("対象の「%s」がわかりません(%s)", target, strings.Join(EnemyTableTargets, " / "))
		return sk
	}
	sk.All = target == "味方全員"
	atParty := target == "味方1人" || target == "味方全員"
	switch n := p.tableNum(s, r, "回数", name); {
	case n > 2:
		bad("回数は1か2にしてください(ゲームがまだ%d回はできません)", n)
	default:
		sk.Repeat = n == 2
	}
	if !atParty && sk.Power > 0 {
		bad("対象が%sの技に倍率は使えません(攻撃する技なら、対象を味方1人か味方全員に)", target)
	}
	if !atParty && sk.Knockback > 0 {
		bad("対象が%sの技にノックは使えません", target)
	}

	switch how := strings.TrimSpace(halfWidth.Replace(s.get(r, "出し方"))); {
	case how == "" || how == "確率":
	case how == "1回だけ":
		if sk.BelowHP == 0 || sk.MinHP > 0 {
			bad("「1回だけ」の技は、HP未満だけを書いてください(残りHPがその%%を下回ったときに使います)")
		}
		sk.OnceBelow, sk.BelowHP = sk.BelowHP, 0
	case strings.HasSuffix(how, "の次") && how != "の次":
		sk.After = strings.TrimSuffix(how, "の次")
	default:
		bad("出し方の「%s」がわかりません(空 / 1回だけ / 〇〇の次)", how)
	}

	for _, c := range p.tableCells(s, r, name, enemyTableKind, true) {
		who, ok := effectTarget(c, target, bad)
		if !ok {
			continue
		}
		stat := func(stat string, up bool) {
			e := StatEffect{Stat: stat, Up: up, Percent: c.num, Seconds: c.sec}
			switch {
			case who == "自分":
				sk.Self = append(sk.Self, e)
			case who == "敵全員":
				sk.Team = append(sk.Team, e)
			case up:
				bad("「%s」は、%sには使えません(%s を 自分 か 敵全員 にしてください)", c.kind, who, effectTargetKey(c.slot))
			case who != target:
				sk.Party = append(sk.Party, e)
			default:
				sk.Debuffs = append(sk.Debuffs, Debuff{Stat: stat, Percent: c.num, Seconds: c.sec})
			}
		}
		if !atParty && slices.Contains([]string{"HPを1にする", "最大HPダウン", sealed}, c.kind) {
			bad("「%s」は、対象が%sだと使えません", c.kind, target)
			continue
		}
		switch c.kind {
		case allStatsDown:
			stat("攻撃", false)
			stat("防御", false)
		case "HP回復":
			switch who {
			case "自分":
				sk.SelfHealPercent = c.num
			case "敵全員":
				sk.TeamHealPercent = c.num
			default:
				bad("「HP回復」は、%sには使えません(%s を 自分 か 敵全員 にしてください)", who, effectTargetKey(c.slot))
			}
		case "HPを減らす":
			if c.flat {
				sk.SelfLoss = c.num
			} else {
				sk.SelfLossPercent = c.num
			}
		case "与えたダメージでHP回復":
			if sk.Power == 0 {
				bad("与えたダメージでHP回復 は、倍率のある技で使います")
			}
			sk.DrainNum, sk.DrainDen = percentFraction(c.exact)
			sk.DrainMax = max(sk.DrainMax, c.sec)
		case "与えたダメージでHP回復の上限":
			sk.DrainMax = c.num
		case "HPを1にする":
			sk.HPToOne = true
		case "最大HPダウン":
			if c.num >= 100 {
				bad("最大HPダウン は1%%〜99%%にしてください")
			}
			sk.MaxHPPercent = max(100-c.num, 1)
		case "ゲージを0にする":
			sk.GaugeToZero = true
		case sealed:
			sk.SealSeconds = c.sec
		case "無敵":
			sk.InvincibleSeconds = c.sec
		case "カウンター":
			sk.CounterSkill, sk.CounterBonus, sk.CounterSeconds = c.arg, c.num, c.sec
		default:
			name, up, _ := tableStat(c.kind)
			stat(name, up)
		}
	}
	if sk.DrainMax > 0 && sk.DrainNum == 0 {
		bad("与えたダメージでHP回復の上限 は、与えたダメージでHP回復 と一緒に使います")
	}
	return sk
}

// fillPartyRows は、上と同じなので空にしてあるキャラと技名を埋める。
func fillPartyRows(s *sheet) {
	var who, name string
	for _, r := range s.rows {
		for _, c := range []struct {
			key  string
			last *string
		}{{"キャラ", &who}, {"技名", &name}} {
			i := s.at[c.key]
			if i >= len(r.cells) {
				continue
			}
			if r.cells[i] == "" {
				r.cells[i] = *c.last
			} else if *c.last = r.cells[i]; c.key == "キャラ" {
				name = "" // 次のキャラの技名が空なら、前のキャラの技にしない
			}
		}
	}
}

// partySkillTable は味方の技のシートの1行を、SPや秒の決まりを
// 調べるところ(partySkillLevel)の手前まで読む。
func (p *parser) partySkillTable(s *sheet, r row, label string, l *PartySkillLevel) {
	bad := func(format string, args ...any) {
		p.add("%s %d行目(%s): "+format, append([]any{s.name, r.line, label}, args...)...)
	}
	single, all := p.tableNum(s, r, "1人の倍率", label), p.tableNum(s, r, "全員の倍率", label)
	switch {
	case single+all > 0 && l.Target == TargetSelf:
		bad("対象が自分の技に倍率は使えません")
	case all > 0 && l.Target == TargetSingle:
		bad("対象が1人の技に「全員の倍率」は使えません(「1人の倍率」に書きます)")
	case single > 0 && l.Target == TargetAll:
		bad("対象が全員の技に「1人の倍率」は使えません(「全員の倍率」に書きます)")
	case l.Target == TargetBoth && (single > 0) != (all > 0):
		bad("1人か全員かを選ぶ技なので、「1人の倍率」と「全員の倍率」の両方に書いてください")
	}
	if l.Ally {
		l.HealSingle, l.HealAll = float64(single)/100, float64(all)/100
	} else {
		l.PowerSingle, l.PowerAll = single, all
		if single+all > 0 && s.get(r, "物魔") == "" {
			bad("物魔が空です(物 か 魔)")
		}
	}
	l.MP = p.tableNum(s, r, "MP", label)
	l.CT = p.num(s, r, "CT", label)
	l.TP = p.tableNum(s, r, "ゲージ", label)
	l.SP = p.tableNum(s, r, "SP", label)
	l.Knockback = p.tableNum(s, r, "ノック", label)
	l.StatBonus = Player{
		HP: p.tableNum(s, r, "HP+", label), MP: p.tableNum(s, r, "MP+", label),
		PhysAtk: p.tableNum(s, r, "物攻+", label), MagicAtk: p.tableNum(s, r, "魔攻+", label),
		PhysDef: p.tableNum(s, r, "物防+", label), MagicDef: p.tableNum(s, r, "魔防+", label),
		Spd: p.tableNum(s, r, "素早さ+", label), Luck: p.tableNum(s, r, "運+", label),
	}
	cells := p.tableCells(s, r, label, partyTableKind, false)
	target := s.get(r, "対象")
	for _, c := range cells {
		who, ok := effectTarget(c, target, bad)
		if !ok {
			continue
		}
		switch c.kind {
		case "かばう":
			l.CoverCount = c.sec
		case "カウンター":
			l.CounterBonus, l.CounterSeconds = c.num, c.sec
		case "このHPで復活":
			l.ReviveHPPercent = c.num
		case "与えたダメージでMP回復":
			l.DrainPercent, l.DrainMax = c.num, max(l.DrainMax, c.sec)
		case "与えたダメージでMP回復の上限":
			l.DrainMax = c.num
		case "HPがこれ以下になる攻撃を無効":
			l.GuardHPPercent, l.GuardCount = c.num, c.sec
		case "HPと弱点を調べる":
			l.Scan = true
		case "HPを必ず1残す":
			l.NonLethal = true
		case "物防ダウン中ならクリティカル":
			l.CritVsDefDown = true
		case "ゲージLvごとにノック+":
			l.KnockbackPerTG = c.num
		default:
			if m := tableTGRe.FindStringSubmatch(c.kind); m != nil {
				lv, _ := strconv.Atoi(m[1])
				if l.Target == TargetAll && c.all == 0 {
					c.num, c.all = 0, c.num // 全員にしか使わない技は「どれだけ」に書く
				}
				if m[2] == "倍率" {
					l.TGPowerLevel, l.TGPowerSingle, l.TGPowerAll = lv, c.num, c.all
				} else {
					l.TGMPHealLevel, l.MPHealSingle, l.MPHealAll = lv, c.num, c.all
				}
				continue
			}
			e := StatEffect{Percent: c.num, PercentAll: c.all, Seconds: c.sec}
			e.Stat, e.Up, _ = tableStat(c.kind)
			if who != target {
				e.To = effectTos[who]
				if c.all > 0 {
					bad("%s がある効果に、全員にはどれだけ%s は使いません(どれだけ%s に書きます)", effectTargetKey(c.slot), c.slot, c.slot)
				}
			}
			l.Effects = append(l.Effects, e)
		}
	}
	if (l.DrainPercent > 0) != (l.DrainMax > 0) {
		bad("与えたダメージでMP回復 は、どれだけ(5%% など)と いつまで(10MPまで など)の両方を書いてください")
	}
	l.Description = p.describe(s, r, label, *l, cells)
}

// band は数の大きさを表す言葉。from 以上ならその言葉になる(大きい順)。
type band struct {
	from float64
	word string
}

var (
	powerBands = []band{{320, "超極大"}, {250, "極大"}, {200, "大"}, {160, "中"}, {0, "小"}}
	healBands  = []band{{2.5, "極大"}, {1.5, "大"}, {0.7, "中"}, {0, "小"}}
	statBands  = []band{{50, "大"}, {30, "中"}, {0, "小"}}

	describeRe = regexp.MustCompile(`〈([^〈〉]*)〉`)
)

func bandWord(bands []band, v float64) string {
	return bands[slices.IndexFunc(bands, func(b band) bool { return v >= b.from })].word
}

// describe は説明の〈威力〉〈回復〉(倍率の大きさ)、〈強さ1〉(効果1の数の大きさ)、
// 〈どれだけ1〉〈いつまで1〉(効果1の数字。単位は付かない)、〈ゲージLv1〉(効果1の名前の
// 「ゲージLv5以上で」の数字)を、その行の数字から決まる言葉にする。〈数1〉〈秒1〉〈回1〉は前の書き方。
// 1人か全員かを選ぶ技は、1人に使ったときの数。
func (p *parser) describe(s *sheet, r row, label string, l PartySkillLevel, cells []tableCell) string {
	return describeRe.ReplaceAllStringFunc(s.get(r, "説明"), func(match string) string {
		key := halfWidth.Replace(describeRe.FindStringSubmatch(match)[1])
		first := func(single, all float64) float64 {
			if single > 0 {
				return single
			}
			return all
		}
		if v := first(float64(l.PowerSingle), float64(l.PowerAll)); key == "威力" && v > 0 {
			return bandWord(powerBands, v)
		}
		if v := first(l.HealSingle, l.HealAll); key == "回復" && v > 0 {
			return bandWord(healBands, v)
		}
		for _, c := range cells {
			num := int(first(float64(c.num), float64(c.all)))
			switch key {
			case "強さ" + c.slot:
				return bandWord(statBands, float64(num))
			case "どれだけ" + c.slot, "数" + c.slot:
				return strconv.Itoa(num)
			case "いつまで" + c.slot, "秒" + c.slot, "回" + c.slot:
				return strconv.Itoa(c.sec)
			case "ゲージLv" + c.slot:
				if m := tableTGRe.FindStringSubmatch(c.kind); m != nil {
					return m[1]
				}
			}
		}
		p.add("%s %d行目(%s): 説明の「%s」に入れる数がこの行にありません", s.name, r.line, label, match)
		return match
	})
}
