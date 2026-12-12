package fx

import (
	"math"

	t "github.com/darrenburns/terma"
)

// BeaconEffect is an immutable ColorProvider for a center-outward (or
// gutter-outward) landing focus ribbon.
//
// In backdrop mode (BeaconBackdrop), it returns translucent colors suitable for
// RenderContext.DrawBackdrop so syntax-highlighted code stays legible beneath
// the glow. In fill mode (BeaconFill), it blends over an explicit base
// ColorProvider for Style.BackgroundColor.
type BeaconEffect struct {
	cue      *Cue
	base     t.ColorProvider // nil in backdrop mode
	tint     t.Color
	crest    t.Color
	originX  float64
	strength float64
	spread   float64
	edgeGlow float64
	light    bool
}

// BeaconBackdrop creates a translucent landing halo ColorProvider for use with
// RenderContext.DrawBackdrop (for example over jumped-to code lines).
func BeaconBackdrop(cue *Cue, tint t.Color, theme t.ThemeData) BeaconEffect {
	if !tint.IsSet() {
		tint = theme.Primary
	}
	return BeaconEffect{
		cue:      cue,
		tint:     tint,
		crest:    themeCrest(tint, theme, 0.30),
		originX:  0.5,
		strength: 1.0,
		spread:   1.0,
		edgeGlow: 1.0,
		light:    theme.IsLight,
	}
}

// BeaconFill creates an opaque background ColorProvider applying the same
// landing halo over a resting base color or gradient.
func BeaconFill(cue *Cue, base t.ColorProvider, tint t.Color, theme t.ThemeData) BeaconEffect {
	e := BeaconBackdrop(cue, tint, theme)
	e.base = base
	return e
}

// WithOrigin sets the horizontal origin in [0, 1] (0.5 = center-out, 0 = left
// gutter outward, 1 = right edge inward).
func (e BeaconEffect) WithOrigin(originX float64) BeaconEffect {
	e.originX = clamp01(originX)
	return e
}

// WithStrength scales overall opacity/blend intensity from 0 (rest) to 1 (full).
func (e BeaconEffect) WithStrength(amount float64) BeaconEffect {
	e.strength = clamp01(amount)
	return e
}

// WithSpread scales the horizontal softness of the expanding wave front.
func (e BeaconEffect) WithSpread(scale float64) BeaconEffect {
	if scale > 0 {
		e.spread = scale
	}
	return e
}

// WithEdgeGlow scales the bright leading-tip specular intensity (0..1).
func (e BeaconEffect) WithEdgeGlow(amount float64) BeaconEffect {
	e.edgeGlow = clamp01(amount)
	return e
}

// WithTint overrides the halo hue and recalculates its crest highlight.
func (e BeaconEffect) WithTint(tint t.Color, theme t.ThemeData) BeaconEffect {
	e.tint = tint
	e.crest = themeCrest(tint, theme, 0.30)
	e.light = theme.IsLight
	return e
}

// IsSet implements terma.ColorProvider.
func (e BeaconEffect) IsSet() bool {
	if e.base != nil {
		return e.base.IsSet()
	}
	return e.tint.IsSet()
}

// ColorAt implements terma.ColorProvider (paint-only reactive).
func (e BeaconEffect) ColorAt(w, h, x, y int) t.Color {
	var base t.Color
	if e.base != nil {
		if !e.base.IsSet() {
			return t.Color{}
		}
		base = e.base.ColorAt(w, h, x, y)
	}
	if e.cue == nil || e.strength == 0 || !e.tint.IsSet() {
		return base
	}
	p := e.cue.Progress()
	if p <= 0 || p >= 1 {
		return base
	}

	u := (float64(x) + 0.5) / float64(max(1, w))
	maxSpan := math.Max(e.originX, 1.0-e.originX)
	if maxSpan < 0.01 {
		maxSpan = 1.0
	}
	dist := math.Abs(u-e.originX) / maxSpan

	// Rapid horizontal bloom outward, then a calm exhale back to rest.
	front := easeOutCubic(clamp01(p/0.38)) * 1.14
	fill := 1.0 - smoothstep(front-0.16*e.spread, front+0.05*e.spread, dist)
	tip := gaussian(dist-front, 0.085*e.spread) * (1.0 - smoothstep(0.28, 0.64, p)) * e.edgeGlow

	// Gently soften the outer top/bottom rows of tall multi-line anchor blocks.
	vWeight := 1.0
	if h >= 4 {
		v := (float64(y)+0.5)/float64(h) - 0.5
		vWeight = 1.0 - 0.20*(2.0*math.Abs(v))
	}

	env := smoothstep(0.0, 0.07, p) * math.Pow(1.0-clamp01((p-0.14)/0.86), 2.0)

	fillPeak, tipPeak := 0.24, 0.16
	if e.light {
		fillPeak, tipPeak = 0.19, 0.14
	}

	fillAlpha := fill * fillPeak * env * vWeight * e.strength
	tipAlpha := tip * tipPeak * env * vWeight * e.strength
	totalAlpha := clamp01(fillAlpha + tipAlpha)
	if totalAlpha <= 0.001 {
		return base
	}

	crestMix := clamp01(tipAlpha / totalAlpha)
	color := e.tint.Blend(e.crest, crestMix)

	if e.base != nil {
		return base.Blend(color, totalAlpha)
	}
	return color.WithAlpha(totalAlpha)
}

// BeaconOverlay wraps any Terma widget and paints a translucent Beacon landing
// halo over it using DrawBackdrop while Cue is active.
//
// The child retains its layout and input handling throughout playback.
type BeaconOverlay struct {
	Cue      *Cue
	Tint     t.Color
	Theme    t.ThemeData
	OriginX  *float64           // Optional; defaults to 0.5 (center-outward)
	Strength float64            // Optional; 0 defaults to 1.0
	Spread   float64            // Optional; 0 defaults to 1.0
	Click    func(t.MouseEvent) // Optional override for clicks during playback
	Child    t.Widget
}

// Build implements terma.Widget.
func (b BeaconOverlay) Build(ctx t.BuildContext) t.Widget {
	if b.Child == nil {
		return t.EmptyWidget{}
	}

	theme := b.Theme
	if !theme.Primary.IsSet() && !theme.Background.IsSet() {
		theme = ctx.Theme()
	}
	tint := b.Tint
	if !tint.IsSet() {
		tint = theme.Primary
	}
	effect := BeaconBackdrop(b.Cue, tint, theme)
	if b.OriginX != nil {
		effect = effect.WithOrigin(*b.OriginX)
	}
	if b.Strength > 0 {
		effect = effect.WithStrength(b.Strength)
	}
	if b.Spread > 0 {
		effect = effect.WithSpread(b.Spread)
	}
	return overlay(b.Child, b.Cue, b.Click, func(ctx *t.RenderContext) {
		if b.Cue.Progress() < 1 {
			ctx.DrawBackdrop(0, 0, ctx.Width, ctx.Height, effect)
		}
	})
}

// GetContentDimensions forwards the child's declared dimensions.
func (b BeaconOverlay) GetContentDimensions() (t.Dimension, t.Dimension) {
	dims := t.GetWidgetDimensionSet(b.Child)
	return dims.Width, dims.Height
}
