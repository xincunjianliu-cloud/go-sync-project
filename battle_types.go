package main

import (
	"image/color"
	"math/rand"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

func firstValidTarget(last, count int, valid func(int) bool) int {
	if last >= 0 && last < count && valid(last) {
		return last
	}
	for i := range count {
		if valid(i) {
			return i
		}
	}
	return 0
}

// rememberTarget は、次に1人を選ぶときのために、選んだ相手targetをlastに覚える。
// 全体(all)に使ったときは、その前に選んだ相手を覚えたままにする。
func rememberTarget(last *int, target, all int) {
	if target != all {
		*last = target
	}
}

const (
	partySize  = 4 // 仲間の人数
	bossCount  = 4 // ボスの人数(ボス番号は 1〜bossCount)
	maxEnemies = 4 // 1回の戦闘に出る敵の最大数
	atbMax     = 100.0
)

// lastBossEventType is the event type for the last boss (the 4th boss).
// Of the four bosses, only this one plays a dedicated last-boss BGM
// instead of the normal boss battle BGM.
const lastBossEventType = "boss_4"

const battleLogDuration = 0.85
const gameOverMessageDuration = 1.5

const skillActionLogDuration = 1.15

const enemyActionDuration = 1.0

// silentActionLogDuration is the delay before the next action starts after
// an action that shows no log (a normal attack). It's shorter than the
// delay for actions that do show a log.
const silentActionLogDuration = 0.35

const enemyWindupDuration = 0.4

const (
	evadeDodgeShiftX      = 26.0
	evadeDodgeReturnSpeed = 140.0
)

type hitTier int

const (
	hitTierNone hitTier = iota
	hitTierWeak
	hitTierStrong
	hitTierSynergy
)

const (
	hitStopWeak   = 0.08
	hitStopStrong = 0.15
)

const hitFlashDuration = 0.30

const spriteFlashDuration = 0.16

type pendingEnemyHit struct {
	target int
	dmg    int
	evaded bool
	// noDamage is a skill that only brings its effects: no number, no flinch.
	noDamage bool
}

type pendingPlayerHit struct {
	slot int
	dmg  int
	crit bool
	weak bool // 弱点の属性で当てた
	// nonLethal hits never take the enemy below 1 HP.
	nonLethal bool
	// scan reveals the enemy's HP and weaknesses (みやぶる) when the hit
	// lands, i.e. once the caster's animation has finished.
	scan bool
}

// partyState は、戦闘中に変わる味方の状態のうち、巻き戻しで元に戻すもの(HPと
// 行動順の位置は rewindSnapshot に別に控える)。
type partyState struct {
	// PlayerMods is what raises and lowers each party member's stats now.
	PlayerMods [partySize][]StatMod
	// coverCount is how many more single-target enemy attacks on allies
	// this party member will take in their place (かばう).
	coverCount [partySize]int
	// counterTimer is the remaining counter-stance time (カウンター) and
	// counterBonus its extra damage percent.
	counterTimer [partySize]float64
	counterBonus [partySize]int
	// guardHPPercent/guardCount are 守りの祈り's threshold and remaining
	// charges on each party member.
	guardHPPercent [partySize]int
	guardCount     [partySize]int
	// sealTimer is how much longer each party member can only use たたかう
	// (金縛り).
	sealTimer [partySize]float64
	// baseMaxHP is the real max HP of the party members whose max HP an enemy
	// skill lowered (0 = not lowered); restoreMaxHP puts it back.
	baseMaxHP [partySize]int

	waitStance      [partySize]bool
	waitOrder       []int
	waitCancelOrder []int
	waitCancelHold  [partySize]float64
	deadWaitStuck   [partySize]bool

	playerPose       [partySize]int
	playerAnimTimer  [partySize]float64
	playerFlashTimer [partySize]float64
	evadeOffsetX     [partySize]float64
	readySlideX      [partySize]float64
	returnDelayTimer [partySize]float64
}

// clone は、あとで元のほうが変わっても変わらない写し。
func (p partyState) clone() partyState {
	p.waitOrder = slices.Clone(p.waitOrder)
	p.waitCancelOrder = slices.Clone(p.waitCancelOrder)
	for i := range p.PlayerMods {
		p.PlayerMods[i] = slices.Clone(p.PlayerMods[i])
	}
	return p
}

// rewindSnapshot は、巻き戻しでなかったことにする攻撃の、直前の味方。
type rewindSnapshot struct {
	valid       bool
	playerHP    [partySize]int
	playerMaxHP [partySize]int
	partyATB    [partySize]float64
	party       partyState
}

const (
	phaseATB = iota
	phasePlayerMenu
	phaseSkillMenu
	phaseTargetSelect
	phaseHealSelect
	phaseItemMenu
	phaseItemTarget
	phaseMessage
	phaseBattleEnd
)

const cmdItem = -1

const (
	cmdNormalAttack = iota
	cmdSkill
	cmdWait
	cmdFlee
)

const (
	iconSize       = 58.0 // must match timeline icon PNG width; atbIconSpacing uses it
	timelineStartX = 30.0
	// goalCenterX と trackCenterY は、行動順のゴールの絵の真ん中。アイコンもこの高さに並ぶ。
	goalCenterX  = 860.0
	trackCenterY = 57.0

	// logPanelY/H は、バトルログの帯の上端と高さ。
	logPanelY = 390.0
	logPanelH = 28.0

	// partyNameBaseX/Y is the party member's name draw position (i=0). Every
	// other status-block element is positioned relative to this point via
	// partyNamePosition(i) in battle_draw_panels.go.
	partyNameBaseX = 20.0
	partyNameBaseY = 431.0

	// statusBlockW はメニューの仲間一覧のHP・MPの幅。戦闘では右下にコマンドの
	// 枠があるので、細いbattleStatusBlockWで4人を左に詰めて並べる(4桁どうしの
	// HP・MPが入る幅)。名前の横の強化・弱体のアイコンは、全部並んでも隣の人の
	// 名前にかからない(battleStatusBlockW+battleStatusBlockGap)。
	statusBlockW         = 140.0
	battleStatusBlockW   = 112.0
	battleStatusBlockGap = 34.0
	statusBarH           = 5.0
	statusBarSlant       = 8.0
	statusHPBarY         = 44.0
	statusMPBarY         = 71.0
	// statusValueGapAboveBar is the visible gap between the HP/MP value text
	// (including its outline) and the top edge of the bar.
	statusValueGapAboveBar = 1.0
	statusValueOffsetX     = 10.0

	// statIconOffsetX/OffsetY position the per-stat up/down icons drawn to the
	// right of a party member's name (see drawPartyStatIcons in
	// battle_draw_status.go), packed with no gap between them.
	// statIconOffsetX is a single fixed offset used for every party member
	// (not measured from each member's actual name width).
	// statIconW/H は絵(assets/images/battle/stat_icons/stat_*.png)の大きさで、
	// そのまま描く。名前の文字(上下1〜15px)と真ん中の高さをそろえる。全部
	// 並べても隣の人の名前にかからない。大きくしすぎると、いちばん下の敵の
	// 足元のアイコンとくっついて見分けにくい。
	statIconOffsetX = 44.0
	statIconOffsetY = -2.0
	statIconW       = 19.0
	statIconH       = 20.0

	// statusValueFontSizeLarge/Small size the current/max numbers drawn by
	// drawStatusValue in the menu party list (menuStatusLayout). The battle
	// HUD uses the smaller battleStatus* sizes below.
	statusValueFontSizeLarge = 20.0
	statusValueFontSizeSmall = 17.0

	// partyNameFontSize sizes the player name drawn on the name plate in
	// the menu party list (and the menu's other labels that match it).
	partyNameFontSize = 20.0

	// 戦闘のステータスは、メニューより文字を小さく、バーを細くする
	// (battleStatusLayout)。
	battlePartyNameFontSize        = 17.0
	battleStatusValueFontSizeLarge = 17.0
	battleStatusValueFontSizeSmall = 15.0
	battleStatusBarH               = 4.0
	battleStatusHPBarY             = 42.0
	battleStatusMPBarY             = 69.0

	// 説明の文は、左端を仲間の名前の左端に、下端をコマンドの箱の下端にそろえる。
	descX        = partyNameBaseX
	descBottomY  = gameHeight - battleSubBottomMargin - battleCellInset
	descFontSize = 20.0
)

const (
	poseIdle   = 0
	poseReady  = 1
	poseDamage = 6
	poseDead   = 8
)

// spriteFrameW/H は味方1人が画面上で占める枠（足元の位置やタップ判定、
// ダメージ表示の基準）。スプライトはbattleSpriteScale倍で、この枠の下端・左右中央にそろえて描く。
const (
	spriteFrameW = 64
	spriteFrameH = 96

	battleSpriteScale = pixelArtScale
)

// ダメージ・回復の数字の位置と大きさ。
const (
	// damagePopBodyRatio は、数字の真ん中を絵の高さの上からどれだけの所に置くか。
	// 味方でも敵でも(絵の高さが違っても)、数字が体に重なる。
	damagePopBodyRatio = 0.45

	damagePopFontSize      = 40.0
	damagePopCritFontSize  = 48.0
	damagePopLabelFontSize = 20.0 // 「CRITICAL」と「WEAK」
	// damagePopCritLabelGapY は、会心の数字の真ん中から「CRITICAL」の真ん中まで。
	damagePopCritLabelGapY = 32.0
	// damagePopWeakLabelGapY は、会心でない数字の真ん中から「WEAK」の真ん中まで。
	damagePopWeakLabelGapY = 28.0
	// damagePopLabelStepY は、「CRITICAL」と「WEAK」が重なるときの上下の間隔。
	damagePopLabelStepY = 18.0
)

// Damage popup lifetime in seconds: fully opaque until damagePopHoldTime,
// then fading out until damagePopLifetime.
const (
	damagePopHoldTime = 0.6
	damagePopLifetime = 1.1
	// damagePopGap は、同じ相手に数字がいくつも出るとき、次の数字までの秒数。
	// damagePopReplaceFade は、次が出たときに前の数字が消えるまでの秒数。
	damagePopGap         = 0.4
	damagePopReplaceFade = 0.08
	// healPopSpeed は、回復の数字が浮かび始める速さ(1秒に動くピクセル。上がマイナス)。
	healPopSpeed = -45.0
)

const (
	poseWalk      = 11
	poseAttack    = 12
	poseReadyGlow = 13
	// poseSkill は攻撃スキルの専用アニメ（actionRowの行）を再生中。
	poseSkill = 14
	// poseHealCast は回復・補助スキルを使ったアニメ（actionRowの行）を再生中。
	poseHealCast = 18
	// poseRecv は回復・補助スキルを受けたアニメ（recvRowの行）を再生中。
	poseRecv = 19
)

// player_attack_N.png の共通アニメの行。
const (
	spriteRowIdle = iota
	spriteRowWalk
	spriteRowDamage
	spriteRowCommand
	spriteRowHealRecv
	spriteRowBuffRecv
	spriteRowAttack
)

// battleSpriteFrameDur は待機・歩きなどくり返すアニメを1コマ表示する秒数。
// 15フレーム（60TPS）ごとに次のコマへ進む。
const battleSpriteFrameDur = 15.0 / 60.0

// battleActionFrameDur は通常攻撃・スキル・回復を受けるなど、1回だけ流す
// アニメを1コマ表示する秒数（3フレーム＝20コマ/秒）。アニメの長さは
// コマ数×この秒数になり、攻撃はアニメが終わった時にダメージが出る。
const battleActionFrameDur = 3.0 / 60.0

const (
	animNormal = iota
	animSkill
)

// glowLevelRange はコマンド選択アニメで使うコマの{開始, コマ数}。
var glowLevelRange = [4][2]int{
	{0, 1},
	{1, 1},
	{1, 3},
	{1, 0}, // zero count selects from the second through last command frame
}

const (
	resSubStillWait = iota
	resSubWinWait
	resSubResultFadeIn
	resSubBarAnimate
	resSubDoneWait
)

const levelUpPauseDuration = 0.35

const (
	introStartOffsetX     = 960.0
	introStartOffsetVertY = 540.0

	// introDecay は、始まりの演出で、1秒後に残っている距離の割合。
	introDecay = 0.0000001

	introGoalWait        = 0.15
	introATBWait         = 0.2
	introHorizToVertWait = 0.01
)

const (
	gaugeMaxStage       = 5
	gaugePointsPerStage = 8
	gaugePoolMax        = gaugeMaxStage * gaugePointsPerStage
)

var gaugeStageAtkBonus = [gaugeMaxStage]int{0, 3, 5, 7, 20}

// gaugeStageColors はゲージの段階ごとの色。たまるほど青から紫、赤へと熱くなる。いっぱいの
// ときは、この5色を順に移り変わる。暗い戦闘画面で浮かないよう、彩度と明度を抑えてある。
var gaugeStageColors = [gaugeMaxStage]color.RGBA{
	{62, 104, 128, 255},
	{78, 92, 140, 255},
	{108, 78, 138, 255},
	{140, 60, 98, 255},
	{156, 48, 60, 255},
}

const (
	gaugeTriX = 15.0
	gaugeTriY = 100.0
)

const (
	gaugeImgBorder     = 2.0
	gaugeFillPerPoint  = 2.0
	gaugeDividerHeight = 2.0
)

const (
	resultPanelWidthRatio = 0.4

	resultTitleX        = 16.0
	resultTitleY        = 6.0
	resultTitleFontSize = 40.0

	// EXP and SP share one row to leave room for the party rows.
	resultExpLabelX   = 32.0
	resultExpValueX   = 90.0
	resultExpY        = 54.0
	resultExpFontSize = 22.0

	resultSpLabelX   = 250.0
	resultSpValueX   = 296.0
	resultSpY        = 54.0
	resultSpFontSize = 22.0

	resultDividerX = 12.0
	// Both divider lines sit resultDividerGapY below the bottom of the text
	// line above them (its top Y plus its font size).
	resultDividerGapY = 2.0
	resultDividerY    = resultExpY + resultExpFontSize + resultDividerGapY
	resultDividerW    = 360.0
	resultDividerH    = 1.0

	resultItemsHeaderX = 24.0
	// The items section starts resultItemsSectionGapY below where a fifth
	// party row would, so the last row's LEVEL UP! line has room.
	resultItemsSectionGapY    = 8.0
	resultItemsHeaderY        = resultRowStartY + partySize*resultRowGap + resultItemsSectionGapY
	resultItemsHeaderFontSize = 22.0

	resultItemsDividerX = 12.0
	resultItemsDividerY = resultItemsHeaderY + resultItemsHeaderFontSize + resultDividerGapY
	resultItemsDividerW = 360.0
	resultItemsDividerH = 1.0

	// Earned items are listed in two columns (left to right, then down) so
	// several of them still fit above the hint line.
	resultItemsNameX     = 24.0
	resultItemsCountX    = 184.0
	resultItemsColumnGap = 176.0
	resultItemsColumns   = 2
	resultItemsStartY    = resultItemsDividerY + 6.0
	resultItemsRowGap    = 22.0
	resultItemsFontSize  = 16.0

	// Each party row, top to bottom: name / Lv, EXP label / numbers, the
	// EXP bar, then LEVEL UP! / スキル解放！. Offsets are from the row top.
	resultRowStartY = 86.0
	resultRowGap    = 78.0

	// The bar (and the name / Lv / EXP text aligned to it) is centered in
	// the panel.
	resultBarStartX  = (float64(gameWidth)*resultPanelWidthRatio - resultBarWAbs) / 2
	resultBarWAbs    = 320.0
	resultBarH       = 8.0
	resultBarOffsetY = 44.0

	resultExpLabelOffsetX = 4.0
	// resultExpTextGapY is the space between the EXP line's bottom and the bar.
	resultExpTextGapY = 2.0

	resultLevelUpOffsetX = 4.0
	resultLevelUpOffsetY = 55.0

	resultNameFontSize        = 22.0
	resultExpCurFontSize      = 18.0
	resultExpMaxFontSize      = 16.0
	resultExpLabelFontSize    = 18.0
	resultLevelUpFontSize     = 18.0
	resultSkillUnlockFontSize = 18.0

	resultHintX        = 24.0
	resultHintYFromBtm = 24.0
	resultHintFontSize = 18.0
)

var resultBarFillColor = color.RGBA{255, 200, 130, 255}
var resultSkillUnlockColor = color.RGBA{150, 220, 255, 255}

type EnemyUnit struct {
	Name              string
	Lv                int
	HP, MaxHP         int
	PhysAtk, MagicAtk int
	Def, MagicDef     int
	Speed             float64
	Exp, SP           int
	ElementResist     [elementalTypeCount]int
	Skills            []EnemySkill
	// NoRepeatSkill (bosses) keeps the enemy from picking the same skill on
	// two turns in a row; LastSkill is what it picked last turn (1-based
	// index into Skills, 0 = normal attack).
	NoRepeatSkill bool
	LastSkill     int
	// AllyHurt is whether another living enemy has lost HP; set right before
	// pickEnemySkill.
	AllyHurt bool
	Drops    []ItemDrop
	// Mods is what raises and lowers the enemy's stats now.
	Mods []StatMod
	// CounterTimer is the remaining counter-stance time from the enemy's own
	// skill; CounterSkill is what it answers with ("" = a normal attack).
	CounterTimer float64
	CounterBonus int
	CounterSkill string
	// InvincibleTimer > 0: party attacks do nothing.
	InvincibleTimer float64
	// OnceUsed holds the names of the once-a-battle skills already used (or
	// skipped).
	OnceUsed map[string]bool
	// FirstSkill is the skill (1-based index into Skills) the balance test mode
	// makes the enemy use on its first turn; 0 = pick as usual.
	FirstSkill int
	// Scanned is set once みやぶる reveals this enemy's HP and weaknesses.
	Scanned bool
	// ScanShowTimer は、みやぶるを使った直後にHPと弱点を出しておく残り秒数。
	ScanShowTimer float64

	// Image は等倍で保存した絵。描くときの倍率はpixelArtScale。Icon と IconLarge は
	// 行動順に並べる絵。
	Image, Icon, IconLarge *ebiten.Image

	Alpha         float64
	DeathTimer    float64
	DeathPhase    int
	HitFlashTimer float64
	AttackOffsetX float64
}

type BattleScene struct {
	game *Game

	preBattlePlayerHP [partySize]int
	preBattlePlayerMP [partySize]int

	enemyType       string
	enemyNames      []string
	enemies         []EnemyUnit
	actingEnemySlot int
	bgmPath         string
	bgPath          string // 背景の画像の場所(battle_bg.go)

	battlePhase     int
	isWon           bool
	commandIndex    int
	commandTapArmed bool
	// tapArmed は、相手選びとゲームオーバーの選択肢で、1回目のタップを
	// 済ませたか(1回目は選ぶだけ、2回目で決定)。battlePhaseが変わったら
	// 戻す(tapArmPhaseは、そのとき見ていたbattlePhase)。
	tapArmed    bool
	tapArmPhase int
	skillIndex  int

	// minActorSpd/maxActorSpd are the Spd range across every actor at
	// battle start, used to scale each actor's return-position bonus.
	minActorSpd, maxActorSpd float64

	partyState

	atbGauge [partySize + maxEnemies]float64
	// waitCancelNotice は、たいきが解けた知らせをまだ出していないこと。
	waitCancelNotice bool
	waitingActor     int

	rewindActive   bool
	rewindTimer    float64
	rewindUsed     bool
	rewindSnapshot rewindSnapshot

	// talk は会話の途中で始まった戦闘のとき、勝った後に続ける会話。この
	// 戦闘からは逃げられない。それ以外の戦闘ではnil。
	talk *talkResume

	originMap   string
	originX     float64
	originY     float64
	originDir   int
	battleLog   string
	gameOverIdx int

	fleeSucceeded bool
	// autoGuardArmed/autoGuarded は、オートを始めた時点でHPに余裕があった
	// 味方(updateAutoBattleGuardで見張る)。オートが止まるとarmedはfalseに戻る。
	autoGuardArmed         bool
	autoGuarded            [partySize]bool
	expBoostActive         bool
	nextActionCTReductions [partySize]int

	activeAttacker       int
	attackPhaseTimer     float64
	hitStopTimer         float64
	enemyActionWaitTimer float64
	enemyIsActing        bool
	enemyWindupTimer     float64
	// enemyChosenSkill は構えに入った時点で決めた敵の行動。0なら通常攻撃、
	// 1以上なら Skills[enemyChosenSkill-1]。構えの最初にため音を鳴らすため、
	// 技かどうかは構えの前に決めておく。
	enemyChosenSkill int
	// enemyRepeatSkill は「もう1回この技をやる」技を使ったとき、2回目に使う
	// Skills の番号(1から)。0なら無し。enemyRepeating は2回目の最中で、
	// 2回目からはもう繰り返さない。
	enemyRepeatSkill int
	enemyRepeating   bool

	enemyHitStopTimer float64

	pendingEnemyHits         []pendingEnemyHit
	pendingEnemyHitTier      hitTier
	pendingEnemySkillName    string
	pendingEnemySkillEffects []SkillEffect
	pendingEnemyKnockback    float64
	pendingEnemyIsAll        bool
	// pendingEnemySkill は出している技そのもの(通常攻撃なら空)。金縛りや、
	// 使った敵・敵全体への効果をここから読む。
	pendingEnemySkill         EnemySkill
	enemyActionReturnPosition float64

	damagePops []DamagePop

	resultSubPhase   int
	resultAnimTimer  float64
	drawPlayerLv     [partySize]int
	drawPlayerEXP    [partySize]int
	drawPlayerMaxEXP [partySize]int

	earnedItems []EarnedItemEntry

	resultStartLevel [partySize]int

	pendingPlayerHits  []pendingPlayerHit
	pendingPlayerHits2 []pendingPlayerHit
	lastRollWasCrit    bool

	battleLogTimer float64
	deathParticles []DeathParticle

	targetIndex    int
	pendingSkill   int
	pendingSynergy bool

	itemIndex       int
	itemScroll      scrollView
	commandScroll   scrollView // コマンドの一覧(全部見えているので動かない。タップの判定に使う)
	skillScroll     scrollView // スキルの一覧のスクロール
	pendingItemID   string
	itemTargetIndex int

	skillLevelCursors [partySize][8]int
	healTargetIndex   int

	skillMenuOpenTimer float64
	skillSEAll         []SkillSoundCue // 最後に使った技の音の全部
	skillSECues        []SkillSoundCue // そのうち、まだ鳴らしていない分
	skillSEElapsed     float64

	// timelineIcons は、最後に描いた味方のアイコンの位置と大きさ。負けた後は
	// これで止めて描く。
	timelineIcons [partySize]timelineIcon

	shakeX      float64
	shakeY      float64
	shakeTimer  float64
	shakeMaxDur float64
	shakePower  float64
	shakeType   int

	partyScreenX [partySize]float64
	partyScreenY [partySize]float64

	introActive      bool
	introOffsetX     float64
	introVertOffsetY float64
	introCharOffsetX float64
	introPhase       int
	introPhaseTimer  float64

	expStartEXP [partySize]int

	levelUpPauseTimer [partySize]float64

	drawPlayerEXPF [partySize]float64

	// gaugeUnlocked is whether the gauge system (gauge, attack bonus,
	// rewind) is active this battle. It unlocks together with the gauge
	// tutorial, i.e. once boss 1 has been defeated.
	gaugeUnlocked       bool
	gaugeStage          int
	gaugePoint          int
	gaugeColorAnimTimer float64

	// forceCrit makes the next rollDamage a guaranteed critical hit.
	forceCrit bool
	// pendingDrain* describe the MP drain (ドレインアックス) of the player
	// attack whose hits are pending; pendingDrainPercent 0 means none.
	pendingDrainActor   int
	pendingDrainPercent int
	pendingDrainMax     int

	// debugStatIconTest tracks whether applyDebugCheats' Shift+B test
	// buffs/debuffs are currently applied, so pressing it again clears them.
	debugStatIconTest bool

	lastCommandIndex [partySize]int
	lastSkillIndex   [partySize]int
	lastSkillLevel   [partySize][8]int
	lastEnemyTarget  [partySize]int
	lastHealTarget   [partySize]int
	lastItemTarget   [partySize]int
	lastItemIndex    [partySize]int

	attackAnimType int
	skillGlowLevel int

	// actionRow/actionFrames はposeSkill・poseHealCastで再生する行とコマ数。
	actionRow    [partySize]int
	actionFrames [partySize]int
	// recvRow/recvTimer はposeRecvで再生する行と、終わるまでの残り秒数。
	recvRow   [partySize]int
	recvTimer [partySize]float64

	healingAnimTimer [partySize]float64
	healingCaster    int

	tutorialActive bool
	tutorialKind   int
	tutorialPage   int

	// balance はお試しモード(balance_mode.go)の記録係。ふつうの戦闘ではnil。
	balance *balanceRun
}

// timelineIcon は、行動順に並べるアイコン1つの枠の左上と大きさ。largeなら大きい絵。
type timelineIcon struct {
	x, y, size float64
	large      bool
}

type DamagePop struct {
	Value  int
	X      float64
	Y      float64
	Vy     float64
	Timer  float64
	IsHeal bool
	IsMP   bool // MP recovery; drawn blue, combined with IsHeal for motion
	IsCrit bool
	IsWeak bool // 敵の弱点に当たった。数字の上に「WEAK」と出す
	IsMiss bool
	// Label, when set, is drawn instead of the number (e.g. "無敵").
	Label string
	// SlideX は、数字を出した相手が今どれだけ前に出ているか。描くときにXへ足す。
	// 同じ相手の数字かどうかも、これで見分ける。
	SlideX *float64
	// ReplacedAt は、同じ場所に次の数字が出て、この数字が消え始めるときのTimer。
	// 0なら次の数字はない。
	ReplacedAt float64
}

type DeathParticle struct {
	X, Y   float64
	Vx, Vy float64
	Life   float64
	Size   float64
}

func resolveEnemyStats(name string) EnemyStats {
	for _, enemy := range EnemyDatabase {
		if enemy.Name == name {
			return enemy
		}
	}
	return EnemyDatabase[rand.Intn(len(EnemyDatabase))]
}

func newEnemyUnit(evType string, chosen EnemyStats) EnemyUnit {
	images := battlerImagePaths(evType, chosen.Name)
	return EnemyUnit{
		Name:          chosen.Name,
		Lv:            chosen.Lv,
		HP:            chosen.HP,
		MaxHP:         chosen.HP,
		PhysAtk:       chosen.PhysAtk,
		MagicAtk:      chosen.MagicAtk,
		Def:           chosen.PhysDef,
		MagicDef:      chosen.MagicDef,
		Speed:         float64(chosen.Spd),
		Exp:           chosen.Exp,
		SP:            chosen.SP,
		ElementResist: chosen.ElementResist,
		Skills:        enemySkillList(chosen.Skills),
		NoRepeatSkill: strings.HasPrefix(evType, "boss_"),
		Drops:         chosen.Drops,
		Image:         gameImages.get(images[0]),
		Icon:          gameImages.get(images[1]),
		IconLarge:     gameImages.get(images[2]),
		Alpha:         1.0,
	}
}

func NewBattleScene(game *Game, originMap string, originX, originY float64, originDir int, evType string, enemyNames []string) *BattleScene {
	isBoss := strings.HasPrefix(evType, "boss_")

	var enemies []EnemyUnit
	if isBoss {
		var chosen EnemyStats
		if bossData, exists := BossDatabase[evType]; exists {
			chosen = bossData
		} else {
			chosen = EnemyStats{Name: "未知の強敵", Lv: 10, Exp: 100, HP: 200, PhysAtk: 18, MagicAtk: 14, PhysDef: 10, MagicDef: 10, Spd: 20, SP: 100}
		}
		enemies = []EnemyUnit{newEnemyUnit(evType, chosen)}
	} else {
		if len(enemyNames) == 0 {
			enemyNames = []string{EnemyDatabase[rand.Intn(len(EnemyDatabase))].Name}
		}
		if len(enemyNames) > maxEnemies {
			enemyNames = enemyNames[:maxEnemies]
		}
		enemies = make([]EnemyUnit, len(enemyNames))
		for i, name := range enemyNames {
			enemies[i] = newEnemyUnit(evType, resolveEnemyStats(name))
		}
	}

	s := &BattleScene{
		game: game,

		enemyType:      evType,
		enemyNames:     enemyNames,
		enemies:        enemies,
		battlePhase:    phaseATB,
		waitingActor:   -1,
		activeAttacker: -1,
		originMap:      originMap,
		originX:        originX,
		originY:        originY,
		originDir:      originDir,
		bgPath:         battleBgPath(originMap, evType),

		introActive:      true,
		introOffsetX:     introStartOffsetX,
		introVertOffsetY: introStartOffsetVertY,
		introCharOffsetX: introStartOffsetX,

		gaugeUnlocked: gaugeSystemUnlocked(game),
		healingCaster: -1,

		tutorialKind: nextBattleTutorialKind(game),
	}
	s.tutorialActive = s.tutorialKind != battleTutorialKindNone
	switch s.tutorialKind {
	case battleTutorialKindBasics:
		game.SeenBattleTutorial = true
	case battleTutorialKindGauge:
		game.SeenGaugeTutorial = true
	}

	s.preBattlePlayerHP, s.preBattlePlayerMP = game.PlayerHP, game.PlayerMP

	s.initTimelinePositions()

	if evType == lastBossEventType {
		s.bgmPath = bgmBattleLastBoss
	} else if isBoss {
		s.bgmPath = bgmBattleBoss
	} else {
		s.bgmPath = bgmBattleNormal
	}

	return s
}

// desiredBGM plays the battle BGM with a hard cut the instant the screen
// finishes fading to black. Cutting straight in without a fade-in better
// matches the tension of the encounter and the excitement of a boss fight.
func (s *BattleScene) desiredBGM(float64) (string, float64) {
	return s.bgmPath, 0
}
