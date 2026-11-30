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
