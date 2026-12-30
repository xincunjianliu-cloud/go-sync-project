package main

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// fakeSound は音を鳴らさず、頼まれたことを覚えておくだけの soundOutput。
type fakeSound struct {
	music   bgmRequest // 流している曲(止まっていれば空)
	loop    bool
	volume  float64
	paused  bool
	effects []string
	forgot  []string
}

func (f *fakeSound) decode(path string, mp3 []byte) (int, error) { return len(mp3), nil }
func (f *fakeSound) forget(path string)                          { f.forgot = append(f.forgot, path) }
func (f *fakeSound) playEffect(path string, times int) {
	f.effects = append(f.effects, fmt.Sprint(path, "x", times))
}
func (f *fakeSound) setEffectVolume(float64) {}
func (f *fakeSound) startMusic(intro, path string, loop bool, volume float64) {
	f.music, f.loop, f.volume, f.paused = bgmRequest{intro: intro, path: path}, loop, volume, false
}
func (f *fakeSound) stopMusic()               { f.music = bgmRequest{} }
func (f *fakeSound) pauseMusic()              { f.paused = true }
func (f *fakeSound) resumeMusic()             { f.paused = false }
func (f *fakeSound) setMusicVolume(v float64) { f.volume = v }
func (f *fakeSound) musicPlaying() bool       { return f.music.path != "" && !f.paused }
func (f *fakeSound) musicPosition() (position, length time.Duration) {
	return time.Second, time.Minute
}

// newTestAudio は、readyの音が鳴らせる状態のAudioManagerを作る。
func newTestAudio(ready ...string) (*AudioManager, *fakeSound) {
	out := &fakeSound{}
	a := NewAudioManager(out)
	for _, p := range ready {
		a.decoded[p] = 1
	}
	return a, out
}

func (a *AudioManager) updateFor(seconds float64) {
	for range int(seconds * 60) {
		a.Update(1.0 / 60)
	}
}

// 曲の用意ができるまでは待ち、できたら流し始める。
func TestBGMStartWaitsForDecode(t *testing.T) {
	a, out := newTestAudio()
	a.loading["x.mp3"] = true // デコード中扱い
	a.PlayBGM("x.mp3", 0)
	if out.musicPlaying() || !a.IsLoading() {
		t.Fatalf("playing=%v IsLoading=%v, want waiting", out.musicPlaying(), a.IsLoading())
	}
	a.store("x.mp3", 4, nil)
	a.Update(1.0 / 60)
	if out.music.path != "x.mp3" || !out.loop || a.IsLoading() {
		t.Fatalf("music=%v loop=%v IsLoading=%v after decode finished", out.music, out.loop, a.IsLoading())
	}
}

// 用意できなかった曲を待ち続けない。出だしだけが無ければ、続きから流す。
func TestBGMFailureDoesNotBlock(t *testing.T) {
	a, out := newTestAudio(bgmVictoryLoop)
	a.store(bgmTitle, 0, errSoundEmpty)
	a.PlayBGM(bgmTitle, 0)
	if a.IsLoading() || out.musicPlaying() {
		t.Error("壊れた曲を待っている")
	}
	a.store(bgmVictoryIntro, 0, errSoundEmpty)
	a.PlayBGMWithIntro(bgmVictoryIntro, bgmVictoryLoop)
	if out.music != (bgmRequest{path: bgmVictoryLoop}) {
		t.Errorf("music = %v, want the loop without the intro", out.music)
	}
}

func TestBGMWithIntroPlaysBothAsOneTrack(t *testing.T) {
	a, out := newTestAudio(bgmVictoryIntro, bgmVictoryLoop)
	a.PlayBGMWithIntro(bgmVictoryIntro, bgmVictoryLoop)
	if out.music != (bgmRequest{intro: bgmVictoryIntro, path: bgmVictoryLoop}) || !out.loop {
		t.Fatalf("music = %v loop=%v", out.music, out.loop)
	}
	if !a.isBGMInUse(bgmVictoryIntro) || !a.isBGMInUse(bgmVictoryLoop) {
		t.Error("流している曲が使用中になっていない")
	}
}

// 今の曲が消えてから次の曲へ替わり、その曲は設定の音量まで上がる。
func TestFadeOutThenPlaySwitchesAtSilence(t *testing.T) {
	a, out := newTestAudio(bgmField1, bgmField2)
	full := a.effectiveBGMVolume()
	a.PlayBGM(bgmField1, 0)
	if out.volume != full {
		t.Fatalf("volume = %v, want %v", out.volume, full)
	}
	a.FadeOutThenPlay(bgmField2, 1, 1)
	a.updateFor(0.5)
	if out.music.path != bgmField1 || out.volume > full*0.6 || out.volume < full*0.4 || !a.IsSwitching() {
		t.Fatalf("途中: music=%v volume=%v", out.music, out.volume)
	}
	a.updateFor(0.6)
	if out.music.path != bgmField2 || a.IsSwitching() {
		t.Fatalf("消えた後: music=%v switching=%v", out.music, a.IsSwitching())
	}
	a.updateFor(1.1)
	if out.volume != full || a.fade != bgmSteady {
		t.Fatalf("上がりきった音量 = %v, want %v", out.volume, full)
	}
}

// 音量を0にしていても、曲の切り替えは止まらない。
func TestFadeOutWorksAtZeroVolume(t *testing.T) {
	a, out := newTestAudio(bgmField1, bgmField2)
	a.SetVolume(0)
	a.PlayBGM(bgmField1, 0)
	a.FadeOutThenPlay(bgmField2, 1, 0)
	a.updateFor(0.1)
	if out.music.path != bgmField2 {
		t.Fatalf("music = %v, want field2", out.music)
	}
	a.FadeOutBGM(1)
	a.updateFor(0.1)
	if out.musicPlaying() {
		t.Fatal("音量0の曲が止まらない")
	}
}

// 消えていく途中で同じ曲を頼むと、頭に戻さずに音量だけ戻す。
func TestSameBGMComesBackWithoutRestart(t *testing.T) {
	a, out := newTestAudio(bgmField1, bgmField2)
	a.PlayBGM(bgmField1, 0)
	a.FadeOutThenPlay(bgmField2, 1, 0)
	a.updateFor(0.5)
	a.FadeOutThenPlay(bgmField1, 1, 0.5)
	a.updateFor(2)
	if out.music.path != bgmField1 || out.volume != a.effectiveBGMVolume() || a.IsSwitching() {
		t.Fatalf("music=%v volume=%v switching=%v", out.music, out.volume, a.IsSwitching())
	}
}

func TestFadeOutBGMCancelsPendingPlayback(t *testing.T) {
	a, out := newTestAudio()
	a.loading[bgmTalkTense] = true
	a.PlayBGM(bgmTalkTense, 0)
	a.FadeOutBGM(msgBGMFadeOut)
	a.store(bgmTalkTense, 1, nil)
	a.updateFor(1)
	if out.musicPlaying() || a.IsLoading() || a.IsSwitching() {
		t.Fatal("取りやめた曲が流れた")
	}
}

// フェードインの途中で音量を変えたら、すぐ新しい音量にする。
func TestChangingBGMVolumeEndsFadeIn(t *testing.T) {
	a, out := newTestAudio(bgmField1)
	a.PlayBGM(bgmField1, 1)
	a.updateFor(0.2)
	a.SetVolume(0.2)
	a.SetMasterVolume(0.5)
	a.updateFor(0.2)
	if out.volume != 0.1 {
		t.Fatalf("volume = %v, want 0.1", out.volume)
	}
}

// 曲が消えていく途中で音量を変えても、曲を切り替える予定は変わらない。
func TestVolumeChangeKeepsFadeOut(t *testing.T) {
	a, out := newTestAudio(bgmField1, bgmField2)
	a.PlayBGM(bgmField1, 0)
	a.FadeOutThenPlay(bgmField2, 1, 0)
	a.updateFor(0.5)
	before := out.volume
	a.SetVolume(1)
	if out.volume != before {
		t.Error("消えていく途中の曲が大きくなった")
	}
	a.updateFor(0.6)
	if out.music.path != bgmField2 {
		t.Error("音量を変えたら曲の切り替えが止まった")
	}
}

// 用意できなかった効果音は、通信の失敗なら時間をおいて取り直し、中身が壊れて
// いるなら取り直さない。
func TestFailedSoundRetriesOnlyAfterFetchError(t *testing.T) {
	a, _ := newTestAudio()
	failed := func(path string) bool { return a.settled(path) && !a.ready(path) }
	seCursor, seCancel := seByKey["cursor"], seByKey["cancel"]
	a.store(seCursor, 0, errSoundEmpty)
	a.store(seCancel, 0, fmt.Errorf("%w: 圏外", errSoundFetch))
	a.Prewarm(prioSoon, seCursor, seCancel)
	if !failed(seCursor) || !failed(seCancel) {
		t.Fatal("失敗した直後に取り直した")
	}

	a.mu.Lock()
	a.failed[seCancel] = time.Now().Add(-time.Second)
	a.mu.Unlock()
	a.Prewarm(prioSoon, seCancel)
	for deadline := time.Now().Add(10 * time.Second); !a.ready(seCancel); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("時間をおいても取り直せない")
		}
	}
}

// 同じフレームに同じ効果音を何回頼んでも1回だけで、次のフレームにはまた鳴らせる。
func TestSameSoundStartsOncePerFrame(t *testing.T) {
	a, out := newTestAudio(seByKey["level_up"], seByKey["dash"])
	a.PlaySEByKey("level_up")
	a.PlaySEByKey("level_up")
	a.PlaySEByKeyRepeated("dash", 3)
	a.Update(1.0 / 60)
	a.PlaySEByKey("level_up")
	want := []string{seByKey["level_up"] + "x1", seByKey["dash"] + "x3", seByKey["level_up"] + "x1"}
	if !slices.Equal(out.effects, want) {
		t.Errorf("鳴った音 = %v, want %v", out.effects, want)
	}
}

// ---- 曲を取っておく量 ----

// bgmOfThirds は、3曲で容量の上限を少し超える大きさの、鳴らせる曲を4つ作る。
func bgmOfThirds(a *AudioManager) []string {
	paths := []string{"assets/bgm/a.mp3", "assets/bgm/b.mp3", "assets/bgm/c.mp3", "assets/bgm/d.mp3"}
	for _, p := range paths {
		a.decoded[p] = maxCachedBGMBytes/3 + 1
	}
	return paths
}

// 合計が上限を超えたら古い曲から手放し、直近の曲と、使っている・固定した曲は残す。
func TestBGMCacheLimit(t *testing.T) {
	for _, tt := range []struct {
		name string
		keep func(a *AudioManager, path string)
	}{
		{"流している曲", func(a *AudioManager, path string) { a.playing.path = path }},
		{"再生待ちの曲", func(a *AudioManager, path string) { a.pending.path = path }},
		{"次に流す曲", func(a *AudioManager, path string) { a.next.path = path }},
		{"固定した曲", func(a *AudioManager, path string) { a.PinBGM([]string{path}) }},
	} {
		a, out := newTestAudio()
		paths := bgmOfThirds(a)
		tt.keep(a, paths[0])
		a.Prewarm(prioSoon, paths...)
		if !a.ready(paths[0]) {
			t.Errorf("%sを手放した", tt.name)
		}
		if a.ready(paths[1]) || !slices.Contains(out.forgot, paths[1]) {
			t.Errorf("%s: 古い曲がメモリに残っている", tt.name)
		}
		if !a.ready(paths[2]) || !a.ready(paths[3]) {
			t.Errorf("%s: 直近の曲を手放した", tt.name)
		}
	}
}
