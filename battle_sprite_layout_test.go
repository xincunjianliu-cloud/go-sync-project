//go:build !js

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"slices"
	"testing"
)

// sheetRowFrames は絵の中身から、各行のコマ数（何か描いてある一番右のマスまで）と、
// その途中にある何も描いていないマスの番号（1から）を数える。
func sheetRowFrames(img image.Image) (frames []int, gaps [][]int) {
	b := img.Bounds()
	cols, rows := b.Dx()/battleSpriteCellW, b.Dy()/battleSpriteCellH
	for r := range rows {
		filled := make([]bool, cols)
		last := -1
		for c := range cols {
		cell:
			for y := r * battleSpriteCellH; y < (r+1)*battleSpriteCellH; y++ {
				for x := c * battleSpriteCellW; x < (c+1)*battleSpriteCellW; x++ {
					if _, _, _, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA(); a > 0 {
						filled[c] = true
						last = c
						break cell
					}
				}
			}
		}
		var g []int
		for c := 0; c < last; c++ {
			if !filled[c] {
				g = append(g, c+1)
			}
		}
		frames = append(frames, last+1)
		gaps = append(gaps, g)
	}
	return frames, gaps
}

// player_attack_N.png と、battle_sprite_layout.go の行ごとのコマ数・
// スキルの行の表が食い違っていないことを確認する。
func TestPartySpriteSheetsMatchLayout(t *testing.T) {
	skillLists := [partySize][]SkillDef{Player1Skills, Player2Skills, Player3Skills, Player4Skills}
	for i := range partySize {
		path := fmt.Sprintf("assets/images/battle/players/player_attack_%d.png", i+1)
		raw, err := embeddedAssets.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		cfg := img.Bounds().Size()
		if cfg.X%battleSpriteCellW != 0 || cfg.Y%battleSpriteCellH != 0 {
			t.Errorf("%s: 大きさ%dx%dが1コマ%dx%dで割り切れません", path, cfg.X, cfg.Y, battleSpriteCellW, battleSpriteCellH)
		}
		rows := partySpriteRowFrames[i]
		// 表のコマ数が、絵に実際に描いてあるコマ数と同じこと。
		drawn, gaps := sheetRowFrames(img)
		if !slices.Equal(rows, drawn) {
			t.Errorf("%s: 表の行ごとのコマ数%v、絵に描いてあるのは%v", path, rows, drawn)
		}
		for r, g := range gaps {
			if len(g) > 0 {
				t.Errorf("%s: 行%dの途中に空のコマがあります（%v番目）", path, r, g)
			}
		}
		if len(rows) != spriteRowAttack+1+len(skillLists[i]) {
			t.Errorf("%s: 行数%dが共通アニメとスキル数%dに合いません", path, len(rows), len(skillLists[i]))
		}
		for r, n := range rows {
			if n <= 0 || (n-1)*battleSpriteCellW >= cfg.X {
				t.Errorf("%s: 行%dのコマ数%dが幅%dに収まりません", path, r, n, cfg.X)
			}
			if r*battleSpriteCellH >= cfg.Y {
				t.Errorf("%s: 行%dが高さ%dに収まりません", path, r, cfg.Y)
			}
		}
		if len(rows) <= spriteRowHealRecv {
			t.Errorf("%s: 共通アニメの行が足りません（%d行）", path, len(rows))
		}
		// アニメの表はスキル名で引くので、名前が技データと一致していること。
		names := map[string]bool{}
		for skillIdx, sk := range skillLists[i] {
			names[sk.Name] = true
			wantRow := spriteRowAttack + 1 + skillIdx
			if gotRow, ok := partySkillSpriteRow[i][sk.Name]; !ok {
				t.Errorf("player%d: スキル「%s」のアニメが battle_sprite_layout.go にありません", i+1, sk.Name)
			} else if gotRow != wantRow {
				t.Errorf("player%d: スキル「%s」の行%dは、習得順の行%dと異なります", i+1, sk.Name, gotRow, wantRow)
			}
		}
		for name, r := range partySkillSpriteRow[i] {
			if !names[name] {
				t.Errorf("player%d: battle_sprite_layout.go の「%s」はスキルにありません（名前の書き間違い？）", i+1, name)
			}
			if r < 0 || r >= len(rows) {
				t.Errorf("player%d: 「%s」の行%dがシートにありません", i+1, name, r)
				continue
			}
		}
	}
}
