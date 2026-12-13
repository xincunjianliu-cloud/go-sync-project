package main

import (
	"strconv"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func rectInside(in, out tapRect) bool {
	return in.x >= out.x && in.y >= out.y && in.x+in.w <= out.x+out.w && in.y+in.h <= out.y+out.h
}

func keyRectsOverlap(a, b tapRect) bool {
	return a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h
}

// 1文字のキーは正方形、長い名前のキーは横に長くなり、文字は左右に余白を残して入る。
func TestKeyCapShape(t *testing.T) {
	g := gameWithFont(t)
	for _, label := range []string{"M", "H", "A", "L", "1", "6", "→"} {
		if w, h := keyCapSize(g, label, ctrlLabelFontSize); w != h {
			t.Errorf("「%s」のキーが正方形でない: %vx%v", label, w, h)
		}
	}
	for _, label := range []string{"Esc", "Ctrl"} {
		w, h := keyCapSize(g, label, ctrlLabelFontSize)
		if adv := text.Advance(label, g.FontFace(ctrlLabelFontSize)); w <= h || w-adv < 8 {
			t.Errorf("「%s」のキー%vx%vに文字(幅%.1f)が余白を残して入らない", label, w, h, adv)
		}
	}
}

// どの画面のキーの表示も、画面や決まった場所からはみ出さず、ほかの物に重ならない。
func TestKeyCapsStayInPlace(t *testing.T) {
	g := gameWithFont(t)
	dst := ebiten.NewImage(gameWidth, gameHeight)
	screen := tapRect{w: gameWidth, h: gameHeight}

	// 会話のオート・ログ・スキップ(A・L・Ctrl): 押せる範囲の中で、互いに重ならない。
	px, py, pw, ph := msgControlPanelRect()
	panel := tapRect{x: px, y: py, w: pw, h: ph}
	y := ctrlRowY()
	var caps []tapRect
	for i, c := range []struct{ label, key string }{{"オート", "A"}, {"ログ", "L"}, {"スキップ", "Ctrl"}} {
		r := drawKeyHintPC(dst, g, ctrlIconXAt(i), y, c.label, c.key)
		if !rectInside(r, panel) || !rectInside(r, screen) {
			t.Errorf("会話の「%s」のキー%vが押せる範囲%vか画面から出る", c.key, r, panel)
		}
		for _, o := range caps {
			if keyRectsOverlap(r, o) {
				t.Errorf("会話の「%s」のキー%vがほかのキー%vに重なる", c.key, r, o)
			}
		}
		caps = append(caps, r)
	}

	// 戻るボタンの上のEsc: 画面の中で、ボタンに重ならない。
	cx, cy := backBtnCenter()
	esc := drawKeyCap(dst, g, "Esc", ctrlLabelFontSize, cx, cy-backBtnR-backBtnKeyGapY, uiColorText, text.AlignCenter, text.AlignEnd)
	bx, by, bw, bh := backBtnRect()
	if !rectInside(esc, screen) || keyRectsOverlap(esc, tapRect{x: bx, y: by, w: bw, h: bh}) {
		t.Errorf("Escのキー%vが画面から出るか、戻るボタンに重なる", esc)
	}

	// フィールドのメニューボタンの下のM: 画面の中で、ボタンに重ならない。
	m := drawKeyCap(dst, g, "M", ctrlLabelFontSize, touchMenuCenterX, touchMenuCenterY+touchMenuSize/2+touchMenuKeyGapY, uiColorText, text.AlignCenter, text.AlignStart)
	menuBtn := tapRect{x: touchMenuCenterX - touchMenuSize/2, y: touchMenuCenterY - touchMenuSize/2, w: touchMenuSize, h: touchMenuSize}
	if !rectInside(m, screen) || keyRectsOverlap(m, menuBtn) {
		t.Errorf("Mのキー%vが画面から出るか、メニューボタンに重なる", m)
	}

	// 戦闘のコマンドの数字(名前の左): コマンドの箱の中に、選択中の枠線(2px)に
	// かからず、間を1px以上あけて収まる。
	s := &BattleScene{game: g, gaugeUnlocked: true}
	for row := range s.battleCommandList() {
		rowRect := battleCommandRowAt(row)
		nx, ny := battleListNamePoint(rowRect)
		r := drawKeyCap(dst, g, strconv.Itoa(row+1), battleCommandKeyFontSize, nx, ny, uiColorText, text.AlignStart, text.AlignCenter)
		box := battleRowBoxRect(rowRect)
		if inner := (tapRect{x: box.x + 3, y: box.y + 3, w: box.w - 6, h: box.h - 6}); !rectInside(r, inner) {
			t.Errorf("%d番目のコマンドの数字キー%vが箱%vの枠線にかかるか、はみ出す", row+1, r, box)
		}
	}

	// エンディングのスキップ(Ctrl): 押せる範囲の中。
	sx, sy := skipHintCenter(g)
	skip := drawKeyCap(dst, g, "Ctrl", skipHintKeyFontSize, sx, sy, uiColorText, text.AlignCenter, text.AlignCenter)
	hit := tapRect{x: sx - skipHintRadius - 8, y: sy - skipHintRadius, w: gameWidth - (sx - skipHintRadius - 8), h: skipHintRadius * 2}
	if !rectInside(skip, hit) {
		t.Errorf("スキップのCtrlのキー%vが押せる範囲%vから出る", skip, hit)
	}
}
