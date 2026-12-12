package terma

import (
	"fmt"
	"slices"
)

// Tab represents a single tab with its key, label, and optional content.
type Tab struct {
	Key     string // Unique identifier (used for switching)
	Label   string // Display text (can differ from Key)
	Content Widget // Optional - used by TabView, ignored by TabBar
}

// TabState holds the state for a TabBar or TabView widget.
// It is the source of truth for tabs and the active tab, and must be provided to TabBar/TabView.
type TabState struct {
	dragPreview *tabDragPreview
	dragVersion Signal[uint64]
	tabs        AnySignal[[]Tab]
	activeKey   Signal[string]
	editingKey  Signal[string]    // For rename support
	hover       itemHover[string] // Key of the tab under the pointer
}

// NewTabState creates a new TabState with the given tabs.
// The first tab becomes active by default.
func NewTabState(tabs []Tab) *TabState {
	if tabs == nil {
		tabs = []Tab{}
	}
	activeKey := ""
	if len(tabs) > 0 {
		activeKey = tabs[0].Key
	}
	return &TabState{
		dragVersion: NewSignal(uint64(0)),
		tabs:        NewAnySignal(tabs),
		activeKey:   NewSignal(activeKey),
		editingKey:  NewSignal(""),
		hover:       newItemHover[string](),
	}
}

// NewTabStateWithActive creates a new TabState with the given tabs and active tab key.
func NewTabStateWithActive(tabs []Tab, activeKey string) *TabState {
	if tabs == nil {
		tabs = []Tab{}
	}
	return &TabState{
		dragVersion: NewSignal(uint64(0)),
		tabs:        NewAnySignal(tabs),
		activeKey:   NewSignal(activeKey),
		editingKey:  NewSignal(""),
		hover:       newItemHover[string](),
	}
}

// Tabs returns the current list of tabs (subscribes to changes).
func (s *TabState) Tabs() []Tab {
	return s.tabs.Get()
}

// TabsPeek returns the current list of tabs without subscribing.
func (s *TabState) TabsPeek() []Tab {
	return s.tabs.Peek()
}

// ActiveKey returns the key of the currently active tab (subscribes to changes).
func (s *TabState) ActiveKey() string {
	return s.activeKey.Get()
}

// ActiveKeyPeek returns the key of the currently active tab without subscribing.
func (s *TabState) ActiveKeyPeek() string {
	return s.activeKey.Peek()
}

// SetActiveKey sets the active tab by key.
func (s *TabState) SetActiveKey(key string) {
	s.activeKey.Set(key)
}

// ActiveIndex returns the index of the currently active tab, or -1 if not found.
func (s *TabState) ActiveIndex() int {
	tabs := s.tabs.Peek()
	activeKey := s.activeKey.Peek()
	for i, tab := range tabs {
		if tab.Key == activeKey {
			return i
		}
	}
	return -1
}

// ActiveTab returns the currently active tab, or nil if not found.
func (s *TabState) ActiveTab() *Tab {
	tabs := s.tabs.Peek()
	activeKey := s.activeKey.Peek()
	for i := range tabs {
		if tabs[i].Key == activeKey {
			return &tabs[i]
		}
	}
	return nil
}

// SelectNext moves to the next tab, wrapping to the first if at the end.
func (s *TabState) SelectNext() {
	tabs := s.tabs.Peek()
	if len(tabs) == 0 {
		return
	}
	idx := s.ActiveIndex()
	if idx == -1 {
		idx = 0
	} else {
		idx = (idx + 1) % len(tabs)
	}
	s.activeKey.Set(tabs[idx].Key)
}

// SelectPrevious moves to the previous tab, wrapping to the last if at the beginning.
func (s *TabState) SelectPrevious() {
	tabs := s.tabs.Peek()
	if len(tabs) == 0 {
		return
	}
	idx := s.ActiveIndex()
	if idx == -1 {
		idx = 0
	} else {
		idx = (idx - 1 + len(tabs)) % len(tabs)
	}
	s.activeKey.Set(tabs[idx].Key)
}

// SelectIndex sets the active tab by index.
func (s *TabState) SelectIndex(index int) {
	tabs := s.tabs.Peek()
	if index < 0 || index >= len(tabs) {
		return
	}
	s.activeKey.Set(tabs[index].Key)
}

// AddTab adds a tab to the end of the list.
func (s *TabState) AddTab(tab Tab) {
	s.tabs.Update(func(tabs []Tab) []Tab {
		return append(tabs, tab)
	})
	// If this is the first tab, make it active
	if len(s.tabs.Peek()) == 1 {
		s.activeKey.Set(tab.Key)
	}
}

// InsertTab inserts a tab at the specified index.
func (s *TabState) InsertTab(index int, tab Tab) {
	s.tabs.Update(func(tabs []Tab) []Tab {
		if index < 0 {
			index = 0
		}
		if index > len(tabs) {
			index = len(tabs)
		}
		result := make([]Tab, 0, len(tabs)+1)
		result = append(result, tabs[:index]...)
		result = append(result, tab)
		result = append(result, tabs[index:]...)
		return result
	})
	// If this is the first tab, make it active
	if len(s.tabs.Peek()) == 1 {
		s.activeKey.Set(tab.Key)
	}
}

// RemoveTab removes a tab by key. Returns true if the tab was found and removed.
func (s *TabState) RemoveTab(key string) bool {
	tabs := s.tabs.Peek()
	idx := -1
	for i, tab := range tabs {
		if tab.Key == key {
			idx = i
			break
		}
	}
	if idx == -1 {
		return false
	}

	// If removing the active tab, switch to adjacent tab
	if s.activeKey.Peek() == key {
		if len(tabs) > 1 {
			if idx == len(tabs)-1 {
				// Last tab: switch to previous
				s.activeKey.Set(tabs[idx-1].Key)
			} else {
				// Switch to next
				s.activeKey.Set(tabs[idx+1].Key)
			}
		} else {
			// No more tabs
			s.activeKey.Set("")
		}
	}

	s.tabs.Update(func(tabs []Tab) []Tab {
		return append(tabs[:idx], tabs[idx+1:]...)
	})
	return true
}

// MoveTabLeft moves the tab with the given key one position to the left.
// Returns true if the move was successful.
func (s *TabState) MoveTabLeft(key string) bool {
	tabs := s.tabs.Peek()
	idx := -1
	for i, tab := range tabs {
		if tab.Key == key {
			idx = i
			break
		}
	}
	if idx <= 0 {
		return false
	}

	s.tabs.Update(func(tabs []Tab) []Tab {
		tabs[idx], tabs[idx-1] = tabs[idx-1], tabs[idx]
		return tabs
	})
	return true
}

// MoveTabRight moves the tab with the given key one position to the right.
// Returns true if the move was successful.
func (s *TabState) MoveTabRight(key string) bool {
	tabs := s.tabs.Peek()
	idx := -1
	for i, tab := range tabs {
		if tab.Key == key {
			idx = i
			break
		}
	}
	if idx == -1 || idx >= len(tabs)-1 {
		return false
	}

	s.tabs.Update(func(tabs []Tab) []Tab {
		tabs[idx], tabs[idx+1] = tabs[idx+1], tabs[idx]
		return tabs
	})
	return true
}

// SetLabel updates the label of a tab by key. Setting an unknown key or the
// current label changes nothing, so it does not cancel an in-progress tab drag.
func (s *TabState) SetLabel(key, label string) {
	tabs := s.tabs.Peek()
	i := slices.IndexFunc(tabs, func(tab Tab) bool { return tab.Key == key })
	if i < 0 || tabs[i].Label == label {
		return
	}
	result := slices.Clone(tabs)
	result[i].Label = label
	s.tabs.Set(result)
}

// StartEditing begins editing mode for a tab's label.
func (s *TabState) StartEditing(key string) {
	s.editingKey.Set(key)
}

// StopEditing exits editing mode.
func (s *TabState) StopEditing() {
	s.editingKey.Set("")
}

// IsEditing returns true if the given tab is being edited.
func (s *TabState) IsEditing(key string) bool {
	return s.editingKey.Peek() == key && key != ""
}

// EditingKey returns the key of the tab being edited (subscribes to changes).
func (s *TabState) EditingKey() string {
	return s.editingKey.Get()
}

// TabCount returns the number of tabs.
func (s *TabState) TabCount() int {
	return len(s.tabs.Peek())
}

// TabKeybindPattern specifies the style of position-based keybindings.
type TabKeybindPattern int

const (
	// TabKeybindNone disables position-based keybindings.
	TabKeybindNone TabKeybindPattern = iota
	// TabKeybindNumbers uses 1, 2, 3... 9 for tab switching.
	TabKeybindNumbers
	// TabKeybindAltNumbers uses alt+1, alt+2... alt+9 for tab switching.
	TabKeybindAltNumbers
	// TabKeybindCtrlNumbers uses ctrl+1, ctrl+2... ctrl+9 for tab switching.
	TabKeybindCtrlNumbers
)

// TabIndicator wraps the tab row using the active tab's index.
// Implementations can observe the measured tab positions with LayoutObserver.
type TabIndicator interface {
	Wrap(row Row, activeIndex int) Widget
}

// TabBar is a focusable widget that renders a horizontal row of tabs.
// It supports keyboard navigation and position-based keybindings.
type TabBar struct {
	ID             string                // Optional unique identifier
	DisableFocus   bool                  // If true, prevent keyboard focus
	Underline      TabIndicator          // Optional animated indicator below the tabs
	State          *TabState             // Required - holds tabs and active key
	KeybindPattern TabKeybindPattern     // Position keybind style
	OnTabChange    func(key string)      // Tab selection callback
	OnTabClose     func(key string)      // Close button callback
	Closable       bool                  // Show close buttons
	AllowReorder   bool                  // Enable keyboard and drag reordering
	DragShadow     *FloatShadow          // Optional shadow while dragging a tab
	Width          Dimension             // Deprecated: use Style.Width
	Height         Dimension             // Deprecated: use Style.Height
	Style          Style                 // Container style
	TabStyle       Style                 // Inactive tab style
	ActiveTabStyle Style                 // Active tab style
	Click          func(MouseEvent)      // Optional callback invoked when clicked
	MouseDown      func(MouseEvent)      // Optional callback invoked when mouse is pressed
	MouseWheel     func(MouseEvent) bool // Return true to consume wheel input before scrolling or bubbling
	MouseUp        func(MouseEvent)      // Optional callback invoked when mouse is released
	Hover          func(HoverEvent)      // Optional callback invoked when hover state changes
}

// WidgetID returns the widget's unique identifier.
func (t TabBar) WidgetID() string {
	return t.ID
}

// GetDimensions returns the width and height dimension preferences.
func (t TabBar) GetDimensions() (width, height Dimension) {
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

// GetStyle returns the style of the tab bar.
func (t TabBar) GetStyle() Style {
	return t.Style
}

// IsFocusable returns true to allow keyboard navigation.
func (t TabBar) IsFocusable() bool {
	return !t.DisableFocus
}

// OnClick is called when the widget is clicked.
func (t TabBar) OnClick(event MouseEvent) {
	if t.Click != nil {
		t.Click(event)
	}
}

// OnMouseWheel invokes the optional consumable wheel callback.
func (t TabBar) OnMouseWheel(event MouseEvent) bool {
	return t.MouseWheel != nil && t.MouseWheel(event)
}

// OnMouseDown is called when the mouse is pressed.
func (t TabBar) OnMouseDown(event MouseEvent) {
	if t.MouseDown != nil {
		t.MouseDown(event)
	}
}

// OnMouseUp is called when the mouse is released.
func (t TabBar) OnMouseUp(event MouseEvent) {
	if t.MouseUp != nil {
		t.MouseUp(event)
	}
}

// OnHover is called on hover enter/leave transitions.
func (t TabBar) OnHover(event HoverEvent) {
	if t.Hover != nil {
		t.Hover(event)
	}
}

// Keybinds returns the declarative keybindings for the tab bar.
func (t TabBar) Keybinds() []Keybind {
	if t.State == nil {
		return nil
	}

	keybinds := []Keybind{
		{Key: "left", Name: "Prev Tab", Action: t.selectPrevious, Hidden: true},
		{Key: "h", Name: "Prev Tab", Action: t.selectPrevious},
		{Key: "right", Name: "Next Tab", Action: t.selectNext, Hidden: true},
		{Key: "l", Name: "Next Tab", Action: t.selectNext},
	}

	// Reorder keybinds (if enabled)
	if t.AllowReorder {
		keybinds = append(keybinds,
			Keybind{Key: "ctrl+h", Name: "Move Left", Action: t.moveActiveLeft},
			Keybind{Key: "ctrl+l", Name: "Move Right", Action: t.moveActiveRight},
		)
	}

	// Closable keybind
	if t.Closable {
		keybinds = append(keybinds,
			Keybind{Key: "ctrl+w", Name: "Close Tab", Action: t.closeActive, Hidden: true},
		)
	}

	// Position-based keybinds (Hidden to avoid KeybindBar clutter)
	if t.KeybindPattern != TabKeybindNone {
		tabs := t.State.TabsPeek()
		maxTabs := 9
		if len(tabs) < maxTabs {
			maxTabs = len(tabs)
		}

		for i := 0; i < maxTabs; i++ {
			tab := tabs[i]
			key := t.formatPositionKey(i + 1)
			keybinds = append(keybinds, Keybind{
				Key:    key,
				Name:   tab.Label,
				Action: t.makeSelectAction(tab.Key),
				Hidden: true,
			})
		}
	}

	return keybinds
}

// formatPositionKey returns the key string for a position-based keybind.
func (t TabBar) formatPositionKey(num int) string {
	switch t.KeybindPattern {
	case TabKeybindNumbers:
		return fmt.Sprintf("%d", num)
	case TabKeybindAltNumbers:
		return fmt.Sprintf("alt+%d", num)
	case TabKeybindCtrlNumbers:
		return fmt.Sprintf("ctrl+%d", num)
	default:
		return ""
	}
}

// TabID returns the widget ID of the tab with the given key, or "" when the
// TabBar has no ID. Use it to point a static jump key at a single tab:
//
//	JumpTarget{Key: "b", ID: tabBar.TabID("body")}
func (t TabBar) TabID(key string) string {
	if t.ID == "" {
		return ""
	}
	return t.ID + "-" + key
}

// makeSelectAction returns an action function that selects a specific tab.
func (t TabBar) makeSelectAction(key string) func() {
	return func() {
		t.State.SetActiveKey(key)
		if t.OnTabChange != nil {
			t.OnTabChange(key)
		}
	}
}

// selectPrevious moves to the previous tab.
func (t TabBar) selectPrevious() {
	if t.State == nil {
		return
	}
	oldKey := t.State.ActiveKeyPeek()
	t.State.SelectPrevious()
	newKey := t.State.ActiveKeyPeek()
	if oldKey != newKey && t.OnTabChange != nil {
		t.OnTabChange(newKey)
	}
}

// selectNext moves to the next tab.
func (t TabBar) selectNext() {
	if t.State == nil {
		return
	}
	oldKey := t.State.ActiveKeyPeek()
	t.State.SelectNext()
	newKey := t.State.ActiveKeyPeek()
	if oldKey != newKey && t.OnTabChange != nil {
		t.OnTabChange(newKey)
	}
}

// moveActiveLeft moves the active tab left.
func (t TabBar) moveActiveLeft() {
	if t.State == nil {
		return
	}
	t.State.MoveTabLeft(t.State.ActiveKeyPeek())
}

// moveActiveRight moves the active tab right.
func (t TabBar) moveActiveRight() {
	if t.State == nil {
		return
	}
	t.State.MoveTabRight(t.State.ActiveKeyPeek())
}

// closeActive closes the active tab.
func (t TabBar) closeActive() {
	if t.State == nil {
		return
	}
	key := t.State.ActiveKeyPeek()
	if t.OnTabClose != nil {
		t.OnTabClose(key)
	} else {
		t.State.RemoveTab(key)
	}
}

// OnKey handles keys not covered by declarative keybindings.
func (t TabBar) OnKey(event KeyEvent) bool {
	return false
}

// Build renders the tab bar as a Row of styled text widgets.
func (t TabBar) Build(ctx BuildContext) Widget {
	if t.State == nil {
		return Row{}
	}

	tabs := t.State.Tabs()
	barID := t.ID
	if barID == "" {
		barID = ctx.AutoID()
	}
	tabs = t.State.displayedTabs(barID, tabs)
	activeKey := t.State.ActiveKey()
	theme := ctx.Theme()

	children := make([]Widget, 0, len(tabs))

	for _, tab := range tabs {
		isActive := tab.Key == activeKey

		// Determine style
		var style Style
		if isActive {
			style = t.ActiveTabStyle
			// Apply theme defaults if no explicit colors set
			if style.ForegroundColor == nil || !style.ForegroundColor.IsSet() {
				style.ForegroundColor = theme.Background
			}
			if style.BackgroundColor == nil || !style.BackgroundColor.IsSet() {
				style.BackgroundColor = theme.Accent
			}
		} else {
			style = t.TabStyle
			if style.ForegroundColor == nil || !style.ForegroundColor.IsSet() {
				style.ForegroundColor = theme.TextMuted
			}
			if style.BackgroundColor == nil || !style.BackgroundColor.IsSet() {
				style.BackgroundColor = theme.Surface
			}
		}

		// Add default padding if not set
		if style.Padding.Top == 0 && style.Padding.Bottom == 0 &&
			style.Padding.Left == 0 && style.Padding.Right == 0 {
			style.Padding = EdgeInsetsXY(2, 0)
		}

		headerID := tabHeaderID(barID, tab.Key)
		labelID := t.TabID(tab.Key)
		if labelID == "" {
			labelID = tabPartID(barID, tab.Key, "label")
		}
		item := tabItem{id: headerID, labelID: labelID, bar: t, tab: tab, active: isActive, style: style}
		if t.AllowReorder && t.State.editingKey.Peek() == "" {
			item.id = tabPartID(barID, tab.Key, "body")
			children = append(children, Draggable[string]{ID: headerID, Payload: tab.Key, Child: item, HandleID: labelID, Shadow: t.DragShadow,
				behavior: &tabDragBehavior{state: t.State, barID: barID, key: tab.Key}})
		} else {
			children = append(children, item)
		}
	}

	style := t.Style
	if style.Width.IsUnset() {
		style.Width = t.Width
	}
	if style.Height.IsUnset() {
		style.Height = t.Height
	}
	row := Row{
		ID:        t.ID,
		Style:     style,
		Children:  children,
		Click:     t.Click,
		MouseDown: t.MouseDown,
		MouseUp:   t.MouseUp,
		Hover:     t.Hover,
	}
	if t.Underline != nil {
		active := slices.IndexFunc(tabs, func(tab Tab) bool { return tab.Key == activeKey })
		return t.Underline.Wrap(row, active)
	}
	return row
}

// TabView is a convenience composite that combines TabBar with a content area.
// It renders tabs at the top and the active tab's content below.
type TabView struct {
	ID             string            // Optional identifier
	Underline      TabIndicator      // Optional animated indicator below the tabs
	State          *TabState         // Required - holds tabs and active key
	KeybindPattern TabKeybindPattern // Position keybind style
	OnTabChange    func(key string)  // Tab selection callback
	OnTabClose     func(key string)  // Close button callback
	Closable       bool              // Show close buttons
	AllowReorder   bool              // Enable keyboard and drag reordering
	DragShadow     *FloatShadow      // Optional shadow while dragging a tab
	Width          Dimension         // Deprecated: use Style.Width
	Height         Dimension         // Deprecated: use Style.Height
	Style          Style             // Container style
	TabBarStyle    Style             // Style for the tab bar row
	TabStyle       Style             // Inactive tab style
	ActiveTabStyle Style             // Active tab style
	ContentStyle   Style             // Style for the content area
}

// WidgetID returns the widget's unique identifier.
func (t TabView) WidgetID() string {
	return t.ID
}

// GetDimensions returns the width and height dimension preferences.
func (t TabView) GetDimensions() (width, height Dimension) {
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

// GetStyle returns the style of the tab view.
func (t TabView) GetStyle() Style {
	return t.Style
}

// Build renders the tab view as a Column with TabBar and content area.
func (t TabView) Build(ctx BuildContext) Widget {
	if t.State == nil {
		return Column{}
	}

	// Build tab bar
	tabBar := TabBar{
		ID:             t.ID + "-tabbar",
		State:          t.State,
		Underline:      t.Underline,
		KeybindPattern: t.KeybindPattern,
		OnTabChange:    t.OnTabChange,
		OnTabClose:     t.OnTabClose,
		Closable:       t.Closable,
		AllowReorder:   t.AllowReorder,
		DragShadow:     t.DragShadow,
		Style:          t.TabBarStyle,
		TabStyle:       t.TabStyle,
		ActiveTabStyle: t.ActiveTabStyle,
	}

	// Build content area using Switcher
	tabs := t.State.TabsPeek()
	contentMap := make(map[string]Widget, len(tabs))
	for _, tab := range tabs {
		if tab.Content != nil {
			contentMap[tab.Key] = tab.Content
		} else {
			contentMap[tab.Key] = EmptyWidget{}
		}
	}

	content := Switcher{
		Active:   t.State.ActiveKey(),
		Children: contentMap,
		Style: func() Style {
			style := t.ContentStyle
			if style.Height.IsUnset() {
				style.Height = Flex(1)
			}
			return style
		}(),
	}

	containerStyle := t.Style
	if containerStyle.Width.IsUnset() {
		containerStyle.Width = t.Width
	}
	if containerStyle.Height.IsUnset() {
		containerStyle.Height = t.Height
	}
	return Column{
		ID:    t.ID,
		Style: containerStyle,
		Children: []Widget{
			tabBar,
			content,
		},
	}
}

// tabItem shows one tab of a TabBar. An inactive tab lightens while the
// pointer is over it; only that tab rebuilds when the pointer comes or goes.
type tabItem struct {
	id      string
	labelID string
	bar     TabBar
	tab     Tab
	active  bool
	style   Style
}

func (i tabItem) WidgetID() string { return i.id }

func (i tabItem) Build(ctx BuildContext) Widget {
	t := i.bar
	tabKey := i.tab.Key
	activate := t.makeSelectAction(tabKey)
	style := i.style
	if !i.active {
		// The tab draws its own opaque background, which would hide an
		// underlay, so the hover tint is blended into it instead.
		hover := newHoverTint(ctx.Theme(), func() bool { return t.State.hover.is(tabKey) })
		style.BackgroundColor = hover.background(style.BackgroundColor)
	}

	if !t.Closable {
		// A node of its own, so its ID, click and Jump belong to the label.
		return passThrough{child: tabLabel{
			Text: Text{
				ID:      i.labelID,
				Content: i.tab.Label,
				Style:   style,
				Click:   func(MouseEvent) { activate() },
			},
			activate: activate,
		}}
	}

	// Tab with separate close button
	labelStyle := style
	labelStyle.Padding = EdgeInsets{Left: style.Padding.Left, Right: 1}

	closeStyle := style
	closeStyle.Padding = EdgeInsets{Right: style.Padding.Right}

	return Row{
		Style: Style{BackgroundColor: style.BackgroundColor},
		Children: []Widget{
			tabLabel{
				Text: Text{
					ID:      i.labelID,
					Content: i.tab.Label,
					Style:   labelStyle,
					Click:   func(MouseEvent) { activate() },
				},
				activate: activate,
			},
			tabClose{text: Text{
				Content: "×",
				Style:   closeStyle,
				Click: func(MouseEvent) {
					if t.OnTabClose != nil {
						t.OnTabClose(tabKey)
					} else {
						t.State.RemoveTab(tabKey)
					}
				},
			}},
		},
	}
}

func (i tabItem) hoverKey() any { return hoverItemKey{owner: i.bar.State, item: i.tab.Key} }

func (i tabItem) setHovered(hovered bool) { i.bar.State.hover.set(i.tab.Key, hovered) }

// tabClose adds feedback for the close action, independently of the tab's
// selection and whole-tab hover highlight.
type tabClose struct{ text Text }

func (c tabClose) Build(ctx BuildContext) Widget {
	text := c.text
	text.ID = ctx.PushChild(0).AutoID()
	if ctx.IsDisabled() {
		return passThrough{child: text}
	}
	if ctx.IsHovered(text) {
		text.Style.ForegroundColor = ctx.Theme().Text
	}
	return passThrough{child: text}
}

// tabLabel is a tab's clickable label, which jump mode can also activate.
type tabLabel struct {
	Text
	activate func()
}

// Jump activates the tab, for jump mode (see Jumpable).
func (l tabLabel) Jump() { l.activate() }
