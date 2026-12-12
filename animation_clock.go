package terma

import "time"

// AnimationClock measures elapsed animation time for open-ended effects.
// Its zero value is stopped. Like Animation, use it on the UI goroutine.
// A running clock suspends while no widget is observing it.
type AnimationClock struct {
	elapsed Signal[time.Duration]
	handle  *animationHandle
}

func (c *AnimationClock) init() {
	if !c.elapsed.IsValid() {
		c.elapsed = NewSignal(time.Duration(-1))
	}
}

// Start starts or restarts the clock from zero.
func (c *AnimationClock) Start() {
	c.init()
	c.elapsed.Set(0)
	if c.handle != nil && currentController != nil {
		currentController.resetElapsed(c.handle)
	} else if c.elapsed.hasListeners() {
		c.register()
	}
}

func (c *AnimationClock) register() {
	if c.handle == nil && currentController != nil {
		c.handle = currentController.Register(c)
	}
}

// Elapsed subscribes to frame updates and returns elapsed time and whether
// the clock is running. Starting before the first paint is supported.
func (c *AnimationClock) Elapsed() (time.Duration, bool) {
	c.init()
	d := c.elapsed.Get()
	if d < 0 {
		return 0, false
	}
	c.register()
	return d, true
}

// Stop releases the ticker and returns the time elapsed since Start.
func (c *AnimationClock) Stop() time.Duration {
	c.init()
	if c.handle != nil && currentController != nil {
		currentController.Unregister(c.handle)
	}
	c.handle = nil
	d := c.elapsed.Peek()
	c.elapsed.Set(-1)
	return max(0, d)
}

// Advance implements Animator.
func (c *AnimationClock) Advance(dt time.Duration) bool {
	if !c.elapsed.IsValid() || c.elapsed.Peek() < 0 || (c.handle != nil && !c.elapsed.hasListeners()) {
		c.handle = nil
		return false
	}
	c.elapsed.Set(c.elapsed.Peek() + dt)
	return true
}
