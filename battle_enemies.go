package main

func (s *BattleScene) enemyActorIndex(slot int) int {
	return partySize + slot
}

func isEnemyActor(actor int) bool {
	return actor >= partySize
}

func enemySlotFromActor(actor int) int {
	return actor - partySize
}

func (s *BattleScene) aliveEnemyIndices() []int {
	var alive []int
	for i := range s.enemies {
		if s.enemies[i].HP > 0 {
			alive = append(alive, i)
		}
	}
	return alive
}

func (s *BattleScene) allEnemiesDead() bool {
	return len(s.aliveEnemyIndices()) == 0
}

func (s *BattleScene) allEnemyDeathAnimDone() bool {
	for i := range s.enemies {
		if s.enemies[i].HP <= 0 && s.enemies[i].DeathPhase < 3 {
			return false
		}
	}
	return true
}

func (s *BattleScene) totalBattleExp() int {
	total := 0
	for i := range s.enemies {
		total += s.enemies[i].Exp
	}
	if s.expBoostActive && !s.isBossBattle() {
		total *= 2
	}
	return total
}

func (s *BattleScene) totalEnemySP() int {
	total := 0
	for i := range s.enemies {
		total += s.enemies[i].SP
	}
	return total
}

func (s *BattleScene) applyDamageToEnemySlot(slot int, dmg int) {
	e := &s.enemies[slot]
	if dmg <= 0 || e.HP <= 0 {
		return
	}
	e.HP = max(e.HP-dmg, 0)
	e.HitFlashTimer = spriteFlashDuration
	if e.HP <= 0 && e.DeathPhase == 0 {
		e.DeathPhase = 1
		e.DeathTimer = 0
		e.Alpha = 1.0
		s.game.Audio.PlaySEByKey("enemy_defeated")
	}
}
