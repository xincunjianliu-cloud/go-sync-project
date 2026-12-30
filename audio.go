package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	bgmTitle          = "assets/bgm/title.mp3"
	bgmField1         = "assets/bgm/field1.mp3"
	bgmField2         = "assets/bgm/field2.mp3"
	bgmField3         = "assets/bgm/field3.mp3"
	bgmField4         = "assets/bgm/field4.mp3"
	bgmBattleNormal   = "assets/bgm/battle_normal.mp3"
	bgmBattleBoss     = "assets/bgm/battle_boss.mp3"
	bgmBattleLastBoss = "assets/bgm/battle_lastboss.mp3"
	bgmVictoryIntro   = "assets/bgm/victory_intro.mp3"
	bgmVictoryLoop    = "assets/bgm/victory_loop.mp3"
	bgmEnding         = "assets/bgm/ending.mp3"
	bgmGameOver       = "assets/bgm/gameover.mp3" // 全滅したとき
	bgmTalkPeaceful   = "assets/bgm/talk_peaceful.mp3"
	bgmTalkTense      = "assets/bgm/talk_tense.mp3"
	bgmTalkScary      = "assets/bgm/talk_scary.mp3"
	bgmTalkSad        = "assets/bgm/talk_sad.mp3"
)

// bgmByKey はマップ側(.tmjのbgmプロパティ)や会話データ側(PLAY_BGM_<キー>)から
// 曲を指定する際に使う、キー文字列→実ファイルパスの対応表。
// 実データの差し替え時はこのファイルパスだけ書き換えればよく、
// マップ・会話データ側は曲名キーを変更する必要がない。
var bgmByKey = map[string]string{
	"title":           bgmTitle,
	"field1":          bgmField1,
	"field2":          bgmField2,
	"field3":          bgmField3,
	"field4":          bgmField4,
	"battle_normal":   bgmBattleNormal,
	"battle_boss":     bgmBattleBoss,
	"battle_lastboss": bgmBattleLastBoss,
	"ending":          bgmEnding,
	"talk_peaceful":   bgmTalkPeaceful,
	"talk_tense":      bgmTalkTense,
	"talk_scary":      bgmTalkScary,
	"talk_sad":        bgmTalkSad,
}

// seByKey は再生対象にする効果音だけを登録する。実音の差し替えは
// 対応するファイルを入れ替えるだけでよい。
var seByKey = map[string]string{
	"decide":          "assets/se/se_decide.mp3",
	"cancel":          "assets/se/se_cancel.mp3",
	"cursor":          "assets/se/se_cursor.mp3",
	"error":           "assets/se/se_error.mp3",
	"menu_open":       "assets/se/se_menu_open.mp3",
	"menu_close":      "assets/se/se_menu_close.mp3",
	"dash":            "assets/se/se_dash.mp3",
	"treasure_open":   "assets/se/se_treasure_open.mp3",
	"item_get":        "assets/se/se_item_get.mp3",
	"encounter":       "assets/se/se_encounter.mp3",
	"action_start":    "assets/se/se_action_start.mp3",
	"critical":        "assets/se/se_critical.mp3",
	"item_use":        "assets/se/se_item_use.mp3",
	"enemy_defeated":  "assets/se/se_enemy_defeated.mp3",
	"level_up":        "assets/se/se_level_up.mp3",
	"wall_disappear":  "assets/se/se_wall_disappear.mp3",
	"map_move":        "assets/se/se_map_move.mp3",
	"switch":          "assets/se/se_switch.mp3",
	"log_open":        "assets/se/se_log_open.mp3",
	"dialogue_end":    "assets/se/se_dialogue_end.mp3",
	"skill_level_up":  "assets/se/se_skill_level_up.mp3",
	"skill_level_2":   "assets/se/se_skill_level_2.mp3",
	"skill_level_3":   "assets/se/se_skill_level_3.mp3",
	"rewind":          "assets/se/se_rewind.mp3",
	"game_start":      "assets/se/se_game_start.mp3",
	"menu_heal":       "assets/se/se_menu_heal.mp3",
	"skill_dash":      "assets/se/se_skill_dash.mp3",
	"skill_charge":    "assets/se/se_skill_charge.mp3",
	"skill_blast":     "assets/se/se_skill_blast.mp3",
	"skill_air":       "assets/se/se_skill_air.mp3",
	"skill_fire":      "assets/se/se_skill_fire.mp3",
	"skill_rising":    "assets/se/se_skill_rising.mp3",
	"skill_strings":   "assets/se/se_skill_heal_strings.mp3",
	"skill_high":      "assets/se/se_skill_high_notes.mp3",
	"skill_machine":   "assets/se/se_skill_machine.mp3",
	"skill_staff":     "assets/se/se_skill_staff.mp3",
	"skill_slash":     "assets/se/se_skill_slash.mp3",
	"skill_slash_2":   "assets/se/se_skill_slash_sweep.mp3",
	"skill_slash_3":   "assets/se/se_skill_slash_impact.mp3",
	"skill_ice":       "assets/se/se_skill_ice_crack.mp3",
	"skill_glass":     "assets/se/se_skill_glass_release.mp3",
	"skill_sharp_tom": "assets/se/se_skill_sharp_tom.mp3",
	"skill_electric":  "assets/se/se_skill_electric.mp3",
	"skill_wind":      "assets/se/se_skill_wind.mp3",
	"skill_fire_puff": "assets/se/se_skill_fire_puff.mp3",
	"skill_heal":      "assets/se/se_skill_heal.mp3",
	"title_call":      "assets/se/se_title_call.mp3", // 章のタイトルコール
	"attack_hit":      "assets/se/se_attack_hit.mp3", // カウンター・合体攻撃が敵に当たった
	"party_hit":       "assets/se/se_party_hit.mp3",  // 敵の攻撃が味方に当たった
	"guard":           "assets/se/se_guard.mp3",      // ガードで耐えた
	"party_down":      "assets/se/se_party_down.mp3", // 味方が倒れた
	"save_done":       "assets/se/se_save_done.mp3",  // セーブが終わった
	"evade":           "assets/se/se_evade.mp3",      // 敵の攻撃をよけた
	"debuff":          "assets/se/se_debuff.mp3",     // 味方に弱体がかかった
}

// titleSEKeys はタイトル画面で使う効果音。最初の操作から鳴るよう、先に用意する。
var titleSEKeys = []string{"cursor", "decide", "game_start", "menu_open", "cancel", "error"}

// allSEPaths は全部の効果音のファイルを、先に使う順で返す。
func allSEPaths() []string {
	var paths []string
	for _, key := range titleSEKeys {
		paths = append(paths, seByKey[key])
	}
	for key, path := range seByKey {
		if !slices.Contains(titleSEKeys, key) {
			paths = append(paths, path)
		}
	}
	return paths
}

// soundOutput は音を実際に鳴らす所。Web版はブラウザに任せ(sound_js.go)、PC版は
// Ebitengineで鳴らす(sound_native.go)。音はファイルの場所(path)で呼び、曲(music)は
// 同時に1つだけ流せる。decodeとforgetは裏のgoroutineからも呼ぶ。
type soundOutput interface {
	// decode はmp3をほどいて鳴らせるように取っておき、使うメモリの大きさを返す。
	// 流しながらほどくと、非力なスマホでは間に合わずに途切れるので、先に全部ほどく。
	decode(path string, mp3 []byte) (size int, err error)
	// forget はほどいた音を手放す(流している曲は、最後まで流れる)。
	forget(path string)

	playEffect(path string, times int)
	setEffectVolume(volume float64)

	// startMusic は曲を流す。introが空でなければ、それを1回だけ流してからpathへ続ける。
	startMusic(intro, path string, loop bool, volume float64)
	stopMusic()
	pauseMusic()
	resumeMusic()
	setMusicVolume(volume float64)
	musicPlaying() bool
	musicPosition() (position, length time.Duration)
}

// bgmRequest は流したい曲。pathが空なら何も無い。
type bgmRequest struct {
	intro  string // 先に1回だけ流す出だし(無ければ空)
	path   string
	fadeIn float64 // 何秒かけて音を上げるか
}

func (r bgmRequest) uses(path string) bool { return path == r.path || path == r.intro }

// bgmFade は、流している曲の音量を少しずつ変えている途中か。
type bgmFade int

const (
	bgmSteady bgmFade = iota
	bgmFadingIn
	bgmFadingOut
)

type AudioManager struct {
	out soundOutput

	volume       float64 // BGMの音量
	seVolume     float64
	masterVolume float64

	// seStarted はこのフレームで鳴らし始めた効果音。
	seStarted []string

	// playing は流している曲、level はその今の音量、fadeSpeed は1秒あたりに変える音量。
	playing   bgmRequest
	level     float64
	fade      bgmFade
	fadeSpeed float64
	// next は今の曲が消えた後に流す曲。
	next bgmRequest
	// pending はデコードが終わり次第流す曲。待てるのは1つだけで、後から頼んだものが
	// 優先される。
	pending bgmRequest

	// decoded(ほどき終わった音の、メモリ上の大きさ)・loading・failedは、裏の
	// デコードとメインゴルーチンの両方から触るのでmuで守る。
	mu      sync.Mutex
	decoded map[string]int
	loading map[string]bool
	// failed は用意できなかった曲・効果音と、次に取り直してよい時刻。
	// 中身が壊れているなど、取り直しても同じものはゼロ値。
	failed map[string]time.Time

	// bgmLRU は最近再生(または先読み)したBGMのパス(古い順)。合計が
	// maxCachedBGMBytesを超えたら、古い曲から手放す。
	bgmLRU []string
	// pinnedBGM は容量を超えても手放さない曲(今いるマップのロード地点でそろえた曲)。
	// 手放すのはそれ以外(先読みした隣のマップの曲や会話の曲など)から。
	pinnedBGM []string
}

// maxCachedBGMBytes は、ほどいたまま取っておくBGMの合計の上限。1分あたりPC版で約10MB、
// Web版で約22MBになる。曲数ではなく容量で決めるのは、曲の長さがまちまちでも、スマホの
// メモリ使用量を一定に抑えるため。
const maxCachedBGMBytes = 64 << 20

// minCachedBGM は容量を超えていても残しておく直近の曲数（イントロ＋ループの
// ように、2曲を続けて使う場合に備える）。
const minCachedBGM = 2

// soundRetryWait は、通信の失敗で用意できなかった曲・効果音を、次に鳴らすときに
// 取り直してよくなるまでの時間。電波が切れている間、鳴らすたびに待たされるのを防ぐ。
const soundRetryWait = 10 * time.Second

var (
	errSoundEmpty = errors.New("中身の無い音")
	errSoundFetch = errors.New("音を取得できない")
)

func NewAudioManager(out soundOutput) *AudioManager {
	return &AudioManager{
		out:          out,
		volume:       defaultBGMVolume,
		seVolume:     defaultSEVolume,
		masterVolume: defaultMasterVolume,
		decoded:      map[string]int{},
		loading:      map[string]bool{},
		failed:       map[string]time.Time{},
	}
}

// ---- 音の準備 ----

// Prewarm は曲・効果音を、mp3の取得の優先度prioで、裏で鳴らせるようにしておく。
// もうできているものは何もしない。低い優先度で先読み中のものを高い優先度で頼み直すと、
// 取得の順番が繰り上がる。通信の失敗で用意できなかったものは、時間をおいて取り直す。
func (a *AudioManager) Prewarm(prio int, paths ...string) {
	if a == nil {
		return
	}
	for _, p := range paths {
		a.prepare(p, prio)
	}
}

func (a *AudioManager) prepare(path string, prio int) {
	if path == "" {
		return
	}
	// BGMはここで必ず容量上限の管理対象に入れる(頼んだ後に流すのをやめた曲が、
	// 数えられないままメモリに残らないように)。
	a.touchBGM(path)
	a.mu.Lock()
	if retryAt, failed := a.failed[path]; failed && !retryAt.IsZero() && time.Now().After(retryAt) {
		delete(a.failed, path)
	}
	settled, loading := a.settledLocked(path), a.loading[path]
	if !settled {
		a.loading[path] = true
	}
	a.mu.Unlock()
	switch {
	case settled:
	case loading:
		// まだ取得待ちなら順番だけ繰り上げる(取得済みなら何も起きない)。
		assetStore.request(path, prio)
	default:
		go func() {
			size, err := a.decode(path, prio)
			a.store(path, size, err)
		}()
	}
}

// decode はmp3を取得してほどく。mp3のバイト列は、終わったら手放す（また必要に
// なったら取得し直す。その場合もブラウザのキャッシュから返ることが多い）。
func (a *AudioManager) decode(path string, prio int) (int, error) {
	data, err := assetStore.getAt(path, prio)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", errSoundFetch, err)
	}
	defer assetStore.release(path)
	if len(data) == 0 {
		return 0, errSoundEmpty
	}
	size, err := a.out.decode(path, data)
	if err == nil && size == 0 {
		err = errSoundEmpty
	}
	return size, err
}

// store はデコードの結果を記録する。壊れた音を鳴らすたびにほどき直さないよう、失敗も
// 記録しておく。
func (a *AudioManager) store(path string, size int, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.loading, path)
	switch {
	case err == nil:
		a.decoded[path] = size
	case errors.Is(err, errSoundFetch):
		a.failed[path] = time.Now().Add(soundRetryWait)
	default:
		a.failed[path] = time.Time{}
	}
}

// PrefetchBGM は曲のmp3を取得だけしておく(ほどかない)。圧縮されたmp3はずっと小さい
// ので、使うかもしれない曲を手元に置いてもメモリをあまり使わない。
func (a *AudioManager) PrefetchBGM(paths ...string) {
	if a == nil {
		return
	}
	for _, p := range paths {
		if p != "" && !a.settled(p) {
			assetStore.request(p, prioAudioPrefetch)
		}
	}
}

// ready はpathの音が鳴らせるかを返す。
func (a *AudioManager) ready(path string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.decoded[path] > 0
}

// settled はpathの準備が終わっている(成功・失敗どちらでも)かを返す。
func (a *AudioManager) settled(path string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settledLocked(path)
}

func (a *AudioManager) settledLocked(path string) bool {
	_, failed := a.failed[path]
	return failed || a.decoded[path] > 0
}

// touchBGM はBGMの使用順を更新し、容量の上限を超えた古い曲を手放す。
// メインゴルーチン専用。
func (a *AudioManager) touchBGM(path string) {
	if !strings.HasPrefix(path, "assets/bgm/") {
		return
	}
	a.bgmLRU = slices.DeleteFunc(a.bgmLRU, func(p string) bool { return p == path })
	a.bgmLRU = append(a.bgmLRU, path)
	a.enforceBGMCacheLimit()
}

// enforceBGMCacheLimit は、ほどいたBGMの合計がmaxCachedBGMBytesを超えていれば、古い
// 曲から手放す。直近minCachedBGM曲と、ロード地点で固定した曲、使っている最中の曲
// (手放しても、流し終わるまでメモリは空かない)、デコード中の曲は残す。
// デコードは裏で終わるので、Updateからも毎フレーム呼ぶ。
func (a *AudioManager) enforceBGMCacheLimit() {
	a.mu.Lock()
	defer a.mu.Unlock()
	total := 0
	for _, p := range a.bgmLRU {
		total += a.decoded[p]
	}
	for i := 0; total > maxCachedBGMBytes && i < len(a.bgmLRU)-minCachedBGM; {
		p := a.bgmLRU[i]
		if a.loading[p] || a.isBGMInUse(p) || slices.Contains(a.pinnedBGM, p) {
			i++
			continue
		}
		total -= a.decoded[p]
		delete(a.decoded, p)
		a.out.forget(p)
		a.bgmLRU = slices.Delete(a.bgmLRU, i, i+1)
	}
}

// isBGMInUse は、流しているか、これから流すと決まっている曲かを返す。
func (a *AudioManager) isBGMInUse(path string) bool {
	return a.playing.uses(path) || a.pending.uses(path) || a.next.uses(path)
}

// PinBGM はpathsを、容量を超えても手放さない曲にする(前に固定していた曲の固定は
// やめる)。ロード地点で、そのマップで遊び終えるまでに使う曲を固定し、ロード地点
// 以外の切り替え(戦闘の開始など)で待ちが出ないようにする。
func (a *AudioManager) PinBGM(paths []string) {
	if a != nil {
		a.pinnedBGM = paths
	}
}

// ---- 曲 ----

// PlayBGM はpathをループ再生する(fadeIn>0ならその秒数かけてフェードイン)。
// まだ用意できていなければ裏でほどき、終わり次第Updateから流す(その間は無音)。
func (a *AudioManager) PlayBGM(path string, fadeIn float64) {
	if a == nil || a.keepPlaying(path, fadeIn) || a.pending.path == path {
		return
	}
	a.play(bgmRequest{path: path, fadeIn: fadeIn})
}

// PlayBGMWithIntro はintroPathを1回流し、続けてloopPathを繰り返す。
func (a *AudioManager) PlayBGMWithIntro(introPath, loopPath string) {
	if a == nil {
		return
	}
	a.play(bgmRequest{intro: introPath, path: loopPath})
}

func (a *AudioManager) play(req bgmRequest) {
	a.StopBGM()
	a.Prewarm(prioUrgent, req.intro, req.path)
	a.pending = req
	a.startPending()
}

// startPending は、待っている曲の準備ができていれば流す。
func (a *AudioManager) startPending() {
	req := a.pending
	if req.path == "" || !a.settled(req.path) || req.intro != "" && !a.settled(req.intro) {
		return
	}
	a.pending = bgmRequest{}
	if !a.ready(req.path) {
		return // 用意できなかった曲は、黙って流さない
	}
	if !a.ready(req.intro) {
		req.intro = ""
	}
	a.touchBGM(req.path)
	a.playing = req
	a.level = a.effectiveBGMVolume()
	if req.fadeIn > 0 {
		a.level = 0
		a.startFadeIn(req.fadeIn)
	}
	a.out.startMusic(req.intro, req.path, req.path != bgmEnding, a.level)
}

// IsLoading は次に鳴らすBGMのデコード待ちがあるかを返す。Game側は
// シーン切り替えの暗転中にこれを見て、曲の準備ができるまでLoading表示で
// 待つ(画面が明けてから遅れて曲が鳴り始める、を防ぐ)。
func (a *AudioManager) IsLoading() bool {
	return a != nil && (a.pending.path != "" || a.next.path != "" && !a.settled(a.next.path))
}

// IsSwitching は前の曲をフェードアウトして次の曲へ切り替えている途中かを返す。
func (a *AudioManager) IsSwitching() bool {
	return a != nil && (a.pending.path != "" || a.next.path != "")
}

// BGMPlaybackInfo は、pathの曲が流れていれば、再生位置と長さを返す。
func (a *AudioManager) BGMPlaybackInfo(path string) (position, length time.Duration, ok bool) {
	if a == nil || !a.isPlayingBGM(path) {
		return 0, 0, false
	}
	position, length = a.out.musicPosition()
	return position, length, true
}

// isPlayingBGM はpathが今流れている曲かを返す(フェードアウト中も含む)。
func (a *AudioManager) isPlayingBGM(path string) bool {
	return a.playing.path == path && a.bgmSounding()
}

// bgmSounding は曲が流れているかを返す(一時停止中や、流れ終わった後はfalse)。
func (a *AudioManager) bgmSounding() bool {
	return a.playing.path != "" && a.out.musicPlaying()
}

// keepPlaying はpathが今流れている曲なら、頭に戻さず流し続けてtrueを返す。
// 消えていく途中だったら取りやめて、fadeIn秒の速さで元の音量へ戻す。
func (a *AudioManager) keepPlaying(path string, fadeIn float64) bool {
	if !a.isPlayingBGM(path) {
		return false
	}
	if a.fade == bgmFadingOut {
		a.next = bgmRequest{}
		a.startFadeIn(fadeIn)
	}
	return true
}

// startFadeIn は流れている曲を、今の音量から設定の音量まで上げていく
// (無音からならduration秒。0以下ならすぐに上げる)。
func (a *AudioManager) startFadeIn(duration float64) {
	if duration <= 0 {
		a.fade = bgmSteady
		a.setBGMLevel(a.effectiveBGMVolume())
		return
	}
	a.fade = bgmFadingIn
	a.fadeSpeed = a.effectiveBGMVolume() / duration
}

func (a *AudioManager) startFadeOut(duration float64) {
	a.fade = bgmFadingOut
	a.fadeSpeed = a.level / duration
}

func (a *AudioManager) setBGMLevel(level float64) {
	a.level = level
	a.out.setMusicVolume(level)
}

// FadeOutThenPlay は現在のBGMを fadeOutDuration 秒かけてフェードアウトし、
// 完全に無音になった瞬間に次の曲を再生する。シーン遷移の画面フェードと
// 同じ長さを fadeOutDuration に渡せば、画面が暗転しきるタイミングと
// 曲が切り替わるタイミングが自然に一致する(両方とも毎フレーム同じdtで
// 減っていくため)。次の曲は fadeInDuration 秒かけてフェードインする
// (0なら最初から設定の音量で鳴らす)。
func (a *AudioManager) FadeOutThenPlay(nextPath string, fadeOutDuration, fadeInDuration float64) {
	if a == nil {
		return
	}
	// フェードアウトしている間に次の曲のデコードを進めておく。
	a.Prewarm(prioUrgent, nextPath)
	if a.pending.path == nextPath || a.keepPlaying(nextPath, fadeInDuration) {
		return
	}
	if fadeOutDuration <= 0 || !a.bgmSounding() {
		a.PlayBGM(nextPath, fadeInDuration)
		return
	}
	a.next = bgmRequest{path: nextPath, fadeIn: fadeInDuration}
	a.startFadeOut(fadeOutDuration)
}

// FadeOutBGM は現在のBGMを duration 秒かけてフェードアウトし、無音になったら
// 停止する(次の曲は再生しない)。
func (a *AudioManager) FadeOutBGM(duration float64) {
	if a == nil {
		return
	}
	a.pending, a.next = bgmRequest{}, bgmRequest{}
	a.fade = bgmSteady
	if a.bgmSounding() {
		a.startFadeOut(duration)
	}
}

// StopBGM は曲をすぐに止める。流す予定だった曲も取りやめる。
func (a *AudioManager) StopBGM() {
	if a == nil {
		return
	}
	if a.playing.path != "" {
		a.out.stopMusic()
	}
	a.playing, a.pending, a.next = bgmRequest{}, bgmRequest{}, bgmRequest{}
	a.fade = bgmSteady
}

func (a *AudioManager) PauseBGM() {
	if a != nil && a.bgmSounding() {
		a.out.pauseMusic()
	}
}

func (a *AudioManager) ResumeBGM() {
	if a != nil && a.playing.path != "" && !a.bgmSounding() {
		a.out.resumeMusic()
	}
}

// ---- 音量 ----

// effectiveBGMVolume はBGMスライダーと全体音量スライダーを掛け合わせた、
// 実際に鳴らす音量。
func (a *AudioManager) effectiveBGMVolume() float64 { return a.volume * a.masterVolume }

// effectiveSEVolume は効果音の、実際に鳴らす音量。
func (a *AudioManager) effectiveSEVolume() float64 { return a.seVolume * a.masterVolume }

func (a *AudioManager) SetVolume(v float64) {
	if a == nil {
		return
	}
	a.volume = clampVolume(v)
	a.applyBGMVolume()
}

func (a *AudioManager) SetSEVolume(v float64) {
	if a == nil {
		return
	}
	a.seVolume = clampVolume(v)
	a.applySEVolume()
}

// SetMasterVolume はゲーム全体の音量を設定する。BGM/SEそれぞれのスライダー値に
// 掛け合わされる形で最終的な再生音量が決まる。
func (a *AudioManager) SetMasterVolume(v float64) {
	if a == nil {
		return
	}
	a.masterVolume = clampVolume(v)
	a.applyBGMVolume()
	a.applySEVolume()
}

// applyBGMVolume は流れている曲を設定の音量にする。消えていく途中の曲は
// そのまま消す(音量を戻すと、いったん大きく鳴ってしまう)。
func (a *AudioManager) applyBGMVolume() {
	if a.playing.path != "" && a.fade != bgmFadingOut {
		a.fade = bgmSteady
		a.setBGMLevel(a.effectiveBGMVolume())
	}
}

func (a *AudioManager) applySEVolume() { a.out.setEffectVolume(a.effectiveSEVolume()) }

func clampVolume(v float64) float64 {
	return max(0, min(v, 1))
}

// ---- 効果音 ----

// PlaySEByKey はseByKeyに登録した効果音を1回鳴らす。未登録のキーは何もしない。
func (a *AudioManager) PlaySEByKey(key string) {
	a.playSE(seByKey[key], 1)
}

// PlaySEByKeyRepeated は効果音をtimes回続けて鳴らす。
func (a *AudioManager) PlaySEByKeyRepeated(key string, times int) {
	a.playSE(seByKey[key], times)
}

// playSE はpathの効果音を鳴らす。用意できなかった音は、警告せずに黙って鳴らさない。
func (a *AudioManager) playSE(path string, times int) {
	if a == nil || path == "" || times <= 0 || a.effectiveSEVolume() <= 0 {
		return
	}
	if !a.ready(path) {
		// まだほどけていない音をその場で待つと画面が固まる。今回は鳴らさずに準備だけ
		// 始める(ロード地点で全部そろえるので、起きるのはタイトル画面が出た直後だけ)。
		a.prepare(path, prioSoon)
		return
	}
	if a.claimSE(path) {
		a.out.playEffect(path, times)
	}
}

// claimSE は、このフレームでpathの効果音を鳴らしてよいかを返す。同じフレームに
// 同じ音を何回頼まれても、鳴らすのは1回だけ。4人同時のレベルアップのように、
// まったく同じ音が重なると、人数分だけ大きくなって音が割れるため。
func (a *AudioManager) claimSE(path string) bool {
	if slices.Contains(a.seStarted, path) {
		return false
	}
	a.seStarted = append(a.seStarted, path)
	return true
}

// Update は毎フレーム呼ぶ。待っていた曲を流し、音量を少しずつ変える。
func (a *AudioManager) Update(dt float64) {
	if a == nil {
		return
	}
	a.seStarted = a.seStarted[:0]
	a.startPending()
	a.enforceBGMCacheLimit()
	switch a.fade {
	case bgmFadingIn:
		target := a.effectiveBGMVolume()
		level := a.level + a.fadeSpeed*dt
		if level >= target {
			level = target
			a.fade = bgmSteady
		}
		a.setBGMLevel(level)
	case bgmFadingOut:
		if level := a.level - a.fadeSpeed*dt; level > 0 {
			a.setBGMLevel(level)
			return
		}
		next := a.next
		a.StopBGM()
		if next.path != "" {
			a.PlayBGM(next.path, next.fadeIn)
		}
	}
}
