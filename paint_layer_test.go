package terma

import (
	uv "github.com/darrenburns/ultraviolet"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestPaintLayerNested(t *testing.T) {
	active := NewSignal(false)
	clicked := false
	var seen []int
	inner := PaintLayer(Text{ID: "name", Content: "界é", Click: func(MouseEvent) { clicked = true }}, func(ctx *RenderContext) {
		if !active.Get() {
			return
		}
		ctx.TransformCells(func(x, y int, c uv.Cell) uv.Cell {
			seen = append(seen, x)
			if c.Width == 2 {
				return uv.Cell{Content: "*", Width: 1}
			}
			// A wider replacement would overwrite the sibling on the right.
			return uv.Cell{Content: "界", Width: 2}
		})
	})
	outer := PaintLayer(inner, func(ctx *RenderContext) {
		ctx.TransformCells(func(x, y int, c uv.Cell) uv.Cell {
			if c.Content == "*" {
				c.Content = "+"
			}
			return c
		})
	})
	p := NewPilot(t, Row{Children: []Widget{Text{Content: "L"}, outer, Text{Content: "R"}}}, 5, 1)
	require.Contains(t, p.ScreenText(), "L界éR")
	active.Set(true)
	require.Contains(t, p.ScreenText(), "L++éR")
	require.Equal(t, []int{0, 2}, seen)
	require.Zero(t, p.Stats().BuildCount)
	require.Zero(t, p.Stats().LayoutCount)
	p.Click("name")
	require.True(t, clicked)
	active.Set(false)
	require.Contains(t, p.ScreenText(), "L界éR")
}

func TestAnimationClockRestart(t *testing.T) {
	var clock AnimationClock
	var age time.Duration
	var running bool
	p := NewPilot(t, PaintLayer(Text{Content: "."}, func(*RenderContext) {
		age, running = clock.Elapsed()
	}), 1, 1)
	require.False(t, running)
	clock.Start()
	p.Advance(time.Second)
	require.True(t, running)
	require.Equal(t, time.Second, age)
	clock.Start()
	p.Advance(100 * time.Millisecond)
	require.Equal(t, 100*time.Millisecond, clock.Stop())
	require.False(t, p.HasActiveAnimations())
}
