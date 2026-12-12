package fxdemo

import (
	"fmt"
	"time"

	t "github.com/darrenburns/terma"
	"github.com/darrenburns/terma/fx"
)

type asidePalette struct {
	data t.ThemeData
}

var studioThemes = []t.ThemeData{
	{
		Name: "lantern",
		// Indigo night, lantern amber, river cyan and blossom pink.
		Primary: t.Hex("#f6ab6c"), Secondary: t.Hex("#86cfe0"), Accent: t.Hex("#f297b5"),
		Background: t.Hex("#17152b"), Surface: t.Hex("#201d37"), SurfaceHover: t.Hex("#322e4f"),
		Surface2: t.Hex("#282441"), Surface3: t.Hex("#332f4d"),
		Text: t.Hex("#d8d3e8"), TextMuted: t.Hex("#9d97b9"), TextDisabled: t.Hex("#6f6992"),
		Border: t.Hex("#48426a"),
		Error:  t.Hex("#f07a82"), Warning: t.Hex("#f3d27c"), Success: t.Hex("#b3d68a"), Info: t.Hex("#b7a3f0"),
		SuccessBg: t.Hex("#25312d"), WarningBg: t.Hex("#332d27"), InfoBg: t.Hex("#282441"),
	},
	{
		Name:    "washi",
		IsLight: true,
		// Handmade mulberry paper, sumi ink, vermilion hanko seal, aizome indigo and plum.
		Primary: t.Hex("#b54228"), Secondary: t.Hex("#265a8e"), Accent: t.Hex("#7d387a"),
		Background: t.Hex("#f5f0e6"), Surface: t.Hex("#ede6d8"), SurfaceHover: t.Hex("#e0d7c5"),
		Surface2: t.Hex("#e4dccb"), Surface3: t.Hex("#d8cebc"),
		Text: t.Hex("#302a24"), TextMuted: t.Hex("#544c42"), TextDisabled: t.Hex("#847a6c"),
		Border: t.Hex("#bdb19d"),
		Error:  t.Hex("#b52f46"), Warning: t.Hex("#8f5a0d"), Success: t.Hex("#1d7a42"), Info: t.Hex("#196f75"),
		SuccessBg: t.Hex("#dde9dc"), WarningBg: t.Hex("#efe4cf"), InfoBg: t.Hex("#dce7e6"),
	},
	{
		Name: "kintsugi",
		// Glazed charcoal, gold seams, indigo glaze and persimmon.
		Primary: t.Hex("#e2b964"), Secondary: t.Hex("#93aee0"), Accent: t.Hex("#ef9471"),
		Background: t.Hex("#1b1a18"), Surface: t.Hex("#242220"), SurfaceHover: t.Hex("#38352f"),
		Surface2: t.Hex("#2c2a26"), Surface3: t.Hex("#36332e"),
		Text: t.Hex("#dcd5c5"), TextMuted: t.Hex("#a69e90"), TextDisabled: t.Hex("#756e62"),
		Border: t.Hex("#4d4942"),
		Error:  t.Hex("#e8818f"), Warning: t.Hex("#e5d49b"), Success: t.Hex("#9fc8a6"), Info: t.Hex("#86c3c6"),
		SuccessBg: t.Hex("#263028"), WarningBg: t.Hex("#322e24"), InfoBg: t.Hex("#242d2d"),
	},
	{
		Name: "patina",
		// Oxidized verdigris slate, patinated turquoise, burnished copper and wisteria.
		Primary: t.Hex("#6fd4c5"), Secondary: t.Hex("#e8a77d"), Accent: t.Hex("#cba5f2"),
		Background: t.Hex("#131e21"), Surface: t.Hex("#1b292d"), SurfaceHover: t.Hex("#273a40"),
		Surface2: t.Hex("#223338"), Surface3: t.Hex("#2b3f45"),
		Text: t.Hex("#c9d8dc"), TextMuted: t.Hex("#8ea6ad"), TextDisabled: t.Hex("#5d767e"),
		Border: t.Hex("#405860"),
		Error:  t.Hex("#f0878e"), Warning: t.Hex("#e6ca7a"), Success: t.Hex("#9fd490"), Info: t.Hex("#88c2f0"),
		SuccessBg: t.Hex("#1e3129"), WarningBg: t.Hex("#302d23"), InfoBg: t.Hex("#1d2b36"),
	},
	{
		Name: "night-city",
		// Rain-slicked midnight asphalt, holosign magenta, cyber cyan and acid gold.
		Primary: t.Hex("#ff6eb8"), Secondary: t.Hex("#4ce2f0"), Accent: t.Hex("#f2e063"),
		Background: t.Hex("#10111c"), Surface: t.Hex("#181a2b"), SurfaceHover: t.Hex("#252942"),
		Surface2: t.Hex("#1f2238"), Surface3: t.Hex("#282c47"),
		Text: t.Hex("#d0d6e8"), TextMuted: t.Hex("#959ebb"), TextDisabled: t.Hex("#626b8c"),
		Border: t.Hex("#444970"),
		Error:  t.Hex("#ff667d"), Warning: t.Hex("#fa9a57"), Success: t.Hex("#74e39c"), Info: t.Hex("#b096ff"),
		SuccessBg: t.Hex("#182c26"), WarningBg: t.Hex("#2d2221"), InfoBg: t.Hex("#211f36"),
	},
}

func registerStudioThemes() {
	for _, th := range studioThemes {
		th.TextOnPrimary = th.Primary.AutoText()
		th.TextOnSecondary = th.Secondary.AutoText()
		th.TextOnAccent = th.Accent.AutoText()
		th.TextOnError = th.Error.AutoText()
		th.TextOnWarning = th.Warning.AutoText()
		th.TextOnSuccess = th.Success.AutoText()
		th.TextOnInfo = th.Info.AutoText()
		th.FocusRing = th.Primary
		th.ActiveCursor = th.Primary
		if th.IsLight {
			th.Selection = th.Primary.WithAlpha(0.14)
		} else {
			th.Selection = th.Primary.WithAlpha(t.DefaultSelectionAlpha)
		}
		th.SelectionText = th.TextOnPrimary
		th.ScrollbarTrack = th.Surface
		th.ScrollbarThumb = th.Border
		th.Link = th.Primary
		t.RegisterTheme(th.Name, th)
	}
	t.SetTheme("lantern")
}

type studioApp struct {
	themeIdx      t.Signal[int]
	speedIdx      t.Signal[int] // 0 = 1×, 1 = 0.35×, 2 = 0.15×
	strengthPct   t.Signal[int] // 25..100
	reducedMotion t.Signal[bool]
	lastTriggered t.Signal[string]
	submitted     t.Signal[bool]
	fileSeen      t.Signal[bool]
	resolved      t.Signal[bool]
	roundVisible  t.Signal[bool]
	arrived       t.Signal[bool]
	termWidth     t.Signal[int]

	// Reusable Terma/fx Cues (one per animation showcase)
	beaconCue *fx.Cue
	ascentCue *fx.Cue
	glintCue  *fx.Cue
	unveilCue *fx.Cue
	prismCue  *fx.Cue

	// Terma's existing looping Shimmer for "awaiting agent"
	awaitingShimmer *t.ShimmerState

	split *t.SplitPaneState
	// Tour sequence step timer
	tourAnim *t.Animation[float64]
}

var speedScales = []float64{1.0, 2.8, 6.0}
var speedLabels = []string{"1×", "0.35×", "0.15×"}

func newStudioApp() *studioApp {
	registerStudioThemes()
	reduced := fx.ReducedMotion() || fx.ReducedMotionFromEnv("ASIDE_REDUCED_MOTION")
	fx.SetReducedMotion(reduced)

	shimmer := t.NewShimmerState(2 * time.Second)
	if !reduced {
		shimmer.Start()
	}

	return &studioApp{
		themeIdx:        t.NewSignal(0),
		speedIdx:        t.NewSignal(0),
		strengthPct:     t.NewSignal(100),
		reducedMotion:   t.NewSignal(reduced),
		lastTriggered:   t.NewSignal("Press 1–5 to preview an effect · Space for a guided tour"),
		submitted:       t.NewSignal(false),
		fileSeen:        t.NewSignal(true),
		resolved:        t.NewSignal(true),
		roundVisible:    t.NewSignal(true),
		arrived:         t.NewSignal(true),
		termWidth:       t.NewSignal(120),
		beaconCue:       fx.NewCue(fx.DefaultBeaconDuration),
		ascentCue:       fx.NewCue(fx.DefaultAscentDuration),
		glintCue:        fx.NewCue(fx.DefaultGlintDuration),
		unveilCue:       fx.NewCue(fx.DefaultUnveilDuration),
		prismCue:        fx.NewCue(fx.DefaultPrismDuration),
		awaitingShimmer: shimmer,
		split:           t.NewSplitPaneState(0.28),
	}
}

func (a *studioApp) scaled(d time.Duration) time.Duration {
	scale := speedScales[a.speedIdx.Peek()]
	return time.Duration(float64(d) * scale)
}

func (a *studioApp) strength() float64 {
	return float64(a.strengthPct.Get()) / 100.0
}

func (a *studioApp) stopTour() {
	if a.tourAnim != nil {
		a.tourAnim.Stop()
		a.tourAnim = nil
	}
}

func (a *studioApp) triggerBeacon() {
	a.stopTour()
	a.beaconCue.PlayFor(a.scaled(fx.DefaultBeaconDuration))
	a.lastTriggered.Set("1 · Beacon · Highlight the lines you jumped to")
}

func (a *studioApp) triggerAscent() {
	a.stopTour()
	a.submitted.Set(true)
	a.ascentCue.PlayFor(a.scaled(fx.DefaultAscentDuration))
	a.lastTriggered.Set("2 · Ascent · Show a draft moving into review")
}

func (a *studioApp) triggerGlint() {
	a.stopTour()
	a.fileSeen.Set(true)
	a.resolved.Set(true)
	a.glintCue.PlayFor(a.scaled(fx.DefaultGlintDuration))
	a.lastTriggered.Set("3 · Glint · Mark the file as seen and the thread as resolved")
}

func (a *studioApp) triggerUnveil() {
	a.stopTour()
	a.roundVisible.Set(true)
	a.unveilCue.PlayFor(a.scaled(fx.DefaultUnveilDuration))
	a.lastTriggered.Set("4 · Unveil · Reveal the new round and comment field")
}

func (a *studioApp) triggerPrism() {
	a.stopTour()
	a.arrived.Set(true)
	a.prismCue.PlayFor(a.scaled(fx.DefaultPrismDuration))
	a.lastTriggered.Set("5 · Prism · Announce a reply in the thread and sidebar")
}

func (a *studioApp) playTour() {
	a.stopTour()
	if a.reducedMotion.Peek() {
		return
	}
	a.beaconCue.PlayFor(a.scaled(fx.DefaultBeaconDuration))
	a.lastTriggered.Set("Tour · 1/5 Beacon → Ascent → Glint → Unveil → Prism")

	step := 0
	var next func()
	next = func() {
		step++
		var wait time.Duration
		switch step {
		case 1:
			a.submitted.Set(true)
			a.ascentCue.PlayFor(a.scaled(fx.DefaultAscentDuration))
			a.lastTriggered.Set("Tour · 2/5 Ascent (Submit review handoff)")
			wait = a.scaled(900 * time.Millisecond)
		case 2:
			a.fileSeen.Set(true)
			a.resolved.Set(true)
			a.glintCue.PlayFor(a.scaled(fx.DefaultGlintDuration))
			a.lastTriggered.Set("Tour · 3/5 Glint (Seen file + Resolved thread)")
			wait = a.scaled(720 * time.Millisecond)
		case 3:
			a.roundVisible.Set(true)
			a.unveilCue.PlayFor(a.scaled(fx.DefaultUnveilDuration))
			a.lastTriggered.Set("Tour · 4/5 Unveil (Round update banner)")
			wait = a.scaled(600 * time.Millisecond)
		case 4:
			a.arrived.Set(true)
			a.prismCue.PlayFor(a.scaled(fx.DefaultPrismDuration))
			a.lastTriggered.Set("Tour · 5/5 Prism (Incoming reply)")
			a.tourAnim = nil
			return
		default:
			a.tourAnim = nil
			return
		}
		a.tourAnim = t.NewAnimation(t.AnimationConfig[float64]{
			From:       0,
			To:         1,
			Duration:   wait,
			OnComplete: next,
		})
		a.tourAnim.Start()
	}

	a.tourAnim = t.NewAnimation(t.AnimationConfig[float64]{
		From:       0,
		To:         1,
		Duration:   a.scaled(760 * time.Millisecond),
		OnComplete: next,
	})
	a.tourAnim.Start()
}

func (a *studioApp) cycleTheme() {
	next := (a.themeIdx.Peek() + 1) % len(studioThemes)
	a.themeIdx.Set(next)
	t.SetTheme(studioThemes[next].Name)
}

func (a *studioApp) cycleSpeed() {
	next := (a.speedIdx.Peek() + 1) % len(speedScales)
	a.speedIdx.Set(next)
}

func (a *studioApp) adjustStrength(delta int) {
	v := a.strengthPct.Peek() + delta
	if v < 25 {
		v = 25
	}
	if v > 100 {
		v = 100
	}
	a.strengthPct.Set(v)
}

func (a *studioApp) toggleReducedMotion() {
	next := !a.reducedMotion.Peek()
	a.reducedMotion.Set(next)
	fx.SetReducedMotion(next)
	if next {
		a.stop()
		a.lastTriggered.Set("Reduced motion ON — all one-shot cues and shimmers stay at rest")
	} else {
		a.awaitingShimmer.Start()
		a.lastTriggered.Set("Reduced motion OFF — press 1–5 or Space to preview")
	}
}

func (a *studioApp) Keybinds() []t.Keybind {
	return []t.Keybind{
		{Key: "1", Name: "Beacon", Action: a.triggerBeacon},
		{Key: "g", Hidden: true, Action: a.triggerBeacon},
		{Key: "2", Name: "Ascent", Action: a.triggerAscent},
		{Key: "f", Hidden: true, Action: a.triggerAscent},
		{Key: "3", Name: "Glint", Action: a.triggerGlint},
		{Key: "m", Hidden: true, Action: a.triggerGlint},
		{Key: "x", Hidden: true, Action: a.triggerGlint},
		{Key: "4", Name: "Unveil", Action: a.triggerUnveil},
		{Key: "u", Hidden: true, Action: a.triggerUnveil},
		{Key: "5", Name: "Prism", Action: a.triggerPrism},
		{Key: " ", Name: "Tour", Action: a.playTour},
		{Key: "s", Name: "Speed", Action: a.cycleSpeed},
		{Key: "t", Name: "Theme", Action: a.cycleTheme},
		{Key: "+", Name: "Strength+", Action: func() { a.adjustStrength(25) }},
		{Key: "=", Hidden: true, Action: func() { a.adjustStrength(25) }},
		{Key: "-", Name: "Strength-", Action: func() { a.adjustStrength(-25) }},
		{Key: "r", Name: "Reduced", Action: a.toggleReducedMotion},
		{Key: "q", Name: "Quit", Action: t.Quit},
	}
}

type studioRoot struct {
	t.Column
	app *studioApp
}

// In narrow terminals there is no split pane to receive keyboard input.
// Keep the review controls reachable when nested inside terma-demos.
func (r studioRoot) IsFocusable() bool     { return r.app.termWidth.Peek() < studioSplitWidth }
func (r studioRoot) OnKey(t.KeyEvent) bool { return false }

const studioSplitWidth = 100

func (r studioRoot) Build(t.BuildContext) t.Widget { return r }
func (r studioRoot) ChildWidgets() []t.Widget      { return r.Children }
func (r studioRoot) OnLayout(_ t.BuildContext, m t.LayoutMetrics) {
	w := m.Box().ContentWidth()
	if w > 0 && w != r.app.termWidth.Peek() {
		r.app.termWidth.Set(w)
	}
}

func (a *studioApp) Build(ctx t.BuildContext) t.Widget {
	_ = a.themeIdx.Get()
	theme := ctx.Theme()
	strength := a.strength()
	narrow := a.termWidth.Get() < studioSplitWidth

	header := a.buildHeader(theme, narrow)
	viewer := a.buildViewer(theme, strength, narrow)
	footer := a.buildFooter(theme, narrow)

	var body t.Widget = viewer
	if !narrow {
		sidebar := a.buildSidebar(theme, strength)
		body = t.SplitPane{
			ID:                     "studio-split",
			State:                  a.split,
			Orientation:            t.SplitHorizontal,
			MinPaneSize:            22,
			DividerSize:            1,
			DividerChar:            "▏",
			DividerForeground:      theme.Border,
			DividerFocusForeground: theme.Primary,
			DividerBackground:      theme.Background,
			DividerFocusBackground: theme.Background,
			First:                  sidebar,
			Second:                 viewer,
			Style:                  t.Style{Width: t.Flex(1), Height: t.Flex(1)},
		}
	}

	return studioRoot{
		app: a,
		Column: t.Column{
			ID:    "studio-review",
			Style: t.Style{Width: t.Flex(1), Height: t.Flex(1), BackgroundColor: theme.Background},
			Children: []t.Widget{
				t.Dock{
					Style:  t.Style{Width: t.Flex(1), Height: t.Flex(1)},
					Top:    []t.Widget{header},
					Body:   body,
					Bottom: []t.Widget{footer},
				},
			},
		},
	}
}

func (a *studioApp) buildHeader(theme t.ThemeData, narrow bool) t.Widget {
	brand := t.Label("Aside", t.LabelPrimary, theme)
	brand.Style.Bold = true

	location := t.Text{
		Spans: []t.Span{
			t.ColorSpan("aside", theme.TextMuted),
			t.ColorSpan(" ▸ ", theme.TextDisabled),
			t.StyledSpan("feat/terma-fx", t.SpanStyle{Foreground: theme.Text, Bold: true}),
			t.ColorSpan(" → main", theme.TextMuted),
		},
		Style: t.Style{Width: t.Flex(1)},
	}
	if narrow {
		location = t.Text{
			Spans: []t.Span{t.StyledSpan("feat/terma-fx", t.SpanStyle{Foreground: theme.Text, Bold: true})},
			Style: t.Style{Width: t.Flex(1)},
		}
	}

	speed := speedLabels[a.speedIdx.Get()]
	strength := a.strengthPct.Get()
	themeName := studioThemes[a.themeIdx.Get()].Name
	motionBadge := "motion"
	motionColor := theme.Success
	if a.reducedMotion.Get() {
		motionBadge = "reduced"
		motionColor = theme.Warning
	}

	controls := t.Row{
		Spacing: 1,
		Children: []t.Widget{
			t.Text{
				ID:    "btn-speed",
				Click: func(t.MouseEvent) { a.cycleSpeed() },
				Spans: []t.Span{
					t.ColorSpan("s ", theme.Primary),
					t.ColorSpan(speed, theme.Text),
				},
				Style: t.Style{Padding: t.EdgeInsetsXY(1, 0), BackgroundColor: theme.Surface3, Pointer: t.PointerPointer},
			},
			t.Text{
				ID:    "btn-strength",
				Click: func(t.MouseEvent) { a.adjustStrength(-25) },
				Spans: []t.Span{
					t.ColorSpan(fmt.Sprintf("%d%%", strength), theme.TextMuted),
				},
				Style: t.Style{Padding: t.EdgeInsetsXY(1, 0), BackgroundColor: theme.Surface3, Pointer: t.PointerPointer},
			},
			t.Text{
				ID:    "btn-theme",
				Click: func(t.MouseEvent) { a.cycleTheme() },
				Spans: []t.Span{
					t.ColorSpan("t ", theme.Primary),
					t.StyledSpan(themeName, t.SpanStyle{Foreground: theme.Secondary, Bold: true}),
				},
				Style: t.Style{Padding: t.EdgeInsetsXY(1, 0), BackgroundColor: theme.Surface3, Pointer: t.PointerPointer},
			},
			t.Text{
				ID:    "btn-reduced",
				Click: func(t.MouseEvent) { a.toggleReducedMotion() },
				Spans: []t.Span{
					t.ColorSpan("r ", theme.Primary),
					t.ColorSpan(motionBadge, motionColor),
				},
				Style: t.Style{Padding: t.EdgeInsetsXY(1, 0), BackgroundColor: theme.Surface3, Pointer: t.PointerPointer},
			},
		},
	}

	return t.Row{
		ID:      "studio-header",
		Spacing: 1,
		Style:   t.Style{Width: t.Flex(1), BackgroundColor: theme.Surface2},
		Children: []t.Widget{
			brand,
			location,
			controls,
		},
	}
}

func (a *studioApp) buildSidebar(theme t.ThemeData, strength float64) t.Widget {
	fileRow := func(badge string, badgeColor t.Color, name string, seen, active bool, add, del int) t.Widget {
		bg := t.Color{}
		nameFg := theme.Text
		if active {
			bg = theme.ActiveCursor.WithAlpha(0.24)
		}
		if seen {
			nameFg = theme.TextMuted
		}
		return t.Row{
			Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsets{Left: 1, Right: 1}, BackgroundColor: bg},
			Children: []t.Widget{
				t.Text{
					Spans: []t.Span{
						t.StyledSpan(badge+" ", t.SpanStyle{Foreground: badgeColor, Bold: true}),
						t.StyledSpan(name, t.SpanStyle{Foreground: nameFg, Strikethrough: seen}),
					},
					Style: t.Style{Width: t.Flex(1)},
				},
				t.Text{
					Spans: []t.Span{
						t.ColorSpan(fmt.Sprintf("+%d", add), theme.Success),
						t.PlainSpan(" "),
						t.ColorSpan(fmt.Sprintf("−%d", del), theme.Error),
					},
				},
			},
		}
	}

	// Sidebar Comments entry 1: coordinates with Prism (PrismWash + Unveil).
	prismBg := fx.PrismWash(a.prismCue, theme.Background, theme).WithStrength(strength)
	prismEntryInner := t.Column{
		Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsets{Left: 1, Right: 1}},
		Children: []t.Widget{
			t.Row{
				Style: t.Style{Width: t.Flex(1)},
				Children: []t.Widget{
					t.Text{
						Spans: []t.Span{
							t.ColorSpan("● ", theme.Accent),
							t.ColorSpan("Atomic store lock", theme.Text),
						},
						Style: t.Style{Width: t.Flex(1)},
					},
					t.Spacer{Width: t.Cells(1)},
					t.Text{Content: "new", Style: t.Style{ForegroundColor: theme.Accent}},
				},
			},
			t.Text{
				Spans: []t.Span{
					t.ColorSpan("  ↳ ", theme.TextMuted),
					t.ColorSpan("agent: ", theme.Secondary),
					t.ColorSpan("Lock acquired", theme.TextMuted),
				},
				Style: t.Style{Width: t.Flex(1)},
			},
		},
	}
	prismEntry := t.Column{
		ID:    "nav-prism-entry",
		Click: func(t.MouseEvent) { a.triggerPrism() },
		Style: t.Style{Width: t.Flex(1), BackgroundColor: prismBg, Pointer: t.PointerPointer},
		Children: []t.Widget{
			fx.Unveil{
				Cue:     a.prismCue,
				Surface: prismBg,
				Window:  0.18,
				Cascade: 0.15,
				Child:   prismEntryInner,
			},
		},
	}

	// Sidebar Comments entry 2: awaiting agent (existing t.Shimmer)
	awaitingStatus := t.Text{
		Content: "awaiting",
		Style: t.Style{
			ForegroundColor: t.Shimmer{
				State:     a.awaitingShimmer,
				Base:      theme.Info.Blend(theme.Background, 0.30),
				Highlight: theme.Text,
				BandWidth: 6,
			},
		},
	}
	if !a.submitted.Get() {
		awaitingStatus = t.Text{Content: "pending", Style: t.Style{ForegroundColor: theme.Warning}}
	}
	draftDot := theme.Warning
	if a.submitted.Get() {
		draftDot = theme.Info
	}
	ascentNavEntry := t.Column{
		ID:    "nav-ascent-entry",
		Click: func(t.MouseEvent) { a.triggerAscent() },
		Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsets{Left: 1, Right: 1}, Pointer: t.PointerPointer},
		Children: []t.Widget{
			t.Row{
				Style: t.Style{Width: t.Flex(1)},
				Children: []t.Widget{
					t.Text{
						Spans: []t.Span{
							t.ColorSpan("● ", draftDot),
							t.ColorSpan("Stale data", theme.Text),
						},
						Style: t.Style{Width: t.Flex(1)},
					},
					t.Spacer{Width: t.Cells(1)},
					awaitingStatus,
				},
			},
			t.Text{Content: "  L48–50 · feedback", Style: t.Style{ForegroundColor: theme.TextMuted}},
		},
	}

	// Sidebar Comments entry 3: resolved
	resolvedNavEntry := t.Column{
		ID:    "nav-glint-entry",
		Click: func(t.MouseEvent) { a.triggerGlint() },
		Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsets{Left: 1, Right: 1}, Pointer: t.PointerPointer},
		Children: []t.Widget{
			t.Row{
				Style: t.Style{Width: t.Flex(1)},
				Children: []t.Widget{
					t.Text{
						Spans: []t.Span{
							t.ColorSpan("○ ", theme.TextMuted),
							t.ColorSpan("Nil check", theme.TextMuted),
						},
						Style: t.Style{Width: t.Flex(1)},
					},
					t.Text{Content: "resolved", Style: t.Style{ForegroundColor: theme.Success}},
				},
			},
			t.Text{Content: "  L54–56 · finding", Style: t.Style{ForegroundColor: theme.TextMuted}},
		},
	}

	return t.Column{
		Style: t.Style{Width: t.Flex(1), Height: t.Flex(1), BackgroundColor: theme.Background, Padding: t.EdgeInsets{Top: 1}},
		Children: []t.Widget{
			t.Row{
				Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsetsXY(1, 0)},
				Children: []t.Widget{
					t.Text{Content: "Changes · 4", Style: t.Style{Width: t.Flex(1), ForegroundColor: theme.TextMuted}},
					t.Text{Spans: []t.Span{t.ColorSpan("+233 ", theme.Success), t.ColorSpan("−110", theme.Error)}},
				},
			},
			t.Text{Content: " 2/4 seen · 50%", Style: t.Style{ForegroundColor: theme.Success}},
			t.Spacer{Height: t.Cells(1)},
			fileRow("M", theme.Warning, "review.go", a.fileSeen.Get(), true, 42, 11),
			fileRow("M", theme.Warning, "arrival.go", true, false, 18, 96),
			fileRow("A", theme.Success, "fx/beacon.go", false, false, 164, 0),
			fileRow("M", theme.Warning, "status_bar.go", false, false, 9, 3),
			t.Spacer{Height: t.Cells(1)},
			t.Row{
				Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsetsXY(1, 0), BackgroundColor: theme.Surface2},
				Children: []t.Widget{
					t.Text{Content: "Comments", Style: t.Style{Bold: true, ForegroundColor: theme.Text, Width: t.Flex(1)}},
					t.Text{Content: "1 new · 2 open", Style: t.Style{ForegroundColor: theme.TextMuted}},
				},
			},
			t.Spacer{Height: t.Cells(1)},
			prismEntry,
			t.Spacer{Height: t.Cells(1)},
			ascentNavEntry,
			t.Spacer{Height: t.Cells(1)},
			resolvedNavEntry,
		},
	}
}

func (a *studioApp) buildViewer(theme t.ThemeData, strength float64, narrow bool) t.Widget {
	// 1) File Title Bar — Animation #3: Glint + GlintText over Aside's seen gradient!
	var titleBase t.ColorProvider = theme.Surface
	if a.fileSeen.Get() {
		titleBase = t.NewGradient(theme.SuccessBg, theme.Background).WithAngle(90)
	}
	titleBg := fx.Glint(a.glintCue, titleBase, theme.Success, theme).WithStrength(strength)
	checkFg := fx.GlintText(a.glintCue, theme.Success, theme.Text).WithStrength(strength)

	titleBar := t.Row{
		ID:    "viewer-title-glint",
		Click: func(t.MouseEvent) { a.triggerGlint() },
		Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsetsXY(1, 0), BackgroundColor: titleBg, Pointer: t.PointerPointer},
		Children: []t.Widget{
			t.Text{Content: "✓ ", Style: t.Style{ForegroundColor: checkFg, Bold: true}},
			t.Text{Content: "internal/app/review.go", Style: t.Style{Width: t.Flex(1), Bold: true, ForegroundColor: theme.Text}},
			t.Text{Spans: []t.Span{
				t.ColorSpan("+42 ", theme.Success),
				t.ColorSpan("−11", theme.Error),
				t.ColorSpan("  1/4", theme.TextMuted),
			}},
		},
	}

	// 2) Round Update Banner — Animation #4: Unveil (cascading curtain + horizon edge tint)!
	roundBannerRaw := t.Row{
		ID:      "viewer-round-unveil",
		Spacing: 2,
		Click:   func(t.MouseEvent) { a.triggerUnveil() },
		Style:   t.Style{Width: t.Flex(1), Padding: t.EdgeInsetsXY(1, 0), BackgroundColor: theme.Surface.Blend(theme.Primary, 0.12), Pointer: t.PointerPointer},
		Children: []t.Widget{
			t.Text{Content: "Updated to Round 2 · 4 files, 2 replies", Style: t.Style{Width: t.Flex(1), Bold: true, ForegroundColor: theme.Text}},
			t.Text{Content: "4 replay Unveil", Style: t.Style{ForegroundColor: theme.TextMuted}},
		},
	}
	roundBanner := fx.Unveil{
		Cue:          a.unveilCue,
		Surface:      theme.Background,
		Direction:    fx.RevealLeftToRight,
		Cascade:      0.32,
		EdgeTint:     theme.Primary,
		EdgeStrength: strength,
		Child:        roundBannerRaw,
	}

	// 3) Diff Code Section — Animation #1: Beacon (landing halo over live syntax-highlighted lines)!
	diffAddBg := theme.Background.Blend(theme.Success, 0.10)
	diffDelBg := theme.Background.Blend(theme.Error, 0.10)
	codeLine := func(oldN, newN, sign, code string, bg t.Color, signColor t.Color) t.Widget {
		return t.Row{
			Style: t.Style{Width: t.Flex(1), BackgroundColor: bg},
			Children: []t.Widget{
				t.Text{Content: fmt.Sprintf(" %3s %3s ", oldN, newN), Style: t.Style{ForegroundColor: theme.TextDisabled}},
				t.Text{Content: sign + " ", Style: t.Style{ForegroundColor: signColor, Bold: sign != " "}},
				t.Text{Content: code, Style: t.Style{Width: t.Flex(1), ForegroundColor: theme.Text}},
			},
		}
	}

	landedBlock := t.Column{
		ID:    "diff-beacon-target",
		Click: func(t.MouseEvent) { a.triggerBeacon() },
		Style: t.Style{Width: t.Flex(1), Pointer: t.PointerPointer},
		Children: []t.Widget{
			codeLine("48", "", "-", "if err := os.WriteFile(path, data, 0600); err != nil {", diffDelBg, theme.Error),
			codeLine("", "48", "+", "if err := s.atomicReplace(path, data); err != nil {", diffAddBg, theme.Success),
			codeLine("", "49", "+", "    return fmt.Errorf(\"persist review: %w\", err)", diffAddBg, theme.Success),
		},
	}
	landedWithBeacon := fx.BeaconOverlay{
		Cue:      a.beaconCue,
		Tint:     theme.Primary,
		Theme:    theme,
		Strength: strength,
		Child:    landedBlock,
	}

	// 4) Inline Comment Card — Animation #2: Ascent (Submit review handoff Warning -> Info)!
	ascentRestBorder := theme.Border.Blend(theme.Warning, 0.50)
	ascentRightTitle := "[$Warning]pending[/]"
	ascentBodyNote := t.Text{Content: "Press 2 to submit this draft for review.", Style: t.Style{ForegroundColor: theme.TextMuted}}
	if a.submitted.Get() {
		ascentRestBorder = theme.Border.Blend(theme.Info, 0.45)
		ascentRightTitle = "[$Info]awaiting agent[/]"
		ascentBodyNote = t.Text{
			Content: "Waiting for agent response…",
			Style: t.Style{
				ForegroundColor: t.Shimmer{
					State:     a.awaitingShimmer,
					Base:      theme.Info.Blend(theme.Surface, 0.30),
					Highlight: theme.Text,
					BandWidth: 8,
				},
			},
		}
	}
	ascentBorder := fx.Ascent(a.ascentCue, ascentRestBorder, theme.Warning, theme.Info, theme).WithStrength(strength)
	ascentSurface := fx.AscentWash(a.ascentCue, theme.Surface, theme.Warning, theme.Info, theme).WithStrength(strength)

	ascentCard := t.Column{
		ID:    "card-ascent",
		Click: func(t.MouseEvent) { a.triggerAscent() },
		Style: t.Style{
			Width:           t.Flex(1),
			Padding:         t.EdgeInsets{Left: 1, Right: 1},
			BackgroundColor: ascentSurface,
			Border: t.TallBorder(
				ascentBorder,
				t.BorderTitleMarkup("[b $Text]Feedback[/] [$TextMuted]· L48–49 · you[/]"),
				t.BorderTitleRightMarkup(ascentRightTitle+" [$TextMuted](2 Ascent)[/]"),
			),
			Pointer: t.PointerPointer,
		},
		Children: []t.Widget{
			t.Text{Content: "Good switch to atomicReplace — let's also fsync the parent dir on POSIX.", Wrap: t.WrapSoft, Style: t.Style{ForegroundColor: theme.Text}},
			ascentBodyNote,
		},
	}

	// 5) Collapsed Resolved Bar — Animation #3: Glint + GlintText!
	resolvedBg := fx.Glint(a.glintCue, theme.Surface, theme.Success, theme).WithStrength(strength)
	resolvedBadgeFg := fx.GlintText(a.glintCue, theme.Success, theme.Text).WithStrength(strength)
	resolvedBar := t.Row{
		ID:    "bar-resolved-glint",
		Click: func(t.MouseEvent) { a.triggerGlint() },
		Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsets{Right: 1}, BackgroundColor: resolvedBg, Pointer: t.PointerPointer},
		Children: []t.Widget{
			t.Text{Content: "▎", Style: t.Style{ForegroundColor: theme.Success}},
			t.Text{
				Spans: []t.Span{
					t.ColorSpan(" ▸ ", theme.Success),
					t.ColorSpan("Finding · L54–56 · ", theme.TextMuted),
					t.ColorSpan("Check for a nil snapshot", theme.TextMuted),
				},
				Style: t.Style{Width: t.Flex(1)},
			},
			t.Text{Content: " RESOLVED ", Style: t.Style{Bold: true, ForegroundColor: resolvedBadgeFg, BackgroundColor: theme.Background}},
		},
	}

	// Coordinate the incoming reply with the sidebar.
	prismBorder := fx.Prism(a.prismCue, theme.Border.Blend(theme.Accent, 0.45), theme).WithStrength(strength)
	prismCardContent := t.Column{
		Style: t.Style{Width: t.Flex(1)},
		Children: []t.Widget{
			t.Text{Content: "The writer now takes the lock before renaming the temporary file. I added a test with two concurrent writers.", Wrap: t.WrapSoft, Style: t.Style{ForegroundColor: theme.Text}},
			t.Row{
				Spacing: 2,
				Children: []t.Widget{
					t.Text{Content: "x Resolve thread", Style: t.Style{ForegroundColor: theme.TextMuted}},
					t.Text{Content: "5 Replay Prism", Style: t.Style{ForegroundColor: theme.Accent}},
				},
			},
		},
	}
	prismCard := t.Column{
		ID:    "card-prism",
		Click: func(t.MouseEvent) { a.triggerPrism() },
		Style: t.Style{
			Width:           t.Flex(1),
			Padding:         t.EdgeInsets{Left: 1, Right: 1},
			BackgroundColor: theme.Surface,
			Border: t.TallBorder(
				prismBorder,
				t.BorderTitleMarkup("[b $Accent]Agent Reply[/] [$TextMuted]· L62–65 · claude[/]"),
				t.BorderTitleRightMarkup("[$Accent]● new[/] [$TextMuted](5 Prism)[/]"),
			),
			Pointer: t.PointerPointer,
		},
		Children: []t.Widget{
			fx.Unveil{
				Cue:     a.prismCue,
				Surface: theme.Surface,
				Window:  0.25,
				Cascade: 0.22,
				Child:   prismCardContent,
			},
		},
	}

	// Unveil card hint — shows HorizonEdge accompanying Unveil on a freshly opened composer!
	composerBorder := fx.HorizonEdge(a.unveilCue, theme.Border.Blend(theme.Primary, 0.45), theme.Secondary, theme).WithStrength(strength)
	composerCard := t.Column{
		ID:    "card-unveil-composer",
		Click: func(t.MouseEvent) { a.triggerUnveil() },
		Style: t.Style{
			Width:           t.Flex(1),
			Padding:         t.EdgeInsets{Left: 1, Right: 1},
			BackgroundColor: theme.Surface,
			Border: t.TallBorder(
				composerBorder,
				t.BorderTitleMarkup("[b $Primary]New comment[/] [$TextMuted]· L68 · HorizonEdge + Unveil[/]"),
				t.BorderTitleRightMarkup("[$TextMuted]4 Replay Unveil[/]"),
			),
			Pointer: t.PointerPointer,
		},
		Children: []t.Widget{
			fx.Unveil{
				Cue:          a.unveilCue,
				Surface:      theme.Surface,
				Direction:    fx.RevealTopDown,
				Cascade:      0.28,
				EdgeTint:     theme.Secondary,
				EdgeStrength: strength,
				Child: t.Column{
					Style: t.Style{Width: t.Flex(1)},
					Children: []t.Widget{
						t.Text{Content: "Add a comment on this line…", Style: t.Style{ForegroundColor: theme.TextMuted}},
					},
				},
			},
		},
	}

	sectionPad := t.EdgeInsets{Left: 1, Right: 1}
	return t.Column{
		Style: t.Style{Width: t.Flex(1), Height: t.Flex(1), BackgroundColor: theme.Background},
		Children: []t.Widget{
			titleBar,
			roundBanner,
			t.Column{
				Spacing: 1,
				Style:   t.Style{Width: t.Flex(1), Height: t.Flex(1), Padding: sectionPad},
				Children: []t.Widget{
					t.Column{
						Style: t.Style{Width: t.Flex(1)},
						Children: []t.Widget{
							t.Text{Content: " @@ -47,5 +47,7 @@ func (s *Store) Save(review *Review) error", Style: t.Style{Width: t.Flex(1), ForegroundColor: theme.TextMuted, BackgroundColor: theme.Surface2}},
							codeLine("47", "47", " ", "data, err := json.MarshalIndent(review, \"\", \"  \")", theme.Background, theme.TextDisabled),
							landedWithBeacon,
							codeLine("50", "51", " ", "return nil", theme.Background, theme.TextDisabled),
						},
					},
					ascentCard,
					resolvedBar,
					prismCard,
					composerCard,
				},
			},
		},
	}
}

func (a *studioApp) buildFooter(theme t.ThemeData, narrow bool) t.Widget {
	pill := func(id, key, label string, accent t.Color, action func()) t.Widget {
		return t.Text{
			ID:    id,
			Click: func(t.MouseEvent) { action() },
			Spans: []t.Span{
				t.StyledSpan(key, t.SpanStyle{Foreground: accent, Bold: true}),
				t.ColorSpan(" "+label, theme.Text),
			},
			Style: t.Style{Padding: t.EdgeInsetsXY(1, 0), BackgroundColor: theme.Surface3, Pointer: t.PointerPointer},
		}
	}

	bar := t.Row{
		Spacing: 1,
		Style:   t.Style{Width: t.Flex(1), BackgroundColor: theme.Surface2, Padding: t.EdgeInsetsXY(1, 0)},
		Children: []t.Widget{
			pill("btn-beacon", "1", "Beacon", theme.Primary, a.triggerBeacon),
			pill("btn-ascent", "2", "Ascent", theme.Warning, a.triggerAscent),
			pill("btn-glint", "3", "Glint", theme.Success, a.triggerGlint),
			pill("btn-unveil", "4", "Unveil", theme.Secondary, a.triggerUnveil),
			pill("btn-prism", "5", "Prism", theme.Accent, a.triggerPrism),
			pill("btn-tour", "Space", "Tour", theme.Primary, a.playTour),
		},
	}

	status := t.Row{
		Style: t.Style{Width: t.Flex(1), BackgroundColor: theme.Surface, Padding: t.EdgeInsetsXY(1, 0)},
		Children: []t.Widget{
			t.Text{Content: a.lastTriggered.Get(), Style: t.Style{Width: t.Flex(1), ForegroundColor: theme.TextMuted}},
		},
	}
	if narrow {
		return bar
	}
	return t.Column{
		Style:    t.Style{Width: t.Flex(1)},
		Children: []t.Widget{status, bar},
	}
}

func (a *studioApp) stop() {
	a.stopTour()
	a.beaconCue.Stop()
	a.ascentCue.Stop()
	a.glintCue.Stop()
	a.unveilCue.Stop()
	a.prismCue.Stop()
	a.awaitingShimmer.Stop()
}
