package main

// EnemySkill is one row of the 敵の技 sheet. The table itself,
// enemySkillTable, is generated into enemy_skills_generated.go by
// tools/genstats and keyed by Name; which enemy uses which skills is set by
// name in the enemy/boss sheets' 技 column (EnemyStats.Skills).
type EnemySkill struct {
	Name    string
	Target  SkillTarget
	Element Element // ElemPhysicalNone or ElemMagicNone
	Power   int     // 0 = no damage: only its effects, or nothing at all
	// Effects are applied to the party members hit. Only debuffs make sense
	// here: buff effects would land on the player.
	Effects []SkillEffect
	// Knockback pushes each party member hit back on the timeline (0-100).
	Knockback float64
	// Repeat makes the enemy use the skill once more right after it.
	Repeat bool

	// SealSeconds > 0 leaves the party members hit with たたかう as their only
	// command for that long. HPToOne takes them to 1 HP whatever the Power.
	SealSeconds float64
	HPToOne     bool
	// MaxHPPercent > 0 lowers the max HP of the party members hit to that much
	// of the original, until the battle ends (lowerMaxHP).
	MaxHPPercent int

	// What the skill does to its user, once the hits have landed. It heals
	// DrainNum/DrainDen of the damage dealt, at most DrainMax (0 = no limit).
	// Percentages are of max HP. Losing HP this way can kill the user.
	DrainNum, DrainDen, DrainMax int

	SelfHealPercent int
	SelfLoss        int
	SelfLossPercent int
	SelfEffects     []SkillEffect

	// The same for every living enemy, the user included.
	TeamHealPercent int
	TeamEffects     []SkillEffect

	// CounterSeconds > 0 puts the user in counter stance: party attacks that
	// hurt it are answered with CounterSkill ("" = a normal attack), whose
	// power goes up by CounterBonus%.
	CounterSeconds float64
	CounterBonus   int
	CounterSkill   string

	// InvincibleSeconds > 0 makes every party attack do nothing to the user.
	InvincibleSeconds float64
	// For WeakSeconds the user's defenses are 1 (DefToOne) and the damage it
	// takes is DamagePercent% of the usual (1000 = ten times).
	WeakSeconds   float64
	DefToOne      bool
	DamagePercent int

	// GaugeToZero empties the party's synergy gauge (TP).
	GaugeToZero bool

	// When the skill is used (pickEnemySkill). It can only be used while the
	// user has at least MinHP% and less than BelowHP% of its HP (BelowHP 0 =
	// no upper end). OnceBelow > 0: used on the first turn below that HP%,
	// once a battle, and never at random. After != "": used on the turn right
	// after that skill, always, and never at random.
	MinHP, BelowHP int
	OnceBelow      int
	After          string

	// Chance is the % chance per turn that the enemy picks this skill. What
	// is left over of 100% across its skills is a normal attack. It comes from
	// the enemy's 技 column (enemySkillList); enemySkillTable leaves it 0.
	Chance int
	// ReturnPosition is where the enemy's timeline icon reappears (0-100)
	// after this skill is used, independent of the Speed stat (100 - CT).
	ReturnPosition float64
}

// touchesParty reports whether the skill does anything to the party, i.e.
// whether it has to be aimed and can be evaded.
func (sk EnemySkill) touchesParty() bool {
	return sk.Power > 0 || sk.HPToOne || sk.MaxHPPercent > 0 || len(sk.Effects) > 0 || sk.Knockback > 0 || sk.SealSeconds > 0
}

// EnemySkillUse is one skill in an enemy's 技 column: a name in
// enemySkillTable and the % chance per turn that this enemy picks it.
type EnemySkillUse struct {
	Name   string
	Chance int
}

// enemySkillList looks up an enemy's skills in enemySkillTable, each with
// the enemy's own Chance. Unknown names are skipped
// (TestEnemySkillNamesExist catches typos).
func enemySkillList(uses []EnemySkillUse) []EnemySkill {
	if len(uses) == 0 {
		return nil
	}
	out := make([]EnemySkill, 0, len(uses))
	for _, u := range uses {
		if sk, ok := enemySkillTable[u.Name]; ok {
			sk.Chance = u.Chance
			out = append(out, sk)
		}
	}
	return out
}

// usableAt reports whether the user's HP is in the skill's range.
func (sk EnemySkill) usableAt(hp, maxHP int) bool {
	return hp*100 >= sk.MinHP*maxHP && (sk.BelowHP == 0 || hp*100 < sk.BelowHP*maxHP)
}

// onlyHealsTeam reports whether healing the living enemies is all the skill does.
func (sk EnemySkill) onlyHealsTeam() bool {
	return sk.TeamHealPercent > 0 && !sk.touchesParty() && len(sk.TeamEffects) == 0 && len(sk.SelfEffects) == 0
}

// random reports whether the skill is picked by its Chance, as opposed to
// following another skill or firing once at an HP threshold.
func (sk EnemySkill) random() bool {
	return sk.After == "" && sk.OnceBelow == 0
}

// pickEnemySkill decides what e does this turn. The result is a 1-based index
// into e.Skills, or 0 for a normal attack; roll(n) returns 0 to n-1
// (rand.Intn). In order:
//
//  1. a OnceBelow skill whose HP threshold was passed. Passing several at
//     once uses only the lowest one; the others are skipped for good.
//  2. the skill that follows (After) the one used last turn.
//  3. one of the others usable at the current HP: each takes its Chance% of
//     the range in order, and the rest of the range is a normal attack. A
//     skill that only heals the enemies is not usable while none is hurt.
//
// A boss (NoRepeatSkill) that gets the skill it used last turn picks again
// among the others, in proportion to their Chance. It repeats the skill only
// if no other is usable (抵抗).
//
// In the balance test mode a skill chosen by hand (FirstSkill) comes before
// all of these on the enemy's first turn.
func pickEnemySkill(e *EnemyUnit, roll func(n int) int) int {
	if n := e.FirstSkill; n > 0 {
		e.FirstSkill = 0
		if sk := e.Skills[n-1]; sk.OnceBelow > 0 {
			e.OnceUsed = map[string]bool{sk.Name: true}
		}
		return n
	}
	once := -1
	for i, sk := range e.Skills {
		if sk.OnceBelow == 0 || e.OnceUsed[sk.Name] || e.HP*100 >= sk.OnceBelow*e.MaxHP {
			continue
		}
		if e.OnceUsed == nil {
			e.OnceUsed = map[string]bool{}
		}
		e.OnceUsed[sk.Name] = true
		if once < 0 || sk.OnceBelow < e.Skills[once].OnceBelow {
			once = i
		}
	}
	if once >= 0 {
		return once + 1
	}

	if e.LastSkill >= 1 && e.LastSkill <= len(e.Skills) {
		last := e.Skills[e.LastSkill-1].Name
		for i, sk := range e.Skills {
			if sk.After == last && sk.usableAt(e.HP, e.MaxHP) {
				return i + 1
			}
		}
	}

	// pick returns the skill whose share of the range r falls in, skipping the
	// one at index skip, and the size of all the shares together.
	nobodyHurt := e.HP >= e.MaxHP && !e.AllyHurt
	pick := func(r, skip int) (picked, total int) {
		picked = -1
		for i, sk := range e.Skills {
			if nobodyHurt && sk.onlyHealsTeam() {
				continue
			}
			if i == skip || !sk.random() || sk.Chance <= 0 || !sk.usableAt(e.HP, e.MaxHP) {
				continue
			}
			if r >= total && r < total+sk.Chance {
				picked = i
			}
			total += sk.Chance
		}
		return picked, total
	}
	picked, _ := pick(roll(100), -1)
	if picked < 0 {
		return 0
	}
	if e.NoRepeatSkill && picked+1 == e.LastSkill {
		if _, others := pick(0, picked); others > 0 {
			picked, _ = pick(roll(others), picked)
		}
	}
	return picked + 1
}
