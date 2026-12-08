package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
)

// Output drives the 24x RGB ring through the Linux LED sysfs interface.
// While it owns the ring every trigger is detached (set to "none"), so the
// firmware's framebuffer animation cannot fight us.
type Output struct {
	mu      sync.Mutex
	base    string
	count   int
	gamma   float64
	maxBri  int
	trigger string
	fb      string

	files   []*os.File
	saved   []string
	dither  []float64
	owned   bool
	lastErr string
}

func newOutput(base string, count int, gamma float64, maxBri int, trigger, fb string) *Output {
	return &Output{
		base:    base,
		count:   count,
		gamma:   gamma,
		maxBri:  maxBri,
		trigger: trigger,
		fb:      fb,
		files:   make([]*os.File, count*3),
		saved:   make([]string, count*3),
		dither:  make([]float64, count*3),
	}
}

func (o *Output) channelPath(ch int) string {
	ring := ch / 3
	color := [...]string{"red", "green", "blue"}[ch%3]
	return fmt.Sprintf("%s/cucumber:%s:ring%d", o.base, color, ring)
}

func activeTrigger(text string) string {
	if i := strings.LastIndex(text, "["); i >= 0 {
		if j := strings.Index(text[i:], "]"); j > 0 {
			return text[i+1 : i+j]
		}
	}
	return "none"
}

func (o *Output) Owned() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.owned
}

// Take detaches the firmware triggers and opens all brightness files.
func (o *Output) Take() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.owned {
		return nil
	}
	var firstErr error
	for ch := 0; ch < o.count*3; ch++ {
		dir := o.channelPath(ch)
		data, err := os.ReadFile(dir + "/trigger")
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			o.saved[ch] = o.trigger
			continue
		}
		o.saved[ch] = activeTrigger(string(data))
		if o.saved[ch] == "none" {
			o.saved[ch] = o.trigger
		}
		if err := os.WriteFile(dir+"/trigger", []byte("none\n"), 0644); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for ch := 0; ch < o.count*3; ch++ {
		path := o.channelPath(ch) + "/brightness"
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		o.files[ch] = f
	}
	for i := range o.dither {
		o.dither[i] = 0
	}
	o.owned = true
	if firstErr != nil {
		o.lastErr = firstErr.Error()
		log.Printf("output: take: %v", firstErr)
	}
	return firstErr
}

// Release closes the descriptors and hands the ring back to the firmware.
func (o *Output) Release() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.owned {
		return
	}
	for ch, f := range o.files {
		if f != nil {
			_ = f.Close()
			o.files[ch] = nil
		}
	}
	for ch := 0; ch < o.count*3; ch++ {
		dir := o.channelPath(ch)
		data, err := os.ReadFile(dir + "/trigger")
		if err != nil {
			continue
		}
		// Respect a new owner: only restore if the channel is still detached.
		if activeTrigger(string(data)) != "none" {
			continue
		}
		restore := o.saved[ch]
		if restore == "" || restore == "none" {
			restore = o.trigger
		}
		_ = os.WriteFile(dir+"/trigger", []byte(restore+"\n"), 0644)
	}
	o.owned = false
}

// Ensure re-detaches triggers if something in the firmware grabbed them back.
func (o *Output) Ensure() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.owned {
		return false
	}
	changed := false
	for ch := 0; ch < o.count*3; ch++ {
		dir := o.channelPath(ch)
		data, err := os.ReadFile(dir + "/trigger")
		if err != nil {
			continue
		}
		if activeTrigger(string(data)) != "none" {
			if err := os.WriteFile(dir+"/trigger", []byte("none\n"), 0644); err == nil {
				changed = true
			}
		}
	}
	return changed
}

// ExternalTakeover reports whether the firmware re-attached an active trigger
// while we still consider the ring ours. That is Alice taking over.
func (o *Output) ExternalTakeover() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.owned {
		return false
	}
	// Sampling one channel is enough: the firmware switches the whole ring.
	data, err := os.ReadFile(o.channelPath(0) + "/trigger")
	if err != nil {
		return false
	}
	return activeTrigger(string(data)) != "none"
}

// Blank clears the last painted frame: all sysfs channels to zero and the
// ring framebuffer to black. After Release the stale frame therefore cannot
// stay frozen on the LEDs while the firmware owns the ring again.
func (o *Output) Blank() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.owned {
		return
	}
	for i := range o.dither {
		o.dither[i] = 0
	}
	if o.fb != "" {
		if f, err := os.OpenFile(o.fb, os.O_WRONLY, 0); err == nil {
			_, _ = f.Write(make([]byte, o.count*3))
			_ = f.Close()
		}
	}
	for _, f := range o.files {
		if f != nil {
			_, _ = f.Write([]byte("0"))
		}
	}
}

// Write pushes one frame. Values are perceptual (0..1), bri is 0..1.
func (o *Output) Write(frame []RGB, bri float64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.owned {
		return
	}
	if bri < 0 {
		bri = 0
	}
	if bri > 1 {
		bri = 1
	}
	for ch := 0; ch < o.count*3; ch++ {
		f := o.files[ch]
		if f == nil {
			continue
		}
		px := ch / 3
		var v float64
		if px < len(frame) {
			switch ch % 3 {
			case 0:
				v = frame[px].R
			case 1:
				v = frame[px].G
			default:
				v = frame[px].B
			}
		}
		v = clamp01(v)
		if o.gamma != 1 {
			v = math.Pow(v, o.gamma)
		}
		v *= bri * float64(o.maxBri)
		// Temporal dithering gives a few extra effective bits on slow fades.
		e := o.dither[ch] + v
		q := int(math.Round(e))
		if q < 0 {
			q = 0
		}
		if q > 255 {
			q = 255
		}
		o.dither[ch] = e - float64(q)
		if o.dither[ch] > 1 {
			o.dither[ch] = 1
		}
		if o.dither[ch] < -1 {
			o.dither[ch] = -1
		}
		if _, err := f.Write([]byte(strconv.Itoa(q))); err != nil {
			// Sysfs can occasionally reject a write after seek state changes.
			// Reopen once and retry.
			path := o.channelPath(ch) + "/brightness"
			_ = f.Close()
			nf, nerr := os.OpenFile(path, os.O_WRONLY, 0)
			if nerr != nil {
				o.files[ch] = nil
				continue
			}
			o.files[ch] = nf
			_, _ = nf.Write([]byte(strconv.Itoa(q)))
		}
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
