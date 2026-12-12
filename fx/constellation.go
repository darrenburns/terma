package fx

import (
	"math"
	"time"

	t "github.com/darrenburns/terma"
	uv "github.com/darrenburns/ultraviolet"
)

// ConstellationState combines an open-ended loading clock with a reveal cue.
// Keep it across builds and call its methods on the UI goroutine.
type ConstellationState struct {
	cue    *Cue
	clock  t.AnimationClock
	offset time.Duration
}

// NewConstellationState starts with the child visible. Zero selects the
// default reveal duration. Negative durations disable the effect.
func NewConstellationState(duration time.Duration) *ConstellationState {
	if duration == 0 {
		duration = DefaultConstellationDuration
	}
	return &ConstellationState{cue: NewCue(duration).WithReducedMotion(duration < 0)}
}

// RevealCue returns the cue played by Reveal. Bind other effects to it
// to synchronize them with the reveal, or configure its duration or callback.
func (s *ConstellationState) RevealCue() *Cue { return s.cue }

// Start masks the child until Reveal or Stop.
func (s *ConstellationState) Start() {
	s.Stop()
	if s.cue.enabled() {
		s.clock.Start()
	}
}

// Reveal uncovers the child. It can also run without a preceding Start.
func (s *ConstellationState) Reveal() {
	s.offset = s.clock.Stop()
	s.cue.Play()
}

// Stop immediately shows the child and releases both animations.
func (s *ConstellationState) Stop() {
	s.clock.Stop()
	s.cue.Stop()
}

// Constellation masks the rendered cells of any child with a field of dots.
// The child keeps its normal layout, keyboard focus and pointer handling.
type Constellation struct {
	Child     t.Widget
	State     *ConstellationState
	Highlight t.Color // defaults to the theme accent
	Surface   t.Color // loading background, defaults to the theme surface
}

func (c Constellation) GetContentDimensions() (t.Dimension, t.Dimension) {
	dims := t.GetWidgetDimensionSet(c.Child)
	return dims.Width, dims.Height
}

func (c Constellation) Build(t.BuildContext) t.Widget { return t.PaintLayer(c.Child, c.paint) }

func (c Constellation) paint(ctx *t.RenderContext) {
	if c.State == nil {
		return
	}
	age, loading := c.State.clock.Elapsed()
	p := c.State.cue.Progress()
	if !loading && p >= 1 {
		return
	}
	if !loading {
		age = c.State.offset + time.Duration(p*float64(c.State.cue.Duration()))
	}
	theme := ctx.Theme()
	highlight := c.Highlight
	if !highlight.IsSet() {
		highlight = theme.Accent
	}
	surface := c.Surface
	if !surface.IsSet() {
		surface = theme.Surface
	}
	dim := surface.Blend(theme.TextMuted, .3)

	background := ctx.ANSIColor(surface)
	seconds := age.Seconds()
	stagger := min(.3, .065*float64(ctx.Height-1))
	ctx.TransformCells(func(x, y int, cell uv.Cell) uv.Cell {
		seed := starSeed(x, y)
		gather := 0.0
		if !loading {
			delay := stagger * float64(y) / float64(max(1, ctx.Height-1))
			at := delay + (.7-stagger)*float64(x)/float64(ctx.Width) + .055*float64(seed&255)/255
			delta := p - at
			if delta >= 0 {
				if delta < .24 && cell.Content != " " {
					cell.Style.Fg = ctx.ANSIColor(t.FromANSI(cell.Style.Fg).Blend(highlight, 1-easeOutQuad(delta/.24)))
				}
				return cell
			}
			gather = clamp01(1 + delta/.14)
		}
		glyph, intensity := starAt(seed, seconds, gather)
		return uv.Cell{Content: glyph, Width: 1, Style: uv.Style{Bg: background, Fg: ctx.ANSIColor(dim.Blend(highlight, intensity))}}
	})
}

// Stable spatial noise keeps individual stars in place between paints.
func starSeed(x, y int) uint32 {
	v := uint32(x+1)*0x9e3779b1 ^ uint32(y+1)*0x85ebca77
	v ^= v >> 16
	v *= 0x7feb352d
	return v ^ (v >> 15)
}

func starAt(seed uint32, seconds, gather float64) (string, float64) {
	phase := seconds*(.32+.25*float64(seed&255)/255) + float64(seed>>8&255)/256
	pulse := .5 - .5*math.Cos(2*math.Pi*phase)
	threshold := .22 + .64*float64(seed>>16&255)/255
	light := (pulse*.65-threshold)*1.9 + gather*1.75
	if light <= 0 {
		return " ", 0
	}
	// Drift down a dot column, then condense a little cluster before resolving.
	row := (int(phase*4) + int(seed>>24)) % 4
	mask := [4]rune{1, 2, 4, 64}[row]
	if seed&1 != 0 {
		mask = [4]rune{8, 16, 32, 128}[row]
	}
	if gather > .3 {
		mask |= 0x12
	}
	if gather > .7 {
		mask |= 0x24
	}
	return string(0x2800 + mask), clamp01(light)
}
