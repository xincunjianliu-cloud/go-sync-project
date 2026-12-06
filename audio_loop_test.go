//go:build !js

package main

import (
	"bytes"
	"io"
	"testing"
)

func TestRepeatedPCMReaderPlaysSoundThreeTimesInSequence(t *testing.T) {
	sound := []byte{1, 2, 3, 4}
	reader := repeatedPCMReader(bytes.NewReader(sound), int64(len(sound)), 3)

	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{1, 2, 3, 4, 1, 2, 3, 4, 1, 2, 3, 4}
	if !bytes.Equal(got, want) {
		t.Fatalf("repeated sound = %v, want %v", got, want)
	}
}

func TestSERegistryContainsOnlyConfiguredEvents(t *testing.T) {
	want := map[string]bool{
		"decide": true, "cancel": true, "cursor": true, "error": true,
		"menu_open": true, "menu_close": true, "dash": true,
		"treasure_open": true, "item_get": true, "encounter": true,
		"action_start": true, "critical": true, "item_use": true,
		"enemy_defeated": true, "level_up": true, "wall_disappear": true,
		"map_move": true, "switch": true, "log_open": true,
		"dialogue_end": true, "skill_level_up": true, "skill_level_2": true,
		"skill_level_3": true, "rewind": true, "game_start": true,
		"menu_heal":  true,
		"skill_dash": true, "skill_charge": true, "skill_blast": true,
		"skill_air": true, "skill_fire": true, "skill_rising": true,
		"skill_strings": true, "skill_high": true, "skill_machine": true,
		"skill_staff": true, "skill_slash": true, "skill_slash_2": true,
		"skill_slash_3": true, "skill_ice": true, "skill_glass": true,
		"skill_sharp_tom": true, "skill_electric": true, "skill_wind": true,
		"skill_fire_puff": true, "skill_heal": true,
		"title_call": true, "attack_hit": true,
		"party_hit": true, "guard": true, "party_down": true,
		"save_done": true, "evade": true, "debuff": true,
	}

	if len(seByKey) != len(want) {
		t.Fatalf("registered SE count = %d, want %d", len(seByKey), len(want))
	}
	for key := range seByKey {
		if !want[key] {
			t.Errorf("unexpected SE key %q", key)
		}
		delete(want, key)
	}
	for key := range want {
		t.Errorf("missing SE key %q", key)
	}

	for key, path := range seByKey {
		if _, err := embeddedAssets.ReadFile(path); err != nil {
			t.Errorf("SE key %q refers to missing asset %q: %v", key, path, err)
		}
	}
	if seByKey["enemy_defeated"] != "assets/se/se_enemy_defeated.mp3" {
		t.Fatalf("enemy_defeated sound = %q, want its dedicated asset", seByKey["enemy_defeated"])
	}

	for _, key := range []string{"menu_toggle", "heal", "battle_start", "door", "skill_attack"} {
		if _, ok := resolveSEKey(key); ok {
			t.Errorf("legacy SE key %q should not be registered", key)
		}
	}
}

func TestCancelPendingLoopSwitch(t *testing.T) {
	a := &AudioManager{
		waitingLoopSwitch: true,
		pendingLoopPath:   bgmVictoryLoop,
	}

	a.cancelPendingLoopSwitch()

	if a.waitingLoopSwitch {
		t.Fatal("waitingLoopSwitch = true, want false after a new BGM request")
	}
	if a.pendingLoopPath != "" {
		t.Fatalf("pendingLoopPath = %q, want empty after a new BGM request", a.pendingLoopPath)
	}
}

func TestFadeOutBGMCancelsPendingPlayback(t *testing.T) {
	started := false
	a := &AudioManager{
		pendingStart:    func() { started = true },
		pendingPaths:    []string{bgmTalkTense},
		pendingBGM:      bgmTalkTense,
		fadeOutActive:   true,
		fadeOutNextPath: bgmTalkTense,
	}

	a.FadeOutBGM(msgBGMFadeOut)
	a.tryPendingStart()

	if started {
		t.Fatal("pending BGM started after FadeOutBGM")
	}
	if a.pendingStart != nil || len(a.pendingPaths) != 0 || a.pendingBGM != "" {
		t.Fatal("pending playback was not cleared by FadeOutBGM")
	}
	if a.fadeOutActive || a.fadeInActive || a.fadeOutNextPath != "" {
		t.Fatal("fade state was not cleared when there was no active player")
	}
}

func TestChangingBGMVolumeCancelsOldFadeInTarget(t *testing.T) {
	a := &AudioManager{
		volume:       0.7,
		masterVolume: 0.7,
		fadeInActive: true,
		fadeInTarget: 0.49,
		fadeInSpeed:  0.49,
	}

	a.SetVolume(0.2)
	a.SetMasterVolume(0.5)

	if a.fadeInActive {
		t.Fatal("fadeInActive = true after an explicit volume change")
	}
	if got, want := a.effectiveBGMVolume(), 0.1; got != want {
		t.Fatalf("effective BGM volume = %v, want %v", got, want)
	}
}
