package main

import (
	"os"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

type stubScene struct{ name string }

func (s *stubScene) Update(dt float64) Scene   { return s }
func (s *stubScene) Draw(screen *ebiten.Image) {}

type gatedStubScene struct {
	stubScene
	ready bool
}

func (s *gatedStubScene) readyToReveal() bool { return s.ready }

func runFrames(g *Game, n int) {
	for range n {
		g.Update()
	}
}

func newLoadingTestGame(current Scene) *Game {
	return &Game{
		currentScene:     current,
		bootReady:        true,
		Audio:            NewAudioManager(&fakeSound{}),
		WindowWidth:      defaultWindowWidth,
		WindowHeight:     defaultWindowHeight,
		AutoSaveEnabled:  defaultAutoSaveEnabled,
		ScreenBrightness: defaultScreenBrightness,
		lastWindowW:      defaultWindowWidth,
		lastWindowH:      defaultWindowHeight,
	}
}

func TestSceneTransitionWaitsForRevealGate(t *testing.T) {
	current := &stubScene{"field"}
	next := &gatedStubScene{stubScene: stubScene{"menu"}}
	g := newLoadingTestGame(current)
	g.fadeMode = FadeLoading
	g.pendingScene = next

	g.updateSceneLoading()
	if g.currentScene != current || g.fadeMode != FadeLoading {
		t.Fatal("scene revealed before its preparation was ready")
	}

	next.ready = true
	g.updateSceneLoading()
	if g.currentScene != next || g.fadeMode != FadeIn {
		t.Fatalf("scene=%v fadeMode=%d, want prepared scene + FadeIn", g.currentScene, g.fadeMode)
	}
}

// 画像の読み込みが終わる前にシーン遷移を要求すると、暗転後もLoading表示の
// まま待ち、読み込み完了後に組み立ててフェードインすること。
func TestChangeSceneWhenTierReadyWaitsForHeavyAssets(t *testing.T) {
	title := &stubScene{"title"}
	field := &stubScene{"field"}
	g := newLoadingTestGame(title)

	built := 0
	g.ChangeSceneWhenTierReady(assetTierField, func() Scene { built++; return field }, 0.1)
	runFrames(g, 30)

	if g.fadeMode != FadeLoading {
		t.Fatalf("fadeMode = %d, want FadeLoading while heavy assets are not ready", g.fadeMode)
	}
	if built != 0 {
		t.Fatalf("build called %d times before heavy assets were ready", built)
	}
	if !g.isLoading() {
		t.Fatal("isLoading() = false during FadeLoading")
	}

	g.heavyAssetsReady = true
	runFrames(g, 1)
	if built != 1 || g.currentScene != field || g.fadeMode != FadeIn {
		t.Fatalf("after ready: built=%d scene=%v fadeMode=%d", built, g.currentScene, g.fadeMode)
	}
}

// buildが失敗(nil)したら元のシーンへ戻ること。
func TestChangeSceneWhenTierReadyFallsBackOnBuildFailure(t *testing.T) {
	title := &stubScene{"title"}
	g := newLoadingTestGame(title)
	g.ChangeSceneWhenTierReady(assetTierField, func() Scene { return nil }, 0.1)
	runFrames(g, 30)
	g.heavyAssetsReady = true
	runFrames(g, 1)
	if g.currentScene != title || g.fadeMode != FadeIn {
		t.Fatalf("scene=%v fadeMode=%d, want title + FadeIn", g.currentScene, g.fadeMode)
	}
}

// 必要な画像を読めなかったら、組み立てずに、案内の出るタイトル画面へ戻ること。
func TestLoadFailureReturnsToTitle(t *testing.T) {
	g := newLoadingTestGame(nil)
	title := &TitleScene{game: g}
	for _, from := range []Scene{title, &LoadSlotScene{game: g, backScene: title}} {
		g.currentScene, g.heavyAssetsReady, g.heavyAssetsErr = from, false, nil
		built := false
		g.ChangeSceneWhenTierReady(assetTierRest, func() Scene { built = true; return &stubScene{"field"} }, 0.1)
		runFrames(g, 30)
		g.heavyAssetsReady, g.heavyAssetsErr = true, os.ErrNotExist
		for start := time.Now(); g.fadeMode != FadeNone && time.Since(start) < 5*time.Second; { // タイトルの曲のデコードを待つ
			runFrames(g, 1)
			time.Sleep(time.Millisecond)
		}
		if built || g.currentScene != title || g.fadeMode != FadeNone {
			t.Errorf("%T: built=%v scene=%T fadeMode=%d", from, built, g.currentScene, g.fadeMode)
		}
	}
	if note, _ := title.note(); note != loadFailedMessage {
		t.Errorf("タイトル画面の案内 = %q", note)
	}
}

// 読み込み済みなら通常のフェード遷移と同じく即座に組み立てること。
func TestChangeSceneWhenTierReadyBuildsImmediatelyWhenReady(t *testing.T) {
	field := &stubScene{"field"}
	g := newLoadingTestGame(&stubScene{"title"})
	g.heavyAssetsReady = true
	g.ChangeSceneWhenTierReady(assetTierField, func() Scene { return field }, 0.1)
	if g.pendingScene != field || g.fadeMode != FadeOut {
		t.Fatalf("pendingScene=%v fadeMode=%d", g.pendingScene, g.fadeMode)
	}
	runFrames(g, 10)
	if g.currentScene != field {
		t.Fatalf("currentScene=%v, want field", g.currentScene)
	}
}

// マップに入ったときのオートセーブは、画面が明ける前に済ませること。会話から始まる
// ところ(「はじめから」など)では、会話が終わるまでセーブしない。
func TestAutoSaveRunsBeforeLoadPointIsRevealed(t *testing.T) {
	for _, talking := range []bool{false, true} {
		g := newLoadingTestGame(nil)
		g.ResetForNewGame()
		g.warmedUp = true
		field, err := NewRoomScene(g, startMapPath, 0, 0, "start_point", 0)
		if err != nil {
			t.Fatal(err)
		}
		field.pendingAutoHealMessage = ""
		field.isMsgActive = talking
		g.pendingScene = field
		g.settleLoading()
		if field.autoSaveThumbPending == talking {
			t.Errorf("会話中=%v: セーブした=%v", talking, field.autoSaveThumbPending)
		}
	}
}
