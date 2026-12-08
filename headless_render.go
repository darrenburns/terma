package terma

const maxHeadlessRenderFrames = 16

// renderHeadlessFrames supplies a frame boundary for standalone renderers. An
// app already owns its boundary, so its queue must be left to the event loop.
func (r *Renderer) renderHeadlessFrames(root Widget, incremental bool) (focusables []FocusableEntry, layoutWidth, layoutHeight int) {
	// Normal painting must sample the unanimated cell when compositing alpha
	// backgrounds. The session reapplies the current pulse after the frame.
	r.paintTextCursor(cursorPulseSteps)
	queue, release := beginHeadlessDispatch()
	if queue == nil {
		if incremental {
			focusables, layoutWidth, layoutHeight = r.updateInternal(root)
		} else {
			focusables, layoutWidth, layoutHeight = r.renderFull(root)
		}
		if r.finishImages(root) {
			focusables, layoutWidth, layoutHeight = r.lastFocusables, r.lastLayoutWidth, r.lastLayoutHeight
		}
		return focusables, layoutWidth, layoutHeight
	}
	defer release()

	for frame := 0; frame < maxHeadlessRenderFrames; frame++ {
		if incremental {
			focusables, layoutWidth, layoutHeight = r.updateInternal(root)
		} else {
			if frame > 0 {
				// A bare headless buffer needs the same clear as a terminal full
				// frame; otherwise shortened or removed content leaves stale cells.
				r.clearRect(Rect{Width: r.width, Height: r.height})
			}
			// Forced Render/RenderWithSize also settles plain Go field mutations
			// from Dispatch callbacks that did not record reactive invalidation.
			focusables, layoutWidth, layoutHeight = r.renderFull(root)
		}
		// The first-image switch performs another full paint. Keep its layout
		// callbacks inside this frame boundary and return its final geometry.
		if r.finishImages(root) {
			focusables, layoutWidth, layoutHeight = r.lastFocusables, r.lastLayoutWidth, r.lastLayoutHeight
		}
		pending := queue.takePending()
		if len(pending) == 0 {
			return focusables, layoutWidth, layoutHeight
		}
		if incremental {
			// Drain dispatched callbacks without forcing a frame unless one
			// dirties reactive state, while bounding recursive self-dispatching.
			for round := frame; ; round++ {
				if round >= maxHeadlessRenderFrames-1 {
					panic("terma: headless Dispatch did not settle within 16 frames")
				}
				for _, fn := range pending {
					fn()
				}
				if r.needsFrame() {
					break
				}
				pending = queue.takePending()
				if len(pending) == 0 {
					return focusables, layoutWidth, layoutHeight
				}
			}
			continue
		}
		if frame == maxHeadlessRenderFrames-1 {
			panic("terma: headless Dispatch did not settle within 16 frames")
		}
		for _, fn := range pending {
			fn()
		}
	}
	return focusables, layoutWidth, layoutHeight
}
