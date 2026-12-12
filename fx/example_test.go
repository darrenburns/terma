package fx_test

import (
	"fmt"

	t "github.com/darrenburns/terma"
	"github.com/darrenburns/terma/fx"
)

func ExampleGlint() {
	theme := t.ThemeData{
		Success:    t.Hex("#b3d68a"),
		SuccessBg:  t.Hex("#243129"),
		Background: t.Hex("#17152b"),
		Text:       t.Hex("#d8d3e8"),
	}
	seenCue := fx.NewCue(fx.DefaultGlintDuration)
	seenCue.Play()

	// Layers directly over an existing Terma gradient without rebuilding.
	base := t.NewGradient(theme.SuccessBg, theme.Background).WithAngle(90)
	headerBg := fx.Glint(seenCue, base, theme.Success, theme)
	checkFg := fx.GlintText(seenCue, theme.Success, theme.Text)

	_ = t.Row{
		Style: t.Style{BackgroundColor: headerBg},
		Children: []t.Widget{
			t.Text{Content: "✓ ", Style: t.Style{ForegroundColor: checkFg, Bold: true}},
			t.Text{Content: "internal/app/review.go"},
		},
	}
	fmt.Println(headerBg.IsSet(), checkFg.IsSet())
	// Output: true true
}

func ExamplePrism() {
	theme := t.ThemeData{
		Primary:    t.Hex("#f6ab6c"),
		Secondary:  t.Hex("#86cfe0"),
		Accent:     t.Hex("#f297b5"),
		Background: t.Hex("#17152b"),
		Surface:    t.Hex("#201d37"),
		Border:     t.Hex("#48426a"),
		Text:       t.Hex("#d8d3e8"),
	}

	// Coordinate card border, sidebar wash, and cascading reveal on one Cue.
	arrivals := fx.NewCues(fx.DefaultPrismDuration)
	arrivals.Play("thread-42")
	cue := arrivals.Peek("thread-42")

	border := fx.Prism(cue, theme.Border, theme)
	navBg := fx.PrismWash(cue, theme.Background, theme)
	card := fx.Unveil{
		Cue:     cue,
		Surface: theme.Surface,
		Window:  0.25, // Finish unveiling in the first 450ms of the 1800ms wave
		Child:   t.Text{Content: "New agent reply arrived."},
	}
	_, _, _ = border, navBg, card
	fmt.Println(arrivals.ActiveCount())
	// Output: 1
}

func ExampleAscent() {
	theme := t.ThemeData{
		Warning: t.Hex("#f3d27c"),
		Info:    t.Hex("#b7a3f0"),
		Surface: t.Hex("#201d37"),
		Border:  t.Hex("#48426a"),
		Text:    t.Hex("#d8d3e8"),
	}
	dispatch := fx.NewCue(fx.DefaultAscentDuration)
	dispatch.Play()

	border := fx.Ascent(dispatch, theme.Border, theme.Warning, theme.Info, theme)
	surface := fx.AscentWash(dispatch, theme.Surface, theme.Warning, theme.Info, theme)

	_ = t.Column{
		Style: t.Style{
			Border:          t.TallBorder(border, t.BorderTitle(" Submitted ")),
			BackgroundColor: surface,
		},
	}
	fmt.Println(border.IsSet(), surface.IsSet())
	// Output: true true
}

func ExampleBeaconOverlay() {
	theme := t.ThemeData{
		Primary: t.Hex("#f6ab6c"),
		Text:    t.Hex("#d8d3e8"),
	}
	land := fx.NewCue(fx.DefaultBeaconDuration)
	land.Play()

	_ = fx.BeaconOverlay{
		Cue:   land,
		Tint:  theme.Primary,
		Theme: theme,
		Child: t.Text{Content: "+ return store.AtomicReplace(path, payload)"},
	}
	fmt.Println(land.IsRunning())
	// Output: true
}

func ExampleConstellation() {
	load := fx.NewConstellationState(0)
	files := t.NewListState([]string{})
	// Coordinate the list reveal and its border with one timeline.
	theme, _ := t.GetTheme(t.ThemeNameRosePine)
	border := fx.Prism(load.RevealCue(), theme.Border, theme)
	_ = fx.Constellation{
		State: load,
		Child: t.Column{
			Style: t.Style{Width: t.Flex(1), Height: t.Cells(10), Border: t.RoundedBorder(border)},
			Children: []t.Widget{
				t.Text{Content: "Changed files"},
				t.List[string]{ID: "files", State: files},
			},
		},
	}

	load.Start()
	// When the request completes on the UI goroutine.
	files.SetItems([]string{"README.md", "go.mod"})
	load.Reveal()
	fmt.Println(load.RevealCue().IsRunning())
	// Output: true
}
