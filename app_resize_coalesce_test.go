package terma

import (
	"testing"

	uv "github.com/darrenburns/ultraviolet"
	"github.com/stretchr/testify/require"
)

func TestCoalesceWindowSize(t *testing.T) {
	ch := make(chan uv.Event, 8)
	ch <- uv.WindowPixelSizeEvent{Width: 1000, Height: 600}
	ch <- uv.WindowSizeEvent{Width: 110, Height: 30}
	ch <- uv.WindowPixelSizeEvent{Width: 1100, Height: 650}
	ch <- uv.WindowSizeEvent{Width: 120, Height: 35}
	ch <- uv.WindowPixelSizeEvent{Width: 1200, Height: 700}
	trailing := uv.KeyPressEvent(uv.Key{Code: 'j', Text: "j"})
	ch <- trailing

	latest, pixel, next := coalesceWindowSize(uv.WindowSizeEvent{Width: 100, Height: 25}, ch)
	require.Equal(t, uv.WindowSizeEvent{Width: 120, Height: 35}, latest)
	require.NotNil(t, pixel)
	require.Equal(t, uv.WindowPixelSizeEvent{Width: 1200, Height: 700}, *pixel)
	require.Equal(t, trailing, next)
}

func TestCoalesceWindowSizeEmptyChannel(t *testing.T) {
	ch := make(chan uv.Event, 1)
	latest, pixel, next := coalesceWindowSize(uv.WindowSizeEvent{Width: 80, Height: 24}, ch)
	require.Equal(t, uv.WindowSizeEvent{Width: 80, Height: 24}, latest)
	require.Nil(t, pixel)
	require.Nil(t, next)
}
