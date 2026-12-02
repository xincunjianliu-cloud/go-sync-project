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
