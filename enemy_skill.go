package main

// EnemySkill is one row of the 敵の技 sheet. The table itself,
// enemySkillTable, is generated into enemy_skills_generated.go by
// tools/genstats and keyed by Name; which enemy uses which skills is set by
// name in the enemy/boss sheets' 技 column (EnemyStats.Skills).
type EnemySkill struct {
	Name    string
	Target  SkillTarget
	Element Element // ElemPhysicalNone or ElemMagicNone
	Power   int
	MPCost  int
	// Effects are applied to the party members hit. Only debuffs make sense
	// here: buff effects would land on the player.
	Effects []SkillEffect
	// Knockback pushes each party member hit back on the timeline (0-100).
	Knockback float64
	// Repeat makes the enemy use the skill once more right after it.
	Repeat bool
	// Chance is the % chance per turn that the enemy picks this skill. What
	// is left over of 100% across its skills is a normal attack.
	Chance int
	// ReturnPosition is where the enemy's timeline icon reappears (0-100)
	// after this skill is used, independent of the Speed stat (100 - CT).
	ReturnPosition float64
}

// enemySkillList looks up skill names in enemySkillTable. Unknown names are
// skipped (TestEnemySkillNamesExist catches typos).
func enemySkillList(names []string) []EnemySkill {
	if len(names) == 0 {
		return nil
	}
	out := make([]EnemySkill, 0, len(names))
	for _, name := range names {
		if sk, ok := enemySkillTable[name]; ok {
			out = append(out, sk)
		}
	}
	return out
}

// pickEnemySkill rolls which skill an enemy with mp MP uses: roll is 0-99,
// and each skill takes its Chance% of the range in order. It returns the
// 1-based skill index, or 0 for a normal attack (the rest of the range, or
// a skill the enemy lacks the MP for).
func pickEnemySkill(skills []EnemySkill, mp, roll int) int {
	for i, sk := range skills {
		if roll < sk.Chance {
			if mp < sk.MPCost {
				return 0
			}
			return i + 1
		}
		roll -= sk.Chance
	}
	return 0
}
