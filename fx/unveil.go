package fx

import (
	"math"

	t "github.com/darrenburns/terma"
)

// RevealDirection chooses how an Unveil curtain opens over its child subtree.
type RevealDirection uint8

const (
	// RevealTopDown unveils rows smoothly from top to bottom with a subtle
	// vertical cascade (matches editorial card & banner reveals).
	RevealTopDown RevealDirection = iota
	// RevealLeftToRight unveils columns from left to right.
	RevealLeftToRight
	// RevealCenterOut unveils symmetrically outward from the horizontal center.
	RevealCenterOut
)

// Unveil wraps any Terma widget in a zero-flicker cascading opacity curtain
// painted via DrawBackdrop. At t=0 the curtain is opaque (matching Surface),
// eliminating first-frame flash, then dissolves smoothly across the subtree.
//
// The child retains its layout and input handling throughout playback.
type Unveil struct {
	Cue          *Cue
	Surface      t.ColorProvider // Surface color content emerges from (defaults to theme.Surface)
	Direction    RevealDirection
	Window       float64            // Fraction of Cue duration spent unveiling (0 defaults to 1.0)
	Cascade      float64            // Fraction of reveal window staggered across axis (0 defaults to 0.24)
	EdgeTint     t.Color            // Optional gossamer frontier highlight along the moving edge
	EdgeStrength float64            // Optional; 0 defaults to 1.0
	Light        *bool              // Optional light-theme hint; inferred from ctx.Theme() when nil
	Click        func(t.MouseEvent) // Optional override for clicks during playback
	Child        t.Widget
}

// Build implements terma.Widget.
func (u Unveil) Build(ctx t.BuildContext) t.Widget {
	if u.Child == nil {
		return t.EmptyWidget{}
	}

	theme := ctx.Theme()
	surface := u.Surface
	if surface == nil || !surface.IsSet() {
		surface = theme.Surface
	}
	window := u.Window
	if window <= 0 || window > 1 {
		window = 1.0
	}
	cascade := u.Cascade
	if cascade <= 0 {
		cascade = 0.24
	}
	if cascade > 0.75 {
		cascade = 0.75
	}
	edgeStrength := u.EdgeStrength
	if edgeStrength <= 0 {
		edgeStrength = 1.0
	}
	light := theme.IsLight
	if u.Light != nil {
		light = *u.Light
	}
	layer := unveilLayer{
		cue:          u.Cue,
		surface:      surface,
		direction:    u.Direction,
		window:       window,
		cascade:      cascade,
		edgeTint:     u.EdgeTint,
		edgeStrength: edgeStrength,
		light:        light,
	}
	return overlay(u.Child, u.Cue, u.Click, layer.Render)
}

// GetContentDimensions forwards the child's declared dimensions.
func (u Unveil) GetContentDimensions() (t.Dimension, t.Dimension) {
	dims := t.GetWidgetDimensionSet(u.Child)
	return dims.Width, dims.Height
}

type unveilLayer struct {
	cue          *Cue
	surface      t.ColorProvider
	direction    RevealDirection
	window       float64
	cascade      float64
	edgeTint     t.Color
	edgeStrength float64
	light        bool
}

func (l unveilLayer) Render(ctx *t.RenderContext) {
	if l.cue == nil || l.surface == nil || !l.surface.IsSet() || ctx.Width <= 0 || ctx.Height <= 0 {
		return
	}
	p := l.cue.Progress()
	if p >= l.window {
		return
	}
	localP := clamp01(p / l.window)
	ctx.DrawBackdrop(0, 0, ctx.Width, ctx.Height, unveilBackdrop{
		surface:      l.surface,
		progress:     localP,
		direction:    l.direction,
		cascade:      l.cascade,
		edgeTint:     l.edgeTint,
		edgeStrength: l.edgeStrength,
		light:        l.light,
	})
}

type unveilBackdrop struct {
	surface      t.ColorProvider
	progress     float64
	direction    RevealDirection
	cascade      float64
	edgeTint     t.Color
	edgeStrength float64
	light        bool
}

func (b unveilBackdrop) IsSet() bool { return b.surface != nil && b.surface.IsSet() }

func (b unveilBackdrop) ColorAt(w, h, x, y int) t.Color {
	var frac float64
	switch b.direction {
	case RevealLeftToRight:
		if w > 1 {
			frac = float64(x) / float64(w-1)
		}
	case RevealCenterOut:
		if w > 1 {
			u := (float64(x) + 0.5) / float64(w)
			frac = math.Abs(2*u - 1)
		}
	default: // RevealTopDown
		if h > 1 {
			frac = float64(y) / float64(h-1)
		}
	}

	fadeSpan := math.Max(0.05, 1.0-b.cascade)
	revealed := clamp01((b.progress - frac*b.cascade) / fadeSpan)
	remaining := 1.0 - revealed
	veilAlpha := remaining * remaining * remaining

	surf := b.surface.ColorAt(w, h, x, y)
	if !b.edgeTint.IsSet() {
		if veilAlpha <= 0.001 {
			return t.Color{}
		}
		return surf.WithAlpha(veilAlpha)
	}

	// Gossamer frontier tint gliding gently along the unveiling line.
	frontier := b.progress*1.12 - 0.04
	edgeBand := gaussian(frac-frontier, 0.14)
	edgeEnv := smoothstep(0.02, 0.16, b.progress) * (1.0 - smoothstep(0.62, 1.0, b.progress))
	edgePeak := 0.18
	if b.light {
		edgePeak = 0.10
	}
	edgeAlpha := edgeBand * edgeEnv * edgePeak * b.edgeStrength

	totalAlpha := clamp01(veilAlpha + edgeAlpha*(1.0-veilAlpha*0.5))
	if totalAlpha <= 0.001 {
		return t.Color{}
	}
	tintRatio := clamp01(edgeAlpha / totalAlpha)
	return surf.Blend(b.edgeTint, tintRatio).WithAlpha(totalAlpha)
}

// HorizonEdgeEffect is an immutable border ColorProvider that accompanies
// Unveil by drawing a delicate glowing highlight outward across a widget's
// border as it unfolds into view.
type HorizonEdgeEffect struct {
	cue      *Cue
	base     t.ColorProvider
	tint     t.Color
	crest    t.Color
	center   bool
	strength float64
	width    float64
}

// HorizonEdge creates a left-to-right (or center-outward via WithCenterOut)
// border sweep designed to pair with Unveil on freshly opened composers,
// banners, and expanded cards.
func HorizonEdge(cue *Cue, base t.ColorProvider, tint t.Color, theme t.ThemeData) HorizonEdgeEffect {
	if !tint.IsSet() {
		tint = theme.Primary
	}
	return HorizonEdgeEffect{
		cue:      cue,
		base:     base,
		tint:     tint,
		crest:    themeCrest(tint, theme, 0.30),
		center:   true,
		strength: 0.82,
		width:    1.0,
	}
}

// WithLeftToRight sweeps the border line from left to right instead of
// expanding symmetrically from the horizontal center.
func (e HorizonEdgeEffect) WithLeftToRight() HorizonEdgeEffect {
	e.center = false
	return e
}

// WithStrength scales highlight blend intensity from 0 to 1.
func (e HorizonEdgeEffect) WithStrength(amount float64) HorizonEdgeEffect {
	e.strength = clamp01(amount)
	return e
}

// WithWidth scales the moving frontier width relative to 1.
func (e HorizonEdgeEffect) WithWidth(scale float64) HorizonEdgeEffect {
	if scale > 0 {
		e.width = scale
	}
	return e
}

// IsSet implements terma.ColorProvider.
func (e HorizonEdgeEffect) IsSet() bool {
	return e.base != nil && e.base.IsSet()
}

// ColorAt implements terma.ColorProvider (paint-only reactive).
func (e HorizonEdgeEffect) ColorAt(w, h, x, y int) t.Color {
	if !e.IsSet() {
		return t.Color{}
	}
	base := e.base.ColorAt(w, h, x, y)
	if e.cue == nil || e.strength == 0 || !e.tint.IsSet() {
		return base
	}
	p := e.cue.Progress()
	if p <= 0 || p >= 1 {
		return base
	}

	u := float64(x) / float64(max(1, w-1))
	v := float64(y) / float64(max(1, h-1))
	axis := u
	if e.center {
		axis = math.Abs(2*u - 1)
	}
	// Gently stagger lower rows so the top edge leads and the bottom edge follows.
	coord := axis + 0.18*v
	front := easeOutCubic(p)*1.32 - 0.08
	crest := gaussian(coord-front, 0.10*e.width)
	trail := (1.0 - smoothstep(front-0.30*e.width, front+0.04, coord)) * gaussian(coord-front+0.14*e.width, 0.24*e.width)
	env := smoothstep(0.0, 0.08, p) * (1.0 - smoothstep(0.55, 1.0, p))

	out := base.Blend(e.tint, clamp01(trail*0.55*env*e.strength))
	return out.Blend(e.crest, clamp01(crest*0.92*env*e.strength))
}
