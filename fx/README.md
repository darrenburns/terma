# `github.com/darrenburns/terma/fx`

Run `go run ./cmd/fx-demo` from the repository root. Press **F6** to switch
between the release checklist and code review. See the [animation guide](../docs/animation.md)
for working examples and a video of all nine effects.

Use a colour provider for a foreground, background or border. To affect a
whole widget tree, put it in the `Child` field of `Afterglow`, `Constellation`,
`Unveil` or `BeaconOverlay`. These use Terma's `PaintLayer` so the original
controls keep their layout, focus and input handling during playback.

## Quick start

```go
// 1. Keep a Cue on your app or widget state
seenCue := fx.NewCue(fx.DefaultGlintDuration)

// 2. Trigger from an event handler (UI goroutine)
seenCue.Play()

// 3. Wrap any solid color or Gradient in Build()
bg := fx.Glint(seenCue, restingBg, theme.Success, theme)
```

Use `fx.Cues` for dynamic items such as comment threads arriving by ID.

```go
arrivals := fx.NewCues(fx.DefaultPrismDuration)

// Handler
arrivals.Play(thread.ID)

// Build
cue := arrivals.Get(thread.ID)
border := fx.Prism(cue, theme.Border, theme)
navBg  := fx.PrismWash(cue, restingBg, theme)
```

## Included effects

| Effect | Kind | Default | Best for |
| --- | --- | ---: | --- |
| `Constellation` | Animated loading mask followed by a staggered reveal | 620 ms reveal | Results panels and lists |
| `ElasticUnderline` | Two independently moving edges under the measured active child | 230 ms | Tab bars and segmented rows |
| `Afterglow` / `AfterglowColor` | Highlight sweep with optional strikethrough reveal | 500 ms | Task completion and status changes |
| `FocusTransfer` | Directional transition between borders | 250 ms | Forms and focusable panels |
| `Prism` / `PrismWash` | 3-color radial horizon ripple (border + wash) | 1800 ms | High-signal asynchronous arrivals (incoming agent messages) |
| `Ascent` / `AscentWash` | Dual mirrored perimeter arcs morphing `from → to` + rising mist | 820 ms | Hand-offs and state transitions (submitting drafts to an agent) |
| `BeaconBackdrop` / `BeaconOverlay` / `BeaconFill` | Center- or gutter-outward translucent ribbon (`DrawBackdrop`) | 680 ms | Spatial landing cues (go-to-line, jump mode, comment anchors) |
| `Glint` / `GlintText` | Aspect-corrected diagonal specular sheen over bg/gradients + fg | 600 ms | Quiet completion seals (mark seen, resolve thread, finish step) |
| `Unveil` / `HorizonEdge` | Zero-flicker cascading reveal curtain + unfolding border edge | 460 ms | Banners, expanded diff gaps, newly opened composers & cards |

## Playback and accessibility

- Keep state across builds. Call `cue.Play()` or `cue.Stop()` from a handler on the UI goroutine. Read `cue.Progress()` during painting so intermediate frames only repaint.
- Use `fx.NewConstellationState(0)` for an indefinite load. Call `Start()` when a request starts, `Reveal()` on success or `Stop()` on cancellation. Its `RevealCue()` can drive other effects.
- Keep one `&fx.ElasticUnderline{}` per row and one `&fx.FocusTransfer{}` per form. Both respond automatically to changes in the underlying widgets.
- Call `fx.SetReducedMotion(fx.ReducedMotionFromEnv("MYAPP_REDUCED_MOTION"))` at startup to disable new playback when requested. Use `cue.WithReducedMotion(true)` to opt out locally. Stop active effects separately when toggling motion at runtime.
- For a custom effect, use `terma.PaintLayer` and `RenderContext.TransformCells`. For looping highlights such as an awaiting status, use `terma.Shimmer`.
