package fxdemo

import (
	"testing"
	"time"

	t "github.com/darrenburns/terma"
	"github.com/stretchr/testify/require"
)

func TestMotionDemo(test *testing.T) {
	old := t.CurrentThemeName()
	t.SetTheme(t.ThemeNameRosePine)
	test.Cleanup(func() { t.SetTheme(old) })
	gallery := newGallery()
	d := gallery.release
	p := t.NewPilot(test, gallery, 80, 24)

	require.NotContains(test, p.ScreenText(), "Redesign")
	p.Advance(2 * time.Second)
	require.Contains(test, p.ScreenText(), "Redesign")
	p.Press("right")
	p.Advance(110 * time.Millisecond)
	p.AssertSnapshot("switch", "Tab indicator stretching right as build artifacts resolve")

	p.Advance(time.Second)
	require.Contains(test, p.ScreenText(), "linux")
	p.Click("release-tabs-checks")
	p.Advance(time.Second)
	require.Contains(test, p.ScreenText(), "Unit tests")
	p.Press("tab", "space")
	p.Advance(150 * time.Millisecond)
	require.True(test, d.tasks[0].check.IsChecked())
	p.AssertSnapshot("strike", "A short highlight leads the strikethrough on a checked task")
	p.Click("release-branch")
	p.Advance(time.Second)
	p.Press("tab")
	p.Advance(100 * time.Millisecond)
	p.AssertSnapshot("transfer", "Focus moves down from Branch to Tag")
	require.Equal(test, "release-tag", p.FocusedID())

	p.Press("f3")
	require.Contains(test, p.ScreenText(), "¼×")
	p.Press("f3", "f2")
	require.Contains(test, p.ScreenText(), "off")
	p.Resize(100, 30)
	box, ok := p.Bounds("release-task-1")
	require.True(test, ok)
	p.ClickAt(box.X+box.Width-3, box.Y)
	require.True(test, d.tasks[1].check.IsChecked())
	require.Contains(test, p.ScreenText(), "Unit tests")
}
