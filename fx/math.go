package fx

import (
	"math"

	t "github.com/darrenburns/terma"
)

// cellAspect approximates the visual height-to-width ratio of monospace
// terminal cells so radial waves, diagonals, and perimeter speeds feel even.
const cellAspect = 2.15

func clamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func smoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	u := clamp01((x - edge0) / (edge1 - edge0))
	return u * u * (3 - 2*u)
}

func easeOutCubic(x float64) float64 {
	u := 1 - clamp01(x)
	return 1 - u*u*u
}

func easeOutQuad(x float64) float64 {
	u := 1 - clamp01(x)
	return 1 - u*u
}

func easeInOutSine(x float64) float64 {
	return 0.5 * (1 - math.Cos(math.Pi*clamp01(x)))
}

func gaussian(d, sigma float64) float64 {
	if sigma <= 0 {
		return 0
	}
	return math.Exp(-(d * d) / (2 * sigma * sigma))
}

// radialDist returns an aspect-corrected elliptical distance from (cx, cy) in
// normalized width coordinates so ripples stay visually round on both wide
// cards and compact 2-row sidebar items.
func radialDist(w, h, x, y int, cx, cy float64) float64 {
	fw := math.Max(1, float64(w-1))
	fh := math.Max(1, float64(h-1))
	dx := (float64(x) - cx*fw) / fw
	dy := (float64(y) - cy*fh) * (cellAspect * 0.52) / fw
	return math.Hypot(dx, dy)
}

// perimeterPos returns clockwise distance from the top-left corner along the
// outer rectangle edge plus total visual perimeter length. Vertical steps count
// as 2 cells to match terminal cell aspect ratios.
func perimeterPos(w, h, x, y int) (pos, length float64, onEdge bool) {
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	fw, fh := float64(max(0, w-1)), float64(max(0, h-1))
	length = 2*fw + 4*fh
	fx, fy := float64(x), float64(y)
	switch {
	case y == 0:
		return fx, length, true
	case x == w-1:
		return fw + 2*fy, length, true
	case y == h-1:
		return fw + 2*fh + (fw - fx), length, true
	case x == 0:
		return 2*fw + 2*fh + 2*(fh-fy), length, true
	}
	return 0, length, false
}

// themeCrest returns a slightly brighter specular highlight derived from tint
// and the theme's foreground on dark themes, or a crisper saturated ink tint on
// light themes where blending toward white would wash out.
func themeCrest(tint t.Color, theme t.ThemeData, lift float64) t.Color {
	if !tint.IsSet() {
		return tint
	}
	if theme.IsLight {
		if theme.Text.IsSet() {
			return tint.Blend(theme.Text, lift*0.35)
		}
		return tint.Darken(lift * 0.25)
	}
	if theme.Text.IsSet() {
		return tint.Blend(theme.Text, lift)
	}
	return tint.Lighten(lift * 0.5)
}
