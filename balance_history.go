package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// お試しモードの結果の保存。スマホでシートのアプリに切り替えると、ブラウザが
// ページを読み直すことがある。結果も残しておかないと、直す前と比べられない。

const balanceHistoryPath = "balance_test_results.json"

// balanceSimVersion は、自動の味方の動き方の版。動き方を変えたら増やす。前の版の
// 結果は、今の結果と比べられないので捨てる。
const balanceSimVersion = 2

// balanceHistory は保存する結果。どれも、まだ無ければnil。
type balanceHistory struct {
	SimVersion int            `json:"sim_version,omitempty"`
	Result     *balanceResult `json:"result,omitempty"`
	PrevResult *balanceResult `json:"prev_result,omitempty"`
	Sim        *balanceSim    `json:"sim,omitempty"`
	PrevSim    *balanceSim    `json:"prev_sim,omitempty"`
	Sweep      *balanceSweep  `json:"sweep,omitempty"`
	PrevSweep  *balanceSweep  `json:"prev_sweep,omitempty"`
	Roster     simList        `json:"roster,omitempty"`
	PrevRoster simList        `json:"prev_roster,omitempty"`
}

func (s *BalanceScene) saveHistory() {
	h := balanceHistory{balanceSimVersion, s.result, s.prevResult, s.sim, s.prevSim, s.sweep, s.prevSweep, s.roster, s.prevRoster}
	if data, err := json.Marshal(h); err == nil {
		_ = writeRuntimeFile(balanceHistoryPath, data)
	}
}

// loadHistory は前に開いたときの結果を戻す。読めないものは無かったことにする。
func (s *BalanceScene) loadHistory() {
	data, err := readRuntimeFile(balanceHistoryPath)
	if err != nil {
		return
	}
	var h balanceHistory
	if json.Unmarshal(data, &h) != nil {
		return
	}
	for _, r := range []**balanceResult{&h.Result, &h.PrevResult} {
		if *r != nil && !(*r).valid() {
			*r = nil
		}
	}
	if h.SimVersion != balanceSimVersion {
		h.Sim, h.PrevSim, h.Sweep, h.PrevSweep, h.Roster, h.PrevRoster = nil, nil, nil, nil, nil, nil
	}
	for _, m := range []**balanceSim{&h.Sim, &h.PrevSim} {
		if *m != nil && (*m).done <= 0 {
			*m = nil
		}
	}
	for _, w := range []**balanceSweep{&h.Sweep, &h.PrevSweep} {
		if *w != nil && !(*w).valid() {
			*w = nil
		}
	}
	for _, l := range []*simList{&h.Roster, &h.PrevRoster} {
		if !validRoster(*l) {
			*l = nil
		}
	}
	s.result, s.prevResult, s.sim, s.prevSim, s.sweep, s.prevSweep = h.Result, h.PrevResult, h.Sim, h.PrevSim, h.Sweep, h.PrevSweep
	s.roster, s.prevRoster = h.Roster, h.PrevRoster
}

func (r *balanceResult) valid() bool {
	n := len(r.EnemyNames)
	return r.Outcome >= balanceWon && r.Outcome <= balanceFled && n <= maxEnemies && len(r.EnemyHP) == n && len(r.EnemyMaxHP) == n
}

// MarshalText は記録の見出しを「0|名前|行動」にする(JSONのキーにするため)。
func (k tallyKey) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "%d|%s|%s", k.side, k.who, k.action), nil
}

func (k *tallyKey) UnmarshalText(b []byte) error {
	parts := strings.SplitN(string(b), "|", 3)
	if len(parts) != 3 {
		return fmt.Errorf("記録の見出しではない: %q", b)
	}
	side, err := strconv.Atoi(parts[0])
	*k = tallyKey{tallySide(side), parts[1], parts[2]}
	return err
}

func (e tallyEntry) MarshalJSON() ([]byte, error) {
	return json.Marshal([3]int{e.uses, e.damage, e.heal})
}

func (e *tallyEntry) UnmarshalJSON(b []byte) error {
	var v [3]int
	err := json.Unmarshal(b, &v)
	*e = tallyEntry{v[0], v[1], v[2]}
	return err
}

// savedSim は balanceSim の、結果の画面に要る分だけ。
type savedSim struct {
	Setup                balanceSetup
	Done, Wins, Timeouts int
	Seconds, SecSq       float64
	HPSum, HPSq          float64
	HPMin, HPMax         float64
	CharHP               [partySize]float64
	CharDown             [partySize]int
	RoundWins            [balanceMaxRounds]int
	RoundHP              [balanceMaxRounds]float64
	Tally                battleTally      `json:",omitempty"`
	Seen                 map[tallyKey]int `json:",omitempty"`
	Faced                map[string]int   `json:",omitempty"`
}

func (m *balanceSim) MarshalJSON() ([]byte, error) {
	return json.Marshal(savedSim{
		m.setup, m.done, m.wins, m.timeouts, m.seconds, m.secSq, m.hpSum, m.hpSq, m.hpMin, m.hpMax,
		m.charHP, m.charDown, m.roundWins, m.roundHP, m.tally, m.seen, m.faced,
	})
}

func (m *balanceSim) UnmarshalJSON(b []byte) error {
	var v savedSim
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	v.Setup.normalize()
	*m = balanceSim{
		setup: v.Setup, done: v.Done, wins: v.Wins, timeouts: v.Timeouts, seconds: v.Seconds, secSq: v.SecSq,
		hpSum: v.HPSum, hpSq: v.HPSq, hpMin: v.HPMin, hpMax: v.HPMax, charHP: v.CharHP, charDown: v.CharDown,
		roundWins: v.RoundWins, roundHP: v.RoundHP, tally: v.Tally, seen: v.Seen, faced: v.Faced,
	}
	return nil
}
