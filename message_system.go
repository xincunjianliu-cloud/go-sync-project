package main

import (
	"maps"
	"math"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const (
	msgTextSpeedDefault = 5

	charaInsideX  = 0.0
	charaOutsideX = -300.0

	charaRightInsideX  = 0.0
	charaRightOutsideX = 300.0

	charaSlideSpeed = 0.12
	charaFadeSpeed  = 0.08
	charaDarkTone   = 0.45

	// msgNameCenterXRatio は名前の横の中心。window.pngの名前の下線(x=109〜311)の真ん中。
	msgNameCenterXRatio = 210.0 / float64(gameWidth)
	msgNameYRatio       = 407.0 / float64(gameHeight)

	msgTextStartXRatio = 180.0 / float64(gameWidth)
	msgTextStartYRatio = 450.0 / float64(gameHeight)

	msgArrowXRatio = 720.0 / float64(gameWidth)
	msgArrowYRatio = 521.0 / float64(gameHeight)

	msgLineSpacingExtra = 10.0
	// msgArrowFontSize は文字送りの「▼」の大きさ。大きさを変えても、▼の真ん中は
	// 大きさ10で(msgArrowXRatio, msgArrowYRatio)に描いていたときの位置のまま。
	msgArrowFontSize = 26.0
	// msgArrowBaseFontSize は▼の位置を決めたときの大きさ(位置の基準にだけ使う)。
	msgArrowBaseFontSize = 10.0

	// msgFontSize は会話の本文の大きさ。
	msgFontSize = 23.0
	// msgNameFontSize は会話の名前の大きさ(本文より少し大きい)。
	msgNameFontSize = 28.0
	// msgTextMaxWidth より長い行は自動で折り返す。
	msgTextMaxWidth = 700.0
	// msgMaxLines 行をこえた分は表示しない。
	msgMaxLines = 2
)

// 立ち絵の枠。SpeakerSides の値もこの番号(0=左 1=右 2=真ん中)。
const (
	slotLeft   = 0
	slotRight  = 1
	slotCenter = 2
)

type charaState struct {
	x       float64
	targetX float64
	light   float32
	// alpha は真ん中の枠の出入り(その場で薄く出て、薄く消える)。左右は常に1。
	alpha   float32
	spawned bool
	// leaving: 画面の外へはけている途中。はけ終わったら枠を空ける。
	leaving bool
	speaker string
	expr    int
}

type MessageSystem struct {
	ticks    int
	msgStart int

	Speed int

	WindowImg *ebiten.Image

	// SpeakerSides は話者ごとの左(0)/右(1)/真ん中(2)固定指定(任意、
	// BossDialogue.SpeakerSidesをそのまま渡す)。指定の無い話者は左右に
	// 自動割り当てになる。
	SpeakerSides map[string]int

	// slots は画面に立ち絵を出す枠(左・右・真ん中)。SpeakerSidesで指定が
	// 無い話者は喋るたびに左右に自動で割り当てられる。真ん中の話者は1人で
	// 立つ: 出てくると左右の立ち絵ははけ、ほかの誰かが喋ると真ん中がはける。
	// lastActiveSlot は直近に喋っていた枠で、新しい話者が現れたときに
	// どちらの枠を差し替えるかの判定に使う(直近の相手はなるべく残す)。
	slots          [3]charaState
	lastActiveSlot int
}

func (m *MessageSystem) speed() int {
	if m.Speed <= 0 {
		return msgTextSpeedDefault
	}
	return m.Speed
}
func (m *MessageSystem) Start() {
	m.msgStart = m.ticks
}

func (m *MessageSystem) Tick() {
	m.ticks++
}

func (m *MessageSystem) IsFinished(cmd EventCommand) bool {
	count := (m.ticks - m.msgStart) / m.speed()
	return count >= utf8.RuneCountInString(cmd.Text)
}

func (m *MessageSystem) SkipToEnd(cmd EventCommand) {
	m.msgStart = m.ticks - utf8.RuneCountInString(cmd.Text)*m.speed()
}

func (m *MessageSystem) UpdateCharaAnim(currentSpeaker string, currentExpression int) {
	activeSlot := -1
	if currentSpeaker != "" && currentSpeaker != systemSpeaker {
		slot := -1
		for i := range m.slots {
			if m.slots[i].spawned && !m.slots[i].leaving && m.slots[i].speaker == currentSpeaker {
				slot = i
				break
			}
		}
		if slot == -1 {
			side, pinned := m.SpeakerSides[currentSpeaker]
			switch {
			case pinned && side == slotCenter:
				// 真ん中の話者は1人で立つ
				slot = slotCenter
				m.dismissChara(slotLeft)
				m.dismissChara(slotRight)
			case pinned && (side == slotLeft || side == slotRight):
				// 明示的に左右が指定されている話者は必ずその枠に入る
				// (同じ側を指定された者同士だけがその枠の中で入れ替わる)。
				slot = side
			default:
				// 指定が無い話者: 直近に喋っていない方の枠を差し替える
				// (直近の相手はなるべく画面に残す)
				slot = slotLeft
				if m.lastActiveSlot == slotLeft {
					slot = slotRight
				}
			}
			if slot != slotCenter {
				m.dismissChara(slotCenter)
			}
			m.spawnChara(slot, currentSpeaker)
		}
		m.slots[slot].expr = currentExpression
		activeSlot = slot
		m.lastActiveSlot = slot
	}

	for i := range m.slots {
		s := &m.slots[i]
		if !s.spawned {
			continue
		}

		s.x += (s.targetX - s.x) * charaSlideSpeed
		var alphaTarget float32 = 1
		if s.leaving && i == slotCenter {
			alphaTarget = 0
		}
		s.alpha = approach(s.alpha, alphaTarget, charaFadeSpeed)
		if s.leaving && ((i == slotCenter && s.alpha == 0) || (i != slotCenter && math.Abs(s.targetX-s.x) < 1)) {
			*s = charaState{}
			continue
		}

		var target float32 = charaDarkTone
		if i == activeSlot || activeSlot == -1 {
			target = 1.0
		}
		if m.slots[i].light < target {
			m.slots[i].light += charaFadeSpeed
			if m.slots[i].light > target {
				m.slots[i].light = target
			}
		} else if m.slots[i].light > target {
			m.slots[i].light -= charaFadeSpeed
			if m.slots[i].light < target {
				m.slots[i].light = target
			}
		}
	}
}

// SetSpeakerSide は会話の途中で話者の立ち位置を変える。今ほかの位置に
// 立っていればはけさせ、次に喋るときに新しい位置へ出てくる。
// SpeakerSides は会話データと共有しているので、書き換えずに作り直す。
func (m *MessageSystem) SetSpeakerSide(speaker string, side int) {
	sides := maps.Clone(m.SpeakerSides)
	if sides == nil {
		sides = map[string]int{}
	}
	sides[speaker] = side
	m.SpeakerSides = sides
	for i := range m.slots {
		if i != side && m.slots[i].spawned && !m.slots[i].leaving && m.slots[i].speaker == speaker {
			m.dismissChara(i)
		}
	}
	// 移る先に位置を決めていない人が立っていて、反対側が空いていれば、
	// その人は反対側へ移す(押し出して消さない)。
	if side == slotLeft || side == slotRight {
		occ, other := m.slots[side], 1-side
		if occ.spawned && !occ.leaving && occ.speaker != speaker && !m.slots[other].spawned {
			if _, pinned := sides[occ.speaker]; !pinned {
				m.slots[side] = charaState{}
				m.spawnChara(other, occ.speaker)
				m.slots[other].expr, m.slots[other].light = occ.expr, occ.light
				if m.lastActiveSlot == side {
					m.lastActiveSlot = other
				}
			}
		}
	}
}

// spawnChara は枠に新しい話者を出す。左右は画面の外から滑り込み、真ん中は
// その場で薄く出てくる。
func (m *MessageSystem) spawnChara(slot int, speaker string) {
	s := charaState{speaker: speaker, spawned: true, alpha: 1}
	switch slot {
	case slotLeft:
		s.x, s.targetX = charaOutsideX, charaInsideX
	case slotRight:
		s.x, s.targetX = charaRightOutsideX, charaRightInsideX
	default:
		s.alpha = 0
	}
	m.slots[slot] = s
}

// dismissChara は枠の立ち絵をはけさせる(左右は外へ滑り、真ん中は薄く消える)。
func (m *MessageSystem) dismissChara(slot int) {
	s := &m.slots[slot]
	if !s.spawned || s.leaving {
		return
	}
	s.leaving = true
	switch slot {
	case slotLeft:
		s.targetX = charaOutsideX
	case slotRight:
		s.targetX = charaRightOutsideX
	}
}

func approach(v, target, step float32) float32 {
	if v < target {
		return min(v+step, target)
	}
	return max(v-step, target)
}

func (m *MessageSystem) DrawChara(screen *ebiten.Image, g *Game) {
	for slot := range m.slots {
		s := &m.slots[slot]
		if !s.spawned {
			continue
		}
		img := g.GetCharaImage(s.speaker, s.expr)
		if img == nil {
			continue
		}

		charaY := 0.0
		imgW := float64(img.Bounds().Dx())

		var drawX float64
		switch slot {
		case slotLeft:
			drawX = s.x
		case slotRight:
			drawX = float64(gameWidth) - imgW + s.x
		default:
			drawX = (float64(gameWidth)-imgW)/2 + s.x
		}

		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(drawX, charaY)
		l := s.light * s.alpha
		op.ColorScale.Scale(l, l, l, s.alpha)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(img, op)
	}
}

// Draw renders the message box for cmd. size is the nominal font size.
func (m *MessageSystem) Draw(screen *ebiten.Image, cmd EventCommand, g *Game, size float64) {
	winOp := &ebiten.DrawImageOptions{}
	winY := float64(gameHeight - m.WindowImg.Bounds().Dy())
	winOp.GeoM.Translate(0, winY)
	winOp.Filter = ebiten.FilterNearest
	screen.DrawImage(m.WindowImg, winOp)

	if cmd.Speaker != "" && cmd.Speaker != systemSpeaker {
		nameX := float64(gameWidth) * msgNameCenterXRatio
		// 大きくした分だけ上にずらし、文字の縦の中心を元の位置に保つ。
		nameY := float64(gameHeight)*msgNameYRatio - (msgNameFontSize-size)/2
		drawTextAligned(screen, cmd.Speaker, g.FontFace(msgNameFontSize), nameX, nameY, uiColorText, text.AlignCenter, text.AlignStart)
	}

	runes := []rune(cmd.Text)
	count := min((m.ticks-m.msgStart)/m.speed(), len(runes))
	visibleText := string(runes[:count])

	fontFace := g.FontFace(size)
	lines := wrapMapBubbleText(visibleText, fontFace, msgTextMaxWidth)
	lineSpacing := fontFace.Metrics().HAscent + fontFace.Metrics().HDescent + msgLineSpacingExtra

	startY := float64(gameHeight) * msgTextStartYRatio
	startX := float64(gameWidth) * msgTextStartXRatio

	for i, line := range lines {
		if i >= msgMaxLines {
			break
		}
		drawText(screen, line, fontFace, startX, startY+float64(i)*lineSpacing, uiColorText)
	}

	if count >= len(runes) && len(runes) > 0 {
		if (m.ticks/30)%2 == 0 {
			// 大きさ10で(arrowX, arrowY)に描いた▼と、真ん中が同じ所に来るように描く。
			arrowX := float64(gameWidth) * msgArrowXRatio
			arrowY := float64(gameHeight) * msgArrowYRatio
			baseCX, baseCY := glyphInkCenter("▼", g.FontFace(msgArrowBaseFontSize))
			arrowFace := g.FontFace(msgArrowFontSize)
			cx, cy := glyphInkCenter("▼", arrowFace)
			drawText(screen, "▼", arrowFace, arrowX+baseCX-cx, arrowY+baseCY-cy, uiColorText)
		}
	}
}

func (m *MessageSystem) Reset() {
	m.slots = [3]charaState{}
	m.lastActiveSlot = -1
}
