// Command icongen renders build/appicon.png — a sunburst-donut mark on a dark
// rounded background, matching the DiskViewer UI. Run from the repo root:
//
//	cd tools/icongen && go run . ../../build/appicon.png
package main

import (
	"math"
	"os"

	"github.com/fogleman/gg"
)

const (
	size = 1024.0
)

// hslToRGB converts HSL (h in degrees, s/l in 0..1) to RGB in 0..1.
func hslToRGB(h, s, l float64) (float64, float64, float64) {
	c := (1 - math.Abs(2*l-1)) * s
	hp := math.Mod(h/60, 6)
	x := c * (1 - math.Abs(math.Mod(hp, 2)-1))
	var r, g, b float64
	switch {
	case hp < 1:
		r, g, b = c, x, 0
	case hp < 2:
		r, g, b = x, c, 0
	case hp < 3:
		r, g, b = 0, c, x
	case hp < 4:
		r, g, b = 0, x, c
	case hp < 5:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := l - c/2
	return r + m, g + m, b + m
}

// ring draws an annular segment (donut slice) from a0 to a1.
func ring(dc *gg.Context, cx, cy, rIn, rOut, a0, a1 float64) {
	dc.NewSubPath()
	dc.DrawArc(cx, cy, rOut, a0, a1)
	dc.DrawArc(cx, cy, rIn, a1, a0)
	dc.ClosePath()
}

func main() {
	out := "../../build/appicon.png"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}

	dc := gg.NewContext(int(size), int(size))
	cx, cy := size/2, size/2

	// --- background: rounded square with a vertical dark gradient ---
	radius := size * 0.225
	bg := gg.NewLinearGradient(0, 0, 0, size)
	bg.AddColorStop(0, mustColor(0x1a1f30))
	bg.AddColorStop(1, mustColor(0x0a0c14))
	dc.DrawRoundedRectangle(0, 0, size, size, radius)
	dc.SetFillStyle(bg)
	dc.Fill()

	// soft radial glow behind the mark
	glow := gg.NewRadialGradient(cx, cy*0.82, 0, cx, cy*0.82, size*0.6)
	glow.AddColorStop(0, mustColorA(0x6e8bff, 0.30))
	glow.AddColorStop(1, mustColorA(0x6e8bff, 0.0))
	dc.DrawRoundedRectangle(0, 0, size, size, radius)
	dc.SetFillStyle(glow)
	dc.Fill()

	// --- sunburst donut ---
	// Branch hues mirror the app palette; weights give organic segment widths.
	hues := []float64{205, 280, 330, 15, 40, 150, 185, 255}
	weights := []float64{0.20, 0.16, 0.07, 0.13, 0.09, 0.15, 0.10, 0.10}
	total := 0.0
	for _, w := range weights {
		total += w
	}

	rIn, rOut := size*0.19, size*0.452
	gap := 0.02           // radians between segments
	start := -math.Pi / 2 // begin at 12 o'clock

	for i, w := range weights {
		span := (w / total) * (2 * math.Pi)
		a0 := start + gap/2
		a1 := start + span - gap/2
		start += span

		// One ring per segment, filled with a radial gradient that darkens
		// toward the hub and brightens at the rim — the app's glossy arc look.
		rin0, gin0, bin0 := hslToRGB(hues[i], 0.66, 0.50)
		rout0, gout0, bout0 := hslToRGB(hues[i], 0.78, 0.68)
		grad := gg.NewRadialGradient(cx, cy, rIn, cx, cy, rOut)
		grad.AddColorStop(0, colorRGBA{rin0, gin0, bin0, 1})
		grad.AddColorStop(1, colorRGBA{rout0, gout0, bout0, 1})

		ring(dc, cx, cy, rIn, rOut, a0, a1)
		dc.SetFillStyle(grad)
		dc.Fill()
	}

	// top-left sheen across the whole mark for a glossy feel
	sheen := gg.NewLinearGradient(cx-rOut, cy-rOut, cx+rOut, cy+rOut)
	sheen.AddColorStop(0, mustColorA(0xffffff, 0.20))
	sheen.AddColorStop(0.5, mustColorA(0xffffff, 0.0))
	dc.DrawCircle(cx, cy, rOut)
	dc.SetFillStyle(sheen)
	dc.Fill()

	// --- center hub ---
	hub := gg.NewRadialGradient(cx, cy-20, 0, cx, cy, rIn)
	hub.AddColorStop(0, mustColor(0x222a40))
	hub.AddColorStop(1, mustColor(0x10131e))
	dc.DrawCircle(cx, cy, rIn-size*0.012)
	dc.SetFillStyle(hub)
	dc.Fill()

	if err := dc.SavePNG(out); err != nil {
		panic(err)
	}
}

func mustColor(hex int) (c colorRGBA) {
	return colorRGBA{float64((hex>>16)&0xff) / 255, float64((hex>>8)&0xff) / 255, float64(hex&0xff) / 255, 1}
}
func mustColorA(hex int, a float64) colorRGBA {
	c := mustColor(hex)
	c.A = a
	return c
}

// colorRGBA implements color.Color for gradient stops.
type colorRGBA struct{ R, G, B, A float64 }

func (c colorRGBA) RGBA() (r, g, b, a uint32) {
	return uint32(c.R*c.A*65535), uint32(c.G*c.A*65535), uint32(c.B*c.A*65535), uint32(c.A * 65535)
}
