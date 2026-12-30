//go:build !js

package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

const startMapGoPath = "start_map_generated.go"

// 「ゲームの最初のマップ」にしたマップが start_map_generated.go と合っているかは、
// checkStartMap が見る。UPDATE_TILED_PROJECT=1 なら(go run ./tools/update)、合うように作り直す。
func TestStartMapUpToDate(t *testing.T) {
	c := newMapChecker()
	if starts := c.startMapCandidates(); os.Getenv("UPDATE_TILED_PROJECT") != "" && len(starts) == 1 {
		checkStartPoint(c, starts[0])
		data, err := os.ReadFile(startMapGoPath)
		if err != nil {
			t.Fatal(err)
		}
		old := fmt.Sprintf("const startMapPath = %q", startMapPath)
		updated := strings.Replace(string(data), old, fmt.Sprintf("const startMapPath = %q", starts[0]), 1)
		if err := os.WriteFile(startMapGoPath, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
		if starts[0] != startMapPath {
			t.Logf("ゲームの最初のマップを %s にしました", starts[0])
		}
	} else {
		checkStartMap(c)
	}
	for _, issue := range c.issues {
		t.Errorf("%s: %s", issue.Path, issue.Msg)
	}
}
