package main

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// お試しモードの戦闘1回分: 記録・途中でやめる・早送り・結果。

// tallySide は記録が味方のものか敵のものか。
type tallySide int

const (
	tallyParty tallySide = iota
	tallyEnemy
)

// 技ではない行動の、記録での名前。
const (
	tallyNormalAttack = "たたかう"
	tallyEnemyNormal  = "通常攻撃"
	tallyCounter      = "反撃"
	tallyWaitAttack   = "たいき"
	tallyWholeParty   = "全員"
)

type tallyKey struct {
	side        tallySide
	who, action string
}

// tallyEntry は1つの行動の合計。ダメージと回復は、実際に減った・増えた分。
type tallyEntry struct {
	uses, damage, heal int
}

type battleTally map[tallyKey]tallyEntry

func (t battleTally) add(k tallyKey, e tallyEntry) {
	old := t[k]
	t[k] = tallyEntry{old.uses + e.uses, old.damage + e.damage, old.heal + e.heal}
}

// balanceRun はお試しモードの戦闘の記録係。ふつうの戦闘ではnilで、そのときは
// どのメソッドも何もしない。
type balanceRun struct {
	scene   *BalanceScene // 自動でくり返す戦闘ではnil
	setup   balanceSetup
	round   int // 連戦の何戦目か(1から)
	seconds float64
	tally   battleTally
	result  *balanceResult
}

func (r *balanceRun) record(k tallyKey, e tallyEntry) {
	if r == nil {
		return
	}
	if r.tally == nil {
		r.tally = battleTally{}
	}
	r.tally.add(k, e)
}

func (r *balanceRun) use(side tallySide, who, action string) {
	r.record(tallyKey{side, who, action}, tallyEntry{uses: 1})
}

func (r *balanceRun) damage(side tallySide, who, action string, n int) {
	if n > 0 {
		r.record(tallyKey{side, who, action}, tallyEntry{damage: n})
	}
}

func (r *balanceRun) heal(side tallySide, who, action string, n int) {
	if n > 0 {
		r.record(tallyKey{side, who, action}, tallyEntry{heal: n})
	}
}

// tallyPlayerHit は、行動中の味方の「たたかう」か技が敵のHPをdmg減らしたことを残す。
func (s *BattleScene) tallyPlayerHit(dmg int) {
	p := s.waitingActor
	if s.balance == nil || p < 0 || p >= partySize {
		return
	}
	action := tallyNormalAttack
	if s.pendingSkill >= 1 {
		action = s.game.CharacterSkills(p)[s.pendingSkill-1].Name
	}
	s.balance.damage(tallyParty, PlayerNames[p], action, dmg)
}

// simulating は、画面に出さずに自動でくり返している戦闘か。人の操作を見ない。
func (r *balanceRun) simulating() bool { return r != nil && r.scene == nil }

func (r *balanceRun) tick(s *BattleScene, dt float64) {
	if r != nil && r.result == nil && !s.introActive {
		r.seconds += dt
	}
}

const (
	balanceWon = iota
	balanceLost
	balanceFled
)

// balanceResult は1回の戦闘の結果。
type balanceResult struct {
	Outcome      int
	Seconds      float64 // 戦闘が始まってから決着まで(コマンドを選ぶ時間も含む)
	Setup        balanceSetup
	Round        int
	HP, MaxHP    [partySize]int
	MP, MaxMP    [partySize]int
	Inventory    []InventorySlot
	EnemyNames   []string
	EnemyHP      []int
	EnemyMaxHP   []int
	PartyHPRatio float64 // 味方全員を合わせた残りHPの割合(0〜1)
	Tally        battleTally
}

// finish は決着がついた瞬間に呼ぶ。勝つとこの後の処理でレベルが上がって
// HPが増えるので、その前に残りHPを写しておく。
func (r *balanceRun) finish(s *BattleScene, outcome int) {
	if r == nil || r.result != nil {
		return
	}
	if r.tally == nil {
		r.tally = battleTally{}
	}
	g := s.game
	res := &balanceResult{
		Outcome: outcome, Seconds: r.seconds, Setup: r.setup, Round: max(r.round, 1),
		HP: g.PlayerHP, MaxHP: g.PlayerMaxHP, MP: g.PlayerMP, MaxMP: g.PlayerMaxMP,
		Inventory: slices.Clone(g.Inventory), Tally: r.tally,
	}
	hp, maxHP := 0, 0
	for i := range partySize {
		hp += max(res.HP[i], 0)
		maxHP += res.MaxHP[i]
	}
	if maxHP > 0 {
		res.PartyHPRatio = float64(hp) / float64(maxHP)
	}
	for _, e := range s.enemies {
		res.EnemyNames = append(res.EnemyNames, e.Name)
		res.EnemyHP = append(res.EnemyHP, max(e.HP, 0))
		res.EnemyMaxHP = append(res.EnemyMaxHP, e.MaxHP)
	}
	r.result = res
}

// exit は結果を見せる画面へ戻る。
func (r *balanceRun) exit() Scene {
	r.scene.showResult(r.result)
	return r.scene
}

// carryOver は、連戦の次の戦闘に、前の戦闘の残りHP・MPと持ち物を引き継ぐ。
// 倒れた味方は、本編で戦闘が終わったときと同じくHP1になる。
func (g *Game) carryOver(prev *balanceResult) {
	for i := range partySize {
		g.PlayerHP[i] = max(min(prev.HP[i], g.PlayerMaxHP[i]), 1)
		g.PlayerMP[i] = min(prev.MP[i], g.PlayerMaxMP[i])
	}
	g.Inventory = slices.Clone(prev.Inventory)
}

// balanceSpeeds は早送りのボタンで切り替わる速さ。
var balanceSpeeds = []int{1, 2, 4}

// 戦闘中に出すボタン。行動順のバーの下の右端で、ゴールの下に並ぶ「たいき」の
// アイコンに重ならない幅にする。
var (
	balQuitRect  = tapRect{x: gameWidth - 68, y: 92, w: 64, h: 36}
	balSpeedRect = tapRect{x: gameWidth - 68, y: 134, w: 64, h: 36}
)

// update はお試しモードの戦闘を1フレーム進める。早送りの分は、コマンドを
// 選んでいる間と、何か押したフレームでは進めない(1回の操作が2回分に
// ならないように)。
func (r *balanceRun) update(s *BattleScene, dt float64) Scene {
	if r.result == nil {
		if i, ok := hitTestTapRects([]tapRect{balQuitRect, balSpeedRect}); ok {
			s.game.Audio.PlaySEByKey("decide")
			if i == 0 {
				r.scene.view = balViewSetup
				return r.scene
			}
			r.scene.speed = (r.scene.speed + 1) % len(balanceSpeeds)
			return s
		}
	}
	next := s.step(dt)
	for range balanceSpeeds[r.scene.speed] - 1 {
		if next != Scene(s) || s.choosingAction() || anyInputJustPressed() {
			break
		}
		next = s.step(dt)
	}
	return next
}

// choosingAction は、味方の行動や相手を選んでいるところか。
func (s *BattleScene) choosingAction() bool {
	switch s.battlePhase {
	case phasePlayerMenu, phaseSkillMenu, phaseTargetSelect, phaseHealSelect, phaseItemMenu, phaseItemTarget:
		return true
	}
	return false
}

func anyInputJustPressed() bool {
	return len(justPressedTouchPoints()) > 0 || len(inpututil.AppendJustPressedKeys(nil)) > 0
}

func (r *balanceRun) drawButtons(screen *ebiten.Image, g *Game) {
	if r == nil || r.scene == nil || r.result != nil {
		return
	}
	face := g.FontFace(balFont)
	for _, b := range []struct {
		rect     tapRect
		label    string
		selected bool
	}{
		{balQuitRect, "やめる", false},
		{balSpeedRect, fmt.Sprintf("速さ×%d", balanceSpeeds[r.scene.speed]), r.scene.speed > 0},
	} {
		fg := uiColorText
		if b.selected {
			fg = uiColorSelect
		}
		fillRect(screen, b.rect.x, b.rect.y, b.rect.w, b.rect.h, balColorButton)
		strokeRectInside(screen, b.rect, 2, balColorLine)
		drawTextAligned(screen, b.label, face, b.rect.x+b.rect.w/2, b.rect.y+b.rect.h/2, fg, text.AlignCenter, text.AlignCenter)
	}
}

// tallyRow は内訳の1行。
type tallyRow struct {
	tallyKey
	tallyEntry
	seen, faced int // 自動のくり返しで、この行動が出た回数と、その相手と戦った回数
}

// tallyRows はsideの行動を、ダメージの多い順(同じなら回復・使った回数の順)に並べる。
// 敵は、覚えている技なら一度も使わなかったものも出す(names は戦った敵の名前)。
func tallyRows(t battleTally, side tallySide, names []string) []tallyRow {
	var rows []tallyRow
	for k, e := range t {
		if k.side == side {
			rows = append(rows, tallyRow{tallyKey: k, tallyEntry: e})
		}
	}
	if side == tallyEnemy {
		done := map[string]bool{}
		for _, name := range names {
			if done[name] {
				continue
			}
			done[name] = true
			stats, _ := balanceEnemyByName(name)
			for _, sk := range stats.Skills {
				k := tallyKey{tallyEnemy, name, sk.Name}
				if _, ok := t[k]; !ok {
					rows = append(rows, tallyRow{tallyKey: k})
				}
			}
		}
	}
	slices.SortFunc(rows, func(a, b tallyRow) int {
		return cmp.Or(cmp.Compare(b.damage, a.damage), cmp.Compare(b.heal, a.heal), cmp.Compare(b.uses, a.uses),
			cmp.Compare(a.who, b.who), cmp.Compare(a.action, b.action))
	})
	return rows
}
