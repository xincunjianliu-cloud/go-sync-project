package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
)

const sampleRate = 44100

// bgmBufferSize はBGM再生バッファの長さ。スマホ(特にCPUが遅い端末)ではデフォルトの
// バッファが短く、mp3デコードが間に合わずノイズ(音割れ・ブツブツ音)が発生するため、
// BGMのようにレイテンシを気にしない用途では長めに確保して耐性を持たせる。
const bgmBufferSize = 500 * time.Millisecond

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

type AudioManager struct {
	context *audio.Context

	bgmPlayer *audio.Player
	bgmName   string
	volume    float64

	seVolume     float64
	masterVolume float64
	sePlayers    []*audio.Player
	// seStarted はこのフレームで鳴らし始めた効果音。
	seStarted []string

	waitingLoopSwitch bool
	pendingLoopPath   string
	fadeInActive      bool
	fadeInTarget      float64
	fadeInSpeed       float64

	fadeOutActive     bool
	fadeOutSpeed      float64
	fadeOutNextPath   string
	fadeOutNextFadeIn float64
	// pcmCache/pcmLoading/pcmFailedはバックグラウンドのデコードgoroutineと
	// メインゴルーチンの両方から触るためpcmMuで保護する。
	pcmMu      sync.Mutex
	pcmCache   map[string][]byte
	pcmLoading map[string]bool
	// pcmFailed は用意できなかった曲・効果音と、次に取り直してよい時刻。
	// 中身が壊れているなど、取り直しても同じものはゼロ値。
	pcmFailed map[string]time.Time
	// bgmLRU は最近再生(または先読み)したBGMのパス(古い順)。BGMのPCMは
	// 1曲あたり数十MBになるため、合計がmaxCachedBGMBytesを超えたら古い曲から
	// キャッシュを外す。
	bgmLRU []string
	// pinnedBGM は容量を超えてもキャッシュから外さない曲(今いるマップの
	// ロード地点でそろえた曲)。外すのはそれ以外(先読みした隣のマップの曲や
	// 会話の曲など)から。
	pinnedBGM map[string]bool

	// pendingStart は再生したいBGMのデコード待ち中に、デコード完了後に
	// 実行する再生開始処理。pendingPathsが全てデコード済み(または失敗)に
	// なった時点でUpdateから呼ばれる。pendingBGMはその待機中の曲名。
	pendingStart func()
	pendingPaths []string
	pendingBGM   string
}

// maxCachedBGMBytes はPCMをメモリに保持しておくBGMの合計サイズの上限。
// PCMは44.1kHz・16bitステレオで1分あたり約10MBになる。曲数ではなく容量で
// 決めるのは、曲の長さがまちまちでも、スマホのメモリ使用量を一定に抑えるため。
const maxCachedBGMBytes = 96 << 20

// minCachedBGM は容量を超えていても残しておく直近の曲数（イントロ＋ループの
// ように、2曲を続けて使う場合に備える）。
const minCachedBGM = 2

// pcmRetryWait は、通信の失敗で用意できなかった曲・効果音を、次に鳴らすときに
// 取り直してよくなるまでの時間。電波が切れている間、鳴らすたびに待たされるのを防ぐ。
const pcmRetryWait = 10 * time.Second

var (
	errPCMFailed = errors.New("pcm decode failed")
	errPCMFetch  = errors.New("pcm fetch failed")
)

func NewAudioManager() *AudioManager {
	return &AudioManager{
		context:      audio.NewContext(sampleRate),
		volume:       defaultBGMVolume,
		seVolume:     defaultSEVolume,
		masterVolume: defaultMasterVolume,
		pcmCache:     make(map[string][]byte),
		pcmLoading:   make(map[string]bool),
		pcmFailed:    make(map[string]time.Time),
	}
}

// effectiveBGMVolume はBGMスライダーと全体音量スライダーを掛け合わせた、
// 実際にプレイヤーへ渡す再生音量。
func (a *AudioManager) effectiveBGMVolume() float64 {
	return a.volume * a.masterVolume
}

// effectiveSEVolume はSEスライダーと全体音量スライダーを掛け合わせた、
// 実際にプレイヤーへ渡す再生音量。
func (a *AudioManager) effectiveSEVolume() float64 {
	return a.seVolume * a.masterVolume
}

// cachedPCM はデコード済みのPCMを返す(まだ・失敗ならnil)。
func (a *AudioManager) cachedPCM(path string) []byte {
	a.pcmMu.Lock()
	defer a.pcmMu.Unlock()
	return a.pcmCache[path]
}

// storePCM はデコードの結果を記録する。中身が空のプレースホルダーSEなどを毎回
// デコードし直さないよう、失敗も記録しておく。
func (a *AudioManager) storePCM(path string, pcm []byte, err error) {
	a.pcmMu.Lock()
	defer a.pcmMu.Unlock()
	delete(a.pcmLoading, path)
	switch {
	case err == nil:
		a.pcmCache[path] = pcm
	case errors.Is(err, errPCMFetch):
		a.pcmFailed[path] = time.Now().Add(pcmRetryWait)
	default:
		a.pcmFailed[path] = time.Time{}
	}
}

// decodePCMData はmp3を最後まで読み切り、PCMデータを丸ごとメモリに展開する。
// ストリーミングデコード(Playerが再生しながら少しずつmp3をデコードする方式)は、
// スマホの非力なCPUだとデコードが再生に間に合わずバッファが枯渇し、
// ブツブツ音の原因になる。事前に全部デコードしておけば再生中は
// メモリからコピーするだけになり、デコード負荷による音切れがなくなる。
// Web版はブラウザ組み込みのデコーダを使う(pcm_decode_js.go)。
//
// prioはmp3がまだ届いていないときの取得の優先度。デコードが終わったらmp3の
// バイト列は手放す（PCMをキャッシュから外した後にまた必要になったら、取得し
// 直す。その場合もブラウザのHTTPキャッシュから返ることが多い）。
func decodePCMData(path string, prio int) ([]byte, error) {
	data, err := assetStore.getAt(path, prio)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errPCMFetch, err)
	}
	defer assetStore.release(path)
	if len(data) == 0 {
		// assets/se/の未差し替えプレースホルダー(0バイト)。
		return nil, errPCMFailed
	}
	pcm, err := decodeMP3ToPCM(data)
	if err != nil {
		return nil, err
	}
	if len(pcm) == 0 {
		return nil, errPCMFailed
	}
	return trimTrailingSilence(pcm), nil
}

// requestPCM はpathのPCMがまだ無ければバックグラウンドでデコードを始める。
// 既にキャッシュ済み・失敗済みなら何もしない。今まさに再生を待っている
// 曲に使うので、mp3の取得は最優先にする。
func (a *AudioManager) requestPCM(path string) {
	a.requestPCMAt(path, prioUrgent)
}

// requestPCMAt はrequestPCMと同じだが、mp3の取得の優先度をprioにする。
// 低い優先度で先読み中の曲を、後から高い優先度で頼み直すと、取得の順番が
// 繰り上がる。通信の失敗で用意できなかったものは、時間をおいて取り直す。
// BGMはここで必ず容量上限(maxCachedBGMBytes)の管理対象に入れる(頼んだ後に
// 流すのをやめた曲が、数えられないままメモリに残らないように)。
func (a *AudioManager) requestPCMAt(path string, prio int) {
	if path == "" {
		return
	}
	a.touchBGM(path)
	a.pcmMu.Lock()
	_, cached := a.pcmCache[path]
	retryAt, failed := a.pcmFailed[path]
	if failed && !retryAt.IsZero() && time.Now().After(retryAt) {
		delete(a.pcmFailed, path)
		failed = false
	}
	loading := a.pcmLoading[path]
	if !cached && !failed && !loading {
		a.pcmLoading[path] = true
	}
	a.pcmMu.Unlock()
	if cached || failed {
		return
	}
	if loading {
		// まだ取得待ちなら順番だけ繰り上げる(取得済みなら何も起きない)。
		assetStore.request(path, prio)
		return
	}

	go func() {
		pcm, err := decodePCMData(path, prio)
		a.storePCM(path, pcm, err)
	}()
}

// Prewarm は次に使いそうな曲・効果音を、取得の優先度prioでバックグラウンドで
// 先にデコードしておく。
func (a *AudioManager) Prewarm(prio int, paths ...string) {
	if a == nil {
		return
	}
	for _, p := range paths {
		a.requestPCMAt(p, prio)
	}
}

// PrefetchBGM は曲のmp3を取得だけしておく(デコードはしない)。圧縮された
// mp3はPCMの約10分の1の大きさなので、使うかもしれない曲を手元に置いても
// メモリをあまり使わない。実際に流すときはデコードだけで済む。
func (a *AudioManager) PrefetchBGM(paths ...string) {
	if a == nil {
		return
	}
	for _, p := range paths {
		if p == "" || a.pcmSettled(p) {
			continue
		}
		assetStore.request(p, prioAudioPrefetch)
	}
}

// pcmSettled はpathのデコードが終わっている(成功・失敗どちらでも)かを返す。
func (a *AudioManager) pcmSettled(path string) bool {
	a.pcmMu.Lock()
	defer a.pcmMu.Unlock()
	_, ok := a.pcmCache[path]
	_, failed := a.pcmFailed[path]
	return ok || failed
}

// touchBGM はBGMのPCMキャッシュの使用順を更新し、容量の上限を超えた古い曲を
// キャッシュから外す(再生中のPlayerは自前のReaderでPCMを参照し続けるので、
// キャッシュから外しても再生は途切れない)。メインゴルーチン専用。
func (a *AudioManager) touchBGM(path string) {
	if !strings.HasPrefix(path, "assets/bgm/") {
		return
	}
	a.bgmLRU = slices.DeleteFunc(a.bgmLRU, func(p string) bool { return p == path })
	a.bgmLRU = append(a.bgmLRU, path)
	a.enforceBGMCacheLimit()
}

// enforceBGMCacheLimit はBGMのPCMの合計がmaxCachedBGMBytesを超えていれば、
// 古い曲からキャッシュを外す。直近minCachedBGM曲と、使っている最中の曲
// (isBGMInUse)・デコード中の曲は外さない。
// ロード地点で固定した曲(pinnedBGM)も外さないので、古くても先読みした曲の
// 方が先に外れる。
// デコードはバックグラウンドで終わるので、Updateからも毎フレーム呼ぶ。
func (a *AudioManager) enforceBGMCacheLimit() {
	a.pcmMu.Lock()
	defer a.pcmMu.Unlock()
	total := 0
	for _, p := range a.bgmLRU {
		total += len(a.pcmCache[p])
	}
	for i := 0; total > maxCachedBGMBytes && i < len(a.bgmLRU)-minCachedBGM; {
		p := a.bgmLRU[i]
		if a.pcmLoading[p] || a.isBGMInUse(p) || a.pinnedBGM[p] {
			i++
			continue
		}
		total -= len(a.pcmCache[p])
		delete(a.pcmCache, p)
		a.bgmLRU = append(a.bgmLRU[:i], a.bgmLRU[i+1:]...)
	}
}

// PinBGM はpathsを、容量を超えてもキャッシュから外さない曲にする(前に固定
// していた曲の固定はやめる)。ロード地点で、そのマップで遊び終えるまでに使う
// 曲を固定し、ロード地点以外の切り替え(戦闘の開始など)で待ちが出ないようにする。
func (a *AudioManager) PinBGM(paths []string) {
	if a == nil {
		return
	}
	pinned := make(map[string]bool, len(paths))
	for _, p := range paths {
		pinned[p] = true
	}
	a.pcmMu.Lock()
	a.pinnedBGM = pinned
	a.pcmMu.Unlock()
}

// isBGMInUse は、流しているか、これから流すと決まっている曲かを返す。流している
// 曲は、キャッシュから外してもPlayerがPCMを持ち続けるのでメモリは空かない。
func (a *AudioManager) isBGMInUse(path string) bool {
	return path == a.bgmName || path == a.pendingLoopPath ||
		slices.Contains(a.pendingPaths, path) ||
		(a.fadeOutActive && a.fadeOutNextPath == path)
}

// startWhenDecoded はpathsのPCMが揃った時点でstartを実行する。揃っていれば
// その場で実行し、まだならバックグラウンドデコードを始めてUpdateに任せる。
// 待機できるのは1件だけで、後から呼んだものが優先される。
func (a *AudioManager) startWhenDecoded(start func(), paths ...string) {
	for _, p := range paths {
		a.requestPCM(p)
	}
	a.pendingStart = start
	a.pendingPaths = paths
	a.tryPendingStart()
}

func (a *AudioManager) tryPendingStart() {
	if a.pendingStart == nil {
		return
	}
	for _, p := range a.pendingPaths {
		if !a.pcmSettled(p) {
			return
		}
	}
	start := a.pendingStart
	a.cancelPendingStart()
	start()
}

func (a *AudioManager) cancelPendingStart() {
	a.pendingStart = nil
	a.pendingPaths = nil
	a.pendingBGM = ""
}

// IsLoading は次に鳴らすBGMのデコード待ちがあるかを返す。Game側は
// シーン切り替えの暗転中にこれを見て、曲の準備ができるまでLoading表示で
// 待つ(画面が明けてから遅れて曲が鳴り始める、を防ぐ)。
func (a *AudioManager) IsLoading() bool {
	if a == nil {
		return false
	}
	if a.pendingStart != nil {
		return true
	}
	return a.fadeOutActive && a.fadeOutNextPath != "" && !a.pcmSettled(a.fadeOutNextPath)
}

// IsSwitching は前の曲をフェードアウトして次の曲へ切り替えている途中かを返す。
func (a *AudioManager) IsSwitching() bool {
	if a == nil {
		return false
	}
	return a.pendingStart != nil || (a.fadeOutActive && a.fadeOutNextPath != "")
}

// BGMPlaybackInfo returns the monotonic playback position and decoded duration
// for path while it is the active BGM.
func (a *AudioManager) BGMPlaybackInfo(path string) (time.Duration, time.Duration, bool) {
	if a == nil || !a.isPlayingBGM(path) {
		return 0, 0, false
	}
	pcm := a.cachedPCM(path)
	if len(pcm) == 0 {
		return 0, 0, false
	}
	duration := time.Duration(int64(len(pcm)) * int64(time.Second) / int64(sampleRate*4))
	return a.bgmPlayer.Position(), duration, true
}

// trimTrailingSilence はmp3→PCM変換後の完全な無音区間(エンコーダーが
// ファイル末尾に付与するパディング)を取り除く。これを残したまま
// NewInfiniteLoopで無限ループさせると、曲が実質的に終わった後も
// 無音のまま再生され続けてから先頭に戻るため、ループが即座に
// 繋がらず体感で大きな空白ができてしまう。
func trimTrailingSilence(pcm []byte) []byte {
	const bytesPerFrame = 4 // 16bit stereo
	i := len(pcm)
	for i >= bytesPerFrame {
		frame := pcm[i-bytesPerFrame : i]
		silent := frame[0] == 0 && frame[1] == 0 && frame[2] == 0 && frame[3] == 0
		if !silent {
			break
		}
		i -= bytesPerFrame
	}
	if i == 0 {
		return pcm
	}
	return pcm[:i]
}

// loadBGMPlayer はBGMのPlayerを作る(loopなら繰り返し、そうでなければ1回だけ流す)。
func (a *AudioManager) loadBGMPlayer(path string, loop bool) (*audio.Player, error) {
	a.touchBGM(path)
	pcm := a.cachedPCM(path)
	if len(pcm) == 0 {
		return nil, errPCMFailed
	}
	var r io.Reader = bytes.NewReader(pcm)
	if loop {
		r = audio.NewInfiniteLoop(bytes.NewReader(pcm), int64(len(pcm)))
	}
	p, err := a.context.NewPlayer(r)
	if err != nil {
		return nil, err
	}
	p.SetBufferSize(bgmBufferSize)
	p.SetVolume(a.effectiveBGMVolume())
	return p, nil
}

// isPlayingBGM はpathが今流れている曲かを返す(フェードアウト中も含む)。
func (a *AudioManager) isPlayingBGM(path string) bool {
	return a.bgmName == path && a.bgmPlayer != nil && a.bgmPlayer.IsPlaying()
}

// keepPlaying はpathが今流れている曲なら、頭に戻さず流し続けてtrueを返す。
// 消えていく途中だったら取りやめて、fadeIn秒の速さで元の音量へ戻す。
func (a *AudioManager) keepPlaying(path string, fadeIn float64) bool {
	if !a.isPlayingBGM(path) {
		return false
	}
	if a.fadeOutActive {
		a.fadeOutActive = false
		a.fadeOutNextPath = ""
		a.startFadeIn(fadeIn)
	}
	return true
}

// startFadeIn は流れている曲を、今の音量から設定の音量まで上げていく
// (無音からならduration秒。0以下ならすぐに上げる)。
func (a *AudioManager) startFadeIn(duration float64) {
	target := a.effectiveBGMVolume()
	if duration <= 0 {
		a.fadeInActive = false
		a.bgmPlayer.SetVolume(target)
		return
	}
	a.fadeInActive = true
	a.fadeInTarget = target
	a.fadeInSpeed = target / duration
}

// PlayBGM はpathをループ再生する(fadeIn>0ならその秒数かけてフェードイン)。
// PCMがまだ無ければバックグラウンドでデコードし、終わり次第Updateから
// 再生を開始する(その間は無音)。以前はここでmp3を丸ごと同期デコード
// していたため、曲が切り替わるたびに数百ms〜数秒画面が固まっていた。
func (a *AudioManager) PlayBGM(path string, fadeIn float64) {
	if a == nil || a.keepPlaying(path, fadeIn) {
		return
	}
	if a.pendingStart != nil && a.pendingBGM == path {
		return
	}
	a.stopCurrent()

	a.pendingBGM = path
	a.startWhenDecoded(func() {
		p, err := a.loadBGMPlayer(path, path != bgmEnding)
		if err != nil {
			return
		}
		a.bgmPlayer = p
		a.bgmName = path
		if fadeIn > 0 {
			p.SetVolume(0)
			a.startFadeIn(fadeIn)
		}
		p.Play()
	}, path)
}

func (a *AudioManager) PlayBGMWithIntro(introPath, loopPath string) {
	if a == nil {
		return
	}
	a.stopCurrent()

	a.pendingBGM = introPath
	// ループ部分もイントロと一緒に先にデコードしておき、イントロ終了時の
	// PlayBGMで待ちが発生しないようにする。
	a.startWhenDecoded(func() {
		p, err := a.loadBGMPlayer(introPath, false)
		if err != nil {
			a.PlayBGM(loopPath, 0)
			return
		}
		p.Play()
		a.bgmPlayer = p
		a.bgmName = introPath
		a.waitingLoopSwitch = true
		a.pendingLoopPath = loopPath
	}, introPath, loopPath)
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
	a.cancelPendingLoopSwitch()
	// フェードアウトしている間に次の曲のデコードを進めておく。
	a.requestPCM(nextPath)
	if a.pendingStart != nil && a.pendingBGM == nextPath {
		return
	}
	if a.keepPlaying(nextPath, fadeInDuration) {
		return
	}
	if fadeOutDuration <= 0 || a.bgmPlayer == nil || !a.bgmPlayer.IsPlaying() {
		a.PlayBGM(nextPath, fadeInDuration)
		return
	}
	a.fadeInActive = false
	a.fadeOutActive = true
	a.fadeOutSpeed = a.bgmPlayer.Volume() / fadeOutDuration
	a.fadeOutNextPath = nextPath
	a.fadeOutNextFadeIn = fadeInDuration
}

// FadeOutBGM は現在のBGMを duration 秒かけてフェードアウトし、無音になったら
// 停止する(次の曲は再生しない)。
func (a *AudioManager) FadeOutBGM(duration float64) {
	if a == nil {
		return
	}
	a.cancelPendingLoopSwitch()
	a.cancelPendingStart()
	a.fadeOutNextPath = ""
	if a.bgmPlayer == nil || !a.bgmPlayer.IsPlaying() {
		a.fadeOutActive = false
		a.fadeInActive = false
		return
	}
	a.fadeInActive = false
	a.fadeOutActive = true
	a.fadeOutSpeed = a.bgmPlayer.Volume() / duration
}

func (a *AudioManager) cancelPendingLoopSwitch() {
	a.waitingLoopSwitch = false
	a.pendingLoopPath = ""
}

func (a *AudioManager) StopBGM() {
	if a == nil {
		return
	}
	a.stopCurrent()
}

func (a *AudioManager) PauseBGM() {
	if a == nil || a.bgmPlayer == nil || !a.bgmPlayer.IsPlaying() {
		return
	}
	a.bgmPlayer.Pause()
}

func (a *AudioManager) ResumeBGM() {
	if a == nil || a.bgmPlayer == nil || a.bgmPlayer.IsPlaying() {
		return
	}
	a.bgmPlayer.Play()
}

func (a *AudioManager) stopCurrent() {
	if a.bgmPlayer != nil {
		a.bgmPlayer.Close()
		a.bgmPlayer = nil
	}
	a.bgmName = ""
	a.cancelPendingLoopSwitch()
	// フェード中に直接PlayBGM系が呼ばれてプレイヤーが差し替わった場合、
	// 古いフェード情報(fadeOutActive等)が残っていると、次のUpdateで
	// 新しく再生し始めたばかりの曲に対して古いフェードアウトが適用され、
	// 突然無音になって別の曲に切り替わってしまう(意図しないBGM停止の原因)。
	// プレイヤー差し替え時は必ず両方のフェード状態を破棄する。
	a.fadeOutActive = false
	a.fadeOutNextPath = ""
	a.fadeInActive = false
	a.cancelPendingStart()
}

func (a *AudioManager) SetVolume(v float64) {
	if a == nil {
		return
	}
	a.volume = clampVolume(v)
	a.updateBGMPlayerVolume()
}

func (a *AudioManager) SetSEVolume(v float64) {
	if a == nil {
		return
	}
	a.seVolume = clampVolume(v)
	a.updateSEPlayerVolumes()
}

// SetMasterVolume はゲーム全体の音量を設定する。BGM/SEそれぞれのスライダー値に
// 掛け合わされる形で最終的な再生音量が決まる。
func (a *AudioManager) SetMasterVolume(v float64) {
	if a == nil {
		return
	}
	a.masterVolume = clampVolume(v)
	a.updateBGMPlayerVolume()
	a.updateSEPlayerVolumes()
}

// updateBGMPlayerVolume は流れている曲を設定の音量にする。消えていく途中の曲は
// そのまま消す(音量を戻すと、いったん大きく鳴ってしまう)。
func (a *AudioManager) updateBGMPlayerVolume() {
	a.fadeInActive = false
	if a.bgmPlayer != nil && !a.fadeOutActive {
		a.bgmPlayer.SetVolume(a.effectiveBGMVolume())
	}
}

func (a *AudioManager) updateSEPlayerVolumes() {
	volume := a.effectiveSEVolume()
	for _, p := range a.sePlayers {
		p.SetVolume(volume)
	}
}

func clampVolume(v float64) float64 {
	return max(0, min(v, 1))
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

// playSE はpathの効果音をrepetitions回続けて鳴らす(BGMとは別の、1回限りの
// Playerを使う)。用意できなかった音は、警告せずに黙って鳴らさない。
func (a *AudioManager) playSE(path string, repetitions int) {
	if a == nil || path == "" || repetitions <= 0 || a.effectiveSEVolume() <= 0 {
		return
	}
	pcm := a.cachedPCM(path)
	if len(pcm) == 0 {
		// まだデコードできていない効果音をその場で待つと画面が固まる。今回は
		// 鳴らさずにデコードだけ始める(通常はタイトル画面が出た直後に全効果音を
		// 先読みし終えている)。
		a.requestPCMAt(path, prioSoon)
		return
	}
	if !a.claimSE(path) {
		return
	}
	var r io.Reader = bytes.NewReader(pcm)
	if repetitions > 1 {
		r = repeatedPCMReader(bytes.NewReader(pcm), int64(len(pcm)), repetitions)
	}
	p, err := a.context.NewPlayer(r)
	if err != nil {
		return
	}
	p.SetVolume(a.effectiveSEVolume())
	p.Play()
	a.sePlayers = append(a.sePlayers, p)
}

// PlaySEByKey はseByKeyに登録した効果音を1回鳴らす。未登録のキーは何もしない。
func (a *AudioManager) PlaySEByKey(key string) {
	a.playSE(seByKey[key], 1)
}

func (a *AudioManager) PlaySEByKeyRepeated(key string, repetitions int) {
	a.playSE(seByKey[key], repetitions)
}

func repeatedPCMReader(r io.ReaderAt, length int64, repetitions int) io.Reader {
	if length <= 0 || repetitions <= 0 {
		return bytes.NewReader(nil)
	}
	readers := make([]io.Reader, repetitions)
	for i := range readers {
		readers[i] = io.NewSectionReader(r, 0, length)
	}
	return io.MultiReader(readers...)
}

func (a *AudioManager) Update(dt float64) {
	if a == nil {
		return
	}
	a.seStarted = a.seStarted[:0]
	a.tryPendingStart()
	a.enforceBGMCacheLimit()
	if len(a.sePlayers) > 0 {
		alive := a.sePlayers[:0]
		for _, p := range a.sePlayers {
			if p.IsPlaying() {
				alive = append(alive, p)
			} else {
				p.Close()
			}
		}
		a.sePlayers = alive
	}
	if a.waitingLoopSwitch && a.bgmPlayer != nil && !a.bgmPlayer.IsPlaying() {
		a.PlayBGM(a.pendingLoopPath, 0)
	}
	if a.fadeOutActive && a.bgmPlayer != nil {
		cur := a.bgmPlayer.Volume()
		cur -= a.fadeOutSpeed * dt
		if cur <= 0 {
			nextPath := a.fadeOutNextPath
			a.stopCurrent()
			if nextPath == "" {
				return
			}
			a.PlayBGM(nextPath, a.fadeOutNextFadeIn)
		} else {
			a.bgmPlayer.SetVolume(cur)
		}
	}
	if a.fadeInActive && a.bgmPlayer != nil {
		cur := a.bgmPlayer.Volume()
		cur += a.fadeInSpeed * dt
		if cur >= a.fadeInTarget {
			cur = a.fadeInTarget
			a.fadeInActive = false
		}
		a.bgmPlayer.SetVolume(cur)
	}
}
