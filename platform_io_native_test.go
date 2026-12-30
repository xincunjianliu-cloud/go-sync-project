//go:build !js

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteRuntimeFileAtomicReplacesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "save.json")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeRuntimeFileAtomic(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("file contents = %q, want %q", got, "new")
	}
}

// タイトルの「つづきから」は、手動セーブが無くてもオートセーブがあれば選べる。
// 壊れていて読めないオートセーブだけのときは選べない。
func TestContinueAvailableWithOnlyAutoSave(t *testing.T) {
	old := runtimeFileDir
	runtimeFileDir = t.TempDir()
	defer func() { runtimeFileDir = old }()

	if NewTitleScene(&Game{}).hasSaveFile {
		t.Fatal("セーブが無いのに「つづきから」が選べる")
	}

	file, err := marshalAutoSaveData(SaveData{CurrentMap: startMapPath, AutoSaveGeneration: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeRuntimeFile(autoSaveBackupPath(1), file[:len(file)/2]); err != nil {
		t.Fatal(err)
	}
	if NewTitleScene(&Game{}).hasSaveFile {
		t.Error("読めないオートセーブだけなのに「つづきから」が選べる")
	}

	if err := writeRuntimeFile(autoSaveBackupPath(1), file); err != nil {
		t.Fatal(err)
	}
	title := NewTitleScene(&Game{})
	if !title.hasSaveFile || title.menuIndex != 1 {
		t.Errorf("オートセーブだけだと「つづきから」が選べない(menuIndex=%d)", title.menuIndex)
	}
	load := NewLoadSlotScene(&Game{}, title)
	if load.slots.index != 0 || load.slots.data[0] == nil {
		t.Errorf("ロード画面でオートセーブの枠が選ばれていない(index=%d)", load.slots.index)
	}
}

// 選べない項目は、メニューで灰色になり、決めても進まない。
func TestTitleMenuCanChoose(t *testing.T) {
	for _, tt := range []struct {
		name string
		save bool
		err  error
		want [4]bool
	}{
		{"セーブあり", true, nil, [4]bool{true, true, true, true}},
		{"セーブなし", false, nil, [4]bool{true, false, true, true}},
		{"読み込み失敗", true, os.ErrNotExist, [4]bool{false, false, true, true}},
	} {
		s := &TitleScene{game: &Game{heavyAssetsErr: tt.err}, hasSaveFile: tt.save}
		for i, want := range tt.want {
			if got := s.canChoose(i); got != want {
				t.Errorf("%s: %d番目 = %v, want %v", tt.name, i, got, want)
			}
		}
	}
}
