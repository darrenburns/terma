package fx

import (
	"math"
	"time"

	t "github.com/darrenburns/terma"
)

// ElasticUnderline adds one row beneath a Row, TabBar or TabView. Keep one
// instance per bar across builds. Its zero value uses theme colors and 230ms.
type ElasticUnderline struct {
	Duration time.Duration // negative keeps the line but skips the transition
	Color    t.Color       // defaults to Accent
	Track    t.Color       // defaults to Border
	from, to underlineInterval
	motion   *Cue
}

// Stop settles the indicator on its current target immediately.
func (u *ElasticUnderline) Stop() {
	u.motion.Stop()
	u.motion = nil
}

type underlineInterval struct{ left, right float64 }

func (u *ElasticUnderline) position() underlineInterval {
	if u.motion == nil {
		return u.to
	}
	return u.at(u.motion.Progress())
}

func (u *ElasticUnderline) at(p float64) underlineInterval {
	lead := easeInOutSine(p / .76)
	trail := easeInOutSine((p - .24) / .76)
	if u.to.left+u.to.right < u.from.left+u.from.right {
		lead, trail = trail, lead
	}
	return underlineInterval{
		left:  u.from.left + (u.to.left-u.from.left)*trail,
		right: u.from.right + (u.to.right-u.from.right)*lead,
	}
}

func (u *ElasticUnderline) move(next underlineInterval) {
	if next == u.to {
		return
	}
	// Read the displayed interval without subscribing layout to animation ticks.
	prev := u.to
	if u.motion != nil {
		prev = u.at(u.motion.PeekProgress())
		u.motion.Stop()
	}
	u.from, u.to, u.motion = prev, next, nil
	if ReducedMotion() || u.Duration < 0 || prev == (underlineInterval{}) || next == (underlineInterval{}) {
		return
	}
	duration := u.Duration
	if duration == 0 {
		duration = DefaultElasticUnderlineDuration
	}
	u.motion = NewCue(duration)
	u.motion.Play()
}

type underlinedRow struct {
	t.Column
	active    int
	underline *ElasticUnderline
}

func (b underlinedRow) Build(t.BuildContext) t.Widget { return b }
func (b underlinedRow) ChildWidgets() []t.Widget      { return b.Children }

// Wrap adds the indicator below the child at activeIndex in a horizontal
// row. An out-of-range index leaves the track empty. Keep a separate
// ElasticUnderline per row. The row's style encloses both rows.
func (u *ElasticUnderline) Wrap(row t.Row, activeIndex int) t.Widget {
	if u == nil {
		return row
	}
	style := row.Style
	if style.Width.IsUnset() {
		style.Width = row.Width
	}
	if style.Height.IsUnset() {
		style.Height = row.Height
	}
	return underlinedRow{
		active:    activeIndex,
		underline: u,
		Column: t.Column{
			ID: row.ID, Style: style, CrossAlign: t.CrossAxisStretch,
			Click: row.Click, MouseDown: row.MouseDown, MouseUp: row.MouseUp, MouseWheel: row.MouseWheel, Hover: row.Hover,
			Children: []t.Widget{
				t.Row{Children: row.Children, Spacing: row.Spacing, MainAlign: row.MainAlign, CrossAlign: row.CrossAlign},
				underlineTrack{Text: t.Text{Style: t.Style{Height: t.Cells(1), Width: t.Flex(1)}}, underline: u},
			},
		},
	}
}

// Use the child's measured border box, including its padding.
func (b underlinedRow) OnLayout(_ t.BuildContext, m t.LayoutMetrics) {
	var target underlineInterval
	if row, ok := m.ChildLayout(0); ok && b.active >= 0 && b.active < len(row.Children) {
		box := row.Children[b.active]
		if width := box.Layout.Box.BorderBoxWidth(); width > 0 {
			target = underlineInterval{float64(box.X), float64(box.X + width)}
		}
	}
	b.underline.move(target)
}

type underlineTrack struct {
	t.Text
	underline *ElasticUnderline
}

func (track underlineTrack) Build(t.BuildContext) t.Widget { return track }
func (trackWidget underlineTrack) Render(ctx *t.RenderContext) {
	u := trackWidget.underline
	theme := ctx.Theme()
	line, track := u.Color, u.Track
	if !line.IsSet() {
		line = theme.Accent
	}
	if !track.IsSet() {
		track = theme.Border
	}
	pos := u.position()
	for x := range ctx.Width {
		// Coverage antialiases both edges without a full-height block.
		coverage := clamp01(math.Min(float64(x+1), pos.right) - math.Max(float64(x), pos.left))
		ctx.DrawStyledText(x, 0, "━", t.Style{ForegroundColor: track.Blend(line, coverage)})
	}
}
