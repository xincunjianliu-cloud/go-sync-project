package main

import (
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	battleTutorialKindNone = iota
	battleTutorialKindBasics
	battleTutorialKindGauge
)

// gaugeSystemUnlocked reports whether battles use the gauge system (gauge,
// attack bonus, rewind). It unlocks once boss 1 is defeated, the same
// moment the gauge tutorial becomes due, so the system first appears in the
// battle that explains it.
func gaugeSystemUnlocked(game *Game) bool {
	return game.BossDefeatedFlags[0]
}

// nextBattleTutorialKind decides which one-time battle tutorial (if any)
// should play for the battle about to start. Only one plays per battle: the
// basics tutorial takes priority since the gauge tutorial's condition
// (boss 1 defeated) can only become true after the player has already
// fought at least once.
func nextBattleTutorialKind(game *Game) int {
	switch {
	case !game.SeenBattleTutorial:
		return battleTutorialKindBasics
	case gaugeSystemUnlocked(game) && !game.SeenGaugeTutorial:
		return battleTutorialKindGauge
	default:
		return battleTutorialKindNone
	}
}

// battleTutorialPageIntro/Status/MP/HP/Timeline/Commands/Conclusion are the
// basics tutorial's page indices, in the order they're shown.
const (
	battleTutorialPageIntro = iota
	battleTutorialPageStatus
	battleTutorialPageMP
	battleTutorialPageHP
	battleTutorialPageTimeline
	battleTutorialPageCommands
	battleTutorialPageConclusion
)

// battleTutorialGaugePageIntro/WhatIsIt/FillRule/AttackBoost/RewindUnlock/
// RewindEffect/RewindActionBoost/Conclusion are the gauge tutorial's page
// indices, in the order they're shown.
const (
	battleTutorialGaugePageIntro = iota
	battleTutorialGaugePageWhatIsIt
	battleTutorialGaugePageFillRule
	battleTutorialGaugePageAttackBoost
	battleTutorialGaugePageRewindUnlock
	battleTutorialGaugePageRewindEffect
	battleTutorialGaugePageRewindActionBoost
	battleTutorialGaugePageConclusion
)

func battleTutorialPageCountFor(kind int) int {
	switch kind {
	case battleTutorialKindBasics:
		return battleTutorialPageConclusion + 1
	case battleTutorialKindGauge:
		return battleTutorialGaugePageConclusion + 1
	default:
		return 0
	}
}

func battleTutorialHeadline(kind int) string {
	if kind == battleTutorialKindGauge {
		return "バトルの基本2"
	}
	return "バトルの基本"
}

// battleTutorialBody returns the page's dialogue text, drawn as a single
// text block below the title (or beside it on the intro page).
func battleTutorialBody(kind, page int) string {
	if kind == battleTutorialKindGauge {
		switch page {
		case battleTutorialGaugePageIntro:
			return "新しいバトル要素が解禁されました。"
		case battleTutorialGaugePageWhatIsIt:
			return "それは、このゲージです。"
		case battleTutorialGaugePageFillRule:
			return "行動するたびにこのゲージがたまり、\n" +
				"最大でレベル5まで上がります。"
		case battleTutorialGaugePageAttackBoost:
			return "ゲージのレベルが上がるごとに、\n" +
				"パーティ全体の攻撃力も上昇します。"
		case battleTutorialGaugePageRewindUnlock:
			return "ゲージを最大までためると、\n" +
				"時間を巻き戻せるようになります。"
		case battleTutorialGaugePageRewindEffect:
			return "巻き戻すとゲージは0になりますが、\n" +
				"敵の直前の攻撃をなかったことにできます。"
		case battleTutorialGaugePageRewindActionBoost:
			return "さらに、時間の歪みの影響で、\n" +
				"一定時間パーティの行動回数が2倍になります。"
		default:
			return "ここぞという場面で、\n" +
				"ぜひ使ってみてください。"
		}
	}

	switch page {
	case battleTutorialPageIntro:
		return "ここではバトルのルールを説明します。"
	case battleTutorialPageHP:
		return "操作キャラクター全員のHPが0になると\n" +
			"ゲームオーバーになります。\n" +
			"アイテムやスキルを使って戦いましょう。"
	case battleTutorialPageStatus:
		return "ここは操作キャラクターの状態を表示する場所です。\n" +
			"緑のゲージはHPで、0になるとそのキャラクターは\n" +
			"戦闘不能になります。"
	case battleTutorialPageMP:
		return "下の青いゲージはMPです。\n" +
			"スキルを使うときに消費します。"
	case battleTutorialPageCommands:
		return "操作キャラクターが行動できるようになったら、\n" +
			"ここでコマンドを選びます。\n\n" +
			"たたかう：ふつうの攻撃\n" +
			"スキル：MPを消費して特殊な行動\n" +
			"アイテム：仲間の回復などに使う道具\n" +
			"たいき：4人全員が待機すると大ダメージ\n" +
			"にげる：戦闘から逃げる"
	case battleTutorialPageTimeline:
		return "ここはタイムラインです。\n" +
			"操作キャラクターのアイコンが一番右に\n" +
			"着くと、行動できるようになります。"
	default:
		return "バトルの基本は以上です。\n" +
			"あとは実際に戦って慣れていきましょう。がんばって！"
	}
}

// gaugeHighlightBox returns the highlight box around the gauge UI element,
// independent of tutorial page. It's used both to draw the box itself (only
// on the pages battleTutorialBox calls for) and to anchor the gauge
// tutorial's body text underneath the gauge on every page, including ones
// with no visible box.
func (s *BattleScene) gaugeHighlightBox() *tapRect {
	b := s.game.GaugeImg.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	const pad = 14.0
	return &tapRect{gaugeTriX - pad, gaugeTriY - pad, w + pad*2, h + pad*2}
}

// battleTutorialBox returns the highlight box for the given tutorial
// kind/page, or nil if that page has nothing to highlight. It is in the same
// coordinate space as the real HUD layout helpers (partyNamePosition,
// battleCommandGrid, trackCenterY). The tutorial's dark overlay is punched
// through here so the element underneath shows at full brightness, framed with
// a white border.
func (s *BattleScene) battleTutorialBox(kind, page int) *tapRect {
	if kind == battleTutorialKindGauge {
		if page == battleTutorialGaugePageIntro {
			return nil
		}
		return s.gaugeHighlightBox()
	}

	switch page {
	case battleTutorialPageHP, battleTutorialPageStatus, battleTutorialPageMP:
		sx, sy := partyNamePosition(0)
		const padTop, padSide, padBottom = 14.0, 18.0, 12.0
		top := sy - padTop
		bottom := sy + battleStatusMPBarY + battleStatusBarH + padBottom
		return &tapRect{sx - padSide, top, battleStatusBlockW + padSide*2, bottom - top}

	case battleTutorialPageCommands:
		// コマンドのマス全部(画面の右と下の端からははみ出さない)。
		vp := battleCommandGrid.viewport(len(s.battleCommandList()))
		const pad = 4.0
		x, y := vp.x-pad, vp.y-pad
		return &tapRect{x, y, min(vp.x+vp.w+pad, gameWidth) - x, min(vp.y+vp.h+pad, gameHeight) - y}

	case battleTutorialPageTimeline:
		const edgeMargin, vertPad = 6.0, 56.0
		top := max(trackCenterY-vertPad, edgeMargin)
		return &tapRect{edgeMargin, top, gameWidth - edgeMargin*2, trackCenterY + vertPad - top}

	default:
		return nil
	}
}

// dimImageExceptBox darkens dst (which already holds a fully-rendered scene)
// using the menu background image as a tint source, so it reads as UI chrome
// rather than a flat black scrim, then punches a hard-edged rectangular hole
// at box so whatever's underneath there shows through at full brightness.
// overlay is a caller-owned scratch image (reused across frames to avoid
// reallocating), and dst/overlay/menuBg must all be gameWidth x gameHeight. The
// white border framing the hole is drawn separately, directly on screen
// (see drawBattleTutorial/drawSkillUpgradeTutorial), so its thickness stays
// a fixed, crisp pixel width instead of being scaled down along with the
// rest of dst by the inset transform.
//
// A page with nothing to highlight (box == nil, e.g. each tutorial's intro
// message) still dims the whole scene uniformly, just without punching any
// hole through it, so the white body text reads clearly against it instead
// of whatever full-brightness content happens to sit underneath. Shared by
// the battle tutorial and the field scene's skill-upgrade tutorial so both
// dim their scene identically.
func dimImageExceptBox(dst *ebiten.Image, overlay *ebiten.Image, menuBg *ebiten.Image, box *tapRect) {
	// MenuBgImg has no alpha channel of its own, so without scaling it down
	// here it would paint over the scene opaquely instead of tinting it - the
	// dimmed area needs to stay a bit visible.
	op := &ebiten.DrawImageOptions{}
	op.ColorScale.ScaleAlpha(0.6)
	overlay.DrawImage(menuBg, op)

	if box != nil {
		var path vector.Path
		path.MoveTo(float32(box.x), float32(box.y))
		path.LineTo(float32(box.x+box.w), float32(box.y))
		path.LineTo(float32(box.x+box.w), float32(box.y+box.h))
		path.LineTo(float32(box.x), float32(box.y+box.h))
		path.Close()
		vector.FillPath(overlay, &path, nil, &vector.DrawPathOptions{
			Blend: ebiten.BlendDestinationOut,
		})
	}

	dst.DrawImage(overlay, nil)
}

// tutorialInsetScale/X/Y place the dimmed battle frame as a smaller inset
// centered on the screen (extra room above for the title) instead of filling
// it edge to edge, so the menu background frames it on every side like the
// reference mockups.
const (
	tutorialInsetScale = 0.78
	tutorialInsetX     = (gameWidth - gameWidth*tutorialInsetScale) / 2
	tutorialInsetY     = 100.0

	// tutorialBoxBorderWidth is the highlight box's outline thickness, drawn
	// in screen space (see drawBattleTutorial) so every page's box gets the
	// exact same crisp width regardless of the box's own size or position.
	tutorialBoxBorderWidth = 2.0
)

// tutorialInset converts box from the unscaled scene's coordinate space into
// screen space, using the same inset transform the scene itself is drawn
// with, so UI drawn directly on screen (the border, the body text) can be
// placed relative to it.
func tutorialInset(box *tapRect) tapRect {
	return tapRect{
		x: box.x*tutorialInsetScale + tutorialInsetX,
		y: box.y*tutorialInsetScale + tutorialInsetY,
		w: box.w * tutorialInsetScale,
		h: box.h * tutorialInsetScale,
	}
}

const (
	tutorialTitleX       = 24.0
	tutorialTitleY       = 24.0
	tutorialBodyDefaultX = 40.0
	tutorialBodyDefaultY = 100.0
	tutorialBodyGap      = 30.0
)

// drawTutorialFrame は戦闘/フィールド両方のチュートリアルで共通の枠を描く:
// 背景のメニュー画像、縮小して中央に置いたシーン、ハイライト枠、見出し。
// ハイライト枠はシーンを縮小する前ではなく画面座標で描くので、枠の大きさに
// よらず常に同じ太さ(tutorialBoxBorderWidth)になる。
func drawTutorialFrame(g *Game, screen, scene *ebiten.Image, box *tapRect, title string) {
	screen.DrawImage(g.MenuBgImg, nil)

	insetOp := &ebiten.DrawImageOptions{}
	insetOp.GeoM.Scale(tutorialInsetScale, tutorialInsetScale)
	insetOp.GeoM.Translate(tutorialInsetX, tutorialInsetY)
	screen.DrawImage(scene, insetOp)

	if box != nil {
		b := tutorialInset(box)
		vector.StrokeRect(screen, float32(b.x), float32(b.y), float32(b.w), float32(b.h), tutorialBoxBorderWidth, uiColorBoxLine, true)
	}

	drawText(screen, title, g.FontFace(44), tutorialTitleX, tutorialTitleY, uiColorText)
}

func tutorialBodyLineSpacing(face text.Face) float64 {
	return face.Metrics().HAscent + face.Metrics().HDescent + 6
}

// tutorialBodyOrigin はチュートリアル本文の描画開始位置を、ハイライト枠と
// 重ならないように決める。
//   - 枠が無いページは見出し下の既定位置に統一する(読みやすさはシーンを
//     常に暗くすることで確保している)。
//   - 画面上半分の枠(タイムライン、ゲージ)が既定位置にかかるなら枠の下へ。
//   - 画面下半分の枠(ステータス、コマンド)なら、説明対象から遠く離れない
//     よう枠の直上へ。
//   - 枠が画面右寄り(コマンドアイコン等)なら、最長行の左端を枠の右端に
//     揃えて本文を枠の近くへ寄せる。行ごとに右揃えしないのは、コマンド
//     ページの「：」の列を揃えたままにするため。
func tutorialBodyOrigin(box *tapRect, lines []string, face text.Face, lineSpacing float64) (x, y float64) {
	x, y = tutorialBodyDefaultX, tutorialBodyDefaultY
	if box == nil {
		return x, y
	}
	b := tutorialInset(box)
	bottom, right := b.y+b.h, b.x+b.w
	textHeight := float64(len(lines)) * lineSpacing

	if b.y+b.h/2 < float64(gameHeight)/2 {
		if b.y < tutorialBodyDefaultY+textHeight && bottom > tutorialBodyDefaultY {
			y = bottom + tutorialBodyGap
		}
	} else {
		y = max(b.y-textHeight-tutorialBodyGap, tutorialBodyDefaultY)
	}

	if (b.x+right)/2 > float64(gameWidth)*0.6 {
		maxLineWidth := 0.0
		for _, line := range lines {
			maxLineWidth = max(maxLineWidth, text.Advance(line, face))
		}
		x = right - maxLineWidth
	}
	return x, y
}

func (s *BattleScene) drawBattleTutorial(screen *ebiten.Image) {
	scene := reuseImage(&s.tutorialSceneImg, gameWidth, gameHeight)
	s.drawBackground(scene)
	s.drawEnemyHeader(scene)
	s.drawPartySprites(scene)

	if s.tutorialKind == battleTutorialKindGauge && s.tutorialPage == battleTutorialGaugePageRewindUnlock {
		// This page introduces the rewind ability, which only unlocks once
		// the gauge is full, so the gauge is drawn maxed out here (including
		// its max-stage rainbow color) rather than at its real, empty,
		// pre-battle value.
		origPoint, origStage := s.gaugePoint, s.gaugeStage
		s.gaugePoint = gaugePoolMax
		s.gaugeStage = gaugeMaxStage - 1
		s.drawUI(scene)
		s.gaugePoint, s.gaugeStage = origPoint, origStage
	} else {
		s.drawUI(scene)
	}

	isCommandsPage := s.tutorialKind == battleTutorialKindBasics && s.tutorialPage == battleTutorialPageCommands
	if isCommandsPage {
		// コマンドの枠を見せる(アイテムもこのページでまとめて説明する)。
		origCmd := s.commandIndex
		s.commandIndex = cmdNormalAttack
		s.drawCommandPanel(scene)
		s.commandIndex = origCmd
	}

	box := s.battleTutorialBox(s.tutorialKind, s.tutorialPage)
	dimImageExceptBox(scene, reuseImage(&s.tutorialOverlayImg, gameWidth, gameHeight), s.game.MenuBgImg, box)

	drawTutorialFrame(s.game, screen, scene, box, battleTutorialHeadline(s.tutorialKind))

	bodyFace := s.game.FontFace(24)
	lineSpacing := tutorialBodyLineSpacing(bodyFace)
	lines := strings.Split(battleTutorialBody(s.tutorialKind, s.tutorialPage), "\n")

	bodyX, bodyY := tutorialBodyOrigin(box, lines, bodyFace, lineSpacing)
	if box != nil && s.tutorialKind == battleTutorialKindGauge {
		// The rest of the gauge tutorial always explains the same on-screen
		// element, so its text stays anchored below the gauge on every page
		// instead of jumping around with the generic box placement rules.
		gauge := tutorialInset(box)
		bodyX, bodyY = tutorialBodyDefaultX, gauge.y+gauge.h+tutorialBodyGap
	}

	// The command list's "ラベル：説明" lines get their labels measured
	// so every line's "：" lands in the same column, instead of drifting
	// with each label's own character count.
	labelW := 0.0
	if isCommandsPage {
		for _, line := range lines {
			if label, _, ok := strings.Cut(line, "："); ok {
				labelW = max(labelW, text.Advance(label, bodyFace))
			}
		}
	}

	for i, line := range lines {
		y := bodyY + float64(i)*lineSpacing
		if label, desc, ok := strings.Cut(line, "："); ok && isCommandsPage {
			drawText(screen, label, bodyFace, bodyX, y, uiColorText)
			drawText(screen, "："+desc, bodyFace, bodyX+labelW, y, uiColorText)
			continue
		}
		drawText(screen, line, bodyFace, bodyX, y, uiColorText)
	}

	if math.Mod(s.gaugeColorAnimTimer, 1.0) < 0.6 {
		hint := "▼ 決定で次へ"
		if s.tutorialPage >= battleTutorialPageCountFor(s.tutorialKind)-1 {
			hint = "▼ 決定ではじめる"
		}
		hintFace := s.game.FontFace(18)
		drawTextAligned(screen, hint, hintFace, float64(gameWidth)-24, float64(gameHeight)-32, uiColorText, text.AlignEnd, text.AlignStart)
	}
}
