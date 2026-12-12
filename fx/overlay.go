package fx

import t "github.com/darrenburns/terma"

// A paint layer has no hit target. Only install a pointer shield when an
// application explicitly wants to intercept clicks during playback.
func overlay(child t.Widget, cue *Cue, click func(t.MouseEvent), paint func(*t.RenderContext)) t.Widget {
	layer := t.PaintLayer(child, paint)
	if click == nil || !cue.Active() {
		return layer
	}
	dims := t.GetWidgetDimensionSet(child)
	return t.Stack{
		Style:    t.Style{Width: dims.Width, Height: dims.Height},
		Children: []t.Widget{layer, t.PositionedFill(t.Row{Click: click, Style: t.Style{Width: t.Flex(1), Height: t.Flex(1)}})},
	}
}
