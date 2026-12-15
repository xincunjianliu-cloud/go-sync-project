package main

type SkillSoundCue struct {
	// Frame is the 1-based animation frame at which the clip starts.
	Frame int
	Key   string
}

// partySkillSoundCues は技ごとの、音を鳴らすコマの表。コマは絵
// (player_attack_N.png)の動きに合わせてあるので、絵のコマを足したり
// 削ったりしたら、ここも合わせて直す。
var partySkillSoundCues = [partySize]map[string][]SkillSoundCue{
	{
		"スマッシュ": {
			{Frame: 1, Key: "skill_dash"},
			{Frame: 5, Key: "skill_charge"},
			{Frame: 9, Key: "skill_blast"},
		},
		"クラッシュサークル": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 6, Key: "skill_air"},
		},
		"フレイム": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 6, Key: "skill_fire"},
		},
		"ブレイブアップ": {
			{Frame: 1, Key: "skill_rising"},
		},
		"ヒールウィンド": {
			{Frame: 1, Key: "skill_strings"},
			{Frame: 10, Key: "skill_high"},
		},
		"みやぶる": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 6, Key: "skill_machine"},
		},
	},
	{
		"スーパーヒーリング": {
			{Frame: 4, Key: "skill_staff"},
		},
		"再起の光": {
			{Frame: 1, Key: "skill_slash"},
			{Frame: 14, Key: "skill_slash_2"},
			{Frame: 25, Key: "skill_slash_3"},
		},
		"ヒャッコルマジック": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 5, Key: "skill_glass"},
			{Frame: 5, Key: "skill_ice"},
			{Frame: 12, Key: "skill_blast"},
		},
		"聖攻魔攻": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 14, Key: "skill_glass"},
		},
		"フィナーレソング": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 14, Key: "skill_glass"},
		},
		"妖艶の舞": {
			{Frame: 1, Key: "skill_rising"},
		},
	},
	{
		"かばう": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 6, Key: "skill_sharp_tom"},
		},
		"ビルドアップ": {
			{Frame: 1, Key: "skill_rising"},
		},
		"エレクトロパンチ": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 5, Key: "skill_blast"},
			{Frame: 7, Key: "skill_electric"},
		},
		"黒蹴爆裂": {
			{Frame: 5, Key: "skill_blast"},
		},
		"守りの祈り": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 10, Key: "skill_glass"},
		},
		"カウンター": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 10, Key: "skill_glass"},
		},
	},
	{
		"フレイムアックス": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 6, Key: "skill_glass"},
			{Frame: 6, Key: "skill_fire_puff"},
			{Frame: 17, Key: "skill_rising"},
			{Frame: 25, Key: "skill_blast"},
		},
		"ヒャッコルアックス": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 6, Key: "skill_glass"},
			{Frame: 6, Key: "skill_ice"},
			{Frame: 13, Key: "skill_rising"},
			{Frame: 25, Key: "skill_blast"},
		},
		"エレクトロアックス": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 8, Key: "skill_glass"},
			{Frame: 8, Key: "skill_electric"},
			{Frame: 14, Key: "skill_rising"},
			{Frame: 19, Key: "skill_blast"},
		},
		"ウィンガアックス": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 8, Key: "skill_glass"},
			{Frame: 8, Key: "skill_wind"},
			{Frame: 12, Key: "skill_rising"},
			{Frame: 17, Key: "skill_blast"},
		},
		"アックスメテオ": {
			{Frame: 1, Key: "skill_slash"},
			{Frame: 17, Key: "skill_slash_2"},
			{Frame: 28, Key: "skill_slash_3"},
		},
		"ドレインアックス": {
			{Frame: 1, Key: "skill_charge"},
			{Frame: 15, Key: "skill_heal"},
		},
	},
}

func skillSoundCuesFor(charIdx, skillIdx int) []SkillSoundCue {
	if charIdx < 0 || charIdx >= partySize {
		return nil
	}
	skills := characterSkillSets[charIdx]
	if skillIdx < 0 || skillIdx >= len(skills) {
		return nil
	}
	return partySkillSoundCues[charIdx][skills[skillIdx].Name]
}

func (s *BattleScene) startSkillSE(charIdx, skillIdx int) {
	s.skillSEAll = skillSoundCuesFor(charIdx, skillIdx)
	s.restartSkillSE()
}

// restartSkillSE は最後に使った技の音を1コマ目から鳴らし直す。巻き戻し中は
// 攻撃技のアニメが2回流れるので、2回目の始まりで呼ぶ。
func (s *BattleScene) restartSkillSE() {
	s.skillSECues = s.skillSEAll
	s.skillSEElapsed = 0
	s.playSkillSECues(1)
}

func (s *BattleScene) updateSkillSE(dt float64) {
	if len(s.skillSECues) == 0 {
		return
	}
	s.skillSEElapsed += max(dt, 0)
	frame := 1 + int(s.skillSEElapsed/battleActionFrameDur)
	s.playSkillSECues(frame)
}

func (s *BattleScene) playSkillSECues(frame int) {
	for len(s.skillSECues) > 0 && s.skillSECues[0].Frame <= frame {
		if s.game.Audio != nil {
			s.game.Audio.PlaySEByKey(s.skillSECues[0].Key)
		}
		s.skillSECues = s.skillSECues[1:]
	}
	if len(s.skillSECues) == 0 {
		s.skillSEElapsed = 0
	}
}
