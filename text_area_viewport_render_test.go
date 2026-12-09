package terma

import (
	"fmt"
	"strings"
	"testing"
	"time"

	uv "github.com/darrenburns/ultraviolet"
	"github.com/stretchr/testify/require"
)

func buildLargeJapaneseDocument(lines int) (string, []TextHighlight) {
	var sb strings.Builder
	highlights := make([]TextHighlight, 0, lines*2)
	graphemeIdx := 0
	for i := 0; i < lines; i++ {
		prefix := fmt.Sprintf("%05d ", i)
		body := "日本語のテキスト行です。"
		sb.WriteString(prefix)
		sb.WriteString(body)
		if i < lines-1 {
			sb.WriteByte('\n')
		}
		highlights = append(highlights,
			TextHighlight{Start: graphemeIdx, End: graphemeIdx + 5, Style: SpanStyle{Foreground: Cyan}},
			TextHighlight{Start: graphemeIdx + 6, End: graphemeIdx + 6 + len([]rune(body)), Style: SpanStyle{Foreground: Green}},
		)
		graphemeIdx += 6 + len([]rune(body))
		if i < lines-1 {
			graphemeIdx++
		}
	}
	return sb.String(), highlights
}

func TestTextAreaScrollableViewportClippedPerformanceAndCorrectness(t *testing.T) {
	const totalLines = 30000
	doc, highlights := buildLargeJapaneseDocument(totalLines)
	state := NewTextAreaState(doc)
	state.WrapMode.Set(WrapSoft)
	state.CursorIndex.Set(0)
	scroll := NewScrollState()

	var lastText string
	hl := HighlighterFunc(func(text string, graphemes []string) []TextHighlight {
		lastText = text
		return highlights
	})

	area := TextArea{
		ID:              "large-area",
		State:           state,
		ScrollState:     scroll,
		Highlighter:     hl,
		ShowLineNumbers: true,
		Style:           Style{Width: Flex(1)},
	}
	root := Scrollable{
		ID:     "large-scroll",
		State:  scroll,
		Width:  Cells(50),
		Height: Cells(12),
		Child:  area,
	}

	p := NewPilot(t, root, 50, 12)
	require.Equal(t, doc, lastText)
	require.Contains(t, p.ScreenText(), "00000 日本語のテキスト行です。")
	require.NotContains(t, p.ScreenText(), "15000")

	// Measure scrolling into the middle of the 30k-line document
	start := time.Now()
	for i := 0; i < 10; i++ {
		scroll.SetOffset(15000 + i)
		p.Advance(0)
	}
	elapsed := time.Since(start)
	require.Contains(t, p.ScreenText(), "15009 日本語のテキスト行です。")
	// 10 scrolled frames on 30k lines should complete in a few milliseconds, not seconds.
	require.Less(t, elapsed, 150*time.Millisecond, "10 scrolled frames on 30k lines took %v (expected < 150ms)", elapsed)

	// Editing the document must invalidate any cached joined text passed to Highlighter.
	state.SetText("updated 日本語\nsecond line")
	scroll.SetOffset(0)
	p.Advance(0)
	require.Equal(t, "updated 日本語\nsecond line", lastText)
	require.Contains(t, p.ScreenText(), "updated 日本語")
}

func TestTextAreaWideCharacterDoesNotOverflowIntoScrollbar(t *testing.T) {
	// Width 10 scrollable with scrollbar (1 col) => TextArea width 9, contentWidth 8 (1 cell reserved for cursor).
	// Put 1 ASCII char + 5 Japanese chars ("a日本語テスト") in WrapNone mode so column 7..8 would straddle contentWidth=8.
	state := NewTextAreaState(strings.Repeat("a日本語テスト\n", 20))
	state.WrapMode.Set(WrapNone)
	state.CursorIndex.Set(0)
	scroll := NewScrollState()

	root := Scrollable{
		ID:     "wide-scroll",
		State:  scroll,
		Width:  Cells(10),
		Height: Cells(5),
		Child: TextArea{
			ID:          "wide-area",
			State:       state,
			ScrollState: scroll,
			Style:       Style{Width: Flex(1)},
		},
	}

	p := NewPilot(t, root, 10, 5)
	buf := p.Buffer()
	// Column 9 is the scrollbar; column 8 is the reserved cursor column.
	// Neither should be overwritten by a zero continuation cell from a wide character.
	for y := 0; y < 5; y++ {
		sbCell := buf.CellAt(9, y)
		require.NotNil(t, sbCell)
		require.False(t, sbCell.IsZero(), "row %d scrollbar must not be clobbered by wide char continuation", y)
		require.Equal(t, 1, sbCell.Width, "row %d scrollbar must keep width 1", y)
	}
}

func BenchmarkTextAreaScrollableLargeDocument(b *testing.B) {
	doc, highlights := buildLargeJapaneseDocument(60000)
	state := NewTextAreaState(doc)
	state.WrapMode.Set(WrapSoft)
	state.CursorIndex.Set(0)
	hl := HighlighterFunc(func(text string, graphemes []string) []TextHighlight {
		return highlights
	})

	// Simulate TextArea inside a Scrollable: ctx has virtual Height=60000, Y=-scrollOffset, clip={0,0,80,24}.
	area := TextArea{
		ID:              "bench-scroll-area",
		State:           state,
		Highlighter:     hl,
		ShowLineNumbers: true,
		Style:           Style{Width: Cells(80)},
	}
	buffer := uv.NewBuffer(80, 24)
	baseCtx := NewRenderContext(buffer, 80, 24, nil, nil, BuildContext{}, nil)
	scrollCtx := baseCtx.ScrolledSubContext(0, 0, 80, 24, 0, 1000)
	scrollCtx.Height = 60000
	area.Render(scrollCtx) // warm layout cache

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scrollCtx := baseCtx.ScrolledSubContext(0, 0, 80, 24, 0, 1000+(i%500))
		scrollCtx.Height = 60000
		area.Render(scrollCtx)
	}
}
