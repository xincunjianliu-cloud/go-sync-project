// Command release は投稿サイトに出すファイルをまとめて作る。作業フォルダ
// (go.mod のある場所)の「配信用ファイルを作る.bat」をダブルクリックするか、
//
//	go run ./tools/release
//
// 今の作業フォルダの中身(コミット前の変更も含む)から、distフォルダに次の2つを作る。
//
//   - BreakReflection_plicy.zip … PLiCy用(ブラウザ版)。公開用の加工は
//     .github/workflows/deploy-pages.yml と同じ
//   - BreakReflection_freem.zip … ふりーむ!用(Windows版のexeと説明書)
//
// どちらも -tags release でビルドするので、チートキーは使えない。
package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	distDir    = "dist"
	plicyZip   = "BreakReflection_plicy.zip"
	freemZip   = "BreakReflection_freem.zip"
	gameFolder = "BreakReflection" // ふりーむ!用zipの中のフォルダとexeの名前
	readmePath = "tools/release/readme.txt"
	fontDir    = "assets/fonts"
	gameFont   = "RocknRollOne-Regular.ttf"
	// blank は説明書のまだ書いていない所の印。
	blank = "○○"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "\n==== 作れませんでした ====")
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprintln(os.Stderr, "上に出ている理由を見て直し、もう一度実行してください。")
		os.Exit(1)
	}
}

func run() error {
	if _, err := os.Stat("go.mod"); err != nil {
		return errors.New("作業フォルダ(go.mod のある場所)で実行してください")
	}
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		return err
	}
	// 途中で失敗したときに、前の版を新しいものと間違えて出さないよう先に消す。
	for _, name := range []string{plicyZip, freemZip} {
		if err := os.Remove(filepath.Join(distDir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("前のzipを消せません(開いていたら閉じてください): %w", err)
		}
	}
	work, err := os.MkdirTemp("", "break-reflection-release")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	steps := []struct {
		label string
		do    func() error
	}{
		{"マップや素材のまちがいを調べる", func() error { return goCommand(nil, "test", "./...") }},
		{"PLiCy用のzipを作る", func() error { return buildPlicy(filepath.Join(work, "web")) }},
		{"ふりーむ!用のzipを作る", func() error { return buildFreem(filepath.Join(work, "freem")) }},
	}
	for i, s := range steps {
		fmt.Printf("\n[%d/%d] %s\n", i+1, len(steps), s.label)
		if err := s.do(); err != nil {
			return fmt.Errorf("%s: %w", s.label, err)
		}
	}

	readme, err := os.ReadFile(readmePath)
	if err != nil {
		return err
	}
	fmt.Println("\n==== できました ====")
	fmt.Printf("  PLiCy用    : %s\\%s\n", distDir, plicyZip)
	fmt.Printf("  ふりーむ!用: %s\\%s\n", distDir, freemZip)
	if bytes.Contains(readme, []byte(blank)) {
		fmt.Printf("\n【注意】説明書に、まだ書いていない所(%s)があります。\n", blank)
		fmt.Printf("ふりーむ!に出す前に %s を直して、もう一度実行してください。\n", filepath.FromSlash(readmePath))
	}
	return nil
}

// buildPlicy はブラウザ版をdirに組み立ててzipにする。
func buildPlicy(dir string) error {
	// web/の中のビルド結果(gitに入れていないもの)は古いことがあるので使わない。
	built := map[string]bool{"game.wasm": true, "wasm_exec.js": true, "assets": true}
	entries, err := os.ReadDir("web")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || built[e.Name()] {
			continue
		}
		if err := copyFile(filepath.Join("web", e.Name()), filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	if err := os.CopyFS(filepath.Join(dir, "assets"), os.DirFS("assets")); err != nil {
		return err
	}

	wasm := filepath.Join(dir, "game.wasm")
	if err := goCommand([]string{"GOOS=js", "GOARCH=wasm"}, "build", "-tags", "release", "-ldflags=-s -w", "-o", wasm, "."); err != nil {
		return err
	}
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	if err := copyFile(filepath.Join(strings.TrimSpace(string(goroot)), "lib", "wasm", "wasm_exec.js"), filepath.Join(dir, "wasm_exec.js")); err != nil {
		return err
	}
	if err := goCommand(nil, "run", "./tools/subsetfont", filepath.Join(dir, fontDir, gameFont)); err != nil {
		return err
	}
	if err := writeWasmSize(filepath.Join(dir, "index.html"), wasm); err != nil {
		return err
	}
	// ファイルの一覧は、ほかがすべてそろってから書き込む。
	if err := goCommand(nil, "run", "./tools/genswmanifest", dir); err != nil {
		return err
	}
	return zipDir(dir, filepath.Join(distDir, plicyZip))
}

func writeWasmSize(index, wasm string) error {
	info, err := os.Stat(wasm)
	if err != nil {
		return err
	}
	html, err := os.ReadFile(index)
	if err != nil {
		return err
	}
	const placeholder = "__WASM_SIZE__"
	if !bytes.Contains(html, []byte(placeholder)) {
		return fmt.Errorf("index.htmlに %s がありません", placeholder)
	}
	html = bytes.ReplaceAll(html, []byte(placeholder), []byte(strconv.FormatInt(info.Size(), 10)))
	return os.WriteFile(index, html, 0o644)
}

// buildFreem はWindows版と説明書をdirに組み立ててzipにする。
func buildFreem(dir string) error {
	game := filepath.Join(dir, gameFolder)
	if err := os.MkdirAll(game, 0o755); err != nil {
		return err
	}
	exe := filepath.Join(game, gameFolder+".exe")
	if err := goCommand([]string{"GOOS=windows", "GOARCH=amd64"}, "build", "-tags", "release", "-ldflags=-s -w -H windowsgui", "-o", exe, "."); err != nil {
		return err
	}
	if err := copyFile(readmePath, filepath.Join(game, "readme.txt")); err != nil {
		return err
	}
	// フォントはexeに入っているので、ライセンスの文章も一緒に配る。
	licenses, err := filepath.Glob(filepath.Join(fontDir, "*.txt"))
	if err != nil {
		return err
	}
	if len(licenses) == 0 {
		return fmt.Errorf("フォントのライセンス(%s のtxt)がありません", fontDir)
	}
	for _, l := range licenses {
		if err := copyFile(l, filepath.Join(game, filepath.Base(l))); err != nil {
			return err
		}
	}
	return zipDir(dir, filepath.Join(distDir, freemZip))
}

func goCommand(env []string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), env...)
	return cmd.Run()
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

// zipDir はdirの中身をzipにする。Goのzipは日本語のファイル名をUTF-8と印を
// 付けて書くので、投稿先で文字化けしにくい(エクスプローラーの圧縮は使わない)。
func zipDir(dir, out string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	err = errors.Join(w.AddFS(os.DirFS(dir)), w.Close(), f.Close())
	if err != nil {
		os.Remove(out)
	}
	return err
}
