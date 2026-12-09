package terma

import (
	"fmt"
	"testing"

	uv "github.com/darrenburns/ultraviolet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pointerRowsState records what a pointerRows widget is told.
type pointerRowsState struct {
	row    Signal[int] // Row under the pointer, or -1.
	moves  []MouseEvent
	drags  []MouseEvent
	hovers []HoverEvent
}

func newPointerRowsState() *pointerRowsState {
	return &pointerRowsState{row: NewSignal(-1)}
}

// pointerRows is a leaf that paints its own rows, as a diff or log view does.
// The row under the pointer gets a "[+]" gutter and the hover tint. Column 0
// is a resize handle and row 2 is a button, each with its own pointer shape.
type pointerRows struct {
	ID    string
	State *pointerRowsState
	Rows  int
	hover Color
}

func (r pointerRows) WidgetID() string { return r.ID }

func (r pointerRows) Build(ctx BuildContext) Widget {
	r.hover = ctx.Theme().Hover
	return r
}

func (r pointerRows) GetContentDimensions() (Dimension, Dimension) {
	return Cells(16), Cells(r.Rows)
}

func (r pointerRows) Render(ctx *RenderContext) {
	hovered := r.State.row.Get()
	for row := 0; row < r.Rows; row++ {
		gutter := "   "
		if row == hovered {
			gutter = "[+]"
			ctx.FillRect(0, row, ctx.Width, 1, r.hover)
		}
		ctx.DrawText(0, row, fmt.Sprintf("|%s line %02d", gutter, row))
	}
}

func (r pointerRows) OnPointerMove(event MouseEvent) {
	r.State.moves = append(r.State.moves, event)
	r.State.row.Set(event.LocalY)
}

func (r pointerRows) OnHover(event HoverEvent) {
	r.State.hovers = append(r.State.hovers, event)
	if event.Type == HoverLeave {
		r.State.row.Set(-1)
	}
}

func (r pointerRows) OnMouseMove(event MouseEvent) {
	r.State.drags = append(r.State.drags, event)
}

func (r pointerRows) PointerShapeAt(localX, localY int) PointerShape {
	switch {
	case localX == 0:
		return PointerEWResize
	case localY == 2:
		return PointerPointer
	}
	return PointerInherit
}

// pointerRowsScene puts the rows at (2, 1), so local and screen coordinates
// differ on both axes.
func pointerRowsScene(state *pointerRowsState, rows int) Widget {
	return hoverScreen{Column{Children: []Widget{
		Text{ID: "title", Content: "title"},
		Row{Children: []Widget{
			Text{Content: "  "},
			pointerRows{ID: "rows", State: state, Rows: rows},
		}},
	}}}
}

func TestPointerMove_DeliversLocalPositionWithoutButton(t *testing.T) {
	state := newPointerRowsState()
	p := NewPilot(t, pointerRowsScene(state, 4), 24, 6)
	assert.Empty(t, state.moves, "nothing is delivered before the pointer is known")

	p.MouseMove(7, 2)
	require.Len(t, state.moves, 1)
	move := state.moves[0]
	assert.Equal(t, 7, move.X)
	assert.Equal(t, 2, move.Y)
	assert.Equal(t, 5, move.LocalX)
	assert.Equal(t, 1, move.LocalY)
	assert.Equal(t, uv.MouseNone, move.Button)
	assert.Zero(t, move.ClickCount)
	assert.Equal(t, "rows", move.WidgetID)
	require.Len(t, state.hovers, 1)
	assert.Equal(t, HoverEnter, state.hovers[0].Type)
	assert.Contains(t, p.ScreenText(), "|[+] line 01")

	p.MouseMove(7, 2)
	assert.Len(t, state.moves, 1, "an unchanged position is not delivered again")

	p.Send(uv.MouseMotionEvent{X: 8, Y: 4, Mod: uv.ModShift})
	require.Len(t, state.moves, 2)
	assert.Equal(t, 6, state.moves[1].LocalX)
	assert.Equal(t, 3, state.moves[1].LocalY)
	assert.Equal(t, uv.ModShift, state.moves[1].Mod)
	assert.Contains(t, p.ScreenText(), "|[+] line 03")
	assert.NotContains(t, p.ScreenText(), "|[+] line 01")
	assert.Len(t, state.hovers, 1, "moving within the widget is not a hover transition")
	p.AssertSnapshot("row-hovered", "Custom-rendered rows at (2,1); the pointer rests on line 03, which shows [+] in its gutter and the hover tint")
}

func TestPointerMove_LeaveIsAHoverLeaveAndReentryIsDelivered(t *testing.T) {
	state := newPointerRowsState()
	p := NewPilot(t, pointerRowsScene(state, 4), 24, 6)
	p.MouseMove(7, 2)
	require.Len(t, state.moves, 1)

	p.Hover("title")
	assert.Len(t, state.moves, 1, "leaving is not a pointer move")
	require.Len(t, state.hovers, 2)
	assert.Equal(t, HoverLeave, state.hovers[1].Type)
	assert.Equal(t, -1, state.row.Peek())
	assert.NotContains(t, p.ScreenText(), "[+]")

	p.MouseMove(7, 2)
	require.Len(t, state.moves, 2, "re-entering at the same position is delivered again")
	assert.Equal(t, 1, state.moves[1].LocalY)
	assert.Contains(t, p.ScreenText(), "|[+] line 01")
}

func TestPointerMove_FollowsContentScrolledUnderAStillPointer(t *testing.T) {
	state := newPointerRowsState()
	scroll := NewScrollState()
	p := NewPilot(t, hoverScreen{Scrollable{
		ID: "scroll", State: scroll, Height: Cells(4),
		Child: pointerRows{ID: "rows", State: state, Rows: 20},
	}}, 24, 6)

	p.MouseMove(5, 1)
	require.Len(t, state.moves, 1)
	assert.Equal(t, 1, state.moves[0].LocalY)
	assert.Equal(t, PointerDefault, p.PointerShape())

	p.Scroll(5, 1, 1)
	require.Equal(t, 1, scroll.GetOffset())
	require.Len(t, state.moves, 2, "the wheel moved the content, not the pointer")
	assert.Equal(t, 5, state.moves[1].X)
	assert.Equal(t, 1, state.moves[1].Y)
	assert.Equal(t, 5, state.moves[1].LocalX)
	assert.Equal(t, 2, state.moves[1].LocalY)
	assert.Contains(t, p.ScreenText(), "|[+] line 02", "the frame after the scroll shows the new row hovered")
	assert.NotContains(t, p.ScreenText(), "|[+] line 01")
	assert.Equal(t, PointerPointer, p.PointerShape(), "the shape follows the content too")

	scroll.SetOffset(6)
	p.Advance(0)
	require.Len(t, state.moves, 3, "a scroll with no mouse input at all is followed as well")
	assert.Equal(t, 7, state.moves[2].LocalY)
	assert.Contains(t, p.ScreenText(), "|[+] line 07")
	assert.Equal(t, PointerDefault, p.PointerShape())
}

func TestPointerMove_FollowsLayoutChangeUnderAStillPointer(t *testing.T) {
	state := newPointerRowsState()
	banner := NewSignal(false)
	p := NewPilot(t, pilotBuilder(func(BuildContext) Widget {
		return Column{Children: []Widget{
			ShowWhen(banner.Get(), Text{Content: "banner"}),
			pointerRows{ID: "rows", State: state, Rows: 4},
		}}
	}), 24, 6)
	p.MouseMove(5, 2)
	require.Len(t, state.moves, 1)
	assert.Equal(t, 2, state.moves[0].LocalY)

	banner.Set(true)
	p.Advance(0)
	require.Len(t, state.moves, 2)
	assert.Equal(t, 1, state.moves[1].LocalY)
	assert.Contains(t, p.ScreenText(), "|[+] line 01")
}

func TestPointerMove_ReportsTheHeldButton(t *testing.T) {
	state := newPointerRowsState()
	p := NewPilot(t, pointerRowsScene(state, 4), 24, 6)
	p.MouseMove(7, 2)
	require.Len(t, state.moves, 1)
	assert.Equal(t, uv.MouseNone, state.moves[0].Button)

	p.MouseDown(7, 2, uv.MouseLeft, 0)
	require.Len(t, state.moves, 2, "a press without motion is a change of button")
	assert.Equal(t, uv.MouseLeft, state.moves[1].Button)
	assert.Equal(t, 1, state.moves[1].LocalY)

	p.MouseMove(8, 3)
	require.Len(t, state.moves, 3)
	assert.Equal(t, uv.MouseLeft, state.moves[2].Button)
	assert.Equal(t, 2, state.moves[2].LocalY)
	require.Len(t, state.drags, 1, "the pressed widget still gets OnMouseMove")
	assert.Equal(t, 2, state.drags[0].LocalY)

	p.MouseUp(8, 3, uv.MouseLeft, 0)
	require.Len(t, state.moves, 4, "the resting position is delivered after the release")
	assert.Equal(t, 6, state.moves[3].LocalX)
	assert.Equal(t, 2, state.moves[3].LocalY)
	assert.Equal(t, uv.MouseNone, state.moves[3].Button)
}

func TestPointerMove_DragFromAnotherWidgetReportsItsButton(t *testing.T) {
	state := newPointerRowsState()
	p := NewPilot(t, pointerRowsScene(state, 4), 24, 6)
	x, y := p.center("title")
	p.MouseDown(x, y, uv.MouseLeft, 0)
	p.MouseMove(7, 2)
	require.Len(t, state.moves, 1)
	assert.Equal(t, uv.MouseLeft, state.moves[0].Button)
	assert.Empty(t, state.drags, "the press belongs to the other widget")

	p.MouseUp(7, 2, uv.MouseLeft, 0)
	require.Len(t, state.moves, 2)
	assert.Equal(t, uv.MouseNone, state.moves[1].Button)
}

func TestPointerMove_DisabledWidgetIsNotTold(t *testing.T) {
	state := newPointerRowsState()
	p := NewPilot(t, DisabledWhen(true, pointerRows{ID: "rows", State: state, Rows: 4}), 24, 6)
	p.MouseMove(0, 2)
	p.MouseMove(5, 2)
	assert.Empty(t, state.moves)
	assert.Equal(t, PointerDefault, p.PointerShape())
}

func TestPointerShapeProvider_ShapeByPositionWithinOneWidget(t *testing.T) {
	state := newPointerRowsState()
	p := NewPilot(t, pointerRowsScene(state, 4), 24, 6)

	p.MouseMove(7, 2)
	assert.Equal(t, PointerDefault, p.PointerShape(), "PointerInherit falls back to the default")
	p.MouseMove(7, 3)
	assert.Equal(t, PointerPointer, p.PointerShape(), "local row 2")
	p.MouseMove(2, 2)
	assert.Equal(t, PointerEWResize, p.PointerShape(), "local column 0")
	p.MouseMove(7, 2)
	assert.Equal(t, PointerDefault, p.PointerShape())
	p.MouseMove(7, 3)
	p.Hover("title")
	assert.Equal(t, PointerDefault, p.PointerShape(), "the shape is dropped with the widget")
}

// pointerShapeBox is a container that sets the pointer over its left column,
// including where a child covers it.
type pointerShapeBox struct{ child Widget }

func (b pointerShapeBox) Build(BuildContext) Widget {
	return Column{Style: Style{Padding: EdgeInsets{Left: 3, Top: 1}, Pointer: PointerCrosshair}, Children: []Widget{b.child}}
}

func (b pointerShapeBox) PointerShapeAt(localX, _ int) PointerShape {
	if localX < 4 {
		return PointerGrab
	}
	return PointerInherit
}

func TestPointerShapeProvider_AncestorsAreAskedInTheirOwnCoordinates(t *testing.T) {
	p := NewPilot(t, pointerShapeBox{child: Text{Content: "child text"}}, 24, 6)
	p.MouseMove(3, 1)
	assert.Equal(t, PointerGrab, p.PointerShape(), "child column 0 is the container's column 3")
	p.MouseMove(4, 1)
	assert.Equal(t, PointerCrosshair, p.PointerShape(), "PointerInherit falls back to the style")
	p.MouseMove(1, 0)
	assert.Equal(t, PointerGrab, p.PointerShape(), "the container's own padding")
}

// TestPointerMove_PlainMotionCostsNoRenderUnlessOptedIn checks that motion
// inside a widget asks for a frame only when a PointerMoveHandler is told.
func TestPointerMove_PlainMotionCostsNoRenderUnlessOptedIn(t *testing.T) {
	state := newPointerRowsState()
	p := NewPilot(t, Column{Children: []Widget{
		Text{ID: "plain", Content: "plain text", Hover: func(HoverEvent) {}},
		pointerRows{ID: "rows", State: state, Rows: 4},
	}}, 24, 6)
	motion := func(x, y int) bool {
		return p.session.mouse.motion(uv.MouseMotionEvent{X: x, Y: y}, 0.5, 0.5)
	}

	assert.True(t, motion(1, 0), "entering a widget is a hover change")
	assert.False(t, motion(2, 0), "motion within a widget that has not opted in needs no frame")
	assert.False(t, motion(3, 0))
	assert.Empty(t, state.moves)

	assert.True(t, motion(3, 2))
	assert.True(t, motion(4, 2), "motion within a PointerMoveHandler does")
	assert.False(t, motion(4, 2), "but not when the position is unchanged")
	assert.Len(t, state.moves, 2)
}
