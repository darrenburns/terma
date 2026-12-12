package terma

import (
	"reflect"
	"slices"
	"strings"

	uv "github.com/darrenburns/ultraviolet"
)

// KeyEvent wraps a key press event from ultraviolet.
type KeyEvent struct {
	event uv.KeyPressEvent
}

// MatchString returns true if the key matches one of the given strings.
// Examples: "enter", "tab", "a", "ctrl+a", "shift+enter", "alt+tab"
func (k KeyEvent) MatchString(s ...string) bool {
	return k.event.MatchString(s...)
}

// Key returns the underlying key string representation.
func (k KeyEvent) Key() string {
	return k.event.String()
}

// Text returns the actual text input from the key event.
// This returns the literal characters typed, including space as " ".
// Returns empty string for non-text keys like arrows, function keys, etc.
func (k KeyEvent) Text() string {
	return uv.Key(k.event).Text
}

// Raw returns the key event, including modifiers and alternate key codes.
func (k KeyEvent) Raw() uv.KeyPressEvent {
	return k.event
}

// MouseEvent wraps a mouse interaction with click-chain metadata.
// Wheel events use Button for direction and have ClickCount zero.
type MouseEvent struct {
	X, Y       int // Absolute screen coordinates
	LocalX     int // X offset within the widget (0 = left edge)
	LocalY     int // Y offset within the widget (0 = top edge)
	Button     uv.MouseButton
	Mod        uv.KeyMod
	ClickCount int // 1=single, 2=double, 3=triple, etc
	WidgetID   string

	// SubCellX and SubCellY place the pointer within its cell, from 0 (left or
	// top edge) up to 1. They are exact when the terminal reports the pointer
	// in pixels, and 0.5 (the cell's centre) otherwise.
	SubCellX, SubCellY float64
}

// HoverEventType identifies the hover transition kind.
type HoverEventType int

const (
	// HoverEnter indicates the pointer entered a widget.
	HoverEnter HoverEventType = iota
	// HoverLeave indicates the pointer left a widget.
	HoverLeave
)

// HoverEventSource identifies what caused a hover transition.
type HoverEventSource int

const (
	// HoverSourcePointer indicates a transition resolved from mouse motion input,
	// including motion reports that change only the button or modifier state.
	// It is the zero value for compatibility with manually constructed events.
	HoverSourcePointer HoverEventSource = iota
	// HoverSourceLayout indicates a transition resolved after rendering at the
	// last known pointer position, without new pointer input. For example, a
	// widget appeared, disappeared, moved, or changed its hit-testing behavior.
	HoverSourceLayout
)

// HoverEvent describes a pointer hover transition for a widget.
type HoverEvent struct {
	Type HoverEventType
	// Source distinguishes pointer input from layout reconciliation. Both sources
	// update hovered state and dispatch leave before enter when the target changes.
	Source HoverEventSource
	// Absolute screen coordinates of the pointer.
	X, Y int
	// Local coordinates relative to the target widget's bounds.
	LocalX, LocalY int
	Button         uv.MouseButton
	Mod            uv.KeyMod
	// WidgetID is the ID of the target widget receiving this event.
	WidgetID string
	// PreviousWidgetID is the widget hovered before the transition.
	PreviousWidgetID string
	// NextWidgetID is the widget hovered after the transition.
	NextWidgetID string
}

// Identifiable is implemented by widgets that provide an identity.
// If WidgetID() returns a non-empty string, that ID takes precedence
// over the position-based AutoID for focus management and hit testing.
// The ID should be unique among siblings and persist across rebuilds.
type Identifiable interface {
	WidgetID() string
}

// Focusable is implemented by widgets that can receive keyboard focus.
type Focusable interface {
	// OnKey is called when the widget has focus and a key is pressed.
	// Return true if the key was handled, false to propagate.
	OnKey(event KeyEvent) bool

	// IsFocusable returns whether this widget can currently receive focus.
	// This allows widgets to dynamically enable/disable focus.
	IsFocusable() bool
}

// KeyHandler is implemented by widgets that want to handle key events.
// Unlike Focusable, any widget in the tree can implement this to receive
// bubbling key events from focused descendants.
type KeyHandler interface {
	OnKey(event KeyEvent) bool
}

// Clickable is implemented by widgets that respond to mouse clicks.
type Clickable interface {
	OnClick(event MouseEvent)
}

// MouseDownHandler is implemented by widgets that respond to mouse button presses.
type MouseDownHandler interface {
	OnMouseDown(event MouseEvent)
}

// MouseUpHandler is implemented by widgets that respond to mouse button releases.
// A release goes to the widget that received the press, even if the pointer
// has since moved off it, so a drag always ends where it started.
type MouseUpHandler interface {
	OnMouseUp(event MouseEvent)
}

// MouseMoveHandler is implemented by widgets that respond to mouse movement during drag.
// It is called while a button pressed on the widget is held, wherever the
// pointer goes; LocalX and LocalY can then lie outside the widget.
type MouseMoveHandler interface {
	OnMouseMove(event MouseEvent)
}

// PointerMoveHandler is implemented by widgets that follow the pointer while
// it is over them, such as a widget that paints many rows itself and
// highlights the one under the pointer. Unlike MouseMoveHandler it needs no
// press.
//
// OnPointerMove is called on the hovered widget (the same direct target that
// receives OnHover; it does not bubble) each time the pointer's cell within it
// changes: on mouse motion, and after a frame when the widget moved or
// scrolled under a still pointer. The first call follows HoverEnter. LocalX
// and LocalY are relative to the widget's bounds and ClickCount is 0.
//
// Button is MouseNone when the pointer rests with nothing held. During a
// press it is the held button, whichever widget took the press, and a press
// or release without motion is delivered as a change of Button; ignore events
// with a button to follow only the resting pointer. A disabled widget is not
// told. There is no call when the pointer leaves: implement Hoverable and
// treat HoverLeave as the end.
type PointerMoveHandler interface {
	OnPointerMove(event MouseEvent)
}

// MouseWheelHandler receives wheel input over a widget or its descendants.
// Return true to consume the event. Returning false lets the widget's normal
// scrolling run, then bubbles to its ancestors, innermost first.
// Button is MouseWheelUp, MouseWheelDown, MouseWheelLeft or MouseWheelRight.
type MouseWheelHandler interface {
	OnMouseWheel(event MouseEvent) bool
}

// Hoverable is implemented by widgets that respond to hover transitions.
type Hoverable interface {
	OnHover(event HoverEvent)
}

// KeyCapturer is implemented by widgets that capture certain key events,
// preventing them from bubbling to ancestors or invoking built-in shortcuts
// such as Tab navigation, Ctrl+C, Ctrl+Z, and screen export. When it has focus,
// ancestor keybinds are filtered based on CapturesKey() - only keybinds
// for keys that are NOT captured will be shown in the KeybindBar.
//
// For example, a text input captures printable characters (typing "q" inserts
// text rather than triggering a "quit" keybind), but allows "escape" or
// "ctrl+j" to bubble up.
type KeyCapturer interface {
	// CapturesKey returns true if this widget captures the given key,
	// preventing it from bubbling to ancestors.
	CapturesKey(key string) bool
}

// CursorProvider positions the terminal cursor relative to the widget's border
// box. A hidden cursor still positions input-method candidate windows.
type CursorProvider interface {
	CursorPosition() (x, y int, visible bool)
}

// Blurrable is implemented by widgets that want to be notified when they
// lose keyboard focus. The framework calls OnBlur() when focus moves away
// from the widget.
type Blurrable interface {
	OnBlur()
}

// FocusTrapper is implemented by widgets that trap focus within their subtree.
// Tab/Shift+Tab cycling is constrained to focusables within the innermost active trap.
type FocusTrapper interface {
	TrapsFocus() bool
}

// FocusableEntry pairs a focusable widget with its identity and ancestor chain.
type FocusableEntry struct {
	ID        string
	Focusable Focusable
	// Ancestors is the chain of widgets from root to this widget's parent
	// that implement KeyHandler or KeybindProvider.
	// Used for bubbling key events up the tree.
	Ancestors []Widget
	// TrapID is the ID of the innermost FocusTrapper ancestor, or "" if none.
	// Used to constrain Tab/Shift+Tab cycling within a trap scope.
	TrapID string
}

// FocusManager tracks the currently focused widget and handles navigation.
type FocusManager struct {
	// focusables is the ordered list of focusable widgets (in tab order)
	focusables []FocusableEntry

	// focusedID is the ID of the currently focused widget ("" if none)
	focusedID string

	// savedFocusStack stores focused widget IDs saved before entering modals.
	// Push when a modal opens, pop when it closes, to restore prior focus.
	savedFocusStack []string

	// rootWidget is the root widget of the application, used to include
	// root-level keybinds in ActiveKeybinds() when nothing is focused
	rootWidget Widget

	// keybindLabels is what ActiveKeybinds returned at the last syncKeybinds.
	// keybindsVersion changes with it, so widgets showing keybinds rebuild.
	keybindLabels   []keybindLabel
	keybindsVersion Signal[int]

	// chord is the chord in progress, if a key press started one.
	chord keyChord
}

// keybindLabel is the part of a Keybind that a footer or help screen shows.
type keybindLabel struct {
	key, name string
	hidden    bool
}

// NewFocusManager creates a new focus manager.
func NewFocusManager() *FocusManager {
	return &FocusManager{keybindsVersion: NewSignal(0)}
}

// syncKeybinds reports whether the active keybinds' labels changed since the
// last call, and notifies widgets that read ActiveKeybinds if so. Keybinds()
// often depends on state no build subscribed to, such as a selection or a
// cursor, so the app checks around every frame.
func (fm *FocusManager) syncKeybinds() bool {
	binds := fm.ActiveKeybinds()
	if slices.EqualFunc(binds, fm.keybindLabels, func(kb Keybind, label keybindLabel) bool {
		return label == keybindLabel{kb.Key, kb.Name, kb.Hidden}
	}) {
		return false
	}
	fm.keybindLabels = make([]keybindLabel, len(binds))
	for i, kb := range binds {
		fm.keybindLabels[i] = keybindLabel{kb.Key, kb.Name, kb.Hidden}
	}
	fm.keybindsVersion.Update(func(v int) int { return v + 1 })
	return true
}

// SetRootWidget sets the root widget for including root-level keybinds.
func (fm *FocusManager) SetRootWidget(root Widget) {
	fm.rootWidget = root
}

// SetFocusables updates the list of focusable widgets.
// Called after each render to update the tab order.
func (fm *FocusManager) SetFocusables(focusables []FocusableEntry) {
	fm.focusables = focusables

	// Log collected focusables
	if len(focusables) > 0 {
		Log("SetFocusables: %d focusable widgets collected", len(focusables))
		for i, entry := range focusables {
			Log("  [%d] ID=%q Type=%T", i, entry.ID, entry.Focusable)
		}
	}

	// If we have a focused ID, verify it still exists
	if fm.focusedID != "" {
		found := false
		for _, entry := range focusables {
			if entry.ID == fm.focusedID {
				found = true
				break
			}
		}
		if !found {
			Log("SetFocusables: focused ID %q no longer exists, clearing focus", fm.focusedID)
			fm.focusedID = ""
		}
	}

	// If no focus and there are focusables, focus the first one
	if fm.focusedID == "" && len(focusables) > 0 {
		fm.focusedID = focusables[0].ID
		Log("SetFocusables: auto-focusing first widget %q", fm.focusedID)
	}
}

// Focused returns the currently focused widget, or nil if none.
func (fm *FocusManager) Focused() Focusable {
	for _, entry := range fm.focusables {
		if entry.ID == fm.focusedID {
			return entry.Focusable
		}
	}
	return nil
}

// FocusedID returns the ID of the focused widget ("" if none).
func (fm *FocusManager) FocusedID() string {
	return fm.focusedID
}

// focusedEntry returns the focused widget's entry, or nil if none.
func (fm *FocusManager) focusedEntry() *FocusableEntry {
	for i := range fm.focusables {
		if fm.focusables[i].ID == fm.focusedID {
			return &fm.focusables[i]
		}
	}
	return nil
}

func (fm *FocusManager) capturesKey(event KeyEvent) bool {
	entry := fm.focusedEntry()
	if entry == nil {
		return false
	}
	capturer, ok := entry.Focusable.(KeyCapturer)
	return ok && capturer.CapturesKey(event.Key())
}

// ActiveKeybinds returns the declarative keybindings a key press can reach
// now: the focused widget's, its ancestors', then the root widget's, in the
// order key handling checks them.
//
// A keybind is left out when key handling would never get to it:
//   - an earlier widget binds its first key press, or, for an ancestor's
//     keybind, the focused widget captures that key (KeyCapturer), so it
//     doesn't bubble up;
//   - it runs an action on a key press that also starts a chord in the same
//     widget, where the chord wins. A group label (no Action) stays.
//
// While a chord is in progress, only the keybinds that continue it are
// returned, keyed by the key presses still to come.
func (fm *FocusManager) ActiveKeybinds() []Keybind {
	entry := fm.focusedEntry()
	var capturer KeyCapturer
	focusedLists := 0
	if entry != nil {
		if _, ok := entry.Focusable.(KeybindProvider); ok {
			focusedLists = 1
		}
		// The next key of a chord isn't captured: it goes to the chord.
		if !fm.chordPending() {
			capturer, _ = entry.Focusable.(KeyCapturer)
		}
	}

	var keybinds []Keybind
	claimed := make(map[string]bool) // first key presses an earlier widget handles
	for i, list := range fm.keybindChain(nil) {
		prefixes := chordPrefixes(list)
		var firsts []string
		for _, kb := range list {
			steps := keySteps(kb.Key)
			if len(steps) == 0 || claimed[steps[0]] {
				continue
			}
			if i >= focusedLists && capturer != nil && capturer.CapturesKey(steps[0]) {
				continue
			}
			firsts = append(firsts, steps[0])
			if kb.Action != nil && prefixes[strings.Join(steps, " ")] {
				continue
			}
			keybinds = append(keybinds, kb)
		}
		for _, first := range firsts {
			claimed[first] = true
		}
	}

	if fm.chordPending() {
		return fm.chordContinuations(keybinds)
	}
	return keybinds
}

// isRootWidget reports whether widget is the root widget, which is often
// also the outermost ancestor of the focused widget. Only a pointer root is
// recognised: comparing widgets of other types could panic.
func (fm *FocusManager) isRootWidget(widget Widget) bool {
	if fm.rootWidget == nil || reflect.ValueOf(widget).Kind() != reflect.Pointer {
		return false
	}
	return widget == fm.rootWidget
}

// notifyBlur calls OnBlur on the currently focused widget if it implements Blurrable.
func (fm *FocusManager) notifyBlur() {
	focused := fm.Focused()
	if focused == nil {
		return
	}
	if blurrable, ok := focused.(Blurrable); ok {
		blurrable.OnBlur()
	}
}

// FocusByID sets focus to the widget with the given ID.
func (fm *FocusManager) FocusByID(id string) {
	if id == fm.focusedID {
		return // No change
	}
	for _, entry := range fm.focusables {
		if entry.ID == id && entry.Focusable.IsFocusable() {
			fm.notifyBlur()
			fm.focusedID = id
			return
		}
	}
}

// IsInModalTrap returns true if the currently focused widget is inside a focus trap.
// Used to avoid re-saving focus on every render when a modal is already open.
func (fm *FocusManager) IsInModalTrap() bool {
	return fm.activeTrapID() != ""
}

// SaveFocus pushes the current focused ID onto the saved focus stack.
// Call this before moving focus into a modal so the prior focus can be
// restored when the modal closes via RestoreFocus.
func (fm *FocusManager) SaveFocus() {
	fm.savedFocusStack = append(fm.savedFocusStack, fm.focusedID)
}

// RestoreFocus pops the most recently saved focus ID from the stack
// and moves focus back to it. Returns the restored ID, or "" if the
// stack was empty.
func (fm *FocusManager) RestoreFocus() string {
	if len(fm.savedFocusStack) == 0 {
		return ""
	}
	id := fm.savedFocusStack[len(fm.savedFocusStack)-1]
	fm.savedFocusStack = fm.savedFocusStack[:len(fm.savedFocusStack)-1]
	if id != "" {
		fm.FocusByID(id)
	}
	return id
}

// activeTrapID returns the TrapID of the currently focused widget.
// Returns "" if no widget is focused or the focused widget is not in a trap.
func (fm *FocusManager) activeTrapID() string {
	for _, entry := range fm.focusables {
		if entry.ID == fm.focusedID {
			return entry.TrapID
		}
	}
	return ""
}

// focusablesInScope returns the focusable entries that are in the given trap scope.
// If trapID is "", returns all focusables (no trap active).
func (fm *FocusManager) focusablesInScope(trapID string) []FocusableEntry {
	if trapID == "" {
		return fm.focusables
	}
	var scoped []FocusableEntry
	for _, entry := range fm.focusables {
		if entry.TrapID == trapID {
			scoped = append(scoped, entry)
		}
	}
	return scoped
}

// FocusNext moves focus to the next focusable widget (Tab).
// If the focused widget is within a focus trap, cycling is constrained to that trap.
func (fm *FocusManager) FocusNext() {
	if len(fm.focusables) == 0 {
		Log("FocusNext: no focusables available")
		return
	}

	oldID := fm.focusedID
	trapID := fm.activeTrapID()
	candidates := fm.focusablesInScope(trapID)
	if len(candidates) == 0 {
		Log("FocusNext: no focusables in scope (trapID=%q)", trapID)
		return
	}

	// Find the current position within the scoped candidates
	startIndex := -1
	for i, entry := range candidates {
		if entry.ID == fm.focusedID {
			startIndex = i
			break
		}
	}

	// Find next focusable widget within candidates
	for i := 0; i < len(candidates); i++ {
		nextIndex := (startIndex + 1 + i) % len(candidates)
		if candidates[nextIndex].Focusable.IsFocusable() {
			newID := candidates[nextIndex].ID
			if newID != oldID {
				fm.notifyBlur()
			}
			fm.focusedID = newID
			Log("FocusNext: %q -> %q (trapID=%q)", oldID, fm.focusedID, trapID)
			return
		}
	}
	Log("FocusNext: no focusable widget found in scope (trapID=%q)", trapID)
}

// FocusPrevious moves focus to the previous focusable widget (Shift+Tab).
// If the focused widget is within a focus trap, cycling is constrained to that trap.
func (fm *FocusManager) FocusPrevious() {
	if len(fm.focusables) == 0 {
		Log("FocusPrevious: no focusables available")
		return
	}

	oldID := fm.focusedID
	trapID := fm.activeTrapID()
	candidates := fm.focusablesInScope(trapID)
	if len(candidates) == 0 {
		Log("FocusPrevious: no focusables in scope (trapID=%q)", trapID)
		return
	}

	// Find the current position within the scoped candidates
	startIndex := 0
	for i, entry := range candidates {
		if entry.ID == fm.focusedID {
			startIndex = i
			break
		}
	}

	// Find previous focusable widget within candidates
	for i := 0; i < len(candidates); i++ {
		prevIndex := (startIndex - 1 - i + len(candidates)) % len(candidates)
		if candidates[prevIndex].Focusable.IsFocusable() {
			newID := candidates[prevIndex].ID
			if newID != oldID {
				fm.notifyBlur()
			}
			fm.focusedID = newID
			Log("FocusPrevious: %q -> %q (trapID=%q)", oldID, fm.focusedID, trapID)
			return
		}
	}
	Log("FocusPrevious: no focusable widget found in scope (trapID=%q)", trapID)
}

// HandleKey routes a key event to the focused widget, bubbling up if not handled.
// For each widget in the chain, declarative keybindings (KeybindProvider) are
// checked first, then the imperative OnKey handler.
// Returns true if the key was handled.
func (fm *FocusManager) HandleKey(event KeyEvent) bool {
	Log("---------")
	Log("HandleKey: received key %q", event.Key())

	captured := fm.capturesKey(event)
	if !captured && event.MatchString("tab") {
		Log("HandleKey: tab navigation triggered")
		fm.FocusNext()
		return true
	}
	if !captured && event.MatchString("shift+tab") {
		Log("HandleKey: shift+tab navigation triggered")
		fm.FocusPrevious()
		return true
	}

	// Find the focused entry to get the ancestor chain
	var focusedEntry *FocusableEntry
	for i := range fm.focusables {
		if fm.focusables[i].ID == fm.focusedID {
			focusedEntry = &fm.focusables[i]
			break
		}
	}

	if focusedEntry == nil {
		Log("HandleKey: no focused widget, key unhandled")
		return false
	}

	Log("HandleKey: focused widget is %q (%T), %d ancestors in chain",
		focusedEntry.ID, focusedEntry.Focusable, len(focusedEntry.Ancestors))

	// First, try the focused widget itself
	// Check declarative keybindings first
	if provider, ok := focusedEntry.Focusable.(KeybindProvider); ok {
		Log("HandleKey: checking keybindings on focused widget %q", focusedEntry.ID)
		if fm.matchKeybinds(event, provider.Keybinds()) {
			Log("HandleKey: key %q handled by keybinding on focused widget %q", event.Key(), focusedEntry.ID)
			return true
		}
	}
	// Then try imperative OnKey
	Log("HandleKey: calling OnKey on focused widget %q", focusedEntry.ID)
	if focusedEntry.Focusable.OnKey(event) {
		Log("HandleKey: key %q handled by OnKey on focused widget %q", event.Key(), focusedEntry.ID)
		return true
	}
	if captured {
		return true
	}
	Log("HandleKey: focused widget %q did not handle key, bubbling up", focusedEntry.ID)

	// Bubble up through ancestors (from innermost to outermost/root)
	for i := len(focusedEntry.Ancestors) - 1; i >= 0; i-- {
		ancestor := focusedEntry.Ancestors[i]
		ancestorID := ""
		if identifiable, ok := ancestor.(Identifiable); ok {
			ancestorID = identifiable.WidgetID()
		}

		// Check declarative keybindings first
		if provider, ok := ancestor.(KeybindProvider); ok {
			Log("HandleKey: checking keybindings on ancestor %q (%T)", ancestorID, ancestor)
			if fm.matchKeybinds(event, provider.Keybinds()) {
				Log("HandleKey: key %q handled by keybinding on ancestor %q", event.Key(), ancestorID)
				return true
			}
		}

		// Then try imperative OnKey
		if handler, ok := ancestor.(KeyHandler); ok {
			Log("HandleKey: calling OnKey on ancestor %q (%T)", ancestorID, ancestor)
			if handler.OnKey(event) {
				Log("HandleKey: key %q handled by OnKey on ancestor %q", event.Key(), ancestorID)
				return true
			}
		}
	}

	Log("HandleKey: key %q not handled by any widget", event.Key())
	return false
}

// FocusCollector collects focusable widgets during render traversal.
type FocusCollector struct {
	focusables []FocusableEntry
	// ancestorStack tracks widgets that implement KeyHandler or KeybindProvider
	// from root to current position
	ancestorStack []Widget
	// trapStack tracks the IDs of enclosing FocusTrapper widgets.
	// The last element is the innermost active trap.
	trapStack []string
	// globalKeybinds are keybinds that work wherever focus is, even inside an
	// overlay, gathered from globalKeybindProvider widgets in tree order.
	globalKeybinds []Keybind
}

// globalKeybindProvider is implemented by widgets whose keybinds must work
// wherever focus is, not just inside their subtree: Jumper's toggle key
// enters jump mode from within a dialog too.
type globalKeybindProvider interface {
	globalKeybinds() []Keybind
}

// CollectGlobalKeybinds records the widget's global keybinds, if it has any.
func (fc *FocusCollector) CollectGlobalKeybinds(widget Widget, ctx BuildContext) {
	if provider, ok := widget.(globalKeybindProvider); ok && !ctx.IsDisabled() {
		fc.globalKeybinds = append(fc.globalKeybinds, provider.globalKeybinds()...)
	}
}

// NewFocusCollector creates a new focus collector.
func NewFocusCollector() *FocusCollector {
	return &FocusCollector{}
}

// PushTrap pushes a focus trap scope onto the stack.
// Called when entering a widget that implements FocusTrapper with TrapsFocus() == true.
func (fc *FocusCollector) PushTrap(id string) {
	fc.trapStack = append(fc.trapStack, id)
}

// PopTrap removes the innermost focus trap scope from the stack.
func (fc *FocusCollector) PopTrap() {
	if len(fc.trapStack) > 0 {
		fc.trapStack = fc.trapStack[:len(fc.trapStack)-1]
	}
}

// CurrentTrapID returns the ID of the innermost active focus trap, or "" if none.
func (fc *FocusCollector) CurrentTrapID() string {
	if len(fc.trapStack) > 0 {
		return fc.trapStack[len(fc.trapStack)-1]
	}
	return ""
}

// PushAncestor adds a widget to the ancestor chain.
// Called when entering a widget that implements KeyHandler or KeybindProvider.
func (fc *FocusCollector) PushAncestor(widget Widget) {
	fc.ancestorStack = append(fc.ancestorStack, widget)
}

// PopAncestor removes the last widget from the ancestor chain.
// Called when exiting a widget that implements KeyHandler or KeybindProvider.
func (fc *FocusCollector) PopAncestor() {
	if len(fc.ancestorStack) > 0 {
		fc.ancestorStack = fc.ancestorStack[:len(fc.ancestorStack)-1]
	}
}

// ShouldTrackAncestor returns true if the widget should be added to the ancestor chain.
// A widget is tracked if it implements KeyHandler, KeybindProvider or PasteHandler.
func (fc *FocusCollector) ShouldTrackAncestor(widget Widget) bool {
	_, isHandler := widget.(KeyHandler)
	_, isProvider := widget.(KeybindProvider)
	_, isPasteHandler := widget.(PasteHandler)
	return isHandler || isProvider || isPasteHandler
}

// Collect adds a focusable widget to the collection.
// The autoID is the position-based auto-generated ID from BuildContext.
// If the widget implements Identifiable with a non-empty ID, that is used instead.
// Disabled widgets (ctx.IsDisabled() == true) are skipped and cannot receive focus.
func (fc *FocusCollector) Collect(widget Widget, autoID string, ctx BuildContext) {
	// Skip disabled widgets - they cannot receive focus
	if ctx.IsDisabled() {
		return
	}

	focusable, ok := widget.(Focusable)
	if !ok || !focusable.IsFocusable() {
		return
	}

	// Get the widget's ID, falling back to auto-ID if not provided or empty
	id := autoID
	if identifiable, ok := widget.(Identifiable); ok && identifiable.WidgetID() != "" {
		id = identifiable.WidgetID()
	}

	// Copy the current ancestor chain for this focusable
	var ancestors []Widget
	if len(fc.ancestorStack) > 0 {
		ancestors = make([]Widget, len(fc.ancestorStack))
		copy(ancestors, fc.ancestorStack)
	}

	fc.focusables = append(fc.focusables, FocusableEntry{
		ID:        id,
		Focusable: focusable,
		Ancestors: ancestors,
		TrapID:    fc.CurrentTrapID(),
	})
}

// Focusables returns all collected focusable entries.
func (fc *FocusCollector) Focusables() []FocusableEntry {
	return fc.focusables
}

// Reset clears the collected focusables for a new render pass.
func (fc *FocusCollector) Reset() {
	fc.focusables = fc.focusables[:0]
	fc.ancestorStack = fc.ancestorStack[:0]
	fc.trapStack = fc.trapStack[:0]
	fc.globalKeybinds = fc.globalKeybinds[:0]
}

// Len returns the number of focusables collected so far.
func (fc *FocusCollector) Len() int {
	return len(fc.focusables)
}

// FirstFocusableIDAfter returns the ID of the first focusable widget collected
// after the given index that reports IsFocusable() == true.
// Returns empty string if no such focusable exists.
func (fc *FocusCollector) FirstFocusableIDAfter(index int) string {
	for i := index; i < len(fc.focusables); i++ {
		if fc.focusables[i].Focusable.IsFocusable() {
			return fc.focusables[i].ID
		}
	}
	return ""
}
