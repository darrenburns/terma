package terma

import (
	"testing"

	uv "github.com/darrenburns/ultraviolet"
	"github.com/stretchr/testify/require"
)

func TestDrawBackdropPreservesWideCharacters(t *testing.T) {
	buf := uv.NewBuffer(12, 1)
	ctx := NewRenderContext(buf, 12, 1, nil, nil, BuildContext{}, nil)
	ctx.DrawStyledText(0, 0, "ab日本語cd", Style{
		ForegroundColor: White,
		BackgroundColor: Hex("#101020"),
	})

	ctx.DrawBackdrop(0, 0, 12, 1, Hex("#000000").WithAlpha(0.5))

	require.Equal(t, "a", buf.CellAt(0, 0).Content)
	require.Equal(t, "b", buf.CellAt(1, 0).Content)
	require.Equal(t, "日", buf.CellAt(2, 0).Content)
	require.Equal(t, 2, buf.CellAt(2, 0).Width)
	require.True(t, buf.CellAt(3, 0).IsZero(), "continuation cell must remain zero")
	require.Equal(t, "本", buf.CellAt(4, 0).Content)
	require.Equal(t, 2, buf.CellAt(4, 0).Width)
	require.True(t, buf.CellAt(5, 0).IsZero(), "continuation cell must remain zero")
	require.Equal(t, "語", buf.CellAt(6, 0).Content)
	require.Equal(t, 2, buf.CellAt(6, 0).Width)
	require.True(t, buf.CellAt(7, 0).IsZero(), "continuation cell must remain zero")
	require.Equal(t, "c", buf.CellAt(8, 0).Content)
	require.Equal(t, "d", buf.CellAt(9, 0).Content)
}

func TestDrawStyledTextClipsWideCharacterAtVisibleEdge(t *testing.T) {
	styles := []struct {
		name  string
		style Style
	}{
		{"opaque_bg", Style{ForegroundColor: White, BackgroundColor: Hex("#101020")}},
		{"inherited_bg", Style{ForegroundColor: White}},
		{"gradient_fg", Style{ForegroundColor: NewGradient(Red, Blue), BackgroundColor: Hex("#101020").WithAlpha(0.5)}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			buf := uv.NewBuffer(8, 1)
			for x := 0; x < 8; x++ {
				buf.SetCell(x, 0, &uv.Cell{Content: "X", Width: 1})
			}
			// Visible window is columns [1..5] (width 5): "a" at 1, "日" at 2..3, "本" at 4..5 (fits), "語" at 6 (outside).
			// Now test width 4: columns [1..4]: "a" at 1, "日" at 2..3, "本" starts at 4 (would spill into col 5!).
			sub := NewRenderContext(buf, 8, 1, nil, nil, BuildContext{}, nil).SubContext(1, 0, 4, 1)
			sub.DrawStyledText(0, 0, "a日本語", tc.style)

			require.Equal(t, "X", buf.CellAt(0, 0).Content, "left neighbour untouched")
			require.Equal(t, "a", buf.CellAt(1, 0).Content)
			require.Equal(t, "日", buf.CellAt(2, 0).Content)
			require.True(t, buf.CellAt(3, 0).IsZero())
			require.Equal(t, " ", buf.CellAt(4, 0).Content, "partially clipped wide char becomes space")
			require.Equal(t, 1, buf.CellAt(4, 0).Width)
			require.Equal(t, "X", buf.CellAt(5, 0).Content, "right neighbour outside visible bounds must not be clobbered")
		})
	}
}

func TestDrawStyledTextPreservesWideCharacterAcrossDamageBoundary(t *testing.T) {
	for _, damagedCol := range []int{1, 2} {
		buf := uv.NewBuffer(6, 1)
		ctx := NewRenderContext(buf, 6, 1, nil, nil, BuildContext{}, nil)
		style := Style{ForegroundColor: White, BackgroundColor: Hex("#101020")}
		ctx.DrawStyledText(0, 0, "a日b", style)
		// Simulate partial repaint damaging only the leader (1) or continuation (2) column
		buf.SetCell(damagedCol, 0, nil)
		ctx.clip = Rect{X: damagedCol, Y: 0, Width: 1, Height: 1}
		ctx.DrawStyledText(0, 0, "a日b", style)

		require.Equal(t, "a", buf.CellAt(0, 0).Content)
		require.Equal(t, "日", buf.CellAt(1, 0).Content, "wide char preserved when damage hits col %d", damagedCol)
		require.Equal(t, 2, buf.CellAt(1, 0).Width)
		require.True(t, buf.CellAt(2, 0).IsZero())
		require.Equal(t, "b", buf.CellAt(3, 0).Content)
	}
}

func TestDrawSpanClipsWideCharacterAtVisibleEdge(t *testing.T) {
	buf := uv.NewBuffer(8, 1)
	for x := 0; x < 8; x++ {
		buf.SetCell(x, 0, &uv.Cell{Content: "X", Width: 1})
	}
	sub := NewRenderContext(buf, 8, 1, nil, nil, BuildContext{}, nil).SubContext(1, 0, 4, 1)
	sub.DrawSpan(0, 0, Span{
		Text:  "a日本語",
		Style: SpanStyle{Foreground: White, Background: Hex("#101020").WithAlpha(0.5)},
	}, Style{ForegroundColor: NewGradient(Red, Blue)})

	require.Equal(t, "X", buf.CellAt(0, 0).Content)
	require.Equal(t, "a", buf.CellAt(1, 0).Content)
	require.Equal(t, "日", buf.CellAt(2, 0).Content)
	require.True(t, buf.CellAt(3, 0).IsZero())
	require.Equal(t, " ", buf.CellAt(4, 0).Content)
	require.Equal(t, "X", buf.CellAt(5, 0).Content, "right neighbour outside visible bounds must not be clobbered")
}
