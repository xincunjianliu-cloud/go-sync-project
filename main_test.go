//go:build !js

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain は、テストの間だけセーブデータと設定の置き場所を一時フォルダにする。
// テストは作業フォルダ(遊んだ記録のある所)で動くので、そのままだとオプションの
// テストなどが本物の settings.json を書きかえてしまう。
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "break-reflection-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	runtimeFileDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestRuntimeFilesStayOutOfWorkingDir(t *testing.T) {
	const name = "runtime_file_test.json"
	if err := writeRuntimeFile(name, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); err == nil {
		os.Remove(name)
		t.Fatalf("%s が作業フォルダに書かれた(本物のセーブデータや設定を書きかえてしまう)", name)
	}
	if _, err := os.Stat(filepath.Join(runtimeFileDir, name)); err != nil {
		t.Fatal(err)
	}
	if !runtimeFileExists(name) {
		t.Fatal("書いたファイルが見つからない")
	}
}
