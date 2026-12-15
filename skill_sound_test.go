package main

import "testing"

func TestEveryPartySkillHasOrderedSoundCues(t *testing.T) {
	skillSets := [partySize][]SkillDef{
		Player1Skills,
		Player2Skills,
		Player3Skills,
		Player4Skills,
	}

	for charIdx, skills := range skillSets {
		for skillIdx, skill := range skills {
			cues := skillSoundCuesFor(charIdx, skillIdx)
			if len(cues) == 0 {
				t.Errorf("player%d skill %q has no sound cues", charIdx+1, skill.Name)
				continue
			}
			lastFrame := 0
			for _, cue := range cues {
				if cue.Frame < lastFrame {
					t.Errorf("player%d skill %q has unordered cue frame %d", charIdx+1, skill.Name, cue.Frame)
				}
				if _, ok := resolveSEKey(cue.Key); !ok {
					t.Errorf("player%d skill %q has unknown sound key %q", charIdx+1, skill.Name, cue.Key)
				}
				lastFrame = cue.Frame
			}
		}
	}
}

func TestSkillSoundCuesPlayAtTheirAnimationFrame(t *testing.T) {
	scene := &BattleScene{
		game:        &Game{},
		skillSECues: []SkillSoundCue{{Frame: 1, Key: "skill_charge"}, {Frame: 6, Key: "skill_blast"}},
	}

	scene.playSkillSECues(1)
	if len(scene.skillSECues) != 1 {
		t.Fatalf("remaining cues after frame 1 = %d, want 1", len(scene.skillSECues))
	}
	scene.playSkillSECues(5)
	if len(scene.skillSECues) != 1 {
		t.Fatalf("remaining cues before frame 6 = %d, want 1", len(scene.skillSECues))
	}
	scene.playSkillSECues(6)
	if len(scene.skillSECues) != 0 {
		t.Fatalf("remaining cues after frame 6 = %d, want 0", len(scene.skillSECues))
	}
}

// 技の音は、その技の絵が流れているあいだに鳴り終わること。絵のコマを
// 削って音の表を直し忘れると、ダメージのあとに音が鳴ってしまう。
func TestSkillSoundCuesFitInTheAnimation(t *testing.T) {
	for charIdx, skills := range characterSkillSets {
		for _, skill := range skills {
			row, ok := partySkillSpriteRow[charIdx][skill.Name]
			if !ok {
				t.Errorf("player%d skill %q has no sprite row", charIdx+1, skill.Name)
				continue
			}
			frames := partySpriteRowFrames[charIdx][row]
			for _, cue := range partySkillSoundCues[charIdx][skill.Name] {
				if cue.Frame < 1 || cue.Frame > frames {
					t.Errorf("player%d skill %q plays %s at frame %d, but the animation has %d frames",
						charIdx+1, skill.Name, cue.Key, cue.Frame, frames)
				}
			}
		}
	}
}

// 巻き戻し中は攻撃技のアニメが2回流れるので、音も2回とも鳴ること。
func TestRewindSecondHitReplaysSkillSound(t *testing.T) {
	g := &Game{}
	for i := range partySize {
		g.PlayerHP[i] = 100
		g.PlayerMaxHP[i] = 100
	}
	s := &BattleScene{
		game:                    g,
		enemies:                 []EnemyUnit{{HP: 1000, MaxHP: 1000}},
		attackAnimType:          animSkill,
		activeAttacker:          0,
		waitingActor:            0,
		pendingPlayerHits:       []pendingPlayerHit{{slot: 0, dmg: 5}},
		pendingPlayerHits2:      []pendingPlayerHit{{slot: 0, dmg: 5}},
		pendingDamage2Scheduled: true,
	}
	s.actionFrames[0] = partySpriteRowFrames[0][partySkillSpriteRow[0]["スマッシュ"]]
	s.startSkillSE(0, 0)
	total := len(skillSoundCuesFor(0, 0))

	const dt = 1.0 / 60
	played := total - len(s.skillSECues)
	left := len(s.skillSECues)
	for range 600 {
		s.Update(dt)
		if len(s.skillSECues) > left { // 2回目の始まりで表が戻った
			played += total - len(s.skillSECues)
		} else {
			played += left - len(s.skillSECues)
		}
		left = len(s.skillSECues)
		if s.activeAttacker < 0 && s.hitStopTimer <= 0 {
			break
		}
	}
	if played != total*2 {
		t.Fatalf("skill sounds played %d times over two hits, want %d", played, total*2)
	}
}
