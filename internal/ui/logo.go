package ui

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// The name of the program in pixels. A character cell is about twice as high as it is wide, so one cell shows two pixels,
// one above the other.
var logoPixels = [...]string{
	"..................##.........",
	".............................",
	".#####....######..##...#####.",
	"##...##..##...##..##..##...##",
	"##.......##...##..##..##...##",
	"##.......##...##..##..##...##",
	"##...##..##...##..##..##...##",
	".#####....######..##...#####.",
}

const (
	logoWidth  = 29
	logoHeight = len(logoPixels) / 2 // lines of text
	logoDot    = 18                  // the column where the dot of the i begins
	logoSky    = 3                   // empty lines above, through which that dot falls
)

type rgb [3]float64

func (a rgb) blend(b rgb, t float64) rgb {
	t = min(max(t, 0), 1)
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func (a rgb) color() color.Color {
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", int(a[0]), int(a[1]), int(a[2])))
}

var (
	white = rgb{0xff, 0xff, 0xff}
	gray  = rgb{0x4e, 0x4e, 0x4e}
)

// The opening plays next to the list while that one loads, so nobody waits for it: a light runs over the letters and
// leaves them lit, and the dot falls into place.
const (
	introLight  = 480 * time.Millisecond // the light arrives at the right edge
	introDrop   = 260 * time.Millisecond // the dot appears
	introLanded = 600 * time.Millisecond
	introText   = 420 * time.Millisecond // the lines below begin to appear
	introLength = 720 * time.Millisecond
	introFrame  = 25 * time.Millisecond
)

// logo draws the name as it looks at a moment of the opening, below logoSky empty lines. muted draws it in gray.
func logo(at time.Duration, muted bool) []string {
	drop := -1
	if at >= introDrop {
		drop = dotOffset(float64(at-introDrop) / float64(introLanded-introDrop))
	}
	// pixel returns the colour at a place, counted from the top of the sky.
	pixel := func(x, y int) (rgb, bool) {
		y -= 2 * logoSky
		dot := x == logoDot || x == logoDot+1
		switch {
		case dot && y < 2 && drop >= 0:
			if y != -drop {
				return rgb{}, false
			}
		case y < 1 || logoPixels[y][x] != '#':
			return rgb{}, false
		}
		if muted {
			return gray, true
		}
		place := float64(x) / float64(logoWidth-1) * float64(len(logoColors)-1)
		i := min(int(place), len(logoColors)-2)
		c := logoColors[i].blend(logoColors[i+1], place-float64(i))
		if at >= introLength || y < 1 {
			return c, true
		}
		// The front of the light is 10 columns wide. Behind it the letters cool down to their own colour.
		front := float64(at)/float64(introLight)*float64(logoWidth+10) - float64(x)
		return night.blend(c.blend(white, 0.85*math.Exp(-math.Pow(front-9, 2)/40)), front/10), front > 0
	}
	lines := make([]string, logoSky+logoHeight)
	for row := range lines {
		var b strings.Builder
		for x := range logoWidth {
			upper, up := pixel(x, 2*row)
			lower, low := pixel(x, 2*row+1)
			st := lipgloss.NewStyle()
			switch {
			case up && low && upper == lower:
				b.WriteString(st.Foreground(upper.color()).Render("█"))
			case up && low:
				b.WriteString(st.Foreground(upper.color()).Background(lower.color()).Render("▀"))
			case up:
				b.WriteString(st.Foreground(upper.color()).Render("▀"))
			case low:
				b.WriteString(st.Foreground(lower.color()).Render("▄"))
			default:
				b.WriteByte(' ')
			}
		}
		lines[row] = b.String()
	}
	return lines
}

// dotOffset is the height of the falling dot in pixels: it falls ever faster and bounces once.
func dotOffset(t float64) int {
	const landing = 0.62
	switch {
	case t >= 1:
		return 0
	case t < landing:
		return int(math.Round(2 * logoSky * (1 - math.Pow(t/landing, 2))))
	}
	return int(math.Round(1.4 * math.Sin(math.Pi*(t-landing)/(1-landing))))
}
