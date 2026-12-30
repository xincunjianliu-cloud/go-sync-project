package main

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	statusFontSize = 30.0

	statusContentCenterX = 370.0
	statusPortraitY      = 121.0 // 顔の絵の真ん中。髪の先が上の枠線に重ならない高さ
	statusNameY          = 239.0

	statusPartyIconY      = 440.0
	statusPartyIconGap    = 90.0
	statusPartyIconStartX = 610.0
	statusPartyArrowGap   = 5.0
)

// statusColumn はステータス画面の、項目名の左端と数字の右端。
type statusColumn struct{ left, right float64 }

var (
	statusLeftColumn  = statusColumn{220, 500}
	statusRightColumn = statusColumn{570, 900}
)

func (c statusColumn) draw(screen *ebiten.Image, g *Game, y float64, label, value string) {
	face := g.FontFace(statusFontSize)
	drawText(screen, label, face, c.left, y, uiColorText)
	drawTextAligned(screen, value, face, c.right, y, uiColorText, text.AlignEnd, text.AlignStart)
	fillRect(screen, c.left, y+statusFontSize+4, c.right+20-c.left, 1, uiColorText)
}

// statusExpText はステータス画面の経験値。最大レベルには次のレベルが無いので、
// リザルト画面と同じくMAXと出す。
func statusExpText(g *Game, i int) string {
	if g.PlayerLv[i] >= maxPlayerLevel {
		return "MAX"
	}
	return fmt.Sprintf("%d/%d", g.PlayerEXP[i], g.PlayerNextEXP[i])
}

func (m *MenuScene) drawStatusScreen(screen *ebiten.Image) {
	g := m.game
	i := m.statusCharIndex

	portrait := g.StatusPortraitImgs[i]
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-float64(portrait.Bounds().Dx())/2, -float64(portrait.Bounds().Dy())/2)
	op.GeoM.Scale(pixelArtScale, pixelArtScale)
	op.GeoM.Translate(statusContentCenterX, statusPortraitY)
	screen.DrawImage(portrait, op)
	drawTextAligned(screen, PlayerNames[i], g.FontFace(statusFontSize), statusContentCenterX, statusNameY, uiColorText, text.AlignCenter, text.AlignStart)

	statusLeftColumn.draw(screen, g, 280, "Lv", fmt.Sprintf("%d/%d", g.PlayerLv[i], maxPlayerLevel))
	statusLeftColumn.draw(screen, g, 330, "EXP", statusExpText(g, i))
	statusLeftColumn.draw(screen, g, 390, "HP", fmt.Sprint(g.PlayerMaxHP[i]))
	statusLeftColumn.draw(screen, g, 440, "MP", fmt.Sprint(g.PlayerMaxMP[i]))
	for row, stat := range []struct {
		label string
		value int
	}{
		{"物理攻撃力", g.PlayerAtk[i]},
		{"魔法攻撃力", g.PlayerMagicAtk[i]},
		{"物理防御力", g.PlayerDef[i]},
		{"魔法防御力", g.PlayerMagicDef[i]},
		{"すばやさ", g.PlayerSpd[i]},
		{"運", g.PlayerLuck[i]},
	} {
		statusRightColumn.draw(screen, g, 50+float64(row)*55, stat.label, fmt.Sprint(stat.value))
	}

	for idx, icon := range g.PartyIconImgs {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(statusPartyIconX(idx)-float64(icon.Bounds().Dx())/2, statusPartyIconY-float64(icon.Bounds().Dy())/2)
		if idx != i {
			op.ColorScale.Scale(uiDimScale, uiDimScale, uiDimScale, 1)
		}
		screen.DrawImage(icon, op)
	}
	leftX, rightX := statusPartyArrowX(g)
	drawTextAligned(screen, "◀", g.FontFace(18), leftX, statusPartyIconY, uiColorText, text.AlignEnd, text.AlignCenter)
	drawTextAligned(screen, "▶", g.FontFace(18), rightX, statusPartyIconY, uiColorText, text.AlignStart, text.AlignCenter)
}

// statusPartyIconX は、下に並ぶ顔のi番目の真ん中。
func statusPartyIconX(i int) float64 {
	return statusPartyIconStartX + float64(i)*statusPartyIconGap
}

// statusPartyArrowX は、下に並ぶ顔の両はしの外に置く矢印の位置。
func statusPartyArrowX(g *Game) (leftX, rightX float64) {
	const last = partySize - 1
	halfW := func(i int) float64 { return float64(g.PartyIconImgs[i].Bounds().Dx()) / 2 }
	return statusPartyIconX(0) - halfW(0) - statusPartyArrowGap, statusPartyIconX(last) + halfW(last) + statusPartyArrowGap
}
