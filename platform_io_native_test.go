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
	if load.slotIndex != 0 || load.slotData[0] == nil {
		t.Errorf("ロード画面でオートセーブの枠が選ばれていない(slotIndex=%d)", load.slotIndex)
	}
}
