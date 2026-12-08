package main

import (
	"encoding/json"
	"fmt"
)

// Color is [r,g,b], values 0..255.
type Color [3]int

func (c Color) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf("[%d,%d,%d]", c[0], c[1], c[2])), nil
}

func (c *Color) UnmarshalJSON(b []byte) error {
	var a []int
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	for i := 0; i < 3; i++ {
		if i < len(a) {
			c[i] = a[i]
		} else {
			c[i] = 0
		}
		if c[i] < 0 {
			c[i] = 0
		}
		if c[i] > 255 {
			c[i] = 255
		}
	}
	return nil
}

func (c Color) RGB() RGB {
	return RGB{float64(c[0]) / 255, float64(c[1]) / 255, float64(c[2]) / 255}
}

type ColorList []Color

// Segment is WLED-compatible segment state.
type Segment struct {
	ID    int       `json:"id"`
	Start int       `json:"start"`
	Stop  int       `json:"stop"`
	Len   int       `json:"len"`
	Grp   int       `json:"grp"`
	Spc   int       `json:"spc"`
	Of    int       `json:"of"`
	On    bool      `json:"on"`
	Frz   bool      `json:"frz"`
	Bri   int       `json:"bri"`
	Col   ColorList `json:"col"`
	Fx    int       `json:"fx"`
	Ct    int       `json:"ct"`
	Pal   int       `json:"pal"`
	Sel   bool      `json:"sel"`
	Rev   bool      `json:"rev"`
	Mi    bool      `json:"mi"`
	Sx    int       `json:"sx"`
	Ix    int       `json:"ix"`

	st *fxState `json:"-"`
}

// Nightlight mirrors WLED's nightlight state block.
type Nightlight struct {
	On   bool `json:"on"`
	Dur  int  `json:"dur"`
	Mode int  `json:"mode"`
	Tbri int  `json:"tbri"`
	Rem  int  `json:"rem"`
}

// UDPSync mirrors WLED's UDP sync state block.
type UDPSync struct {
	Send bool `json:"send"`
	Recv bool `json:"recv"`
	Sgrp int  `json:"sgrp"`
	Rgrp int  `json:"rgrp"`
}

// State mirrors the subset of WLED state we support.
type State struct {
	On         bool       `json:"on"`
	Bri        int        `json:"bri"`
	Transition int        `json:"transition"`
	Ps         int        `json:"ps"`
	Pl         int        `json:"pl"`
	Lor        int        `json:"lor"`
	Mainseg    int        `json:"mainseg"`
	Live       bool       `json:"live"`
	Nl         Nightlight `json:"nl"`
	Udpn       UDPSync    `json:"udpn"`
	Seg        []*Segment `json:"seg"`
}

func defaultState(count int) State {
	return State{
		On:         true,
		Bri:        180,
		Transition: 700,
		Ps:         -1,
		Pl:         -1,
		Mainseg:    0,
		Nl:         Nightlight{Dur: 1, Rem: -1},
		Seg: []*Segment{{
			ID: 0, Start: 0, Stop: count, Len: count, Grp: 1,
			On: true, Bri: 255,
			Col: ColorList{{255, 150, 40}, {0, 0, 0}, {0, 0, 0}},
			Fx:  31, Pal: 6, Sel: true, Sx: 128, Ix: 128,
		}},
	}
}

func (s *State) Normalize(count int) {
	if s.Bri < 0 {
		s.Bri = 0
	}
	if s.Nl.Dur < 1 {
		s.Nl.Dur = 1
	}
	if s.Nl.Mode < 0 || s.Nl.Mode > 3 {
		s.Nl.Mode = 0
	}
	if s.Nl.Tbri < 0 {
		s.Nl.Tbri = 0
	}
	if s.Nl.Tbri > 255 {
		s.Nl.Tbri = 255
	}
	if !s.Nl.On {
		s.Nl.Rem = -1
	}
	if s.Bri > 255 {
		s.Bri = 255
	}
	if s.Mainseg < 0 || s.Mainseg >= len(s.Seg) {
		s.Mainseg = 0
	}
	for i, seg := range s.Seg {
		if seg == nil {
			continue
		}
		seg.ID = i
		if seg.Start < 0 {
			seg.Start = 0
		}
		if seg.Stop > count || seg.Stop <= seg.Start {
			seg.Stop = count
		}
		if seg.Start >= count {
			seg.Start = count - 1
		}
		seg.Len = seg.Stop - seg.Start
		if seg.Grp < 1 {
			seg.Grp = 1
		}
		if seg.Bri < 0 {
			seg.Bri = 0
		}
		if seg.Bri > 255 {
			seg.Bri = 255
		}
		if seg.Sx < 0 {
			seg.Sx = 0
		}
		if seg.Sx > 255 {
			seg.Sx = 255
		}
		if seg.Ix < 0 {
			seg.Ix = 0
		}
		if seg.Ix > 255 {
			seg.Ix = 255
		}
		for len(seg.Col) < 3 {
			seg.Col = append(seg.Col, Color{})
		}
	}
}

func (s State) Clone(count int) State {
	data, _ := json.Marshal(s)
	var out State
	_ = json.Unmarshal(data, &out)
	out.Normalize(count)
	return out
}

type SegPatch struct {
	ID    *int       `json:"id"`
	Start *int       `json:"start"`
	Stop  *int       `json:"stop"`
	Len   *int       `json:"len"`
	Grp   *int       `json:"grp"`
	Spc   *int       `json:"spc"`
	Of    *int       `json:"of"`
	On    *bool      `json:"on"`
	Frz   *bool      `json:"frz"`
	Bri   *int       `json:"bri"`
	Col   *ColorList `json:"col"`
	Fx    *int       `json:"fx"`
	Ct    *int       `json:"ct"`
	Pal   *int       `json:"pal"`
	Sel   *bool      `json:"sel"`
	Rev   *bool      `json:"rev"`
	Mi    *bool      `json:"mi"`
	Sx    *int       `json:"sx"`
	Ix    *int       `json:"ix"`
}

type NightlightPatch struct {
	On   *bool `json:"on"`
	Dur  *int  `json:"dur"`
	Mode *int  `json:"mode"`
	Tbri *int  `json:"tbri"`
	Rem  *int  `json:"rem"`
}

type UDPSyncPatch struct {
	Send *bool `json:"send"`
	Recv *bool `json:"recv"`
	Sgrp *int  `json:"sgrp"`
	Rgrp *int  `json:"rgrp"`
}

type StatePatch struct {
	On         *bool            `json:"on"`
	Bri        *int             `json:"bri"`
	Transition *int             `json:"transition"`
	Ps         *int             `json:"ps"`
	Pl         *int             `json:"pl"`
	Lor        *int             `json:"lor"`
	Mainseg    *int             `json:"mainseg"`
	Live       *bool            `json:"live"`
	Nl         *NightlightPatch `json:"nl"`
	Udpn       *UDPSyncPatch    `json:"udpn"`
	V          *bool            `json:"v"`
	Seg        []SegPatch       `json:"seg"`
}
