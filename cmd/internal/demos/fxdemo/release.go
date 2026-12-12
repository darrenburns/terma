package fxdemo

import (
	"fmt"
	"time"

	t "github.com/darrenburns/terma"
	"github.com/darrenburns/terma/cmd/internal/demokit"
	"github.com/darrenburns/terma/fx"
)

type demo struct {
	tabs        *t.TabState
	scroll      *t.ScrollState
	tasks       []task
	branch, tag *t.TextInputState
	speed       t.Signal[int]
	stars       *fx.ConstellationState
	wait        *t.Animation[float64]
	line        *fx.ElasticUnderline
	ring        *fx.FocusTransfer
}

type task struct {
	id    string
	label string
	check *t.CheckboxState
	glow  *fx.Cue
}

type result struct {
	name, detail string
	size         float64
}

var resultsByTab = map[string][]result{
	"changes": {
		{name: "web", detail: "Redesign the project switcher"},
		{name: "api", detail: "Cache repository statistics"},
		{name: "cli", detail: "Preserve colours in piped output"},
		{name: "docs", detail: "Add a guide to keyboard shortcuts"},
	},
	"builds": {
		{name: "linux / arm64", size: 12.8},
		{name: "linux / amd64", size: 13.4},
		{name: "macOS / arm64", size: 12.1},
		{name: "macOS / amd64", size: 13.0},
	},
	"checks": {
		{name: "✓  Format and lint", detail: "4s"},
		{name: "✓  Unit tests", detail: "31s"},
		{name: "✓  Integration tests", detail: "46s"},
		{name: "✓  Build all targets", detail: "18s"},
	},
	"activity": {
		{name: "10:12", detail: "Mira pushed four commits"},
		{name: "10:14", detail: "Sam reviewed the changes"},
		{name: "10:18", detail: "Inez merged the release branch"},
		{name: "10:21", detail: "CI finished building artifacts"},
	},
}

func resultPanel(key string, theme t.ThemeData) t.Widget {
	panel := t.Column{Style: t.Style{Width: t.Flex(1), Padding: t.EdgeInsetsXY(2, 1), BackgroundColor: theme.Surface}}
	for _, item := range resultsByTab[key] {
		row := t.Row{Spacing: 2, Style: t.Style{Width: t.Flex(1)}}
		name := t.Text{Content: item.name, Style: t.Style{Width: t.Cells(6), ForegroundColor: theme.Primary}}
		detail := t.Text{Content: item.detail}
		switch key {
		case "builds":
			name.Style.Width = t.Cells(14)
			detail.Content = fmt.Sprintf("%.1f MB", item.size)
			row.Children = []t.Widget{name, t.ProgressBar{Progress: item.size / 16, FilledColor: theme.Primary, UnfilledColor: theme.Border}, detail}
		case "checks":
			name.Style.Width = t.Auto
			name.Style.ForegroundColor = theme.Success
			row.Children = []t.Widget{name, t.Spacer{Width: t.Flex(1)}, detail}
		default:
			row.Children = []t.Widget{name, detail}
		}
		panel.Children = append(panel.Children, row)
	}
	return panel
}

func newRelease() *demo {
	d := &demo{
		scroll: t.NewScrollState(),
		tabs:   t.NewTabState([]t.Tab{{Key: "changes", Label: "Changes"}, {Key: "builds", Label: "Build artifacts"}, {Key: "checks", Label: "CI"}, {Key: "activity", Label: "Activity"}}),
		branch: t.NewTextInputState("main"), tag: t.NewTextInputState("v2.4.0"),
		speed: t.NewSignal(0),
	}
	for _, label := range []string{"Review release notes", "Verify checksums", "Publish packages", "Notify the team"} {
		d.tasks = append(d.tasks, task{id: fmt.Sprintf("release-task-%d", len(d.tasks)), label: label, check: t.NewCheckboxState(false)})
	}
	mode := 0
	if fx.ReducedMotion() || fx.ReducedMotionFromEnv() {
		mode = 2
	}
	d.configure(mode)
	return d
}

func (d *demo) InitialFocus() string { return "release-tabs" }

func (d *demo) stop() {
	if d.wait != nil {
		d.wait.Stop()
		d.stars.Stop()
		d.line.Stop()
		d.ring.Stop()
		for _, item := range d.tasks {
			item.glow.Stop()
		}
	}
}

func (d *demo) configure(mode int) {
	d.stop()
	scale := []time.Duration{1, 4, -1}[mode]
	d.line = &fx.ElasticUnderline{Duration: scale * fx.DefaultElasticUnderlineDuration}
	d.ring = &fx.FocusTransfer{Duration: scale * fx.DefaultFocusTransferDuration}
	d.stars = fx.NewConstellationState(scale * fx.DefaultConstellationDuration)
	d.wait = t.NewAnimation(t.AnimationConfig[float64]{Duration: 750 * time.Millisecond, OnComplete: d.stars.Reveal})
	for i := range d.tasks {
		d.tasks[i].glow = fx.NewCue(scale * fx.DefaultAfterglowDuration).WithReducedMotion(mode == 2)
	}
	d.speed.Set(mode)
	d.reload()
}

func (d *demo) reload() {
	if d.speed.Peek() == 2 {
		return
	}
	d.stars.Start()
	d.wait.Stop()
	d.wait.Reset()
	d.wait.Start()
}

func (d *demo) Keybinds() []t.Keybind {
	return []t.Keybind{
		{Key: "f2", Name: "Reload", Action: d.reload},
		{Key: "f3", Name: "Speed", Action: func() { d.configure((d.speed.Peek() + 1) % 3) }},
		{Key: "f4", Name: "Theme", Action: demokit.NextTheme},
	}
}

func heading(theme t.ThemeData, title, hint string) t.Widget {
	return t.Row{Style: t.Style{Width: t.Flex(1)}, Children: []t.Widget{
		t.Text{Content: title, Style: t.Style{Bold: true, ForegroundColor: theme.Primary}},
		t.Spacer{Width: t.Flex(1)},
		t.Text{Content: hint, Style: t.Style{ForegroundColor: theme.TextMuted}},
	}}
}

func (d *demo) Build(ctx t.BuildContext) t.Widget {
	theme := ctx.Theme()

	d.wait.Value() // Register the initial simulated request once Run has started.
	tabs := t.TabBar{
		ID: d.InitialFocus(), State: d.tabs, Underline: d.line, KeybindPattern: t.TabKeybindNumbers,
		Style:          t.Style{Width: t.Flex(1)},
		TabStyle:       t.Style{BackgroundColor: theme.Background},
		ActiveTabStyle: t.Style{BackgroundColor: theme.Background, ForegroundColor: theme.Accent, Bold: true},
		OnTabChange:    func(string) { d.wait.Stop(); d.stars.Reveal() },
	}
	results := fx.Constellation{State: d.stars, Child: resultPanel(d.tabs.ActiveKey(), theme)}
	left := t.Column{Style: t.Style{Width: t.Flex(1)}, Spacing: 1, Children: []t.Widget{heading(theme, "Afterglow", "space")}}
	for _, item := range d.tasks {
		left.Children = append(left.Children, item)
	}
	field := func(id, title string, state *t.TextInputState) t.Widget {
		return t.TextInput{ID: id, State: state, Style: t.Style{
			Width: t.Flex(1), Padding: t.EdgeInsetsXY(1, 0),
			Border: t.RoundedBorder(d.ring.Color(ctx, id), t.BorderTitleMarkup("[$TextMuted]"+title+"[/]")),
		}}
	}
	right := t.Column{Style: t.Style{Width: t.Flex(1)}, Spacing: 1, Children: []t.Widget{
		heading(theme, "Focus transfer", "tab"),
		field("release-branch", "Branch", d.branch), field("release-tag", "Tag", d.tag),
	}}
	body := t.Column{Style: t.Style{Width: t.Flex(1), MaxWidth: t.Cells(86), Padding: t.EdgeInsets{Left: 2, Right: 2, Top: 1}}, Spacing: 1, Children: []t.Widget{
		t.Column{Children: []t.Widget{heading(theme, "Elastic underline", "← →  /  1–4"), tabs}},
		t.Column{CrossAlign: t.CrossAxisStretch, Children: []t.Widget{heading(theme, "Constellation", "F2 reload"), results}},
		t.Row{Style: t.Style{Width: t.Flex(1)}, Spacing: 4, Children: []t.Widget{left, right}},
	}}
	return t.Dock{
		Style: t.Style{BackgroundColor: theme.Background},

		Body:   t.Scrollable{State: d.scroll, Child: t.Row{Style: t.Style{Width: t.Flex(1)}, MainAlign: t.MainAxisCenter, Children: []t.Widget{body}}},
		Bottom: []t.Widget{demokit.Footer(theme)},
	}
}

func (item task) Build(ctx t.BuildContext) t.Widget {
	theme := ctx.Theme()
	toggle := func(checked bool) {
		if checked {
			item.glow.Play()
		} else {
			item.glow.Stop()
		}
	}
	return fx.Afterglow{
		Cue: item.glow, RevealStrikethrough: true,
		Child: &t.Checkbox{
			ID: item.id, State: item.check, Label: item.label, OnChange: toggle,
			Style: t.Style{BackgroundColor: theme.Background, Padding: t.EdgeInsetsXY(1, 0), Strikethrough: item.check.Checked.Get()},
		},
	}
}
