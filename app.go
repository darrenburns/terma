package terma

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	uv "github.com/darrenburns/ultraviolet"
)

// ErrPanicked is returned by Run when the application panicked.
// The detailed panic message is printed to stderr.
var ErrPanicked = errors.New("terma: application panicked (see stderr for details)")

// appCancel holds the cancel function for the currently running app.
var appCancel func()

// appRenderer holds the current renderer for screen export.
var appRenderer *Renderer

// renderTrigger signals the event loop to re-render when a signal changes.
// Buffered with size 1 to avoid blocking signal setters.
var renderTrigger chan struct{}
var renderTriggerMu sync.RWMutex

func currentRenderTrigger() chan struct{} {
	renderTriggerMu.RLock()
	defer renderTriggerMu.RUnlock()
	return renderTrigger
}

func swapRenderTrigger(next chan struct{}) chan struct{} {
	renderTriggerMu.Lock()
	defer renderTriggerMu.Unlock()
	previous := renderTrigger
	renderTrigger = next
	return previous
}

const defaultFPS = 60

var mouseEnableSequences = []string{
	ansi.SetModeMouseNormal,
	ansi.SetModeMouseButtonEvent,
	// Some terminals treat 1002/1003 as mutually exclusive tracking modes.
	// Enable AnyEvent (1003) after ButtonEvent (1002) so plain hover motion
	// is reported even when no mouse button is pressed.
	ansi.SetModeMouseAnyEvent,
	ansi.SetModeMouseExtSgr,
}

var terminalEnableSequences = []string{
	// Pastes arrive as one PasteEvent instead of a burst of key presses.
	ansi.SetModeBracketedPaste,
}

var terminalDisableSequences = []string{
	ansi.ResetModeMouseAnyEvent,
	ansi.ResetModeMouseButtonEvent,
	ansi.ResetModeMouseNormal,
	ansi.ResetModeMouseExtSgr,
	ansi.ResetModeBracketedPaste,
	// Switched on later if the terminal supports it (see pixelPointer).
	ansi.ResetModeMouseExtSgrPixel,
	// Do not leave a resize or other application pointer in the shell.
	resetPointerShape,
}

func writeTerminalSequences(writeString func(string) (int, error), sequences []string) {
	for _, seq := range sequences {
		_, _ = writeString(seq)
	}
}

func boolEnv(name string) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(name)))
	return v != "" && v != "0" && v != "false" && v != "no"
}

func kittyKeyboardDisabledByEnv() bool {
	return boolEnv("TERMA_DISABLE_KITTY_KEYBOARD")
}

func kittyKeyboardEnabledByEnv() bool {
	return boolEnv("TERMA_ENABLE_KITTY_KEYBOARD")
}

// resolveKittyKeyboardMode decides whether Kitty keyboard protocol should be
// enabled or force-disabled for this app session.
//
// Default is force-disabled to avoid duplicate/synthetic keypress behavior on
// some terminal stacks. TERMA_ENABLE_KITTY_KEYBOARD opts in and takes
// precedence when both env vars are set.
func resolveKittyKeyboardMode() (enableKittyKeyboard bool, forceDisableKittyKeyboard bool) {
	kittyDisabledByEnv := kittyKeyboardDisabledByEnv()
	kittyEnabledByEnv := kittyKeyboardEnabledByEnv()

	enableKittyKeyboard = kittyEnabledByEnv
	if kittyDisabledByEnv && !kittyEnabledByEnv {
		enableKittyKeyboard = false
	}

	forceDisableKittyKeyboard = !enableKittyKeyboard
	return
}

func enableTerminalInputModes(writeString func(string) (int, error), mouse bool, enableKittyKeyboard bool, forceDisableKittyKeyboard bool) {
	if mouse {
		writeTerminalSequences(writeString, mouseEnableSequences)
	}
	writeTerminalSequences(writeString, terminalEnableSequences)
	if enableKittyKeyboard {
		// Preserve any pre-existing Kitty keyboard state by using stack push.
		_, _ = writeString(ansi.PushKittyKeyboard(ansi.KittyAllFlags))
	} else if forceDisableKittyKeyboard {
		// Explicit opt-out should override any pre-existing Kitty keyboard state
		// for this app session. Push 0 so cleanup can safely restore prior state.
		_, _ = writeString(ansi.PushKittyKeyboard(0))
	}
}

func disableTerminalInputModes(writeString func(string) (int, error), enableKittyKeyboard bool, forceDisableKittyKeyboard bool, aggressive bool) {
	writeTerminalSequences(writeString, terminalDisableSequences)
	if enableKittyKeyboard || forceDisableKittyKeyboard {
		// Restore the previous Kitty keyboard state from the terminal stack.
		_, _ = writeString(ansi.PopKittyKeyboard(1))
	}
	if aggressive {
		// Optional hard reset path for terminals that still misbehave.
		extra := []string{
			ansi.ResetModeMouseX10,
			ansi.ResetModeMouseExtUtf8,
			ansi.ResetModeMouseExtUrxvt,
			ansi.ResetModeBracketedPaste,
			ansi.ResetModeCursorKeys,
			ansi.ResetModeKeyboardAction,
			ansi.ResetModeInsertReplace,
			ansi.ResetModeNumericKeypad,
			ansi.KeypadNumericMode,
			ansi.ResetModeFocusEvent,
			"\x1b[>4;0m", // xterm modifyOtherKeys
		}
		writeTerminalSequences(writeString, extra)
		if enableKittyKeyboard {
			_, _ = writeString(ansi.KittyKeyboard(0, 1))
		}
	}
}

func snapshotTTYState(f *os.File) *term.State {
	if f == nil {
		return nil
	}
	fd := f.Fd()
	if !term.IsTerminal(fd) {
		return nil
	}
	state, err := term.GetState(fd)
	if err != nil {
		return nil
	}
	return state
}

func restoreTTYState(f *os.File, state *term.State) {
	if f == nil || state == nil {
		return
	}
	_ = term.Restore(f.Fd(), state)
}

// startTerminal starts the terminal with hard-tab cursor movement disabled on
// the given ttys. See disableHardTabs.
func startTerminal(t *uv.Terminal, ttys ...*os.File) error {
	restores := make([]func(), 0, len(ttys))
	for _, f := range ttys {
		restores = append(restores, disableHardTabs(f))
	}
	err := t.Start()
	for i := len(restores) - 1; i >= 0; i-- {
		restores[i]()
	}
	return err
}

// QuitRequestHandler is implemented by a root widget that decides what
// happens when the user asks to quit by pressing ctrl+c.
//
// Without it, ctrl+c quits the app. With it, ctrl+c calls OnQuitRequest
// instead and the app keeps running, with focus and state as they were: the
// handler can show a confirmation, save first, or call [Quit] straight away
// when there is nothing to lose. [Quit] always quits, so call it once the
// user confirms. To let a second ctrl+c quit while a confirmation is showing,
// call [Quit] from the handler when it is already open.
//
// OnQuitRequest runs on the UI goroutine, like a keybind action. Only the
// root widget passed to [Run], [RunInline] or [NewPilot] is asked. Ctrl+c
// doesn't reach it when the focused widget captures the key (see
// [KeyCapturer]) or when ctrl+c continues a chord. Nothing else is a quit
// request: [Quit] and a panic end the app without asking, as does a signal
// that kills the process.
type QuitRequestHandler interface {
	OnQuitRequest()
}

// Quit exits the running application gracefully. It always quits: a
// [QuitRequestHandler] is asked about ctrl+c, not about Quit.
func Quit() {
	if appCancel != nil {
		appCancel()
	}
}

// ScreenText returns the current screen content as plain text.
// Returns empty string if no app is running.
func ScreenText() string {
	if appRenderer == nil {
		return ""
	}
	return appRenderer.ScreenText()
}

// CurrentRenderStats returns debug information for the most recent frame.
// Returns zero values if no app is currently running.
func CurrentRenderStats() RenderStats {
	if appRenderer == nil {
		return RenderStats{}
	}
	return appRenderer.Stats()
}

// Run starts the application with the given root widget and blocks until it exits.
// It takes over the whole window, in the alternate screen.
// The root widget can implement KeyHandler to receive key events that bubble up
// from focused descendants.
func Run(root Widget) error {
	return run(root, fullscreenMode{})
}

func run(root Widget, mode screenMode) (runErr error) {
	t := uv.DefaultTerminal()
	origStdinState := snapshotTTYState(os.Stdin)
	origStdoutState := snapshotTTYState(os.Stdout)
	restoreOriginalTTY := func() {
		restoreTTYState(os.Stdin, origStdinState)
		restoreTTYState(os.Stdout, origStdoutState)
	}

	if err := startTerminal(t, os.Stdin, os.Stdout); err != nil {
		restoreOriginalTTY()
		return err
	}
	// Keep Kitty keyboard protocol disabled by default, but allow explicit opt-in.
	enableKittyKeyboard, forceDisableKittyKeyboard := resolveKittyKeyboardMode()

	mode.enter(t)

	// Enable input reporting modes used by Terma (mouse + Kitty keyboard).
	enableTerminalInputModes(t.WriteString, mode.mouse(), enableKittyKeyboard, forceDisableKittyKeyboard)
	// Ask whether the mouse can be reported in pixels; see pixelPointer.
	pointer := newPixelPointer()
	windowSize := uv.NewSizeNotifier(os.Stdout)
	pointer.readWindow = func() (windowGeometry, bool) {
		cells, pixels, err := windowSize.GetWindowSize()
		return windowGeometry{cells.Width, cells.Height, pixels.Width, pixels.Height}, err == nil
	}
	_, _ = t.WriteString(pointer.query())
	// Reassembles mouse reports the decoder splits; see sgrMouseRepair.
	var sgrRepair sgrMouseRepair
	images := newImageSession(t, pointer)

	// awaitCellSizeReply waits a little for the reply to a cell size query
	// that is still out, so it isn't left for the shell (or the program run
	// next) to read as typing. Other input read meanwhile is dropped: it was
	// sent as the app was being left.
	awaitCellSizeReply := func() {
		if !pointer.replyDue() {
			return
		}
		timeout := time.NewTimer(cellSizeReplyTimeout)
		defer timeout.Stop()
		for pointer.replyDue() {
			select {
			case ev, ok := <-t.Events():
				if !ok {
					return
				}
				if reply, isReply := ev.(uv.CellSizeEvent); isReply {
					pointer.recordCellSize(reply)
				}
			case <-timeout.C:
				return
			}
		}
	}

	// shutdownTerminal restores the terminal to its normal state.
	// Safe to call multiple times (Shutdown is idempotent).
	shutdownTerminal := func() {
		awaitCellSizeReply()
		images.close(t)
		mode.leave(t)
		// First, disable modes while the terminal session is still active.
		// Some emulators/shell multiplexer stacks can scope keyboard protocol
		// state to screen buffers, so doing this before shutdown is more
		// reliable than only restoring after shutdown.
		preRestoreDone := false
		disableTerminalInputModes(t.WriteString, enableKittyKeyboard, forceDisableKittyKeyboard, false)
		if err := t.Flush(); err == nil {
			preRestoreDone = true
		}

		shutdownErr := t.Shutdown(context.Background())
		aggressiveRestore := shutdownErr != nil || boolEnv("TERMA_AGGRESSIVE_TERMINAL_RESTORE")
		// Write restore sequences directly to stdout after Shutdown.
		//
		// When a panic occurs before the first Display() call, Shutdown's
		// restoreState has no recorded lastState, so it skips exiting alt
		// screen and showing the cursor. However, Shutdown DOES flush the
		// internal buffer which contains the enter-alt-screen and mouse-enable
		// sequences that were buffered during Start(). This leaves the
		// terminal stuck in alt screen with mouse tracking enabled.
		//
		// Writing these sequences directly to stdout (the output device used
		// by DefaultTerminal) ensures the terminal is fully restored.
		mode.restored()
		_, _ = os.Stdout.WriteString(ansi.SetModeTextCursorEnable)
		// If pre-shutdown restore succeeded, avoid a second Kitty pop on stdout.
		postRestoreKitty := (enableKittyKeyboard || forceDisableKittyKeyboard) && !preRestoreDone
		disableTerminalInputModes(os.Stdout.WriteString, postRestoreKitty, false, aggressiveRestore)
		if boolEnv("TERMA_FORCE_TERMINAL_RIS") {
			_, _ = os.Stdout.WriteString(ansi.ResetInitialState)
		}
		restoreOriginalTTY()
	}

	ctx, cancel := context.WithCancel(context.Background())
	appCancel = cancel
	setAppRuntimeState(ctx, newDispatchQueue())

	// Create animation controller for this app
	animController := NewAnimationController(defaultFPS)
	currentController = animController

	// Create render and dispatch trigger channels
	swapRenderTrigger(make(chan struct{}, 1))
	swapDispatchTrigger(make(chan struct{}, 1))

	// Track event loop goroutine so we can wait for it during shutdown.
	eventLoopDone := make(chan struct{})
	eventLoopStarted := false

	// Single cleanup defer handles both normal exit and panic recovery.
	// On panic: recover captures it, then we cancel context, wait for the
	// event loop goroutine to exit, and restore the terminal cleanly.
	// Without recovery, panics write to the alternate screen buffer which
	// is discarded on exit, making the error invisible.
	defer func() {
		if r := recover(); r != nil {
			recordPanic(Panic{
				Message:    fmt.Sprint(r),
				StackTrace: string(debug.Stack()),
			})
			runErr = ErrPanicked
		}

		cancel()
		if eventLoopStarted {
			<-eventLoopDone
		}

		appCancel = nil
		appRenderer = nil
		setSuspender(nil)
		finishClipboardWork(clipboardShutdownTimeout, t.WriteString)
		resetClipboardReads()
		swapRenderTrigger(nil)
		swapDispatchTrigger(nil)
		currentController = nil
		clearAppRuntimeState()
		animController.Stop()

		shutdownTerminal()
		renderPanics()
	}()

	// Get initial terminal size
	size := t.Size()
	width, height := size.Width, size.Height
	debugOverlayEnabled := os.Getenv("TERMA_DEBUG_OVERLAY") != ""
	if debugOverlayEnabled {
		EnableDebugRenderCause()
	}

	canvas, canvasWidth, canvasHeight := mode.canvas(t, width, height)
	session := newAppSession(root, canvas, canvasWidth, canvasHeight, time.Now)
	renderer := session.renderer
	pointer.setWindow(windowGeometry{cols: width, rows: height})
	images.geometry(renderer)
	appRenderer = renderer

	var (
		coalescedRenderRequests int
		overrunFrames           int
		lastFrameDuration       time.Duration
		lastOverlayWidth        int
		lastCauseOverlayWidth   int
		lastStatsOverlayWidth   int
		lastDamageOverlayWidth  int
	)

	drawDebugOverlay := func() {
		if !debugOverlayEnabled || width <= 0 || height <= 0 {
			return
		}

		frameMs := float64(lastFrameDuration.Microseconds()) / 1000.0
		text := fmt.Sprintf("frame %.2fms coalesced %d overrun %d", frameMs, coalescedRenderRequests, overrunFrames)
		textWidth := ansi.StringWidth(text)
		if textWidth < lastOverlayWidth {
			text += strings.Repeat(" ", lastOverlayWidth-textWidth)
		} else {
			lastOverlayWidth = textWidth
		}

		cause := LastRenderCause()
		if cause == "" {
			cause = "(none)"
		}
		causeText := fmt.Sprintf("cause %s", cause)
		causeWidth := ansi.StringWidth(causeText)
		if causeWidth < lastCauseOverlayWidth {
			causeText += strings.Repeat(" ", lastCauseOverlayWidth-causeWidth)
		} else {
			lastCauseOverlayWidth = causeWidth
		}

		stats := renderer.Stats()
		mode := stats.FrameMode
		if mode == "" {
			mode = "(none)"
		}
		modeLabel := mode
		switch mode {
		case string(rendererFramePartial):
			modeLabel = "partial repaint"
		case string(rendererFrameFull):
			modeLabel = "full render"
		case string(rendererFrameReflow):
			modeLabel = "relayout + partial repaint"
		case string(rendererFrameCursor):
			modeLabel = "cursor cell only"
		}
		statsText := fmt.Sprintf(
			"last frame: %s | rebuilt %d | relaid out %d | repainted %d",
			modeLabel,
			stats.BuildCount,
			stats.LayoutCount,
			stats.PaintCount,
		)
		statsWidth := ansi.StringWidth(statsText)
		if statsWidth < lastStatsOverlayWidth {
			statsText += strings.Repeat(" ", lastStatsOverlayWidth-statsWidth)
		} else {
			lastStatsOverlayWidth = statsWidth
		}

		damageText := "repaint area: none"
		if len(stats.DamagedRects) > 0 {
			damageUnion := stats.DamagedRects[0]
			for _, rect := range stats.DamagedRects[1:] {
				damageUnion = damageUnion.Union(rect)
			}
			damageText = fmt.Sprintf(
				"repaint area: %dx%d at %d,%d",
				damageUnion.Width,
				damageUnion.Height,
				damageUnion.X,
				damageUnion.Y,
			)
		}
		damageWidth := ansi.StringWidth(damageText)
		if damageWidth < lastDamageOverlayWidth {
			damageText += strings.Repeat(" ", lastDamageOverlayWidth-damageWidth)
		} else {
			lastDamageOverlayWidth = damageWidth
		}

		ctx := NewRenderContext(t, width, height, nil, nil, BuildContext{}, nil)
		ctx.DrawStyledText(0, 0, text, Style{
			ForegroundColor: BrightWhite,
			BackgroundColor: Black,
		})
		if height > 1 {
			ctx.DrawStyledText(0, 1, causeText, Style{
				ForegroundColor: BrightWhite,
				BackgroundColor: Black,
			})
		}
		if height > 2 {
			ctx.DrawStyledText(0, 2, statsText, Style{
				ForegroundColor: BrightWhite,
				BackgroundColor: Black,
			})
		}
		if height > 3 {
			ctx.DrawStyledText(0, 3, damageText, Style{
				ForegroundColor: BrightWhite,
				BackgroundColor: Black,
			})
		}
	}

	renderInterval := time.Second / time.Duration(defaultFPS)

	// Render and update focusables
	display := func() {
		startTime := time.Now()
		session.frame()
		positionCursor(t, renderer.WidgetByID(session.focus.FocusedID()))

		// Sequences queued with WriteTerminal (clipboard writes and reads)
		// go out with this frame.
		for _, seq := range takeTerminalWrites() {
			_, _ = t.WriteString(seq)
		}
		debugRows := 0
		if debugOverlayEnabled {
			debugRows = min(height, 4)
		}
		err := mode.present(t, renderer, func() error {
			return images.present(t, renderer, drawDebugOverlay, debugRows)
		})
		if err != nil {
			Log("Image presentation: %v", err)
		}

		elapsed := time.Since(startTime)
		lastFrameDuration = elapsed
		if elapsed > renderInterval {
			overrunFrames++
		}

		Log("Render complete in %.3fms, %d widgets registered", float64(elapsed.Microseconds())/1000.0, len(renderer.widgetRegistry.entries))
	}

	scheduler := newFrameScheduler(renderInterval, display)
	renderNow := scheduler.renderNow
	requestRender := func() {
		if scheduler.request() {
			coalescedRenderRequests++
		}
	}

	// suspend hands the terminal back to the shell, runs fn, then takes the
	// terminal back and redraws everything. Used for ctrl+z and RunExternal.
	suspend := func(fn func() error) error {
		awaitCellSizeReply()
		// Disable input reporting modes so the shell (or the program run)
		// gets plain keyboard input.
		disableTerminalInputModes(t.WriteString, enableKittyKeyboard, forceDisableKittyKeyboard, false)
		// Pause stops reading input and restores the tty.
		_ = mode.pause(t)

		err := fn()

		_ = mode.resume(t)
		enableTerminalInputModes(t.WriteString, mode.mouse(), enableKittyKeyboard, forceDisableKittyKeyboard)
		_, _ = t.WriteString(pointer.resume())
		// Cleanup reset the pointer; reapply it even if the mouse hasn't moved.
		session.mouse.pointerSequence = ""
		// The screen was used by something else meanwhile; repaint it all.
		// Schedule the frame rather than drawing it here: fn may have been
		// run from a Dispatch callback, inside a frame.
		images.reset(t)
		renderer.fullRenderRequired = true
		t.Erase()
		scheduleRender()
		return err
	}
	setSuspender(suspend)

	// Initial render
	renderNow()

	// Event loop
	eventLoopStarted = true
	go func() {
		defer close(eventLoopDone)
		defer scheduler.stopTimer()
		defer func() {
			if r := recover(); r != nil {
				recordPanic(Panic{
					Message:    fmt.Sprint(r),
					StackTrace: string(debug.Stack()),
				})
				cancel()
			}
		}()
		termEvents := t.Events()
		var cursorTicker *time.Ticker
		defer func() {
			if cursorTicker != nil {
				cursorTicker.Stop()
			}
		}()
		for {
			// No cursor timer (or idle wakeups) without a visible focused editor.
			var cursorTick <-chan time.Time
			if session.cursorPulseActive() {
				if cursorTicker == nil {
					cursorTicker = time.NewTicker(cursorPulseInterval)
				}
				cursorTick = cursorTicker.C
			} else if cursorTicker != nil {
				cursorTicker.Stop()
				cursorTicker = nil
			}
			select {
			case <-ctx.Done():
				return
			case <-currentRenderTrigger():
				requestRender()
			case <-currentDispatchTrigger():
				if session.drainDispatchesNeedsFrame() {
					if trigger := currentRenderTrigger(); trigger != nil {
						select {
						case <-trigger:
						default:
						}
					}
					requestRender()
				}
			case <-animController.Tick():
				animController.Update()
				requestRender()
			case <-scheduler.timerCh:
				if scheduler.pending {
					renderNow()
				}
			case <-cursorTick:
				startTime := time.Now()
				if !scheduler.pending && session.advanceCursorPulse() {
					// Bypass session.frame and mode/image presentation: those
					// may traverse the tree or copy the entire screen. Inline
					// and image canvases need only this one cell copied out.
					cursor := &renderer.textCursor
					if renderer.terminal != t && renderer.presentation != t {
						t.SetCell(cursor.x, cursor.y, &cursor.frames[cursor.level])
					}
					drawDebugOverlay()
					if err := t.Display(); err != nil {
						Log("Cursor presentation: %v", err)
					}
					lastFrameDuration = time.Since(startTime)
				}
			case ev, ok := <-termEvents:
				if !ok {
					return
				}
				// Motion can arrive faster than it is handled (the terminal
				// reports every cell crossed, or every pixel with pixel
				// reporting); only the latest position matters. The pixel
				// pointer ignores mouse events, so it can't change mid-burst.
				if motion, isMotion := ev.(uv.MouseMotionEvent); isMotion {
					sgrRepair.reset()
					latest, next := coalesceMouseMotion(motion, termEvents)
					located, subX, subY := pointer.locateMotion(latest)
					if placed, ok := mode.locate(located); ok && session.mouse.motion(placed.(uv.MouseMotionEvent), subX, subY) {
						requestRender()
					}
					if next == nil {
						continue
					}
					ev = next
				}
				// Consecutive window size updates (with interleaved pixel size
				// reports from SIGWINCH) collapse to the latest dimensions so
				// a resize drag never paints stale intermediate sizes.
				if resize, isResize := ev.(uv.WindowSizeEvent); isResize {
					sgrRepair.reset()
					latest, pixel, next := coalesceWindowSize(resize, termEvents)
					if seq := pointer.handle(latest); seq != "" {
						_, _ = t.WriteString(seq)
						_ = t.Flush()
					}
					images.handle(latest, renderer)
					if pixel != nil {
						if seq := pointer.handle(*pixel); seq != "" {
							_, _ = t.WriteString(seq)
							_ = t.Flush()
						}
						images.handle(*pixel, renderer)
					}
					if placedEv, placed := mode.locate(latest); placed {
						size := placedEv.(uv.WindowSizeEvent)
						mode.resize(t, renderer, size.Width, size.Height)
						images.erased()
						width = size.Width
						height = size.Height
						requestRender()
					}
					if next == nil {
						continue
					}
					ev = next
				}
				// A report with a negative coordinate (the pointer outside
				// the window, in pixel mode) arrives in pieces, mostly as key
				// presses; hold them and handle the mouse event they make.
				if ev = sgrRepair.feed(ev); ev == nil {
					continue
				}
				if mode.handle(ev) {
					continue
				}
				if seq := pointer.handle(ev); seq != "" {
					_, _ = t.WriteString(seq)
					_ = t.Flush()
				}
				images.handle(ev, renderer)
				if renderer.imageUsed {
					switch ev.(type) {
					case uv.CellSizeEvent, uv.WindowPixelSizeEvent, uv.ModeReportEvent, uv.PrimaryDeviceAttributesEvent, uv.TerminalVersionEvent, uv.KittyGraphicsEvent:
						requestRender()
					}
				}
				// Pixel positions become cells, keeping the pointer's place
				// within its cell for widgets that track it precisely.
				ev, subX, subY := pointer.locateEvent(ev)
				ev, placed := mode.locate(ev)
				if !placed {
					continue
				}
				switch ev := ev.(type) {
				case uv.WindowSizeEvent:
					mode.resize(t, renderer, ev.Width, ev.Height)
					images.erased()
					width = ev.Width
					height = ev.Height
					requestRender()
				case uv.WindowPixelSizeEvent, uv.CellSizeEvent, uv.ModeReportEvent:
					// Shared mouse/image geometry and capability replies (above).
				case uv.KeyPressEvent:
					// Input goes to what's on screen, so draw a pending frame first.
					if scheduler.pending {
						renderNow()
					}
					if !session.focus.capturesKey(KeyEvent{event: ev}) {
						// Screen export keybind
						if ev.MatchString("ctrl+shift+s") {
							exportScreenToFile()
							continue
						}
						// Suspend on Ctrl+Z
						if ev.MatchString("ctrl+z") {
							_ = suspend(func() error {
								return uv.Suspend() // Blocks until resumed via `fg`
							})
							continue
						}
					}
				case uv.PasteEvent:
					if scheduler.pending {
						renderNow()
					}
				case uv.PasteStartEvent, uv.PasteEndEvent:
					// The terminal reader assembles the paste into a PasteEvent.
					continue
				}
				switch session.handle(ev, subX, subY) {
				case inputQuit:
					cancel()
					return
				case inputRender:
					requestRender()
				case inputIgnored:
					switch ev.(type) {
					case uv.WindowSizeEvent, uv.WindowPixelSizeEvent, uv.CellSizeEvent, uv.ModeReportEvent:
					default:
						Log("Unhandled event: %T %v", ev, ev)
					}
				}
			}
		}
	}()

	<-ctx.Done()
	return runErr
}

// coalesceWindowSize folds queued WindowSizeEvent and WindowPixelSizeEvent
// reports into the latest dimensions so rapid terminal resizes don't trigger
// redundant intermediate redraws. It returns the latest cell size, the latest
// interleaved pixel size (if any), and the first non-resize event encountered.
func coalesceWindowSize(ev uv.WindowSizeEvent, events <-chan uv.Event) (uv.WindowSizeEvent, *uv.WindowPixelSizeEvent, uv.Event) {
	var pixel *uv.WindowPixelSizeEvent
	for {
		select {
		case next, ok := <-events:
			if !ok {
				return ev, pixel, nil
			}
			switch e := next.(type) {
			case uv.WindowSizeEvent:
				ev = e
			case uv.WindowPixelSizeEvent:
				p := e
				pixel = &p
			default:
				return ev, pixel, next
			}
		default:
			return ev, pixel, nil
		}
	}
}

// dispatchKey routes a key press. The next key of a chord in progress goes
// only to the keybinds that can continue it. Otherwise an overlay capturing
// keys (jump mode) takes it first; then Escape dismisses the top overlay if
// it allows that; then it goes to the focused widget, bubbling up through its
// ancestors; then to global keybinds (Jumper's toggle key), which work even
// with focus in an overlay; and finally to the root widget, which handles
// keys when nothing is focused.
func dispatchKey(renderer *Renderer, focusManager *FocusManager, root Widget, event KeyEvent) {
	if focusManager.chordPending() {
		focusManager.continueChord(event, renderer.focusCollector.globalKeybinds)
		return
	}
	if event.MatchString("escape") && renderer.cancelDrag() {
		return
	}
	if renderer.captureKey(event) {
		return
	}

	if event.MatchString("escape") {
		if topFloat := renderer.TopFloat(); topFloat != nil {
			if topFloat.Config.shouldDismissOnEsc() && topFloat.Config.OnDismiss != nil {
				topFloat.Config.OnDismiss()
				return
			}
		}
	}

	if focusManager.HandleKey(event) {
		return
	}
	if focusManager.matchKeybinds(event, renderer.focusCollector.globalKeybinds) {
		return
	}
	if provider, ok := root.(KeybindProvider); ok && focusManager.matchKeybinds(event, provider.Keybinds()) {
		return
	}
	if handler, ok := root.(KeyHandler); ok {
		handler.OnKey(event)
	}
}

// exportScreenToFile saves the current screen content to a timestamped file.
func exportScreenToFile() {
	if appRenderer == nil {
		return
	}

	text := appRenderer.ScreenText()
	timestamp := time.Now().Format("20060102-150405")
	filename := fmt.Sprintf("terma-screenshot-%s.txt", timestamp)

	if err := os.WriteFile(filename, []byte(text), 0644); err != nil {
		Log("Screen export failed: %v", err)
		return
	}

	Log("Screen exported to %s", filename)
}
