package main

import (
	"math"
	"math/rand"
	"time"
)

type fxState struct {
	fx   int
	rng  *rand.Rand
	vals map[string]float64
	arrs map[string][]float64
}

func (s *Segment) state() *fxState {
	if s.st == nil || s.st.fx != s.Fx {
		s.st = &fxState{
			fx:   s.Fx,
			rng:  rand.New(rand.NewSource(time.Now().UnixNano() + int64(s.ID)*7919)),
			vals: make(map[string]float64),
			arrs: make(map[string][]float64),
		}
	}
	return s.st
}

func (st *fxState) arr(name string, n int) []float64 {
	a, ok := st.arrs[name]
	if !ok || len(a) != n {
		a = make([]float64, n)
		st.arrs[name] = a
	}
	return a
}

type fxCtx struct {
	n     int
	t     float64
	dt    float64
	speed float64
	inten float64
	pal   Palette
	col   []RGB
	st    *fxState
	out   []RGB
}

func (f *fxCtx) set(i int, c RGB) {
	if i >= 0 && i < f.n {
		f.out[i] = c
	}
}

func (f *fxCtx) setK(i int, c RGB, k float64) {
	if i >= 0 && i < f.n {
		f.out[i] = c.Scale(k)
	}
}

func (f *fxCtx) pos(i int) float64 {
	if f.n <= 1 {
		return 0
	}
	return float64(i) / float64(f.n)
}

func circDist(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 0.5 {
		d = 1 - d
	}
	return d
}

type effectDef struct {
	Name string
	Fn   func(*fxCtx)
}

func fillSolid(f *fxCtx, c RGB) {
	for i := 0; i < f.n; i++ {
		f.set(i, c)
	}
}

var effects = []effectDef{
	{"Solid", func(f *fxCtx) { fillSolid(f, f.col[0]) }},
	{"Breathe", func(f *fxCtx) {
		k := 0.5 - 0.5*math.Cos(2*math.Pi*f.t*0.18*f.speed)
		fillSolid(f, f.col[0].Scale(0.04+0.96*k))
	}},
	{"Blink", func(f *fxCtx) {
		period := 1.4 / f.speed
		ph := fract(f.t / period)
		k := smoothstep(0, 0.02, ph) * (1 - smoothstep(0.42, 0.50, ph))
		fillSolid(f, f.col[0].Scale(k))
	}},
	{"Wipe", func(f *fxCtx) {
		head := 0.5 - 0.5*math.Cos(2*math.Pi*f.t*0.20*f.speed)
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			k := 1 - smoothstep(head, head+0.05, p)
			f.set(i, f.pal.At(p).Scale(k))
		}
	}},
	{"Wipe Random", func(f *fxCtx) {
		head := 0.5 - 0.5*math.Cos(2*math.Pi*f.t*0.18*f.speed)
		cycle := int(f.t * 0.18 * f.speed)
		c := f.pal.At(hash1(cycle*37 + 11))
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			k := 1 - smoothstep(head, head+0.05, p)
			f.set(i, c.Scale(k*(0.55+0.45*p)))
		}
	}},
	{"Sweep", func(f *fxCtx) {
		pos := 0.5 - 0.5*math.Cos(2*math.Pi*f.t*0.16*f.speed)
		c := f.pal.At(pos)
		for i := 0; i < f.n; i++ {
			d := circDist(f.pos(i), pos)
			f.setK(i, c, gauss(d, 0.075))
		}
	}},
	{"Dynamic", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			k := 0.5 + 0.5*math.Sin(2*math.Pi*(p*2+f.t*0.22*f.speed))
			f.set(i, f.pal.At(p*0.8+f.t*0.06).Scale(0.12+0.88*k))
		}
	}},
	{"Colorloop", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			f.set(i, hsv(f.pos(i)*0.5+f.t*0.045*f.speed, 1, 1))
		}
	}},
	{"Rainbow", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			f.set(i, hsv(f.pos(i)+f.t*0.05*f.speed, 1, 1))
		}
	}},
	{"Scan", func(f *fxCtx) {
		pos := tri(f.t * 0.22 * f.speed)
		for i := 0; i < f.n; i++ {
			f.set(i, f.col[0].Scale(gauss(circDist(f.pos(i), pos), 0.055)))
		}
	}},
	{"Dual Scan", func(f *fxCtx) {
		pos := tri(f.t * 0.22 * f.speed)
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			k := gauss(circDist(p, pos), 0.05) + gauss(circDist(p, 1-pos), 0.05)
			f.setK(i, f.pal.At(p), k)
		}
	}},
	{"Theater", func(f *fxCtx) {
		ph := f.t * 1.1 * f.speed
		for i := 0; i < f.n; i++ {
			x := fract(f.pos(i)*3 - ph)
			k := smoothstep(0, 0.08, x) * (1 - smoothstep(0.22, 0.38, x))
			f.setK(i, f.col[0], k)
		}
	}},
	{"Theater Rainbow", func(f *fxCtx) {
		ph := f.t * 1.1 * f.speed
		for i := 0; i < f.n; i++ {
			x := fract(f.pos(i)*3 - ph)
			k := smoothstep(0, 0.08, x) * (1 - smoothstep(0.22, 0.38, x))
			f.setK(i, hsv(f.pos(i)+f.t*0.05, 1, 1), k)
		}
	}},
	{"Running", func(f *fxCtx) {
		head := fract(f.t * 0.22 * f.speed)
		for i := 0; i < f.n; i++ {
			d := fract(head - f.pos(i))
			k := smoothstep(0, 0.04, d) * (1 - smoothstep(0.20, 0.28, d))
			f.setK(i, f.pal.At(f.pos(i)*0.8+head), k)
		}
	}},
	{"Saw", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			k := fract(f.pos(i) - f.t*0.28*f.speed)
			f.set(i, f.pal.At(k).Scale(0.08+0.92*k))
		}
	}},
	{"Twinkle", func(f *fxCtx) {
		a := f.st.arr("tw", f.n)
		rate := 3 + 5*f.inten
		for i := range a {
			a[i] *= math.Exp(-f.dt * (2.2 + 3*(1-f.inten)))
			if f.st.rng.Float64() < f.dt*rate/float64(f.n) {
				a[i] = 1
			}
		}
		for i := 0; i < f.n; i++ {
			k := a[i] * a[i]
			f.setK(i, f.pal.At(f.pos(i)+f.t*0.02), k)
		}
	}},
	{"Dissolve", func(f *fxCtx) {
		cr := f.st.arr("cr", f.n)
		cg := f.st.arr("cg", f.n)
		cb := f.st.arr("cb", f.n)
		dr := f.st.arr("dr", f.n)
		dg := f.st.arr("dg", f.n)
		db := f.st.arr("db", f.n)
		if f.st.vals["dissolve_init"] == 0 {
			for i := 0; i < f.n; i++ {
				c := f.pal.At(f.pos(i))
				cr[i], cg[i], cb[i] = c.R, c.G, c.B
				dr[i], dg[i], db[i] = c.R, c.G, c.B
			}
			f.st.vals["dissolve_init"] = 1
		}
		for i := 0; i < f.n; i++ {
			if f.st.rng.Float64() < f.dt*2.2*f.speed {
				c := f.pal.At(f.st.rng.Float64())
				dr[i], dg[i], db[i] = c.R, c.G, c.B
			}
			k := 1 - math.Exp(-f.dt*4)
			cr[i] += (dr[i] - cr[i]) * k
			cg[i] += (dg[i] - cg[i]) * k
			cb[i] += (db[i] - cb[i]) * k
			f.set(i, RGB{cr[i], cg[i], cb[i]})
		}
	}},
	{"Sparkle", func(f *fxCtx) {
		a := f.st.arr("sp", f.n)
		for i := range a {
			a[i] *= math.Exp(-f.dt * 5)
			if f.st.rng.Float64() < f.dt*6*f.inten/float64(f.n) {
				a[i] = 1
			}
		}
		for i := 0; i < f.n; i++ {
			f.set(i, RGB{1, 1, 1}.Scale(a[i]*a[i]))
		}
	}},
	{"Sparkle Rainbow", func(f *fxCtx) {
		a := f.st.arr("spr", f.n)
		for i := range a {
			a[i] *= math.Exp(-f.dt * 4.5)
			if f.st.rng.Float64() < f.dt*5*f.inten/float64(f.n) {
				a[i] = 1
			}
		}
		for i := 0; i < f.n; i++ {
			f.setK(i, hsv(f.pos(i)+f.t*0.08, 1, 1), a[i]*a[i])
		}
	}},
	{"Strobe", func(f *fxCtx) {
		ph := fract(f.t * 3 * f.speed)
		k := smoothstep(0, 0.015, ph) * (1 - smoothstep(0.05, 0.12, ph))
		fillSolid(f, f.col[0].Scale(k))
	}},
	{"Bouncing Balls", func(f *fxCtx) {
		balls := 3
		for b := 0; b < balls; b++ {
			pk := "p" + string(rune('0'+b))
			vk := "v" + string(rune('0'+b))
			p, ok := f.st.vals[pk]
			if !ok {
				p = 0.15 + 0.7*float64(b)/float64(balls-1)
			}
			v := f.st.vals[vk]
			v += (-0.9) * f.dt
			p += v * f.dt * f.speed
			if p < 0.05 {
				p = 0.05
				v = -v * 0.82
			}
			if p > 0.95 {
				p = 0.95
				v = -v * 0.82
			}
			f.st.vals[pk] = p
			f.st.vals[vk] = v
			c := f.pal.At(float64(b) / float64(balls))
			for i := 0; i < f.n; i++ {
				d := circDist(f.pos(i), p)
				f.out[i] = f.out[i].Add(c.Scale(gauss(d, 0.055)))
			}
		}
	}},
	{"Sinelon", func(f *fxCtx) {
		pos := 0.5 + 0.5*math.Sin(2*math.Pi*f.t*0.26*f.speed)
		c := f.pal.At(f.t * 0.04)
		for i := 0; i < f.n; i++ {
			d := circDist(f.pos(i), pos)
			f.setK(i, c, gauss(d, 0.09))
		}
	}},
	{"Plasma", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			v := math.Sin(p*12.56+f.t*1.3*f.speed) +
				math.Sin(p*18.84-f.t*0.85*f.speed+1.3) +
				math.Sin((p+f.t*0.2)*31.4)
			v /= 3
			c := f.pal.At(v*0.5 + 0.5)
			f.setK(i, c, 0.42+0.58*(v*0.5+0.5))
		}
	}},
	{"Ripple", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			d := math.Abs(p - 0.5)
			v := math.Sin(d*26 - f.t*4.5*f.speed)
			k := (v*0.5 + 0.5) * gauss(d, 0.32)
			f.setK(i, f.pal.At(d*1.8), k)
		}
	}},
	{"Flow", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			v := 0.5 + 0.5*math.Sin(p*8+f.t*0.55*f.speed+2*noise1(p*3+f.t*0.12))
			f.setK(i, f.pal.At(v), 0.35+0.65*v)
		}
	}},
	{"Meteor", func(f *fxCtx) {
		head := fract(f.t * 0.22 * f.speed)
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			d := fract(head - p)
			k := 0.0
			if d < 0.45 {
				k = math.Exp(-d / 0.09)
			}
			f.setK(i, f.pal.At(p*0.4+f.t*0.03), k)
		}
	}},
	{"Chase", func(f *fxCtx) {
		ph := f.t * 0.8 * f.speed
		for i := 0; i < f.n; i++ {
			x := fract(f.pos(i)*2 - ph)
			k := smoothstep(0, 0.10, x) * (1 - smoothstep(0.30, 0.48, x))
			f.setK(i, f.col[0], k)
		}
	}},
	{"Chase Rainbow", func(f *fxCtx) {
		ph := f.t * 0.8 * f.speed
		for i := 0; i < f.n; i++ {
			x := fract(f.pos(i)*2 - ph)
			k := smoothstep(0, 0.10, x) * (1 - smoothstep(0.30, 0.48, x))
			f.setK(i, hsv(f.pos(i)*2+f.t*0.05, 1, 1), k)
		}
	}},
	{"Rainbow Runner", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			k := 0.25 + 0.75*(0.5+0.5*math.Sin(2*math.Pi*(p*2-f.t*0.3*f.speed)))
			f.set(i, hsv(p+f.t*0.06, 1, 1).Scale(k))
		}
	}},
	{"Fire", func(f *fxCtx) {
		heat := f.st.arr("heat", f.n)
		cool := 0.05 + 0.11*(1-f.inten)
		for i := range heat {
			heat[i] -= f.dt * cool * (0.35 + heat[i])
			if heat[i] < 0 {
				heat[i] = 0
			}
		}
		for i := f.n - 1; i > 0; i-- {
			heat[i] = (heat[i]*2 + heat[i-1]) / 3
		}
		sparks := f.dt * (6 + 18*f.inten) * f.speed
		for sparks > 0 {
			if sparks < 1 && f.st.rng.Float64() > sparks {
				break
			}
			heat[f.st.rng.Intn(f.n)] = 0.85 + 0.15*f.st.rng.Float64()
			sparks--
		}
		for i := 0; i < f.n; i++ {
			k := clamp01(heat[i])
			f.set(i, f.pal.At(k).Scale(k))
		}
	}},
	{"Rain", func(f *fxCtx) {
		a := f.st.arr("rain", f.n)
		for i := f.n - 1; i > 0; i-- {
			a[i] = a[i-1] * 0.94
		}
		a[0] *= 0.7
		if f.st.rng.Float64() < f.dt*(4+8*f.inten)*f.speed {
			a[0] = 1
		}
		for i := 0; i < f.n; i++ {
			k := a[i] * a[i]
			f.setK(i, f.pal.At(float64(i)/float64(f.n)), k)
		}
	}},
	{"Aurora", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			v := 0.5 + 0.5*math.Sin(p*6.28+f.t*0.22*f.speed+fbm(p*2.2+f.t*0.07)*1.9)
			c := f.pal.At(v*0.7 + 0.15*fbm(p*3-f.t*0.05))
			k := 0.35 + 0.65*(0.5+0.5*math.Sin(p*4.2-f.t*0.28*f.speed))
			f.setK(i, c, k)
		}
	}},
	{"Candle", func(f *fxCtx) {
		base := RGB{1, 0.56, 0.22}
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			flick := 0.78 + 0.16*noise1(f.t*6*f.speed+p*5) + 0.06*noise1(f.t*13+p*11)
			f.setK(i, base, clamp01(flick))
		}
	}},
	{"Lava", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			v := 0.5 + 0.5*fbm(p*2.6+f.t*0.10*f.speed)
			f.setK(i, f.pal.At(v), 0.42+0.58*v)
		}
	}},
	{"Comet", func(f *fxCtx) {
		pos := fract(f.t * 0.12 * f.speed)
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			d := circDist(p, pos)
			k := math.Exp(-d / 0.11)
			f.setK(i, f.pal.At(p*0.5+f.t*0.02), k)
		}
	}},
	{"Gradient", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			f.set(i, f.pal.At(f.pos(i)+f.t*0.025*f.speed).Scale(0.92))
		}
	}},
	{"Pride", func(f *fxCtx) {
		bands := 6.0
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			h := fract(math.Floor(p*bands)/bands + f.t*0.035*f.speed)
			f.set(i, hsv(h, 0.92, 1))
		}
	}},
	{"Sunset", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			v := 0.5 + 0.5*math.Sin(p*3+f.t*0.1)
			c := f.pal.At(0.12 + 0.72*p + 0.10*v)
			k := 0.55 + 0.45*(0.5+0.5*math.Sin(f.t*0.35+p*2))
			f.setK(i, c, k)
		}
	}},
	{"Ocean", func(f *fxCtx) {
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			v := 0.5 + 0.5*math.Sin(p*10+f.t*0.75*f.speed+fbm(p*4+f.t*0.18)*1.4)
			f.setK(i, f.pal.At(0.15+0.65*v), 0.42+0.58*v)
		}
	}},
	{"Nebula", func(f *fxCtx) {
		tw := f.st.arr("neb", f.n)
		for i := range tw {
			tw[i] *= math.Exp(-f.dt * 3.5)
			if f.st.rng.Float64() < f.dt*3*f.inten/float64(f.n) {
				tw[i] = 1
			}
		}
		for i := 0; i < f.n; i++ {
			p := f.pos(i)
			v := 0.5 + 0.5*fbm(p*2+f.t*0.05)
			c := f.pal.At(0.55 + 0.35*v)
			base := c.Scale(0.30 + 0.42*v)
			spark := RGB{1, 1, 1}.Scale(tw[i] * tw[i] * 0.9)
			f.set(i, base.Add(spark))
		}
	}},
}

// effectList returns effect names in WLED API order (index == effect ID).
func effectList() []string {
	out := make([]string, len(effects))
	for i, e := range effects {
		out[i] = e.Name
	}
	return out
}

func renderSegment(seg *Segment, t, dt float64) []RGB {
	n := seg.Stop - seg.Start
	if n <= 0 {
		return nil
	}
	if n > 4096 {
		n = 4096
	}
	fx := seg.Fx
	if fx < 0 || fx >= len(effects) {
		fx = 0
	}
	colors := make([]RGB, 0, 3)
	for _, c := range seg.Col {
		colors = append(colors, c.RGB())
	}
	if len(colors) == 0 {
		colors = append(colors, RGB{1, 1, 1})
	}
	f := &fxCtx{
		n:     n,
		t:     t,
		dt:    dt,
		speed: 0.18 + 1.82*float64(seg.Sx)/255,
		inten: 0.12 + 0.88*float64(seg.Ix)/255,
		pal:   paletteFor(seg),
		col:   colors,
		st:    seg.state(),
		out:   make([]RGB, n),
	}
	effects[fx].Fn(f)
	if seg.Mi {
		for i := 0; i < n/2; i++ {
			f.out[n-1-i] = f.out[i]
		}
	}
	if seg.Rev {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			f.out[i], f.out[j] = f.out[j], f.out[i]
		}
	}
	return f.out
}
