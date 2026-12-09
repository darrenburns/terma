# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Terma is a declarative terminal UI (TUI) framework for Go. It provides a reactive widget system with automatic dependency tracking, similar to React or Flutter but for the terminal.

This project is not currently in use by any developers, so maintaining backwards compatibility is not a requirement. Improvements should always be preferred over backwards compatibility.

## Build Commands

```bash
# Run an example interactively (for the user).
# IMPORTANT: You (Claude) cannot run examples this way, because they need an interactive terminal.
# Drive them through tmux instead (see "Driving real apps with tmux" below).
go run ./cmd/example/main.go
go run ./cmd/simple-list-example/main.go

# Build an example
# IMPORTANT: You (Claude) don't need to do this unless it seems essential.
# Instead of building to check if the build works, just run the tests.
go build ./cmd/example

# Fetch/tidy dependencies
go mod tidy
```

## Checking your changes / feedback loop

You can run snapshot tests. This means you can add debug logging,
write a snapshot test which will exercise the logic and hit the logs, and then you can read the log file
yourself.

### Driving apps in tests with Pilot

`NewPilot(t, app, w, h)` (`pilot.go`) runs an app through the same `appSession` (`app_session.go`) that
`Run` uses: retained renderer, focus, modal focus, keybinds, mouse hit testing, paste. Use it for any test
that needs input followed by a check, instead of building a renderer/focus manager/mouse router by hand.

```go
p := NewPilot(t, app, 60, 20)
p.Type("hello")
p.Press("tab", "enter")       // keys spelled as in Keybind.Key
p.Click("submit")             // hit-tested click on the widget's centre
p.MouseDown(x, y, uv.MouseLeft, uv.ModShift); p.MouseUp(x, y, uv.MouseLeft, uv.ModShift)
p.Advance(100 * time.Millisecond) // frozen clock: animations/blink move only here
p.WaitUntil(func() bool { return p.TextOf("status") == "done" }, 0) // background goroutines
assert.Equal(t, "ok", p.FocusedID())
p.AssertSnapshot("after-submit", "description") // testdata/<TestName>_after-submit.svg
```

Every input settles (dispatched work, signal updates, focus requests) before returning. One Pilot at a
time; no `t.Parallel`. Internals are reachable from package tests via `p.session` (`renderer`, `focus`,
`mouse`). See `docs/testing.md`.

### Driving real apps with tmux

To check a change in a real app (event loop, key handling, terminal output), build the example and drive
it headlessly with `scripts/tui-capture.sh`. It runs the binary in a private detached tmux server, sends
keys, and captures the screen after startup and after each key as `.ansi`, `.svg` and `.png`. Read the
PNGs to inspect them. Programs run with a throwaway `HOME` and XDG directories, so apps that save state
(such as `cmd/todo-app`) can't touch the user's real files. Requires `tmux` and `rsvg-convert` (Homebrew: `tmux`, `librsvg`).

```bash
go build -o /tmp/demo ./cmd/focus-example
scripts/tui-capture.sh -s 100x30 -o snapshot-output/tui/focus /tmp/demo Tab Tab C-q
# Keys use tmux send-keys syntax: Tab, Enter, Up, C-b, M-x, or literal text.
# Pass extra environment with TUI_ENV, e.g. the debug overlay's frame/build/layout counts:
TUI_ENV=TERMA_DEBUG_OVERLAY=1 scripts/tui-capture.sh /tmp/demo C-b
```

To compare against the previous behaviour, build the same example from a `git worktree` of `HEAD`
and capture the same key sequence; `cmp` the `.ansi` files to confirm identical output.
`cmd/ansi-to-svg` does the ANSI-to-SVG conversion and can be used on any `tmux capture-pane -p -e` output.

### Reactivity sequence tests

`reactivity_sequence_test.go` drives state changes through a persistent renderer and compares every
incremental frame against a forced full render (cells, focus order, hit targets). Use it for any change
to invalidation or the retained renderer. `TERMA_REACTIVITY_OUTPUT=<dir>` writes expected/actual/diff SVGs.
`reactivity_long_collection_test.go` covers the paths only long content takes (off-screen skipping,
binary-searched visible children, layout patching); keep collections there above `minStackedChildren`.

`BenchmarkCollectionScroll` (`collection_scroll_bench_test.go`) measures one scroll step of a 1k/10k-row
List, Table and Tree. Frame cost should track what is on screen, not the collection's length.

## Snapshot Testing

**Visual features require snapshot tests.** Any change that affects widget appearance, layout, or rendering must include snapshot tests to verify correctness.

### Running Snapshot Tests

```bash
# Run all tests (includes snapshot tests)
go test ./...

# Update golden files after intentional visual changes
UPDATE_SNAPSHOTS=1 go test ./...
```

### Writing Snapshot Tests

```go
func TestMyWidget_Layout(t *testing.T) {
    widget := Column{
        Spacing: 1,
        Children: []Widget{
            Text{Content: "First"},
            Text{Content: "Second"},
        },
    }
    AssertSnapshot(t, widget, 20, 5, "Two text items stacked vertically with 1-cell gap")
}

// Use AssertSnapshotNamed for multiple snapshots in one test
func TestMyWidget_States(t *testing.T) {
    AssertSnapshotNamed(t, "default", widget, 20, 5, "Default state")
    AssertSnapshotNamed(t, "focused", focusedWidget, 20, 5, "With focus ring")
}
```

### Key Functions

| Function | Purpose |
|----------|---------|
| `AssertSnapshot(t, widget, width, height, description...)` | Basic snapshot assertion |
| `AssertSnapshotNamed(t, name, widget, width, height, description...)` | Named snapshot (multiple per test) |
| `RenderToBuffer(widget, width, height)` | Render widget to buffer for inspection |
| `NewPilot(t, app, width, height)` | Run an app, drive it with input, then read or snapshot the screen |
| `Pilot.AssertSnapshot(name, description...)` | Snapshot the Pilot's current screen as `testdata/<TestName>_<name>.svg` |

Golden files are stored in `testdata/<TestName>.svg`. The test framework generates an HTML gallery at `testdata/snapshot_gallery.html` for visual review.

## Architecture

### Core Concepts

**Widgets**: Everything is a widget. Apps implement `Widget` with a `Build(ctx BuildContext) Widget` method that returns composed widgets.

**Signals**: Reactive state via `Signal[T]`. Call `Get()` during `Build()` to auto-subscribe; call `Set()` to trigger rebuilds. Use `AnySignal[T]` for non-comparable types.

**Layout**: Two-pass constraint-based system. Dimensions can be `Auto`, `Cells(n)` (fixed), or `Flex(n)` (flexible/proportional).

### Key Files

| File | Purpose |
|------|---------|
| `app.go` | Main event loop, `Run()` entry point |
| `app_session.go` | Frame and input routing shared by `Run` and `Pilot` |
| `pilot.go` | `Pilot` test driver: keys, typing, paste, clicks, resize, frozen clock |
| `signal.go` | Reactive `Signal[T]` and `AnySignal[T]` |
| `widget.go` | Core `Widget`, `Layoutable`, `Renderable` interfaces |
| `layout.go` | `Column`, `Row` layout widgets |
| `stack.go` | `Stack` widget for z-order overlays |
| `context.go` | `BuildContext` for focus/hover state |
| `focus.go` | Focus management, `Focusable`, `KeyHandler` interfaces |
| `list.go` | Generic `List[T]` with keyboard navigation |
| `table.go` | Generic `Table[T]` for tabular data |
| `tree.go` | Generic `Tree[T]` for hierarchical data |
| `scroll.go` | `Scrollable` widget and `ScrollController` |
| `style.go` | Styling: colors, padding, margins |
| `keybind.go` | Declarative keybinding system |
| `conditional.go` | Visibility wrappers: `ShowWhen`, `HideWhen`, etc. |
| `switcher.go` | `Switcher` widget for content switching |
| `text_input.go` | Single-line text entry widget |
| `text_area.go` | Multi-line text editing widget |
| `tab.go` | `TabBar` and `TabView` for tab navigation |
| `progressbar.go` | Progress indicator widget |
| `spinner.go` | Animated loading indicator |
| `shimmer.go` | `Shimmer` color: an animated highlight for text, borders or backgrounds |
| `menu.go` | Dropdown/context menu widget |
| `dialog.go` | Modal `Dialog` widget (wraps `Floating`) |
| `toast.go` | `ToastState` queue and `Toasts` corner overlay for notifications |
| `filter.go` | Text filtering/matching utilities |
| `hyperlink.go` | OSC 8 link sanitizing for `SpanStyle.Link` |
| `open_url.go` | `OpenURL`: open an HTTP(S) URL in the default browser |

### Widget Pattern

```go
type App struct {
    counter Signal[int]
}

func (a *App) Build(ctx BuildContext) Widget {
    return Column{
        Children: []Widget{
            Text{Content: fmt.Sprintf("Count: %d", a.counter.Get())},
            Button{Label: "Increment", OnPress: func() { a.counter.Update(func(c int) int { return c + 1 }) }},
        },
    }
}

func main() {
    Run(&App{counter: NewSignal(0)})
}
```

### Key Interfaces

- `Widget`: Has `Build(ctx BuildContext) Widget`
- `Focusable`: Receives keyboard events when focused
- `KeybindProvider`: Returns declarative `[]Keybind` for queryable key mappings
- `FocusTrapper`: Has `TrapsFocus() bool` — constrains Tab/Shift+Tab to subtree
- `Clickable`/`Hoverable`: Mouse interaction handlers
- `PointerMoveHandler`: Has `OnPointerMove(MouseEvent)` — the pointer's widget-local cell, sent to the hovered widget
  when it changes (no press needed; `Button` is the held button, or `MouseNone`), including after a frame that moved
  or scrolled the widget under a still pointer. Leaving is `OnHover(HoverLeave)`. For widgets that paint their own rows or regions; keep the position in
  a signal read in `Render`. See `docs/focus-keyboard.md`.
- `PointerShapeProvider`: Has `PointerShapeAt(localX, localY int) PointerShape` — the mouse pointer by position
  inside one widget; `PointerInherit` falls back to `Style.Pointer` and the ancestors. See `docs/styling.md`.

### Dimensions

- `Auto` - fit content
- `Cells(n)` - fixed n terminal cells
- `Flex(n)` - flexible (proportional to siblings)

## Available Widgets

### Layout Widgets

| Widget | Purpose | Key Fields |
|--------|---------|------------|
| `Column` | Arranges children vertically | `Children`, `Spacing`, `MainAlign`, `CrossAlign` |
| `Row` | Arranges children horizontally | `Children`, `Spacing`, `MainAlign`, `CrossAlign` |
| `Stack` | Overlays children in z-order | `Children`, `Alignment` |
| `Dock` | Edge-docking layout (like WPF DockPanel) | `Top`, `Bottom`, `Left`, `Right`, `Body`, `DockOrder` |
| `SplitPane` | Two-pane layout with draggable divider | `State` (required), `First`, `Second`, `Orientation`, `DividerSize` |
| `Scrollable` | Scrolling container with scrollbar | `Child`, `State` (required), `DisableScroll` |
| `Floating` | Overlay/modal positioning | `Visible`, `Config`, `Child` |
| `Dialog` | Modal dialog with title, content, buttons | `ID` (required), `Visible`, `Title`, `Content`, `Buttons`, `OnDismiss` |
| `Switcher` | Shows one keyed child at a time | `Active`, `Children` |

### Content Widgets

| Widget | Purpose | Key Fields |
|--------|---------|------------|
| `Text` | Display text (plain or rich with Spans) | `Content`, `Spans`, `Wrap`, `TextAlign` |
| `Button` | Focusable button with press handler | `ID` (required), `Label`, `Variant`, `OnPress` |
| `List[T]` | Generic navigable list | `State` (required), `OnSelect`, `ActivateOnClick`, `RenderItem`, `MultiSelect` |
| `Table[T]` | Generic navigable table | `State` (required), `Columns`, `RenderCell`, `SelectionMode` |
| `Tree[T]` | Generic navigable tree | `State` (required), `RenderNode`, `OnExpand`, `OnSelect`, `ActivateOnClick`, `MultiSelect` |

### Input Widgets

| Widget | Purpose | Key Fields |
|--------|---------|------------|
| `TextInput` | Single-line text entry | `ID` (required), `State` (required), `Placeholder`, `OnChange`, `OnSubmit`, `OnPaste` |
| `TextArea` | Multi-line text editing | `ID` (required), `State` (required), `Placeholder`, `OnChange`, `OnSubmit`, `OnPaste` |

### Navigation Widgets

| Widget | Purpose | Key Fields |
|--------|---------|------------|
| `TabBar` | Horizontal row of tabs | `ID` (required), `State` (required), `OnTabChange`, `Closable` |
| `TabView` | TabBar + content area | `State` (required), `OnTabChange`, `Closable` |
| `Menu` | Dropdown/context menu | `ID` (required), `State` (required), `OnSelect`, `OnDismiss` |
| `CommandPalette` | Filterable command palette with nesting | `ID`, `State` (required), `OnSelect`, `RenderItem` |
| `Breadcrumbs` | Breadcrumb trail navigation | `Path`, `OnSelect`, `Separator` |

### Feedback Widgets

| Widget | Purpose | Key Fields |
|--------|---------|------------|
| `ProgressBar` | Horizontal progress indicator | `Progress` (0.0-1.0), `FilledColor`, `UnfilledColor` |
| `Spinner` | Animated loading indicator | `State` (required), `Style` |
| `Toasts` | Stacked, auto-dismissing notifications in a screen corner; click dismisses, hover holds the timeout | `State` (required, `NewToastState`), `Position`, `Width` |

### Utility Widgets

| Widget | Purpose | Key Fields |
|--------|---------|------------|
| `KeybindBar` | Displays active keybinds from focused widget; drops hints that don't fit | `Width` (default `Flex(1)`), `Style`, `FormatKey` |
| `Spacer` | Flexible empty space for layout control | `Width`, `Height` (default Flex(1)) |
| `FocusTrap` | Constrains Tab/Shift+Tab cycling to its subtree | `ID` (required), `Active`, `Child` |
| `Jumper` | Jump mode: ctrl+o overlays key labels that move focus to their widget | `State` (required), `Targets` (static key→ID), `Dynamic` (Vimium-style hints on list/tree/table rows, tabs, `Jumpable`s), `Child` |

### Spacing: Prefer `Spacing` Field Over `Spacer` Widget

For uniform gaps between children, use the `Spacing` field on `Column`/`Row` instead of inserting `Spacer` widgets:

```go
// ✓ Preferred: Use Spacing field for uniform gaps
Column{
    Spacing: 1,  // 1 cell gap between each child
    Children: []Widget{item1, item2, item3},
}

// ✗ Avoid: Manual Spacer widgets for uniform gaps
Column{
    Children: []Widget{
        item1,
        Spacer{Height: Cells(1)},
        item2,
        Spacer{Height: Cells(1)},
        item3,
    },
}
```

Use `Spacer` only for **flexible/proportional space** that pushes widgets apart:

```go
// ✓ Correct use of Spacer: push widgets to edges
Row{
    Children: []Widget{
        leftItem,
        Spacer{},      // Flex(1) - expands to fill available space
        rightItem,     // Pushed to right edge
    },
}
```

### Widget Examples

```go
// Column with spacing and alignment
Column{
    Spacing:    1,
    MainAlign:  MainAxisCenter,
    CrossAlign: CrossAxisStart,
    Children:   []Widget{...},
}

// Dock layout (edges consume space, body fills remainder)
Dock{
    Top:    []Widget{Header{}},
    Bottom: []Widget{KeybindBar{}},
    Body:   MainContent{},
}

// Scrollable list with state
scrollState := NewScrollState()
listState := NewListState(items)
Scrollable{
    State:  scrollState,
    Height: Flex(1),
    Child: List[string]{
        State:       listState,
        ScrollState: scrollState,
        OnSelect:    func(item string) { ... },
    },
}

// Dialog - modal dialog with title, content, and buttons
Dialog{
    ID:      "confirm-dialog",
    Visible: showDialog.Get(),
    Title:   "Confirm Delete",
    Content: Text{Content: "Are you sure?"},
    Buttons: []Button{
        {Label: "Cancel", OnPress: func() { showDialog.Set(false) }},
        {Label: "Delete", Variant: ButtonError, OnPress: deleteItem},
    },
    OnDismiss: func() { showDialog.Set(false) },
}

// Floating overlay (low-level; prefer Dialog for modal dialogs)
Floating{
    Visible: showMenu.Get(),
    Config: FloatConfig{
        AnchorID:  "file-btn",
        Anchor:    AnchorBottomLeft,
        OnDismiss: func() { showMenu.Set(false) },
    },
    Child: Menu{...},
}

// FocusTrap - constrain Tab/Shift+Tab to a subtree
// Modal floats automatically trap focus; use FocusTrap for non-modal scenarios.
FocusTrap{
    ID:     "dialog-trap",
    Active: true,
    Child: Column{
        Children: []Widget{
            TextInput{ID: "name", State: nameState},
            Button{ID: "submit", Label: "OK", OnPress: submit},
        },
    },
}

// KeybindBar at bottom of app
KeybindBar{
    Style: Style{BackgroundColor: theme.Surface},
}

// Jumper - ctrl+o shows key labels; typing one focuses its widget
Jumper{
    State: a.jump, // NewJumpState()
    Targets: []JumpTarget{
        {Key: "1", ID: "sidebar"},             // static: key -> widget ID
        {Key: "s", ID: "send", Action: a.send}, // run an action instead of focusing
    },
    Dynamic: true, // also hint each list/tree/table row and tab in view (Vimium-style)
    Child:   body,
}

// Stack with overlapping children (first child at bottom, last on top)
Stack{
    Children: []Widget{
        Card{},  // Base layer - determines Stack size with Auto dimensions
        Positioned{
            Top:   IntPtr(-1),  // Overflow above Stack bounds
            Right: IntPtr(-1),  // Overflow right of Stack bounds
            Child: Badge{Count: 3},
        },
    },
}
```

### Stack Widget

`Stack` overlays children on top of each other in z-order (first child at bottom, last on top). Children can be:

- **Regular widgets**: Positioned using the Stack's `Alignment` within the **content area** (inside padding/borders)
- **`Positioned` wrappers**: Positioned using edge offsets (`Top`, `Right`, `Bottom`, `Left`) relative to the **border-box** (can overlap padding/borders)

**Coordinate systems:** When a Stack has padding or borders, non-positioned children are laid out within the inner content area, while `Positioned` children use the Stack's outer border-box as their reference. This means `Positioned{Top: IntPtr(0), Left: IntPtr(0)}` places a child at the Stack's top-left corner, potentially overlapping any border or padding.

```go
// Positioned helper functions
Positioned{Top: IntPtr(0), Left: IntPtr(0), Child: widget}  // Top-left corner
PositionedAt(5, 10, widget)                                  // At row 5, col 10
PositionedFill(widget)                                       // Fill entire Stack
```

**Important caveat**: Stack sizes itself based on the largest **non-positioned** child only. `Positioned` children do not affect Stack's size and can overflow its bounds. If you only have `Positioned` children, the Stack will have zero size with Auto dimensions.

```go
// ✓ Correct: Non-positioned child defines size, positioned child overlays
Stack{
    Children: []Widget{
        Card{Width: Cells(20), Height: Cells(10)},  // Defines Stack size
        Positioned{Top: IntPtr(-1), Right: IntPtr(-1), Child: Badge{}},
    },
}

// ✗ Problem: Only positioned children = zero size with Auto
Stack{
    Children: []Widget{
        Positioned{Top: IntPtr(0), Left: IntPtr(0), Child: Card{}},
    },
}
// Fix: Use explicit dimensions
Stack{
    Width:  Cells(20),
    Height: Cells(10),
    Children: []Widget{
        Positioned{Top: IntPtr(0), Left: IntPtr(0), Child: Card{}},
    },
}
```

### Terminal Integration

- **Clipboard**: `SetClipboard(SystemClipboard, text)` copies through the system tool (pbcopy, wl-copy, xclip/xsel,
  clip.exe) when the session is local, else `tmux load-buffer -w`, then OSC 52 (wrapped for tmux/screen). Tools run
  on one background worker, in call order; OSC 52 is queued and written between frames (`WriteTerminal(seq)` does the
  same for any raw sequence). `ReadClipboard(sel, func(string))` uses the paste tool or an OSC 52 query; the callback
  runs on the event loop, and may never run if the terminal doesn't allow OSC 52 reads. `SetClipboardMethod` forces
  native-only or terminal-only. Tests run with an isolated clipboard system (`isolateClipboard` in TestMain).
- **Paste**: bracketed paste is on. A paste goes to the focused widget's `HandlePaste` (`PasteHandler`), then
  bubbles to ancestors and the root; unhandled pastes are dropped. `TextInput`/`TextArea` insert it as one edit,
  and their `OnPaste func(string) bool` hook can consume it first.
- **Quitting**: ctrl+c quits, as does `Quit()`. A root widget that implements `QuitRequestHandler`
  (`OnQuitRequest()`) gets ctrl+c instead and the app keeps running (confirm, save, or call `Quit()`); `Quit()`
  always quits. Routed in `appSession.handle`, so `Pilot.Press("ctrl+c")` exercises it. See
  `docs/focus-keyboard.md`.
- **External programs**: `RunExternal(cmd)` suspends the UI, runs `$EDITOR`/`$PAGER` attached to the terminal and
  redraws when it exits. Call it from an event handler or `Dispatch` callback (it blocks the event loop).
- **Shimmer**: `Shimmer{State: NewShimmerState(period), Base: ..., Highlight: ...}` is a `ColorProvider` whose
  highlight band moves while the state runs (`Start`/`Stop`). Use it for any text, border or background color.
  `Path: ShimmerSweep` (default) crosses left to right; `ShimmerPerimeter` circles a border. Ticks repaint only.
- **Toasts**: `toasts := NewToastState(ToastOptions{})`, put `Toasts{State: toasts}` anywhere in the tree, then call
  `toasts.Success("Saved")` or `toasts.Notify(Toast{Title, Message, Severity, Timeout})` from any goroutine.
- **Cursor blink**: text cursors don't blink unless `SetCursorBlink(true)`.
- **Hyperlinks**: `SpanStyle.Link` (or `LinkSpan(text, url, fg...)`, or markup `[link=URL]text[/]`) writes the
  text as an OSC 8 hyperlink that the terminal opens on its own gesture (Cmd/Ctrl-click). Markdown links absolute
  http(s)/mailto destinations the same way. Each cell carries its link, so repaints open and close links per run.
  `BufferToANSI` emits OSC 8 and snapshot SVGs wrap linked text in `<a href>`. Terma never opens a link on click;
  call `OpenURL(url)` from a key binding or handler for that. See `docs/hyperlinks.md`.

### Rich Text with Markup

Use `ParseMarkupToText` for styled text (preferred) or `ParseMarkup` when you need the raw `[]Span`:

```go
// ✓ Preferred: Returns a ready-to-use Text widget
ParseMarkupToText("Press [b $Accent]Enter[/] to continue", ctx.Theme())

// Alternative: Returns []Span for custom use
Text{Spans: ParseMarkup("Press [b $Accent]Enter[/] to continue", ctx.Theme())}

// Markup syntax: [style $ThemeColor on $Background]text[/]
// Styles: bold/b, italic/i, underline/u
// Links: [link=https://example.com]text[/] (underlined in $Link unless the tag names a color)
// Theme colors: $Primary, $Secondary, $Accent, $Text, $TextMuted, $TextOnPrimary,
//               $Surface, $SurfaceHover, $Background, $Border, $FocusRing,
//               $Error, $Warning, $Success, $Info, $Link
// Hex colors: #rrggbb
```

### Text Alignment

Control horizontal text alignment within the available width using `TextAlign`:

```go
// Left-aligned (default)
Text{Content: "Left", TextAlign: TextAlignLeft, Width: Cells(20)}

// Center-aligned
Text{Content: "Center", TextAlign: TextAlignCenter, Width: Cells(20)}

// Right-aligned
Text{Content: "Right", TextAlign: TextAlignRight, Width: Cells(20)}

// Works with wrapping - each line is aligned independently
Text{
    Content:   "This is a longer text that will wrap",
    TextAlign: TextAlignCenter,
    Wrap:      WrapSoft,
    Width:     Cells(20),
}

// Works with rich text spans
Text{
    Spans:     ParseMarkup("[b]Bold[/] text", ctx.Theme()),
    TextAlign: TextAlignRight,
    Width:     Cells(20),
}
```

Available alignment values: `TextAlignLeft` (default), `TextAlignCenter`, `TextAlignRight`.

## Widget Conventions

### Keyboard Handling: Prefer Keybinds()

Use declarative `Keybinds()` instead of imperative `OnKey()` for keyboard handling:

```go
// ✓ Preferred: Declarative keybindings (auto-displayed in KeybindBar)
func (m *MyWidget) Keybinds() []Keybind {
    return []Keybind{
        {Key: "enter", Name: "Confirm", Action: m.confirm},
        {Key: "escape", Name: "Cancel", Action: m.cancel},
        {Key: "d", Name: "Delete", Action: m.delete, Hidden: true}, // Hidden from KeybindBar
    }
}

// ✗ Avoid: Imperative key handling (not discoverable, not shown in KeybindBar)
func (m *MyWidget) OnKey(event KeyEvent) bool {
    if event.MatchString("enter") { ... }
    return false
}
```

Keys match case-sensitively (`"D"` is shift+d). A chord is space-separated key presses in `Key`
(`"ctrl+k ctrl+s"`, `"g g"`, `"space f"`). A chord wins over a binding to its own start in the same
widget. A keybind with no `Action` whose key starts other chords is a group label, which `KeybindBar`
shows as one hint (`ctrl+k Window…`). While a chord is pending, the bar lists its continuations.
See `docs/focus-keyboard.md`.

`OnKey()` should only be used for:
- Complex key sequences not expressible as simple bindings
- Keys that need access to the KeyEvent details (modifiers, raw key data)
- Fallback handling after Keybinds() has been checked

### Values-First Pattern

Pass values to widgets, not Signals. The App reads from Signals and passes values to widgets:

```go
// ✓ Correct: Parent reads signal, passes value
Text{Content: a.message.Get()}
Button{Label: "Submit", Disabled: !a.isValid.Get()}  // (future)

// Exception: State objects for complex interactive state
List[string]{State: a.listState}
Scrollable{State: a.scrollState}
```

State objects (`ListState`, `ScrollState`) are used when the widget needs to manage complex internal state like cursor position, selection, or scroll offset.

### Use Theme Variables in Demo Apps

When creating demo apps or examples, always use theme variables from `ctx.Theme()` instead of hardcoding colors:

```go
// ✓ Correct: Use theme variables
Style{
    BackgroundColor: ctx.Theme().Surface,
    ForegroundColor: ctx.Theme().Text,
    BorderColor:     ctx.Theme().Primary,
}

// ✗ Avoid: Hardcoded colors
Style{
    BackgroundColor: color.RGB(30, 30, 30),
    ForegroundColor: color.RGB(255, 255, 255),
}
```

Available theme colors: `Primary`, `Secondary`, `Accent`, `Text`, `TextMuted`, `TextOnPrimary`, `Surface`, `SurfaceHover`, `Background`, `Border`, `FocusRing`, `Error`, `Warning`, `Success`, `Info`.

### Standard Widget Field Order

All widgets should follow this consistent field ordering:

```go
type WidgetName struct {
    ID       string      // 1. Identity (optional)
    // ... widget-specific fields ...  // 2. Core fields (State, Child, Content, etc.)
    Width    Dimension   // 3. Dimensions (optional)
    Height   Dimension
    Style    Style       // 4. Styling (optional)
    Click    func()      // 5. Callbacks (optional)
    Hover    func(HoverEvent)
}
```

### Required Interfaces by Field

| Field | Interface | Methods |
|-------|-----------|---------|
| ID | `Identifiable` | `WidgetID() string` |
| Width/Height | `Dimensioned` | `GetDimensions() (Dimension, Dimension)` |
| Style | `Styled` | `GetStyle() Style` |
| Click | `Clickable` | `OnClick()` |
| Hover | `Hoverable` | `OnHover(HoverEvent)` |

### Conditional Rendering

Use wrapper functions for visibility control:

| Function | Behavior |
|----------|----------|
| `ShowWhen(cond, child)` | Shows child when true, gone when false (no space) |
| `HideWhen(cond, child)` | Gone when true (no space), shows child when false |
| `VisibleWhen(cond, child)` | Always reserves space, renders only when true |
| `InvisibleWhen(cond, child)` | Always reserves space, renders only when false |

```go
// Conditional presence (like CSS display: none)
ShowWhen(user.IsAdmin(), AdminPanel{})
HideWhen(isLoading.Get(), Content{})

// Invisible but reserves space (like CSS visibility: hidden)
VisibleWhen(hasData.Get(), Chart{})  // placeholder space when no data
```

### Content Switching

Use `Switcher` to show one widget at a time based on a string key:

```go
Switcher{
    Active: a.activeTab.Get(),
    Children: map[string]Widget{
        "home":     HomeTab{listState: a.homeListState},
        "settings": SettingsTab{},
    },
}
```

State is preserved across switches via Signals and State objects held by the App.

## Examples

Working examples in `cmd/*/main.go`. Start with `cmd/simple-list-example/TUTORIAL.md` for a comprehensive walkthrough.

The main widget demos (list, table, tree, tabs, text input, dialog, ...) live as packages under
`cmd/internal/demos/<name>`, share helpers from `cmd/internal/demokit` (panel style, header, theme
cycling, the `Demo` interface), and are collected in one app: `go run ./cmd/terma-demos` (ctrl+g
switches demo). Each also keeps a small `cmd/<name>/main.go` so it still runs on its own. To add a
demo, create a package exporting `Info` and `New() demokit.Demo`, then register it in
`cmd/terma-demos/main.go`.

## Debugging

### Logging

Initialize logging with `InitLogger()`, then use `Log(format, args...)`. Logs write to `terma.log`.

### Debug Widget

Terma provides a debug overlay for development that shows real-time performance metrics.

**Enabling Debug Mode:**

```go
func main() {
    terma.InitDebug()  // Enable debug overlay
    terma.Run(&MyApp{})
}
```

**Using the Debug Overlay:**

- **Toggle**: Press `ctrl+backtick` to show/hide the debug overlay
- **Metrics displayed**:
  - Build time (milliseconds per render)
  - Widget count (total widgets in current render)
  - Focused widget (ID and type)
  - Frame rate (FPS)

The debug overlay is non-modal and doesn't interfere with app interaction. It appears as a floating panel at the top-center of the screen when toggled on.
