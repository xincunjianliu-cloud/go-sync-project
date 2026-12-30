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

// 「バトルの基本」のページ。出す順。
const (
	battleTutorialPageIntro = iota
	battleTutorialPageStatus
	battleTutorialPageMP
	battleTutorialPageHP
	battleTutorialPageTimeline
	battleTutorialPageCommands
	battleTutorialPageConclusion
)

// 「バトルの基本2」(ゲージ)のページのうち、見せ方がほかと違うもの。
const (
	battleTutorialGaugePageIntro        = 0
	battleTutorialGaugePageRewindUnlock = 4
)

var battleTutorialTitles = [...]string{
	battleTutorialKindBasics: "バトルの基本",
	battleTutorialKindGauge:  "バトルの基本2",
}

// battleTutorialBodies は、種類ごとの、各ページの本文。
var battleTutorialBodies = [...][]string{
	battleTutorialKindBasics: {
		battleTutorialPageIntro: "ここではバトルのルールを説明します。",
		battleTutorialPageStatus: "ここは操作キャラクターの状態を表示する場所です。\n" +
			"緑のゲージはHPで、0になるとそのキャラクターは\n" +
			"戦闘不能になります。",
		battleTutorialPageMP: "下の青いゲージはMPです。\n" +
			"スキルを使うときに消費します。",
		battleTutorialPageHP: "操作キャラクター全員のHPが0になると\n" +
			"ゲームオーバーになります。\n" +
			"アイテムやスキルを使って戦いましょう。",
		battleTutorialPageTimeline: "ここはタイムラインです。\n" +
			"操作キャラクターのアイコンが一番右に\n" +
			"着くと、行動できるようになります。",
		battleTutorialPageCommands: "操作キャラクターが行動できるようになったら、\n" +
			"ここでコマンドを選びます。\n\n" +
			"たたかう：ふつうの攻撃\n" +
			"スキル：MPを消費して特殊な行動\n" +
			"アイテム：仲間の回復などに使う道具\n" +
			"たいき：4人全員が待機すると大ダメージ\n" +
			"にげる：戦闘から逃げる",
		battleTutorialPageConclusion: "バトルの基本は以上です。\n" +
			"あとは実際に戦って慣れていきましょう。がんばって！",
	},
	battleTutorialKindGauge: {
		battleTutorialGaugePageIntro: "新しいバトル要素が解禁されました。",
		"それは、このゲージです。",
		"行動するたびにこのゲージがたまり、\n" +
			"最大でレベル5まで上がります。",
		"ゲージのレベルが上がるごとに、\n" +
			"パーティ全体の攻撃力も上昇します。",
		battleTutorialGaugePageRewindUnlock: "ゲージを最大までためると、\n" +
			"時間を巻き戻せるようになります。",
		"巻き戻すとゲージは0になりますが、\n" +
			"敵の直前の攻撃をなかったことにできます。",
		"さらに、時間の歪みの影響で、\n" +
			"一定時間パーティの行動回数が2倍になります。",
		"ここぞという場面で、\n" +
			"ぜひ使ってみてください。",
	},
}

// gaugeHighlightBox は、ゲージを囲む枠。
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

// チュートリアルは、説明する画面(シーン)を縮めて画面の真ん中に置き、上に見出しの
// 場所を空ける。まわりはメニューの背景。
const (
	tutorialInsetScale = 0.78
	tutorialInsetX     = (gameWidth - gameWidth*tutorialInsetScale) / 2
	tutorialInsetY     = 100.0

	tutorialBoxBorderWidth = 2.0

	tutorialTitleX       = 24.0
	tutorialTitleY       = 24.0
	tutorialBodyDefaultX = 40.0
	tutorialBodyDefaultY = 100.0
	tutorialBodyGap      = 30.0
	tutorialBodyLineGap  = 6.0
)

// tutorialInset は、シーンの中の場所boxを、縮めて置いた後の画面の場所に直す。
func tutorialInset(box *tapRect) tapRect {
	return tapRect{
		x: box.x*tutorialInsetScale + tutorialInsetX,
		y: box.y*tutorialInsetScale + tutorialInsetY,
		w: box.w * tutorialInsetScale,
		h: box.h * tutorialInsetScale,
	}
}

// tutorialPage は、チュートリアルの1ページ。戦闘とフィールド(スキル強化)で使う。
type tutorialPage struct {
	title, body string
	drawScene   func(scene *ebiten.Image) // 説明する画面を描く
	// box は説明する所を囲む枠(シーンの中の場所)。無ければnil。
	box *tapRect
	// belowBox なら、本文をどのページでも枠の下に置く。
	belowBox bool
	// alignLabels なら、「ラベル：説明」の行の「：」を縦にそろえる。
	alignLabels bool
	// hint は右下の操作の案内。点滅で消えている間は""。
	hint string
}

func (g *Game) drawTutorialPage(screen *ebiten.Image, p tutorialPage) {
	scene := reuseImage(&g.tutorialSceneImg, gameWidth, gameHeight)
	p.drawScene(scene)
	dimImageExceptBox(scene, reuseImage(&g.tutorialOverlayImg, gameWidth, gameHeight), g.MenuBgImg, p.box)

	screen.DrawImage(g.MenuBgImg, nil)
	insetOp := &ebiten.DrawImageOptions{}
	insetOp.GeoM.Scale(tutorialInsetScale, tutorialInsetScale)
	insetOp.GeoM.Translate(tutorialInsetX, tutorialInsetY)
	screen.DrawImage(scene, insetOp)
	// 枠はシーンを縮める前ではなく画面に描くので、どのページでも同じ太さになる。
	if p.box != nil {
		b := tutorialInset(p.box)
		vector.StrokeRect(screen, float32(b.x), float32(b.y), float32(b.w), float32(b.h), tutorialBoxBorderWidth, uiColorBoxLine, true)
	}
	drawText(screen, p.title, g.FontFace(44), tutorialTitleX, tutorialTitleY, uiColorText)

	face := g.FontFace(24)
	lineSpacing := textHeight(face) + tutorialBodyLineGap
	lines := strings.Split(p.body, "\n")
	x, y := tutorialBodyOrigin(p.box, lines, face, lineSpacing)
	if p.box != nil && p.belowBox {
		b := tutorialInset(p.box)
		x, y = tutorialBodyDefaultX, b.y+b.h+tutorialBodyGap
	}
	labelW := 0.0
	if p.alignLabels {
		for _, line := range lines {
			if label, _, ok := strings.Cut(line, "："); ok {
				labelW = max(labelW, text.Advance(label, face))
			}
		}
	}
	for _, line := range lines {
		if label, desc, ok := strings.Cut(line, "："); ok && p.alignLabels {
			drawText(screen, label, face, x, y, uiColorText)
			drawText(screen, "："+desc, face, x+labelW, y, uiColorText)
		} else {
			drawText(screen, line, face, x, y, uiColorText)
		}
		y += lineSpacing
	}

	if p.hint != "" {
		drawTextAligned(screen, p.hint, g.FontFace(18), gameWidth-24, gameHeight-32, uiColorText, text.AlignEnd, text.AlignStart)
	}
}

// dimImageExceptBox は、シーンを描いたdstのうち、box(nilなら無し)の外を、メニューの
// 背景menuBgを薄く重ねて暗くする。まわりのメニューの背景となじみ、本文も読みやすく
// なる。overlayは使い回す下書き用の画像で、どれも画面と同じ大きさ。
func dimImageExceptBox(dst, overlay, menuBg *ebiten.Image, box *tapRect) {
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
	pages := battleTutorialBodies[s.tutorialKind]
	hint := ""
	if math.Mod(s.gaugeColorAnimTimer, 1.0) < 0.6 {
		hint = "▼ 決定で次へ"
		if s.tutorialPage >= len(pages)-1 {
			hint = "▼ 決定ではじめる"
		}
	}
	s.game.drawTutorialPage(screen, tutorialPage{
		title:       battleTutorialTitles[s.tutorialKind],
		body:        pages[s.tutorialPage],
		drawScene:   s.drawBattleTutorialScene,
		box:         s.battleTutorialBox(s.tutorialKind, s.tutorialPage),
		belowBox:    s.tutorialKind == battleTutorialKindGauge, // いつもゲージの説明なので、ページごとに動かさない
		alignLabels: s.onTutorialCommandsPage(),
		hint:        hint,
	})
}

// onTutorialCommandsPage は、コマンドの説明(アイテムもまとめて説明する)のページか。
func (s *BattleScene) onTutorialCommandsPage() bool {
	return s.tutorialKind == battleTutorialKindBasics && s.tutorialPage == battleTutorialPageCommands
}

func (s *BattleScene) drawBattleTutorialScene(scene *ebiten.Image) {
	s.drawBackground(scene)
	s.drawEnemyHeader(scene)
	s.drawPartySprites(scene)

	gauge, stage, command := s.gaugePoint, s.gaugeStage, s.commandIndex
	if s.tutorialKind == battleTutorialKindGauge && s.tutorialPage == battleTutorialGaugePageRewindUnlock {
		// 巻き戻しは満タンで使えるので、満タンのゲージを見せる。
		s.gaugePoint, s.gaugeStage = gaugePoolMax, gaugeMaxStage-1
	}
	s.drawUI(scene)
	if s.onTutorialCommandsPage() {
		s.commandIndex = cmdNormalAttack
		s.drawCommandPanel(scene)
	}
	s.gaugePoint, s.gaugeStage, s.commandIndex = gauge, stage, command
}
