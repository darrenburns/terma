package fx

import (
	"testing"
	"time"

	tm "github.com/darrenburns/terma"
	uv "github.com/darrenburns/ultraviolet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestElasticUnderline(t *testing.T) {
	u := &ElasticUnderline{Color: tm.White, Track: tm.Black}
	bar := tm.TabBar{ID: "test", State: tm.NewTabState([]tm.Tab{{Key: "a", Label: "A"}, {Key: "b", Label: "Long label"}, {Key: "c", Label: "界"}}), Underline: u}
	p := tm.NewPilot(t, bar, 45, 5)
	require.Contains(t, p.ScreenText(), "━")
	require.Equal(t, underlineInterval{0, 5}, u.position())
	p.Press("right")
	require.Equal(t, "b", bar.State.ActiveKeyPeek())
	p.Advance(140 * time.Millisecond)
	mid := u.position()
	require.Greater(t, mid.right-mid.left, 14.0, "the indicator stretches past the new width")
	require.Equal(t, 0, p.Stats().LayoutCount)
	require.Equal(t, 0, p.Stats().BuildCount)
	p.Click("test-c")
	require.Equal(t, mid, u.position(), "retarget from the frame that was on screen")
	p.Advance(time.Second)
	require.Equal(t, underlineInterval{19, 25}, u.position())
	for x := range 25 {
		want := tm.Black
		if x >= 19 {
			want = tm.White
		}
		assert.Equal(t, want, fgAt(p.Buffer(), cellPos{x, 1}))
	}
	p.Press("left")
	p.Advance(50 * time.Millisecond)
	assert.Less(t, u.position().left, 19.0)
	assert.Equal(t, 25.0, u.position().right)
	p.Advance(time.Second)
	require.False(t, p.HasActiveAnimations())
}

func TestConstellationReveal(t *testing.T) {
	state := NewConstellationState(time.Second)
	state.Start() // Before the controller exists.
	text := tm.Text{Spans: []tm.Span{tm.ColorSpan("界é", tm.White), tm.PlainSpan(" alphabet\nsecond line")}, Style: tm.Style{Width: tm.Cells(14), Height: tm.Cells(2)}}
	p := tm.NewPilot(t, Constellation{Child: text, State: state}, 14, 2)
	loading := p.ScreenText()
	require.NotContains(t, loading, "界")
	p.Advance(400 * time.Millisecond)
	require.NotEqual(t, loading, p.ScreenText())
	state.Reveal()
	p.Advance(300 * time.Millisecond)
	require.Contains(t, p.ScreenText(), "界é")
	require.NotContains(t, p.ScreenText(), "alphabet")
	require.Equal(t, 2, p.Buffer().CellAt(0, 0).Width)
	require.Equal(t, 0, p.Stats().BuildCount)
	require.Equal(t, 0, p.Stats().LayoutCount)
	p.Advance(time.Second)
	require.Contains(t, p.ScreenText(), "second line")
	require.False(t, p.HasActiveAnimations())
	require.Equal(t, styledCells(tm.RenderToBuffer(text, 14, 2)), styledCells(p.Buffer()))
	state.Start()
	require.NotContains(t, p.ScreenText(), "alphabet")
	state.Stop()
	require.Contains(t, p.ScreenText(), "alphabet")
	require.False(t, p.HasActiveAnimations())
}

func TestAfterglow(t *testing.T) {
	glow := NewCue(time.Second)
	color := AfterglowColor(glow, tm.Black, tm.White)
	p := tm.NewPilot(t, tm.Text{Content: "abcdefghijklmnopqrst", Style: tm.Style{ForegroundColor: color}}, 20, 1)
	require.Equal(t, tm.Black, fgAt(p.Buffer(), cellPos{4, 0}))
	glow.Play()
	p.Advance(250 * time.Millisecond)
	early := brightestFg(p.Buffer(), rowCells(20))
	p.Advance(250 * time.Millisecond)
	late := brightestFg(p.Buffer(), rowCells(20))
	require.Less(t, early.x, late.x)
	require.Equal(t, 0, p.Stats().BuildCount)
	require.Equal(t, 0, p.Stats().LayoutCount)
	glow.Play()
	require.Equal(t, 0.0, glow.Progress())
	p.Advance(time.Second)
	require.False(t, p.HasActiveAnimations())
	for x := range 20 {
		require.Equal(t, tm.Black, fgAt(p.Buffer(), cellPos{x, 0}))
	}
}

type transferFields struct{ ring *FocusTransfer }

func (w transferFields) Build(ctx tm.BuildContext) tm.Widget {
	var fields []tm.Widget
	for _, id := range []string{"first", "second"} {
		fields = append(fields, tm.TextInput{ID: id, State: tm.NewTextInputState(""), Style: tm.Style{
			Width: tm.Cells(19), Border: tm.RoundedBorder(w.ring.Color(ctx, id)),
		}})
	}
	return tm.Column{Children: fields}
}

func TestFocusTransfer(t *testing.T) {
	ring := &FocusTransfer{Base: tm.Black, Active: tm.White}
	p := tm.NewPilot(t, transferFields{ring}, 21, 6)
	edge := func(y int) tm.Color { return fgAt(p.Buffer(), cellPos{10, y}) }
	require.Equal(t, tm.White, edge(0))
	p.Press("tab")
	require.Equal(t, "second", p.FocusedID())
	p.Advance(100 * time.Millisecond)
	require.Greater(t, edge(2).Luminance(), edge(0).Luminance(), "old ring contracts towards bottom")
	require.Greater(t, edge(3).Luminance(), edge(5).Luminance(), "new ring spreads from top")
	require.Equal(t, 0, p.Stats().BuildCount)
	require.Equal(t, 0, p.Stats().LayoutCount)
	p.Click("first")
	p.Advance(100 * time.Millisecond)
	require.Greater(t, edge(2).Luminance(), edge(0).Luminance())
	p.Advance(time.Second)
	require.Equal(t, tm.White, edge(0))
	require.Equal(t, tm.Black, edge(3))
	require.False(t, p.HasActiveAnimations())
}

func TestMotionDisabled(t *testing.T) {
	u := &ElasticUnderline{Duration: -1}
	bar := tm.TabBar{ID: "tabs", State: tm.NewTabState([]tm.Tab{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}), Underline: u}
	p := tm.NewPilot(t, bar, 20, 2)
	p.Press("right")
	require.Equal(t, underlineInterval{5, 10}, u.position())
	stars := NewConstellationState(-1)
	stars.Start()
	stars.Reveal()
	glow := NewCue(0).WithReducedMotion(true)
	glow.Play()
	require.Equal(t, 1.0, glow.Progress())
	require.False(t, p.HasActiveAnimations())
}

func TestConstellationInteractiveChildren(t *testing.T) {
	stars := NewConstellationState(0)
	list := tm.NewListState([]string{"alpha", "beta"})
	table := tm.NewTableState([]string{"one", "two"})
	panel := tm.Column{Style: tm.Style{Width: tm.Flex(1), Border: tm.RoundedBorder(tm.White)}, Children: []tm.Widget{
		tm.List[string]{ID: "files", State: list},
		tm.Table[string]{ID: "results", State: table, Columns: []tm.TableColumn{{Width: tm.Cells(12)}}},
	}}
	p := tm.NewPilot(t, tm.Row{Children: []tm.Widget{
		tm.Text{Content: "L"}, Constellation{State: stars, Child: panel, Surface: tm.Black}, tm.Text{Content: "R"},
	}}, 32, 8)
	require.Contains(t, p.ScreenText(), "alpha")
	require.Contains(t, p.ScreenText(), "one")
	bounds, ok := p.Bounds("files")
	require.True(t, ok)
	stars.Start()
	require.NotContains(t, p.ScreenText(), "alpha")
	require.NotContains(t, p.ScreenText(), "one")
	require.Equal(t, "L", p.Buffer().CellAt(0, 0).Content)
	require.Equal(t, "R", p.Buffer().CellAt(31, 0).Content)
	require.Equal(t, tm.Black, tm.FromANSI(p.Buffer().CellAt(bounds.X, bounds.Y).Style.Bg))
	p.Press("down")
	require.Equal(t, 1, list.CursorIndex.Peek())
	p.Press("tab", "down")
	require.Equal(t, 1, table.CursorIndex.Peek())
	list.SetItems([]string{"new data", "second"})
	require.NotContains(t, p.ScreenText(), "new data")
	stars.Reveal()
	p.Advance(100 * time.Millisecond)
	p.ClickAt(bounds.X+1, bounds.Y)
	require.Equal(t, "files", p.FocusedID())
	require.Equal(t, 0, list.CursorIndex.Peek())
	p.Resize(39, 8)
	p.Advance(time.Second)
	require.Contains(t, p.ScreenText(), "new data")
	require.Equal(t, 1, table.CursorIndex.Peek())
	require.Equal(t, "R", p.Buffer().CellAt(38, 0).Content)
}

func TestConstellationUnmount(t *testing.T) {
	state := NewConstellationState(0)
	state.Start()
	active := tm.NewSignal("show")
	p := tm.NewPilot(t, switchEffect{active, state}, 30, 3)
	require.True(t, p.HasActiveAnimations())
	active.Set("hide")
	require.Contains(t, p.ScreenText(), "hidden")
	p.Advance(time.Second)
	require.False(t, p.HasActiveAnimations())
	active.Set("show")
	require.NotContains(t, p.ScreenText(), "loading")
	require.True(t, p.HasActiveAnimations())
	state.Stop()
	require.Contains(t, p.ScreenText(), "loading")
}

type switchEffect struct {
	active tm.Signal[string]
	state  *ConstellationState
}

func (w switchEffect) Build(tm.BuildContext) tm.Widget {
	if w.active.Get() == "hide" {
		return tm.Text{Content: "hidden"}
	}
	return Constellation{State: w.state, Child: tm.Text{Content: "loading"}}
}

func TestAfterglowCompositeStrike(t *testing.T) {
	glow := NewCue(time.Second)
	root := Afterglow{Cue: glow, RevealStrikethrough: true, Child: tm.Row{Children: []tm.Widget{
		tm.Text{Content: "界é", Style: tm.Style{Strikethrough: true, BackgroundColor: tm.Black}},
		tm.Text{Content: "status", Style: tm.Style{BackgroundColor: tm.White}},
		tm.Text{Content: "終了", Style: tm.Style{Strikethrough: true}},
	}}}
	p := tm.NewPilot(t, root, 16, 1)
	before := styledCells(p.Buffer())
	glow.Play()
	p.Advance(380 * time.Millisecond)
	require.Contains(t, p.ScreenText(), "界éstatus終了")
	require.Equal(t, 2, p.Buffer().CellAt(0, 0).Width)
	require.NotZero(t, p.Buffer().CellAt(0, 0).Style.Attrs&uv.AttrStrikethrough)
	require.Zero(t, p.Buffer().CellAt(9, 0).Style.Attrs&uv.AttrStrikethrough)
	require.NotEqual(t, tm.White, tm.FromANSI(p.Buffer().CellAt(6, 0).Style.Bg))
	p.Advance(time.Second)
	require.Equal(t, before, styledCells(p.Buffer()))
}

func TestElasticUnderlineCustomRow(t *testing.T) {
	line := &ElasticUnderline{Color: tm.White, Track: tm.Black}
	clicked := false
	row := tm.Row{Spacing: 3, Children: []tm.Widget{
		tm.Text{Content: "界"},
		tm.Text{ID: "custom", Content: "Two", Click: func(tm.MouseEvent) { clicked = true }},
	}}
	p := tm.NewPilot(t, line.Wrap(row, 1), 18, 2)
	require.Equal(t, underlineInterval{5, 8}, line.position())
	require.Equal(t, tm.White, fgAt(p.Buffer(), cellPos{5, 1}))
	p.Click("custom")
	require.True(t, clicked)
}

type cellPos struct{ x, y int }

func fgAt(buf *uv.Buffer, c cellPos) tm.Color {
	return tm.FromANSI(buf.CellAt(c.x, c.y).Style.Fg)
}

func brightestFg(buf *uv.Buffer, cells []cellPos) cellPos {
	brightest := cells[0]
	for _, c := range cells {
		if fgAt(buf, c).Luminance() > fgAt(buf, brightest).Luminance() {
			brightest = c
		}
	}
	return brightest
}

func rowCells(width int) []cellPos {
	cells := make([]cellPos, width)
	for x := range cells {
		cells[x] = cellPos{x, 0}
	}
	return cells
}

func styledCells(buf *uv.Buffer) []uv.Style {
	var styles []uv.Style
	for y := range buf.Height() {
		for x := range buf.Width() {
			styles = append(styles, buf.CellAt(x, y).Style)
		}
	}
	return styles
}

func TestSharedReducedMotion(t *testing.T) {
	old := ReducedMotion()
	t.Cleanup(func() { SetReducedMotion(old) })
	SetReducedMotion(true)
	line := &ElasticUnderline{}
	ring := &FocusTransfer{Base: tm.Black, Active: tm.White}
	stars := NewConstellationState(0)
	stars.Start()
	cue := NewCue(DefaultAfterglowDuration)
	cue.Play()
	tabs := tm.NewTabState([]tm.Tab{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}})
	p := tm.NewPilot(t, Constellation{State: stars, Child: Afterglow{Cue: cue, Child: tm.Column{Children: []tm.Widget{
		tm.TabBar{ID: "tabs", State: tabs, Underline: line}, transferFields{ring},
	}}}}, 24, 10)
	require.Contains(t, p.ScreenText(), "A")
	p.Press("right")
	require.Equal(t, underlineInterval{5, 10}, line.position())
	p.Click("first")
	p.Press("tab")
	require.Equal(t, "second", p.FocusedID())
	stars.Reveal()
	require.False(t, p.HasActiveAnimations())
}

func TestOverlaysPreserveInteractiveChildren(t *testing.T) {
	cue := NewCue(time.Second)
	clicked := 0
	child := tm.Text{ID: "action", Content: "Action", Style: tm.Style{Width: tm.Flex(1)}, Click: func(tm.MouseEvent) { clicked++ }}
	p := tm.NewPilot(t, tm.Row{Children: []tm.Widget{
		tm.Text{Content: "L"}, Unveil{Cue: cue, Child: BeaconOverlay{Cue: cue, Child: child}}, tm.Text{Content: "R"},
	}}, 20, 1)
	initial, ok := p.Bounds("action")
	require.True(t, ok)
	require.Equal(t, 18, initial.Width)
	cue.Play()
	p.Advance(400 * time.Millisecond)
	require.Zero(t, p.Stats().BuildCount)
	require.Zero(t, p.Stats().LayoutCount)
	p.Click("action")
	require.Equal(t, 1, clicked)
	during, ok := p.Bounds("action")
	require.True(t, ok)
	require.Equal(t, initial, during)
}

func TestOverlayClickOverride(t *testing.T) {
	cue := NewCue(time.Second)
	var childClicks, overrideClicks int
	child := tm.Text{Content: "Action", Click: func(tm.MouseEvent) { childClicks++ }}
	p := tm.NewPilot(t, Unveil{Cue: cue, Child: child, Click: func(tm.MouseEvent) { overrideClicks++ }}, 20, 1)
	p.ClickAt(1, 0)
	cue.Play()
	p.Advance(100 * time.Millisecond)
	p.ClickAt(1, 0)
	require.Equal(t, 1, overrideClicks)
	require.Equal(t, 1, childClicks)
	cue.Stop()
	p.Advance(0)
	p.ClickAt(1, 0)
	require.Equal(t, 2, childClicks)
}
