package fx

import (
	"math"

	t "github.com/darrenburns/terma"
)

// AscentDirection controls the symmetry axis of Ascent's dual perimeter arcs.
type AscentDirection uint8

const (
	// AscentBottomToTop ignites two mirrored arcs at bottom-center, climbing
	// both vertical edges to converge at top-center (ideal for dispatching or
	// submitting a card).
	AscentBottomToTop AscentDirection = iota
	// AscentTopToBottom ignites at top-center and cascades down both edges to
	// meet at bottom-center.
	AscentTopToBottom
	// AscentLeftToRight ignites at left-center and sweeps along top and bottom
	// edges to meet at right-center.
	AscentLeftToRight
)

// AscentEffect is an immutable ColorProvider rendering dual mirrored perimeter
// arcs with a smooth two-color semantic transition (for example Warning amber
// morphing into Info cyan when a draft is submitted).
type AscentEffect struct {
	cue       *Cue
	base      t.ColorProvider
	fromTint  t.Color
	toTint    t.Color
	textColor t.Color
	direction AscentDirection
	strength  float64
	width     float64
	wash      bool
	light     bool
}

// Ascent creates a border ColorProvider whose dual arcs rise symmetrically from
// bottom-center to top-center while transitioning from fromTint to toTint.
func Ascent(cue *Cue, base t.ColorProvider, fromTint, toTint t.Color, theme t.ThemeData) AscentEffect {
	if !toTint.IsSet() {
		toTint = fromTint
	}
	return AscentEffect{
		cue:       cue,
		base:      base,
		fromTint:  fromTint,
		toTint:    toTint,
		textColor: theme.Text,
		direction: AscentBottomToTop,
		strength:  0.90,
		width:     1.0,
		wash:      false,
		light:     theme.IsLight,
	}
}

// AscentWash creates Ascent's whisper-light surface companion: a translucent
// rising mist across a card's BackgroundColor synchronized to the same Cue.
func AscentWash(cue *Cue, base t.ColorProvider, fromTint, toTint t.Color, theme t.ThemeData) AscentEffect {
	e := Ascent(cue, base, fromTint, toTint, theme)
	e.wash = true
	e.strength = 1.0
	return e
}

// WithDirection changes the symmetry axis of the dual arcs and surface mist.
func (e AscentEffect) WithDirection(dir AscentDirection) AscentEffect {
	e.direction = dir
	return e
}

// WithStrength scales overall blend intensity from 0 (rest) to 1 (full).
func (e AscentEffect) WithStrength(amount float64) AscentEffect {
	e.strength = clamp01(amount)
	return e
}

// WithWidth scales the arc crest width relative to its default of 1.
func (e AscentEffect) WithWidth(scale float64) AscentEffect {
	if scale > 0 {
		e.width = scale
	}
	return e
}

// IsSet implements terma.ColorProvider.
func (e AscentEffect) IsSet() bool {
	return e.base != nil && e.base.IsSet()
}

// ColorAt implements terma.ColorProvider (paint-only reactive).
func (e AscentEffect) ColorAt(w, h, x, y int) t.Color {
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

	if e.wash {
		return e.colorWash(base, p, w, h, x, y)
	}
	return e.colorPerimeter(base, p, w, h, x, y)
}

func (e AscentEffect) colorPerimeter(base t.Color, p float64, w, h, x, y int) t.Color {
	pos, length, onEdge := perimeterPos(w, h, x, y)
	if !onEdge || length <= 0 {
		return base
	}
	fw, fh := float64(max(0, w-1)), float64(max(0, h-1))

	var originPos float64
	switch e.direction {
	case AscentTopToBottom:
		originPos = fw / 2.0
	case AscentLeftToRight:
		originPos = 2*fw + 3*fh
	default: // AscentBottomToTop
		originPos = fw + 2*fh + fw/2.0
	}

	d := math.Abs(pos - originPos)
	d = math.Min(d, length-d)
	s := clamp01(d / (length / 2.0)) // 0 at origin midpoint, 1 at far midpoint

	head := easeOutQuad(clamp01(p/0.78))*1.18 - 0.06
	arc := gaussian(s-head, 0.11*e.width)
	behind := 1.0 - smoothstep(head-0.36*e.width, head+0.04, s)
	wake := behind * gaussian(s-head+0.15*e.width, 0.25*e.width)
	// Subtle fusion bloom as the two arcs converge at the opposite midpoint.
	kiss := gaussian(1.0-s, 0.13*e.width) * gaussian(p-0.68, 0.14) * 0.65

	env := smoothstep(0.0, 0.07, p) * math.Pow(1.0-smoothstep(0.60, 1.0, p), 1.35)

	morphT := smoothstep(0.18, 0.86, s*0.68+p*0.32)
	hue := e.fromTint.Blend(e.toTint, morphT)
	crest := hue
	if !e.light && e.textColor.IsSet() {
		crest = hue.Blend(e.textColor, 0.34)
	} else if e.light && e.textColor.IsSet() {
		crest = hue.Blend(e.textColor, 0.16)
	}

	out := base.Blend(hue, clamp01(wake*0.68*env)*e.strength)
	return out.Blend(crest, clamp01((arc+kiss)*0.96*env)*e.strength)
}

func (e AscentEffect) colorWash(base t.Color, p float64, w, h, x, y int) t.Color {
	var axis float64
	switch e.direction {
	case AscentTopToBottom:
		axis = float64(y) / float64(max(1, h-1))
	case AscentLeftToRight:
		axis = float64(x) / float64(max(1, w-1))
	default: // AscentBottomToTop
		axis = 1.0 - float64(y)/float64(max(1, h-1))
	}

	head := easeOutQuad(clamp01(p/0.82))*1.28 - 0.12
	band := gaussian(axis-head, 0.26*e.width)
	env := smoothstep(0.0, 0.09, p) * (1.0 - smoothstep(0.48, 1.0, p))

	// Slight edge-hugging lift so the center prose stays ultra-quiet.
	u := (float64(x) + 0.5) / float64(max(1, w))
	edgeFocus := 0.72 + 0.28*math.Abs(2*u-1)

	hue := e.fromTint.Blend(e.toTint, smoothstep(0.12, 0.80, axis*0.55+p*0.45))
	peak := 0.14
	if e.light {
		peak = 0.08
	}
	return base.Blend(hue, clamp01(band*env*edgeFocus*peak*e.strength))
}
