package fx

import (
	"math"

	t "github.com/darrenburns/terma"
	uv "github.com/darrenburns/ultraviolet"
)

// AfterglowColor applies a traveling pulse to a foreground, background or border.
func AfterglowColor(cue *Cue, base t.ColorProvider, highlight t.Color) t.ColorProvider {
	return afterglowColor{cue, base, highlight}
}

type afterglowColor struct {
	cue       *Cue
	base      t.ColorProvider
	highlight t.Color
}

func (c afterglowColor) IsSet() bool { return c.base != nil && c.base.IsSet() }

func (c afterglowColor) ColorAt(width, height, x, y int) t.Color {
	if !c.IsSet() {
		return t.Color{}
	}
	base := c.base.ColorAt(width, height, x, y)
	intensity := glowIntensity(glowFront(c.cue.Progress()), width, x)
	if intensity == 0 {
		return base
	}
	return base.Blend(c.highlight, intensity)
}

// Let the crest enter from the left and the tail clear the right edge.
func glowFront(progress float64) float64 { return progress*1.6 - .12 }

// A bright narrow crest followed by a longer, softer tail.
func glowIntensity(front float64, width, x int) float64 {
	d := front - (float64(x)+.5)/float64(max(1, width))
	if d < -.12 || d > .48 {
		return 0
	}
	if d < 0 {
		d *= 4
	}
	a := 1 - math.Abs(d)/.48
	return a * a
}

// Afterglow washes a pulse across the entire child, including opaque
// descendants. At rest the child's original colors and attributes are intact.
type Afterglow struct {
	Child     t.Widget
	Cue       *Cue
	Highlight t.Color // defaults to the theme success color
	// RevealStrikethrough progressively reveals existing strikethrough
	// attributes behind the crest. It never strikes unmarked cells.
	RevealStrikethrough bool
}

func (a Afterglow) GetContentDimensions() (t.Dimension, t.Dimension) {
	dims := t.GetWidgetDimensionSet(a.Child)
	return dims.Width, dims.Height
}

func (a Afterglow) Build(t.BuildContext) t.Widget { return t.PaintLayer(a.Child, a.paint) }

func (a Afterglow) paint(ctx *t.RenderContext) {
	p := a.Cue.Progress()
	if p >= 1 {
		return
	}
	theme := ctx.Theme()
	highlight := a.Highlight
	if !highlight.IsSet() {
		highlight = theme.Success
	}
	front := glowFront(p)
	ctx.TransformCells(func(x, y int, cell uv.Cell) uv.Cell {
		strike := a.RevealStrikethrough && cell.Style.Attrs&uv.AttrStrikethrough != 0
		intensity := glowIntensity(front, ctx.Width, x)
		if strike && float64(x+cell.Width) > front*float64(ctx.Width) {
			cell.Style.Attrs &^= uv.AttrStrikethrough
		} else if intensity == 0 {
			return cell
		}
		if intensity > 0 {
			bg := t.FromANSI(cell.Style.Bg)
			if !bg.IsSet() {
				bg = theme.Background
			}
			cell.Style.Bg = ctx.ANSIColor(bg.Blend(highlight, .4*intensity))
			cell.Style.Fg = ctx.ANSIColor(t.FromANSI(cell.Style.Fg).Blend(highlight, intensity))
		}
		return cell
	})
}
