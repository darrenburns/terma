package fx

import (
	t "github.com/darrenburns/terma"
)

// GlintEffect is an immutable ColorProvider rendering an aspect-corrected
// diagonal specular sheen across a surface or foreground text.
//
// Layers cleanly on top of any resting base ColorProvider, including Terma
// gradients (such as Aside's seen-file header gradient).
type GlintEffect struct {
	cue      *Cue
	base     t.ColorProvider
	tint     t.Color
	specular t.Color
	slope    float64
	strength float64
	width    float64
	reverse  bool
	textMode bool
	light    bool
}

// Glint creates a diagonal specular sheen over a solid or gradient background
// color, auto-calibrated for dark and light themes.
func Glint(cue *Cue, base t.ColorProvider, tint t.Color, theme t.ThemeData) GlintEffect {
	if !tint.IsSet() {
		tint = theme.Success
	}
	return GlintEffect{
		cue:      cue,
		base:     base,
		tint:     tint,
		specular: themeCrest(tint, theme, 0.34),
		slope:    0.42,
		strength: 1.0,
		width:    1.0,
		light:    theme.IsLight,
	}
}

// GlintText creates a synchronized foreground specular highlight for badges,
// checkmarks, or headings sharing the same Cue as a Glint background.
func GlintText(cue *Cue, baseFg t.ColorProvider, highlightFg t.Color) GlintEffect {
	return GlintEffect{
		cue:      cue,
		base:     baseFg,
		tint:     highlightFg,
		specular: highlightFg,
		slope:    0.42,
		strength: 0.85,
		width:    1.0,
		textMode: true,
	}
}

// WithSlope adjusts the diagonal slant (0 = vertical sweep, 0.42 = ~25° glint).
func (e GlintEffect) WithSlope(slope float64) GlintEffect {
	e.slope = slope
	return e
}

// WithStrength scales overall sheen intensity from 0 (rest) to 1 (full).
func (e GlintEffect) WithStrength(amount float64) GlintEffect {
	e.strength = clamp01(amount)
	return e
}

// WithWidth scales the specular crest and wake thickness relative to 1.
func (e GlintEffect) WithWidth(scale float64) GlintEffect {
	if scale > 0 {
		e.width = scale
	}
	return e
}

// WithReverse flips the sweep direction to travel right-to-left.
func (e GlintEffect) WithReverse() GlintEffect {
	e.reverse = true
	return e
}

// IsSet implements terma.ColorProvider.
func (e GlintEffect) IsSet() bool {
	return e.base != nil && e.base.IsSet()
}

// ColorAt implements terma.ColorProvider (paint-only reactive).
func (e GlintEffect) ColorAt(w, h, x, y int) t.Color {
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

	fw := float64(max(1, w))
	u := (float64(x) + 0.5) / fw
	if e.reverse {
		u = 1.0 - u
	}
	slant := e.slope * (float64(y) * cellAspect) / fw
	coord := u - slant

	head := -0.18 + easeOutQuad(p)*1.46
	d := head - coord // positive behind the leading specular edge

	specular := gaussian(d, 0.055*e.width)
	env := smoothstep(0.0, 0.08, p) * (1.0 - smoothstep(0.58, 1.0, p))

	if e.textMode {
		return base.Blend(e.specular, clamp01(specular*env*e.strength))
	}

	wake := gaussian(d-0.16*e.width, 0.19*e.width) * smoothstep(-0.04, 0.08, d)
	wakePeak, specPeak := 0.24, 0.40
	if e.light {
		wakePeak, specPeak = 0.15, 0.24
	}
	out := base.Blend(e.tint, clamp01(wake*wakePeak*env*e.strength))
	return out.Blend(e.specular, clamp01(specular*specPeak*env*e.strength))
}
