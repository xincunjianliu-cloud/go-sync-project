// Command rename は仲間・ボスの名前を変える。作業フォルダ(go.mod のある場所)で:
//
//	go run ./tools/rename
//
// と打つと、仲間1〜4・ボス1〜4の新しい名前を1人ずつ聞いてくる(変えない人は
// そのままEnter)。名前を直接並べてもよい(「古い名前 新しい名前」を続ける):
//
//	go run ./tools/rename 史郎 アキラ ボス3 音楽室の幽霊
//
// 変わるのはゲーム本体(game.go)・シート用スクリプト(sheet_setup.gs)・
// シナリオのルール(docs/シナリオ記述ルール.md)。スプレッドシートに書いた
// 名前は自分で置き換える(最後に手順を表示する)。
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"
)

const (
	gamePath   = "game.go"
	scriptPath = "tools/dialoguegen/sheet_setup.gs"
	docPath    = "docs/シナリオ記述ルール.md"
	// narrationWord はシートでナレーションを表す言葉(tools/dialoguegen と同じ)。
	narrationWord = "ナレーション"
)

func main() {
	if _, err := os.Stat("go.mod"); err != nil {
		fail("作業フォルダ(go.mod のある場所)で実行してください")
	}
	files := map[string]string{}
	for _, p := range []string{gamePath, scriptPath, docPath} {
		data, err := os.ReadFile(p)
		if err != nil {
			fail(err.Error())
		}
		files[p] = string(data)
	}
	args := os.Args[1:]
	if len(args) == 0 {
		var ok bool
		if args, ok = askNames(orderedNames(files[gamePath]), os.Stdin, os.Stdout); !ok {
			fmt.Println("何も変えずに終わりました")
			return
		}
	}
	if len(args)%2 != 0 {
		fail("使い方: go run ./tools/rename 古い名前 新しい名前 [古い名前 新しい名前 ...]\n(何も付けずに打つと、1人ずつ聞いてくる)")
	}
	out, err := rename(files, args)
	if err != nil {
		fail(err.Error())
	}
	for p, text := range out {
		if text == files[p] {
			continue
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			fail(err.Error())
		}
		fmt.Println("書き換えた:", p)
	}

	fmt.Println()
	fmt.Println("==== あとは次の3つをやってください ====")
	fmt.Println("1. スプレッドシートで Ctrl+H(検索と置換)を開き、「すべてのシート」を選んで")
	for i := 0; i < len(args); i += 2 {
		fmt.Printf("     「%s」→「%s」\n", args[i], args[i+1])
	}
	fmt.Println("   をそれぞれ「すべて置換」する")
	if copyToClipboard(scriptPath) {
		fmt.Println("2. 「拡張機能」→「Apps Script」で中身を全部消し、Ctrl+V で貼り付けて保存して実行する")
		fmt.Println("   (新しいスクリプトはクリップボードにコピー済み)")
	} else {
		fmt.Println("2. " + scriptPath + " の中身を全部コピーし、「拡張機能」→「Apps Script」に貼り替えて保存して実行する")
	}
	fmt.Println("3. go run ./tools/update を打ってゲームに取り込む")
	fmt.Println("   (「仲間・ボス以外の名前」に古い名前が出たら、シートに置き換え忘れがある)")
}

// rename は3つのファイルの中身を受け取り、名前を変えた中身を返す。
func rename(files map[string]string, args []string) (map[string]string, error) {
	game := files[gamePath]
	names, err := currentNames(game)
	if err != nil {
		return nil, err
	}
	pairs := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		pairs[strings.TrimSpace(args[i])] = strings.TrimSpace(args[i+1])
	}
	after := map[string]bool{} // 変えた後の名前(かぶり確認用)
	for n := range names {
		if _, renamed := pairs[n]; !renamed {
			after[n] = true
		}
	}
	for from, to := range pairs {
		switch {
		case !names[from]:
			return nil, fmt.Errorf("「%s」は今の仲間・ボスの名前にありません(今の名前: %s)", from, joinNames(game))
		case to == "" || strings.ContainsAny(to, "\"'\\,\n"):
			return nil, fmt.Errorf("新しい名前「%s」には \" ' \\ , は使えません", to)
		case after[to] || to == narrationWord:
			return nil, fmt.Errorf("「%s」はほかの人の名前とかぶります", to)
		}
		after[to] = true
	}

	out := map[string]string{}
	out[gamePath] = nameBlock.ReplaceAllStringFunc(game, func(block string) string {
		return replaceQuoted(block, pairs, `"`)
	})
	out[scriptPath] = scriptLists.ReplaceAllStringFunc(files[scriptPath], func(line string) string {
		return replaceQuoted(line, pairs, `'`)
	})
	// ルールの文書は例文の中の名前も置き換える。ただし1文字の名前(「影」など)は
	// ほかの言葉(「影響」)を壊さないよう、`影` や表の「| 影 |」だけにする。
	olds := make([]string, 0, len(pairs)*2)
	for from, to := range pairs {
		if utf8.RuneCountInString(from) >= 2 {
			olds = append(olds, from, to)
		} else {
			olds = append(olds, "`"+from+"`", "`"+to+"`", "| "+from+" |", "| "+to+" |")
		}
	}
	out[docPath] = strings.NewReplacer(olds...).Replace(files[docPath])
	return out, nil
}

var (
	nameBlock   = regexp.MustCompile(`var (?:PlayerNames|BossNames) = \[[^\]]*\]string\{[^}]*\}`)
	scriptLists = regexp.MustCompile(`(?m)^const (?:PLAYERS|BOSSES) = \[.*\];$`)
	quoted      = regexp.MustCompile(`"([^"]*)"`)
)

func currentNames(game string) (map[string]bool, error) {
	blocks := nameBlock.FindAllString(game, -1)
	if len(blocks) != 2 {
		return nil, fmt.Errorf("%s に PlayerNames と BossNames が見つかりません", gamePath)
	}
	names := map[string]bool{}
	for _, b := range blocks {
		for _, m := range quoted.FindAllStringSubmatch(b, -1) {
			names[m[1]] = true
		}
	}
	return names, nil
}

// orderedNames は仲間1〜4、ボス1〜4の順に今の名前を返す。
func orderedNames(game string) []string {
	var list []string
	for _, b := range nameBlock.FindAllString(game, -1) {
		for _, m := range quoted.FindAllStringSubmatch(b, -1) {
			list = append(list, m[1])
		}
	}
	return list
}

func joinNames(game string) string {
	return strings.Join(orderedNames(game), ", ")
}

// askNames は1人ずつ新しい名前を聞き、「古い名前 新しい名前」の並びを返す。
// 何も打たずにEnterならその人はそのまま。最後に確認して、やめたら ok=false。
func askNames(names []string, in io.Reader, out io.Writer) (args []string, ok bool) {
	r := bufio.NewScanner(in)
	read := func() string {
		if !r.Scan() {
			return ""
		}
		// 先頭に入りがちなBOM(U+FEFF)は名前に含めない
		return strings.TrimSpace(strings.TrimPrefix(r.Text(), string(rune(0xFEFF))))
	}
	fmt.Fprintln(out, "新しい名前を1人ずつ打って Enter。変えない人は何も打たずに Enter。")
	for i, name := range names {
		label := fmt.Sprintf("仲間%d", i+1)
		if i >= 4 {
			label = fmt.Sprintf("ボス%d", i-3)
		}
		fmt.Fprintf(out, "%s 「%s」→ ", label, name)
		if to := read(); to != "" && to != name {
			args = append(args, name, to)
		}
	}
	if len(args) == 0 {
		return nil, false
	}
	fmt.Fprintln(out, "\nこう変えます:")
	for i := 0; i < len(args); i += 2 {
		fmt.Fprintf(out, "  「%s」→「%s」\n", args[i], args[i+1])
	}
	fmt.Fprint(out, "よければ Enter、やめるなら n を打って Enter: ")
	if a := strings.ToLower(read()); a == "n" || a == "ｎ" || a == "no" || a == "いいえ" {
		return nil, false
	}
	return args, true
}

// replaceQuoted は q で囲まれた名前だけを置き換える(同時に入れ替えても混ざらない)。
func replaceQuoted(s string, pairs map[string]string, q string) string {
	re := regexp.MustCompile(q + `([^` + q + `]*)` + q)
	return re.ReplaceAllStringFunc(s, func(m string) string {
		if to, ok := pairs[m[1:len(m)-1]]; ok {
			return q + to + q
		}
		return m
	})
}

// copyToClipboard はファイルの中身をクリップボードに入れる(Windowsのみ)。
// 標準入力経由だと日本語が文字化けするので、ファイルをUTF-8として読ませる。
func copyToClipboard(path string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	return exec.Command("powershell", "-NoProfile", "-Command",
		"Get-Content -Raw -Encoding UTF8 -LiteralPath '"+path+"' | Set-Clipboard").Run() == nil
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
