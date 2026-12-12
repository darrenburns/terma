package terma

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/darrenburns/terma/layout"

	"github.com/charmbracelet/x/ansi"
	uv "github.com/darrenburns/ultraviolet"
)

const printableASCIITable = " !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~"

var printableASCIIChars [95]string

func init() {
	for i := range printableASCIIChars {
		printableASCIIChars[i] = printableASCIITable[i : i+1]
	}
}

// nextGrapheme returns the next grapheme cluster, its display width, and the
// remaining string. Printable ASCII bytes followed by any ASCII byte are always
// standalone width-1 graphemes and bypass full UAX #29 segmentation.
func nextGrapheme(s string) (grapheme string, width int, rest string) {
	if b := s[0]; b >= 0x20 && b < 0x7f && (len(s) == 1 || s[1] < 0x80) {
		return printableASCIIChars[b-0x20], 1, s[1:]
	}
	g, w := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
	return g, w, s[len(g):]
}

// stringDisplayWidth returns the terminal cell width of s, taking an O(n)
// byte scan fast path when every byte is printable ASCII.
func stringDisplayWidth(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			return ansi.StringWidth(s)
		}
	}
	return len(s)
}

func buildUVAttrs(bold, faint, italic, blink, reverse, conceal, strikethrough bool) uint8 {
	var attrs uint8
	if bold {
		attrs |= uv.AttrBold
	}
	if faint {
		attrs |= uv.AttrFaint
	}
	if italic {
		attrs |= uv.AttrItalic
	}
	if blink {
		attrs |= uv.AttrBlink
	}
	if reverse {
		attrs |= uv.AttrReverse
	}
	if conceal {
		attrs |= uv.AttrConceal
	}
	if strikethrough {
		attrs |= uv.AttrStrikethrough
	}
	return attrs
}

type ansiColorCacheEntry struct {
	key  uint32
	ansi color.Color
}

// renderScratch holds per-renderer scratch storage reused across draw calls
// so hot cell loops avoid heap-allocating uv.Cell and boxed ansi.RGBColor values.
type renderScratch struct {
	cell   uv.Cell
	colors [64]ansiColorCacheEntry
}

func (s *renderScratch) toANSI(c Color) color.Color {
	if !c.set {
		return nil
	}
	if s == nil {
		return c.toANSI()
	}
	key := uint32(1)<<24 | uint32(c.r)<<16 | uint32(c.g)<<8 | uint32(c.b)
	idx := ((key * 2654435761) >> 26) & uint32(len(s.colors)-1)
	if e := &s.colors[idx]; e.key == key {
		return e.ansi
	}
	val := c.toANSI()
	s.colors[idx] = ansiColorCacheEntry{key: key, ansi: val}
	return val
}

// CellBuffer is the interface for cell-based rendering.
// Both *uv.Terminal and *uv.Buffer satisfy this interface. Buffer dimensions
// remain the caller's responsibility unless it also implements ResizableCellBuffer.
type CellBuffer interface {
	SetCell(x, y int, c *uv.Cell)
	CellAt(x, y int) *uv.Cell
}

// ResizableCellBuffer opts a cell buffer into renderer-controlled dimensions.
// NewRenderer and Renderer.Resize call Resize to match the requested viewport.
// *uv.Buffer implements this interface, including when embedded in a custom screen.
// *uv.Terminal does not: its Resize method returns an error, and the application
// updates its screen dimensions separately before resizing the renderer.
type ResizableCellBuffer interface {
	CellBuffer
	Resize(width, height int)
}

// blendForeground blends a semi-transparent foreground color over a background.
// Returns the foreground unchanged if it's opaque or not set.
func blendForeground(fg, bg Color) Color {
	if !fg.IsSet() || fg.IsOpaque() {
		return fg
	}
	blendTarget := bg
	if !blendTarget.IsSet() {
		blendTarget = Black
	}
	return fg.BlendOver(blendTarget)
}

// toUVUnderline converts a terma UnderlineStyle to an ultraviolet Underline.
func toUVUnderline(u UnderlineStyle) uv.Underline {
	switch u {
	case UnderlineSingle:
		return uv.UnderlineSingle
	case UnderlineDouble:
		return uv.UnderlineDouble
	case UnderlineCurly:
		return uv.UnderlineCurly
	case UnderlineDotted:
		return uv.UnderlineDotted
	case UnderlineDashed:
		return uv.UnderlineDashed
	default:
		return uv.UnderlineNone
	}
}

// RenderContext provides drawing primitives for widgets.
// It tracks the current region where the widget should render.
type RenderContext struct {
	terminal   CellBuffer
	scratch    *renderScratch
	imageOwner *widgetNode
	imageSlot  *int
	// Absolute position in terminal (may be outside clip for virtual/scrolled positioning)
	X, Y int
	// Available size for this widget's content
	Width, Height int
	// Clip rect in absolute screen coordinates - all drawing is clipped to this rect
	clip Rect
	// visible is the clip rect before any repaint area is applied to it: all
	// that this widget could ever show. The areas the renderer records as
	// painted (and so damages when they change) are clipped to it, so content
	// scrolled out of view never causes repaints.
	visible Rect
	// Focus collector holding the frame's focusables, in focus order. Overlays
	// drawn from what is beneath them (jump mode's labels) read it.
	focusCollector *FocusCollector
	// Focus manager for checking focus state
	focusManager *FocusManager
	// Build context for passing to widget Build methods
	buildContext BuildContext
	// Widget registry for tracking widget positions
	widgetRegistry *WidgetRegistry
	// currentEventID is the event/focus ID for the widget being rendered.
	// Used to resolve auto-IDs during Render() when widgets don't provide explicit IDs.
	currentEventID string
	// Returns inherited background color at absolute screen position.
	// Used for transparent backgrounds to sample from underlying widgets with gradient/solid backgrounds.
	// Takes both X and Y to support arbitrary-angle gradients.
	// Nil means no inherited background (use terminal default).
	inheritedBgAt func(absX, absY int) Color
}

// NewRenderContext creates a root render context for the terminal.
func NewRenderContext(terminal CellBuffer, width, height int, fc *FocusCollector, fm *FocusManager, bc BuildContext, wr *WidgetRegistry) *RenderContext {
	var imageSlot *int
	var scratch *renderScratch
	if bc.renderer != nil {
		bc.renderer.imageSlot = 0
		imageSlot = &bc.renderer.imageSlot
		scratch = &bc.renderer.scratch
	} else {
		scratch = &renderScratch{}
	}
	return &RenderContext{
		terminal:       terminal,
		scratch:        scratch,
		imageSlot:      imageSlot,
		X:              0,
		Y:              0,
		Width:          width,
		Height:         height,
		clip:           Rect{X: 0, Y: 0, Width: width, Height: height},
		visible:        Rect{X: 0, Y: 0, Width: width, Height: height},
		focusCollector: fc,
		focusManager:   fm,
		buildContext:   bc,
		widgetRegistry: wr,
	}
}

func (ctx *RenderContext) toANSI(c Color) color.Color {
	return ctx.scratch.toANSI(c)
}

func (ctx *RenderContext) scratchCell() *uv.Cell {
	if ctx.scratch != nil {
		return &ctx.scratch.cell
	}
	return new(uv.Cell)
}

// existingBgANSI returns the ANSI background color already present in the
// terminal cell at (absX, absY), reusing the existing color.Color interface
// directly when it is already an ansi.RGBColor to avoid unboxing and re-boxing.
func (ctx *RenderContext) existingBgANSI(absX, absY int) (color.Color, bool) {
	existing := ctx.terminal.CellAt(absX, absY)
	if existing == nil || existing.Style.Bg == nil {
		return nil, false
	}
	if _, ok := existing.Style.Bg.(ansi.RGBColor); ok {
		return existing.Style.Bg, true
	}
	return ctx.toANSI(FromANSI(existing.Style.Bg)), true
}

// IsVisible returns whether a point is within the clip rect.
func (ctx *RenderContext) IsVisible(absX, absY int) bool {
	return ctx.clip.Contains(absX, absY)
}

// ClipBounds returns the current clip rect.
func (ctx *RenderContext) ClipBounds() Rect {
	return ctx.clip
}

// DrawCells draws a row of terminal cells relative to the context. The slice
// contains one entry per column, including width-zero wide-cell continuations.
// A wide glyph cut by the widget's visible boundary becomes styled spaces.
// Repainting either column of a visible wide glyph redraws the entire glyph.
func (ctx *RenderContext) DrawCells(x, y int, cells []uv.Cell) {
	absY := ctx.Y + y
	if absY < ctx.clip.Y || absY >= ctx.clip.Y+ctx.clip.Height {
		return
	}
	for col := 0; col < len(cells); {
		cell := cells[col]
		width := max(1, cell.Width)
		absX := ctx.X + x + col
		left := max(absX, ctx.visible.X)
		right := min(absX+width, ctx.visible.X+ctx.visible.Width)
		if left < right && left < ctx.clip.X+ctx.clip.Width && right > ctx.clip.X {
			if cell.Width > 0 && left == absX && right == absX+width {
				ctx.terminal.SetCell(absX, absY, &cell)
			} else {
				cell.Content = " "
				cell.Width = 1
				for column := max(left, ctx.clip.X); column < min(right, ctx.clip.X+ctx.clip.Width); column++ {
					ctx.terminal.SetCell(column, absY, &cell)
				}
			}
		}
		col += width
	}
}

// SubContext creates a child context offset from this one.
// The child's clip rect is the intersection of the parent's clip rect and the child's bounds.
func (ctx *RenderContext) SubContext(xOffset, yOffset, width, height int) *RenderContext {
	// Ensure non-negative dimensions
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}

	// Child's absolute position
	childX := ctx.X + xOffset
	childY := ctx.Y + yOffset

	// Child's bounds
	childBounds := Rect{X: childX, Y: childY, Width: width, Height: height}

	// New clip = intersection of parent clip and child bounds
	newClip := ctx.clip.Intersect(childBounds)

	return &RenderContext{
		terminal:       ctx.terminal,
		scratch:        ctx.scratch,
		imageOwner:     ctx.imageOwner,
		imageSlot:      ctx.imageSlots(),
		X:              childX,
		Y:              childY,
		Width:          width,
		Height:         height,
		clip:           newClip,
		visible:        ctx.visible.Intersect(childBounds),
		focusCollector: ctx.focusCollector,
		focusManager:   ctx.focusManager,
		buildContext:   ctx.buildContext,
		widgetRegistry: ctx.widgetRegistry,
		inheritedBgAt:  ctx.inheritedBgAt,
		currentEventID: ctx.currentEventID,
	}
}

// OverflowSubContext creates a child context offset from this one that allows overflow.
// Unlike SubContext, this keeps the parent's clip rect instead of intersecting with child bounds.
// This allows children to render outside their container's bounds (e.g., Stack children with
// negative positioning like badges that overflow their parent).
func (ctx *RenderContext) OverflowSubContext(xOffset, yOffset, width, height int) *RenderContext {
	// Ensure non-negative dimensions
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}

	// Child's absolute position
	childX := ctx.X + xOffset
	childY := ctx.Y + yOffset

	// Keep parent's clip rect to allow overflow
	return &RenderContext{
		terminal:       ctx.terminal,
		scratch:        ctx.scratch,
		imageOwner:     ctx.imageOwner,
		imageSlot:      ctx.imageSlots(),
		X:              childX,
		Y:              childY,
		Width:          width,
		Height:         height,
		clip:           ctx.clip, // Don't intersect - allow overflow
		visible:        ctx.visible,
		focusCollector: ctx.focusCollector,
		focusManager:   ctx.focusManager,
		buildContext:   ctx.buildContext,
		widgetRegistry: ctx.widgetRegistry,
		inheritedBgAt:  ctx.inheritedBgAt,
		currentEventID: ctx.currentEventID,
	}
}

// ScrolledSubContext creates a child context with scroll offsets applied.
// The clip rect remains the viewport bounds, but content positions are offset.
// scrollX shifts content left and scrollY shifts content up.
func (ctx *RenderContext) ScrolledSubContext(xOffset, yOffset, width, height, scrollX, scrollY int) *RenderContext {
	// Ensure non-negative dimensions
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}

	// Viewport's absolute screen position
	viewportX := ctx.X + xOffset
	viewportY := ctx.Y + yOffset

	// Viewport bounds (what's visible on screen)
	viewportBounds := Rect{X: viewportX, Y: viewportY, Width: width, Height: height}

	// Clip rect = intersection of parent clip and viewport bounds
	newClip := ctx.clip.Intersect(viewportBounds)

	// Content position is shifted by scroll offsets.
	// When scroll offsets are zero, content starts at the viewport origin.
	contentX := viewportX - scrollX
	contentY := viewportY - scrollY

	return &RenderContext{
		terminal:       ctx.terminal,
		scratch:        ctx.scratch,
		imageOwner:     ctx.imageOwner,
		imageSlot:      ctx.imageSlots(),
		X:              contentX,
		Y:              contentY,
		Width:          width,
		Height:         height,
		clip:           newClip,
		visible:        ctx.visible.Intersect(viewportBounds),
		focusCollector: ctx.focusCollector,
		focusManager:   ctx.focusManager,
		buildContext:   ctx.buildContext,
		widgetRegistry: ctx.widgetRegistry,
		inheritedBgAt:  ctx.inheritedBgAt,
		currentEventID: ctx.currentEventID,
	}
}

// IsFocused returns true if the given widget currently has focus.
// Widgets with an explicit ID are matched by that ID; otherwise the
// position-based AutoID is used as a fallback.
func (ctx *RenderContext) IsFocused(widget Widget) bool {
	if ctx.buildContext.focusedSignal.IsValid() {
		// Subscribe paint-phase renders to focus changes so widgets that draw
		// their own focus affordances (for example TextInput's virtual cursor)
		// repaint correctly on focus/blur.
		_ = ctx.buildContext.focusedSignal.Get()
	}

	if ctx.focusManager == nil {
		return false
	}

	focusedID := ctx.focusManager.FocusedID()
	if focusedID == "" {
		return false
	}

	// Check if widget has an explicit ID
	if identifiable, ok := widget.(Identifiable); ok && identifiable.WidgetID() != "" {
		return identifiable.WidgetID() == focusedID
	}

	// For auto-ID widgets, check against the current render node ID if available
	if ctx.currentEventID != "" {
		return ctx.currentEventID == focusedID
	}

	// Fallback to build context path (root auto-ID)
	return ctx.buildContext.AutoID() == focusedID
}

// IsFocusedID returns whether the given widget identity currently has focus.
// Unlike IsFocused(widget), this lets paint-only helper widgets react to focus
// changes for a parent widget without having to reuse that parent's WidgetID.
func (ctx *RenderContext) IsFocusedID(id string) bool {
	if id == "" {
		return false
	}
	if ctx.buildContext.focusedSignal.IsValid() {
		_ = ctx.buildContext.focusedSignal.Get()
	}
	if ctx.focusManager == nil {
		return false
	}
	return ctx.focusManager.FocusedID() == id
}

// FillRect fills a rectangular region with a background color.
// If the color is semi-transparent, it blends with the inherited background.
func (ctx *RenderContext) FillRect(x, y, width, height int, bgColor Color) {
	if !bgColor.IsSet() || width <= 0 || height <= 0 {
		return
	}

	startY := max(ctx.Y+y, ctx.clip.Y)
	endY := min(ctx.Y+y+height, ctx.clip.Y+ctx.clip.Height)
	startX := max(ctx.X+x, ctx.clip.X)
	endX := min(ctx.X+x+width, ctx.clip.X+ctx.clip.Width)
	if startX >= endX || startY >= endY {
		return
	}

	cell := ctx.scratchCell()
	if bgColor.IsOpaque() {
		*cell = uv.Cell{
			Content: " ",
			Width:   1,
			Style:   uv.Style{Bg: ctx.toANSI(bgColor)},
		}
		for absY := startY; absY < endY; absY++ {
			for absX := startX; absX < endX; absX++ {
				ctx.terminal.SetCell(absX, absY, cell)
			}
		}
		return
	}

	if ctx.inheritedBgAt == nil {
		*cell = uv.Cell{
			Content: " ",
			Width:   1,
			Style:   uv.Style{Bg: ctx.toANSI(bgColor.BlendOver(Black))},
		}
		for absY := startY; absY < endY; absY++ {
			for absX := startX; absX < endX; absX++ {
				ctx.terminal.SetCell(absX, absY, cell)
			}
		}
		return
	}

	*cell = uv.Cell{Content: " ", Width: 1}
	var hasLast bool
	var lastInherited Color
	var lastBgANSI color.Color
	for absY := startY; absY < endY; absY++ {
		for absX := startX; absX < endX; absX++ {
			inherited := ctx.inheritedBgAt(absX, absY)
			if !inherited.IsSet() {
				inherited = Black
			}
			if !hasLast || inherited != lastInherited {
				lastInherited = inherited
				lastBgANSI = ctx.toANSI(bgColor.BlendOver(inherited))
				hasLast = true
			}
			cell.Style.Bg = lastBgANSI
			ctx.terminal.SetCell(absX, absY, cell)
		}
	}
}

// fillOpaqueProvider fills an opaque widget background in absolute screen
// coordinates, clamping to ctx.clip upfront and reusing a single uv.Cell.
func (ctx *RenderContext) fillOpaqueProvider(originX, originY, width, height int, bg ColorProvider) {
	if width <= 0 || height <= 0 {
		return
	}
	startY := max(originY, ctx.clip.Y)
	endY := min(originY+height, ctx.clip.Y+ctx.clip.Height)
	startX := max(originX, ctx.clip.X)
	endX := min(originX+width, ctx.clip.X+ctx.clip.Width)
	if startX >= endX || startY >= endY {
		return
	}

	cell := ctx.scratchCell()
	if solid, ok := bg.(Color); ok {
		*cell = uv.Cell{
			Content: " ",
			Width:   1,
			Style:   uv.Style{Bg: ctx.toANSI(solid)},
		}
		for absY := startY; absY < endY; absY++ {
			for absX := startX; absX < endX; absX++ {
				ctx.terminal.SetCell(absX, absY, cell)
			}
		}
		return
	}

	*cell = uv.Cell{Content: " ", Width: 1}
	var hasLast bool
	var lastColor Color
	var lastBgANSI color.Color
	for absY := startY; absY < endY; absY++ {
		row := absY - originY
		for absX := startX; absX < endX; absX++ {
			cellColor := bg.ColorAt(width, height, absX-originX, row)
			if !hasLast || cellColor != lastColor {
				lastColor = cellColor
				lastBgANSI = ctx.toANSI(cellColor)
				hasLast = true
			}
			cell.Style.Bg = lastBgANSI
			ctx.terminal.SetCell(absX, absY, cell)
		}
	}
}

// DrawBackdrop applies a semi-transparent overlay over existing content.
// Unlike FillRect, this preserves the underlying characters and blends
// the backdrop color over both foreground and background colors.
// This creates a true transparency effect where text behind is still visible.
func (ctx *RenderContext) DrawBackdrop(x, y, width, height int, backdrop ColorProvider) {
	if backdrop == nil || !backdrop.IsSet() || width <= 0 || height <= 0 {
		return
	}

	originX := ctx.X + x
	originY := ctx.Y + y
	startY := max(originY, ctx.clip.Y)
	endY := min(originY+height, ctx.clip.Y+ctx.clip.Height)
	startX := max(originX, ctx.clip.X)
	endX := min(originX+width, ctx.clip.X+ctx.clip.Width)
	if startX >= endX || startY >= endY {
		return
	}

	solidBackdrop, isSolidBackdrop := backdrop.(Color)
	if isSolidBackdrop && (!solidBackdrop.IsSet() || solidBackdrop.Alpha() <= 0) {
		return
	}

	cell := ctx.scratchCell()
	for absY := startY; absY < endY; absY++ {
		row := absY - originY
		for absX := startX; absX < endX; absX++ {
			var backdropColor Color
			if isSolidBackdrop {
				backdropColor = solidBackdrop
			} else {
				backdropColor = backdrop.ColorAt(width, height, absX-originX, row)
				if !backdropColor.IsSet() || backdropColor.Alpha() <= 0 {
					continue
				}
			}

			// Read existing cell from terminal buffer
			existingCell := ctx.terminal.CellAt(absX, absY)
			if existingCell == nil {
				// No existing cell, just fill with backdrop color
				*cell = uv.Cell{
					Content: " ",
					Width:   1,
					Style:   uv.Style{Bg: ctx.toANSI(backdropColor)},
				}
				ctx.terminal.SetCell(absX, absY, cell)
				continue
			}
			if existingCell.IsZero() {
				// Continuation cell of a wide grapheme; updating its leader cell preserves it.
				continue
			}

			// Convert existing colors and blend with backdrop
			existingFg := FromANSI(existingCell.Style.Fg)
			existingBg := FromANSI(existingCell.Style.Bg)

			// Blend backdrop over both foreground and background
			blendedFg := backdropColor.BlendOver(existingFg)
			blendedBg := backdropColor.BlendOver(existingBg)

			// Re-write cell with same content but blended colors
			*cell = uv.Cell{
				Content: existingCell.Content,
				Width:   existingCell.Width,
				Style: uv.Style{
					Fg:        ctx.toANSI(blendedFg),
					Bg:        ctx.toANSI(blendedBg),
					Attrs:     existingCell.Style.Attrs,
					Underline: existingCell.Style.Underline,
				},
			}
			ctx.terminal.SetCell(absX, absY, cell)
		}
	}
}

// DrawBorder draws a border around a rectangular region.
// The border is drawn at the edges of the specified rectangle.
func (ctx *RenderContext) DrawBorder(x, y, width, height int, border Border) {
	ctx.drawBorder(x, y, width, height, border, ctx.inheritedBgAt)
}

// outerBgAt samples the parent background before the widget's own background.
func (ctx *RenderContext) drawBorder(x, y, width, height int, border Border, outerBgAt func(int, int) Color) {
	if border.Style == BorderNone || width < 2 || height < 2 {
		return
	}

	// Border characters based on style
	chars := GetBorderCharSet(border.Style)
	if chars.TopLeft == "" {
		return // BorderNone or unknown style
	}
	tl, tr, bl, br := chars.TopLeft, chars.TopRight, chars.BottomLeft, chars.BottomRight

	// Check if border color is a ColorProvider (for gradient borders)
	borderColorProvider := border.Color

	// Helper to set a cell with a specific foreground color
	// Reads existing cell to preserve background from underlying content (for transparency)
	setCellStyled := func(cx, cy int, content string, fgColor Color) {
		absX := ctx.X + cx
		absY := ctx.Y + cy
		// Skip if outside clip bounds
		if !ctx.clip.Contains(absX, absY) {
			return
		}
		// Read existing cell to get actual background (for transparency over siblings)
		var bg Color
		if existing := ctx.terminal.CellAt(absX, absY); existing != nil {
			bg = FromANSI(existing.Style.Bg)
		}
		if !bg.IsSet() && ctx.inheritedBgAt != nil {
			bg = ctx.inheritedBgAt(absX, absY)
		}
		tallSide := border.Style == BorderTall && (cx == x || cx == x+width-1)
		if tallSide {
			bg = Color{}
			if outerBgAt != nil {
				bg = outerBgAt(absX, absY)
			}
		}
		// Blend foreground if semi-transparent
		effectiveFg := blendForeground(fgColor, bg)
		style := uv.Style{
			Fg: effectiveFg.toANSI(),
			Bg: bg.toANSI(),
		}
		if tallSide && cx == x {
			// Reversing ▊ leaves a right-hand quarter stroke, matching ▎ on the right.
			style.Attrs |= uv.AttrReverse
		}
		cell := &uv.Cell{Content: content, Width: 1, Style: style}
		ctx.terminal.SetCell(absX, absY, cell)
	}

	// Helper to set a cell with border color (samples from ColorProvider at cell position)
	setCell := func(cx, cy int, content string) {
		var fgColor Color
		if borderColorProvider != nil && borderColorProvider.IsSet() {
			// Sample border color at this cell's position within the border box
			fgColor = borderColorProvider.ColorAt(width, height, cx-x, cy-y)
		}
		setCellStyled(cx, cy, content, fgColor)
	}

	// Draw corners
	setCell(x, y, tl)
	setCell(x+width-1, y, tr)
	setCell(x, y+height-1, bl)
	setCell(x+width-1, y+height-1, br)

	// Available width for horizontal edges (excluding corners)
	edgeWidth := width - 2

	// Group decorations by edge (top or bottom)
	var topDecorations, bottomDecorations []BorderDecoration
	for _, dec := range border.Decorations {
		switch dec.Position {
		case DecorationTopLeft, DecorationTopCenter, DecorationTopRight:
			topDecorations = append(topDecorations, dec)
		case DecorationBottomLeft, DecorationBottomCenter, DecorationBottomRight:
			bottomDecorations = append(bottomDecorations, dec)
		}
	}

	// Draw horizontal edge with decorations
	drawHorizontalEdge := func(edgeY int, h string, decorations []BorderDecoration) {
		// Create a slice to track which positions are occupied by decoration text
		// true = occupied by decoration, false = draw border character
		occupied := make([]bool, edgeWidth)

		// Calculate decoration positions and mark occupied cells
		type placedDecoration struct {
			text  string
			spans []Span // Parsed markup spans (if Markup was set)
			start int
			color ColorProvider
		}
		var placed []placedDecoration

		for _, dec := range decorations {
			var text string
			var spans []Span

			if dec.Markup != "" {
				// Parse markup at render time using theme from context
				spans = ParseMarkup(dec.Markup, ctx.buildContext.Theme())
				// Build plain text from spans for width calculation
				var sb strings.Builder
				for _, span := range spans {
					sb.WriteString(span.Text)
				}
				text = " " + sb.String() + " "
				// Pad with the style of the first and last spans, but keep links,
				// and the underline that marks them, to the title text itself.
				if len(spans) > 0 {
					pad := func(style SpanStyle) SpanStyle {
						if style.Link != "" {
							style.Link, style.Underline, style.UnderlineColor = "", UnderlineNone, Color{}
						}
						return style
					}
					spans = append(append([]Span{{Text: " ", Style: pad(spans[0].Style)}}, spans...), Span{Text: " ", Style: pad(spans[len(spans)-1].Style)})
				} else {
					spans = []Span{{Text: "  "}}
				}
			} else {
				// Add spacing around text: " text "
				text = " " + dec.Text + " "
			}

			textLen := ansi.StringWidth(text)

			if textLen > edgeWidth {
				// Truncate if too long (using display width)
				text = ansi.Truncate(text, edgeWidth, "")
				textLen = edgeWidth
			}

			var startPos int
			switch dec.Position {
			case DecorationTopLeft, DecorationBottomLeft:
				startPos = 0
			case DecorationTopCenter, DecorationBottomCenter:
				startPos = (edgeWidth - textLen) / 2
			case DecorationTopRight, DecorationBottomRight:
				startPos = edgeWidth - textLen
			}

			// Clamp to valid range
			if startPos < 0 {
				startPos = 0
			}
			if startPos+textLen > edgeWidth {
				startPos = edgeWidth - textLen
			}

			// Mark cells as occupied
			for i := 0; i < textLen && startPos+i < edgeWidth; i++ {
				occupied[startPos+i] = true
			}

			placed = append(placed, placedDecoration{
				text:  text,
				spans: spans,
				start: startPos,
				color: dec.Color,
			})
		}

		// Draw border characters where not occupied
		for col := 0; col < edgeWidth; col++ {
			if !occupied[col] {
				setCell(x+1+col, edgeY, h)
			}
		}

		// Draw decoration text
		for _, p := range placed {
			if len(p.spans) > 0 {
				// Render styled spans
				col := 0
				for _, span := range p.spans {
					for _, r := range span.Text {
						if p.start+col < edgeWidth {
							cellX := x + 1 + p.start + col
							absX := ctx.X + cellX
							absY := ctx.Y + edgeY
							// Skip if outside clip bounds
							if !ctx.clip.Contains(absX, absY) {
								col++
								continue
							}
							// Read existing cell to get actual background (for transparency)
							var bg Color
							if existing := ctx.terminal.CellAt(absX, absY); existing != nil {
								bg = FromANSI(existing.Style.Bg)
							}
							if !bg.IsSet() && ctx.inheritedBgAt != nil {
								bg = ctx.inheritedBgAt(absX, absY)
							}

							// Determine foreground color
							var fgColor Color
							if span.Style.Foreground.IsSet() {
								fgColor = blendForeground(span.Style.Foreground, bg)
							} else if p.color != nil && p.color.IsSet() {
								// Fall back to decoration color
								textLen := ansi.StringWidth(p.text)
								fgColor = p.color.ColorAt(textLen, 1, col, 0)
							} else if borderColorProvider != nil && borderColorProvider.IsSet() {
								// Fall back to border color
								fgColor = borderColorProvider.ColorAt(width, height, cellX-x, edgeY-y)
							}
							fgColor = blendForeground(fgColor, bg)

							// Build attributes from span style
							var attrs uint8
							if span.Style.Bold {
								attrs |= uv.AttrBold
							}
							if span.Style.Faint {
								attrs |= uv.AttrFaint
							}
							if span.Style.Italic {
								attrs |= uv.AttrItalic
							}
							if span.Style.Blink {
								attrs |= uv.AttrBlink
							}
							if span.Style.Reverse {
								attrs |= uv.AttrReverse
							}
							if span.Style.Conceal {
								attrs |= uv.AttrConceal
							}
							if span.Style.Strikethrough {
								attrs |= uv.AttrStrikethrough
							}

							// Determine background color
							cellBg := bg
							if span.Style.Background.IsSet() {
								cellBg = span.Style.Background
								if !cellBg.IsOpaque() && bg.IsSet() {
									cellBg = cellBg.BlendOver(bg)
								}
							}

							cellStyle := uv.Style{
								Fg:        fgColor.toANSI(),
								Bg:        cellBg.toANSI(),
								Attrs:     attrs,
								Underline: toUVUnderline(span.Style.Underline),
							}
							if span.Style.UnderlineColor.IsSet() {
								cellStyle.UnderlineColor = span.Style.UnderlineColor.toANSI()
							}

							cell := &uv.Cell{Content: string(r), Width: 1, Style: cellStyle, Link: terminalLink(span.Style.Link)}
							ctx.terminal.SetCell(absX, absY, cell)
						}
						col++
					}
				}
			} else {
				// Render plain text (original behavior)
				runes := []rune(p.text)
				textLen := len(runes)
				for i, r := range runes {
					if p.start+i < edgeWidth {
						cellX := x + 1 + p.start + i
						// Determine foreground color for this decoration character
						var fgColor Color
						if p.color != nil && p.color.IsSet() {
							// Sample from decoration's color provider
							// For horizontal gradients use angle=90; vertical (angle=0) on
							// single-line text falls back to midpoint color
							fgColor = p.color.ColorAt(textLen, 1, i, 0)
						} else if borderColorProvider != nil && borderColorProvider.IsSet() {
							// Fall back to border color gradient at this position
							fgColor = borderColorProvider.ColorAt(width, height, cellX-x, edgeY-y)
						}
						setCellStyled(cellX, edgeY, string(r), fgColor)
					}
				}
			}
		}
	}

	// Draw top edge with decorations
	drawHorizontalEdge(y, chars.Top, topDecorations)

	// Draw bottom edge with decorations
	drawHorizontalEdge(y+height-1, chars.Bottom, bottomDecorations)

	// Draw left and right edges
	for row := 1; row < height-1; row++ {
		setCell(x, y+row, chars.Left)
		setCell(x+width-1, y+row, chars.Right)
	}
}

// DrawText draws text at the given position relative to this context.
func (ctx *RenderContext) DrawText(x, y int, text string) {
	ctx.DrawStyledText(x, y, text, Style{})
}

// clipWideRange reports how a grapheme of display width w starting at cellX
// intersects ctx.visible and ctx.clip:
//   - full is true when the whole grapheme lies within ctx.visible and touches
//     ctx.clip, so it should be written intact at cellX (preserving wide cells
//     across partial-repaint damage boundaries).
//   - otherwise, [fillStart, fillEnd) are the columns inside both ctx.visible
//     and ctx.clip that should be filled with styled spaces so wide cells never
//     spill outside ctx.visible.
func (ctx *RenderContext) clipWideRange(cellX, width int) (full bool, fillStart, fillEnd int) {
	clipLeft := ctx.clip.X
	clipRight := ctx.clip.X + ctx.clip.Width
	if width <= 1 {
		if cellX >= clipLeft && cellX < clipRight {
			return true, 0, 0
		}
		return false, 0, 0
	}
	visLeft := ctx.visible.X
	visRight := ctx.visible.X + ctx.visible.Width
	left := max(cellX, visLeft)
	right := min(cellX+width, visRight)
	if left >= right || left >= clipRight || right <= clipLeft {
		return false, 0, 0
	}
	if left == cellX && right == cellX+width {
		return true, 0, 0
	}
	return false, max(left, clipLeft), min(right, clipRight)
}

func (ctx *RenderContext) drawConstantStyleText(absX, absY int, text string, cell *uv.Cell) {
	clipRight := ctx.clip.X + ctx.clip.Width
	col := 0
	for remaining := text; len(remaining) > 0; {
		grapheme, width, rest := nextGrapheme(remaining)
		cellX := absX + col
		if cellX >= clipRight {
			return
		}
		full, fillStart, fillEnd := ctx.clipWideRange(cellX, width)
		if full {
			cell.Content = grapheme
			cell.Width = width
			ctx.terminal.SetCell(cellX, absY, cell)
		} else if fillStart < fillEnd {
			cell.Content = " "
			cell.Width = 1
			for x := fillStart; x < fillEnd; x++ {
				ctx.terminal.SetCell(x, absY, cell)
			}
		}
		col += width
		remaining = rest
	}
}

func (ctx *RenderContext) drawInheritedBgText(absX, absY int, text string, cell *uv.Cell) {
	clipRight := ctx.clip.X + ctx.clip.Width
	var hasLastInherited bool
	var lastInherited Color
	var lastInheritedANSI color.Color
	resolveBg := func(x int) color.Color {
		if existing, ok := ctx.existingBgANSI(x, absY); ok {
			return existing
		}
		if ctx.inheritedBgAt != nil {
			inherited := ctx.inheritedBgAt(x, absY)
			if inherited.IsSet() {
				if !hasLastInherited || inherited != lastInherited {
					lastInherited = inherited
					lastInheritedANSI = ctx.toANSI(inherited)
					hasLastInherited = true
				}
				return lastInheritedANSI
			}
		}
		return nil
	}
	col := 0
	for remaining := text; len(remaining) > 0; {
		grapheme, width, rest := nextGrapheme(remaining)
		cellX := absX + col
		if cellX >= clipRight {
			return
		}
		full, fillStart, fillEnd := ctx.clipWideRange(cellX, width)
		if full {
			cell.Content = grapheme
			cell.Width = width
			cell.Style.Bg = resolveBg(cellX)
			ctx.terminal.SetCell(cellX, absY, cell)
		} else if fillStart < fillEnd {
			cell.Content = " "
			cell.Width = 1
			for x := fillStart; x < fillEnd; x++ {
				cell.Style.Bg = resolveBg(x)
				ctx.terminal.SetCell(x, absY, cell)
			}
		}
		col += width
		remaining = rest
	}
}

// DrawStyledText draws styled text at the given position relative to this context.
func (ctx *RenderContext) DrawStyledText(x, y int, text string, style Style) {
	if len(text) == 0 {
		return
	}

	absX := ctx.X + x
	absY := ctx.Y + y

	// Skip if outside vertical clip bounds or past right edge
	if absY < ctx.clip.Y || absY >= ctx.clip.Y+ctx.clip.Height || absX >= ctx.clip.X+ctx.clip.Width {
		return
	}

	// Check if we have explicit foreground/background colors
	hasExplicitFg := style.ForegroundColor != nil && style.ForegroundColor.IsSet()
	var solidFg Color
	var solidFgOK bool
	if hasExplicitFg {
		solidFg, solidFgOK = style.ForegroundColor.(Color)
	}

	hasExplicitBg := style.BackgroundColor != nil && style.BackgroundColor.IsSet()
	var solidBg Color
	var solidBgOK bool
	if hasExplicitBg {
		solidBg, solidBgOK = style.BackgroundColor.(Color)
	}

	attrs := buildUVAttrs(style.Bold, style.Faint, style.Italic, style.Blink, style.Reverse, style.Conceal, style.Strikethrough)
	underline := toUVUnderline(style.Underline)
	var underlineColor color.Color
	if style.UnderlineColor.IsSet() {
		underlineColor = ctx.toANSI(style.UnderlineColor)
	}

	cell := ctx.scratchCell()

	// Fast path 1: opaque solid background + unset or solid foreground.
	// Style is constant across the whole string and needs no terminal CellAt reads.
	if hasExplicitBg && solidBgOK && solidBg.IsOpaque() && (!hasExplicitFg || solidFgOK) {
		var fgANSI color.Color
		if hasExplicitFg {
			fgANSI = ctx.toANSI(blendForeground(solidFg, solidBg))
		}
		*cell = uv.Cell{
			Style: uv.Style{
				Fg:             fgANSI,
				Bg:             ctx.toANSI(solidBg),
				Attrs:          attrs,
				Underline:      underline,
				UnderlineColor: underlineColor,
			},
		}
		ctx.drawConstantStyleText(absX, absY, text, cell)
		return
	}

	// Fast path 2: inherited background + unset or opaque solid foreground.
	// Reuses existing ansi.RGBColor cells directly without FromANSI/toANSI round-trips.
	if !hasExplicitBg && (!hasExplicitFg || (solidFgOK && solidFg.IsOpaque())) {
		var fgANSI color.Color
		if hasExplicitFg {
			fgANSI = ctx.toANSI(solidFg)
		}
		*cell = uv.Cell{
			Style: uv.Style{
				Fg:             fgANSI,
				Attrs:          attrs,
				Underline:      underline,
				UnderlineColor: underlineColor,
			},
		}
		ctx.drawInheritedBgText(absX, absY, text, cell)
		return
	}

	// Calculate text width only for non-solid foreground providers (gradients/shimmers).
	// Use trimmed text (no trailing spaces) so gradients span actual content, not padding.
	var textWidth int
	if hasExplicitFg && !solidFgOK {
		textWidth = ansi.StringWidth(strings.TrimRight(text, " "))
	}

	var explicitBg Color
	explicitBgResolved := solidBgOK
	if solidBgOK {
		explicitBg = solidBg
	}

	*cell = uv.Cell{
		Style: uv.Style{
			Attrs:          attrs,
			Underline:      underline,
			UnderlineColor: underlineColor,
		},
	}

	clipRight := ctx.clip.X + ctx.clip.Width

	// Draw each grapheme cluster as a cell, advancing by its display width
	col := 0
	for remaining := text; len(remaining) > 0; {
		grapheme, width, rest := nextGrapheme(remaining)
		cellX := absX + col
		// Stop if we've passed the right edge of clip rect
		if cellX >= clipRight {
			break
		}
		full, fillStart, fillEnd := ctx.clipWideRange(cellX, width)
		if full || fillStart < fillEnd {
			if hasExplicitBg && !explicitBgResolved {
				explicitBg = style.BackgroundColor.ColorAt(1, 1, 0, 0)
				explicitBgResolved = true
			}
			resolveCellColors := func(x int) (color.Color, color.Color) {
				var bg Color
				if hasExplicitBg && explicitBg.IsOpaque() {
					bg = explicitBg
				} else {
					var screenBg Color
					if existing := ctx.terminal.CellAt(x, absY); existing != nil {
						screenBg = FromANSI(existing.Style.Bg)
					}
					if !screenBg.IsSet() && ctx.inheritedBgAt != nil {
						screenBg = ctx.inheritedBgAt(x, absY)
					}
					if hasExplicitBg {
						if !screenBg.IsSet() {
							screenBg = Black
						}
						bg = explicitBg.BlendOver(screenBg)
					} else {
						bg = screenBg
					}
				}
				var fg Color
				if hasExplicitFg {
					if solidFgOK {
						fg = blendForeground(solidFg, bg)
					} else {
						fg = style.ForegroundColor.ColorAt(textWidth, ctx.Height, col, y)
						fg = blendForeground(fg, bg)
					}
				}
				return ctx.toANSI(fg), ctx.toANSI(bg)
			}
			if full {
				cell.Content = grapheme
				cell.Width = width
				cell.Style.Fg, cell.Style.Bg = resolveCellColors(cellX)
				ctx.terminal.SetCell(cellX, absY, cell)
			} else {
				cell.Content = " "
				cell.Width = 1
				for x := fillStart; x < fillEnd; x++ {
					cell.Style.Fg, cell.Style.Bg = resolveCellColors(x)
					ctx.terminal.SetCell(x, absY, cell)
				}
			}
		}
		col += width
		remaining = rest
	}
}

// DrawSpan draws a styled span at the given position relative to this context.
// The baseStyle provides default colors when span style doesn't specify them.
// Returns the number of characters drawn (for positioning subsequent spans).
func (ctx *RenderContext) DrawSpan(x, y int, span Span, baseStyle Style) int {
	return ctx.drawSpan(x, y, span, baseStyle, stringDisplayWidth(span.Text))
}

// drawSpan accepts a width already measured during rich text wrapping. Keeping
// that width also preserves the coordinate system used for gradient sampling.
func (ctx *RenderContext) drawSpan(x, y int, span Span, baseStyle Style, spanWidth int) int {
	if len(span.Text) == 0 {
		return spanWidth
	}

	absX := ctx.X + x
	absY := ctx.Y + y

	// Skip if outside vertical clip bounds or past right edge
	if absY < ctx.clip.Y || absY >= ctx.clip.Y+ctx.clip.Height || absX >= ctx.clip.X+ctx.clip.Width {
		return spanWidth
	}

	// Track whether span has explicit foreground (Color) or falls back to base (ColorProvider)
	spanHasFg := span.Style.Foreground.IsSet()
	baseFgProvider := baseStyle.ForegroundColor
	hasBaseFg := baseFgProvider != nil && baseFgProvider.IsSet()
	hasFg := spanHasFg || hasBaseFg
	var solidFg Color
	var solidFgOK bool
	if spanHasFg {
		solidFg = span.Style.Foreground
		solidFgOK = true
	} else if hasBaseFg {
		solidFg, solidFgOK = baseFgProvider.(Color)
	}

	// Check if span or base style has explicit background
	explicitBg := span.Style.Background
	hasExplicitBg := explicitBg.IsSet()
	hasBaseBg := !hasExplicitBg && baseStyle.BackgroundColor != nil && baseStyle.BackgroundColor.IsSet()
	hasBg := hasExplicitBg || hasBaseBg
	var solidBg Color
	var solidBgOK bool
	if hasExplicitBg {
		solidBg = explicitBg
		solidBgOK = true
	} else if hasBaseBg {
		solidBg, solidBgOK = baseStyle.BackgroundColor.(Color)
	}

	attrs := buildUVAttrs(span.Style.Bold, span.Style.Faint, span.Style.Italic, span.Style.Blink, span.Style.Reverse, span.Style.Conceal, span.Style.Strikethrough)
	underline := toUVUnderline(span.Style.Underline)
	var underlineColor color.Color
	if span.Style.UnderlineColor.IsSet() {
		underlineColor = ctx.toANSI(span.Style.UnderlineColor)
	}
	link := terminalLink(span.Style.Link)

	cell := ctx.scratchCell()

	// Fast path 1: opaque solid background + unset or solid foreground.
	if hasBg && solidBgOK && solidBg.IsOpaque() && (!hasFg || solidFgOK) {
		var fgANSI color.Color
		if hasFg {
			fgANSI = ctx.toANSI(blendForeground(solidFg, solidBg))
		}
		*cell = uv.Cell{
			Style: uv.Style{
				Fg:             fgANSI,
				Bg:             ctx.toANSI(solidBg),
				Attrs:          attrs,
				Underline:      underline,
				UnderlineColor: underlineColor,
			},
			Link: link,
		}
		ctx.drawConstantStyleText(absX, absY, span.Text, cell)
		return spanWidth
	}

	// Fast path 2: inherited background + unset or opaque solid foreground.
	if !hasBg && (!hasFg || (solidFgOK && solidFg.IsOpaque())) {
		var fgANSI color.Color
		if hasFg {
			fgANSI = ctx.toANSI(solidFg)
		}
		*cell = uv.Cell{
			Style: uv.Style{
				Fg:             fgANSI,
				Attrs:          attrs,
				Underline:      underline,
				UnderlineColor: underlineColor,
			},
			Link: link,
		}
		ctx.drawInheritedBgText(absX, absY, span.Text, cell)
		return spanWidth
	}

	var resolvedBg Color
	bgResolved := solidBgOK
	if solidBgOK {
		resolvedBg = solidBg
	}

	*cell = uv.Cell{
		Style: uv.Style{
			Attrs:          attrs,
			Underline:      underline,
			UnderlineColor: underlineColor,
		},
		Link: link,
	}

	clipRight := ctx.clip.X + ctx.clip.Width

	// Draw each grapheme cluster as a cell, advancing by its display width
	col := 0
	for remaining := span.Text; len(remaining) > 0; {
		grapheme, width, rest := nextGrapheme(remaining)
		cellX := absX + col
		// Stop if we've passed the right edge of clip rect
		if cellX >= clipRight {
			break
		}
		full, fillStart, fillEnd := ctx.clipWideRange(cellX, width)
		if full || fillStart < fillEnd {
			if hasBg && !bgResolved {
				resolvedBg = baseStyle.BackgroundColor.ColorAt(1, 1, 0, 0)
				bgResolved = true
			}
			resolveCellColors := func(x int) (color.Color, color.Color) {
				var bg Color
				if hasBg && resolvedBg.IsOpaque() {
					bg = resolvedBg
				} else {
					var screenBg Color
					if existing := ctx.terminal.CellAt(x, absY); existing != nil {
						screenBg = FromANSI(existing.Style.Bg)
					}
					if !screenBg.IsSet() && ctx.inheritedBgAt != nil {
						screenBg = ctx.inheritedBgAt(x, absY)
					}
					if hasBg {
						if !screenBg.IsSet() {
							screenBg = Black
						}
						bg = resolvedBg.BlendOver(screenBg)
					} else {
						bg = screenBg
					}
				}
				var cellFg Color
				if hasFg {
					if solidFgOK {
						cellFg = blendForeground(solidFg, bg)
					} else {
						cellFg = baseFgProvider.ColorAt(spanWidth, ctx.Height, col, y)
						cellFg = blendForeground(cellFg, bg)
					}
				}
				return ctx.toANSI(cellFg), ctx.toANSI(bg)
			}
			if full {
				cell.Content = grapheme
				cell.Width = width
				cell.Style.Fg, cell.Style.Bg = resolveCellColors(cellX)
				ctx.terminal.SetCell(cellX, absY, cell)
			} else {
				cell.Content = " "
				cell.Width = 1
				for x := fillStart; x < fillEnd; x++ {
					cell.Style.Fg, cell.Style.Bg = resolveCellColors(x)
					ctx.terminal.SetCell(x, absY, cell)
				}
			}
		}
		col += width
		remaining = rest
	}

	return spanWidth
}

// Renderer handles the widget tree rendering pipeline.
type Renderer struct {
	scratch                         renderScratch
	signals                         signalDirtyQueue
	drag                            *dragSession
	dragDirty                       bool
	dragDamage                      []Rect
	paintingDrag                    bool
	imageSlot                       int
	images                          *imageBuffer
	presentation                    CellBuffer
	imageUsed                       bool
	imageCellWidth, imageCellHeight int
	terminal                        CellBuffer
	textCursor                      textCursor
	width                           int
	height                          int
	focusCollector                  *FocusCollector
	focusManager                    *FocusManager
	focusedSignal                   AnySignal[Focusable]
	hoveredSignal                   AnySignal[Widget]
	hoverTarget                     Signal[hoverTargetInfo]
	widgetRegistry                  *WidgetRegistry
	floatCollector                  *FloatCollector
	// modalCount tracks the number of modal floats rendered in the last pass.
	modalCount int
	rootNode   *widgetNode
	rootWidget Widget

	retainedFloats []retainedFloat

	fullRenderRequired bool
	lastFocusables     []FocusableEntry
	lastLayoutWidth    int
	lastLayoutHeight   int

	// reflowDamage collects damage while a reflow frame measures the tree;
	// geometryOnly makes paintRetainedNode measure without drawing.
	reflowDamage []Rect
	geometryOnly bool
	// floatsChanged is set when measuring finds the overlay set differs from
	// the last frame's, so the whole screen must be repainted.
	floatsChanged bool
	// layoutCacheEnabled lets clean subtrees reuse cached layout results.
	layoutCacheEnabled bool
	// layoutEpoch identifies the current layout pass (see newRetainedLayoutNode).
	layoutEpoch uint64

	// Nodes visited by each whole-tree pass in the last frame, to check that
	// work follows what changed rather than the size of the tree.
	lastAssignCount  int
	lastMeasureCount int
	lastClearCount   int
	lastScanCount    int

	lastFrameMode      rendererFrameMode
	fullRenderCount    int
	partialRenderCount int
	lastBuildCount     int
	lastLayoutCount    int
	lastPaintCount     int
	lastDamagedRects   []Rect
}

// RenderStats captures renderer activity for the most recent frame.
// These values are primarily intended for debugging and demos.
type RenderStats struct {
	FrameMode          string
	FullRenderCount    int
	PartialRenderCount int
	BuildCount         int
	LayoutCount        int
	PaintCount         int
	DamagedRects       []Rect
}

// NewRenderer creates a renderer with the given viewport dimensions.
// If terminal implements ResizableCellBuffer, its dimensions are set to match.
// Otherwise the caller must provide a buffer large enough for the viewport.
// Negative dimensions are treated as zero.
func NewRenderer(terminal CellBuffer, width, height int, fm *FocusManager, focusedSignal AnySignal[Focusable], hoveredSignal AnySignal[Widget]) *Renderer {
	width, height = max(0, width), max(0, height)
	if buffer, ok := terminal.(ResizableCellBuffer); ok {
		buffer.Resize(width, height)
	}
	return &Renderer{
		terminal:           terminal,
		width:              width,
		height:             height,
		focusCollector:     NewFocusCollector(),
		focusManager:       fm,
		focusedSignal:      focusedSignal,
		hoveredSignal:      hoveredSignal,
		hoverTarget:        NewSignal(hoverTargetInfo{}),
		widgetRegistry:     NewWidgetRegistry(),
		floatCollector:     NewFloatCollector(),
		fullRenderRequired: true,
	}
}

// Stats returns a snapshot of the renderer's most recent frame activity.
func (r *Renderer) Stats() RenderStats {
	if r == nil {
		return RenderStats{}
	}

	rects := make([]Rect, len(r.lastDamagedRects))
	copy(rects, r.lastDamagedRects)

	return RenderStats{
		FrameMode:          string(r.lastFrameMode),
		FullRenderCount:    r.fullRenderCount,
		PartialRenderCount: r.partialRenderCount,
		BuildCount:         r.lastBuildCount,
		LayoutCount:        r.lastLayoutCount,
		PaintCount:         r.lastPaintCount,
		DamagedRects:       rects,
	}
}

// Resize updates the viewport dimensions and requests a full frame on the next
// Render or Update. Buffers implementing ResizableCellBuffer are resized too;
// other buffers must be resized by the caller. Negative dimensions become zero.
func (r *Renderer) Resize(width, height int) {
	r.cancelDrag()
	r.textCursor.valid = false
	width, height = max(0, width), max(0, height)
	if buffer, ok := r.terminal.(ResizableCellBuffer); ok {
		buffer.Resize(width, height)
	}
	if r.presentation != nil {
		if b, ok := r.presentation.(ResizableCellBuffer); ok {
			b.Resize(width, height)
		}
	}
	r.width = width
	r.height = height
	r.fullRenderRequired = true
}

// ScreenText returns the current screen content as plain text.
// Each row is separated by a newline. Wide characters are handled correctly.
func (r *Renderer) ScreenText() string {
	var builder strings.Builder

	for y := 0; y < r.height; y++ {
		x := 0
		for x < r.width {
			cell := r.terminal.CellAt(x, y)

			if cell == nil || cell.Content == "" {
				builder.WriteByte(' ')
				x++
				continue
			}

			builder.WriteString(cell.Content)

			// Skip continuation cells for wide characters
			if cell.Width > 1 {
				x += cell.Width
			} else {
				x++
			}
		}

		if y < r.height-1 {
			builder.WriteByte('\n')
		}
	}

	return builder.String()
}

// Render renders the widget tree to the terminal and returns collected focusables.
// Outside a running app, work scheduled with Dispatch during rendering runs at
// frame boundaries, and the returned output includes those updates. A headless
// render panics if dispatched work fails to settle within 16 frames.
// This uses the tree-based rendering path which builds the complete layout tree first,
// then renders using BoxModel utilities for clean separation of layout and painting.
func (r *Renderer) Render(root Widget) []FocusableEntry {
	focusables, _, _ := r.renderHeadlessFrames(root, false)
	return focusables
}

// RenderWithSize renders the widget and returns the computed border-box dimensions.
// The border-box includes the widget's content, padding, and borders.
// Headless Dispatch work settles as described by Render.
func (r *Renderer) RenderWithSize(root Widget) (layoutWidth, layoutHeight int) {
	_, layoutWidth, layoutHeight = r.renderHeadlessFrames(root, false)
	return layoutWidth, layoutHeight
}

func (r *Renderer) renderInternal(root Widget) (focusables []FocusableEntry, layoutWidth, layoutHeight int) {
	// Reset collectors and widget registry for this render pass
	r.focusCollector.Reset()
	r.widgetRegistry.Reset()
	r.floatCollector.Reset()
	r.modalCount = 0

	// Create build context
	buildCtx := NewBuildContext(r.focusManager, r.focusedSignal, r.hoveredSignal, r.floatCollector)
	buildCtx.hoverTarget = r.hoverTarget

	// Phase 1+2: Build complete render tree (layout + focus collection)
	constraints := layout.Loose(r.width, r.height)
	renderTree := BuildRenderTree(root, buildCtx, constraints, r.focusCollector)

	// Extract computed border-box size from the root render tree
	layoutWidth = renderTree.Layout.Box.BorderBoxWidth()
	layoutHeight = renderTree.Layout.Box.BorderBoxHeight()

	// Phase 3: Render from the tree (pure painting - no layout or focus logic)
	ctx := NewRenderContext(r.terminal, r.width, r.height, nil, r.focusManager, buildCtx, r.widgetRegistry)
	r.renderTree(ctx, renderTree, 0, 0)

	// Handle floats
	r.renderFloats(ctx, buildCtx)

	return r.focusCollector.Focusables(), layoutWidth, layoutHeight
}

// renderTree paints a render tree to the terminal.
// All positions come from BoxModel utilities - no manual offset calculations.
// This is the new rendering path that uses computed layout geometry.
func (r *Renderer) renderTree(ctx *RenderContext, tree RenderTree, screenX, screenY int) {
	r.renderTreeWithParent(ctx, tree, screenX, screenY, "")
}

func (r *Renderer) renderTreeWithParent(ctx *RenderContext, tree RenderTree, screenX, screenY int, parentID string) {
	if _, ok := tree.Widget.(invisibleWrapper); ok {
		return
	}

	// Bind current event ID to this render node so auto-ID focus works in Render().
	selfCtx := *ctx
	selfCtx.currentEventID = tree.EventID
	ctx = &selfCtx

	box := tree.Layout.Box

	// Get positions using BoxModel utilities
	borderX, borderY := box.BorderOrigin()    // Offset from margin-box to border-box
	contentX, contentY := box.ContentOrigin() // Offset from margin-box to content

	// Positions relative to context origin (used for SubContext calls)
	absBorderX := screenX + borderX
	absBorderY := screenY + borderY
	absContentX := screenX + contentX
	absContentY := screenY + contentY

	// True absolute screen positions (for gradient sampling and cell rendering)
	trueAbsBorderX := ctx.X + absBorderX
	trueAbsBorderY := ctx.Y + absBorderY

	// Extract style for painting
	var style Style
	if styled, ok := tree.Widget.(Styled); ok {
		style = styled.GetStyle()
	}

	// 1. Fill background (border-box area) using ColorProvider
	if style.BackgroundColor != nil && style.BackgroundColor.IsSet() {
		// Check if background is semi-transparent (needs backdrop blending)
		// Sample at (0,0) to check - for gradients this may not be fully accurate
		// but is a reasonable heuristic
		sampleColor := style.BackgroundColor.ColorAt(box.Width, box.Height, 0, 0)
		useBackdrop := !sampleColor.IsOpaque()

		if useBackdrop {
			// Use DrawBackdrop to preserve underlying content and blend colors
			backdropCtx := ctx.SubContext(absBorderX, absBorderY, box.Width, box.Height)
			backdropCtx.DrawBackdrop(0, 0, box.Width, box.Height, style.BackgroundColor)
		} else {
			ctx.fillOpaqueProvider(trueAbsBorderX, trueAbsBorderY, box.Width, box.Height, style.BackgroundColor)
		}
	}

	// 2. Draw border
	if !style.Border.IsZero() {
		borderCtx := ctx.SubContext(absBorderX, absBorderY, box.Width, box.Height)
		// Set inherited background for border cells using ColorProvider
		if style.BackgroundColor != nil && style.BackgroundColor.IsSet() {
			bg := style.BackgroundColor
			w, h := box.Width, box.Height
			originX, originY := trueAbsBorderX, trueAbsBorderY
			parentCallback := ctx.inheritedBgAt

			borderCtx.inheritedBgAt = func(absX, absY int) Color {
				relX := absX - originX
				relY := absY - originY
				cellColor := bg.ColorAt(w, h, relX, relY)

				// Blend with parent if not opaque
				if !cellColor.IsOpaque() && parentCallback != nil {
					inherited := parentCallback(absX, absY)
					if !inherited.IsSet() {
						inherited = Black
					}
					cellColor = cellColor.BlendOver(inherited)
				}
				return cellColor
			}
		}
		borderCtx.drawBorder(0, 0, box.Width, box.Height, style.Border, ctx.inheritedBgAt)
	}

	// 3. Render widget content at content origin
	if renderable, ok := tree.Widget.(Renderable); ok {
		contentCtx := ctx.SubContext(absContentX, absContentY, box.ContentWidth(), box.ContentHeight())
		// Set inherited background for content using ColorProvider
		if style.BackgroundColor != nil && style.BackgroundColor.IsSet() {
			bg := style.BackgroundColor
			w, h := box.Width, box.Height
			originX, originY := trueAbsBorderX, trueAbsBorderY
			parentCallback := ctx.inheritedBgAt

			contentCtx.inheritedBgAt = func(absX, absY int) Color {
				relX := absX - originX
				relY := absY - originY
				cellColor := bg.ColorAt(w, h, relX, relY)

				// Blend with parent if not opaque
				if !cellColor.IsOpaque() && parentCallback != nil {
					inherited := parentCallback(absX, absY)
					if !inherited.IsSet() {
						inherited = Black
					}
					cellColor = cellColor.BlendOver(inherited)
				}
				return cellColor
			}
		}
		renderable.Render(contentCtx)
	}

	// 4. Register for hit testing before rendering children so children win in z-order.
	eventWidget := tree.EventWidget
	if eventWidget == nil {
		eventWidget = tree.Widget
	}
	bounds := Rect{
		X:      trueAbsBorderX,
		Y:      trueAbsBorderY,
		Width:  box.Width,
		Height: box.Height,
	}
	r.widgetRegistry.recordTree(tree.Widget, eventWidget, tree.EventID, tree.treePath, bounds, bounds.Intersect(ctx.clip), tree.Disabled)
	r.widgetRegistry.entries[len(r.widgetRegistry.entries)-1].parentID = parentID

	// 5. Render children at their computed positions
	// If tree.Children is empty but widget has children, the widget handles them in Render() (fallback)
	// If tree.Children is populated, we handle positioning here (new path)
	if len(tree.Children) > 0 {
		// Determine the context for rendering children
		var childClipCtx *RenderContext

		// Stack positions children relative to border-box, not content-box
		// Stack allows children to overflow (e.g., badges with negative positioning)
		_, isStack := tree.Widget.(Stack)
		if isStack {
			// Stack: children positioned relative to border-box, can overflow
			childClipCtx = ctx.OverflowSubContext(absBorderX, absBorderY, box.Width, box.Height)
		} else if box.IsScrollableX() || box.IsScrollableY() {
			// Scrollable: apply scroll offsets so content is shifted within viewport.
			usableBox := box.UsableContentBox()
			childClipCtx = ctx.ScrolledSubContext(
				absContentX,
				absContentY,
				usableBox.Width,
				usableBox.Height,
				box.ScrollOffsetX,
				box.ScrollOffsetY,
			)
		} else {
			// Standard containers: children positioned relative to content area
			// Use SubContext which clips children to the container bounds
			// Stack uses OverflowSubContext to allow positioned children to overflow
			usableBox := box.UsableContentBox()
			childClipCtx = ctx.SubContext(absContentX, absContentY, usableBox.Width, usableBox.Height)
		}

		// Set inherited background for children using ColorProvider
		if style.BackgroundColor != nil && style.BackgroundColor.IsSet() {
			bg := style.BackgroundColor
			w, h := box.Width, box.Height
			originX, originY := trueAbsBorderX, trueAbsBorderY
			parentCallback := ctx.inheritedBgAt

			childClipCtx.inheritedBgAt = func(absX, absY int) Color {
				relX := absX - originX
				relY := absY - originY
				cellColor := bg.ColorAt(w, h, relX, relY)

				// Blend with parent if not opaque
				if !cellColor.IsOpaque() && parentCallback != nil {
					inherited := parentCallback(absX, absY)
					if !inherited.IsSet() {
						inherited = Black
					}
					cellColor = cellColor.BlendOver(inherited)
				}
				return cellColor
			}
		}

		for i, childTree := range tree.Children {
			if i >= len(tree.Layout.Children) {
				break
			}
			pos := tree.Layout.Children[i]
			// Pass relative positions - childClipCtx.X/Y already contains the origin offset.
			// Layouts position the border box; renderTree applies the margin itself.
			margin := pos.Layout.Box.Margin
			r.renderTreeWithParent(childClipCtx, childTree, pos.X-margin.Left, pos.Y-margin.Top, tree.EventID)
		}
	}

	// 5b. Render scrollbar and update ScrollState if widget is scrollable
	if scrollable, ok := tree.Widget.(Scrollable); ok {
		// Update ScrollState with computed dimensions from layout
		// This enables keyboard scrolling to work correctly
		if scrollable.State != nil {
			usableBox := box.UsableContentBox()
			scrollable.State.updateHorizontalLayout(usableBox.Width, box.VirtualWidth)
			scrollable.State.updateLayout(usableBox.Height, box.VirtualHeight)
		}

		// Render scrollbar if scrolling is enabled and content overflows
		if box.IsScrollableY() && !scrollable.DisableScroll {
			// Get focus state
			focused := ctx.focusManager != nil && ctx.IsFocused(tree.Widget)

			// Create context for scrollbar (at content area, not affected by scroll offset)
			scrollbarCtx := ctx.SubContext(absContentX, absContentY, box.ContentWidth(), box.ContentHeight())
			if style.BackgroundColor != nil && style.BackgroundColor.IsSet() {
				bg := style.BackgroundColor
				w, h := box.Width, box.Height
				originX, originY := trueAbsBorderX, trueAbsBorderY
				scrollbarCtx.inheritedBgAt = func(absX, absY int) Color {
					relX := absX - originX
					relY := absY - originY
					return bg.ColorAt(w, h, relX, relY)
				}
			}
			scrollable.renderScrollbar(scrollbarCtx, box.ScrollOffsetY, focused)
		}
	}

	if layer, ok := tree.Widget.(paintLayer); ok {
		layer.apply(ctx, LayoutMetrics{layout: tree.Layout}, absContentX, absContentY)
	}
}

// pointerLayer returns the range of registry entries that can take pointer
// input at (x, y): the topmost interactive overlay's under the point, else
// the main tree's. Pointer-pass-through overlays remain visible but do not
// occlude widgets beneath them for hit testing.
func (r *Renderer) pointerLayer(x, y int) (lo, hi int) {
	if i := r.findFloatIndexAt(x, y, true); i >= 0 {
		return r.retainedFloats[i].registryStart, r.retainedFloats[i].registryEnd
	}
	if len(r.retainedFloats) > 0 {
		return 0, r.retainedFloats[0].registryStart
	}
	return 0, len(r.widgetRegistry.entries)
}

// WidgetAt returns the topmost widget at the given terminal coordinates.
// Returns nil if no widget is at that position.
func (r *Renderer) WidgetAt(x, y int) *WidgetEntry {
	lo, hi := r.pointerLayer(x, y)
	return r.widgetRegistry.widgetAtIn(x, y, lo, hi)
}

// FocusableAt returns the innermost focusable widget at the given coordinates.
// Returns nil if no focusable widget is at that position.
func (r *Renderer) FocusableAt(x, y int) *WidgetEntry {
	lo, hi := r.pointerLayer(x, y)
	return r.widgetRegistry.focusableAtIn(x, y, lo, hi)
}

// PointerOwnerAt returns the innermost widget at the given coordinates that
// is focusable or takes the pointer input landing on its descendants (such
// as a List, whose rows are separate widgets). Returns nil if there is none.
func (r *Renderer) PointerOwnerAt(x, y int) *WidgetEntry {
	lo, hi := r.pointerLayer(x, y)
	return r.widgetRegistry.pointerOwnerAtIn(x, y, lo, hi)
}

// hoverItemAt returns the innermost collection item (a List row, a Table
// cell, a tab...) at the given coordinates, or nil if there is none.
func (r *Renderer) hoverItemAt(x, y int) hoverItem {
	lo, hi := r.pointerLayer(x, y)
	return r.widgetRegistry.hoverItemAtIn(x, y, lo, hi)
}

// WidgetByID returns the widget entry with the given ID.
// Returns nil if no widget has that ID.
func (r *Renderer) WidgetByID(id string) *WidgetEntry {
	return r.widgetRegistry.WidgetByID(id)
}

// ScrollableAt returns the innermost Scrollable widget at the given coordinates.
// Returns nil if no Scrollable is at that position.
func (r *Renderer) ScrollableAt(x, y int) *Scrollable {
	scrollables := r.ScrollablesAt(x, y)
	if len(scrollables) == 0 {
		return nil
	}
	return scrollables[0]
}

// ScrollablesAt returns all Scrollable widgets at the given coordinates,
// ordered from innermost to outermost.
func (r *Renderer) ScrollablesAt(x, y int) []*Scrollable {
	lo, hi := r.pointerLayer(x, y)
	return r.widgetRegistry.scrollablesAtIn(x, y, lo, hi)
}

// renderFloats renders all floating widgets collected during the build phase.
// Sibling floats render in registration order, each followed by its descendants.
// Modal floats render a backdrop before their content.
func (r *Renderer) renderFloats(ctx *RenderContext, buildCtx BuildContext) {
	if r.floatCollector.Len() == 0 {
		return
	}

	for i := 0; i < len(r.floatCollector.entries); i++ {
		entry := r.floatCollector.entries[i]

		// Record focusable count before building so we can find focusables
		// belonging to this float's subtree.
		focusableCountBefore := r.focusCollector.Len()

		// Wrap modal children in a FocusTrap so Tab/Shift+Tab cycling
		// is constrained to focusables within the modal.
		child := entry.Child
		if entry.BuildChild != nil {
			entry.geometry = r.floatGeometry(entry.Config)
			child = floatChildBuilder{build: entry.BuildChild, geometry: entry.geometry}
		}
		if entry.Config.Modal {
			modalID := fmt.Sprintf("__modal_float_%d", i)
			child = FocusTrap{
				ID:     modalID,
				Active: true,
				Child:  child,
			}
		}

		// Build the float's widget tree to determine its size
		// Use loose constraints - floats size to their content
		constraints := layout.Loose(r.width, r.height)
		floatCtx := buildCtx
		floatCtx.hoverScope = fmt.Sprintf("float:%d/", i)
		if entry.Config.hoverScope != "" {
			floatCtx.hoverScope = entry.Config.hoverScope
		}
		previousFloatCount := r.floatCollector.Len()
		floatTree := BuildRenderTree(child, floatCtx, constraints, r.focusCollector)
		r.floatCollector.nestAfter(i, previousFloatCount)

		floatWidth := floatTree.Layout.Box.MarginBoxWidth()
		floatHeight := floatTree.Layout.Box.MarginBoxHeight()

		// Calculate position based on config
		var x, y int
		if entry.Config.AnchorID != "" {
			// Anchor-based positioning
			anchor := r.widgetRegistry.WidgetByID(entry.Config.AnchorID)
			x, y = calculateAnchorPosition(anchor, entry.Config.Anchor, floatWidth, floatHeight, entry.Config.Offset)
		} else {
			// Absolute positioning
			x, y = calculateAbsolutePosition(entry.Config.Position, r.width, r.height, floatWidth, floatHeight, entry.Config.Offset)
		}

		// Clamp to screen bounds
		x, y = clampToScreen(x, y, floatWidth, floatHeight, r.width, r.height)

		// Store computed position and size for hit testing
		entry.X = x
		entry.Y = y
		entry.Width = floatWidth
		entry.Height = floatHeight
		r.floatCollector.entries[i] = entry

		// Render modal backdrop if needed
		if entry.Config.Modal {
			r.modalCount++
			r.renderModalBackdrop(ctx, entry.Config.BackdropColor)

			// Auto-focus the first focusable inside the modal if focus
			// is not already within it. This ensures modals receive focus
			// when they open without requiring an explicit RequestFocus call.
			// A pending request for a widget inside the modal wins.
			focusedID := r.focusManager.FocusedID()
			alreadyInside := false
			for _, fe := range r.focusCollector.Focusables()[focusableCountBefore:] {
				if fe.ID == focusedID || (pendingFocusID != "" && fe.ID == pendingFocusID) {
					alreadyInside = true
					break
				}
			}
			if !alreadyInside {
				if firstID := r.focusCollector.FirstFocusableIDAfter(focusableCountBefore); firstID != "" {
					pendingFocusID = firstID
				}
			}
		}

		// Render the float at its computed position
		paintFloatShadow(ctx, Rect{X: x, Y: y, Width: floatWidth, Height: floatHeight}, floatShadow(entry.Config))
		r.renderTree(ctx, floatTree, x, y)
	}
}

// renderModalBackdrop renders a semi-transparent backdrop over the entire screen.
func (r *Renderer) renderModalBackdrop(ctx *RenderContext, backdropColor Color) {
	if !backdropColor.IsSet() {
		backdropColor = getTheme().Overlay
	}

	minX, maxX := ctx.clip.X, ctx.clip.X+ctx.clip.Width
	minY, maxY := ctx.clip.Y, ctx.clip.Y+ctx.clip.Height
	for y := max(0, minY); y < min(r.height, maxY); y++ {
		for x := max(0, minX); x < min(r.width, maxX); {
			// Get existing cell to blend with
			existing := ctx.terminal.CellAt(x, y)
			var bgColor Color
			if existing != nil && existing.Style.Bg != nil {
				bgColor = FromANSI(existing.Style.Bg)
			}
			if !bgColor.IsSet() {
				bgColor = Black
			}

			// Blend backdrop color over existing background
			blended := backdropColor.BlendOver(bgColor)

			// Set cell with blended background, preserving content
			content := " "
			width := 1
			if existing != nil && existing.Content != "" {
				content = existing.Content
				width = existing.Width
				if width < 1 {
					width = 1
				}
			}

			cellStyle := uv.Style{Bg: blended.toANSI()}
			// Dim the foreground text by blending it with the backdrop
			if existing != nil && existing.Style.Fg != nil {
				fgColor := FromANSI(existing.Style.Fg)
				if fgColor.IsSet() {
					// Reduce foreground opacity to make it appear dimmed
					dimmedFg := fgColor.WithAlpha(0.3).BlendOver(blended)
					cellStyle.Fg = dimmedFg.toANSI()
				}
			}

			cell := &uv.Cell{Content: content, Width: width, Style: cellStyle}
			ctx.terminal.SetCell(x, y, cell)

			// Advance by cell width to skip continuation cells for wide characters
			x += width
		}
	}
}

// HasFloats returns true if there are any floating widgets.
func (r *Renderer) HasFloats() bool {
	return len(r.retainedFloats) > 0
}

// FloatAt returns the topmost float entry containing the point (x, y).
// Returns nil if no float contains the point.
func (r *Renderer) FloatAt(x, y int) *FloatEntry {
	if i := r.floatIndexAt(x, y); i >= 0 {
		return &r.retainedFloats[i].entry
	}
	return nil
}

// floatIndexAt returns the index of the topmost float containing (x, y), or -1.
func (r *Renderer) floatIndexAt(x, y int) int {
	return r.findFloatIndexAt(x, y, false)
}

// pointerFloatAt returns the topmost float accepting pointer input at (x, y).
func (r *Renderer) pointerFloatAt(x, y int) *FloatEntry {
	if i := r.findFloatIndexAt(x, y, true); i >= 0 {
		return &r.retainedFloats[i].entry
	}
	return nil
}

func (r *Renderer) findFloatIndexAt(x, y int, pointerOnly bool) int {
	// Search back-to-front (topmost floats are last)
	for i := len(r.retainedFloats) - 1; i >= 0; i-- {
		entry := &r.retainedFloats[i].entry
		if pointerOnly && !entry.Config.takesPointer() {
			continue
		}
		if x >= entry.X && x < entry.X+entry.Width &&
			y >= entry.Y && y < entry.Y+entry.Height {
			return i
		}
	}
	return -1
}

// topPointerFloat excludes pass-through overlays from outside-click dismissal.
func (r *Renderer) topPointerFloat() *FloatEntry {
	for i := len(r.retainedFloats) - 1; i >= 0; i-- {
		entry := &r.retainedFloats[i].entry
		if entry.Config.takesPointer() {
			return entry
		}
	}
	return nil
}

// TopFloat returns the topmost (last registered) float entry, or nil if none.
func (r *Renderer) TopFloat() *FloatEntry {
	if len(r.retainedFloats) == 0 {
		return nil
	}
	return &r.retainedFloats[len(r.retainedFloats)-1].entry
}

// HasModalFloat returns true if any float is modal.
func (r *Renderer) HasModalFloat() bool {
	for _, entry := range r.retainedFloats {
		if entry.entry.Config.Modal {
			return true
		}
	}
	return false
}

// ModalCount returns the number of modal floats currently rendered.
func (r *Renderer) ModalCount() int {
	return r.modalCount
}
