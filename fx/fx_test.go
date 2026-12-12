package fx_test

import (
	"sync/atomic"
	"testing"
	"time"

	t "github.com/darrenburns/terma"
	"github.com/darrenburns/terma/fx"
	"github.com/stretchr/testify/require"
)

func testDarkTheme() t.ThemeData {
	return t.ThemeData{
		Name:         "lantern",
		Primary:      t.Hex("#f6ab6c"),
		Secondary:    t.Hex("#86cfe0"),
		Accent:       t.Hex("#f297b5"),
		Background:   t.Hex("#17152b"),
		Surface:      t.Hex("#201d37"),
		Text:         t.Hex("#d8d3e8"),
		TextMuted:    t.Hex("#9d97b9"),
		Border:       t.Hex("#48426a"),
		Warning:      t.Hex("#f3d27c"),
		Success:      t.Hex("#b3d68a"),
		SuccessBg:    t.Hex("#243129"),
		Info:         t.Hex("#b7a3f0"),
		Error:        t.Hex("#f07a82"),
		FocusRing:    t.Hex("#f6ab6c"),
		ActiveCursor: t.Hex("#f6ab6c"),
	}
}

func testLightTheme() t.ThemeData {
	return t.ThemeData{
		Name:         "washi",
		IsLight:      true,
		Primary:      t.Hex("#b54228"),
		Secondary:    t.Hex("#265a8e"),
		Accent:       t.Hex("#7d387a"),
		Background:   t.Hex("#f5f0e6"),
		Surface:      t.Hex("#ede6d8"),
		Text:         t.Hex("#302a24"),
		TextMuted:    t.Hex("#544c42"),
		Border:       t.Hex("#bdb19d"),
		Warning:      t.Hex("#8f5a0d"),
		Success:      t.Hex("#1d7a42"),
		SuccessBg:    t.Hex("#dce9dc"),
		Info:         t.Hex("#196f75"),
		Error:        t.Hex("#b52f46"),
		FocusRing:    t.Hex("#b54228"),
		ActiveCursor: t.Hex("#b54228"),
	}
}

func TestColorProvidersRestAndSettle(tt *testing.T) {
	fx.SetReducedMotion(false)
	themes := []t.ThemeData{testDarkTheme(), testLightTheme()}

	for _, theme := range themes {
		tt.Run(theme.Name, func(tt *testing.T) {
			grad := t.NewGradient(theme.SuccessBg, theme.Background).WithAngle(90)

			cases := []struct {
				name     string
				duration time.Duration
				base     t.ColorProvider
				build    func(*fx.Cue) t.ColorProvider
				sampleAt [][2]int
			}{
				{
					name:     "Prism",
					duration: fx.DefaultPrismDuration,
					base:     theme.Border,
					build:    func(c *fx.Cue) t.ColorProvider { return fx.Prism(c, theme.Border, theme) },
					sampleAt: [][2]int{{0, 0}, {12, 0}, {39, 0}, {0, 3}, {20, 7}},
				},
				{
					name:     "PrismWash",
					duration: fx.DefaultPrismDuration,
					base:     theme.Background,
					build:    func(c *fx.Cue) t.ColorProvider { return fx.PrismWash(c, theme.Background, theme) },
					sampleAt: [][2]int{{2, 0}, {15, 1}, {28, 1}},
				},
				{
					name:     "BeaconFill",
					duration: fx.DefaultBeaconDuration,
					base:     theme.Surface,
					build:    func(c *fx.Cue) t.ColorProvider { return fx.BeaconFill(c, theme.Surface, theme.Primary, theme) },
					sampleAt: [][2]int{{20, 1}, {10, 1}, {30, 1}},
				},
				{
					name:     "Ascent",
					duration: fx.DefaultAscentDuration,
					base:     theme.Border,
					build:    func(c *fx.Cue) t.ColorProvider { return fx.Ascent(c, theme.Border, theme.Warning, theme.Info, theme) },
					sampleAt: [][2]int{{20, 7}, {0, 4}, {39, 4}, {20, 0}},
				},
				{
					name:     "AscentWash",
					duration: fx.DefaultAscentDuration,
					base:     theme.Surface,
					build: func(c *fx.Cue) t.ColorProvider {
						return fx.AscentWash(c, theme.Surface, theme.Warning, theme.Info, theme)
					},
					sampleAt: [][2]int{{5, 6}, {20, 3}, {35, 1}},
				},
				{
					name:     "GlintOverGradient",
					duration: fx.DefaultGlintDuration,
					base:     grad,
					build:    func(c *fx.Cue) t.ColorProvider { return fx.Glint(c, grad, theme.Success, theme) },
					sampleAt: [][2]int{{4, 0}, {16, 0}, {28, 0}},
				},
				{
					name:     "GlintText",
					duration: fx.DefaultGlintDuration,
					base:     theme.Success,
					build:    func(c *fx.Cue) t.ColorProvider { return fx.GlintText(c, theme.Success, theme.Text) },
					sampleAt: [][2]int{{4, 0}, {16, 0}, {28, 0}},
				},
				{
					name:     "HorizonEdge",
					duration: fx.DefaultUnveilDuration,
					base:     theme.Border,
					build:    func(c *fx.Cue) t.ColorProvider { return fx.HorizonEdge(c, theme.Border, theme.Secondary, theme) },
					sampleAt: [][2]int{{20, 0}, {10, 0}, {30, 0}},
				},
			}

			for _, tc := range cases {
				tt.Run(tc.name, func(tt *testing.T) {
					const w, h = 40, 8
					// Nil cue returns exact resting base.
					nilProvider := tc.build(nil)
					require.True(tt, nilProvider.IsSet())
					for _, pt := range tc.sampleAt {
						require.Equal(tt, tc.base.ColorAt(w, h, pt[0], pt[1]), nilProvider.ColorAt(w, h, pt[0], pt[1]))
					}

					cue := fx.NewCue(tc.duration)
					p := tc.build(cue)
					// Idle cue returns exact resting base.
					for _, pt := range tc.sampleAt {
						require.Equal(tt, tc.base.ColorAt(w, h, pt[0], pt[1]), p.ColorAt(w, h, pt[0], pt[1]))
					}

					// Mid-animation visibly changes at least one sampled cell.
					cue.Play()
					changed := false
					for step := 1; step <= 6; step++ {
						cue.Advance(tc.duration / 8)
						for _, pt := range tc.sampleAt {
							if p.ColorAt(w, h, pt[0], pt[1]) != tc.base.ColorAt(w, h, pt[0], pt[1]) {
								changed = true
							}
						}
					}
					require.True(tt, changed, "expected %s to visibly alter colors mid-animation", tc.name)

					// Advance past full duration: settles to exact resting base.
					cue.Advance(tc.duration)
					require.False(tt, cue.IsRunning())
					for _, pt := range tc.sampleAt {
						require.Equal(tt, tc.base.ColorAt(w, h, pt[0], pt[1]), p.ColorAt(w, h, pt[0], pt[1]))
					}
				})
			}
		})
	}
}

func TestBeaconBackdropAlphaLifecycle(tt *testing.T) {
	fx.SetReducedMotion(false)
	theme := testDarkTheme()
	cue := fx.NewCue(fx.DefaultBeaconDuration)
	p := fx.BeaconBackdrop(cue, theme.Primary, theme)

	// Idle returns transparent unset color.
	require.Equal(tt, t.Color{}, p.ColorAt(40, 3, 20, 1))

	cue.Play()
	cue.Advance(140 * time.Millisecond)
	mid := p.ColorAt(40, 3, 20, 1)
	require.True(tt, mid.IsSet())
	require.Greater(tt, mid.Alpha(), 0.05)
	require.LessOrEqual(tt, mid.Alpha(), 0.45)

	cue.Advance(fx.DefaultBeaconDuration)
	require.Equal(tt, t.Color{}, p.ColorAt(40, 3, 20, 1))
}

func TestColorProvidersRepaintOnlyZeroRebuilds(tt *testing.T) {
	fx.SetReducedMotion(false)
	theme := testDarkTheme()
	var builds atomic.Int32

	cue := fx.NewCue(500 * time.Millisecond)
	app := &repaintTestApp{
		builds: &builds,
		theme:  theme,
		cue:    cue,
	}

	p := t.NewPilot(tt, app, 60, 14)
	require.Equal(tt, int32(1), builds.Load())
	before := p.Buffer().Clone()

	cue.Play()
	p.Advance(160 * time.Millisecond)
	// Must have visibly painted without rebuilding the widget tree!
	require.Equal(tt, int32(1), builds.Load(), "ColorProvider effects must stay repaint-only")
	require.Greater(tt, t.CompareBuffers(before, p.Buffer(), 60, 14).MismatchedCells, 8)

	// Advance past completion and confirm exact return to resting frame.
	p.Advance(450 * time.Millisecond)
	require.Equal(tt, int32(1), builds.Load())
	require.Zero(tt, t.CompareBuffers(before, p.Buffer(), 60, 14).MismatchedCells)
}

type repaintTestApp struct {
	builds *atomic.Int32
	theme  t.ThemeData
	cue    *fx.Cue
}

func (a *repaintTestApp) Build(ctx t.BuildContext) t.Widget {
	a.builds.Add(1)
	border := fx.Ascent(a.cue, a.theme.Border, a.theme.Warning, a.theme.Info, a.theme)
	bg := fx.Glint(a.cue, a.theme.Surface, a.theme.Success, a.theme)
	return t.Column{
		Style: t.Style{
			Width:           t.Flex(1),
			Height:          t.Flex(1),
			BackgroundColor: a.theme.Background,
			Padding:         t.EdgeInsetsAll(1),
		},
		Children: []t.Widget{
			t.Column{
				Style: t.Style{
					Width:           t.Flex(1),
					Height:          t.Cells(6),
					Padding:         t.EdgeInsetsXY(1, 0),
					BackgroundColor: bg,
					Border:          t.TallBorder(border, t.BorderTitle(" Submitted Review ")),
				},
				Children: []t.Widget{
					t.Text{Content: "Awaiting agent response", Style: t.Style{ForegroundColor: a.theme.Text}},
				},
			},
		},
	}
}

func TestUnveilZeroFlickerAndStableLayout(tt *testing.T) {
	fx.SetReducedMotion(false)
	theme := testDarkTheme()
	var builds atomic.Int32
	cue := fx.NewCue(400 * time.Millisecond)

	app := &unveilTestApp{builds: &builds, theme: theme, cue: cue}
	p := t.NewPilot(tt, app, 50, 10)
	resting := p.Buffer().Clone()
	require.Equal(tt, int32(1), builds.Load())

	// Trigger unveil: frame 0 must immediately veil the card (zero first-frame flash).
	cue.Play()
	p.Advance(0)
	frame0 := p.Buffer().Clone()
	require.Greater(tt, t.CompareBuffers(resting, frame0, 50, 10).MismatchedCells, 5, "frame 0 must be veiled")

	// Mid-animation must progress without rebuilding on every tick.
	buildsAfterMount := builds.Load()
	p.Advance(100 * time.Millisecond)
	p.Advance(100 * time.Millisecond)
	require.Equal(tt, buildsAfterMount, builds.Load(), "intermediate Unveil frames must stay paint-only")

	// After completion the original cells are restored, including their styles.
	p.Advance(300 * time.Millisecond)
	require.False(tt, cue.IsRunning())
	require.Zero(tt, t.CompareBuffers(resting, p.Buffer(), 50, 10).MismatchedCells)
}

type unveilTestApp struct {
	builds *atomic.Int32
	theme  t.ThemeData
	cue    *fx.Cue
}

func (a *unveilTestApp) Build(ctx t.BuildContext) t.Widget {
	a.builds.Add(1)
	card := t.Column{
		Style: t.Style{
			Width:           t.Flex(1),
			Padding:         t.EdgeInsetsXY(1, 0),
			BackgroundColor: a.theme.Surface,
		},
		Children: []t.Widget{
			t.Text{Content: "Updated to Round 2 · 3 files", Style: t.Style{Bold: true, ForegroundColor: a.theme.Text}},
			t.Text{Content: "Press s to view turn diff", Style: t.Style{ForegroundColor: a.theme.TextMuted}},
		},
	}
	return t.Column{
		Style: t.Style{Width: t.Flex(1), Height: t.Flex(1), BackgroundColor: a.theme.Background},
		Children: []t.Widget{
			fx.Unveil{
				Cue:      a.cue,
				Surface:  a.theme.Background,
				EdgeTint: a.theme.Primary,
				Child:    card,
			},
		},
	}
}

func TestCuesBankConcurrencyAndExclusiveReplacement(tt *testing.T) {
	fx.SetReducedMotion(false)
	bank := fx.NewCues(400 * time.Millisecond)

	c1 := bank.Play("thread-1")
	c2 := bank.Play("thread-2")
	require.NotNil(tt, c1)
	require.NotNil(tt, c2)
	require.Equal(tt, 2, bank.ActiveCount())

	// Complete thread-1; thread-2 keeps running.
	c1.Advance(450 * time.Millisecond)
	require.Nil(tt, bank.Peek("thread-1"))
	require.NotNil(tt, bank.Peek("thread-2"))
	require.Equal(tt, 1, bank.ActiveCount())

	// Exclusive play stops thread-2 and starts thread-3.
	c3 := bank.PlayExclusive("thread-3")
	require.NotNil(tt, c3)
	require.False(tt, c2.IsRunning())
	require.Equal(tt, 1, bank.ActiveCount())
	require.Equal(tt, c3, bank.Peek("thread-3"))

	// StopAll cleans up cleanly.
	bank.StopAll()
	require.Equal(tt, 0, bank.ActiveCount())
}

func TestReducedMotionDisablesPlayback(tt *testing.T) {
	defer fx.SetReducedMotion(false)

	fx.SetReducedMotion(true)
	cue := fx.NewCue(400 * time.Millisecond)
	cue.Play()
	require.False(tt, cue.IsRunning())
	require.Equal(tt, 1.0, cue.PeekProgress())

	bank := fx.NewCues(400 * time.Millisecond)
	require.Nil(tt, bank.Play("a"))
	require.Equal(tt, 0, bank.ActiveCount())

	fx.SetReducedMotion(false)
	local := fx.NewCue(400 * time.Millisecond).WithReducedMotion(true)
	local.Play()
	require.False(tt, local.IsRunning())

	tt.Setenv("ASIDE_REDUCED_MOTION", "1")
	require.True(tt, fx.ReducedMotionFromEnv("ASIDE_REDUCED_MOTION"))
}

func TestZeroValueAndTinyDimensionsSafe(tt *testing.T) {
	fx.SetReducedMotion(false)
	theme := testDarkTheme()

	var zeroCue fx.Cue
	require.False(tt, zeroCue.IsRunning())
	zeroCue.Play()
	require.True(tt, zeroCue.IsRunning())
	zeroCue.Advance(150 * time.Millisecond)

	var zeroBank fx.Cues
	require.NotNil(tt, zeroBank.Play("x"))
	zeroBank.Stop("x")

	// Tiny 1x1 dimensions must never divide by zero or panic.
	providers := []t.ColorProvider{
		fx.Prism(&zeroCue, theme.Border, theme),
		fx.PrismWash(&zeroCue, theme.Background, theme),
		fx.BeaconBackdrop(&zeroCue, theme.Primary, theme),
		fx.Ascent(&zeroCue, theme.Border, theme.Warning, theme.Info, theme),
		fx.AscentWash(&zeroCue, theme.Surface, theme.Warning, theme.Info, theme),
		fx.Glint(&zeroCue, theme.Surface, theme.Success, theme),
		fx.HorizonEdge(&zeroCue, theme.Border, theme.Primary, theme),
	}
	for _, p := range providers {
		_ = p.ColorAt(1, 1, 0, 0)
		_ = p.ColorAt(0, 0, 0, 0)
	}
}
