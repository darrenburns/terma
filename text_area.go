package terma

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/darrenburns/terma/layout"
	uv "github.com/darrenburns/ultraviolet"
)

// TextAreaState holds the state for a TextArea widget.
// It is the source of truth for text content, cursor position,
// wrapping mode, and insert mode.
type TextAreaState struct {
	Content         AnySignal[[]string] // Grapheme clusters for Unicode safety
	CursorIndex     Signal[int]         // Grapheme index (0 = before first char)
	InsertMode      Signal[bool]        // True when edits are allowed
	WrapMode        Signal[WrapMode]    // WrapNone or WrapSoft/WrapHard
	SelectionAnchor Signal[int]         // -1 = no selection, else anchor grapheme index
	ReadOnly        Signal[bool]        // When true, content cannot be edited but cursor can move

	// SearchQuery highlights every match of the query; "" means no search.
	// Setting it directly only changes the highlights. SetSearch also selects
	// the nearest match.
	SearchQuery         Signal[string]
	SearchCaseSensitive Signal[bool]

	scrollOffsetX        int
	scrollOffsetY        int
	lastWidth            int
	lastGutterWidth      int
	lastHeight           int
	lastFocused          bool
	revealViewportHeight int

	preferredColumn int
	geometry        textAreaGeometry
	revealed        cursorReveal[int] // Where the cursor was last scrolled into view
	revealCursor    func()            // Scrolls the cursor into view; set by the TextArea that shows this state
	search          textAreaSearchCache
	history         textHistory
}

// NewTextAreaState creates a new TextAreaState with optional initial text.
func NewTextAreaState(initial string) *TextAreaState {
	graphemes := splitGraphemes(initial)
	return &TextAreaState{
		Content:             NewAnySignal(graphemes),
		CursorIndex:         NewSignal(len(graphemes)),
		InsertMode:          NewSignal(true),
		WrapMode:            NewSignal(WrapSoft),
		SelectionAnchor:     NewSignal(-1),
		ReadOnly:            NewSignal(false),
		SearchQuery:         NewSignal(""),
		SearchCaseSensitive: NewSignal(false),
		preferredColumn:     -1,
	}
}

// GetText returns the content as a string.
func (s *TextAreaState) GetText() string {
	return joinGraphemes(s.Content.Peek())
}

// SetText replaces the content and clamps the cursor. It loads a new
// document, so it also clears the undo history; use ReplaceText for an edit
// the user can undo.
func (s *TextAreaState) SetText(text string) {
	graphemes := splitGraphemes(text)
	s.Content.Set(graphemes)
	s.clampCursor()
	s.resetPreferredColumn()
	s.history.reset(s.fields())
}

// ReplaceText replaces the content as one undoable step and moves the cursor
// to cursor (a grapheme index, clamped to the new content).
func (s *TextAreaState) ReplaceText(text string, cursor int) {
	graphemes := splitGraphemes(text)
	start, oldEnd, newEnd := diffGraphemes(s.Content.Peek(), graphemes)
	s.edit(start, oldEnd, graphemes[start:newEnd], clampInt(cursor, 0, len(graphemes)), editSingle)
}

// Undo reverts the last undo step, restoring the cursor and selection from
// before it. It returns false when there is nothing to undo.
func (s *TextAreaState) Undo() bool {
	if !s.history.stepBack(s.fields()) {
		return false
	}
	s.updatePreferredColumn()
	return true
}

// Redo reapplies the last undone step. It returns false when there is
// nothing to redo.
func (s *TextAreaState) Redo() bool {
	if !s.history.stepForward(s.fields()) {
		return false
	}
	s.updatePreferredColumn()
	return true
}

// CanUndo reports whether Undo would change the text.
func (s *TextAreaState) CanUndo() bool {
	return s.history.canUndo(s.fields())
}

// CanRedo reports whether Redo would change the text.
func (s *TextAreaState) CanRedo() bool {
	return s.history.canRedo(s.fields())
}

// ClearHistory forgets every undo and redo step.
func (s *TextAreaState) ClearHistory() {
	s.history.reset(s.fields())
}

func (s *TextAreaState) fields() textFields {
	return textFields{content: s.Content, cursor: s.CursorIndex, anchor: s.SelectionAnchor}
}

func (s *TextAreaState) edit(start, end int, inserted []string, cursorAfter int, kind editKind) {
	s.history.edit(s.fields(), start, end, inserted, textCaret{cursor: cursorAfter, anchor: -1}, kind)
	s.updatePreferredColumn()
}

// replaceSelection replaces the selection, or inserts at the cursor when
// there is none.
func (s *TextAreaState) replaceSelection(text string, kind editKind) {
	start, end := s.GetSelectionBounds()
	if start < 0 {
		start = s.CursorIndex.Peek()
		end = start
	}
	inserted := splitGraphemes(text)
	s.edit(start, end, inserted, start+len(inserted), kind)
}

// Insert inserts text at the cursor position and advances the cursor.
func (s *TextAreaState) Insert(text string) {
	if text == "" {
		return
	}
	cursor := s.CursorIndex.Peek()
	inserted := splitGraphemes(text)
	s.edit(cursor, cursor, inserted, cursor+len(inserted), editSingle)
}

// InsertNewline inserts a newline at the cursor position.
func (s *TextAreaState) InsertNewline() {
	s.Insert("\n")
}

// DeleteBackward deletes the grapheme before the cursor.
func (s *TextAreaState) DeleteBackward() {
	cursor := s.CursorIndex.Peek()
	if cursor <= 0 {
		return
	}
	s.edit(cursor-1, cursor, nil, cursor-1, editDeleteBackward)
}

// DeleteForward deletes the grapheme at the cursor.
func (s *TextAreaState) DeleteForward() {
	cursor := s.CursorIndex.Peek()
	if cursor >= len(s.Content.Peek()) {
		return
	}
	s.edit(cursor, cursor+1, nil, cursor, editDeleteForward)
}

// DeleteToBeginning deletes from cursor to beginning of line.
func (s *TextAreaState) DeleteToBeginning() {
	cursor := s.CursorIndex.Peek()
	start, _ := lineBoundsForIndex(s.Content.Peek(), cursor)
	if cursor <= start {
		return
	}
	s.edit(start, cursor, nil, start, editSingle)
}

// DeleteToEnd deletes from cursor to end of line.
func (s *TextAreaState) DeleteToEnd() {
	cursor := s.CursorIndex.Peek()
	_, end := lineBoundsForIndex(s.Content.Peek(), cursor)
	if cursor >= end {
		return
	}
	s.edit(cursor, end, nil, cursor, editSingle)
}

// DeleteWordBackward deletes the word before the cursor.
func (s *TextAreaState) DeleteWordBackward() {
	cursor := s.CursorIndex.Peek()
	if cursor <= 0 {
		return
	}
	graphemes := s.Content.Peek()

	newCursor := cursor
	for newCursor > 0 && !isWordChar(graphemes[newCursor-1]) {
		newCursor--
	}
	for newCursor > 0 && isWordChar(graphemes[newCursor-1]) {
		newCursor--
	}

	s.edit(newCursor, cursor, nil, newCursor, editSingle)
}

// CursorLeft moves the cursor left by one grapheme.
func (s *TextAreaState) CursorLeft() {
	s.CursorIndex.Update(func(cursor int) int {
		if cursor > 0 {
			return cursor - 1
		}
		return cursor
	})
	s.updatePreferredColumn()
}

// CursorRight moves the cursor right by one grapheme.
func (s *TextAreaState) CursorRight() {
	graphemes := s.Content.Peek()
	s.CursorIndex.Update(func(cursor int) int {
		if cursor < len(graphemes) {
			return cursor + 1
		}
		return cursor
	})
	s.updatePreferredColumn()
}

// CursorHome moves the cursor to the start of the current line.
func (s *TextAreaState) CursorHome() {
	start, _ := lineBoundsForIndex(s.Content.Peek(), s.CursorIndex.Peek())
	s.CursorIndex.Set(start)
	s.updatePreferredColumn()
}

// CursorEnd moves the cursor to the end of the current line.
func (s *TextAreaState) CursorEnd() {
	_, end := lineBoundsForIndex(s.Content.Peek(), s.CursorIndex.Peek())
	s.CursorIndex.Set(end)
	s.updatePreferredColumn()
}

// CursorWordLeft moves the cursor to the previous word boundary.
func (s *TextAreaState) CursorWordLeft() {
	cursor := s.CursorIndex.Peek()
	if cursor <= 0 {
		return
	}
	graphemes := s.Content.Peek()

	newCursor := cursor
	for newCursor > 0 && !isWordChar(graphemes[newCursor-1]) {
		newCursor--
	}
	for newCursor > 0 && isWordChar(graphemes[newCursor-1]) {
		newCursor--
	}

	s.CursorIndex.Set(newCursor)
	s.updatePreferredColumn()
}

// CursorWordRight moves the cursor to the next word boundary.
func (s *TextAreaState) CursorWordRight() {
	graphemes := s.Content.Peek()
	cursor := s.CursorIndex.Peek()
	if cursor >= len(graphemes) {
		return
	}

	newCursor := cursor
	for newCursor < len(graphemes) && isWordChar(graphemes[newCursor]) {
		newCursor++
	}
	for newCursor < len(graphemes) && !isWordChar(graphemes[newCursor]) {
		newCursor++
	}

	s.CursorIndex.Set(newCursor)
	s.updatePreferredColumn()
}

// CursorUp moves the cursor up by one display line.
func (s *TextAreaState) CursorUp() {
	s.cursorVerticalMove(-1)
}

// CursorDown moves the cursor down by one display line.
func (s *TextAreaState) CursorDown() {
	s.cursorVerticalMove(1)
}

// CursorUpBy moves the cursor up by the given number of display lines.
func (s *TextAreaState) CursorUpBy(lines int) {
	s.cursorVerticalMove(-lines)
}

// CursorDownBy moves the cursor down by the given number of display lines.
func (s *TextAreaState) CursorDownBy(lines int) {
	s.cursorVerticalMove(lines)
}

// ToggleWrap toggles between WrapNone and WrapSoft.
func (s *TextAreaState) ToggleWrap() {
	if s.WrapMode.Peek() == WrapNone {
		s.WrapMode.Set(WrapSoft)
	} else {
		s.WrapMode.Set(WrapNone)
	}
	s.resetPreferredColumn()
}

// HasSelection returns true if there is an active selection.
func (s *TextAreaState) HasSelection() bool {
	anchor := s.SelectionAnchor.Peek()
	return anchor >= 0 && anchor != s.CursorIndex.Peek()
}

// GetSelectionBounds returns the normalized selection bounds (start, end).
// Returns (-1, -1) if there is no selection.
func (s *TextAreaState) GetSelectionBounds() (start, end int) {
	return selectionBounds(s.SelectionAnchor.Peek(), s.CursorIndex.Peek(), len(s.Content.Peek()))
}

func selectionBounds(anchor, cursor, n int) (start, end int) {
	if anchor < 0 || anchor == cursor {
		return -1, -1
	}

	// Clamp to content length to handle external content modifications
	if anchor > n {
		anchor = n
	}
	if cursor > n {
		cursor = n
	}

	// After clamping, check if still valid
	if anchor == cursor {
		return -1, -1
	}

	if anchor < cursor {
		return anchor, cursor
	}
	return cursor, anchor
}

// GetSelectedText returns the selected text as a string.
// Returns empty string if there is no selection.
func (s *TextAreaState) GetSelectedText() string {
	start, end := s.GetSelectionBounds()
	if start < 0 {
		return ""
	}
	graphemes := s.Content.Peek()
	return joinGraphemes(graphemes[start:end])
}

// ClearSelection clears the selection anchor.
func (s *TextAreaState) ClearSelection() {
	s.SelectionAnchor.Set(-1)
}

// SetSelectionAnchor sets the selection anchor to the given index.
func (s *TextAreaState) SetSelectionAnchor(index int) {
	s.SelectionAnchor.Set(index)
}

// SelectAll selects all text (anchor=0, cursor=len).
func (s *TextAreaState) SelectAll() {
	graphemes := s.Content.Peek()
	s.SelectionAnchor.Set(0)
	s.CursorIndex.Set(len(graphemes))
	s.updatePreferredColumn()
}

// SelectWord selects the word at the given grapheme index.
func (s *TextAreaState) SelectWord(index int) {
	graphemes := s.Content.Peek()
	if len(graphemes) == 0 {
		return
	}
	if index < 0 {
		index = 0
	}
	if index >= len(graphemes) {
		index = len(graphemes) - 1
	}

	// Find word boundaries
	start := index
	end := index

	// If at a non-word char, select consecutive non-word chars
	if !isWordChar(graphemes[index]) {
		for start > 0 && !isWordChar(graphemes[start-1]) {
			start--
		}
		for end < len(graphemes) && !isWordChar(graphemes[end]) {
			end++
		}
	} else {
		// Select word characters
		for start > 0 && isWordChar(graphemes[start-1]) {
			start--
		}
		for end < len(graphemes) && isWordChar(graphemes[end]) {
			end++
		}
	}

	s.SelectionAnchor.Set(start)
	s.CursorIndex.Set(end)
	s.updatePreferredColumn()
}

// SelectLine selects the line at the given grapheme index.
func (s *TextAreaState) SelectLine(index int) {
	graphemes := s.Content.Peek()
	start, end := lineBoundsForIndex(graphemes, index)
	// Include the newline if present
	if end < len(graphemes) && graphemes[end] == "\n" {
		end++
	}
	s.SelectionAnchor.Set(start)
	s.CursorIndex.Set(end)
	s.updatePreferredColumn()
}

// DeleteSelection deletes the selected text.
// Returns true if selection was deleted, false if there was no selection.
func (s *TextAreaState) DeleteSelection() bool {
	start, end := s.GetSelectionBounds()
	if start < 0 {
		return false
	}
	s.edit(start, end, nil, start, editSingle)
	return true
}

// ReplaceSelection replaces any selected text with the given text, as one
// undoable step.
func (s *TextAreaState) ReplaceSelection(text string) {
	s.replaceSelection(text, editSingle)
}

func (s *TextAreaState) cursorVerticalMove(delta int) {
	graphemes, revision := s.Content.peekWithRevision()
	if len(graphemes) == 0 {
		return
	}
	contentWidth := reservedContentWidth(s.lastWidth - s.lastGutterWidth)
	layout := s.layoutFor(graphemes, revision, s.WrapMode.Peek(), contentWidth, s.CursorIndex.Peek())
	if len(layout.lines) == 0 {
		return
	}
	targetLine := clampInt(layout.cursorLine+delta, 0, len(layout.lines)-1)
	targetCol := s.preferredColumn
	if targetCol < 0 {
		targetCol = layout.cursorCol
	}
	newCursor := cursorIndexForLineColumn(layout.lines, graphemes, targetLine, targetCol)
	s.CursorIndex.Set(newCursor)
	s.preferredColumn = targetCol
}

func (s *TextAreaState) updatePreferredColumn() {
	graphemes, revision := s.Content.peekWithRevision()
	contentWidth := reservedContentWidth(s.lastWidth - s.lastGutterWidth)
	layout := s.layoutFor(graphemes, revision, s.WrapMode.Peek(), contentWidth, s.CursorIndex.Peek())
	s.preferredColumn = layout.cursorCol
}

func (s *TextAreaState) resetPreferredColumn() {
	s.preferredColumn = -1
}

// SetCursorFromLocalPosition moves the cursor to the given local position within the text viewport.
// It accounts for scroll offset internally. contentWidth is the width available for text
// content (excluding the line-number gutter and scrollbar space).
func (s *TextAreaState) SetCursorFromLocalPosition(localX, localY int, contentWidth int) {
	displayLine := localY + s.scrollOffsetY
	displayCol := localX + s.scrollOffsetX

	graphemes, revision := s.Content.peekWithRevision()
	wrapMode := s.WrapMode.Peek()
	layout := s.layoutFor(graphemes, revision, wrapMode, contentWidth, s.CursorIndex.Peek())
	newIdx := cursorIndexForLineColumn(layout.lines, graphemes, displayLine, displayCol)
	s.CursorIndex.Set(newIdx)
	s.updatePreferredColumn()
}

func (s *TextAreaState) clampCursor() {
	graphemes := s.Content.Peek()
	cursor := s.CursorIndex.Peek()
	if cursor < 0 {
		s.CursorIndex.Set(0)
	} else if cursor > len(graphemes) {
		s.CursorIndex.Set(len(graphemes))
	}
}

// CursorScreenPosition returns the screen offset of the cursor relative to the
// widget's top-left corner. Used for positioning popups (like autocomplete) at
// the cursor location.
func (s *TextAreaState) CursorScreenPosition(widgetX, widgetY int) (screenX, screenY int) {
	contentWidth := reservedContentWidth(s.lastWidth - s.lastGutterWidth)
	graphemes, revision := s.Content.peekWithRevision()
	layout := s.layoutFor(graphemes, revision, s.WrapMode.Peek(), contentWidth, s.CursorIndex.Peek())
	return widgetX + s.lastGutterWidth + layout.cursorCol - s.scrollOffsetX, widgetY + layout.cursorLine - s.scrollOffsetY
}

// CursorPosition locates the hidden IME cursor. Render draws the text cursor.
func (t TextArea) CursorPosition() (x, y int, visible bool) {
	border := t.Style.Border.Width()
	x, y = border+t.Style.Padding.Left, border+t.Style.Padding.Top
	// Empty content paints the cursor after the gutter, even if scroll offsets
	// remain from the previous content.
	if t.State != nil && len(t.State.Content.Peek()) > 0 {
		x, y = t.State.CursorScreenPosition(x, y)
	} else if t.State != nil {
		x += t.State.lastGutterWidth
	}
	return x, y, false
}

type textAreaLine struct {
	start int
	end   int
	width int
}

type textAreaLayout struct {
	lines      []textAreaLine
	cursorLine int
	cursorCol  int
	maxWidth   int
}

// textAreaGeometry caches content geometry independently of the cursor and
// selection. Content's mutation revision also detects in-place slice edits
// published through the public Content.Set and Content.Update methods.
type textAreaGeometry struct {
	core            *anySignalCore[[]string]
	revision        uint64
	width           int
	wrap            WrapMode
	columns         []int // cumulative grapheme widths; newlines contribute zero
	lineStarts      []int // grapheme indices of newline-delimited lines, including empty lines
	joinedText      string
	joinedTextValid bool
	layout          textAreaLayout
	measured        [3]textAreaMeasuredLayout
	nextMeasured    int
}

type textAreaMeasuredLayout struct {
	width  int
	wrap   WrapMode
	layout textAreaLayout
}

func (s *TextAreaState) contentGeometry(graphemes []string, revision uint64) *textAreaGeometry {
	cache := &s.geometry
	contentChanged := cache.core != s.Content.core || cache.revision != revision || cache.columns == nil
	if contentChanged {
		cache.layout = textAreaLayout{}
		cache.measured = [3]textAreaMeasuredLayout{}
		cache.nextMeasured = 0
		cache.joinedText = ""
		cache.joinedTextValid = false
		cache.core = s.Content.core
		cache.revision = revision
		if cap(cache.columns) < len(graphemes)+1 {
			cache.columns = make([]int, len(graphemes)+1)
		} else {
			cache.columns = cache.columns[:len(graphemes)+1]
			cache.columns[0] = 0
		}
		cache.lineStarts = append(cache.lineStarts[:0], 0)
		for i, grapheme := range graphemes {
			cache.columns[i+1] = cache.columns[i]
			if grapheme != "\n" {
				cache.columns[i+1] += graphemeWidth(grapheme)
			} else {
				cache.lineStarts = append(cache.lineStarts, i+1)
			}
		}
	}
	return cache
}

func (s *TextAreaState) joinedText(graphemes []string, revision uint64) string {
	cache := s.contentGeometry(graphemes, revision)
	if !cache.joinedTextValid {
		cache.joinedText = joinGraphemes(graphemes)
		cache.joinedTextValid = true
	}
	return cache.joinedText
}

func (s *TextAreaState) layoutFor(graphemes []string, revision uint64, wrap WrapMode, width, cursor int) textAreaLayout {
	cache := s.contentGeometry(graphemes, revision)
	if cache.layout.lines == nil || cache.width != width || cache.wrap != wrap {
		cache.width = width
		cache.wrap = wrap
		cache.layout = textAreaLayout{}
		for _, measured := range cache.measured {
			if measured.width == width && measured.wrap == wrap && measured.layout.lines != nil {
				cache.layout = measured.layout
				break
			}
		}
		if cache.layout.lines == nil {
			cache.layout = buildTextAreaLayoutWithColumns(graphemes, cache.columns, wrap, width, -1)
			// Scrollable probes full, scrollbar-reserved and intrinsic widths.
			cache.measured[cache.nextMeasured] = textAreaMeasuredLayout{width, wrap, cache.layout}
			cache.nextMeasured = (cache.nextMeasured + 1) % len(cache.measured)
		}
	}
	layout := cache.layout
	if cursor >= 0 && cursor <= len(graphemes) {
		// A wrap boundary belongs to the following display line, while a
		// newline belongs to the end of the previous line.
		line := sort.Search(len(layout.lines), func(i int) bool { return layout.lines[i].start > cursor }) - 1
		layout.cursorLine = line
		layout.cursorCol = cache.columns[cursor] - cache.columns[layout.lines[line].start]
	}
	return layout
}

func buildTextAreaLayout(graphemes []string, wrap WrapMode, maxWidth, cursorIdx int) textAreaLayout {
	return buildTextAreaLayoutWithColumns(graphemes, nil, wrap, maxWidth, cursorIdx)
}

func buildTextAreaLayoutWithColumns(graphemes []string, columns []int, wrap WrapMode, maxWidth, cursorIdx int) textAreaLayout {
	widthAt := func(index int) int {
		if columns != nil {
			return columns[index+1] - columns[index]
		}
		return graphemeWidth(graphemes[index])
	}
	if maxWidth <= 0 || wrap == WrapNone {
		wrap = WrapNone
	}

	lines := make([]textAreaLine, 0)
	lineStart := 0
	lineWidth := 0
	lineIndex := 0
	cursorLine := 0
	cursorCol := 0
	maxLineWidth := 0

	// Track the last space position for soft wrapping
	lastSpaceIdx := -1
	lastSpaceWidth := 0

	flushLine := func(end int) {
		lines = append(lines, textAreaLine{start: lineStart, end: end, width: lineWidth})
		if lineWidth > maxLineWidth {
			maxLineWidth = lineWidth
		}
	}

	for i, g := range graphemes {
		if cursorIdx == i {
			cursorLine = lineIndex
			cursorCol = lineWidth
		}

		if g == "\n" {
			flushLine(i)
			lineStart = i + 1
			lineWidth = 0
			lineIndex++
			lastSpaceIdx = -1
			lastSpaceWidth = 0
			continue
		}

		// Track space positions for soft wrapping
		if g == " " {
			lastSpaceIdx = i
			lastSpaceWidth = lineWidth
		}

		gWidth := widthAt(i)
		if wrap != WrapNone && lineWidth+gWidth > maxWidth && lineWidth > 0 {
			// For soft wrap, try to break at the last space
			if wrap == WrapSoft && lastSpaceIdx > lineStart {
				// Break after the space
				breakAt := lastSpaceIdx + 1
				breakWidth := lastSpaceWidth + 1 // Include the space width

				// Flush line up to and including the space
				lines = append(lines, textAreaLine{start: lineStart, end: breakAt, width: breakWidth})
				if breakWidth > maxLineWidth {
					maxLineWidth = breakWidth
				}

				// Recalculate width from break point to current position
				lineStart = breakAt
				lineWidth = 0
				for j := breakAt; j < i; j++ {
					lineWidth += widthAt(j)
				}
				lineIndex++

				// Update cursor position if it was in the wrapped portion
				if cursorIdx > lastSpaceIdx && cursorIdx <= i {
					cursorLine = lineIndex
					cursorCol = 0
					for j := breakAt; j < cursorIdx; j++ {
						cursorCol += widthAt(j)
					}
				}

				lastSpaceIdx = -1
				lastSpaceWidth = 0

				// When the current grapheme is the break-space, it already belongs to
				// the previous line. Avoid counting it again on the new line.
				if i == breakAt-1 {
					if cursorIdx == breakAt {
						cursorLine = lineIndex
						cursorCol = 0
					}
					continue
				}
			} else {
				// Hard wrap at current position
				flushLine(i)
				lineStart = i
				lineWidth = 0
				lineIndex++
				if cursorIdx == i {
					cursorLine = lineIndex
					cursorCol = 0
				}
				lastSpaceIdx = -1
				lastSpaceWidth = 0
			}
		}

		lineWidth += gWidth
		if cursorIdx == i+1 {
			cursorLine = lineIndex
			cursorCol = lineWidth
		}
	}

	if cursorIdx == len(graphemes) {
		cursorLine = lineIndex
		cursorCol = lineWidth
	}

	flushLine(len(graphemes))

	if len(lines) == 0 {
		lines = append(lines, textAreaLine{start: 0, end: 0, width: 0})
	}

	return textAreaLayout{
		lines:      lines,
		cursorLine: cursorLine,
		cursorCol:  cursorCol,
		maxWidth:   maxLineWidth,
	}
}

func cursorIndexForLineColumn(lines []textAreaLine, graphemes []string, lineIdx, column int) int {
	if len(lines) == 0 {
		return 0
	}
	if lineIdx < 0 {
		lineIdx = 0
	} else if lineIdx >= len(lines) {
		lineIdx = len(lines) - 1
	}
	line := lines[lineIdx]
	if column <= 0 {
		return line.start
	}
	displayX := 0
	for i := line.start; i < line.end; i++ {
		gWidth := graphemeWidth(graphemes[i])
		if displayX+gWidth > column {
			return i
		}
		displayX += gWidth
	}
	return line.end
}

func lineBoundsForIndex(graphemes []string, cursorIdx int) (start, end int) {
	if cursorIdx < 0 {
		cursorIdx = 0
	}
	if cursorIdx > len(graphemes) {
		cursorIdx = len(graphemes)
	}
	start = cursorIdx
	for start > 0 && graphemes[start-1] != "\n" {
		start--
	}
	end = cursorIdx
	for end < len(graphemes) && graphemes[end] != "\n" {
		end++
	}
	return start, end
}

func maxLineWidth(graphemes []string) int {
	maxWidth := 0
	current := 0
	for _, g := range graphemes {
		if g == "\n" {
			maxWidth = max(maxWidth, current)
			current = 0
			continue
		}
		current += graphemeWidth(g)
	}
	maxWidth = max(maxWidth, current)
	return maxWidth
}

func maxLineWidthString(text string) int {
	lines := strings.Split(text, "\n")
	maxWidth := 0
	for _, line := range lines {
		maxWidth = max(maxWidth, ansi.StringWidth(line))
	}
	return maxWidth
}

func wrapLineCount(text string, width int, wrap WrapMode) int {
	if text == "" {
		return 1
	}
	lines := wrapText(text, width, wrap)
	if len(lines) == 0 {
		return 1
	}
	return len(lines)
}

func reservedContentWidth(viewportWidth int) int {
	if viewportWidth <= 1 {
		return viewportWidth
	}
	return viewportWidth - 1
}

// TextAreaEdit describes a replacement of [Start, End) in the current document.
// All positions are grapheme indexes, not byte or rune offsets. Cursor and
// SelectionAnchor refer to the document AFTER replacement; -1 means no anchor.
// BeforeInput receives the default edit and may return a modified copy.
type TextAreaEdit struct {
	Start, End      int
	Text            string
	Cursor          int
	SelectionAnchor int
}

// TextArea is a multi-line focusable text entry widget.
type TextArea struct {
	ID             string          // Optional unique identifier
	DisableFocus   bool            // If true, prevent keyboard focus
	State          *TextAreaState  // Required - holds text and cursor position
	Placeholder    string          // Text shown when empty
	Highlighter    Highlighter     // Optional: dynamic text highlighting
	LineHighlights []LineHighlight // Optional: line-based background highlights
	Width          Dimension       // Deprecated: use Style.Width
	Height         Dimension       // Deprecated: use Style.Height
	Style          Style           // Optional styling

	// ShowLineNumbers adds a fixed left gutter with 1-based, newline-delimited
	// line numbers. Wrapped continuation rows are blank. The gutter stays put
	// when unwrapped text scrolls horizontally.
	ShowLineNumbers bool
	// LineNumberStyle overrides the gutter's muted foreground and editor background.
	LineNumberStyle SpanStyle

	// SearchMatchStyle styles matches of State.SearchQuery. Zero uses a
	// theme-derived default.
	SearchMatchStyle SpanStyle
	// SearchCurrentMatchStyle styles the match the selection covers, over the
	// selection. Zero uses a theme-derived default.
	SearchCurrentMatchStyle SpanStyle

	RequireInsertMode bool              // If true, require entering insert mode to edit
	ScrollState       *ScrollState      // Optional state for scroll-into-view
	OnChange          func(text string) // Callback when text changes
	OnSubmit          func(text string) // Callback when submit key is pressed
	// BeforeInput transforms typed text and Enter before insertion, after the
	// read-only/insert-mode checks. It does not run for paste, deletion, undo,
	// redo, or programmatic edits. Read context from State without mutating it.
	// Returning the edit unchanged preserves normal typing/undo grouping.
	// A changed edit is one undo step, including its final cursor and selection.
	// A text-preserving edit only moves the caret, without history or OnChange.
	// Ranges and caret positions are clamped to the document bounds.
	BeforeInput func(TextAreaEdit) TextAreaEdit
	// OnPaste is called with pasted text (line endings normalized to "\n")
	// before it is inserted. Return true to consume the paste and skip
	// inserting it.
	OnPaste       func(text string) bool
	Click         func(MouseEvent) // Optional click callback
	MouseDown     func(MouseEvent) // Optional mouse down callback
	MouseUp       func(MouseEvent) // Optional mouse up callback
	Hover         func(HoverEvent) // Optional hover callback
	Blur          func()           // Optional blur callback
	ExtraKeybinds []Keybind        // Optional additional keybinds (checked before defaults)
	// UndoKeys and RedoKeys undo and redo edits. Nil uses DefaultUndoKeys and
	// DefaultRedoKeys; an empty slice turns the binding off.
	UndoKeys []string
	RedoKeys []string
}

// WidgetID returns the text area's unique identifier.
func (t TextArea) WidgetID() string {
	return t.ID
}

// IsFocusable returns true, indicating this widget can receive keyboard focus.
func (t TextArea) IsFocusable() bool {
	return !t.DisableFocus
}

// CapturesKey returns true if this key would be captured by the text area
// (i.e., typed as text rather than bubbling to ancestors). This is true for
// printable characters without modifiers when in insert mode, and for the undo
// and redo keys, so ctrl+z undoes instead of suspending the app.
func (t TextArea) CapturesKey(key string) bool {
	if !t.canInsert() {
		return false
	}
	if slices.Contains(undoKeysOr(t.UndoKeys), key) || slices.Contains(redoKeysOr(t.RedoKeys), key) {
		return true
	}
	if key == "space" { // How a key event names " ".
		return true
	}
	if strings.Contains(key, "+") {
		return false
	}
	runes := []rune(key)
	if len(runes) == 1 && unicode.IsPrint(runes[0]) {
		return true
	}
	return false
}

// Keybinds returns the declarative keybindings for this text area.
// ExtraKeybinds are checked first, allowing custom behavior to override defaults.
func (t TextArea) Keybinds() []Keybind {
	if t.State == nil {
		return nil
	}

	keybinds := []Keybind{
		// Cursor movement (clears selection)
		{Key: "left", Action: t.cursorLeft, Hidden: true},
		{Key: "right", Action: t.cursorRight, Hidden: true},
		{Key: "up", Action: t.cursorUp, Hidden: true},
		{Key: "down", Action: t.cursorDown, Hidden: true},
		{Key: "home", Action: t.cursorHome, Hidden: true},
		{Key: "end", Action: t.cursorEnd, Hidden: true},
		{Key: "ctrl+e", Action: t.cursorEnd, Hidden: true},
		{Key: "ctrl+left", Action: t.cursorWordLeft, Hidden: true},
		{Key: "alt+b", Action: t.cursorWordLeft, Hidden: true},
		{Key: "ctrl+right", Action: t.cursorWordRight, Hidden: true},
		{Key: "alt+f", Action: t.cursorWordRight, Hidden: true},
		{Key: "pgup", Action: t.cursorPageUp, Hidden: true},
		{Key: "pgdown", Action: t.cursorPageDown, Hidden: true},

		// Selection movement (extends selection)
		{Key: "shift+left", Action: t.selectLeft, Hidden: true},
		{Key: "shift+right", Action: t.selectRight, Hidden: true},
		{Key: "shift+up", Action: t.selectUp, Hidden: true},
		{Key: "shift+down", Action: t.selectDown, Hidden: true},
		{Key: "shift+home", Action: t.selectHome, Hidden: true},
		{Key: "shift+end", Action: t.selectEnd, Hidden: true},
		{Key: "ctrl+shift+left", Action: t.selectWordLeft, Hidden: true},
		{Key: "ctrl+shift+right", Action: t.selectWordRight, Hidden: true},
		{Key: "shift+pgup", Action: t.selectPageUp, Hidden: true},
		{Key: "shift+pgdown", Action: t.selectPageDown, Hidden: true},

		// Select all
		{Key: "ctrl+a", Action: t.selectAll, Hidden: true},
	}

	if t.RequireInsertMode {
		if t.State.InsertMode.Peek() {
			keybinds = append(keybinds, Keybind{Key: "escape", Name: "Normal", Action: t.exitInsertMode})
		} else {
			keybinds = append(keybinds,
				Keybind{Key: "i", Name: "Insert", Action: t.enterInsertMode},
				Keybind{Key: "enter", Name: "Insert", Action: t.enterInsertMode},
			)
		}
	}

	if t.canInsert() {
		keybinds = append(keybinds,
			Keybind{Key: "enter", Name: "Newline", Action: t.insertNewline},
			Keybind{Key: "backspace", Action: t.deleteBackward, Hidden: true},
			Keybind{Key: "delete", Action: t.deleteForward, Hidden: true},
			Keybind{Key: "ctrl+d", Action: t.deleteForward, Hidden: true},
			Keybind{Key: "ctrl+u", Action: t.deleteToBeginning, Hidden: true},
			Keybind{Key: "ctrl+k", Action: t.deleteToEnd, Hidden: true},
			Keybind{Key: "ctrl+w", Action: t.deleteWordBackward, Hidden: true},
			Keybind{Key: "alt+backspace", Action: t.deleteWordBackward, Hidden: true},
		)
	}

	if t.OnSubmit != nil {
		keybinds = append(keybinds, Keybind{Key: "ctrl+enter", Name: "Submit", Action: t.submit})
	}

	if t.canInsert() {
		// Ahead of the defaults, so a configured key such as ctrl+u wins.
		keybinds = append(historyKeybinds(t.UndoKeys, t.RedoKeys, t.undo, t.redo), keybinds...)
	}

	if len(t.ExtraKeybinds) > 0 {
		return append(t.ExtraKeybinds, keybinds...)
	}
	return keybinds
}

// Keybind action methods

func (t TextArea) submit() {
	if t.OnSubmit != nil && t.State != nil {
		t.OnSubmit(t.State.GetText())
	}
}

func (t TextArea) enterInsertMode() {
	if t.State != nil {
		t.State.InsertMode.Set(true)
	}
}

func (t TextArea) exitInsertMode() {
	if t.State != nil {
		t.State.InsertMode.Set(false)
	}
}

func (t TextArea) insertNewline() {
	t.inputText("\n")
}

func (t TextArea) undo() {
	if t.State != nil && t.State.Undo() {
		t.notifyChange()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) redo() {
	if t.State != nil && t.State.Redo() {
		t.notifyChange()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) cursorLeft() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorLeft()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) cursorRight() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorRight()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) cursorUp() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorUp()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) cursorDown() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorDown()
		t.scrollCursorIntoView()
	}
}

// pageLines is how far a page key moves the cursor: a screen less one line,
// so the line at the edge stays in view. Inside a Scrollable the text area is
// as tall as its text, so the screen is the scroll viewport.
func (t TextArea) pageLines() int {
	height := t.State.lastHeight
	if t.ScrollState != nil && t.ScrollState.viewportHeight > 0 {
		height = min(height, t.ScrollState.viewportHeight)
	}
	return max(1, height-1)
}

func (t TextArea) cursorPageUp() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorUpBy(t.pageLines())
		t.glideCursorIntoView()
	}
}

func (t TextArea) cursorPageDown() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorDownBy(t.pageLines())
		t.glideCursorIntoView()
	}
}

func (t TextArea) cursorHome() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorHome()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) cursorEnd() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorEnd()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) cursorWordLeft() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorWordLeft()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) cursorWordRight() {
	if t.State != nil {
		t.State.ClearSelection()
		t.State.CursorWordRight()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) deleteBackward() {
	if t.State != nil {
		if !t.State.DeleteSelection() {
			t.State.DeleteBackward()
		}
		t.notifyChange()
	}
}

func (t TextArea) deleteForward() {
	if t.State != nil {
		if !t.State.DeleteSelection() {
			t.State.DeleteForward()
		}
		t.notifyChange()
	}
}

func (t TextArea) deleteToBeginning() {
	if t.State != nil {
		if !t.State.DeleteSelection() {
			t.State.DeleteToBeginning()
		}
		t.notifyChange()
	}
}

func (t TextArea) deleteToEnd() {
	if t.State != nil {
		if !t.State.DeleteSelection() {
			t.State.DeleteToEnd()
		}
		t.notifyChange()
	}
}

func (t TextArea) deleteWordBackward() {
	if t.State != nil {
		if !t.State.DeleteSelection() {
			t.State.DeleteWordBackward()
		}
		t.notifyChange()
	}
}

// ensureAnchor sets the selection anchor to the current cursor position if not already set.
func (t TextArea) ensureAnchor() {
	if t.State != nil && t.State.SelectionAnchor.Peek() < 0 {
		t.State.SetSelectionAnchor(t.State.CursorIndex.Peek())
	}
}

// Selection action methods

func (t TextArea) selectLeft() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorLeft()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) selectRight() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorRight()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) selectUp() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorUp()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) selectDown() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorDown()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) selectPageUp() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorUpBy(t.pageLines())
		t.glideCursorIntoView()
	}
}

func (t TextArea) selectPageDown() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorDownBy(t.pageLines())
		t.glideCursorIntoView()
	}
}

func (t TextArea) selectHome() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorHome()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) selectEnd() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorEnd()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) selectWordLeft() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorWordLeft()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) selectWordRight() {
	if t.State != nil {
		t.ensureAnchor()
		t.State.CursorWordRight()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) selectAll() {
	if t.State != nil {
		t.State.SelectAll()
		t.scrollCursorIntoView()
	}
}

func (t TextArea) notifyChange() {
	if t.OnChange != nil && t.State != nil {
		t.OnChange(t.State.GetText())
	}
}

func (t TextArea) canInsert() bool {
	if t.State == nil {
		return false
	}
	// Read-only mode prevents all editing
	if t.State.ReadOnly.Peek() {
		return false
	}
	if !t.RequireInsertMode {
		return true
	}
	return t.State.InsertMode.Peek()
}

// OnKey handles printable character input not covered by Keybinds().
func (t TextArea) OnKey(event KeyEvent) bool {
	text := event.Text()
	return text != "" && t.inputText(text)
}

func (t TextArea) inputText(text string) bool {
	if !t.canInsert() {
		return false
	}
	s := t.State
	if t.BeforeInput != nil {
		start, end := s.GetSelectionBounds()
		if start < 0 {
			start, end = s.CursorIndex.Peek(), s.CursorIndex.Peek()
		}
		proposed := TextAreaEdit{Start: start, End: end, Text: text,
			Cursor: start + len(splitGraphemes(text)), SelectionAnchor: -1}
		if edit := t.BeforeInput(proposed); edit != proposed {
			content := s.Content.Peek()
			start = clampInt(edit.Start, 0, len(content))
			end = clampInt(edit.End, start, len(content))
			inserted := splitGraphemes(edit.Text)
			n := len(content) - (end - start) + len(inserted)
			after := textCaret{cursor: clampInt(edit.Cursor, 0, n), anchor: clampInt(edit.SelectionAnchor, -1, n)}
			if slices.Equal(content[start:end], inserted) {
				s.fields().setCaret(after)
			} else {
				s.history.edit(s.fields(), start, end, inserted, after, editSingle)
				t.notifyChange()
			}
			s.updatePreferredColumn()
			t.scrollCursorIntoView()
			return true
		}
	}
	s.replaceSelection(text, editTyping)
	t.notifyChange()
	return true
}

// HandlePaste inserts pasted text at the cursor as a single edit, replacing
// any selection, newlines included. It is one undo step. OnPaste sees it first and can consume it.
// Tabs become four spaces. Implements the PasteHandler interface.
func (t TextArea) HandlePaste(text string) bool {
	if t.State == nil {
		return false
	}
	text = normalizePastedText(text)
	if t.OnPaste != nil && t.OnPaste(text) {
		return true
	}
	if !t.canInsert() {
		return false
	}
	text = strings.ReplaceAll(text, "\t", "    ")
	t.State.ReplaceSelection(text)
	t.notifyChange()
	return true
}

// Build returns self since TextArea is a leaf widget with custom rendering.
func (t TextArea) Build(ctx BuildContext) Widget {
	if t.State != nil {
		// Let search jumps made through the state (for example from a
		// button) scroll the cursor into view in this text area.
		t.State.revealCursor = t.scrollCursorIntoView
	}
	return t
}

// BuildLayoutNode builds a layout node for this TextArea widget.
// Implements the LayoutNodeBuilder interface so Scrollable can measure it.
func (t TextArea) BuildLayoutNode(ctx BuildContext) layout.LayoutNode {
	style := t.Style

	padding := toLayoutEdgeInsets(style.Padding)
	border := borderToEdgeInsets(style.Border)
	dims := style.GetDimensions()
	if dims.Width.IsUnset() {
		dims.Width = t.Width
	}
	if dims.Height.IsUnset() {
		dims.Height = t.Height
	}
	minWidth, maxWidth, minHeight, maxHeight := dimensionSetToMinMax(dims, padding, border)

	node := layout.LayoutNode(&layout.BoxNode{
		MinWidth:  minWidth,
		MaxWidth:  maxWidth,
		MinHeight: minHeight,
		MaxHeight: maxHeight,
		Padding:   padding,
		Border:    border,
		Margin:    toLayoutEdgeInsets(style.Margin),
		MeasureFunc: func(constraints layout.Constraints) (int, int) {
			size := t.Layout(ctx, Constraints{
				MinWidth:  constraints.MinWidth,
				MaxWidth:  constraints.MaxWidth,
				MinHeight: constraints.MinHeight,
				MaxHeight: constraints.MaxHeight,
			})
			return size.Width, size.Height
		},
	})

	if hasPercentMinMax(dims) {
		node = &percentConstraintWrapper{
			child:     node,
			minWidth:  dims.MinWidth,
			maxWidth:  dims.MaxWidth,
			minHeight: dims.MinHeight,
			maxHeight: dims.MaxHeight,
			padding:   padding,
			border:    border,
		}
	}

	return node
}

// GetContentDimensions returns the width and height dimension preferences.
func (t TextArea) GetContentDimensions() (width, height Dimension) {
	dims := t.Style.GetDimensions()
	width, height = dims.Width, dims.Height
	if width.IsUnset() {
		width = t.Width
	}
	if height.IsUnset() {
		height = t.Height
	}
	return width, height
}

// GetStyle returns the style.
func (t TextArea) GetStyle() Style {
	return t.Style
}

func (t TextArea) gutterWidth(viewportWidth int) int {
	if !t.ShowLineNumbers || t.State == nil {
		return 0
	}
	graphemes, revision := t.State.Content.getWithRevision()
	geometry := t.State.contentGeometry(graphemes, revision)
	width := len(strconv.Itoa(len(geometry.lineStarts))) + 1
	// Keep at least one text cell and the trailing cursor cell. In very narrow
	// widgets, editing takes priority over showing a partial line number.
	if viewportWidth < width+2 {
		return 0
	}
	return width
}

func (t TextArea) ContentWidthHint() int {
	contentWidth := 1
	if t.State != nil {
		contentWidth = maxLineWidth(t.State.Content.Get())
	}
	placeholderWidth := maxLineWidthString(t.Placeholder)
	width := max(contentWidth, placeholderWidth, 1)
	gutterWidth := t.gutterWidth(layout.Unbounded().MaxWidth)
	if width > 1 || gutterWidth > 0 {
		width++
	}
	return width + gutterWidth
}

func (t TextArea) ContentHeightHint(width int) int {
	contentWidth := reservedContentWidth(width - t.gutterWidth(width))
	contentLines := 1
	wrapMode := WrapSoft
	if t.State != nil {
		graphemes, revision := t.State.Content.getWithRevision()
		wrapMode = t.State.WrapMode.Get()
		layout := t.State.layoutFor(graphemes, revision, wrapMode, contentWidth, 0)
		contentLines = max(1, len(layout.lines))
	}
	placeholderLines := wrapLineCount(t.Placeholder, contentWidth, wrapMode)
	return max(contentLines, placeholderLines, 1)
}

// Layout computes the size of the text area.
func (t TextArea) Layout(ctx BuildContext, constraints Constraints) Size {
	dims := t.Style.GetDimensions()
	widthDim := dims.Width
	heightDim := dims.Height
	if widthDim.IsUnset() {
		widthDim = t.Width
	}
	if heightDim.IsUnset() {
		heightDim = t.Height
	}
	var width int
	switch {
	case widthDim.IsCells():
		width = widthDim.CellsValue()
	case widthDim.IsFlex():
		width = constraints.MaxWidth
	default:
		width = t.ContentWidthHint()
	}
	width = clampInt(width, constraints.MinWidth, constraints.MaxWidth)

	var height int
	switch {
	case heightDim.IsCells():
		height = heightDim.CellsValue()
	case heightDim.IsFlex():
		height = constraints.MaxHeight
	default:
		height = t.ContentHeightHint(width)
	}
	height = clampInt(height, constraints.MinHeight, constraints.MaxHeight)

	return Size{Width: width, Height: height}
}

// OnLayout reveals the cursor using the width that will be painted this frame.
func (t TextArea) OnLayout(ctx BuildContext, metrics LayoutMetrics) {
	if t.State == nil || t.ScrollState == nil {
		return
	}
	graphemes, revision := t.State.Content.getWithRevision()
	cursor := t.State.CursorIndex.Peek()
	wrap := t.State.WrapMode.Get()
	width := metrics.Box().ContentWidth()
	contentWidth := reservedContentWidth(width - t.gutterWidth(width))
	layout := t.State.layoutFor(graphemes, revision, wrap, contentWidth, cursor)
	previousHeight := t.State.revealViewportHeight
	viewportHeight := t.ScrollState.viewportHeight
	offset := t.ScrollState.Offset.Peek()
	if viewportHeight < previousHeight && layout.cursorLine >= offset && layout.cursorLine < offset+previousHeight {
		t.State.revealed.valid = false
	}
	t.State.revealViewportHeight = viewportHeight
	t.revealMovedCursor(layout)
	offset = t.ScrollState.Offset.Get()
	Select(t.State.CursorIndex, func(index int) int {
		line := sort.Search(len(layout.lines), func(i int) bool { return layout.lines[i].start > index }) - 1
		if line < offset || line >= offset+viewportHeight {
			return index
		}
		return -1
	})
}

// Render draws the text area with cursor.
func (t TextArea) Render(ctx *RenderContext) {
	if t.State == nil {
		return
	}

	focused := ctx.IsFocused(t)
	if t.RequireInsertMode {
		if focused && !t.State.lastFocused {
			t.State.InsertMode.Set(false)
		}
	}
	t.State.lastFocused = focused
	cursorShown := focused
	t.State.lastWidth = ctx.Width
	t.State.lastHeight = ctx.Height

	theme := ctx.buildContext.Theme()
	graphemes, revision := t.State.Content.getWithRevision()
	cursorIdx := t.State.CursorIndex.Get()
	wrapMode := t.State.WrapMode.Get()
	gutterWidth := t.gutterWidth(ctx.Width)
	t.State.lastGutterWidth = gutterWidth
	contentWidth := reservedContentWidth(ctx.Width - gutterWidth)

	baseStyle := t.Style
	if baseStyle.ForegroundColor == nil || !baseStyle.ForegroundColor.IsSet() {
		baseStyle.ForegroundColor = theme.Text
	}
	if baseStyle.BackgroundColor == nil || !baseStyle.BackgroundColor.IsSet() {
		baseStyle.BackgroundColor = theme.Surface
	}

	bgColor := baseStyle.BackgroundColor.ColorAt(ctx.Width, ctx.Height, 0, 0)
	ctx.FillRect(0, 0, ctx.Width, ctx.Height, bgColor)

	layout := t.State.layoutFor(graphemes, revision, wrapMode, contentWidth, cursorIdx)
	t.updateScrollOffsets(layout, contentWidth, ctx.Height)
	t.revealMovedCursor(layout)

	// Clip row rendering to the visible clip rect (critical when inside a Scrollable
	// where ctx.Height is the full virtual document height).
	startRow := max(0, ctx.clip.Y-ctx.Y)
	endRow := min(ctx.Height, ctx.clip.Y+ctx.clip.Height-ctx.Y)

	if gutterWidth > 0 {
		t.renderLineNumbers(ctx, layout, gutterWidth, startRow, endRow, baseStyle, theme)
		ctx = ctx.SubContext(gutterWidth, 0, ctx.Width-gutterWidth, ctx.Height)
	}

	if len(graphemes) == 0 {
		placeholderStyle := baseStyle
		placeholderStyle.ForegroundColor = theme.TextMuted
		lines := wrapText(t.Placeholder, contentWidth, wrapMode)
		for i := startRow; i < endRow && i < len(lines); i++ {
			line := lines[i]
			if ansi.StringWidth(line) > contentWidth {
				line = ansi.Truncate(line, contentWidth, "")
			}
			ctx.DrawStyledText(0, i, line, placeholderStyle)
		}
		if cursorShown && ctx.Width > 0 && ctx.Height > 0 {
			cursorChar := " "
			if len(lines) > 0 && lines[0] != "" {
				firstGrapheme, _ := ansi.FirstGraphemeCluster(lines[0], ansi.GraphemeWidth)
				if firstGrapheme != "" {
					cursorChar = firstGrapheme
				}
			}

			drawTextCursor(ctx, 0, 0, cursorChar, baseStyle, nil)
		}
		return
	}

	// Subscribe to selection and search signals even if all rows are currently clipped.
	selStart, selEnd := selectionBounds(t.State.SelectionAnchor.Get(), cursorIdx, len(graphemes))
	search := textAreaSearchPaint{
		matches:      t.State.matchesFor(graphemes, revision, t.State.SearchQuery.Get(), t.State.SearchCaseSensitive.Get()),
		matchStyle:   t.SearchMatchStyle,
		currentStyle: t.SearchCurrentMatchStyle,
	}
	search.current, _ = currentMatch(search.matches, selStart, selEnd)
	if search.matchStyle == (SpanStyle{}) {
		// Selection is an Accent tint, so plain matches take another hue, and
		// an underline for themes whose Primary sits close to their Accent.
		search.matchStyle = SpanStyle{Background: theme.Primary.WithAlpha(0.3), Underline: UnderlineSingle, UnderlineColor: theme.Primary}
	}
	if search.currentStyle == (SpanStyle{}) {
		search.currentStyle = SpanStyle{Background: theme.Accent, Foreground: theme.TextOnAccent}
	}

	scrollY := t.State.scrollOffsetY
	firstLine := scrollY + startRow
	lastLine := min(len(layout.lines), scrollY+endRow)
	if startRow >= endRow || firstLine >= lastLine {
		return
	}

	visibleStart := layout.lines[firstLine].start
	visibleEnd := layout.lines[lastLine-1].end

	// Build highlight lookups covering only the visible grapheme/line range.
	var visibleHighlights []highlightSpanEntry
	if t.Highlighter != nil && len(graphemes) > 0 {
		text := t.State.joinedText(graphemes, revision)
		highlights := t.Highlighter.Highlight(text, graphemes)
		visibleHighlights = buildHighlightSlice(highlights, visibleStart, visibleEnd)
	}
	lineHighlightMap := buildLineHighlightRange(t.LineHighlights, firstLine, lastLine)

	t.renderContent(ctx, graphemes, t.State.geometry.columns, layout, wrapMode, firstLine, lastLine, visibleStart, cursorIdx, cursorShown, baseStyle, contentWidth, selStart, selEnd, theme, visibleHighlights, lineHighlightMap, search)
}

func (t TextArea) renderLineNumbers(ctx *RenderContext, layout textAreaLayout, width, startRow, endRow int, baseStyle Style, theme ThemeData) {
	style := baseStyle
	style.ForegroundColor = theme.TextMuted
	style = applySpanStyle(style, t.LineNumberStyle)
	ctx.FillRect(0, 0, width, ctx.Height, style.BackgroundColor.ColorAt(width, ctx.Height, 0, 0))
	starts := t.State.geometry.lineStarts
	scrollY := t.State.scrollOffsetY
	for row := startRow; row < endRow && row+scrollY < len(layout.lines); row++ {
		start := layout.lines[row+scrollY].start
		number, found := slices.BinarySearch(starts, start)
		if !found {
			continue // A wrapped continuation, not a new logical line.
		}
		label := strconv.Itoa(number + 1)
		ctx.DrawStyledText(width-1-len(label), row, label, style)
	}
}

type textAreaSearchPaint struct {
	matches      []TextRange
	current      int // index into matches, -1 when the selection isn't a match
	matchStyle   SpanStyle
	currentStyle SpanStyle
}

func (t TextArea) updateScrollOffsets(layout textAreaLayout, contentWidth, viewportHeight int) {
	if viewportHeight <= 0 {
		return
	}

	if layout.cursorLine < t.State.scrollOffsetY {
		t.State.scrollOffsetY = layout.cursorLine
	} else if layout.cursorLine >= t.State.scrollOffsetY+viewportHeight {
		t.State.scrollOffsetY = layout.cursorLine - viewportHeight + 1
	}

	maxY := max(0, len(layout.lines)-viewportHeight)
	t.State.scrollOffsetY = clampInt(t.State.scrollOffsetY, 0, maxY)

	if t.State.WrapMode.Peek() == WrapNone {
		if layout.cursorCol < t.State.scrollOffsetX {
			t.State.scrollOffsetX = layout.cursorCol
		} else if layout.cursorCol > t.State.scrollOffsetX+contentWidth {
			t.State.scrollOffsetX = layout.cursorCol - contentWidth
		}
		maxX := max(0, layout.maxWidth-contentWidth)
		t.State.scrollOffsetX = clampInt(t.State.scrollOffsetX, 0, maxX)
	} else {
		t.State.scrollOffsetX = 0
	}
}

func (t TextArea) renderContent(ctx *RenderContext, graphemes []string, columns []int, layout textAreaLayout, wrapMode WrapMode, firstLine, lastLine, visibleStart, cursorIdx int, cursorShown bool, baseStyle Style, contentWidth int, selStart, selEnd int, theme ThemeData, visibleHighlights []highlightSpanEntry, lineHighlightMap map[int]Style, search textAreaSearchPaint) {
	scrollY := t.State.scrollOffsetY
	scrollX := t.State.scrollOffsetX
	hasSelection := selStart >= 0

	// Graphemes are visited in increasing order, so the match containing the
	// next one is found by walking forward from the first visible match.
	match := 0
	if len(search.matches) > 0 && firstLine < lastLine {
		firstVisible := layout.lines[firstLine].start
		match = sort.Search(len(search.matches), func(i int) bool { return search.matches[i].End > firstVisible })
	}

	for lineIdx := firstLine; lineIdx < lastLine; lineIdx++ {
		line := layout.lines[lineIdx]
		row := lineIdx - scrollY

		// Determine base style for this line (may include line highlight background)
		lineBaseStyle := baseStyle
		if lineStyle, ok := lineHighlightMap[lineIdx]; ok {
			if lineStyle.BackgroundColor != nil && lineStyle.BackgroundColor.IsSet() {
				// Fill the entire line with the highlight background
				bgColor := lineStyle.BackgroundColor.ColorAt(ctx.Width, 1, 0, 0)
				ctx.FillRect(0, row, ctx.Width, 1, bgColor)
				// Use line highlight background as base for text on this line
				lineBaseStyle.BackgroundColor = lineStyle.BackgroundColor
			}
		}

		i := line.start
		displayX := 0
		if wrapMode == WrapNone && scrollX > 0 && line.start < line.end {
			lineColBase := columns[line.start]
			target := lineColBase + scrollX
			i = line.start + sort.Search(line.end-line.start, func(k int) bool {
				return columns[line.start+k+1] > target
			})
			displayX = columns[i] - lineColBase
		}

		for ; i < line.end; i++ {
			grapheme := graphemes[i]
			gWidth := columns[i+1] - columns[i]

			visibleX := displayX - scrollX
			if visibleX >= contentWidth {
				break
			}
			if visibleX < 0 {
				displayX += gWidth
				continue
			}
			if gWidth > 1 && visibleX+gWidth > contentWidth && contentWidth > 1 {
				break
			}

			// Build style with highlight precedence:
			// 1. Base style (with line highlight background if applicable)
			// 2. Text highlights (from Highlighter)
			// 3. Search matches
			// 4. Selection (theme.Selection background)
			// 5. Current search match (it is the selection)
			// 6. Cursor (reverse video)
			style := lineBaseStyle
			if len(visibleHighlights) > 0 {
				if entry := visibleHighlights[i-visibleStart]; entry.set {
					style = applySpanStyle(style, entry.style)
				}
			}

			for match < len(search.matches) && search.matches[match].End <= i {
				match++
			}
			inMatch := match < len(search.matches) && search.matches[match].Start <= i
			isCurrentMatch := inMatch && match == search.current
			if inMatch && !isCurrentMatch {
				style = applySpanStyle(style, search.matchStyle)
			}

			isSelected := hasSelection && i >= selStart && i < selEnd
			isCursor := cursorShown && i == cursorIdx

			cursorStyle := style
			if isSelected {
				// Match List/Table selection styling - just background, no foreground change
				style.BackgroundColor = theme.Selection
			}
			if isCurrentMatch {
				style = applySpanStyle(style, search.currentStyle)
			}
			// Cache the underlying text/selection before drawing the cursor over it.
			if isCursor {
				drawTextCursor(ctx, visibleX, row, grapheme, cursorStyle, &style)
			} else {
				ctx.DrawStyledText(visibleX, row, grapheme, style)
			}

			displayX += gWidth
		}

		if cursorShown && cursorIdx == line.end && layout.cursorLine == lineIdx {
			cursorX := layout.cursorCol - scrollX
			if cursorX >= 0 && cursorX < ctx.Width {
				drawTextCursor(ctx, cursorX, row, " ", baseStyle, nil)
			}
		}
	}
}

func (t TextArea) scrollCursorIntoView() {
	t.revealCursor(false)
}

// glideCursorIntoView is scrollCursorIntoView after a page move: the viewport
// glides to the cursor so the eye can follow the text.
func (t TextArea) glideCursorIntoView() {
	t.revealCursor(true)
}

func (t TextArea) revealCursor(animate bool) {
	if t.ScrollState == nil || t.State == nil || t.State.lastWidth <= 0 {
		return
	}
	contentWidth := reservedContentWidth(t.State.lastWidth - t.gutterWidth(t.State.lastWidth))
	graphemes, revision := t.State.Content.peekWithRevision()
	layout := t.State.layoutFor(graphemes, revision, t.State.WrapMode.Peek(), contentWidth, t.State.CursorIndex.Peek())
	t.State.revealed.record(t.State.CursorIndex.Peek(), layout.cursorLine, 1, t.ScrollState)
	if animate {
		t.ScrollState.glideToView(layout.cursorLine, 1)
	} else {
		t.ScrollState.ScrollToView(layout.cursorLine, 1)
	}
}

// revealMovedCursor reveals each cursor position once. Mouse wheel scrolling moves only
// the viewport, so it stays where the user left it until the cursor moves.
func (t TextArea) revealMovedCursor(layout textAreaLayout) {
	if t.ScrollState == nil || !t.State.revealed.needed(t.State.CursorIndex.Peek(), layout.cursorLine, 1, t.ScrollState) {
		return
	}
	t.ScrollState.ScrollToView(layout.cursorLine, 1)
}

// OnClick is called when the widget is clicked.
func (t TextArea) OnClick(event MouseEvent) {
	if t.Click != nil {
		t.Click(event)
	}
}

// OnMouseDown is called when the mouse is pressed on the widget.
// Implements the MouseDownHandler interface.
func (t TextArea) OnMouseDown(event MouseEvent) {
	if t.State == nil || t.State.lastWidth <= 0 {
		if t.MouseDown != nil {
			t.MouseDown(event)
		}
		return
	}
	if t.ScrollState != nil {
		t.ScrollState.stopAnimation()
	}

	contentWidth := reservedContentWidth(t.State.lastWidth - t.State.lastGutterWidth)

	// Adjust local coordinates for border and padding
	// LocalX/LocalY are relative to border-box, but content is inside padding/border
	localX := event.LocalX - t.Style.Border.Width() - t.Style.Padding.Left - t.State.lastGutterWidth
	localY := event.LocalY - t.Style.Border.Width() - t.Style.Padding.Top

	// Shift+click: extend selection from current position
	if event.Mod.Contains(uv.ModShift) {
		t.ensureAnchor()
		t.State.SetCursorFromLocalPosition(localX, localY, contentWidth)
		if t.MouseDown != nil {
			t.MouseDown(event)
		}
		return
	}

	// Clear any existing selection
	t.State.ClearSelection()

	// Position cursor at click location
	t.State.SetCursorFromLocalPosition(localX, localY, contentWidth)
	cursor := t.State.CursorIndex.Peek()

	// Handle multi-click (click chain is reset at app level when position changes)
	switch event.ClickCount {
	case 2:
		// Double-click: select word
		t.State.SelectWord(cursor)
	case 3:
		// Triple-click: select line
		t.State.SelectLine(cursor)
	default:
		// Single click: set anchor to prepare for drag
		t.State.SetSelectionAnchor(cursor)
	}

	if t.MouseDown != nil {
		t.MouseDown(event)
	}
}

// OnMouseMove is called when the mouse is moved while dragging.
// Implements the MouseMoveHandler interface.
func (t TextArea) OnMouseMove(event MouseEvent) {
	if t.State == nil || t.State.lastWidth <= 0 {
		return
	}
	if t.ScrollState != nil {
		t.ScrollState.stopAnimation()
	}

	// Adjust local coordinates for border and padding
	localX := event.LocalX - t.Style.Border.Width() - t.Style.Padding.Left - t.State.lastGutterWidth
	localY := event.LocalY - t.Style.Border.Width() - t.Style.Padding.Top

	// Update cursor position; selection extends from anchor
	contentWidth := reservedContentWidth(t.State.lastWidth - t.State.lastGutterWidth)
	t.State.SetCursorFromLocalPosition(localX, localY, contentWidth)
}

// OnMouseUp is called when the mouse is released on the widget.
// Implements the MouseUpHandler interface.
func (t TextArea) OnMouseUp(event MouseEvent) {
	if t.MouseUp != nil {
		t.MouseUp(event)
	}
}

// OnHover is called on hover enter/leave transitions.
func (t TextArea) OnHover(event HoverEvent) {
	if t.Hover != nil {
		t.Hover(event)
	}
}

// OnBlur is called when the widget loses focus.
func (t TextArea) OnBlur() {
	if t.RequireInsertMode && t.State != nil {
		t.State.InsertMode.Set(false)
	}
	if t.State != nil {
		t.State.lastFocused = false
	}
	if t.Blur != nil {
		t.Blur()
	}
}
