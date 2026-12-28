package main

// 自動の戦闘で、味方が攻撃と補助(能力の上げ下げ・かばう・カウンター・守り)の
// どれを使うか。どれも「この行動で、残りの戦いのダメージがどれだけ増えるか」に
// 直して、行動にかかる時間で割って比べる。計算は戦闘と同じ処理を使うので、
// シートの数値を変えれば、選ぶ技も変わる。

const (
	// simMaxLeft は、戦いの残りの長さとして見こむ秒数の上限。
	simMaxLeft = 120.0
	// simDangerLoss は、敵を倒すまでに味方のHPの合計のこの割合より多く減りそうなら、
	// 守りの技も考える。それより楽な戦いなら、攻めたほうが早い。
	simDangerLoss = 0.5
	// simSaveWorth は、倒れるはずの味方を守ったとき、その味方がこの後に与える
	// ダメージのうち、守ったおかげと数える割合。
	simSaveWorth = 0.5
	// 補助の値打ちは後から少しずつ出るので、すぐ減らせるダメージより割り引く。敵を
	// 早く倒せば、受けるダメージも減るため。割引が無いと、敵が何体もいる戦いで補助を
	// 使いすぎて、攻撃だけのときより勝てなくなる(1000回ずつ戦わせて決めた数)。
	simLaterGain = 0.7 // 能力の上げ下げで増えるダメージ
	simLaterSave = 0.3 // 守りとカウンター
)

// simMove は1回の行動。idxが負なら「たたかう」。
type simMove struct {
	idx, lv int
	target  int // 敵の番号(maxEnemiesなら全員)。味方に使う技なら味方の番号(partySizeなら全員)
	data    SkillLevelData
	score   float64 // 時間あたりのダメージ
}

func (m simMove) returnPos() float64 {
	if m.idx < 0 {
		return normalAttackReturnPosition
	}
	return m.data.ReturnPosition
}

// simDamage は、pが攻撃mで与えるダメージ(ばらつきと運の会心は入れない)。
// 残りHPより大きいダメージは、残りHPの分だけ数える。
func (s *BattleScene) simDamage(p int, m simMove) float64 {
	if m.target != maxEnemies {
		return s.simDamageTo(p, m, m.target)
	}
	total := 0.0
	for slot := range s.enemies {
		total += s.simDamageTo(p, m, slot)
	}
	return total
}

func (s *BattleScene) simDamageTo(p int, m simMove, slot int) float64 {
	e := &s.enemies[slot]
	if e.HP <= 0 {
		return 0
	}
	left := e.HP
	var dmg float64
	if m.idx < 0 {
		dmg = baseDamage(float64(s.effectiveAtk(p)), 100+float64(s.gaugeAtkBonus()), float64(s.effectiveEnemyDef(slot, false)), 1)
	} else {
		atk, power, def, mult := s.skillDamageInputs(p, m.data, m.target == maxEnemies, slot)
		dmg = baseDamage(atk, power, def, mult)
		if m.data.CritVsDefDown && DebuffPercent(e.Debuffs, StatDef) > 0 {
			dmg *= critDamageMultiply
		}
		if m.data.NonLethal {
			left--
		}
	}
	return min(float64(s.enemyDamageTaken(slot, int(dmg))), float64(left))
}

// simBestAttack は、pの時間あたりのダメージがいちばん大きい攻撃。
func (s *BattleScene) simBestAttack(p int) simMove {
	best := simMove{idx: -1, score: -1}
	try := func(m simMove) {
		if m.score = s.perSecond(p, s.simDamage(p, m), m.returnPos()); m.score > best.score {
			best = m
		}
	}
	for _, slot := range s.aliveEnemyIndices() {
		try(simMove{idx: -1, target: slot})
	}
	if s.sealTimer[p] > 0 {
		return best
	}
	s.eachUsableSkill(p, func(idx, lv int, data SkillLevelData) {
		if data.targetsAlly() || data.PowerSingle <= 0 && data.PowerAll <= 0 {
			return
		}
		for _, target := range s.simTargets(p, data) {
			try(simMove{idx: idx, lv: lv, target: target, data: data})
		}
	})
	return best
}

// simTargets は、pが技dataを使える相手(simMove.targetと同じ番号)。
func (s *BattleScene) simTargets(p int, data SkillLevelData) []int {
	switch {
	case data.Target == TargetSelf:
		return []int{p}
	case data.targetsAlly():
		return s.allyTargetOptions(data)
	}
	var out []int
	if data.Target != TargetAll {
		out = s.aliveEnemyIndices()
	}
	if data.Target == TargetAll || data.Target == TargetBoth {
		out = append(out, maxEnemies)
	}
	return out
}

// simThreat は、敵がこの先どれだけ痛いかの見こみ。
type simThreat struct {
	perSec float64                        // 味方全員が、1秒あたりに受けるダメージ
	hits   [maxEnemies][partySize]float64 // どの敵から、1秒あたり何回当たるか
	worst  [partySize]float64             // 1回で受けるかもしれない、いちばん大きいダメージ
	single [partySize]float64             // worstのうち、1人を狙う攻撃だけ(かばえる)
}

func (s *BattleScene) simThreat() simThreat {
	var t simThreat
	alive := s.alivePartyMembers()
	if len(alive) == 0 {
		return t
	}
	cover := -1
	for i, n := range s.coverCount {
		if n > 0 && s.game.PlayerHP[i] > 0 {
			cover = i
			break
		}
	}
	for _, slot := range s.aliveEnemyIndices() {
		e := &s.enemies[slot]
		actor := s.enemyActorIndex(slot)
		// chanceは、この敵の番に使う割合。0でも、出るかもしれない技としては数える。
		add := func(chance float64, sk EnemySkill) {
			rate := s.perSecond(actor, chance, sk.ReturnPosition)
			if sk.Repeat {
				rate *= 2
			}
			for _, i := range alive {
				magic := sk.Element != ElemPhysicalNone
				dmg := baseDamage(float64(s.effectiveEnemyAtk(slot, magic)), float64(sk.Power), float64(s.effectivePlayerDef(i, magic)), 1)
				hits := rate
				if sk.HPToOne {
					dmg = float64(s.game.PlayerHP[i] - 1)
				} else if dmg > t.worst[i] {
					t.worst[i] = dmg
				}
				if sk.Target != TargetAll {
					if !sk.HPToOne {
						t.single[i] = max(t.single[i], dmg)
					}
					switch cover {
					case -1:
						hits /= float64(len(alive))
					case i:
					default:
						hits = 0
					}
				}
				t.perSec += dmg * hits
				if dmg > 0 {
					t.hits[slot][i] += hits
				}
			}
		}
		rest := 1.0
		for _, sk := range e.Skills {
			if sk.OnceBelow > 0 || !sk.usableAt(e.HP, e.MaxHP) {
				continue
			}
			chance := 0.0
			if sk.random() {
				chance = min(float64(sk.Chance)/100, rest)
				rest -= chance
			}
			if sk.touchesParty() {
				add(chance, sk)
			}
		}
		add(rest, EnemySkill{Power: 100, Element: ElemPhysicalNone, Target: TargetSingle, ReturnPosition: enemyNormalAttackReturnPosition})
	}
	return t
}

// simForecast は、今のままなら戦いがどう進むかの見こみ。
type simForecast struct {
	moves  [partySize]simMove // それぞれのいちばん強い攻撃(倒れていればscoreは0)
	party  float64            // 味方全員の、1秒あたりのダメージ
	left   float64            // 倒すまでの秒数
	threat simThreat
	danger bool
}

func (s *BattleScene) simForecast() simForecast {
	f := simForecast{left: simMaxLeft, threat: s.simThreat()}
	partyHP, enemyHP := 0.0, 0.0
	for _, i := range s.alivePartyMembers() {
		f.moves[i] = s.simBestAttack(i)
		f.party += f.moves[i].score
		partyHP += float64(s.game.PlayerHP[i])
	}
	for _, slot := range s.aliveEnemyIndices() {
		enemyHP += float64(s.enemies[slot].HP)
	}
	if f.party > 0 {
		f.left = min(enemyHP/f.party, simMaxLeft)
	}
	f.danger = f.threat.perSec*f.left > partyHP*simDangerLoss
	return f
}

// worth は、受けるはずだったダメージamountを減らせたときの値打ち。長く戦える分だけ、
// 味方が与えるダメージが増えたと考える。
func (f *simForecast) worth(amount float64) float64 {
	if f.threat.perSec <= 0 {
		return 0
	}
	return amount * f.party / f.threat.perSec * simLaterSave
}

// saveWorth は、次の攻撃で倒れるはずの味方iを守る値打ち。
func (f *simForecast) saveWorth(i int) float64 {
	hits := 0.0
	for slot := range f.threat.hits {
		hits += f.threat.hits[slot][i]
	}
	return f.moves[i].score * f.left * simSaveWorth * simLaterSave * min(hits*f.left, 1)
}

// simWhile は、applyで能力を変えた間だけ、見こみを計算し直す。使い終わったら元に戻す。
// 返すのは、1秒あたりの、増えるダメージと減る被ダメージ。
func (s *BattleScene) simWhile(f *simForecast, apply func()) (gain, saved float64) {
	partyBuffs, partyDebuffs, cover := s.PlayerBuffs, s.PlayerDebuffs, s.coverCount
	var enemyDebuffs [maxEnemies][]Debuff
	for i := range s.enemies {
		enemyDebuffs[i] = s.enemies[i].Debuffs
	}
	apply()
	for _, i := range s.alivePartyMembers() {
		gain += s.perSecond(i, s.simDamage(i, f.moves[i]), f.moves[i].returnPos()) - f.moves[i].score
	}
	if f.danger {
		saved = f.threat.perSec - s.simThreat().perSec
	}
	s.PlayerBuffs, s.PlayerDebuffs, s.coverCount = partyBuffs, partyDebuffs, cover
	for i := range s.enemies {
		s.enemies[i].Debuffs = enemyDebuffs[i]
	}
	return gain, saved
}

// simSupport は、pが技mを使ったときの、ダメージのほかの値打ち(増える・減らせる
// ダメージの合計)。
func (s *BattleScene) simSupport(p int, m simMove, f *simForecast) float64 {
	d := m.data
	total := 0.0
	if d.CoverCount > 0 {
		return s.simCover(p, d, f)
	}
	for _, e := range d.Effects {
		one := []SkillEffect{e}
		gain, saved := s.simWhile(f, func() {
			switch isAll := m.target == maxEnemies; {
			case d.targetsAlly():
				for _, i := range s.alivePartyMembers() {
					if i == m.target || m.target == partySize {
						s.applySkillEffects(one, false, i, m.target == partySize)
					}
				}
			default:
				for _, slot := range s.aliveEnemyIndices() {
					if (slot == m.target || isAll) && !s.enemyInvincible(slot) {
						s.applySkillEffects(one, true, slot, isAll)
					}
				}
			}
			s.applyExtraEffects(one, p)
		})
		total += (gain*simLaterGain + f.worth(saved)) * min(e.Seconds, f.left)
	}
	if d.CounterSeconds > 0 && s.counterTimer[p] <= 0 {
		power := (100 + float64(s.gaugeAtkBonus())) * (1 + float64(d.CounterBonus)/100) * simLaterSave
		for _, slot := range s.aliveEnemyIndices() {
			dmg := baseDamage(float64(s.effectiveAtk(p)), power, float64(s.effectiveEnemyDef(slot, false)), 1)
			total += float64(s.enemyDamageTaken(slot, int(dmg))) * f.threat.hits[slot][p] * min(d.CounterSeconds, f.left)
		}
	}
	if d.GuardCount > 0 {
		for _, i := range s.alivePartyMembers() {
			hp, worst := float64(s.game.PlayerHP[i]), f.threat.worst[i]
			if i != m.target && m.target != partySize || s.guardCount[i] > 0 || worst < hp {
				continue
			}
			total += f.worth(hp)*float64(d.GuardCount) + f.saveWorth(i)
		}
	}
	return total
}

// simCover は「かばう」の値打ち: 自分が受けたほうが減るダメージが小さい分と、
// 次の攻撃で倒れそうな味方を守る分。自分が倒れるなら使わない。
func (s *BattleScene) simCover(p int, d SkillLevelData, f *simForecast) float64 {
	for _, n := range s.coverCount {
		if n > 0 {
			return 0
		}
	}
	if f.threat.single[p]*float64(d.CoverCount) >= float64(s.game.PlayerHP[p]) {
		return 0
	}
	_, saved := s.simWhile(f, func() {
		s.coverCount[p] = d.CoverCount
		for _, e := range d.Effects {
			s.applySkillEffects([]SkillEffect{e}, false, p, false)
		}
	})
	total, hits := 0.0, 0.0
	for _, i := range s.alivePartyMembers() {
		for slot := range f.threat.hits {
			hits += f.threat.hits[slot][i]
		}
		if i != p && f.threat.single[i] >= float64(s.game.PlayerHP[i]) {
			total += f.saveWorth(i)
		}
	}
	if hits > 0 {
		total += f.worth(saved) * min(float64(d.CoverCount)/hits, f.left)
	}
	return total
}

// simAct は、「たたかう」より値打ちの大きい技があれば使う。
func (s *BattleScene) simAct(p int) bool {
	if len(s.aliveEnemyIndices()) == 0 {
		return false
	}
	f := s.simForecast()
	best := simMove{idx: -1, score: -1}
	try := func(m simMove) {
		total := 0.0
		if !m.data.targetsAlly() {
			total = s.simDamage(p, m)
		}
		if m.idx >= 0 {
			total += s.simSupport(p, m, &f)
		}
		if m.score = s.perSecond(p, total, m.returnPos()); m.score > best.score {
			best = m
		}
	}
	for _, slot := range s.aliveEnemyIndices() {
		try(simMove{idx: -1, target: slot})
	}
	s.eachUsableSkill(p, func(idx, lv int, data SkillLevelData) {
		if data.IsHeal || data.ReviveHPPercent > 0 { // 回復と復活はsimRecoverで決める
			return
		}
		for _, target := range s.simTargets(p, data) {
			try(simMove{idx: idx, lv: lv, target: target, data: data})
		}
	})
	if best.idx < 0 {
		return false
	}
	s.chooseSkill(p, best.idx, best.lv)
	switch {
	case best.data.Target == TargetSelf:
		s.executeSelfSkill()
	case best.data.targetsAlly():
		s.healTargetIndex = best.target
		return s.executeAllySkill(p, best.data)
	default:
		s.targetIndex = best.target
		s.executeAttackSkill(p)
	}
	return true
}
