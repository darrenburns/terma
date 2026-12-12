package terma

import (
	"image/color"

	uv "github.com/darrenburns/ultraviolet"
)

// A paintLayer borrows its child's layout and paints over the finished cells
// without introducing a hit target above the child. The layer stays mounted
// between runs, so the child's identity, focus and layout stay stable.
type paintLayer struct {
	passThrough
	paint func(*RenderContext)
}

func (l paintLayer) Build(BuildContext) Widget { return l }

// PaintLayer calls paint over the finished border box of child. It preserves
// the child's constraints and input handling. Signals read by paint invalidate
// only the paint pass. Use TransformCells to modify existing content.
func PaintLayer(child Widget, paint func(*RenderContext)) Widget {
	if child == nil {
		return EmptyWidget{}
	}
	if paint == nil {
		return child
	}
	return paintLayer{passThrough{child: child}, paint}
}

// The pass-through box includes the child's margins. Leave those untouched.
func (l paintLayer) apply(ctx *RenderContext, metrics LayoutMetrics, x, y int) {
	if box, ok := metrics.ChildBounds(0); ok {
		l.paint(ctx.SubContext(x+box.X, y+box.Y, box.Width, box.Height))
	}
}

// Theme returns the active theme for this paint pass.
func (ctx *RenderContext) Theme() ThemeData { return ctx.buildContext.Theme() }

// ANSIColor converts a Terma color for use in a terminal cell.
func (ctx *RenderContext) ANSIColor(c Color) color.Color { return ctx.toANSI(c) }

// TransformCells visits damaged graphemes in local coordinates, skipping
// continuation cells. Return the original cell to leave it unchanged. A
// one-column replacement for a wide glyph fills both columns. Other width
// changes are ignored so transforms cannot overwrite neighboring glyphs.
func (ctx *RenderContext) TransformCells(transform func(x, y int, cell uv.Cell) uv.Cell) {
	clip := ctx.clip
	if clip.IsEmpty() {
		return
	}
	for y := clip.Y; y < clip.Y+clip.Height; y++ {
		x := clip.X
		if x > ctx.visible.X {
			if prev := ctx.terminal.CellAt(x-1, y); prev != nil && prev.Width == 2 {
				x--
			}
		}
		for x < clip.X+clip.Width {
			cell := ctx.terminal.CellAt(x, y)
			if cell == nil || cell.Width == 0 {
				x++
				continue
			}
			width := cell.Width
			if x+width <= ctx.visible.X+ctx.visible.Width {
				next := transform(x-ctx.X, y-ctx.Y, *cell)
				if (next.Width == width || next.Width == 1) && !cell.Equal(&next) {
					out := ctx.scratchCell()
					*out = next
					ctx.terminal.SetCell(x, y, out)
					for i := next.Width; i < width; i++ {
						ctx.terminal.SetCell(x+i, y, out)
					}
				}
			}
			x += width
		}
	}
}
