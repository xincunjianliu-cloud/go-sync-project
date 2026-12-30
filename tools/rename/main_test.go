package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func readFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, p := range []string{gamePath, scriptPath, docPath} {
		data, err := os.ReadFile(filepath.Join("..", "..", p))
		if err != nil {
			t.Fatal(err)
		}
		files[p] = string(data)
	}
	return files
}

var scriptNames = regexp.MustCompile(`(?m)^const (PLAYERS|BOSSES) = \[(.*)\];$`)

// namesIn lists the names in game.go and in the script's PLAYERS/BOSSES, in order.
func namesIn(files map[string]string) (game, script string) {
	for _, b := range nameBlock.FindAllString(files[gamePath], -1) {
		for _, m := range quoted.FindAllStringSubmatch(b, -1) {
			game += m[1] + ","
		}
	}
	for _, m := range scriptNames.FindAllStringSubmatch(files[scriptPath], -1) {
		for _, q := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(m[2], -1) {
			script += q[1] + ","
		}
	}
	return game, script
}

func TestRenameKeepsGameAndScriptInStep(t *testing.T) {
	files := readFiles(t)
	game, script := namesIn(files)
	if game != script {
		t.Fatalf("game.go and the script already differ: %q vs %q", game, script)
	}
	first := strings.Split(game, ",")[0]  // 仲間1
	second := strings.Split(game, ",")[1] // 仲間2
	boss3 := strings.Split(game, ",")[6]

	out, err := rename(files, []string{first, "アキラ", boss3, "音楽室の幽霊"})
	if err != nil {
		t.Fatal(err)
	}
	game2, script2 := namesIn(out)
	if game2 != script2 {
		t.Fatalf("after rename game.go and the script differ: %q vs %q", game2, script2)
	}
	want := strings.NewReplacer(first+",", "アキラ,", boss3+",", "音楽室の幽霊,").Replace(game)
	if game2 != want {
		t.Fatalf("got %q, want %q", game2, want)
	}
	if strings.Contains(out[docPath], first) || !strings.Contains(out[docPath], "アキラ") {
		t.Error("the rules doc still has the old name")
	}
	// Only the name lists change in the code files.
	if strings.Count(out[gamePath], "\n") != strings.Count(files[gamePath], "\n") {
		t.Error("game.go changed shape")
	}

	// Swapping two names is fine.
	if out, err := rename(files, []string{first, second, second, first}); err != nil {
		t.Errorf("swap: %v", err)
	} else if g, _ := namesIn(out); !strings.HasPrefix(g, second+","+first+",") {
		t.Errorf("swap: got %q", g)
	}

	for _, bad := range [][]string{
		{"いない人", "x"},             // not a current name
		{first, second},           // clashes with someone else
		{first, "ナレーション"},         // the narration word
		{first, "a,b"},            // breaks the lists
		{first, "x", second, "x"}, // two people, one name
	} {
		if _, err := rename(files, bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestAskNamesAllEight(t *testing.T) {
	files := readFiles(t)
	names, party, err := currentNames(files[gamePath])
	if err != nil || len(names) != 8 || party != 4 {
		t.Fatalf("want 4 + 4 names, got %q (%d), %v", names, party, err)
	}
	var in strings.Builder
	var want []string
	for i, n := range names {
		to := fmt.Sprintf("新%d", i+1)
		in.WriteString(to + "\n")
		want = append(want, n, to)
	}
	in.WriteString("\n") // Enter = OK
	var out strings.Builder
	args, ok := askNames(names, party, strings.NewReader(in.String()), &out)
	if !ok || fmt.Sprint(args) != fmt.Sprint(want) {
		t.Fatalf("got %q ok=%v, want %q\n%s", args, ok, want, out.String())
	}
	if !strings.Contains(out.String(), "ボス4 「"+names[7]+"」") {
		t.Errorf("prompt should label the bosses:\n%s", out.String())
	}
	renamed, err := rename(files, args)
	if err != nil {
		t.Fatal(err)
	}
	if g, s := namesIn(renamed); g != "新1,新2,新3,新4,新5,新6,新7,新8," || g != s {
		t.Fatalf("game %q script %q", g, s)
	}

	// Blank lines keep a name; "n" at the end cancels.
	if args, ok := askNames(names, party, strings.NewReader("\n変更\n\n\n\n\n\n\n\n"), &out); !ok || fmt.Sprint(args) != fmt.Sprint([]string{names[1], "変更"}) {
		t.Errorf("keep others: got %q ok=%v", args, ok)
	}
	if _, ok := askNames(names, party, strings.NewReader("x\n\n\n\n\n\n\n\nn\n"), &out); ok {
		t.Error("n should cancel")
	}
	if _, ok := askNames(names, party, strings.NewReader(strings.Repeat("\n", 9)), &out); ok {
		t.Error("no changes should report nothing to do")
	}
}

func TestRenameOneCharNameLeavesOtherWordsAlone(t *testing.T) {
	files := readFiles(t)
	names, _, err := currentNames(files[gamePath])
	if err != nil {
		t.Fatal(err)
	}
	first := names[0]
	files[docPath] = "`" + first + "` の影響 | " + first + " | " + first + "が来た"
	out, err := rename(files, []string{first, "影"})
	if err != nil {
		t.Fatal(err)
	}
	files[gamePath], files[scriptPath], files[docPath] = out[gamePath], out[scriptPath], out[docPath]
	back, err := rename(files, []string{"影", "アキラ"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "`アキラ` の影響 | アキラ | 影が来た"; back[docPath] != want {
		t.Fatalf("got %q, want %q", back[docPath], want)
	}
}
