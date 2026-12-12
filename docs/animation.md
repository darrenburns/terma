# Animation

Terma provides a complete animation system for smooth transitions, loading indicators, and dynamic visual effects. Reading animation signals during paint lets a widget update without rebuilding or measuring it on each frame.

## Animation Types

| Type | Purpose |
|------|---------|
| `Animation[T]` | Interpolate between two values over time |
| `AnimatedValue[T]` | Wrap a value that animates on change |
| `FrameAnimation[T]` | Cycle through discrete frames |
| `Spinner` | Pre-built loading indicators |
| `AnimationClock` | Track elapsed time while an open-ended animation is visible |
| `fx.Cue` | Synchronize one or more effects on a single timeline |

## Effects on existing widgets

Run `go run ./cmd/fx-demo` or open **Effects** in the demo gallery.
Press **F6** or click a page name to switch views.

- **Release checklist** shows Elastic underline, Constellation, Afterglow and Focus transfer. Use the arrow keys to change tabs, F2 to reload, Tab to move focus and Space to check a task. F3 cycles through normal speed, quarter speed and motion off. F4 changes the theme.
- **Code review** shows Beacon, Ascent, Glint, Unveil and Prism. Press 1–5 to replay individual effects or Space for a tour. Use S for speed, T for theme, +/− for strength and R for reduced motion.

<video controls muted loop playsinline src="../assets/fx-demo.mp4"></video>

Import `github.com/darrenburns/terma/fx` alongside `github.com/darrenburns/terma`.
Terma handles timing, layout, focus and painting. The `fx` package supplies
effects that work with ordinary widgets, borders and colour providers.

### Sharing a timeline

Keep each `fx.Cue` across builds. Call `Play()` from a handler on the UI
goroutine to start or restart an effect. Call `Stop()` to restore the
resting appearance. When data arrives from a worker, use `terma.Dispatch`
to update the content and play the cue together.

```go
// Create once. Both the border and the background follow this cue.
arrival := fx.NewCue(fx.DefaultPrismDuration)

// In Build.
card := terma.Column{
    Style: terma.Style{
        Border: terma.RoundedBorder(fx.Prism(arrival, theme.Border, theme)),
        BackgroundColor: fx.PrismWash(arrival, theme.Surface, theme),
    },
    Children: children,
}
```

Use `fx.NewCues(duration)` for a set of keyed items. Call `Play(id)` on
arrival and `Get(id)` when building each item. Completed entries are removed
automatically. For an exclusive highlight use `PlayExclusive(id)`.

At startup, call `fx.SetReducedMotion(fx.ReducedMotionFromEnv())` to respect
`TERMA_REDUCED_MOTION` and `REDUCED_MOTION`. This skips new effects, including
automatic tab and focus transitions. Stop any ongoing cues or loading
animations when changing this setting at runtime. For a single cue, use
`WithReducedMotion(true)`. Keep application state changes independent of
completion callbacks so the action still works with motion disabled.

### Custom effects

Use `terma.PaintLayer` to paint over any widget after its descendants have
rendered. For example, this adds a temporary tint to a whole panel using
the same cue as the card above.

```go
panel := terma.PaintLayer(child, func(ctx *terma.RenderContext) {
    if p := arrival.Progress(); p < 1 {
        tint := ctx.Theme().Accent.WithAlpha(0.2 * (1 - p))
        ctx.DrawBackdrop(0, 0, ctx.Width, ctx.Height, tint)
    }
})
```

For finer control, `ctx.TransformCells` passes a copy of each damaged
grapheme and its local coordinates to a callback. Return the cell with
any changes. A one-column replacement fills both columns of a wide glyph.
The layer excludes margins and separately positioned floats. Signals read
inside the paint callback only request a repaint. Changes to the underlying
content can still require layout.

### Constellation

Give `Constellation` any widget as its `Child`. The effect runs over the
finished cells of the child and its descendants, including borders, spans
and nested controls. The child determines the size. For an initially empty
result set, give the panel a height so there is room for the loading effect.

```go
// Keep these on your app.
stars := fx.NewConstellationState(0)
files := terma.NewListState([]string{})

// In Build.
panel := fx.Constellation{
    State: stars,
    Child: terma.Column{
        Style: terma.Style{Width: terma.Flex(1), Height: terma.Cells(10)},
        Children: []terma.Widget{
            terma.Text{Content: "Matching files"},
            terma.List[string]{ID: "files", State: files},
        },
    },
}
```

Call `stars.Start()` when a request begins, then `files.SetItems(matches)`
and `stars.Reveal()` together when it succeeds. Call `stars.Stop()` to show
the child immediately on cancellation. You can also call `Reveal` directly.
The default reveal takes 620 ms. Removing the last loading view suspends
its ticker until the view is painted again. To synchronize another effect
with the reveal, bind it to `stars.RevealCue()`.

The mask is visual. Child widgets continue to receive input and data
updates, including while obscured. Use `terma.DisabledWhen` if controls
should be unavailable while a request is pending. Separately positioned
floats paint in their own layer outside the effect.

### Elastic underline

Keep an `ElasticUnderline` per bar. Give it to a `TabBar` or `TabView`, or
use `Wrap` with any horizontal row and the zero-based index of its active
child. The indicator uses the child's measured position and width. Allow
one extra row for the line. Selection changes immediately, and a second
change redirects both edges from their current positions.

```go
line := &fx.ElasticUnderline{}
bar := terma.TabBar{State: tabs, Underline: line}

// A separate indicator for a custom segmented control.
segments := &fx.ElasticUnderline{}
selector := segments.Wrap(terma.Row{Spacing: 2, Children: buttons}, selected)
```

### Afterglow

Wrap an action, a status panel or a whole group of controls. The pulse
travels across the group in 500 ms. Call `glow.Play()` after a successful
action and `glow.Stop()` to cancel. For a single foreground, background
or border, use `fx.AfterglowColor(glow, base, highlight)` as a colour provider.

```go
glow := fx.NewCue(fx.DefaultAfterglowDuration)
checked := terma.NewCheckboxState(false)

// In Build.
task := fx.Afterglow{
    Cue: glow,
    RevealStrikethrough: true,
    Child: &terma.Checkbox{
        ID: "review", State: checked, Label: "Review release notes",
        Style: terma.Style{Strikethrough: checked.Checked.Get()},
        OnChange: func(done bool) {
            if done {
                glow.Play()
            } else {
                glow.Stop()
            }
        },
    },
}
```

`RevealStrikethrough` reveals the child's existing strike as the wave passes.
It follows terminal columns, keeping wide characters and combining marks
together. The child controls its final appearance, including with motion off.

### Focus transfer

Share one `FocusTransfer` across a group of focusable widgets. Give each a stable ID and
pass that ID to the matching border colour. The effect uses the positions
of the old and new fields to choose the direction of travel. The default
transition takes 250 ms.

```go
ring := &fx.FocusTransfer{}
field := func(id string, state *terma.TextInputState) terma.Widget {
    return terma.TextInput{
        ID: id, State: state,
        Style: terma.Style{Border: terma.RoundedBorder(ring.Color(ctx, id))},
    }
}
form := terma.Column{Children: []terma.Widget{
    field("branch", branch), field("tag", tag),
}}
```

## Animation[T]

Smoothly interpolates between a start and end value over a duration.

```go
anim := terma.NewAnimation(terma.AnimationConfig[float64]{
    From:     0,
    To:       100,
    Duration: 500 * time.Millisecond,
    Easing:   terma.EaseOutCubic,
})

anim.Start()
```

### Using in Build()

Access the animated value through the `Value()` signal:

```go
func (a *App) Build(ctx terma.BuildContext) terma.Widget {
    progress := a.anim.Value().Get()  // Subscribes to updates

    return terma.Text{
        Content: fmt.Sprintf("Progress: %.0f%%", progress),
    }
}
```

### Configuration

```go
type AnimationConfig[T any] struct {
    From         T                // Start value (required)
    To           T                // End value (required)
    Duration     time.Duration    // Animation length (required)
    Easing       EasingFunc       // Easing function (default: EaseLinear)
    Interpolator Interpolator[T]  // Custom interpolator (optional)
    Delay        time.Duration    // Delay before starting (optional)
    OnComplete   func()           // Called when animation finishes
    OnUpdate     func(T)          // Called on each value change
}
```

### Control Methods

```go
anim.Start()              // Begin animation
anim.Stop()               // Halt immediately
anim.Pause()              // Pause (can resume)
anim.Resume()             // Continue from pause
anim.Reset()              // Restart from beginning

anim.IsRunning() bool     // Currently animating?
anim.IsComplete() bool    // Finished?
anim.Progress() float64   // Progress from 0.0 to 1.0
anim.Get() T              // Current value (no subscription)
anim.Value() AnySignal[T] // Signal for reactive updates
```

### Color Animation Example

```go
type App struct {
    colorAnim *terma.Animation[terma.Color]
}

func NewApp() *App {
    return &App{
        colorAnim: terma.NewAnimation(terma.AnimationConfig[terma.Color]{
            From:     terma.RGB(50, 50, 200),   // Blue
            To:       terma.RGB(200, 50, 50),   // Red
            Duration: 2 * time.Second,
            Easing:   terma.EaseInOutSine,
        }),
    }
}

func (a *App) Build(ctx terma.BuildContext) terma.Widget {
    color := a.colorAnim.Value().Get()

    return terma.Text{
        Content: "████████████████",
        Style:   terma.Style{ForegroundColor: color},
    }
}

func (a *App) Keybinds() []terma.Keybind {
    return []terma.Keybind{
        {Key: "space", Name: "Animate", Action: func() {
            a.colorAnim.Reset()
            a.colorAnim.Start()
        }},
    }
}
```

## AnimatedValue[T]

Wraps a value that automatically animates when changed. Call `Set()` to smoothly transition to a new value. If called mid-animation, it retargets from the current position.

```go
progress := terma.NewAnimatedValue(terma.AnimatedValueConfig[float64]{
    Initial:  0,
    Duration: 300 * time.Millisecond,
    Easing:   terma.EaseOutQuad,
})
```

### Basic Usage

```go
type App struct {
    progress *terma.AnimatedValue[float64]
}

func (a *App) Build(ctx terma.BuildContext) terma.Widget {
    value := a.progress.Get()  // Current animated value

    return terma.Column{
        Children: []terma.Widget{
            terma.Text{Content: fmt.Sprintf("%.0f%%", value)},
            a.buildProgressBar(value),
        },
    }
}

func (a *App) Keybinds() []terma.Keybind {
    return []terma.Keybind{
        {Key: "+", Name: "Increase", Action: func() {
            current := a.progress.Target()
            if current < 100 {
                a.progress.Set(current + 10)  // Animates to new value
            }
        }},
        {Key: "-", Name: "Decrease", Action: func() {
            current := a.progress.Target()
            if current > 0 {
                a.progress.Set(current - 10)
            }
        }},
    }
}
```

### Methods

```go
av.Get() T               // Current value (subscribes in Build())
av.Peek() T              // Current value (no subscription)
av.Target() T            // Target value (what it's animating toward)
av.Set(value T)          // Animate to new value
av.SetImmediate(value T) // Set instantly without animation
av.IsAnimating() bool    // Currently in transition?
av.Signal() Signal[T]    // Underlying signal
```

### Retargeting

When `Set()` is called during an animation, `AnimatedValue` smoothly retargets from the current interpolated position:

```go
// Value is at 0
a.progress.Set(100)  // Starts animating toward 100

// Mid-animation, value is around 50
a.progress.Set(25)   // Smoothly redirects toward 25 from current position
```

### AnyAnimatedValue[T]

For non-comparable types, use `AnyAnimatedValue[T]`:

```go
colorValue := terma.NewAnyAnimatedValue(terma.AnyAnimatedValueConfig[terma.Color]{
    Initial:  terma.RGB(255, 0, 0),
    Duration: 500 * time.Millisecond,
    Easing:   terma.EaseOutCubic,
})

colorValue.Set(terma.RGB(0, 255, 0))  // Animate to green
```

## FrameAnimation[T]

Cycles through discrete frames at a fixed interval. Use for spinners, sprite animations, or any sequence-based animation.

```go
frames := terma.NewFrameAnimation(terma.FrameAnimationConfig[string]{
    Frames:    []string{"◐", "◓", "◑", "◒"},
    FrameTime: 100 * time.Millisecond,
    Loop:      true,
})

frames.Start()
```

### Usage

```go
type App struct {
    spinner *terma.FrameAnimation[string]
}

func (a *App) Build(ctx terma.BuildContext) terma.Widget {
    frame := a.spinner.Value().Get()

    return terma.Row{
        Children: []terma.Widget{
            terma.Text{Content: frame},
            terma.Text{Content: " Loading..."},
        },
    }
}
```

### Configuration

```go
type FrameAnimationConfig[T any] struct {
    Frames     []T           // Frames to cycle through (required)
    FrameTime  time.Duration // Duration per frame (required)
    Loop       bool          // Repeat indefinitely
    OnComplete func()        // Called when non-looping animation ends
}
```

### Methods

```go
fa.Start()              // Begin animation
fa.Stop()               // Halt
fa.Reset()              // Return to first frame
fa.Get() T              // Current frame value
fa.Value() AnySignal[T] // Signal for reactive updates
fa.Index() int          // Current frame index
fa.IsRunning() bool     // Currently animating?
```

### Custom Frame Animation

```go
// Animated ellipsis
ellipsis := terma.NewFrameAnimation(terma.FrameAnimationConfig[string]{
    Frames:    []string{"", ".", "..", "..."},
    FrameTime: 300 * time.Millisecond,
    Loop:      true,
})

// Progress indicator
blocks := terma.NewFrameAnimation(terma.FrameAnimationConfig[string]{
    Frames:    []string{"▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"},
    FrameTime: 80 * time.Millisecond,
    Loop:      true,
})
```

## Spinner

Pre-built loading indicators using `FrameAnimation[string]`.

```go
type App struct {
    spinner *terma.SpinnerState
}

func NewApp() *App {
    spinner := terma.NewSpinnerState(terma.SpinnerDots)
    spinner.Start()

    return &App{spinner: spinner}
}

func (a *App) Build(ctx terma.BuildContext) terma.Widget {
    return terma.Row{
        Children: []terma.Widget{
            terma.Spinner{State: a.spinner},
            terma.Text{Content: " Processing..."},
        },
    }
}
```

### Spinner Styles

| Style | Frames | Description |
|-------|--------|-------------|
| `SpinnerDots` | ⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏ | Classic braille dots |
| `SpinnerLine` | - \ \| / | Rotating line |
| `SpinnerCircle` | ◐ ◓ ◑ ◒ | Quarter-filled circle |
| `SpinnerBounce` | ⠁ ⠂ ⠄ ⠂ | Bouncing dot |
| `SpinnerArrow` | ← ↖ ↑ ↗ → ↘ ↓ ↙ | Rotating arrow |
| `SpinnerBraille` | ⣾ ⣽ ⣻ ⢿ ⡿ ⣟ ⣯ ⣷ | Detailed braille |
| `SpinnerGrow` | ▁ ▂ ▃ ▄ ▅ ▆ ▇ █ | Growing bar |
| `SpinnerPulse` | █ ▓ ▒ ░ ▒ ▓ | Pulsing block |
| `SpinnerClock` | 🕐 🕑 🕒 ... | Clock faces |
| `SpinnerMoon` | 🌑 🌒 🌓 🌔 🌕 🌖 🌗 🌘 | Moon phases |
| `SpinnerDotsBounce` | ⠁ ⠂ ⠄ ⡀ ⢀ ⠠ ⠐ ⠈ | Bouncing braille |

### SpinnerState Methods

```go
state.Start()           // Begin spinning
state.Stop()            // Stop spinning
state.IsRunning() bool  // Currently active?
```

### Multiple Spinners

```go
type App struct {
    dots   *terma.SpinnerState
    circle *terma.SpinnerState
    grow   *terma.SpinnerState
}

func NewApp() *App {
    return &App{
        dots:   terma.NewSpinnerState(terma.SpinnerDots),
        circle: terma.NewSpinnerState(terma.SpinnerCircle),
        grow:   terma.NewSpinnerState(terma.SpinnerGrow),
    }
}

func (a *App) Build(ctx terma.BuildContext) terma.Widget {
    return terma.Column{
        Spacing: 1,
        Children: []terma.Widget{
            terma.Row{Children: []terma.Widget{
                terma.Spinner{State: a.dots},
                terma.Text{Content: " Dots"},
            }},
            terma.Row{Children: []terma.Widget{
                terma.Spinner{State: a.circle},
                terma.Text{Content: " Circle"},
            }},
            terma.Row{Children: []terma.Widget{
                terma.Spinner{State: a.grow},
                terma.Text{Content: " Grow"},
            }},
        },
    }
}
```

## Easing Functions

Easing functions control the rate of change over time. All functions take a progress value `t` (0.0 to 1.0) and return the eased value.

### Available Easing Functions

**Linear:**
- `EaseLinear` - Constant velocity, no acceleration

**Quadratic (t²):**
- `EaseInQuad` - Slow start, accelerates
- `EaseOutQuad` - Fast start, decelerates
- `EaseInOutQuad` - Slow start and end

**Cubic (t³):**
- `EaseInCubic` - Slower start than quadratic
- `EaseOutCubic` - Slower deceleration than quadratic
- `EaseInOutCubic` - Smooth start and end

**Quartic (t⁴) and Quintic (t⁵):**
- `EaseInQuart`, `EaseOutQuart`, `EaseInOutQuart`
- `EaseInQuint`, `EaseOutQuint`, `EaseInOutQuint`

**Sinusoidal:**
- `EaseInSine` - Gentle acceleration
- `EaseOutSine` - Gentle deceleration
- `EaseInOutSine` - Natural feel, good for UI

**Exponential:**
- `EaseInExpo` - Very slow start, rapid acceleration
- `EaseOutExpo` - Rapid deceleration
- `EaseInOutExpo` - Dramatic start and end

**Circular:**
- `EaseInCirc`, `EaseOutCirc`, `EaseInOutCirc`

**Elastic (spring-like oscillation):**
- `EaseInElastic` - Winds up before moving
- `EaseOutElastic` - Overshoots and springs back
- `EaseInOutElastic` - Both ends

**Back (overshoot):**
- `EaseInBack` - Pulls back before moving forward
- `EaseOutBack` - Overshoots target, then returns
- `EaseInOutBack` - Both ends

**Bounce:**
- `EaseInBounce` - Bounces at start
- `EaseOutBounce` - Bounces at end
- `EaseInOutBounce` - Bounces at both ends

### Choosing an Easing Function

| Use Case | Recommended Easing |
|----------|-------------------|
| UI transitions | `EaseOutQuad`, `EaseOutCubic` |
| Attention-grabbing | `EaseOutElastic`, `EaseOutBack` |
| Natural movement | `EaseInOutSine`, `EaseInOutQuad` |
| Mechanical feel | `EaseLinear` |
| Playful UI | `EaseOutBounce` |
| Progress bars | `EaseOutCubic`, `EaseOutQuart` |

### Easing Comparison Example

```go
type App struct {
    linear  *terma.AnimatedValue[float64]
    quad    *terma.AnimatedValue[float64]
    cubic   *terma.AnimatedValue[float64]
    elastic *terma.AnimatedValue[float64]
}

func NewApp() *App {
    duration := 1 * time.Second
    return &App{
        linear: terma.NewAnimatedValue(terma.AnimatedValueConfig[float64]{
            Duration: duration,
            Easing:   terma.EaseLinear,
        }),
        quad: terma.NewAnimatedValue(terma.AnimatedValueConfig[float64]{
            Duration: duration,
            Easing:   terma.EaseOutQuad,
        }),
        cubic: terma.NewAnimatedValue(terma.AnimatedValueConfig[float64]{
            Duration: duration,
            Easing:   terma.EaseOutCubic,
        }),
        elastic: terma.NewAnimatedValue(terma.AnimatedValueConfig[float64]{
            Duration: duration,
            Easing:   terma.EaseOutElastic,
        }),
    }
}

func (a *App) Keybinds() []terma.Keybind {
    return []terma.Keybind{
        {Key: "space", Name: "Animate", Action: func() {
            a.linear.Set(100)
            a.quad.Set(100)
            a.cubic.Set(100)
            a.elastic.Set(100)
        }},
        {Key: "r", Name: "Reset", Action: func() {
            a.linear.SetImmediate(0)
            a.quad.SetImmediate(0)
            a.cubic.SetImmediate(0)
            a.elastic.SetImmediate(0)
        }},
    }
}
```

## Custom Interpolators

For custom types, register an interpolator:

```go
// Define a custom type
type Point struct {
    X, Y float64
}

// Register interpolator at init
func init() {
    terma.RegisterInterpolator(func(from, to Point, t float64) Point {
        return Point{
            X: from.X + (to.X-from.X)*t,
            Y: from.Y + (to.Y-from.Y)*t,
        }
    })
}

// Use in animation
anim := terma.NewAnimation(terma.AnimationConfig[Point]{
    From:     Point{0, 0},
    To:       Point{100, 100},
    Duration: 500 * time.Millisecond,
})
```

### Built-in Interpolators

These types work automatically:
- `float64`, `float32`
- `int`, `int64`
- `terma.Color` (smooth color blending)

## Complete Example

A demo application showing multiple animation types:

```go
package main

import (
    "fmt"
    "strings"
    "time"

    t "terma"
)

type App struct {
    // Animated progress bar
    progress *t.AnimatedValue[float64]

    // Color animation
    colorAnim *t.Animation[t.Color]

    // Loading spinner
    spinner *t.SpinnerState

    // Status
    running t.Signal[bool]
}

func NewApp() *App {
    spinner := t.NewSpinnerState(t.SpinnerDots)
    spinner.Start()

    return &App{
        progress: t.NewAnimatedValue(t.AnimatedValueConfig[float64]{
            Initial:  0,
            Duration: 300 * time.Millisecond,
            Easing:   t.EaseOutCubic,
        }),
        colorAnim: t.NewAnimation(t.AnimationConfig[t.Color]{
            From:     t.RGB(100, 100, 255),
            To:       t.RGB(255, 100, 100),
            Duration: 2 * time.Second,
            Easing:   t.EaseInOutSine,
        }),
        spinner: spinner,
        running: t.NewSignal(true),
    }
}

func (a *App) Build(ctx t.BuildContext) t.Widget {
    theme := ctx.Theme()
    progress := a.progress.Get()
    color := a.colorAnim.Value().Get()

    return t.Column{
        Style: t.Style{Padding: t.EdgeInsetsAll(2)},
        Children: []t.Widget{
            // Title
            t.Text{
                Content: "Animation Demo",
                Style:   t.Style{ForegroundColor: theme.Primary},
            },
            t.Spacer{Height: t.Cells(1)},

            // Progress bar
            t.Text{Content: fmt.Sprintf("Progress: %.0f%%", progress)},
            t.Text{Content: a.renderProgressBar(progress, 30)},
            t.Spacer{Height: t.Cells(1)},

            // Color animation
            t.Text{Content: "Color Animation:"},
            t.Text{
                Content: "████████████████████",
                Style:   t.Style{ForegroundColor: color},
            },
            t.Spacer{Height: t.Cells(1)},

            // Spinner
            t.Row{
                Children: []t.Widget{
                    t.ShowWhen(a.running.Get(), t.Spinner{State: a.spinner}),
                    t.ShowWhen(a.running.Get(), t.Text{Content: " Processing..."}),
                    t.HideWhen(a.running.Get(), t.Text{Content: "Stopped"}),
                },
            },
        },
    }
}

func (a *App) renderProgressBar(value float64, width int) string {
    filled := int(value / 100 * float64(width))
    if filled > width {
        filled = width
    }
    return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func (a *App) Keybinds() []t.Keybind {
    return []t.Keybind{
        {Key: "+", Name: "Increase", Action: func() {
            current := a.progress.Target()
            if current < 100 {
                a.progress.Set(current + 10)
            }
        }},
        {Key: "-", Name: "Decrease", Action: func() {
            current := a.progress.Target()
            if current > 0 {
                a.progress.Set(current - 10)
            }
        }},
        {Key: "c", Name: "Color", Action: func() {
            a.colorAnim.Reset()
            a.colorAnim.Start()
        }},
        {Key: "space", Name: "Toggle", Action: func() {
            if a.running.Get() {
                a.spinner.Stop()
                a.running.Set(false)
            } else {
                a.spinner.Start()
                a.running.Set(true)
            }
        }},
        {Key: "q", Name: "Quit", Action: func() {
            // Handle quit
        }},
    }
}

func main() {
    t.Run(NewApp())
}
```

## Performance

The animation system is optimized for efficiency:

- **Lazy ticker**: Animation ticker only runs when animations are active
- **60 FPS default**: Configurable frame rate for smooth updates
- **Automatic cleanup**: Completed animations are automatically unregistered
- **Signal-based updates**: Only rebuilds widgets that depend on animated values

Animations are managed by a global controller created by `Run()`. You don't need to manually manage the animation loop.
