package main

type PlayerStats struct {
	HP       int
	MP       int
	PhysAtk  int
	MagicAtk int
	PhysDef  int
	MagicDef int
	Spd      int
	Luck     int
}

type EnemyStats struct {
	Name          string
	Lv            int
	Exp           int
	HP            int
	MP            int
	PhysAtk       int
	MagicAtk      int
	PhysDef       int
	MagicDef      int
	Spd           int
	SP            int
	Element       Element
	ElementResist [elementalTypeCount]int
	Drops         []ItemDrop
	// Skills are the skills in enemySkillTable (enemy_skills_generated.go)
	// this enemy uses, with its own chance for each, from the spreadsheet's
	// 技 column.
	Skills []EnemySkillUse
}
