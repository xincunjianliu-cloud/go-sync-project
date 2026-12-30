package main

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// mapCheckScene は Tiled の F5(試し遊び)で、始める前にマップのまちがいを
// 一覧で見せる画面。決定キーかクリックで、そのまま遊び始める(作りかけでも
// 遊べるように止めはしない。Push すると GitHub のチェックで止まる)。
type mapCheckScene struct {
	game   *Game
	issues int
	lines  []mapCheckLine
	scroll int
	start  func()
	done   bool
}

type mapCheckLine struct {
	text   string
	header bool
}

const (
	mapCheckFontSize = 16.0
	mapCheckLineH    = 22.0
	mapCheckMarginX  = 32.0
	mapCheckTop      = 84.0
	mapCheckBottom   = 56.0
)

// newMapCheckScene は、開いているマップ(openMap)のまちがいを先に、
// ほかのマップのまちがいを後に並べる。
func newMapCheckScene(g *Game, openMap string, issues []mapIssue, start func()) *mapCheckScene {
	s := &mapCheckScene{game: g, issues: len(issues), start: start}
	face := g.FontFace(mapCheckFontSize)
	maxW := gameWidth - mapCheckMarginX*2 - 16
	addGroup := func(title string, own bool) {
		first := true
		for _, is := range issues {
			if (is.Path == openMap) != own {
				continue
			}
			if first {
				s.lines = append(s.lines, mapCheckLine{text: title, header: true})
				first = false
			}
			msg := is.Msg
			if !own {
				msg = is.Path + ": " + msg
			}
			prefix := "・"
			for _, l := range wrapByWidth(shortMapPaths(msg), face, maxW) {
				s.lines = append(s.lines, mapCheckLine{text: prefix + l})
				prefix = "　"
			}
		}
	}
	addGroup("このマップ("+shortMapPaths(openMap)+")", true)
	addGroup("ほかのマップ・タイルセット", false)
	return s
}

// wrapByWidth は文を、表示の幅に収まるように折り返す。句読点と閉じかっこは行の頭に
// 来ないよう、1文字だけなら幅をこえても前の行に残す。
func wrapByWidth(s string, face text.Face, maxW float64) []string {
	var out []string
	line := ""
	for _, r := range s {
		next := line + string(r)
		hang := strings.ContainsRune("、。」』", r) && text.Advance(line, face) <= maxW
		if line != "" && !hang && text.Advance(next, face) > maxW {
			out = append(out, line)
			next = string(r)
		}
		line = next
	}
	return append(out, line)
}

func (s *mapCheckScene) visibleLines() int {
	h := gameHeight - mapCheckTop - mapCheckBottom
	return int(h / mapCheckLineH)
}

func (s *mapCheckScene) Update(dt float64) Scene {
	if s.done {
		return s
	}
	maxScroll := max(len(s.lines)-s.visibleLines(), 0)
	step := menuStepY() * 3
	if inpututil.IsKeyJustPressed(ebiten.KeyPageDown) {
		step = s.visibleLines()
	} else if inpututil.IsKeyJustPressed(ebiten.KeyPageUp) {
		step = -s.visibleLines()
	}
	if _, wy := ebiten.Wheel(); wy < 0 {
		step += 2
	} else if wy > 0 {
		step -= 2
	}
	s.scroll = max(0, min(s.scroll+step, maxScroll))
	if isConfirmKeyPressed() || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		s.done = true
		s.start()
	}
	return s
}

func (s *mapCheckScene) Draw(screen *ebiten.Image) {
	screen.Fill(uiColorBackdrop)
	drawText(screen, fmt.Sprintf("マップのまちがい %d件", s.issues), s.game.FontFace(24), mapCheckMarginX, 24, uiColorDanger)

	drawText(screen, "このままでは GitHub のチェックで止まります。Tiled で直してから送ってください", s.game.FontFace(14), mapCheckMarginX, 56, uiColorText)

	face := s.game.FontFace(mapCheckFontSize)
	end := min(s.scroll+s.visibleLines(), len(s.lines))
	for i, l := range s.lines[s.scroll:end] {
		x, clr := mapCheckMarginX+16, color.Color(uiColorText)
		if l.header {
			x, clr = mapCheckMarginX, uiColorSelect
		}
		drawText(screen, l.text, face, x, mapCheckTop+float64(i)*mapCheckLineH, clr)
	}

	hint := "決定キー(Enter)・クリック: このまま遊ぶ"
	if len(s.lines) > s.visibleLines() {
		hint += "  ▲▼キー・ホイール: 続きを見る"
	}
	drawText(screen, hint, s.game.FontFace(14), mapCheckMarginX, gameHeight-36, uiColorText)
}

// shortMapPaths は画面に出すときに、マップのパスをファイル名だけにする。
func shortMapPaths(s string) string {
	return strings.ReplaceAll(s, "assets/maps/", "")
}
