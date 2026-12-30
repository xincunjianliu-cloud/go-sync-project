package main

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (s *FieldScene) Draw(screen *ebiten.Image) {
	if s.encounterEffectActive {
		if s.encounterSnapshotPending {
			s.drawBackdrop(screen)
			s.encounterSnapshot = s.game.screenScratch()
			s.encounterSnapshot.DrawImage(screen, nil)
			s.encounterSnapshotPending = false
		}
		s.drawEncounterEffect(screen)
		return
	}

	s.drawBackdrop(screen)

	if s.isMsgActive {
		line := s.msgTexts[s.msgIndex]
		if s.mapSpeechBubble {
			s.drawMapSpeechBubble(screen, line)
		} else {
			s.msg.DrawChara(screen, s.game)
			if line.Speaker != systemSpeaker {
				s.msg.Draw(screen, line, s.game)
			}
			drawMessageControlPanel(screen, s.game, s.autoMode)
		}
	}

	if s.msgSkipConfirm {
		drawConfirmDialog(screen, s.game,
			"テキストをスキップしますか？\n※未読の会話もスキップされます。",
			s.msgSkipConfirmIdx)
	}

	s.drawMapNameBanner(screen)

	if label := s.promptLabel(); label != "" {
		s.drawPrompt(screen, label)
	}

	if s.cseFadeAlpha > 0 {
		fillRect(screen, 0, 0, gameWidth, gameHeight, scaleAlpha(uiColorBlack, s.cseFadeAlpha))
	}

	if s.isMsgActive {
		s.drawTitleCall(screen)
	}

	if s.isItemGetActive {
		s.drawItemGetPopup(screen)
	}

	if s.isLogActive {
		drawMessageLog(screen, s.game, s.msgLog, s.logScrollFromBottom(), s.logCursorIndex)
		drawBackButton(screen, s.game)
	}

	// 会話・入手の表示・ログなどが無く、歩いているか、イベントの演出の途中。
	if !s.isMsgActive && !s.isItemGetActive && !s.isLogActive && !s.wallFadeActive && !s.skillUpgradeTutorialActive {
		if s.game.MobileMode {
			s.drawTouchControls(screen, !s.inCutscene())
		}
		if !s.inCutscene() {
			drawHamburgerMenuButton(screen, s.game)
		}
	}

	if s.skillUpgradeTutorialActive && !s.isMsgActive {
		s.drawSkillUpgradeTutorial(screen)
	}
}

// drawBackdrop は会話の背景画像(指定が無ければマップ)を描く。戦闘に入る演出の
// 間は会話を閉じているが、会話の背景のまま演出を見せる。
func (s *FieldScene) drawBackdrop(screen *ebiten.Image) {
	if s.msgBackground == "" || !(s.isMsgActive || s.encounterEffectActive) {
		s.drawWorld(screen)
		return
	}
	if bg, _ := gameImages.show(backgroundImagePath(s.msgBackground)); bg != nil {
		drawPixelBackground(screen, bg)
	} else {
		screen.Fill(uiColorBlack)
	}
}

// drawEncounterEffect はエンカウント発生時、startEncounterEffectで
// 捕えたフィールドの静止画をカメラが回転しながらズームインしていくように
// 描画する。プレイヤーは画面中央に固定されているため、画面中心を軸に
// 回転・拡大するだけで「カメラが回り込みながら迫る」演出になる。
func (s *FieldScene) drawEncounterEffect(screen *ebiten.Image) {
	screen.Fill(uiColorBlack)

	t := min(s.encounterEffectTimer/encounterEffectDuration, 1)
	eased := t * t // 徐々に加速しながら迫ってくる感じにするための ease-in
	scale := lerp(1, encounterEffectZoomEnd, eased)

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-gameWidth/2, -gameHeight/2)
	op.GeoM.Rotate(eased * encounterEffectSpin)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(gameWidth/2, gameHeight/2)
	op.Filter = ebiten.FilterLinear
	screen.DrawImage(s.encounterSnapshot, op)

	if t > 0.6 {
		darken := (t - 0.6) / 0.4
		fillRect(screen, 0, 0, gameWidth, gameHeight, color.NRGBA{0, 0, 0, uint8(220 * darken)})
	}
}

const (
	mapNameBannerMarginY  = 16.0
	mapNameBannerPadX     = 24.0
	mapNameBannerFontSize = 32.0
)

// drawMapNameBanner はバナー画像を反転せずそのまま、左端を画面左端に
// そろえて描画する。濃い端が画面左端に接し、そこから右へ伸びて丸く
// フェードしていく見た目になる。地名は左寄せで重ねる。しばらくそのまま見せてから、
// mapNameBannerFadeDuration秒かけて薄く消す。
func (s *FieldScene) drawMapNameBanner(screen *ebiten.Image) {
	if !s.mapNameBannerActive {
		return
	}
	fade := max((s.mapNameBannerElapsed-mapNameBannerShowDuration)/mapNameBannerFadeDuration, 0)
	alpha := 1 - fade
	banner := s.game.MapNameBannerImg

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(0, mapNameBannerMarginY)
	op.ColorScale.ScaleAlpha(float32(alpha))
	screen.DrawImage(banner, op)

	face := s.game.FontFace(mapNameBannerFontSize)
	_, textH := text.Measure(s.mapNameBannerText, face, 0)
	y := mapNameBannerMarginY + (float64(banner.Bounds().Dy())-textH)/2
	drawTextFaded(screen, s.mapNameBannerText, face, mapNameBannerPadX, y, uiColorText, alpha, text.AlignStart, text.AlignStart)
}

// promptLabel は画面下に出す「調べる」などの文字。出さないときは空。
// 決定を押したときに起きることと同じ順で選ぶ。
func (s *FieldScene) promptLabel() string {
	if s.isMsgActive || s.inCutscene() || s.isItemGetActive ||
		s.wallFadeActive || s.skillUpgradeTutorialActive {
		return ""
	}
	switch {
	case s.pushingBlock != nil:
		return "▼ はなす"
	case s.nearDoorEvent:
		return "▼ 進む"
	case s.nearExamineEvent, s.nearLockedRooftopDoor:
		return "▼ 調べる"
	}
	return ""
}

// promptRect は「調べる」などの背景画像を描く四角。タップの判定にも使う。
func (s *FieldScene) promptRect() tapRect {
	b := s.game.ExamineIconImg.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	return tapRect{x: gameWidth/2 - w/2, y: gameHeight - 32 - h/2, w: w, h: h}
}

func (s *FieldScene) drawPrompt(screen *ebiten.Image, label string) {
	r := s.promptRect()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(r.x, r.y)
	screen.DrawImage(s.game.ExamineIconImg, op)

	face := s.game.FontFace(20)
	textW, textH := text.Measure(label, face, 0)
	drawText(screen, label, face, r.x+(r.w-textW)/2, r.y+(r.h-textH)/2, uiColorText)
}

// drawItemGetPopup は画面の真ん中の、入手の表示や案内。
func (s *FieldScene) drawItemGetPopup(screen *ebiten.Image) {
	const (
		boxW, boxH  = 420.0, 130.0
		borderWidth = 3.0
		lineGap     = 6.0
	)
	label, labelFace, subFace := s.itemGetName+"を手に入れた！", s.game.FontFace(26), s.game.FontFace(18)
	if s.itemGetPlainMessage {
		label, labelFace, subFace = s.itemGetName, s.game.FontFace(20), s.game.FontFace(15)
	}
	box := tapRect{x: (gameWidth - boxW) / 2, y: (gameHeight - boxH) / 2, w: boxW, h: boxH}
	fillRect(screen, box.x, box.y, box.w, box.h, uiColorBoxFill)
	strokeRectInside(screen, box, borderWidth, uiColorBoxLine)

	_, labelH := text.Measure(label, labelFace, 0)
	y := (gameHeight - labelH) / 2
	if s.itemGetSubLabel != "" {
		_, subH := text.Measure(s.itemGetSubLabel, subFace, 0)
		y -= (subH + lineGap) / 2
		drawTextAligned(screen, s.itemGetSubLabel, subFace, gameWidth/2, y+labelH+lineGap, uiColorText, text.AlignCenter, text.AlignStart)
	}
	drawTextAligned(screen, label, labelFace, gameWidth/2, y, uiColorText, text.AlignCenter, text.AlignStart)
}
