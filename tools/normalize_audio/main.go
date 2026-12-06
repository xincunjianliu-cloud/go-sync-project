// normalize_audio は assets/bgm と assets/se の音量を、levels.csv で決めた
// 目標ラウドネス(LUFS)に一括でそろえる。
//
// 使い方(ゲームのフォルダで):
//
//	go run ./tools/normalize_audio          … out_audio/ に書き出す(元ファイルはそのまま)
//	go run ./tools/normalize_audio -check   … 測るだけ(何も書き出さない)
//	go run ./tools/normalize_audio -apply   … assets/ を直接上書きする
//
// 仕組み: ffmpeg の ebur128 で今の音量を測り、「目標 − 今の音量」だけ
// volume で上げ下げし、alimiter で -1dB を超えないように抑える。
// リミッターで削られて届かなかった音は、削る量が maxLimitDB 以内で作り直す。
// 曲の形は変えず音量だけ動かすので、ループのつなぎ目も崩れない。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const (
	levelsFile = "tools/normalize_audio/levels.csv"
	outDir     = "out_audio"
	// 目標との差がこれ未満なら作り直さない(mp3の再エンコードで音質が落ちるのを避ける)。
	skipGainDB = 0.5
	// 合格とみなす目標とのずれ。
	toleranceDB = 1.0
	// ピークの上限(dB)。alimiterのlimitは倍率なので変換して渡す。
	peakLimitDB = -1.0
	// リミッターで削ってよい最大量(dB)。これ以上削ると音が潰れて聴こえる。
	maxLimitDB = 6.0
)

var (
	reI    = regexp.MustCompile(`I:\s+(-?[\d.]+) LUFS`)
	rePeak = regexp.MustCompile(`Peak:\s+(-?[\d.]+|-inf) dBFS`)
)

type item struct {
	rel      string // 例: bgm/title.mp3
	category string
	target   float64
	before   float64
	peak     float64
	gain     float64
	after    float64
	afterPk  float64
	status   string
	err      error
}

func main() {
	check := flag.Bool("check", false, "測るだけで書き出さない")
	apply := flag.Bool("apply", false, "assets/ を直接上書きする")
	flag.Parse()

	ff, err := findFFmpeg()
	if err != nil {
		fail(err.Error())
	}
	targets, cats, err := readLevels(levelsFile)
	if err != nil {
		fail(err.Error())
	}

	var items []*item
	var unlisted []string
	for _, dir := range []string{"bgm", "se"} {
		files, _ := filepath.Glob(filepath.Join("assets", dir, "*.mp3"))
		for _, f := range files {
			rel := dir + "/" + filepath.Base(f)
			cat, ok := cats[rel]
			if !ok {
				cat = dir // 書いていないものは bgm / se(ふつう) 扱い
				unlisted = append(unlisted, rel)
			}
			t, ok := targets[cat]
			if !ok {
				fail(fmt.Sprintf("%s の種類 %q の目標が levels.csv にありません", rel, cat))
			}
			items = append(items, &item{rel: rel, category: cat, target: t})
		}
	}

	limit := math.Pow(10, peakLimitDB/20)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, it := range items {
		wg.Add(1)
		go func(it *item) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			src := filepath.Join("assets", filepath.FromSlash(it.rel))
			it.before, it.peak, it.err = measure(ff, src)
			if it.err != nil {
				return
			}
			it.gain = it.target - it.before
			if *check {
				return
			}
			if math.Abs(it.gain) < skipGainDB && it.peak <= peakLimitDB {
				it.status = "そのまま"
				it.after, it.afterPk = it.before, it.peak
				if !*apply {
					it.err = copyFile(src, filepath.Join(outDir, filepath.FromSlash(it.rel)))
				}
				return
			}
			dst := filepath.Join(outDir, filepath.FromSlash(it.rel))
			if *apply {
				dst = src + ".tmp.mp3"
			}
			os.MkdirAll(filepath.Dir(dst), 0o755)
			it.status = "調整"
			// 頭だけ鋭い音は上げるとリミッターで削られて目標に届かないので、
			// 足りない分を足して作り直す。ただし削る量が maxLimitDB を超えると
			// 音が潰れるので、そこで止める。
			maxGain := peakLimitDB - it.peak + maxLimitDB
			it.gain = math.Min(it.gain, maxGain)
			for try := 0; ; try++ {
				af := fmt.Sprintf("volume=%.2fdB,alimiter=limit=%.4f:level=0:latency=1", it.gain, limit)
				out, err := exec.Command(ff, "-hide_banner", "-y", "-i", src, "-af", af,
					"-c:a", "libmp3lame", "-b:a", "192k", dst).CombinedOutput()
				if err != nil {
					it.err = fmt.Errorf("ffmpeg失敗: %v\n%s", err, lastLines(string(out), 5))
					return
				}
				it.after, it.afterPk, it.err = measure(ff, dst)
				if it.err != nil {
					return
				}
				short := it.target - it.after
				if math.Abs(short) <= toleranceDB/2 || try >= 4 {
					break
				}
				next := math.Min(it.gain+short, maxGain)
				if next <= it.gain+0.1 {
					it.status = "限界"
					break
				}
				it.gain = next
			}
			if *apply {
				if it.err = os.Rename(dst, src); it.err != nil {
					return
				}
			}
		}(it)
	}
	wg.Wait()

	sort.Slice(items, func(a, b int) bool { return items[a].rel < items[b].rel })
	fmt.Println()
	if *check {
		fmt.Printf("%-34s %-10s %6s %7s %7s %7s\n", "ファイル", "種類", "目標", "今", "ピーク", "差")
	} else {
		fmt.Printf("%-34s %-10s %6s %7s %7s %7s %7s  %s\n", "ファイル", "種類", "目標", "前", "上下", "後", "ピーク", "判定")
	}
	ng := 0 // 失敗・目標からずれたもの(「限界」は数えない)
	for _, it := range items {
		if it.err != nil {
			ng++
			fmt.Printf("%-34s エラー: %v\n", it.rel, it.err)
			continue
		}
		if *check {
			mark := ""
			if math.Abs(it.gain) > toleranceDB || it.peak > peakLimitDB {
				mark = "  ← 要調整"
				ng++
			}
			fmt.Printf("%-34s %-10s %6.1f %7.1f %7.1f %+7.1f%s\n", it.rel, it.category, it.target, it.before, it.peak, it.gain, mark)
			continue
		}
		verdict := "OK"
		if math.Abs(it.after-it.target) > toleranceDB {
			if it.status == "限界" {
				// とても短い音は数値が低く出る。ピークは上限まで上げてあるので耳で判断。
				verdict = "数値は届かず(短い音。最大まで上げ済み→耳で確認)"
			} else {
				verdict = "目標からずれ"
				ng++
			}
		} else if it.afterPk > peakLimitDB+0.5 {
			verdict = "ピーク少し高め"
		}
		fmt.Printf("%-34s %-10s %6.1f %7.1f %+7.1f %7.1f %7.1f  %s(%s)\n", it.rel, it.category, it.target, it.before, it.gain, it.after, it.afterPk, verdict, it.status)
	}

	fmt.Println()
	if len(unlisted) > 0 {
		fmt.Printf("levels.csv に書いていないファイル(%d個、bgm / se 扱いにしました):\n", len(unlisted))
		for _, u := range unlisted {
			fmt.Println("  " + u)
		}
		fmt.Println()
	}
	switch {
	case *check:
		fmt.Printf("測定のみ。要調整: %d個\n", ng)
	case *apply:
		fmt.Printf("assets/ を上書きしました。問題: %d個(元に戻すなら git で戻せます)\n", ng)
	default:
		fmt.Printf("%s/ に書き出しました。問題: %d個。ゲームで聴いて良ければ assets/ にコピーしてください\n", outDir, ng)
	}
}

// measure は統合ラウドネス(LUFS)とトゥルーピーク(dBFS)を返す。
func measure(ff, path string) (float64, float64, error) {
	out, err := exec.Command(ff, "-hide_banner", "-nostats", "-i", path,
		"-af", "ebur128=peak=true", "-f", "null", "-").CombinedOutput()
	s := string(out)
	if err != nil {
		return 0, 0, fmt.Errorf("測定失敗: %v\n%s", err, lastLines(s, 5))
	}
	mi := reI.FindAllStringSubmatch(s, -1)
	mp := rePeak.FindAllStringSubmatch(s, -1)
	if len(mi) == 0 || len(mp) == 0 {
		return 0, 0, fmt.Errorf("測定結果が読めませんでした")
	}
	i, _ := strconv.ParseFloat(mi[len(mi)-1][1], 64)
	p := -120.0
	if v := mp[len(mp)-1][1]; v != "-inf" {
		p, _ = strconv.ParseFloat(v, 64)
	}
	if i <= -69 {
		return 0, 0, fmt.Errorf("ほぼ無音か短すぎて測れません")
	}
	return i, p, nil
}

// readLevels は levels.csv を読む。
//
//	target,種類,目標LUFS   … 種類ごとの目標
//	bgm/xxx.mp3,種類       … ファイルごとの種類
func readLevels(path string) (map[string]float64, map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%s が開けません(ゲームのフォルダで実行していますか?): %v", path, err)
	}
	defer f.Close()
	targets := map[string]float64{}
	cats := map[string]string{}
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, ",")
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		if cols[0] == "target" {
			if len(cols) < 3 {
				return nil, nil, fmt.Errorf("%s %d行目: target,種類,数値 の形にしてください", path, n)
			}
			v, err := strconv.ParseFloat(cols[2], 64)
			if err != nil {
				return nil, nil, fmt.Errorf("%s %d行目: 数値が読めません: %s", path, n, cols[2])
			}
			targets[cols[1]] = v
			continue
		}
		if len(cols) < 2 || cols[1] == "" {
			return nil, nil, fmt.Errorf("%s %d行目: ファイル名,種類 の形にしてください", path, n)
		}
		cats[cols[0]] = cols[1]
	}
	return targets, cats, sc.Err()
}

func findFFmpeg() (string, error) {
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p, nil
	}
	// winget で入れた直後は PATH が反映されていないことがあるので直接探す。
	m, _ := filepath.Glob(filepath.Join(os.Getenv("LOCALAPPDATA"),
		"Microsoft", "WinGet", "Packages", "Gyan.FFmpeg*", "*", "bin", "ffmpeg.exe"))
	if len(m) > 0 {
		return m[0], nil
	}
	return "", fmt.Errorf("ffmpeg が見つかりません(winget install Gyan.FFmpeg で入れてください)")
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(dst), 0o755)
	return os.WriteFile(dst, b, 0o644)
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "エラー: "+msg)
	os.Exit(1)
}
