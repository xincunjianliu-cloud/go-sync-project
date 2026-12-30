// Command update はスプレッドシートの取り込みとTiledの一覧の作り直しを
// まとめて行う。作業フォルダ(go.mod のある場所)で:
//
//	go run ./tools/update            シナリオ以外
//	go run ./tools/update scenario   シナリオ
//
// 書きかけのシナリオが、数値を直しただけのときに本番へ入らないように分けてある。
// どちらも次の順に行う:
//
//  1. シートを取り込む。シナリオ以外なら強さ(tools/genstats)、シナリオなら会話
//     (tools/dialoguegen)
//  2. rpg.tiled-project の一覧(会話・敵・戦闘背景など)と、ゲームの最初のマップ
//     (start_map_generated.go)を作り直す
//
// 1が失敗しても残りは進め、最後に失敗したものをまとめて表示する。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type step struct {
	label string
	args  []string
	env   []string
}

const (
	command     = "go run ./tools/update"
	scenarioArg = "scenario"
)

// stepsFor は、付けた言葉(無ければ空)でやること。知らない言葉ならfalse。
func stepsFor(args []string) ([]step, bool) {
	var sheet step
	switch {
	case len(args) == 0:
		sheet = step{label: "強さの取り込み", args: []string{"run", "./tools/genstats"}}
	case slices.Equal(args, []string{scenarioArg}):
		sheet = step{label: "シナリオの取り込み", args: []string{"run", "./tools/dialoguegen"}}
	default:
		return nil, false
	}
	// 会話に出てくる敵がいなくなっていないかも、ここで確かめる。
	const tests = "^(TestTiledProjectUpToDate|TestStartMapUpToDate|TestDialogueBattleEnemiesExist)$"
	return []step{sheet, {
		label: "Tiledの一覧と最初のマップの作り直し",
		args:  []string{"test", "-count=1", "-run", tests, "."},
		env:   []string{"UPDATE_TILED_PROJECT=1"},
	}}, true
}

func main() {
	if _, err := os.Stat("go.mod"); err != nil {
		fmt.Fprintln(os.Stderr, "作業フォルダ(go.mod のある場所)で実行してください")
		os.Exit(1)
	}
	args := os.Args[1:]
	steps, ok := stepsFor(args)
	if !ok {
		fmt.Fprintf(os.Stderr, "使い方:\n  %s            シナリオ以外\n  %s %s   シナリオ\n", command, command, scenarioArg)
		os.Exit(1)
	}
	var failed []string
	for i, s := range steps {
		fmt.Printf("\n[%d/%d] %s\n", i+1, len(steps), s.label)
		cmd := exec.Command("go", s.args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		cmd.Env = append(os.Environ(), s.env...)
		if err := cmd.Run(); err != nil {
			failed = append(failed, s.label)
		}
	}
	fmt.Println()
	if len(failed) > 0 {
		fmt.Println("==== 失敗したもの ====")
		for _, f := range failed {
			fmt.Println("  ×", f)
		}
		fmt.Printf("上に出ている理由を見て直し、もう一度 %s を打ってください。\n", strings.Join(append([]string{command}, args...), " "))
		fmt.Println("(成功したものはそのまま反映されています)")
		os.Exit(1)
	}
	fmt.Println("==== 全部できました ====")
	if len(args) == 0 {
		fmt.Printf("シナリオは入れていません(入れるときは %s %s)。\n", command, scenarioArg)
	}
	fmt.Println("GitHub Desktop で Commit → Push してください。")
}
