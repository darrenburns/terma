package fxdemo

import (
	t "github.com/darrenburns/terma"
	"github.com/darrenburns/terma/fx"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestGallerySwitch(test *testing.T) {
	theme := t.CurrentThemeName()
	reduced := fx.ReducedMotion()
	g := newGallery()
	defer g.Leave()
	p := t.NewPilot(test, g, 80, 24)
	p.Click("release-task-0")
	p.Press("f6")
	require.True(test, g.review.Peek(), p.ScreenText())
	p.Press("1")
	require.True(test, g.studio.beaconCue.IsRunning(), p.ScreenText())
	p.Resize(120, 34)
	p.Press("space")
	p.Advance(250 * time.Millisecond)
	require.NotNil(test, g.studio.tourAnim)
	p.Click("fx-release")
	require.Equal(test, "release-tabs", p.FocusedID())
	require.True(test, g.release.tasks[0].check.IsChecked())
	require.Nil(test, g.studio.tourAnim)
	require.Equal(test, theme, t.CurrentThemeName())
	p.Advance(2 * time.Second)
	require.False(test, p.HasActiveAnimations())
	p.Click("fx-review")
	p.Press("r", "f6")
	require.False(test, g.review.Peek())
	require.Equal(test, reduced, fx.ReducedMotion())
}
