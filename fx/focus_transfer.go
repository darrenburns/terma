package fx

import (
	"math"
	"time"

	t "github.com/darrenburns/terma"
)

// FocusTransfer shares a directional border transition between fields.
// Keep one per form across builds. The zero value uses theme colors and 250ms.
type FocusTransfer struct {
	Duration     time.Duration // negative switches focus colors immediately
	Base, Active t.Color       // default to Border and FocusRing
	from, to     string
	dx, dy       int
	motion       *Cue
	pending      bool
}

// Color returns a border color that follows the focus of the widget with
// the given explicit ID. It also works on a container around that widget.
func (f *FocusTransfer) Color(ctx t.BuildContext, id string) t.ColorProvider {
	theme := ctx.Theme()
	base, active := f.Base, f.Active
	if !base.IsSet() {
		base = theme.Border
	}
	if !active.IsSet() {
		active = theme.FocusRing
	}
	return &focusTransferColor{state: f, ctx: ctx, id: id, base: base, active: active}
}

type focusTransferColor struct {
	state        *FocusTransfer
	ctx          t.BuildContext
	id           string
	base, active t.Color
}

func (c *focusTransferColor) IsSet() bool { return true }

// Stop settles the borders on the current focus immediately.
func (f *FocusTransfer) Stop() {
	f.motion.Stop()
	f.motion = nil
	f.pending = false
}

func (f *FocusTransfer) move(target string) {
	f.Stop()
	f.from, f.to = f.to, target
	f.pending = f.from != "" && f.to != "" && !ReducedMotion() && f.Duration >= 0
}

// Wait until a participating border paints before starting playback.
// Moving focus between unrelated widgets needs no animation.
func (f *FocusTransfer) start(ctx t.BuildContext) {
	a, fromOK := ctx.WidgetBounds(f.from)
	b, toOK := ctx.WidgetBounds(f.to)
	if !fromOK || !toOK {
		return
	}

	f.dx = 2*(b.X-a.X) + b.Width - a.Width
	f.dy = 2*(b.Y-a.Y) + b.Height - a.Height
	duration := f.Duration
	if duration == 0 {
		duration = DefaultFocusTransferDuration
	}
	f.motion = NewCue(duration)
	f.motion.Play()
}

func (c *focusTransferColor) ColorAt(width, height, x, y int) t.Color {
	ctx, f := c.ctx, c.state
	if c.id == "" {
		return c.base
	}
	if target := ctx.FocusedID(); target != f.to {
		f.move(target)
	}
	incoming := c.id == f.to
	if !incoming && c.id != f.from {
		return c.base
	}
	if f.pending {
		f.pending = false
		f.start(ctx)
	}
	if !f.motion.IsRunning() {
		if incoming {
			return c.active
		}
		return c.base
	}
	p := f.motion.Progress()
	dx, dy := f.dx, f.dy
	if incoming {
		dx, dy = -dx, -dy
	}
	// The fronts run in opposite directions around the perimeter, meeting
	// on the far side. Keep a visible focus cue even at the first frame.
	d := edgeDistance(width, height, x, y, dx, dy)
	if incoming {
		coverage := easeInOutSine((p*1.35 - d) / .35)
		return c.base.Blend(c.active, .32+.68*coverage)
	}
	coverage := easeInOutSine((1 - d - p*1.65 + .35) / .35)
	return c.base.Blend(c.active, coverage*(1-p))
}

// edgeDistance runs from 0 at the nearest side's midpoint to 1 opposite it.
func edgeDistance(width, height, x, y, dx, dy int) float64 {
	pos, length, _ := perimeterPos(width, height, x, y)
	if length <= 0 {
		return 0
	}
	w, h := float64(width-1), float64(height-1)
	start := w / 2
	if math.Abs(float64(dx)) > 2*math.Abs(float64(dy)) {
		start = w + h
		if dx < 0 {
			start += length / 2
		}
	} else if dy > 0 {
		start += length / 2
	}
	d := math.Abs(pos - start)
	return 2 * min(d, length-d) / length
}
