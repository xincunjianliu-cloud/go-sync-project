package main

import (
	"fmt"
	"strconv"
	"strings"
)

// イベントの「歩く道順」(route)の読み方。向き(下・左・右・上)+ マス数を並べる。
//
//	上4,右2.5 … 上に4マス、右に2マス半
//
// 区切りは半角の「,」でも全角の「、」「，」でもよい。数字は全角でもよい。
var routeDirs = []struct {
	prefix string
	dir    int
}{
	{"下", 0}, {"左", 1}, {"右", 2}, {"上", 3},
}

// parseRoute は道順を歩く手順(距離は画面の大きさ)にする。書き方が違えば、その理由を返す。
func parseRoute(route string) ([]MoveStep, string) {
	route = strings.NewReplacer("、", ",", "，", ",").Replace(route)
	if strings.TrimSpace(route) == "" {
		return nil, ""
	}
	var steps []MoveStep
	for step := range strings.SplitSeq(route, ",") {
		step = strings.TrimSpace(step)
		ok := false
		for _, d := range routeDirs {
			rest, found := strings.CutPrefix(step, d.prefix)
			if !found {
				continue
			}
			rest = strings.TrimSuffix(strings.TrimSpace(halfWidthDigits(rest)), "マス")
			tiles, err := strconv.ParseFloat(rest, 64)
			if err != nil || tiles < 0 {
				break
			}
			steps = append(steps, MoveStep{Dir: d.dir, Dist: tiles * screenTileSize})
			ok = true
			break
		}
		if !ok {
			return nil, fmt.Sprintf("%q は書き方が違います。向き(下・左・右・上)とマス数をカンマでつないでください(例: 上4,右2)", step)
		}
	}
	return steps, ""
}

// halfWidthDigits は全角の数字を半角にする。
func halfWidthDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return r - '０' + '0'
		}
		if r == '．' {
			return '.'
		}
		return r
	}, s)
}
