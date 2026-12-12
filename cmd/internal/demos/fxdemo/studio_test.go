package fxdemo

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	t "github.com/darrenburns/terma"
	"github.com/darrenburns/terma/fx"
	"github.com/stretchr/testify/require"
)

func TestAsideFXStudioTriggersAndSettles(tt *testing.T) {
	fx.SetReducedMotion(false)
	for _, size := range [][2]int{{120, 34}, {76, 28}} {
		tt.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(tt *testing.T) {
			app := newStudioApp()
			app.awaitingShimmer.Stop() // Keep baseline deterministic for buffer diffing.
			p := t.NewPilot(tt, app, size[0], size[1])

			checkKey := func(key string, cue *fx.Cue, sampleAt time.Duration, settleAt time.Duration) {
				tt.Helper()
				p.Press(key)
				require.True(tt, cue.IsRunning(), "key %q should start cue", key)

				// Snapshot resting frame after switching state (e.g. pending->awaiting).
				// First sample mid-animation, then verify settling at completion.
				p.Advance(sampleAt)
				mid := p.Buffer().Clone()
				p.Advance(settleAt)
				require.False(tt, cue.IsRunning(), "cue for %q must settle", key)
				rest := p.Buffer().Clone()
				require.Greater(tt, t.CompareBuffers(mid, rest, size[0], size[1]).MismatchedCells, 5,
					"expected visible motion for key %q", key)
			}

			checkKey("1", app.beaconCue, 140*time.Millisecond, 700*time.Millisecond)
			checkKey("2", app.ascentCue, 240*time.Millisecond, 800*time.Millisecond)
			checkKey("3", app.glintCue, 180*time.Millisecond, 600*time.Millisecond)
			checkKey("4", app.unveilCue, 90*time.Millisecond, 500*time.Millisecond)
			checkKey("5", app.prismCue, 320*time.Millisecond, 1700*time.Millisecond)

			// Cycle theme to light Washi and verify reduced motion cleanly skips cues.
			p.Press("t")
			require.Equal(tt, "washi", studioThemes[app.themeIdx.Peek()].Name)
			p.Press("r")
			require.True(tt, fx.ReducedMotion())
			p.Press("1")
			require.False(tt, app.beaconCue.IsRunning())
			p.Press("r")
			require.False(tt, fx.ReducedMotion())
		})
	}
}

// TestGenerateStudioEvidenceSVGs optionally emits crisp mid-animation SVGs when
// GENERATE_FX_EVIDENCE=<dir> is set so we can inspect exact frames across dark
// (Lantern) and light (Washi) themes alongside live terma-browser screenshots.
func TestGenerateStudioEvidenceSVGs(tt *testing.T) {
	outDir := os.Getenv("GENERATE_FX_EVIDENCE")
	if outDir == "" {
		tt.Skip("set GENERATE_FX_EVIDENCE=<dir> to render motion frame SVGs")
	}
	require.NoError(tt, os.MkdirAll(outDir, 0o755))
	fx.SetReducedMotion(false)

	const cols, rows = 120, 34

	capture := func(themeName string, themeIdx int) {
		tt.Run(themeName, func(tt *testing.T) {
			app := newStudioApp()
			app.themeIdx.Set(themeIdx)
			t.SetTheme(studioThemes[themeIdx].Name)
			app.awaitingShimmer.Stop()
			p := t.NewPilot(tt, app, cols, rows)

			writeSVG := func(name string) {
				opts := t.DefaultSVGOptions()
				opts.Background = studioThemes[themeIdx].Background
				svg := t.BufferToSVG(p.Buffer(), cols, rows, opts)
				require.NoError(tt, os.WriteFile(filepath.Join(outDir, name+".svg"), []byte(svg), 0o644))
			}

			// Rest state
			writeSVG(themeName + "_00_rest")

			// 1. Beacon frames
			p.Press("1")
			p.Advance(110 * time.Millisecond)
			writeSVG(themeName + "_01_beacon_open")
			p.Advance(140 * time.Millisecond)
			writeSVG(themeName + "_01_beacon_peak")
			p.Advance(600 * time.Millisecond)

			// 2. Ascent frames
			p.Press("2")
			p.Advance(190 * time.Millisecond)
			writeSVG(themeName + "_02_ascent_climb")
			p.Advance(270 * time.Millisecond)
			writeSVG(themeName + "_02_ascent_converge")
			p.Advance(550 * time.Millisecond)

			// 3. Glint frames
			p.Press("3")
			p.Advance(160 * time.Millisecond)
			writeSVG(themeName + "_03_glint_sweep")
			p.Advance(140 * time.Millisecond)
			writeSVG(themeName + "_03_glint_crest")
			p.Advance(450 * time.Millisecond)

			// 4. Unveil frames
			p.Press("4")
			p.Advance(110 * time.Millisecond)
			writeSVG(themeName + "_04_unveil_mid")
			p.Advance(120 * time.Millisecond)
			writeSVG(themeName + "_04_unveil_settle")
			p.Advance(350 * time.Millisecond)

			// 5. Prism ceiling benchmark
			p.Press("5")
			p.Advance(300 * time.Millisecond)
			writeSVG(themeName + "_05_prism_ripple")
			p.Advance(1700 * time.Millisecond)
		})
	}

	capture("lantern", 0)
	capture("washi", 1)

	// Also capture an animated sequence of frames for GIF generation (Lantern)
	tt.Run("reel", func(tt *testing.T) {
		gifDir := filepath.Join(outDir, "frames")
		require.NoError(tt, os.MkdirAll(gifDir, 0o755))
		app := newStudioApp()
		app.awaitingShimmer.Stop()
		p := t.NewPilot(tt, app, cols, rows)

		frameIdx := 0
		record := func(step time.Duration, count int) {
			opts := t.DefaultSVGOptions()
			opts.Background = studioThemes[0].Background
			for range count {
				svg := t.BufferToSVG(p.Buffer(), cols, rows, opts)
				name := fmt.Sprintf("frame_%03d.svg", frameIdx)
				require.NoError(tt, os.WriteFile(filepath.Join(gifDir, name), []byte(svg), 0o644))
				frameIdx++
				p.Advance(step)
			}
		}

		// Brief rest -> Beacon -> Ascent -> Glint -> Unveil -> Prism
		record(80*time.Millisecond, 3)
		p.Press("1")
		record(45*time.Millisecond, 16)
		record(80*time.Millisecond, 2)
		p.Press("2")
		record(50*time.Millisecond, 18)
		record(80*time.Millisecond, 2)
		p.Press("3")
		record(45*time.Millisecond, 15)
		record(80*time.Millisecond, 2)
		p.Press("4")
		record(40*time.Millisecond, 13)
		record(80*time.Millisecond, 2)
		p.Press("5")
		record(65*time.Millisecond, 26)
		record(100*time.Millisecond, 4)
	})
}
