package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const version = "0.1.0"

var globalCfg *Config

type RT struct {
	mu    sync.Mutex
	frame []RGB
	until time.Time
}

func (r *RT) set(frame []RGB, timeout time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frame = make([]RGB, len(frame))
	copy(r.frame, frame)
	r.until = time.Now().Add(timeout)
}

func (r *RT) get() ([]RGB, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.frame) == 0 || time.Now().After(r.until) {
		return nil, false
	}
	out := make([]RGB, len(r.frame))
	copy(out, r.frame)
	return out, true
}

func (r *RT) active() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.frame) > 0 && time.Now().Before(r.until)
}

func (r *RT) clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frame = nil
	r.until = time.Time{}
}

type App struct {
	cfg     *Config
	mu      sync.Mutex
	state   State
	out     *Output
	presets *PresetStore

	start   time.Time
	animT   float64
	last    []RGB
	trans   []RGB
	transAt time.Time
	transMs int

	mode     string
	yielding bool
	yieldEnd time.Time
	fbMu     sync.Mutex
	fbValid  bool
	fbLast   []byte
	ownMu    sync.Mutex

	rt RT

	dirty chan struct{}

	ip  string
	mac string

	wsMu      sync.Mutex
	wsClients int // number of connected WebSocket clients

	needUDPSync bool

	lastLocalChange time.Time // timestamp of last local API/UI change
}

func newApp(cfg *Config) *App {
	globalCfg = cfg
	a := &App{
		cfg:     cfg,
		out:     newOutput("/sys/class/leds", cfg.LEDCount, cfg.Gamma, cfg.MaxBrightness, cfg.Trigger, cfg.Framebuffer),
		presets: newPresetStore(cfg.PresetsPath, cfg.LEDCount),
		start:   time.Now(),
		mode:    "wled",
		dirty:   make(chan struct{}, 1),
		ip:      localIP(),
		mac:     localMAC(),
	}
	a.state = defaultState(cfg.LEDCount)
	if data, err := os.ReadFile(cfg.StatePath); err == nil {
		var st State
		if err := json.Unmarshal(data, &st); err == nil && len(st.Seg) > 0 {
			st.Normalize(cfg.LEDCount)
			a.state = st
		}
	}
	if cfg.StartOff {
		a.state.On = false
	}
	return a
}

func (a *App) Run() {
	go a.persistLoop()
	go a.yieldLoop()
	ticker := time.NewTicker(time.Second / time.Duration(a.cfg.FPS))
	defer ticker.Stop()
	last := time.Now()
	for now := range ticker.C {
		dt := now.Sub(last).Seconds()
		last = now
		a.tick(dt, now)
	}
}

func (a *App) persistLoop() {
	for range a.dirty {
		time.Sleep(700 * time.Millisecond)
	drain:
		for {
			select {
			case <-a.dirty:
			default:
				break drain
			}
		}
		a.mu.Lock()
		st := a.state.Clone(a.cfg.LEDCount)
		a.mu.Unlock()
		if err := saveJSON(a.cfg.StatePath, st); err != nil {
			log.Printf("state save: %v", err)
		}
	}
}

func (a *App) markDirty() {
	select {
	case a.dirty <- struct{}{}:
	default:
	}
}

func (a *App) tick(dt float64, now time.Time) {
	// Ownership transitions (Alice taking over, power off, reclaim) share this
	// mutex with the render loop so a frame can never re-claim the ring right
	// after Alice grabbed it.
	a.ownMu.Lock()
	a.mu.Lock()
	mode := a.mode
	yielding := a.yielding
	on := a.state.On
	a.mu.Unlock()
	if mode == "alice" || yielding {
		a.ownMu.Unlock()
		return
	}
	// The power switch is also the ring ownership switch: while it is off the
	// firmware (Alice) drives the ring and we must not touch it.
	if !on {
		if a.out.Owned() {
			a.out.Blank()
			a.out.Release()
			a.rt.clear()
			a.mu.Lock()
			a.last = make([]RGB, a.cfg.LEDCount)
			a.state.Live = false
			a.mu.Unlock()
			log.Printf("wled power off: ring handed back to firmware")
		}
		a.ownMu.Unlock()
		return
	}
	if !a.out.Owned() {
		if err := a.out.Take(); err != nil {
			log.Printf("take ring: %v", err)
		}
	}
	a.ownMu.Unlock()

	liveFrame, live := a.rt.get()
	liveNow := live

	a.mu.Lock()
	if a.state.Live != liveNow {
		a.state.Live = liveNow
	}
	if live {
		frame := liveFrame
		bri := float64(a.state.Bri) / 255
		a.last = copyFrame(frame)
		a.mu.Unlock()
		a.out.Write(frame, bri)
		return
	}
	a.animT += dt
	frame := make([]RGB, a.cfg.LEDCount)
	if a.state.On && a.state.Bri > 0 {
		for _, seg := range a.state.Seg {
			if seg == nil || !seg.On {
				continue
			}
			buf := renderSegment(seg, a.animT, dt)
			sb := float64(seg.Bri) / 255
			for i, c := range buf {
				idx := seg.Start + i
				if idx >= 0 && idx < len(frame) {
					frame[idx] = c.Scale(sb)
				}
			}
		}
	}
	if a.transMs > 0 && !a.transAt.IsZero() {
		el := now.Sub(a.transAt)
		dur := time.Duration(a.transMs) * time.Millisecond
		if el < dur && len(a.trans) == len(frame) {
			k := smoothstep(0, 1, float64(el)/float64(dur))
			for i := range frame {
				frame[i] = lerpRGB(a.trans[i], frame[i], k)
			}
		} else {
			a.transAt = time.Time{}
			a.trans = nil
		}
	}
	bri := float64(a.state.Bri) / 255
	a.last = copyFrame(frame)
	a.mu.Unlock()
	a.out.Write(frame, bri)
}

func copyFrame(f []RGB) []RGB {
	out := make([]RGB, len(f))
	copy(out, f)
	return out
}

func (a *App) beginTransition() {
	ms := a.state.Transition
	if ms <= 0 || len(a.last) == 0 {
		a.transAt = time.Time{}
		a.trans = nil
		return
	}
	if ms > 5000 {
		ms = 5000
	}
	a.trans = copyFrame(a.last)
	a.transAt = time.Now()
	a.transMs = ms
}

func (a *App) SetMode(mode string) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "alice" && mode != "wled" {
		return
	}
	a.ownMu.Lock()
	a.mu.Lock()
	a.mode = mode
	// Switching ownership explicitly resets the automatic yield state, so
	// /api/reclaim cannot leave the ring frozen with owned=true, yielding=true.
	a.yielding = false
	on := a.state.On
	a.mu.Unlock()
	a.resetFramebuffer()
	if mode == "alice" {
		a.out.Blank()
		a.out.Release()
	} else if on {
		_ = a.out.Take()
	}
	a.ownMu.Unlock()
}

func (a *App) Mode() (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mode, a.yielding
}

func (a *App) yieldLoop() {
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for now := range t.C {
		if !a.cfg.AutoYield {
			continue
		}
		a.mu.Lock()
		mode := a.mode
		y := a.yielding
		on := a.state.On
		end := a.yieldEnd
		a.mu.Unlock()
		if mode != "wled" {
			continue
		}
		if !on {
			// While the power is off the firmware paints the framebuffer all
			// the time; there is nothing to watch.
			a.resetFramebuffer()
			continue
		}

		// Nothing but the firmware writes /dev/fb0 while WLED owns the ring,
		// so a change there means Alice started her animation (native wake
		// cue) even when indicator.sh is not running.
		fbChanged := a.sampleFramebuffer()
		alice := indicatorRunning()
		lease := a.cfg.TTSLease != "" && fileExists(a.cfg.TTSLease)
		takeover := a.out.ExternalTakeover()

		if !y {
			if alice || takeover || fbChanged || lease {
				grace := 5 * time.Second
				reason := "firmware reclaimed the ring"
				switch {
				case alice:
					grace = time.Second
					reason = "alice voice interaction detected"
				case lease:
					grace = 2 * time.Second
					reason = "alice speech detected"
				case fbChanged:
					grace = 1500 * time.Millisecond
					reason = "alice framebuffer activity detected"
				}
				a.mu.Lock()
				a.yielding = true
				a.yieldEnd = now.Add(grace)
				a.mu.Unlock()
				a.ownMu.Lock()
				a.out.Release()
				a.ownMu.Unlock()
				log.Printf("%s: releasing ring", reason)
			}
			continue
		}

		// We are yielding: keep the ring while Alice is active, then take it
		// back shortly after she is done.
		if alice || fbChanged || lease {
			a.mu.Lock()
			a.yieldEnd = now.Add(1500 * time.Millisecond)
			a.mu.Unlock()
			continue
		}
		if now.Before(end) {
			continue
		}
		a.ownMu.Lock()
		a.mu.Lock()
		a.yielding = false
		on = a.state.On
		mode = a.mode
		a.mu.Unlock()
		if on && mode == "wled" {
			_ = a.out.Take()
			a.resetFramebuffer()
			log.Printf("alice finished: reclaiming ring")
		}
		a.ownMu.Unlock()
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// sampleFramebuffer reports whether the firmware ring framebuffer changed
// since the previous call. The first call only records a baseline.
func (a *App) sampleFramebuffer() bool {
	if a.cfg.Framebuffer == "" {
		return false
	}
	a.fbMu.Lock()
	defer a.fbMu.Unlock()
	data, err := os.ReadFile(a.cfg.Framebuffer)
	if err != nil || len(data) == 0 {
		return false
	}
	if n := a.cfg.LEDCount * 3; len(data) > n {
		data = data[:n]
	}
	if !a.fbValid || len(a.fbLast) != len(data) {
		a.fbLast = append(a.fbLast[:0], data...)
		a.fbValid = true
		return false
	}
	if bytes.Equal(a.fbLast, data) {
		return false
	}
	a.fbLast = append(a.fbLast[:0], data...)
	return true
}

func (a *App) resetFramebuffer() {
	a.fbMu.Lock()
	a.fbValid = false
	a.fbLast = nil
	a.fbMu.Unlock()
}

func indicatorRunning() bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if name[0] < '0' || name[0] > '9' {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", name, "cmdline"))
		if err != nil {
			continue
		}
		cmd := strings.ReplaceAll(string(data), "\x00", " ")
		if strings.Contains(cmd, "indicator.sh") {
			return true
		}
	}
	return false
}

// ApplyPatch merges a WLED-style state patch.
func (a *App) ApplyPatch(p StatePatch) {
	// Preset handling - needs full lock
	if p.Ps != nil && *p.Ps >= 0 {
		a.mu.Lock()
		a.lastLocalChange = time.Now()
		if pr, ok := a.presets.get(*p.Ps); ok {
			st := pr.State.Clone(a.cfg.LEDCount)
			st.Ps = *p.Ps
			a.state = st
			a.yielding = false
			a.resetFramebuffer()
			if st.On {
				a.mode = "wled"
			}
			a.beginTransition()
			a.markDirty()
			// Capture state for UDP sync
			if a.cfg.UDPSync && a.cfg.UDPSend && len(a.state.Seg) > 0 {
				seg := a.state.Seg[0]
				on := a.state.On
				bri := a.state.Bri
				fx := seg.Fx
				pal := seg.Pal
				sx := seg.Sx
				ix := seg.Ix
				a.mu.Unlock()
				a.sendUDPSyncData(on, bri, fx, pal, sx, ix)
				// Also send Node Sync
				if a.cfg.NodeSync && a.cfg.NodeSyncSend {
					a.sendNodeSyncData()
				}
				return
			}
			// Send Node Sync if UDP sync not enabled
			if a.cfg.NodeSync && a.cfg.NodeSyncSend {
				a.mu.Unlock()
				a.sendNodeSyncData()
				return
			}
		}
		a.mu.Unlock()
		return
	}

	// Other patches
	a.mu.Lock()
	a.lastLocalChange = time.Now()

	if p.On != nil {
		a.state.On = *p.On
		a.yielding = false
		a.resetFramebuffer()
		if *p.On {
			a.mode = "wled"
		}
	}
	if p.Bri != nil {
		a.state.Bri = *p.Bri
	}
	if p.Transition != nil {
		a.state.Transition = *p.Transition
	}
	if p.Lor != nil {
		a.state.Lor = *p.Lor
	}
	if p.Pl != nil {
		a.state.Pl = *p.Pl
	}
	if p.Mainseg != nil {
		a.state.Mainseg = *p.Mainseg
	}
	if p.Nl != nil {
		if p.Nl.On != nil {
			a.state.Nl.On = *p.Nl.On
		}
		if p.Nl.Dur != nil {
			a.state.Nl.Dur = *p.Nl.Dur
		}
		if p.Nl.Mode != nil {
			a.state.Nl.Mode = *p.Nl.Mode
		}
		if p.Nl.Tbri != nil {
			a.state.Nl.Tbri = *p.Nl.Tbri
		}
		if p.Nl.Rem != nil {
			a.state.Nl.Rem = *p.Nl.Rem
		}
	}
	if p.Udpn != nil {
		if p.Udpn.Send != nil {
			a.state.Udpn.Send = *p.Udpn.Send
		}
		if p.Udpn.Recv != nil {
			a.state.Udpn.Recv = *p.Udpn.Recv
		}
		if p.Udpn.Sgrp != nil {
			a.state.Udpn.Sgrp = *p.Udpn.Sgrp
		}
		if p.Udpn.Rgrp != nil {
			a.state.Udpn.Rgrp = *p.Udpn.Rgrp
		}
	}
	for _, sp := range p.Seg {
		idx := -1
		if sp.ID != nil {
			for i, seg := range a.state.Seg {
				if seg != nil && seg.ID == *sp.ID {
					idx = i
					break
				}
			}
		} else {
			if len(a.state.Seg) > 0 {
				idx = 0
			}
		}
		if idx < 0 || idx >= len(a.state.Seg) || a.state.Seg[idx] == nil {
			if len(a.state.Seg) == 0 {
				a.state.Seg = append(a.state.Seg, &Segment{On: true, Bri: 255, Grp: 1, Sx: 128, Ix: 128})
			}
			idx = len(a.state.Seg) - 1
		}
		seg := a.state.Seg[idx]
		if sp.Start != nil {
			seg.Start = *sp.Start
		}
		if sp.Stop != nil {
			seg.Stop = *sp.Stop
		}
		if sp.Len != nil && sp.Stop == nil {
			seg.Stop = seg.Start + *sp.Len
		}
		if sp.Grp != nil {
			seg.Grp = *sp.Grp
		}
		if sp.Spc != nil {
			seg.Spc = *sp.Spc
		}
		if sp.Of != nil {
			seg.Of = *sp.Of
		}
		if sp.On != nil {
			seg.On = *sp.On
		}
		if sp.Frz != nil {
			seg.Frz = *sp.Frz
		}
		if sp.Bri != nil {
			seg.Bri = *sp.Bri
		}
		if sp.Col != nil {
			seg.Col = *sp.Col
		}
		if sp.Fx != nil && *sp.Fx != seg.Fx {
			seg.Fx = *sp.Fx
			seg.st = nil
		}
		if sp.Ct != nil {
			seg.Ct = *sp.Ct
		}
		if sp.Pal != nil {
			seg.Pal = *sp.Pal
		}
		if sp.Sel != nil {
			seg.Sel = *sp.Sel
		}
		if sp.Rev != nil {
			seg.Rev = *sp.Rev
		}
		if sp.Mi != nil {
			seg.Mi = *sp.Mi
		}
		if sp.Sx != nil {
			seg.Sx = *sp.Sx
		}
		if sp.Ix != nil {
			seg.Ix = *sp.Ix
		}
	}
	a.state.Normalize(a.cfg.LEDCount)
	a.beginTransition()
	a.markDirty()

	// Capture state for UDP sync after all modifications
	if a.cfg.UDPSync && a.cfg.UDPSend && len(a.state.Seg) > 0 {
		seg := a.state.Seg[0]
		on := a.state.On
		bri := a.state.Bri
		fx := seg.Fx
		pal := seg.Pal
		sx := seg.Sx
		ix := seg.Ix
		a.mu.Unlock()
		a.sendUDPSyncData(on, bri, fx, pal, sx, ix)
	} else {
		a.mu.Unlock()
	}

	// Send Node Sync (legacy) if enabled
	if a.cfg.NodeSync && a.cfg.NodeSyncSend {
		a.sendNodeSyncData()
	}
}

func (a *App) StateSnapshot() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.state.Clone(a.cfg.LEDCount)
	return st
}

func (a *App) FrameSnapshot() ([]RGB, int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return copyFrame(a.last), a.state.Bri, a.cfg.LEDCount
}

func (a *App) SavePresets(in map[string]Preset) error {
	return a.presets.merge(in)
}

func (a *App) Presets() map[string]Preset {
	return a.presets.all()
}

func (a *App) ApplyPreset(id int) bool {
	pr, ok := a.presets.get(id)
	if !ok {
		return false
	}
	a.ApplyPatch(StatePatch{Ps: &id})
	_ = pr
	return true
}

func (a *App) Shutdown() {
	a.mu.Lock()
	st := a.state.Clone(a.cfg.LEDCount)
	a.mu.Unlock()
	_ = saveJSON(a.cfg.StatePath, st)
	a.ownMu.Lock()
	a.out.Blank()
	a.out.Release()
	a.ownMu.Unlock()
}

func (a *App) currentIP() string {
	ip := localIP()
	if ip != "" {
		a.ip = ip
	}
	if a.ip == "" {
		return "127.0.0.1"
	}
	return a.ip
}

func localIP() string {
	conn, err := net.Dial("udp4", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		if a, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			return a.IP.String()
		}
	}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return ""
}

func localMAC() string {
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || len(iface.HardwareAddr) == 0 {
			continue
		}
		return strings.ToUpper(iface.HardwareAddr.String())
	}
	return "DE:AD:BE:EF:00:18"
}

func (a *App) macPlain() string {
	return strings.ToLower(strings.ReplaceAll(a.mac, ":", ""))
}

func (a *App) wsCount() int {
	a.wsMu.Lock()
	defer a.wsMu.Unlock()
	return a.wsClients
}

func (a *App) wsAdd() {
	a.wsMu.Lock()
	a.wsClients++
	a.wsMu.Unlock()
}

func (a *App) wsRemove() {
	a.wsMu.Lock()
	if a.wsClients > 0 {
		a.wsClients--
	}
	a.wsMu.Unlock()
}

func (a *App) Info() map[string]any {
	uptime := int(time.Since(a.start).Seconds())
	heap := 0
	pmt := 0
	if fi, err := os.Stat(a.cfg.PresetsPath); err == nil {
		pmt = int(fi.ModTime().Unix())
	}
	return map[string]any{
		"ws":         a.wsCount(),
		"ver":        "0.14.4",
		"vid":        2310160,
		"cn":         "WLED",
		"release":    "0.14.4",
		"name":       a.cfg.Name,
		"mac":        a.macPlain(),
		"ip":         a.currentIP(),
		"arch":       "arm64",
		"core":       "3.3.6",
		"lwip":       2,
		"freeheap":   heap,
		"uptime":     uptime,
		"opt":        79,
		"brand":      "WLED",
		"product":    "FOSS",
		"btype":      1,
		"version":    version,
		"fxcount":    len(effects),
		"palcount":   len(builtinPalettes),
		"cpalcount":  0,
		"umpalcount": 0,
		"leds": map[string]any{
			"count":  a.cfg.LEDCount,
			"fps":    a.cfg.FPS,
			"pwr":    0,
			"maxpwr": 0,
			"maxseg": 16,
			"ledma":  55,
			"seglc":  []int{1},
			"lc":     1,
			"rgbw":   false,
			"wv":     false,
			"cct":    false,
		},
		"wifi": map[string]any{
			"ap":      false,
			"bssid":   "",
			"rssi":    -52,
			"signal":  82,
			"channel": 6,
		},
		"fs": map[string]any{"u": 8, "t": 1024, "pmt": pmt},
	}
}

func (a *App) EffectsJSON() []string {
	if a.cfg.Language == "ru" {
		return translateEffects(effectList())
	}
	return effectList()
}

func (a *App) PalettesJSON() []string {
	if a.cfg.Language == "ru" {
		return translatePalettes(paletteList())
	}
	return paletteList()
}
