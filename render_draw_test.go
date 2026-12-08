package terma

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	uv "github.com/darrenburns/ultraviolet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countingCellBuffer struct {
	*uv.Buffer
	cellAtCalls  int
	setCellCalls int
}

func (b *countingCellBuffer) CellAt(x, y int) *uv.Cell {
	b.cellAtCalls++
	return b.Buffer.CellAt(x, y)
}

func (b *countingCellBuffer) SetCell(x, y int, c *uv.Cell) {
	b.setCellCalls++
	b.Buffer.SetCell(x, y, c)
}

func TestRenderDrawFastPathsPreserveGraphemesAndSkipCellAt(t *testing.T) {
	buf := &countingCellBuffer{Buffer: uv.NewBuffer(20, 4)}
	ctx := NewRenderContext(buf, 20, 4, nil, nil, BuildContext{}, nil)

	fg := RGB(210, 220, 230)
	bg := RGB(25, 30, 40)
	style := Style{
		ForegroundColor: fg,
		BackgroundColor: bg,
		Underline:       UnderlineSingle,
		UnderlineColor:  RGB(100, 150, 200),
		Bold:            true,
	}

	// Combining mark immediately after printable ASCII must stay a single grapheme cluster.
	ctx.DrawStyledText(0, 0, "ae\u0301界z", style)
	assert.Zero(t, buf.cellAtCalls, "opaque explicit background should not read terminal CellAt")
	assert.Equal(t, "a", buf.Buffer.CellAt(0, 0).Content)
	assert.Equal(t, "e\u0301", buf.Buffer.CellAt(1, 0).Content)
	assert.Equal(t, 1, buf.Buffer.CellAt(1, 0).Width)
	assert.Equal(t, "界", buf.Buffer.CellAt(2, 0).Content)
	assert.Equal(t, 2, buf.Buffer.CellAt(2, 0).Width)
	assert.Equal(t, "z", buf.Buffer.CellAt(4, 0).Content)
	assert.Equal(t, fg.toANSI(), buf.Buffer.CellAt(1, 0).Style.Fg)
	assert.Equal(t, bg.toANSI(), buf.Buffer.CellAt(1, 0).Style.Bg)
	assert.Equal(t, style.UnderlineColor.toANSI(), buf.Buffer.CellAt(1, 0).Style.UnderlineColor)

	// DrawSpan with opaque background also skips CellAt and preserves link + combining marks.
	buf.cellAtCalls = 0
	span := Span{
		Text: "xe\u0301y",
		Style: SpanStyle{
			Foreground: fg,
			Background: bg,
			Link:       "https://example.com",
		},
	}
	w := ctx.DrawSpan(0, 1, span, Style{})
	assert.Equal(t, 3, w)
	assert.Zero(t, buf.cellAtCalls)
	assert.Equal(t, "e\u0301", buf.Buffer.CellAt(1, 1).Content)
	assert.Equal(t, "https://example.com", buf.Buffer.CellAt(1, 1).Link.URL)
}

func TestRenderDrawInheritedBgPreservesRGBAndConvertsIndexedANSI(t *testing.T) {
	buf := uv.NewBuffer(10, 2)
	// Cell 0 has an RGB background, cell 1 has a basic ANSI color, cell 2 has none (falls back to inheritedBgAt).
	rgbBg := RGB(12, 34, 56)
	buf.SetCell(0, 0, &uv.Cell{Content: " ", Width: 1, Style: uv.Style{Bg: rgbBg.toANSI()}})
	buf.SetCell(1, 0, &uv.Cell{Content: " ", Width: 1, Style: uv.Style{Bg: ansi.BasicColor(1)}})

	ctx := NewRenderContext(buf, 10, 2, nil, nil, BuildContext{}, nil)
	inherited := RGB(70, 80, 90)
	ctx.inheritedBgAt = func(absX, absY int) Color { return inherited }

	fg := RGB(240, 240, 240)
	ctx.DrawStyledText(0, 0, "abc", Style{ForegroundColor: fg})

	assert.Equal(t, rgbBg.toANSI(), buf.CellAt(0, 0).Style.Bg)
	assert.Equal(t, FromANSI(ansi.BasicColor(1)).toANSI(), buf.CellAt(1, 0).Style.Bg)
	assert.Equal(t, inherited.toANSI(), buf.CellAt(2, 0).Style.Bg)
	assert.Equal(t, fg.toANSI(), buf.CellAt(0, 0).Style.Fg)
}

func TestRenderDrawClippedFillRectAndNilScratch(t *testing.T) {
	buf := &countingCellBuffer{Buffer: uv.NewBuffer(20, 10)}
	root := NewRenderContext(buf, 20, 10, nil, nil, BuildContext{}, nil)
	sub := root.SubContext(5, 2, 4, 3)

	bg := RGB(40, 50, 60)
	sub.FillRect(-5, -2, 20, 10, bg)
	assert.Equal(t, 12, buf.setCellCalls, "clipped FillRect must only write cells inside clip")
	assert.Nil(t, buf.Buffer.CellAt(4, 2).Style.Bg)
	assert.Equal(t, bg.toANSI(), buf.Buffer.CellAt(5, 2).Style.Bg)
	assert.Equal(t, bg.toANSI(), buf.Buffer.CellAt(8, 4).Style.Bg)
	assert.Nil(t, buf.Buffer.CellAt(9, 4).Style.Bg)

	// Manually constructed RenderContext with nil scratch must still work.
	raw := &RenderContext{
		terminal: buf.Buffer,
		Width:    20,
		Height:   10,
		clip:     Rect{X: 0, Y: 0, Width: 20, Height: 10},
	}
	raw.FillRect(0, 0, 2, 1, bg)
	raw.DrawStyledText(0, 0, "hi", Style{ForegroundColor: RGB(200, 200, 200), BackgroundColor: bg})
	assert.Equal(t, "h", buf.Buffer.CellAt(0, 0).Content)
	assert.Equal(t, "i", buf.Buffer.CellAt(1, 0).Content)
}

func TestRenderDrawZeroAllocHotPaths(t *testing.T) {
	buf := uv.NewBuffer(80, 10)
	ctx := NewRenderContext(buf, 80, 10, nil, nil, BuildContext{}, nil)
	bg := RGB(30, 32, 42)
	fg := RGB(220, 224, 230)
	line := strings.Repeat("a", 80)
	blank := strings.Repeat(" ", 80)
	solidStyle := Style{ForegroundColor: fg, BackgroundColor: bg}
	inheritedStyle := Style{ForegroundColor: fg}
	span := ColorSpan(line, fg)

	// Warm color cache entries once.
	ctx.FillRect(0, 0, 80, 10, bg)
	ctx.DrawStyledText(0, 0, line, solidStyle)
	ctx.DrawStyledText(0, 1, line, inheritedStyle)
	ctx.DrawText(0, 2, blank)
	ctx.DrawSpan(0, 3, span, Style{})

	require.Zero(t, testing.AllocsPerRun(20, func() {
		ctx.FillRect(0, 0, 80, 10, bg)
	}), "FillRect opaque should allocate 0 per call")

	require.Zero(t, testing.AllocsPerRun(20, func() {
		ctx.DrawStyledText(0, 0, line, solidStyle)
	}), "DrawStyledText solid fg+bg should allocate 0 per call")

	require.Zero(t, testing.AllocsPerRun(20, func() {
		ctx.DrawStyledText(0, 1, line, inheritedStyle)
	}), "DrawStyledText inherited bg should allocate 0 per call")

	require.Zero(t, testing.AllocsPerRun(20, func() {
		ctx.DrawText(0, 2, blank)
	}), "DrawText blankLine should allocate 0 per call")

	require.Zero(t, testing.AllocsPerRun(20, func() {
		ctx.DrawSpan(0, 3, span, Style{})
	}), "DrawSpan inherited bg should allocate 0 per call")
}
