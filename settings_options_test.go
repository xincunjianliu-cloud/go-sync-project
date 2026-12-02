package main

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func TestRememberedIndex(t *testing.T) {
	g := &Game{RememberCursor: true}
	if got := g.rememberedIndex(4); got != 4 {
		t.Errorf("rememberedIndex with memory ON = %d, want 4", got)
	}

	g.RememberCursor = false
	if got := g.rememberedIndex(4); got != 0 {
		t.Errorf("rememberedIndex with memory OFF = %d, want 0", got)
	}
}

func TestClampMenuItemTargetIndex(t *testing.T) {
	tests := []struct {
		name        string
		index       int
		allowSingle bool
		allowAll    bool
		want        int
	}{
		{name: "single target clamped", index: 99, allowSingle: true, want: partySize - 1},
		{name: "all target retained", index: partySize, allowSingle: true, allowAll: true, want: partySize},
		{name: "all-only target", index: 1, allowSingle: false, allowAll: true, want: partySize},
		{name: "negative target clamped", index: -1, allowSingle: true, want: 0},
	}

	for _, tt := range tests {
		got := clampMenuItemTargetIndex(tt.index, partySize, tt.allowSingle, tt.allowAll)
		if got != tt.want {
			t.Errorf("%s: got %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestClampScreenBrightness(t *testing.T) {
	tests := []struct {
		input int
		want  int
	}{
		{input: -1, want: 0},
		{input: 0, want: 0},
		{input: 50, want: 50},
		{input: 100, want: 100},
		{input: 101, want: 100},
	}

	for _, tt := range tests {
		if got := clampScreenBrightness(tt.input); got != tt.want {
			t.Errorf("clampScreenBrightness(%d) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestMigrateScreenBrightnessSettings(t *testing.T) {
	legacy := GameSettings{ScreenBrightness: 100}
	migrateScreenBrightnessSettings(&legacy)
	if legacy.ScreenBrightness != defaultScreenBrightness {
		t.Errorf("legacy brightness = %d, want default %d", legacy.ScreenBrightness, defaultScreenBrightness)
	}
	if legacy.ScreenBrightnessVersion != screenBrightnessSettingsVersion {
		t.Errorf("brightness settings version = %d, want %d", legacy.ScreenBrightnessVersion, screenBrightnessSettingsVersion)
	}

	current := GameSettings{
		ScreenBrightness:        100,
		ScreenBrightnessVersion: screenBrightnessSettingsVersion,
	}
	migrateScreenBrightnessSettings(&current)
	if current.ScreenBrightness != 100 {
		t.Errorf("current brightness = %d, want 100", current.ScreenBrightness)
	}
}

func TestScreenBrightnessGammaExponent(t *testing.T) {
	tests := []struct {
		brightness int
		want       float64
	}{
		{brightness: -1, want: darkScreenBrightnessExponent},
		{brightness: 0, want: darkScreenBrightnessExponent},
		{brightness: 50, want: 1},
		{brightness: 100, want: brightScreenBrightnessExponent},
		{brightness: 101, want: brightScreenBrightnessExponent},
	}

	for _, tt := range tests {
		if got := screenBrightnessGammaExponent(tt.brightness); got != tt.want {
			t.Errorf("screenBrightnessGammaExponent(%d) = %v, want %v", tt.brightness, got, tt.want)
		}
	}

	if low, high := screenBrightnessGammaExponent(25), screenBrightnessGammaExponent(75); low <= high {
		t.Errorf("gamma exponent should decrease as brightness increases: 25%%=%v 75%%=%v", low, high)
	}
}

func TestBrightnessSliderSetterClampsToRange(t *testing.T) {
	m := &MenuScene{game: &Game{}}
	set := m.volumeRowSetter(optionIdxBrightness)

	set(-0.1)
	if got := m.game.ScreenBrightness; got != 0 {
		t.Errorf("brightness after setting below range = %d, want 0", got)
	}

	set(0.555)
	if got := m.game.ScreenBrightness; got != 56 {
		t.Errorf("brightness after setting 55.5%% = %d, want 56", got)
	}

	set(1.1)
	if got := m.game.ScreenBrightness; got != 100 {
		t.Errorf("brightness after setting above range = %d, want 100", got)
	}
}

func TestOptionScrollBarMatchesMenuListGeometry(t *testing.T) {
	m := &MenuScene{
		game:        &Game{},
		optionIndex: optionIdxMaster,
	}

	barX, trackY, trackHeight, topThumbY, thumbH, _, ok := m.optionScrollBarGeometry()
	if !ok {
		t.Fatal("option scroll bar geometry is unavailable")
	}
	if barX != menuFrameRight-itemScrollBarRightGap-scrollBarTrackWidth {
		t.Errorf("scroll bar x = %v, want right-aligned x %v", barX, menuFrameRight-itemScrollBarRightGap-scrollBarTrackWidth)
	}
	if trackHeight != itemScrollBarTrackH {
		t.Errorf("scroll bar track height = %v, want %v", trackHeight, itemScrollBarTrackH)
	}
	if thumbH < itemScrollBarMinH || topThumbY < trackY {
		t.Errorf("invalid scroll bar thumb geometry: y=%v trackY=%v height=%v", topThumbY, trackY, thumbH)
	}

	maxScroll := m.maxOptionScrollOffset()
	if maxScroll <= 0 {
		t.Fatal("expected the expanded option panel to scroll")
	}
	m.optionScrollOffset = maxScroll
	_, _, _, bottomThumbY, _, _, _ := m.optionScrollBarGeometry()
	if bottomThumbY <= topThumbY {
		t.Errorf("scroll bar thumb did not move with content: top=%v bottom=%v", topThumbY, bottomThumbY)
	}
}

func TestOptionLayoutCentersInCurrentPanel(t *testing.T) {
	m := &MenuScene{game: &Game{}}
	menuCenterX := m.optionLayoutX(volumeGroupX + volumeContentW/2)
	if menuCenterX != optionBoxCenterX {
		t.Errorf("menu option center = %v, want right-panel center %v", menuCenterX, optionBoxCenterX)
	}

	m.titleOptions = true
	titleCenterX := m.optionLayoutX(volumeGroupX + volumeContentW/2)
	if titleCenterX != float64(gameWidth)/2 {
		t.Errorf("title option center = %v, want screen center %v", titleCenterX, float64(gameWidth)/2)
	}
}

func TestOptionRowContentCentersOnDivider(t *testing.T) {
	m := &MenuScene{game: &Game{}}
	for _, titleOptions := range []bool{false, true} {
		m.titleOptions = titleOptions
		labelLeftX := m.optionLayoutX(optionCtrlLabelX)
		arrowRightX := m.optionLayoutX(optionControlLeftX + optionControlWidth)
		rowCenterX := (labelLeftX + arrowRightX) / 2
		dividerCenterX := m.optionLayoutX(volumeGroupX + volumeContentW/2)
		previewCenterX := m.optionLayoutX(optionRowContentCenterX)
		if rowCenterX != dividerCenterX {
			t.Errorf("titleOptions=%t: label-to-arrow center = %v, want divider center %v",
				titleOptions, rowCenterX, dividerCenterX)
		}
		if previewCenterX != rowCenterX {
			t.Errorf("titleOptions=%t: speed preview center = %v, want label-to-arrow center %v",
				titleOptions, previewCenterX, rowCenterX)
		}
	}
}

func TestOptionSliderAndArrowControlsShareWidth(t *testing.T) {
	if volumeBarW != optionControlWidth {
		t.Errorf("slider width = %v, want common width %v",
			volumeBarW, optionControlWidth)
	}
	m := &MenuScene{game: &Game{}}
	for _, titleOptions := range []bool{false, true} {
		m.titleOptions = titleOptions
		volumeLeftX := m.optionVolumeBarX()
		toggleCenterX := m.optionLayoutX(optionValueX)
		wantToggleCenterX := volumeLeftX + optionControlWidth/2
		if toggleCenterX != wantToggleCenterX {
			t.Errorf("titleOptions=%t: volume left = %v, toggle center = %v, want %v",
				titleOptions, volumeLeftX, toggleCenterX, wantToggleCenterX)
		}
	}
}

func TestOptionArrowsAlignWithSliderEdges(t *testing.T) {
	face, err := text.NewMultiFace(triangleFallbackFace(optionItemFontSize))
	if err != nil {
		t.Fatal(err)
	}

	const barX = 100.0
	for _, tt := range []struct {
		glyph     string
		rightEdge bool
	}{
		{glyph: "◀"},
		{glyph: "▶", rightEdge: true},
	} {
		glyphs := text.AppendGlyphs(nil, tt.glyph, face, nil)
		advance := text.Advance(tt.glyph, face)
		glyphMinX := glyphs[0].X + float64(glyphs[0].Image.Bounds().Min.X) - advance/2
		glyphMaxX := glyphs[0].X + float64(glyphs[0].Image.Bounds().Max.X) - advance/2
		centerX := optionArrowCenterX(barX, tt.glyph, face, tt.rightEdge)

		gotEdge := centerX + glyphMinX
		wantEdge := barX
		if tt.rightEdge {
			gotEdge = centerX + glyphMaxX
			wantEdge += optionControlWidth
		}
		if gotEdge != wantEdge {
			t.Errorf("%s outer edge = %v, want slider edge %v", tt.glyph, gotEdge, wantEdge)
		}
	}
}

func TestScrollOptionOffsetByWheel(t *testing.T) {
	tests := []struct {
		name     string
		offset   float64
		wheelY   float64
		max      float64
		expected float64
	}{
		{name: "wheel up reveals earlier options", offset: 120, wheelY: 1, max: 200, expected: 60},
		{name: "wheel down reveals later options", offset: 60, wheelY: -1, max: 200, expected: 120},
		{name: "wheel up stops at top", offset: 20, wheelY: 1, max: 200, expected: 0},
		{name: "wheel down stops at bottom", offset: 180, wheelY: -1, max: 200, expected: 200},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scrollOptionOffsetByWheel(tt.offset, tt.wheelY, tt.max); got != tt.expected {
				t.Errorf("scrollOptionOffsetByWheel(%v, %v, %v) = %v, want %v",
					tt.offset, tt.wheelY, tt.max, got, tt.expected)
			}
		})
	}
}

func TestDisabledAutoSaveDoesNotAccumulateElapsedTime(t *testing.T) {
	s := &FieldScene{
		game:            &Game{AutoSaveEnabled: false},
		autoSaveElapsed: autoSaveIntervalSeconds,
	}

	s.updateAutoSave(60)
	if s.autoSaveElapsed != 0 {
		t.Errorf("disabled auto-save elapsed = %v, want 0", s.autoSaveElapsed)
	}

	s.requestAutoSave()
	if s.autoSaveElapsed != 0 {
		t.Errorf("disabled auto-save request elapsed = %v, want 0", s.autoSaveElapsed)
	}
}
