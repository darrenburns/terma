package terma

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// After Quit, the event loop may still be painting its last frame, so a
// dispatch from another goroutine must not run there and then.
func TestDispatchIsDroppedWhileAppShutsDown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	setAppRuntimeState(ctx, newDispatchQueue())
	t.Cleanup(clearAppRuntimeState)
	cancel()

	ran := false
	Dispatch(func() { ran = true })
	require.False(t, ran, "dispatch ran during shutdown")

	clearAppRuntimeState()
	Dispatch(func() { ran = true })
	require.True(t, ran, "dispatch after Run returned runs immediately")
}

func TestDispatchOnlyRequestsFrameWhenStateChanges(t *testing.T) {
	label := NewSignal("initial")
	root := Column{
		Children: []Widget{
			SignalText(label, func(s string) string { return s }),
			Button{ID: "btn1", Label: "One"},
			Button{ID: "btn2", Label: "Two"},
		},
	}
	p := NewPilot(t, root, 20, 4)

	fullBefore := p.session.renderer.fullRenderCount
	partialBefore := p.session.renderer.partialRenderCount

	// A no-op Dispatch wakes dispatchTrigger, runs the callback, and needs no frame.
	ran := false
	Dispatch(func() { ran = true })
	select {
	case <-p.dispatchTrigger:
	default:
		t.Fatal("expected dispatchTrigger to fire")
	}
	select {
	case <-p.trigger:
		t.Fatal("no-op Dispatch must not fire renderTrigger")
	default:
	}
	require.False(t, p.session.drainDispatchesNeedsFrame())
	require.True(t, ran)
	require.Equal(t, fullBefore, p.session.renderer.fullRenderCount)
	require.Equal(t, partialBefore, p.session.renderer.partialRenderCount)

	// Setting a signal to its existing value still needs no frame.
	Dispatch(func() { label.Set("initial") })
	<-p.dispatchTrigger
	require.False(t, p.session.drainDispatchesNeedsFrame())

	// Mutating a signal requires a frame and updates the screen.
	Dispatch(func() { label.Set("updated") })
	<-p.dispatchTrigger
	require.True(t, p.session.drainDispatchesNeedsFrame())
	require.Contains(t, p.ScreenText(), "updated")

	// RequestFocus inside Dispatch requires a frame.
	Dispatch(func() { RequestFocus("btn2") })
	<-p.dispatchTrigger
	require.True(t, p.session.drainDispatchesNeedsFrame())
	p.settle()
	require.Equal(t, "btn2", p.session.focus.FocusedID())

	// WriteTerminal inside Dispatch requires a frame.
	Dispatch(func() { WriteTerminal("\x1b]0;title\x07") })
	<-p.dispatchTrigger
	require.True(t, p.session.drainDispatchesNeedsFrame())
	takeTerminalWrites()
}

func TestPilotWaitUntilWakesOnNoOpAndSignalDispatch(t *testing.T) {
	label := NewSignal("before")
	p := NewPilot(t, SignalText(label, func(s string) string { return s }), 20, 2)

	fullBefore := p.session.renderer.fullRenderCount
	partialBefore := p.session.renderer.partialRenderCount

	var plainDone atomic.Bool
	go func() {
		time.Sleep(10 * time.Millisecond)
		Dispatch(func() { plainDone.Store(true) })
	}()
	p.WaitUntil(plainDone.Load, time.Second)
	require.Equal(t, fullBefore, p.session.renderer.fullRenderCount)
	require.Equal(t, partialBefore, p.session.renderer.partialRenderCount)

	go func() {
		time.Sleep(10 * time.Millisecond)
		Dispatch(func() { label.Set("after") })
	}()
	p.WaitUntil(func() bool { return label.Peek() == "after" }, time.Second)
	require.Contains(t, p.ScreenText(), "after")
}
