package main

import (
	"encoding/json"
	"os"
	"strconv"
)

type Preset struct {
	N string `json:"n"`
	State
}

func presetState(count, fx, pal, sx, ix, bri int, cols ...Color) State {
	if len(cols) == 0 {
		cols = []Color{{255, 160, 40}}
	}
	col := ColorList{}
	for i := 0; i < 3; i++ {
		if i < len(cols) {
			col = append(col, cols[i])
		} else {
			col = append(col, Color{})
		}
	}
	return State{
		On:         true,
		Bri:        bri,
		Transition: 900,
		Ps:         -1,
		Pl:         -1,
		Mainseg:    0,
		Seg: []*Segment{{
			ID: 0, Start: 0, Stop: count, Len: count, Grp: 1,
			On: true, Bri: 255, Col: col,
			Fx: fx, Pal: pal, Sel: true, Sx: sx, Ix: ix,
		}},
	}
}

func builtinPresets(count int) map[int]Preset {
	m := map[int]Preset{}
	add := func(id int, name string, st State) {
		m[id] = Preset{N: name, State: st}
	}
	add(1, "Aurora", presetState(count, 31, 6, 96, 176, 190, Color{0, 255, 200}))
	add(2, "Ocean", presetState(count, 38, 2, 90, 160, 180, Color{0, 168, 232}))
	add(3, "Sunset", presetState(count, 37, 5, 70, 150, 180, Color{255, 94, 80}))
	add(4, "Candle", presetState(count, 32, 24, 60, 120, 120, Color{255, 170, 90}))
	add(5, "Lava", presetState(count, 33, 3, 55, 170, 170, Color{255, 69, 0}))
	add(6, "Forest", presetState(count, 24, 4, 80, 150, 160, Color{50, 220, 120}))
	add(7, "Nebula", presetState(count, 39, 21, 70, 190, 170, Color{120, 80, 255}))
	add(8, "Rainbow", presetState(count, 8, 1, 110, 128, 190, Color{255, 0, 0}))
	add(9, "Comet", presetState(count, 34, 12, 100, 170, 190, Color{0, 255, 255}))
	add(10, "Breathe", presetState(count, 1, 0, 80, 128, 160, Color{0, 120, 255}))
	add(11, "Party", presetState(count, 26, 7, 150, 190, 200, Color{255, 0, 168}))
	add(12, "Plasma", presetState(count, 22, 21, 90, 170, 180, Color{180, 0, 255}))
	add(13, "Ice", presetState(count, 35, 14, 70, 150, 170, Color{159, 216, 255}))
	add(14, "Sakura", presetState(count, 36, 16, 60, 150, 160, Color{255, 186, 210}))
	add(15, "Ember", presetState(count, 30, 15, 100, 200, 170, Color{255, 106, 0}))
	add(16, "Night", presetState(count, 0, 24, 128, 128, 22, Color{255, 170, 90}))
	add(17, "Prism", presetState(count, 35, 1, 45, 128, 180, Color{255, 255, 255}))
	add(18, "Galaxy", presetState(count, 39, 21, 50, 200, 180, Color{90, 60, 255}))
	add(19, "Fireplace", presetState(count, 30, 9, 110, 190, 160, Color{255, 80, 0}))
	add(20, "Rain", presetState(count, 30, 2, 120, 170, 170, Color{72, 202, 228}))
	return m
}

type PresetStore struct {
	path  string
	user  map[int]Preset
	built map[int]Preset
	count int
}

func newPresetStore(path string, count int) *PresetStore {
	p := &PresetStore{path: path, user: map[int]Preset{}, built: builtinPresets(count), count: count}
	p.load()
	return p
}

func (p *PresetStore) load() {
	data, err := os.ReadFile(p.path)
	if err != nil {
		return
	}
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	for k, v := range raw {
		id, err := strconv.Atoi(k)
		if err != nil || id <= 0 {
			continue
		}
		var pr Preset
		if err := json.Unmarshal(v, &pr); err != nil {
			continue
		}
		if pr.N == "" {
			pr.N = "Preset " + k
		}
		pr.State.Normalize(p.count)
		p.user[id] = pr
	}
}

func (p *PresetStore) save() error {
	raw := map[string]Preset{}
	for id, pr := range p.user {
		raw[strconv.Itoa(id)] = pr
	}
	return saveJSON(p.path, raw)
}

func (p *PresetStore) get(id int) (Preset, bool) {
	if pr, ok := p.user[id]; ok {
		return pr, true
	}
	pr, ok := p.built[id]
	return pr, ok
}

func (p *PresetStore) all() map[string]Preset {
	out := map[string]Preset{}
	for id, pr := range p.built {
		out[strconv.Itoa(id)] = pr
	}
	for id, pr := range p.user {
		out[strconv.Itoa(id)] = pr
	}
	return out
}

func (p *PresetStore) merge(in map[string]Preset) error {
	for k, pr := range in {
		id, err := strconv.Atoi(k)
		if err != nil || id <= 0 {
			continue
		}
		if pr.N == "" {
			pr.N = "Preset " + k
		}
		pr.State.Normalize(p.count)
		p.user[id] = pr
	}
	return p.save()
}
