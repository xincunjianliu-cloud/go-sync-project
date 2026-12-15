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
	// is left over of 100% across its skills is a normal attack. In
	// enemySkillTable it is the 発動条件 default (0 = none); an enemy's own
	// chance from its 技 column replaces it (enemySkillList).
	Chance int
	// ReturnPosition is where the enemy's timeline icon reappears (0-100)
	// after this skill is used, independent of the Speed stat (100 - CT).
	ReturnPosition float64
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

// pickEnemySkill rolls which skill an enemy with mp MP uses: roll is 0-99,
// and each skill takes its Chance% of the range in order. It returns the
// 1-based skill index, or 0 for a normal attack (the rest of the range, a
// skill the enemy lacks the MP for, or banned). banned is the 1-based index
// of a skill the enemy may not use this turn (0 = none): bosses pass the
// skill they used on their last turn, so they never use one twice in a row.
func pickEnemySkill(skills []EnemySkill, mp, roll, banned int) int {
	for i, sk := range skills {
		if roll < sk.Chance {
			if mp < sk.MPCost || i+1 == banned {
				return 0
			}
			return i + 1
		}
		roll -= sk.Chance
	}
	return 0
}
