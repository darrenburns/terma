// Package fxdemo demonstrates Terma effects in a release checklist and a code review.
package fxdemo

import (
	t "github.com/darrenburns/terma"
	"github.com/darrenburns/terma/cmd/internal/demokit"
	"github.com/darrenburns/terma/fx"
)

var Info = demokit.Info{Key: "fx", Title: "Effects", Description: "Nine effects in a release checklist and a code review"}

type gallery struct {
	review          t.Signal[bool]
	release         *demo
	studio          *studioApp
	previousTheme   string
	previousReduced bool
}

func New() demokit.Demo { return newGallery() }

func newGallery() *gallery {
	return &gallery{review: t.NewSignal(false), release: newRelease()}
}

// NewReview opens the gallery on the code review page.
func NewReview() demokit.Demo {
	g := newGallery()
	g.switchView()
	return g
}

func (g *gallery) InitialFocus() string {
	if g.review.Peek() {
		return ""
	}
	return g.release.InitialFocus()
}

func (g *gallery) switchView() {
	if g.review.Peek() {
		g.leaveReview()
		t.RequestFocus(g.release.InitialFocus())
		return
	}
	g.release.stop()
	g.previousTheme, g.previousReduced = t.CurrentThemeName(), fx.ReducedMotion()
	if g.studio == nil {
		g.studio = newStudioApp()
	} else {
		t.SetTheme(studioThemes[g.studio.themeIdx.Peek()].Name)
		fx.SetReducedMotion(g.studio.reducedMotion.Peek())
		if !g.studio.reducedMotion.Peek() {
			g.studio.awaitingShimmer.Start()
		}
	}
	g.review.Set(true)
}

func (g *gallery) leaveReview() {
	g.studio.stop()
	t.SetTheme(g.previousTheme)
	fx.SetReducedMotion(g.previousReduced)
	g.review.Set(false)
}

// Leave stops background playback when switching demos in terma-demos.
func (g *gallery) Leave() {
	if g.review.Peek() {
		g.leaveReview()
	}
	g.release.stop()
}

func (g *gallery) Close() error { g.Leave(); return nil }

func (g *gallery) Keybinds() []t.Keybind {
	keys := g.release.Keybinds()
	if g.review.Get() {
		keys = g.studio.Keybinds()
	}
	return append(keys, t.Keybind{Key: "f6", Name: "Switch view", Hidden: true, Action: g.switchView})
}

func (g *gallery) Build(ctx t.BuildContext) t.Widget {
	theme := ctx.Theme()
	review := g.review.Get()
	page := func(id, name string, selected bool) t.Widget {
		style := t.Style{Padding: t.EdgeInsetsXY(1, 0), ForegroundColor: theme.TextMuted, Pointer: t.PointerPointer}
		if selected {
			style.ForegroundColor = theme.Accent
			style.BackgroundColor = theme.Background
			style.Bold = true
		}
		return t.Text{ID: id, Content: name, Style: style, Click: func(t.MouseEvent) {
			if !selected {
				g.switchView()
			}
		}}
	}
	nav := t.Row{Style: t.Style{Width: t.Flex(1), BackgroundColor: theme.Surface, Padding: t.EdgeInsetsXY(1, 0)}, Spacing: 1, Children: []t.Widget{
		t.Text{Content: "≡ Effects", Style: t.Style{Bold: true, ForegroundColor: theme.Primary}},
		page("fx-release", "Release checklist", !review), page("fx-review", "Code review", review),
		t.Text{Content: "F6", Style: t.Style{ForegroundColor: theme.TextMuted}},
		t.Spacer{Width: t.Flex(1)},
	}}
	if demokit.SwitchHint != "" {
		nav.Children = append(nav.Children, t.ParseMarkupToText(demokit.SwitchHint, theme))
	}
	var body t.Widget
	if review {
		body = g.studio.Build(ctx)
	} else {
		speed := []string{"1×", "¼×", "off"}[g.release.speed.Get()]
		nav.Children = append(nav.Children, t.ParseMarkupToText("[$TextMuted]speed[/] [b $Accent]"+speed+"[/]", theme))
		body = g.release.Build(ctx)
	}
	return t.Dock{Top: []t.Widget{nav}, Body: body, Style: t.Style{Width: t.Flex(1), Height: t.Flex(1), BackgroundColor: theme.Background}}
}
