// Package fx provides visual effects for Terma widgets, colors and borders.
//
// Most effects implement terma.ColorProvider and plug directly into
// Style.Border.Color, Style.BackgroundColor, Style.ForegroundColor, or
// RenderContext.DrawBackdrop. Reading a Cue's progress during paint causes
// repaint-only updates with zero tree rebuilds, zero relayouts, and zero
// disruption to focus or text selection.
//
// Basic usage:
//
//	// Setup (e.g. on your app struct)
//	cue := fx.NewCue(600 * time.Millisecond)
//
//	// Event handler (UI goroutine)
//	cue.Play()
//
//	// Build
//	bg := fx.Glint(cue, theme.Surface, theme.Success, theme)
//	return t.Row{Style: t.Style{BackgroundColor: bg}, Children: children}
package fx

import (
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	t "github.com/darrenburns/terma"
)

// Default durations for the built-in effects.
const (
	DefaultAfterglowDuration        = 500 * time.Millisecond
	DefaultConstellationDuration    = 620 * time.Millisecond
	DefaultFocusTransferDuration    = 250 * time.Millisecond
	DefaultElasticUnderlineDuration = 230 * time.Millisecond
	DefaultPrismDuration            = 1800 * time.Millisecond
	DefaultAscentDuration           = 820 * time.Millisecond
	DefaultBeaconDuration           = 680 * time.Millisecond
	DefaultGlintDuration            = 600 * time.Millisecond
	DefaultUnveilDuration           = 460 * time.Millisecond
)

var reducedMotionGlobal atomic.Bool

// SetReducedMotion globally disables new Cue playback when true.
// Running cues are unaffected until stopped; new Play calls become no-ops.
func SetReducedMotion(enabled bool) {
	reducedMotionGlobal.Store(enabled)
}

// ReducedMotion reports whether global reduced-motion mode is enabled.
func ReducedMotion() bool {
	return reducedMotionGlobal.Load()
}

// ReducedMotionFromEnv checks standard and optional app-specific environment
// variables (e.g. "TERMA_REDUCED_MOTION", "REDUCED_MOTION", or "ASIDE_REDUCED_MOTION")
// and returns true if any is set to a truthy value ("1", "true", "yes", "on").
func ReducedMotionFromEnv(extraVars ...string) bool {
	vars := append([]string{"TERMA_REDUCED_MOTION", "REDUCED_MOTION"}, extraVars...)
	for _, name := range vars {
		if name == "" {
			continue
		}
		v := strings.TrimSpace(strings.ToLower(os.Getenv(name)))
		if v == "1" || v == "true" || v == "yes" || v == "on" {
			return true
		}
	}
	return false
}

// Cue drives one or more synchronized paint-only effects along a linear [0, 1]
// timeline. Keep a Cue across builds and call Play/Stop from event handlers on
// the UI goroutine.
//
// Both a nil *Cue and a zero-value Cue are safe to use.
type Cue struct {
	mu         sync.Mutex
	duration   time.Duration
	reduced    bool
	anim       *t.Animation[float64]
	progress   t.Signal[float64]
	active     t.Signal[bool]
	onComplete func()
	generation uint64
}

func (c *Cue) ensureInitLocked() {
	if !c.progress.IsValid() {
		c.progress = t.NewSignal(1.0)
	}
	if !c.active.IsValid() {
		c.active = t.NewSignal(false)
	}
	if c.duration <= 0 {
		c.duration = DefaultGlintDuration
	}
}

// NewCue creates an idle Cue with the given default duration.
// Pass duration <= 0 to default to 600ms.
func NewCue(duration time.Duration) *Cue {
	if duration <= 0 {
		duration = DefaultGlintDuration
	}
	return &Cue{
		duration: duration,
		progress: t.NewSignal(1.0),
		active:   t.NewSignal(false),
	}
}

// WithReducedMotion configures a per-cue reduced-motion override.
// When enabled, Play becomes a no-op even if global ReducedMotion is false.
func (c *Cue) WithReducedMotion(disabled bool) *Cue {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	c.reduced = disabled
	c.mu.Unlock()
	return c
}

// enabled reports whether a new effect may start.
func (c *Cue) enabled() bool {
	if c == nil || ReducedMotion() {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.reduced
}

// OnComplete registers an optional callback invoked when the cue finishes
// naturally (not when stopped or replaced).
func (c *Cue) OnComplete(fn func()) *Cue {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	c.onComplete = fn
	c.mu.Unlock()
	return c
}

// Duration returns the cue's configured default duration.
func (c *Cue) Duration() time.Duration {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.duration
}

// SetDuration updates the default duration used by future Play calls.
func (c *Cue) SetDuration(d time.Duration) {
	if c == nil || d <= 0 {
		return
	}
	c.mu.Lock()
	c.duration = d
	c.mu.Unlock()
}

// Play starts (or restarts from 0) the cue using its configured duration.
// Does nothing if global or per-cue reduced motion is active.
func (c *Cue) Play() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.ensureInitLocked()
	d := c.duration
	c.mu.Unlock()
	c.PlayFor(d)
}

// PlayFor starts (or restarts from 0) the cue with an explicit duration.
// Pass d <= 0 or enable reduced motion to skip playback cleanly.
func (c *Cue) PlayFor(d time.Duration) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.ensureInitLocked()
	if c.reduced || ReducedMotion() || d <= 0 {
		c.mu.Unlock()
		c.Stop()
		return
	}
	if c.anim != nil {
		c.anim.Stop()
		c.anim = nil
	}
	c.generation++
	gen := c.generation
	progressSig := c.progress
	activeSig := c.active
	progressSig.Set(0.0)
	activeSig.Set(true)

	var anim *t.Animation[float64]
	anim = t.NewAnimation(t.AnimationConfig[float64]{
		From:     0,
		To:       1,
		Duration: d,
		Easing:   t.EaseLinear,
		OnUpdate: func(p float64) {
			c.mu.Lock()
			if c.generation != gen || c.anim != anim {
				c.mu.Unlock()
				return
			}
			c.mu.Unlock()
			progressSig.Set(p)
		},
		OnComplete: func() {
			c.mu.Lock()
			if c.generation != gen || c.anim != anim {
				c.mu.Unlock()
				return
			}
			c.anim = nil
			cb := c.onComplete
			c.mu.Unlock()
			progressSig.Set(1.0)
			activeSig.Set(false)
			if cb != nil {
				cb()
			}
		},
	})
	c.anim = anim
	c.mu.Unlock()
	anim.Start()
}

// Stop halts the cue immediately and returns all bound effects to rest.
func (c *Cue) Stop() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.ensureInitLocked()
	c.generation++
	anim := c.anim
	c.anim = nil
	progressSig := c.progress
	activeSig := c.active
	c.mu.Unlock()

	if anim != nil {
		anim.Stop()
	}
	progressSig.Set(1.0)
	activeSig.Set(false)
}

// Active subscribes the caller to whether the cue is currently playing.
// Because this signal only flips on start and stop/complete, overlay widgets
// can read it in Build() to mount/unmount without rebuilding on every tick.
func (c *Cue) Active() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	c.ensureInitLocked()
	sig := c.active
	c.mu.Unlock()
	return sig.Get()
}

// IsRunning reports whether the cue is currently playing without subscribing.
func (c *Cue) IsRunning() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	c.ensureInitLocked()
	sig := c.active
	c.mu.Unlock()
	return sig.Peek()
}

// Progress subscribes the painting widget to the current linear progress in
// [0, 1]. Returns 1.0 when idle or nil. Always read Progress during paint
// (ColorProvider.ColorAt or Widget.Render), never inside Build().
func (c *Cue) Progress() float64 {
	if c == nil {
		return 1.0
	}
	c.mu.Lock()
	c.ensureInitLocked()
	anim := c.anim
	sig := c.progress
	c.mu.Unlock()
	if anim != nil {
		// Ensures pending Start() registers with currentController once Run starts.
		_ = anim.Value()
	}
	return sig.Get()
}

// PeekProgress returns the current linear progress in [0, 1] without subscribing.
func (c *Cue) PeekProgress() float64 {
	if c == nil {
		return 1.0
	}
	c.mu.Lock()
	c.ensureInitLocked()
	sig := c.progress
	c.mu.Unlock()
	return sig.Peek()
}

// Advance moves the cue forward by dt for deterministic unit tests when not
// driven by a live AnimationController.
func (c *Cue) Advance(dt time.Duration) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	anim := c.anim
	c.mu.Unlock()
	if anim == nil {
		return false
	}
	return anim.Advance(dt)
}

// Cues manages a keyed collection of Cue instances (for example, per-thread
// arrival animations or per-file seen glints) with automatic cleanup on
// completion.
//
// Membership changes bump an internal revision signal once on start and once
// on completion; all frames in between remain paint-only.
type Cues struct {
	mu       sync.Mutex
	duration time.Duration
	reduced  bool
	items    map[string]*Cue
	rev      t.Signal[int]
}

// NewCues creates a keyed Cue bank with the given default duration.
func NewCues(duration time.Duration) *Cues {
	if duration <= 0 {
		duration = DefaultGlintDuration
	}
	return &Cues{
		duration: duration,
		items:    make(map[string]*Cue),
		rev:      t.NewSignal(0),
	}
}

// SetReducedMotion disables future cues started through this bank when true.
func (cs *Cues) SetReducedMotion(disabled bool) {
	if cs == nil {
		return
	}
	cs.mu.Lock()
	cs.reduced = disabled
	cs.mu.Unlock()
}

// SetDuration updates the default duration for subsequent Play calls.
func (cs *Cues) SetDuration(d time.Duration) {
	if cs == nil || d <= 0 {
		return
	}
	cs.mu.Lock()
	cs.duration = d
	cs.mu.Unlock()
}

func (cs *Cues) ensureInitLocked() {
	if cs.items == nil {
		cs.items = make(map[string]*Cue)
	}
	if !cs.rev.IsValid() {
		cs.rev = t.NewSignal(0)
	}
	if cs.duration <= 0 {
		cs.duration = DefaultGlintDuration
	}
}

// Play starts (or restarts) a Cue for key using the bank's default duration.
// Other active keys keep running concurrently.
func (cs *Cues) Play(key string) *Cue {
	if cs == nil {
		return nil
	}
	cs.mu.Lock()
	cs.ensureInitLocked()
	d := cs.duration
	cs.mu.Unlock()
	return cs.PlayFor(key, d)
}

// PlayExclusive stops any other running cues in this bank before playing key.
// Ideal for local user actions where a rapid new action supersedes the last.
func (cs *Cues) PlayExclusive(key string) *Cue {
	if cs == nil {
		return nil
	}
	cs.mu.Lock()
	cs.ensureInitLocked()
	d := cs.duration
	cs.mu.Unlock()
	return cs.PlayExclusiveFor(key, d)
}

// PlayExclusiveFor stops other active cues in this bank and starts key for d.
func (cs *Cues) PlayExclusiveFor(key string, d time.Duration) *Cue {
	if cs == nil {
		return nil
	}
	cs.StopAll()
	return cs.PlayFor(key, d)
}

// PlayFor starts (or restarts) a Cue for key with an explicit duration.
func (cs *Cues) PlayFor(key string, d time.Duration) *Cue {
	if cs == nil || key == "" {
		return nil
	}
	cs.mu.Lock()
	cs.ensureInitLocked()
	if cs.reduced || ReducedMotion() || d <= 0 {
		prev := cs.items[key]
		delete(cs.items, key)
		cs.mu.Unlock()
		if prev != nil {
			prev.Stop()
			cs.bump()
		}
		return nil
	}
	prev := cs.items[key]
	cue := NewCue(d)
	cue.OnComplete(func() {
		cs.mu.Lock()
		if cs.items[key] == cue {
			delete(cs.items, key)
			cs.mu.Unlock()
			cs.bump()
			return
		}
		cs.mu.Unlock()
	})
	cs.items[key] = cue
	cs.mu.Unlock()

	if prev != nil {
		prev.Stop()
	}
	cue.PlayFor(d)
	cs.bump()
	return cue
}

// Get returns the active Cue for key, or nil when idle. Subscribes Build() to
// membership changes only (start/stop/complete), never to per-frame ticks.
func (cs *Cues) Get(key string) *Cue {
	if cs == nil || key == "" {
		return nil
	}
	cs.mu.Lock()
	cs.ensureInitLocked()
	revSig := cs.rev
	cue := cs.items[key]
	cs.mu.Unlock()
	_ = revSig.Get()
	if cue == nil || !cue.IsRunning() {
		return nil
	}
	return cue
}

// Peek returns the active Cue for key without subscribing.
func (cs *Cues) Peek(key string) *Cue {
	if cs == nil || key == "" {
		return nil
	}
	cs.mu.Lock()
	cue := cs.items[key]
	cs.mu.Unlock()
	if cue == nil || !cue.IsRunning() {
		return nil
	}
	return cue
}

// Stop halts and removes the cue for key if present.
func (cs *Cues) Stop(key string) {
	if cs == nil || key == "" {
		return
	}
	cs.mu.Lock()
	cs.ensureInitLocked()
	cue := cs.items[key]
	delete(cs.items, key)
	cs.mu.Unlock()
	if cue != nil {
		cue.Stop()
		cs.bump()
	}
}

// StopAll halts and clears all active cues in this bank.
func (cs *Cues) StopAll() {
	if cs == nil {
		return
	}
	cs.mu.Lock()
	cs.ensureInitLocked()
	if len(cs.items) == 0 {
		cs.mu.Unlock()
		return
	}
	old := make([]*Cue, 0, len(cs.items))
	for k, cue := range cs.items {
		old = append(old, cue)
		delete(cs.items, k)
	}
	cs.mu.Unlock()
	for _, cue := range old {
		cue.Stop()
	}
	cs.bump()
}

// ActiveCount reports how many keys currently have running cues.
func (cs *Cues) ActiveCount() int {
	if cs == nil {
		return 0
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return len(cs.items)
}

func (cs *Cues) bump() {
	cs.mu.Lock()
	cs.ensureInitLocked()
	sig := cs.rev
	cs.mu.Unlock()
	sig.Update(func(v int) int { return v + 1 })
}
