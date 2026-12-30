//go:build js

package main

import (
	"errors"
	"syscall/js"
	"time"
)

// webSound はWeb版の、音を鳴らす所。中身は web/audio.js。
type webSound struct {
	js js.Value // 音の出ないブラウザではundefined
}

func newSoundOutput() soundOutput {
	return webSound{js.Global().Get("gameAudio")}
}

var errNoWebAudio = errors.New("このブラウザでは音が出せない")

// decode はブラウザ組み込みのデコーダでほどく。別のスレッドで動くので画面は止まらない
// (Go製のデコーダをwasmで動かすと、1曲あたり十数秒、ゲーム全体が固まる)。ほどいた音は
// ブラウザの側に置く。
func (w webSound) decode(path string, mp3 []byte) (int, error) {
	if !w.js.Truthy() {
		return 0, errNoWebAudio
	}
	u8 := js.Global().Get("Uint8Array").New(len(mp3))
	js.CopyBytesToJS(u8, mp3)
	size, err := awaitPromise(w.js.Call("decode", path, u8))
	if err != nil {
		return 0, err
	}
	return size.Int(), nil
}

// call は音の出ないブラウザでは何もせず、undefinedを返す。
func (w webSound) call(name string, args ...any) js.Value {
	if !w.js.Truthy() {
		return js.Undefined()
	}
	return w.js.Call(name, args...)
}

func (w webSound) forget(path string)                { w.call("forget", path) }
func (w webSound) playEffect(path string, times int) { w.call("playEffect", path, times) }
func (w webSound) setEffectVolume(volume float64)    { w.call("setEffectVolume", volume) }
func (w webSound) stopMusic()                        { w.call("stopMusic") }
func (w webSound) pauseMusic()                       { w.call("pauseMusic") }
func (w webSound) resumeMusic()                      { w.call("resumeMusic") }
func (w webSound) setMusicVolume(volume float64)     { w.call("setMusicVolume", volume) }
func (w webSound) musicPlaying() bool                { return w.call("musicPlaying").Truthy() }

func (w webSound) startMusic(intro, path string, loop bool, volume float64) {
	w.call("startMusic", intro, path, loop, volume)
}

func (w webSound) musicPosition() (position, length time.Duration) {
	if !w.js.Truthy() {
		return 0, 0
	}
	seconds := func(name string) time.Duration {
		return time.Duration(w.js.Call(name).Float() * float64(time.Second))
	}
	return seconds("musicPosition"), seconds("musicSeconds")
}
