//go:build !js

package main

import (
	"bytes"
	"io"
	"testing"
)

func TestRepeatedPCMReaderPlaysSoundThreeTimesInSequence(t *testing.T) {
	got, err := io.ReadAll(repeatedPCMReader([]byte{1, 2, 3, 4}, 3))
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte{1, 2, 3, 4, 1, 2, 3, 4, 1, 2, 3, 4}; !bytes.Equal(got, want) {
		t.Fatalf("repeated sound = %v, want %v", got, want)
	}
}

func TestTrimTrailingSilence(t *testing.T) {
	for _, tt := range []struct{ in, want []byte }{
		{[]byte{0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0}, []byte{0, 0, 0, 0, 1, 0, 0, 0}},
		{[]byte{0, 0, 0, 2}, []byte{0, 0, 0, 2}},
		{make([]byte, 8), make([]byte, 8)}, // 全部無音なら、そのまま
	} {
		if got := trimTrailingSilence(tt.in); !bytes.Equal(got, tt.want) {
			t.Errorf("trimTrailingSilence(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

// 効果音のファイルは全部そろっている。
func TestSoundEffectFilesExist(t *testing.T) {
	for key, path := range seByKey {
		if data, err := embeddedAssets.ReadFile(path); err != nil || len(data) == 0 {
			t.Errorf("効果音 %q のファイル %q が無いか空: %v", key, path, err)
		}
	}
}
