package main

import (
	"math"
	"strconv"
)

type RGB struct {
	R, G, B float64
}

func (c RGB) Scale(k float64) RGB {
	return RGB{c.R * k, c.G * k, c.B * k}
}

func (c RGB) Add(o RGB) RGB {
	return RGB{c.R + o.R, c.G + o.G, c.B + o.B}
}

func (c RGB) Mul(o RGB) RGB {
	return RGB{c.R * o.R, c.G * o.G, c.B * o.B}
}

func lerpRGB(a, b RGB, t float64) RGB {
	return RGB{
		a.R + (b.R-a.R)*t,
		a.G + (b.G-a.G)*t,
		a.B + (b.B-a.B)*t,
	}
}

func mixRGB(a, b RGB, t float64) RGB {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return lerpRGB(a, b, t)
}

func fract(x float64) float64 {
	return x - math.Floor(x)
}

func smoothstep(a, b, x float64) float64 {
	if a == b {
		if x < a {
			return 0
		}
		return 1
	}
	t := clamp01((x - a) / (b - a))
	return t * t * (3 - 2*t)
}

func tri(x float64) float64 {
	x = fract(x)
	if x < 0.5 {
		return x * 2
	}
	return (1 - x) * 2
}

func gauss(dist, sigma float64) float64 {
	return math.Exp(-(dist * dist) / (2 * sigma * sigma))
}

func hsv(h, s, v float64) RGB {
	h = fract(h) * 6
	i := math.Floor(h)
	f := h - i
	p := v * (1 - s)
	q := v * (1 - s*f)
	t := v * (1 - s*(1-f))
	switch int(i) % 6 {
	case 0:
		return RGB{v, t, p}
	case 1:
		return RGB{q, v, p}
	case 2:
		return RGB{p, v, t}
	case 3:
		return RGB{p, q, v}
	case 4:
		return RGB{t, p, v}
	default:
		return RGB{v, p, q}
	}
}

// Deterministic smooth 1D value noise in [-1,1].
func hash1(n int) float64 {
	x := math.Sin(float64(n)*127.1+311.7) * 43758.5453123
	return x - math.Floor(x)
}

func noise1(x float64) float64 {
	i := math.Floor(x)
	f := x - i
	u := f * f * (3 - 2*f)
	a := hash1(int(i))
	b := hash1(int(i) + 1)
	return (a+(b-a)*u)*2 - 1
}

func fbm(x float64) float64 {
	return noise1(x)*0.6 + noise1(x*2.13+17.1)*0.3 + noise1(x*4.31+41.7)*0.1
}

type paletteStop struct {
	Pos float64
	C   RGB
}

type Palette struct {
	Name  string
	Stops []paletteStop
}

func hexRGB(s string) RGB {
	v, _ := strconv.ParseUint(s, 16, 32)
	return RGB{
		float64((v>>16)&0xff) / 255,
		float64((v>>8)&0xff) / 255,
		float64(v&0xff) / 255,
	}
}

func gradient(colors ...string) []paletteStop {
	stops := make([]paletteStop, len(colors))
	for i, c := range colors {
		p := 0.0
		if len(colors) > 1 {
			p = float64(i) / float64(len(colors)-1)
		}
		stops[i] = paletteStop{Pos: p, C: hexRGB(c)}
	}
	return stops
}

func (p Palette) At(x float64) RGB {
	n := len(p.Stops)
	if n == 0 {
		return RGB{}
	}
	if n == 1 {
		return p.Stops[0].C
	}
	x = fract(x)
	// Last stop at 1.0 would never be reached; wrap from last to first.
	if x >= p.Stops[n-1].Pos {
		span := 1 - p.Stops[n-1].Pos + p.Stops[0].Pos
		if span <= 0 {
			return p.Stops[n-1].C
		}
		t := (x - p.Stops[n-1].Pos) / span
		return lerpRGB(p.Stops[n-1].C, p.Stops[0].C, t)
	}
	for i := 0; i < n-1; i++ {
		a, b := p.Stops[i], p.Stops[i+1]
		if x >= a.Pos && x <= b.Pos {
			span := b.Pos - a.Pos
			if span <= 0 {
				return b.C
			}
			return lerpRGB(a.C, b.C, (x-a.Pos)/span)
		}
	}
	return p.Stops[0].C
}

var builtinPalettes = []Palette{
	{Name: "Default", Stops: nil},
	{Name: "Rainbow", Stops: gradient("ff0000", "ff8c00", "ffff00", "00ff44", "00d4ff", "2b5cff", "b14dff")},
	{Name: "Ocean", Stops: gradient("001a4d", "0047ab", "00a8e8", "48e5d0", "b8fff4")},
	{Name: "Lava", Stops: gradient("1a0000", "7f0000", "ff3000", "ffb300", "fff3b0")},
	{Name: "Forest", Stops: gradient("001a0a", "005c2e", "00a854", "63e06b", "d8ffc4")},
	{Name: "Sunset", Stops: gradient("2b1055", "b5179e", "ff4e50", "fc913a", "ffd166")},
	{Name: "Aurora", Stops: gradient("001b2e", "00ffc8", "00b3ff", "4d7cff", "b14dff", "ff5fd2")},
	{Name: "Party", Stops: gradient("ff00a8", "00e5ff", "ffe600", "00ff66", "ff00a8")},
	{Name: "Cloud", Stops: gradient("141428", "3a4a8a", "6a7cff", "b0c4de", "ffffff")},
	{Name: "Fire", Stops: gradient("000000", "4d0000", "b30000", "ff3000", "ffcc00", "ffffff")},
	{Name: "Retro", Stops: gradient("ff0040", "ff8c00", "ffe600", "00ff88", "00b3ff")},
	{Name: "Candy", Stops: gradient("ff5fa2", "ffb3c8", "a46bff", "6be7ff", "ff5fa2")},
	{Name: "Neon", Stops: gradient("ff00ff", "8b00ff", "00ffff", "00ff66", "ffff00")},
	{Name: "Pastel", Stops: gradient("ffd1dc", "c1e1ff", "c9f7d4", "fff3b0", "e6d4ff")},
	{Name: "Ice", Stops: gradient("001133", "2b6cff", "9fd8ff", "ffffff", "9fd8ff")},
	{Name: "Ember", Stops: gradient("0a0000", "b30000", "ff6a00", "ffbf00", "fff0c0")},
	{Name: "Sakura", Stops: gradient("2a001a", "ff7aa2", "ffc2d1", "fff0f5", "ff7aa2")},
	{Name: "Cyberpunk", Stops: gradient("0d0221", "ff007a", "00e5ff", "ffe600", "ff007a")},
	{Name: "Deep Sea", Stops: gradient("000814", "003566", "00a8e8", "48cae4", "caf0f8")},
	{Name: "Peach", Stops: gradient("331100", "ff7b54", "ffb26b", "ffe3a3", "ff7b54")},
	{Name: "Mint", Stops: gradient("002b20", "00c896", "7bffd4", "e6fff7", "7bffd4")},
	{Name: "Galaxy", Stops: gradient("0b001a", "3a0ca3", "7209b7", "f72585", "4cc9f0", "0b001a")},
	{Name: "Autumn", Stops: gradient("2b0f00", "a33b00", "ff8c00", "ffd166", "a33b00")},
	{Name: "Mono", Stops: gradient("000000", "808080", "ffffff", "808080")},
	{Name: "Warm White", Stops: gradient("ffb35c", "ffd7a8", "fff2dc")},
	{Name: "Cool White", Stops: gradient("9db8ff", "d8e8ff", "ffffff")},
}

func paletteFor(seg *Segment) Palette {
	if seg.Pal > 0 && seg.Pal < len(builtinPalettes) {
		return builtinPalettes[seg.Pal]
	}
	colors := make([]Color, 0, 3)
	for _, c := range seg.Col {
		if c[0]+c[1]+c[2] > 0 {
			colors = append(colors, c)
		}
	}
	if len(colors) == 0 {
		colors = append(colors, Color{255, 160, 40})
	}
	stops := make([]paletteStop, len(colors))
	for i, c := range colors {
		p := 0.0
		if len(colors) > 1 {
			p = float64(i) / float64(len(colors))
		}
		stops[i] = paletteStop{Pos: p, C: c.RGB()}
	}
	return Palette{Name: "Default", Stops: stops}
}

// paletteList returns palette names in WLED API order (index == palette ID).
func paletteList() []string {
	out := make([]string, len(builtinPalettes))
	for i, p := range builtinPalettes {
		out[i] = p.Name
	}
	return out
}
