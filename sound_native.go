//go:build !js

package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
)

const (
	sampleRate = 44100
	// pcmFrameBytes はほどいた音の1コマ(16ビット、左右)の大きさ。
	pcmFrameBytes = 4
	// musicBufferSize は曲の先回りの長さ。ほかの処理が重くなっても途切れないように長め。
	musicBufferSize = 500 * time.Millisecond
)

// nativeSound はPC版の、音を鳴らす所。
type nativeSound struct {
	context *audio.Context

	// pcm はほどいた音。裏のデコードからも触るのでmuで守る。
	mu  sync.Mutex
	pcm map[string][]byte

	effects      []*audio.Player // 鳴っている効果音
	effectVolume float64

	music       *audio.Player
	musicLength time.Duration
}

func newSoundOutput() soundOutput {
	return &nativeSound{context: audio.NewContext(sampleRate), pcm: map[string][]byte{}}
}

func (n *nativeSound) decode(path string, data []byte) (int, error) {
	d, err := mp3.DecodeWithSampleRate(sampleRate, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	pcm, err := io.ReadAll(d)
	if err != nil {
		return 0, err
	}
	pcm = trimTrailingSilence(pcm)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.pcm[path] = pcm
	return len(pcm), nil
}

// trimTrailingSilence はほどいた音の末尾の、完全な無音(mp3にするときに付くすき間)を
// 取り除く。残したまま曲を繰り返すと、つなぎ目が空いて聞こえる。
func trimTrailingSilence(pcm []byte) []byte {
	end := len(pcm) - len(pcm)%pcmFrameBytes
	for end > 0 && binary.LittleEndian.Uint32(pcm[end-pcmFrameBytes:]) == 0 {
		end -= pcmFrameBytes
	}
	if end == 0 {
		return pcm
	}
	return pcm[:end]
}

func (n *nativeSound) get(path string) []byte {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.pcm[path]
}

func (n *nativeSound) forget(path string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.pcm, path)
}

func (n *nativeSound) playEffect(path string, times int) {
	// 鳴り終わったものを片づける。
	n.effects = slices.DeleteFunc(n.effects, func(p *audio.Player) bool {
		done := !p.IsPlaying()
		if done {
			p.Close()
		}
		return done
	})
	p, err := n.context.NewPlayer(repeatedPCMReader(n.get(path), times))
	if err != nil {
		return
	}
	p.SetVolume(n.effectVolume)
	p.Play()
	n.effects = append(n.effects, p)
}

func (n *nativeSound) setEffectVolume(volume float64) {
	n.effectVolume = volume
	for _, p := range n.effects {
		p.SetVolume(volume)
	}
}

func (n *nativeSound) startMusic(intro, path string, loop bool, volume float64) {
	n.stopMusic()
	first, main := n.get(intro), n.get(path)
	var r io.Reader = bytes.NewReader(main)
	if loop {
		r = audio.NewInfiniteLoop(bytes.NewReader(main), int64(len(main)))
	}
	p, err := n.context.NewPlayer(io.MultiReader(bytes.NewReader(first), r))
	if err != nil {
		return
	}
	p.SetBufferSize(musicBufferSize)
	p.SetVolume(volume)
	p.Play()
	n.music = p
	n.musicLength = time.Duration(len(first)+len(main)) * time.Second / (sampleRate * pcmFrameBytes)
}

func (n *nativeSound) stopMusic() {
	if n.music != nil {
		n.music.Close()
		n.music = nil
	}
}

func (n *nativeSound) pauseMusic() {
	if n.music != nil {
		n.music.Pause()
	}
}

func (n *nativeSound) resumeMusic() {
	if n.music != nil {
		n.music.Play()
	}
}

func (n *nativeSound) setMusicVolume(volume float64) {
	if n.music != nil {
		n.music.SetVolume(volume)
	}
}

func (n *nativeSound) musicPlaying() bool { return n.music != nil && n.music.IsPlaying() }

func (n *nativeSound) musicPosition() (position, length time.Duration) {
	if n.music == nil {
		return 0, 0
	}
	return n.music.Position(), n.musicLength
}

// repeatedPCMReader はpcmをtimes回続けて読む。
func repeatedPCMReader(pcm []byte, times int) io.Reader {
	readers := make([]io.Reader, times)
	for i := range readers {
		readers[i] = bytes.NewReader(pcm)
	}
	return io.MultiReader(readers...)
}
