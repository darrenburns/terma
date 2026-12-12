package fx

import (
	"math"

	t "github.com/darrenburns/terma"
)

// PrismEffect is an immutable ColorProvider rendering Aside's signature
// 3-color elliptical Prism Horizon Ripple across borders or backgrounds.
type PrismEffect struct {
	cue       *Cue
	base      t.ColorProvider
	primary   t.Color
	secondary t.Color
	accent    t.Color
	crest     t.Color
	originX   float64
	originY   float64
	strength  float64
	width     float64
	wash      bool
	light     bool
}

// Prism creates a border-grade 3-color elliptical horizon ripple radiating
// from near the top-left corner. Suitable for high-signal arrivals such as an
// incoming message or reply.
func Prism(cue *Cue, base t.ColorProvider, theme t.ThemeData) PrismEffect {
	crest := theme.Secondary
	if !theme.IsLight && theme.Text.IsSet() {
		crest = crest.Blend(theme.Text, 0.18)
	}
	return PrismEffect{
		cue:       cue,
		base:      base,
		primary:   theme.Primary,
		secondary: theme.Secondary,
		accent:    theme.Accent,
		crest:     crest,
		originX:   0.06,
		originY:   0.20,
		strength:  1.0,
		width:     1.0,
		wash:      false,
		light:     theme.IsLight,
	}
}

// PrismWash creates Prism's softer surface-wash companion for backgrounds
// behind text. Share the same Cue with Prism to coordinate borders and rows.
func PrismWash(cue *Cue, base t.ColorProvider, theme t.ThemeData) PrismEffect {
	return PrismEffect{
		cue:       cue,
		base:      base,
		primary:   theme.Primary,
		secondary: theme.Secondary,
		accent:    theme.Accent,
		crest:     theme.Secondary,
		originX:   0.07,
		originY:   0.35,
		strength:  1.0,
		width:     1.0,
		wash:      true,
		light:     theme.IsLight,
	}
}

// WithColors overrides the three ripple stops (core start, ring crest, core end).
func (e PrismEffect) WithColors(primary, secondary, accent t.Color) PrismEffect {
	e.primary = primary
	e.secondary = secondary
	e.accent = accent
	e.crest = secondary
	return e
}

// WithOrigin sets the ripple epicenter in normalized [0, 1] box coordinates.
func (e PrismEffect) WithOrigin(cx, cy float64) PrismEffect {
	e.originX = clamp01(cx)
	e.originY = clamp01(cy)
	return e
}

// WithStrength scales overall blend strength from 0 (rest) to 1 (full).
func (e PrismEffect) WithStrength(amount float64) PrismEffect {
	e.strength = clamp01(amount)
	return e
}

// WithWidth scales the ring crest thickness relative to its default of 1.
func (e PrismEffect) WithWidth(scale float64) PrismEffect {
	if scale > 0 {
		e.width = scale
	}
	return e
}

// IsSet implements terma.ColorProvider.
func (e PrismEffect) IsSet() bool {
	return e.base != nil && e.base.IsSet()
}

// ColorAt implements terma.ColorProvider (paint-only reactive).
func (e PrismEffect) ColorAt(w, h, x, y int) t.Color {
	if !e.IsSet() {
		return t.Color{}
	}
	base := e.base.ColorAt(w, h, x, y)
	if e.cue == nil || e.strength == 0 {
		return base
	}
	p := e.cue.Progress()
	if p <= 0 || p >= 1 {
		return base
	}

	var out t.Color
	if !e.wash {
		d := radialDist(w, h, x, y, e.originX, e.originY)
		radius := easeOutCubic(p/0.82) * 1.36
		ring := gaussian(d-radius, 0.13*e.width)
		env := smoothstep(0.0, 0.06, p) * math.Pow(1.0-clamp01((p-0.12)/0.88), 1.50)
		inside := 1.0 - smoothstep(radius-0.14, radius+0.10, d)
		core := e.primary.Blend(e.accent, clamp01(d*0.95))
		out = base.Blend(core, inside*env*0.78).Blend(e.crest, ring*env*0.98)
	} else {
		d := radialDist(w, h, x, y, e.originX, e.originY)
		wave := clamp01(p / 0.80)
		radius := easeOutCubic(wave) * 1.34
		ring := gaussian(d-radius, (0.11+0.06*wave)*e.width)
		ringEnv := smoothstep(0.0, 0.06, p) * math.Pow(1.0-clamp01((p-0.12)/0.88), 1.65)
		ringColor := e.secondary.Blend(e.accent, 0.28*(1.0-wave))

		inside := 1.0 - smoothstep(radius-0.16, radius+0.08, d)
		coreRadial := gaussian(d, 0.65)
		coreEnv := smoothstep(0.0, 0.09, p) * math.Pow(1.0-clamp01((p-0.16)/0.84), 1.65)
		core := e.primary.Blend(e.accent, clamp01(d*1.15))

		peakCore, peakRing := 0.42, 0.41
		if e.light {
			peakCore, peakRing = 0.30, 0.30
		}
		out = base.Blend(core, inside*coreRadial*coreEnv*peakCore).Blend(ringColor, ring*ringEnv*peakRing)
	}

	if e.strength >= 1 {
		return out
	}
	return base.Blend(out, e.strength)
}
