package main

import (
	"slices"
	"time"
)

// お試しモードの「自動でくり返す」: 同じ条件の戦闘を、画面に出さずに何百回も
// 戦って、勝率や残りHPのばらつきを出す。戦闘そのものは本編と同じ処理
// (BattleScene.step)で、味方の行動だけをここで決める。

// balanceSimCounts は選べるくり返しの回数。
var balanceSimCounts = []int{100, 300, 1000}

// balanceSimMaxSteps は1回の戦闘を打ち切るフレーム数(戦闘の中の20分)。
const balanceSimMaxSteps = 20 * 60 * 60

// balanceSim は自動のくり返し。1回分は、連戦なら最後まで勝つか、途中で
// 負けるまで。
type balanceSim struct {
	setup balanceSetup

	done, wins int
	timeouts   int // 20分たっても決着がつかなかった回数
	seconds    float64
	secSq      float64            // かかった秒数の2乗の合計(ばらつきを出すのに使う)
	hpSum      float64            // 終わったときの、味方全体の残りHPの割合の合計
	hpSq       float64            // その2乗の合計
	charHP     [partySize]float64 // それぞれの残りHPの割合の合計
	charDown   [partySize]int     // 倒れて終わった回数
	roundWins  [balanceMaxRounds]int
	roundHP    [balanceMaxRounds]float64 // その戦闘に勝ったときの残りHPの割合の合計

	tally battleTally
	seen  map[tallyKey]int // その行動が1回でも出た回数
	faced map[string]int   // その敵と戦った回数

	battle   *BattleScene
	steps    int
	round    int
	runTally battleTally // 今の1回分(連戦の合計)
	runFaced map[string]bool
	runSec   float64
}

func newBalanceSim(setup balanceSetup) *balanceSim {
	setup.Enemies = slices.Clone(setup.Enemies)
	return &balanceSim{setup: setup, tally: battleTally{}, seen: map[tallyKey]int{}, faced: map[string]int{}}
}

func (m *balanceSim) finished() bool { return m.done >= m.setup.SimCount }

// advance はdeadlineまで戦闘を進め、全部終わったらtrueを返す。
func (m *balanceSim) advance(deadline time.Time) bool {
	for !m.finished() {
		if m.battle == nil {
			m.startRun()
		}
		// 時刻を見るのは少し重いので、何フレームかまとめて進める。
		for range 200 {
			if m.battle.balance.result != nil || m.steps >= balanceSimMaxSteps {
				m.endBattle()
				break
			}
			m.battle.simStep(m.setup.SimSkills)
			m.steps++
		}
		if !time.Now().Before(deadline) {
			break
		}
	}
	return m.finished()
}

func (m *balanceSim) startRun() {
	m.round, m.runSec = 1, 0
	m.runTally, m.runFaced = battleTally{}, map[string]bool{}
	m.startBattle(nil)
}

func (m *balanceSim) startBattle(prev *balanceResult) {
	g := &Game{}
	g.applyBalanceParty(m.setup)
	if prev != nil {
		g.carryOver(prev)
	}
	m.battle = newBalanceBattle(g, m.setup)
	m.battle.introActive = false
	m.battle.balance = &balanceRun{setup: m.setup, round: m.round}
	m.steps = 0
	for _, e := range m.battle.enemies {
		m.runFaced[e.Name] = true
	}
}

// endBattle は終わった戦闘を集計し、連戦の続きがあれば次を始める。
func (m *balanceSim) endBattle() {
	run := m.battle.balance
	for k, e := range run.tally {
		m.runTally.add(k, e)
	}
	m.runSec += run.seconds
	res := run.result
	won := res != nil && res.Outcome == balanceWon
	if won {
		m.roundWins[m.round-1]++
		m.roundHP[m.round-1] += res.PartyHPRatio
		if m.round < m.setup.Rounds {
			m.round++
			m.startBattle(res)
			return
		}
	}
	m.battle = nil
	m.done++
	if res == nil {
		m.timeouts++
	}
	if won {
		m.wins++
	}
	m.seconds += m.runSec
	m.secSq += m.runSec * m.runSec
	for k, e := range m.runTally {
		m.tally.add(k, e)
		m.seen[k]++
	}
	for name := range m.runFaced {
		m.faced[name]++
	}
	if res == nil {
		return
	}
	m.hpSum += res.PartyHPRatio
	m.hpSq += res.PartyHPRatio * res.PartyHPRatio
	for i := range partySize {
		m.charHP[i] += float64(max(res.HP[i], 0)) / float64(max(res.MaxHP[i], 1))
		if res.HP[i] <= 0 {
			m.charDown[i]++
		}
	}
}

// decided は、決着がついた回数。
func (m *balanceSim) decided() int { return m.done - m.timeouts }

// rows は内訳の行。回数・ダメージ・回復は全部の合計のまま。
func (m *balanceSim) rows(side tallySide) []tallyRow {
	var names []string
	for name := range m.faced {
		names = append(names, name)
	}
	slices.Sort(names)
	rows := tallyRows(m.tally, side, names)
	for i := range rows {
		rows[i].seen = m.seen[rows[i].tallyKey]
		rows[i].faced = m.done
		if side == tallyEnemy {
			rows[i].faced = m.faced[rows[i].who]
		}
	}
	return rows
}

// simStep は、番が来た味方の行動を決めてから、戦闘を1フレーム進める。
func (s *BattleScene) simStep(useSkills bool) {
	if s.battlePhase == phasePlayerMenu {
		if !useSkills || !s.simUseSkill() {
			s.runAutoAttack()
		}
	}
	s.step(1.0 / 60)
}

const (
	simHealBelow = 0.45 // 残りHPがこの割合より少ない味方がいたら回復する
	// simActionSeconds は、1回の行動の演出などで、行動順のほかにかかるおよその秒数。
	simActionSeconds = 1.5
)

// perSecond は、使った後の復帰位置がreturnPosの行動の、時間あたりの量。
func (s *BattleScene) perSecond(p int, amount, returnPos float64) float64 {
	wait := max(atbMax-returnPos-s.actorReturnBonus(p), 0) / atbBaseSpeed
	return amount / (wait + simActionSeconds)
}

// simUseSkill は、番が来た味方に技を使わせる。倒れた味方の復活、HPが減った味方の
// 回復、「たたかう」より得な攻撃か補助の順に考える(simAct)。たいき・アイテム・
// 巻き戻しは使わない。使わなければfalse。
func (s *BattleScene) simUseSkill() bool {
	p := s.waitingActor
	if p < 0 || p >= partySize || s.sealTimer[p] > 0 {
		return false
	}
	return s.simRecover(p) || s.simAct(p)
}

// eachUsableSkill は、pが今のMPで使える技とレベルを順に渡す。
func (s *BattleScene) eachUsableSkill(p int, f func(idx, lv int, data SkillLevelData)) {
	for i, sk := range s.game.CharacterSkills(p) {
		if !s.game.IsSkillUnlocked(p, i) {
			continue
		}
		for lv := 1; lv <= min(max(s.game.PlayerSkillLv[p][i], 1), len(sk.Levels)); lv++ {
			if data := sk.Levels[lv-1]; s.game.PlayerMP[p] >= s.effectiveMPCost(data.MPCost) {
				f(i, lv, data)
			}
		}
	}
}

// chooseSkill は、pの技idxのLv lvを、これから出す技にする。
func (s *BattleScene) chooseSkill(p, idx, lv int) {
	s.pendingSynergy = false
	s.pendingSkill = idx + 1
	s.skillIndex = idx
	s.lastSkillIndex[p] = idx
	s.lastSkillLevel[p][idx] = lv
}

// simRecover は、復活か回復がいるなら、いちばん多く戻せる技を使う。
func (s *BattleScene) simRecover(p int) bool {
	g := s.game
	down, hurt := false, false
	for i := range partySize {
		down = down || g.PlayerHP[i] <= 0
		hurt = hurt || g.PlayerHP[i] > 0 && float64(g.PlayerHP[i]) < simHealBelow*float64(g.PlayerMaxHP[i])
	}
	if !down && !hurt {
		return false
	}
	// 復活は回復より先。同じだけ戻せるなら、MPが少ないほう。
	type choice struct {
		idx, lv, target, amount, mp int
		revive                      bool
	}
	var best *choice
	s.eachUsableSkill(p, func(idx, lv int, data SkillLevelData) {
		revive := data.ReviveHPPercent > 0
		if revive && !down || !revive && (!data.IsHeal || !hurt) {
			return
		}
		for _, target := range s.allyTargetOptions(data) {
			isAll := target == partySize
			targets, mult := []int{target}, data.HealMultiplierSingle
			if isAll {
				targets, mult = s.allyAllTargets(data), data.HealMultiplierAll
			}
			amount := 0
			for _, t := range targets {
				heal := int(float64(s.effectiveMagicAtk(p)) * mult)
				if revive {
					heal = g.PlayerMaxHP[t] * data.ReviveHPPercent / 100
				}
				amount += min(heal, g.PlayerMaxHP[t]-g.PlayerHP[t])
			}
			c := choice{idx, lv, target, amount, data.MPCost, revive}
			if amount <= 0 || best != nil && (best.revive && !revive ||
				best.revive == revive && (amount < best.amount || amount == best.amount && c.mp >= best.mp)) {
				continue
			}
			best = &c
		}
	})
	if best == nil {
		return false
	}
	s.chooseSkill(p, best.idx, best.lv)
	s.healTargetIndex = best.target
	data, ok := s.pendingSkillData()
	return ok && s.executeAllySkill(p, data)
}
