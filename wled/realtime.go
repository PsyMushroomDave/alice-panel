package main

import (
	"encoding/binary"
	"encoding/json"
	"log"
	"net"
	"time"
)

func (a *App) startRealtime() {
	go a.serveRealtimeUDP()
	if a.cfg.E131 {
		go a.serveE131()
	}
	if a.cfg.ArtNet {
		go a.serveArtNet()
	}
	if a.cfg.UDPSync {
		go a.serveUDPSync()
	}
	// Node Sync is handled inside serveRealtimeUDP on the same port (21324)
}

func (a *App) serveRealtimeUDP() {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: a.cfg.UDPPort})
	if err != nil {
		log.Printf("udp %d: %v", a.cfg.UDPPort, err)
		return
	}
	defer conn.Close()
	log.Printf("wled realtime UDP listening on :%d", a.cfg.UDPPort)
	buf := make([]byte, 4096)
	for {
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		if n < 1 {
			continue
		}
		proto := buf[0]
		if proto == nodeSyncProto {
			// Node Sync (legacy notifier) packet
			if a.cfg.NodeSync && a.cfg.NodeSyncRecv && n >= nodeSyncHeaderLen {
				msg, ok := parseNodeSyncPacket(buf[:n])
				if ok {
					// Check sync groups (legacy: group 1 only if compat < 9)
					if a.cfg.NodeSyncRecvGrp > 0 {
						var senderGroups uint8
						if msg.CompatVersion < 9 {
							senderGroups = 1
						} else {
							senderGroups = msg.SyncGroups
						}
						if (a.cfg.NodeSyncRecvGrp & int(senderGroups)) == 0 {
							continue
						}
					}
					a.applyNodeSync(msg)
				}
			}
			continue
		}
		// Realtime protocols (WARLS, DRGB, etc.)
		frame, timeout, ok := parseRealtimePacket(buf[:n], a.cfg.LEDCount)
		if ok {
			a.rt.set(frame, timeout)
		}
		if a.cfg.DebugUDP {
			head := buf[:n]
			if len(head) > 8 {
				head = head[:8]
			}
			log.Printf("udp rx %s len=%d head=% x ok=%v", src, n, head, ok)
		}
	}
}

func parseRealtimePacket(b []byte, count int) ([]RGB, time.Duration, bool) {
	if len(b) < 2 {
		return nil, 0, false
	}
	proto := b[0]
	timeout := time.Duration(b[1]) * time.Second
	if b[1] == 0 {
		timeout = 2500 * time.Millisecond
	}
	frame := make([]RGB, count)
	put := func(idx int, r, g, bl byte) {
		if idx >= 0 && idx < count {
			frame[idx] = RGB{float64(r) / 255, float64(g) / 255, float64(bl) / 255}
		}
	}
	switch proto {
	case 1: // WARLS
		for i := 2; i+3 < len(b); i += 4 {
			idx := int(b[i])
			if idx == 0 {
				break
			}
			put(idx-1, b[i+1], b[i+2], b[i+3])
		}
		return frame, timeout, true
	case 2: // DRGB
		i := 2
		for px := 0; px < count && i+2 < len(b); px++ {
			put(px, b[i], b[i+1], b[i+2])
			i += 3
		}
		return frame, timeout, true
	case 3: // DRGBW
		i := 2
		for px := 0; px < count && i+3 < len(b); px++ {
			put(px, b[i], b[i+1], b[i+2])
			i += 4
		}
		return frame, timeout, true
	case 4: // DNRGB
		if len(b) < 4 {
			return nil, 0, false
		}
		start := int(b[2])<<8 | int(b[3])
		i := 4
		for px := 0; px < count && i+2 < len(b); px++ {
			put(start+px, b[i], b[i+1], b[i+2])
			i += 3
		}
		return frame, timeout, true
	}
	return nil, 0, false
}

func (a *App) serveE131() {
	// ListenMulticastUDP binds 0.0.0.0:5568, which also receives unicast
	// E1.31 packets addressed to the station on Linux.
	for u := 1; u <= 4; u++ {
		go a.e131Universe(u)
	}
}

func (a *App) e131Universe(u int) {
	addr := &net.UDPAddr{IP: net.IPv4(239, 255, 0, byte(u)), Port: 5568}
	for {
		conn, err := net.ListenMulticastUDP("udp4", nil, addr)
		if err != nil {
			log.Printf("e131 universe %d: %v (retrying in 5s)", u, err)
			time.Sleep(5 * time.Second)
			continue
		}
		_ = conn.SetReadBuffer(1 << 20)
		log.Printf("e131 multicast universe %d active", u)
		buf := make([]byte, 2048)
		for {
			n, _, err := conn.ReadFromUDP(buf)
			if err != nil {
				break
			}
			a.handleE131(buf[:n], u)
		}
		conn.Close()
		time.Sleep(2 * time.Second)
	}
}

func (a *App) handleE131(b []byte, joined int) {
	if len(b) < 127 {
		return
	}
	if string(b[4:13]) != "ASC-E1.17" {
		return
	}
	universe := int(b[113])<<8 | int(b[114])
	if universe != 0 && universe > 4 {
		return
	}
	startCode := b[125]
	if startCode != 0 {
		return
	}
	// b[125] is the DMX start code; slot data begins at b[126].
	data := b[126:]
	frame := make([]RGB, a.cfg.LEDCount)
	for px := 0; px < a.cfg.LEDCount; px++ {
		o := px * 3
		if o+2 >= len(data) {
			break
		}
		frame[px] = RGB{float64(data[o]) / 255, float64(data[o+1]) / 255, float64(data[o+2]) / 255}
	}
	a.rt.set(frame, 1500*time.Millisecond)
	_ = joined
}

func (a *App) serveArtNet() {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: 6454})
	if err != nil {
		log.Printf("artnet: %v", err)
		return
	}
	defer conn.Close()
	log.Printf("art-net listening on :6454")
	buf := make([]byte, 2048)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		packet := buf[:n]
		if len(packet) < 12 || string(packet[0:8]) != "Art-Net\x00" {
			continue
		}
		op := binary.LittleEndian.Uint16(packet[8:10])
		switch op {
		case 0x2000: // ArtPoll
			_, _ = conn.WriteToUDP(artPollReply(a.currentIP(), a.mac, a.cfg.Name), addr)
		case 0x5000: // ArtDmx
			if len(packet) < 18 {
				continue
			}
			length := int(binary.BigEndian.Uint16(packet[16:18]))
			if length > len(packet)-18 {
				length = len(packet) - 18
			}
			data := packet[18 : 18+length]
			frame := make([]RGB, a.cfg.LEDCount)
			for px := 0; px < a.cfg.LEDCount; px++ {
				o := px * 3
				if o+2 >= len(data) {
					break
				}
				frame[px] = RGB{float64(data[o]) / 255, float64(data[o+1]) / 255, float64(data[o+2]) / 255}
			}
			a.rt.set(frame, 1500*time.Millisecond)
		}
	}
}

func artPollReply(ip, mac, name string) []byte {
	b := make([]byte, 239)
	copy(b[0:8], "Art-Net\x00")
	binary.LittleEndian.PutUint16(b[8:10], 0x2100)
	parsed := net.ParseIP(ip).To4()
	if parsed != nil {
		copy(b[10:14], parsed)
	}
	binary.LittleEndian.PutUint16(b[14:16], 0x1936)
	b[16], b[17] = 0, 14
	b[18], b[19] = 0, 0
	b[20], b[21] = 0x00, 0xff
	b[23] = 0xd0
	short := name
	if len(short) > 17 {
		short = short[:17]
	}
	copy(b[26:44], short)
	long := "WLED emulator for Yandex Station Midi"
	if len(long) > 63 {
		long = long[:63]
	}
	copy(b[44:108], long)
	copy(b[108:172], "#0001 [0000] OK")
	b[172], b[173] = 0, 1       // NumPorts = 1
	b[174], b[175] = 0x80, 0x00 // PortTypes[0] = output DMX512
	b[182] = 0x80               // GoodOutputA[0] = data transmitted
	b[190] = 0x00               // SwOut[0] = universe 0
	b[200] = 0x00               // Style = StNode
	macParts := []byte{0, 0, 0, 0, 0, 0}
	if hw, err := net.ParseMAC(mac); err == nil && len(hw) == 6 {
		copy(macParts, hw)
	}
	copy(b[201:207], macParts) // MAC
	if parsed != nil {
		copy(b[207:211], parsed) // BindIp
	}
	b[211] = 0x01 // BindIndex
	b[212] = 0x08 // Status2: supports 15-bit port address
	return b
}

// WLED UDP Sync implementation (Standard UDP Sync, WLED 16+)
// WLED sends state changes as JSON to multicast 239.255.255.250:21325
// with a simple protocol: first byte = 0x02 (WLED_SYNC), rest = JSON

const (
	udpSyncAddr   = "239.255.255.250"
	udpSyncPort   = 21325
	udpSyncProto  = 0x02
	udpSyncMaxAge = 2 // seconds: ignore packets older than this
)

// WLED Node Sync implementation (Legacy Notifier protocol, WLED 14.x)
// Binary protocol, first byte = 0x00, sent via unicast/broadcast on configurable ports
// recv port default 21324, send port default 65506
// Packet: 41 byte header + 36 bytes per segment

const (
	nodeSyncProto     = 0x00
	nodeSyncMaxAge    = 2 // seconds: ignore packets older than this
	nodeSyncHeaderLen = 41
	nodeSyncSegLen    = 36
)

type nodeSyncMsg struct {
	CallMode       uint8
	Bri            uint8
	Col0           [3]uint8 // RGB
	NightlightOn   uint8
	NightlightMins uint8
	Mode           uint8
	Speed          uint8
	Col0W          uint8
	CompatVersion  uint8
	Col1           [4]uint8 // RGBW
	Intensity      uint8
	Transition     uint16
	Palette        uint8
	Col2           [4]uint8 // RGBW
	FollowUp       uint8
	Timestamp      uint32 // millis + timebase
	TimeSource     uint8
	UnixTime       uint32
	MsTime         uint16
	SyncGroups     uint8
	CCTFlag        uint8 // 0 = CCT supported, 255 = not
	CCT            uint8
	NumSegments    uint8
	SegSize        uint8
	Segments       []nodeSyncSeg
}

type nodeSyncSeg struct {
	ID      uint8
	Start   uint16
	Stop    uint16
	Grouping uint8
	Spacing uint8
	Offset  uint16
	Options uint8
	Opacity uint8
	Mode    uint8
	Speed   uint8
	Intensity uint8
	Palette uint8
	Colors  [3][4]uint8 // 3 colors, each RGBW
	CCT     uint8
	OptionsHi uint8
	Custom1 uint8
	Custom2 uint8
	Custom3 uint8
	StartY  uint16
	StopY   uint16
}

type udpSyncMsg struct {
	On   *bool        `json:"on,omitempty"`
	Bri  *int         `json:"bri,omitempty"`
	Fx   *int         `json:"fx,omitempty"`
	Pal  *int         `json:"pal,omitempty"`
	Sx   *int         `json:"sx,omitempty"`
	Ix   *int         `json:"ix,omitempty"`
	Seg  []udpSyncSeg `json:"seg,omitempty"`
	Ts   int64        `json:"ts"`   // timestamp ms
	Mac  string       `json:"mac"`  // sender MAC
	Sgrp int          `json:"sgrp"` // send groups
	Rgrp int          `json:"rgrp"` // receive groups
}

type udpSyncSeg struct {
	ID  int   `json:"id"`
	On  *bool `json:"on,omitempty"`
	Bri *int  `json:"bri,omitempty"`
	Fx  *int  `json:"fx,omitempty"`
	Pal *int  `json:"pal,omitempty"`
	Sx  *int  `json:"sx,omitempty"`
	Ix  *int  `json:"ix,omitempty"`
}

func (a *App) serveUDPSync() {
	if !a.cfg.UDPSync {
		return
	}
	port := a.cfg.UDPSyncPort
	if port == 0 {
		port = udpSyncPort
	}
	conn, err := net.ListenMulticastUDP("udp4", nil, &net.UDPAddr{
		IP:   net.ParseIP(udpSyncAddr),
		Port: port,
	})
	if err != nil {
		log.Printf("udp sync listen: %v", err)
		return
	}
	defer conn.Close()
	_ = conn.SetReadBuffer(1 << 20)
	log.Printf("udp sync listening on %s:%d (send=%v recv=%v)", udpSyncAddr, port, a.cfg.UDPSend, a.cfg.UDPRecv)

	buf := make([]byte, 4096)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		if n < 2 || buf[0] != udpSyncProto {
			continue
		}
		if !a.cfg.UDPRecv {
			continue
		}
		var msg udpSyncMsg
		if err := json.Unmarshal(buf[1:n], &msg); err != nil {
			continue
		}
		// Check MAC to ignore our own packets
		if msg.Mac == a.macPlain() {
			continue
		}
		// Check receive groups
		if a.cfg.UDPRecvGrp > 0 && msg.Sgrp > 0 {
			if (a.cfg.UDPRecvGrp & msg.Sgrp) == 0 {
				continue
			}
		}
		// Check timestamp (ignore old packets)
		now := time.Now().UnixMilli()
		if msg.Ts > 0 && now-msg.Ts > udpSyncMaxAge*1000 {
			continue
		}
		a.applyUDPSync(msg)
	}
}

func (a *App) applyUDPSync(msg udpSyncMsg) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Ignore sync packets received shortly after a local change (local override)
	// This allows UI/API control to work even when udp_recv is enabled.
	const localOverrideWindow = 2 * time.Second
	if !a.lastLocalChange.IsZero() && time.Since(a.lastLocalChange) < localOverrideWindow {
		return
	}

	if msg.On != nil {
		a.state.On = *msg.On
	}
	if msg.Bri != nil {
		a.state.Bri = *msg.Bri
	}
	if len(a.state.Seg) > 0 {
		seg := a.state.Seg[0]
		if msg.Fx != nil {
			seg.Fx = *msg.Fx
			seg.st = nil
		}
		if msg.Pal != nil {
			seg.Pal = *msg.Pal
		}
		if msg.Sx != nil {
			seg.Sx = *msg.Sx
		}
		if msg.Ix != nil {
			seg.Ix = *msg.Ix
		}
		// Ensure segment covers all LEDs (prevents sync from shrinking segment)
		if seg.Start != 0 || seg.Stop != a.cfg.LEDCount || seg.Len != a.cfg.LEDCount {
			seg.Start = 0
			seg.Stop = a.cfg.LEDCount
			seg.Len = a.cfg.LEDCount
		}
	}
	for _, ss := range msg.Seg {
		if ss.ID >= 0 && ss.ID < len(a.state.Seg) && a.state.Seg[ss.ID] != nil {
			seg := a.state.Seg[ss.ID]
			if ss.On != nil {
				seg.On = *ss.On
			}
			if ss.Bri != nil {
				seg.Bri = *ss.Bri
			}
			if ss.Fx != nil {
				seg.Fx = *ss.Fx
				seg.st = nil
			}
			if ss.Pal != nil {
				seg.Pal = *ss.Pal
			}
			if ss.Sx != nil {
				seg.Sx = *ss.Sx
			}
			if ss.Ix != nil {
				seg.Ix = *ss.Ix
			}
			// Ensure segment covers all LEDs
			if seg.Start != 0 || seg.Stop != a.cfg.LEDCount || seg.Len != a.cfg.LEDCount {
				seg.Start = 0
				seg.Stop = a.cfg.LEDCount
				seg.Len = a.cfg.LEDCount
			}
		}
	}
	a.state.Normalize(a.cfg.LEDCount)
	a.beginTransition()
	a.markDirty()
}

func (a *App) sendUDPSyncData(on bool, bri, fx, pal, sx, ix int) {
	if !a.cfg.UDPSync || !a.cfg.UDPSend {
		return
	}
	port := a.cfg.UDPSyncPort
	if port == 0 {
		port = udpSyncPort
	}
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{
		IP:   net.ParseIP(udpSyncAddr),
		Port: port,
	})
	if err != nil {
		return
	}
	defer conn.Close()

	msg := udpSyncMsg{
		On:   &on,
		Bri:  &bri,
		Fx:   &fx,
		Pal:  &pal,
		Sx:   &sx,
		Ix:   &ix,
		Ts:   time.Now().UnixMilli(),
		Mac:  a.macPlain(),
		Sgrp: a.cfg.UDPSendGrp,
		Rgrp: a.cfg.UDPRecvGrp,
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	pkt := make([]byte, 1+len(data))
	pkt[0] = udpSyncProto
	copy(pkt[1:], data)
	_, _ = conn.Write(pkt)
}

func parseNodeSyncPacket(b []byte) (nodeSyncMsg, bool) {
	if len(b) < nodeSyncHeaderLen {
		return nodeSyncMsg{}, false
	}
	if b[0] != nodeSyncProto {
		return nodeSyncMsg{}, false
	}

	msg := nodeSyncMsg{
		CallMode:       b[1],
		Bri:            b[2],
		Col0:           [3]uint8{b[3], b[4], b[5]},
		NightlightOn:   b[6],
		NightlightMins: b[7],
		Mode:           b[8],
		Speed:          b[9],
		Col0W:          b[10],
		CompatVersion:  b[11],
		Col1:           [4]uint8{b[12], b[13], b[14], b[15]},
		Intensity:      b[16],
		Transition:     uint16(b[17]) | (uint16(b[18]) << 8),
		Palette:        b[19],
		Col2:           [4]uint8{b[20], b[21], b[22], b[23]},
		FollowUp:       b[24],
		Timestamp:      uint32(b[25])<<24 | uint32(b[26])<<16 | uint32(b[27])<<8 | uint32(b[28]),
		TimeSource:     b[29],
		UnixTime:       uint32(b[30])<<24 | uint32(b[31])<<16 | uint32(b[32])<<8 | uint32(b[33]),
		MsTime:         uint16(b[34])<<8 | uint16(b[35]),
		SyncGroups:     b[36],
		CCTFlag:        b[37],
		CCT:            b[38],
		NumSegments:    b[39],
		SegSize:        b[40],
	}

	// Parse segments
	segCount := int(msg.NumSegments)
	segSize := int(msg.SegSize)
	if segSize != nodeSyncSegLen {
		// Unknown segment size, try to parse anyway
		segSize = nodeSyncSegLen
	}
	expectedLen := nodeSyncHeaderLen + segCount*segSize
	if len(b) < expectedLen {
		// Truncated packet, parse what we can
		segCount = (len(b) - nodeSyncHeaderLen) / segSize
	}
	if segCount > 16 {
		segCount = 16
	}

	msg.Segments = make([]nodeSyncSeg, segCount)
	for i := 0; i < segCount; i++ {
		ofs := nodeSyncHeaderLen + i*segSize
		if ofs+segSize > len(b) {
			break
		}
		seg := nodeSyncSeg{
			ID:        b[ofs+0],
			Start:     uint16(b[ofs+1])<<8 | uint16(b[ofs+2]),
			Stop:      uint16(b[ofs+3])<<8 | uint16(b[ofs+4]),
			Grouping:  b[ofs+5],
			Spacing:   b[ofs+6],
			Offset:    uint16(b[ofs+7])<<8 | uint16(b[ofs+8]),
			Options:   b[ofs+9],
			Opacity:   b[ofs+10],
			Mode:      b[ofs+11],
			Speed:     b[ofs+12],
			Intensity: b[ofs+13],
			Palette:   b[ofs+14],
			CCT:       b[ofs+27],
			OptionsHi: b[ofs+28],
			Custom1:   b[ofs+29],
			Custom2:   b[ofs+30],
			Custom3:   b[ofs+31],
			StartY:    uint16(b[ofs+32])<<8 | uint16(b[ofs+33]),
			StopY:     uint16(b[ofs+34])<<8 | uint16(b[ofs+35]),
		}
		copy(seg.Colors[0][:], b[ofs+15:ofs+19])
		copy(seg.Colors[1][:], b[ofs+19:ofs+23])
		copy(seg.Colors[2][:], b[ofs+23:ofs+27])
		msg.Segments[i] = seg
	}
	return msg, true
}

func (a *App) applyNodeSync(msg nodeSyncMsg) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Ignore sync packets received shortly after a local change (local override)
	const localOverrideWindow = 2 * time.Second
	if !a.lastLocalChange.IsZero() && time.Since(a.lastLocalChange) < localOverrideWindow {
		return
	}

	// Apply main segment state (segment 0)
	if len(a.state.Seg) > 0 {
		seg := a.state.Seg[0]
		seg.On = true
		seg.Bri = int(msg.Bri)
		seg.Fx = int(msg.Mode)
		seg.Sx = int(msg.Speed)
		seg.Ix = int(msg.Intensity)
		seg.Pal = int(msg.Palette)
		// Primary color
		seg.Col[0] = Color{int(msg.Col0[0]), int(msg.Col0[1]), int(msg.Col0[2])}
		if msg.CompatVersion > 0 {
			// White component in primary color
			if len(seg.Col) > 3 {
				// RGBW not directly supported in our Color type, but we can store W in Col[3] if extended
			}
		}
		// Secondary color
		if msg.CompatVersion > 1 {
			if len(seg.Col) > 1 {
				seg.Col[1] = Color{int(msg.Col1[0]), int(msg.Col1[1]), int(msg.Col1[2])}
			}
		}
		// Tertiary color
		if msg.CompatVersion > 6 {
			if len(seg.Col) > 2 {
				seg.Col[2] = Color{int(msg.Col2[0]), int(msg.Col2[1]), int(msg.Col2[2])}
			}
		}
		seg.st = nil // reset effect state
		// Ensure segment covers all LEDs (prevents sync from shrinking segment)
		if seg.Start != 0 || seg.Stop != a.cfg.LEDCount || seg.Len != a.cfg.LEDCount {
			seg.Start = 0
			seg.Stop = a.cfg.LEDCount
			seg.Len = a.cfg.LEDCount
		}
	}

	// Apply segment-specific data if compat >= 11
	if msg.CompatVersion >= 11 {
		for _, s := range msg.Segments {
			if int(s.ID) >= len(a.state.Seg) {
				continue
			}
			seg := a.state.Seg[s.ID]
			if seg == nil {
				continue
			}
			seg.On = true
			seg.Fx = int(s.Mode)
			seg.Sx = int(s.Speed)
			seg.Ix = int(s.Intensity)
			seg.Pal = int(s.Palette)
			seg.Grp = int(s.Grouping)
			seg.Spc = int(s.Spacing)
			seg.Of = int(s.Offset)
			seg.Start = int(s.Start)
			seg.Stop = int(s.Stop)
			// Options: bit 0=selected, 1=reverse, 2=on, 3=mirror
			seg.Sel = (s.Options & 0x01) != 0
			seg.Rev = (s.Options & 0x02) != 0
			seg.On = (s.Options & 0x04) != 0
			// Colors
			seg.Col[0] = Color{int(s.Colors[0][0]), int(s.Colors[0][1]), int(s.Colors[0][2])}
			seg.Col[1] = Color{int(s.Colors[1][0]), int(s.Colors[1][1]), int(s.Colors[1][2])}
			seg.Col[2] = Color{int(s.Colors[2][0]), int(s.Colors[2][1]), int(s.Colors[2][2])}
			seg.st = nil
			// Always ensure segment covers all LEDs on this device (sync data is for effect/color, not LED count)
			seg.Start = 0
			seg.Stop = a.cfg.LEDCount
			seg.Len = a.cfg.LEDCount
		}
	} else {
		// For compat < 11, ensure main segment covers all LEDs
		if len(a.state.Seg) > 0 {
			seg := a.state.Seg[0]
			if seg.Start != 0 || seg.Stop != a.cfg.LEDCount || seg.Len != a.cfg.LEDCount {
				seg.Start = 0
				seg.Stop = a.cfg.LEDCount
				seg.Len = a.cfg.LEDCount
			}
		}
	}

	// Nightlight
	a.state.Nl.On = msg.NightlightOn != 0
	if msg.NightlightMins > 0 {
		a.state.Nl.Dur = int(msg.NightlightMins)
	}

	// Transition
	if msg.CompatVersion > 3 && msg.Transition > 0 {
		a.state.Transition = int(msg.Transition)
	}

	a.state.Normalize(a.cfg.LEDCount)
	a.beginTransition()
	a.markDirty()
}

func (a *App) sendNodeSyncData() {
	if !a.cfg.NodeSync || !a.cfg.NodeSyncSend {
		return
	}
	sendPort := a.cfg.NodeSyncSendPort
	if sendPort == 0 {
		sendPort = 65506
	}

	// Build the Node Sync packet - copy all needed state under lock
	a.mu.Lock()
	on := a.state.On
	bri := a.state.Bri
	transition := uint16(a.state.Transition)
	nightlightOn := uint8(0)
	nightlightMins := uint8(0)
	if a.state.Nl.On {
		nightlightOn = 1
		nightlightMins = uint8(a.state.Nl.Dur)
	}
	
	// Copy segment data
	numSegs := len(a.state.Seg)
	if numSegs > 16 {
		numSegs = 16
	}
	segData := make([]struct {
		ID       int
		Start    int
		Stop     int
		Grp      int
		Spc      int
		Of       int
		Sel      bool
		Rev      bool
		On       bool
		Mi       bool
		Bri      int
		Fx       int
		Sx       int
		Ix       int
		Pal      int
		Col      [3][3]int // max 3 colors, each RGB
	}, numSegs)
	
	mainSeg := a.state.Seg[0]
	mode := 0
	speed := 0
	palette := 0
	intensity := 0
	var col0 [3]uint8
	var col1 [4]uint8
	var col2 [4]uint8
	
	if mainSeg != nil {
		mode = mainSeg.Fx
		speed = mainSeg.Sx
		palette = mainSeg.Pal
		intensity = mainSeg.Ix
		if len(mainSeg.Col) > 0 {
			col0 = [3]uint8{uint8(mainSeg.Col[0][0]), uint8(mainSeg.Col[0][1]), uint8(mainSeg.Col[0][2])}
		}
		if len(mainSeg.Col) > 1 {
			col1 = [4]uint8{uint8(mainSeg.Col[1][0]), uint8(mainSeg.Col[1][1]), uint8(mainSeg.Col[1][2]), 0}
		}
		if len(mainSeg.Col) > 2 {
			col2 = [4]uint8{uint8(mainSeg.Col[2][0]), uint8(mainSeg.Col[2][1]), uint8(mainSeg.Col[2][2]), 0}
		}
	}
	
	for i := 0; i < numSegs; i++ {
		if i < len(a.state.Seg) && a.state.Seg[i] != nil {
			s := a.state.Seg[i]
			segData[i].ID = s.ID
			segData[i].Start = s.Start
			segData[i].Stop = s.Stop
			segData[i].Grp = s.Grp
			segData[i].Spc = s.Spc
			segData[i].Of = s.Of
			segData[i].Sel = s.Sel
			segData[i].Rev = s.Rev
			segData[i].On = s.On
			segData[i].Mi = s.Mi
			segData[i].Bri = s.Bri
			segData[i].Fx = s.Fx
			segData[i].Sx = s.Sx
			segData[i].Ix = s.Ix
			segData[i].Pal = s.Pal
			for c := 0; c < 3 && c < len(s.Col); c++ {
				segData[i].Col[c][0] = s.Col[c][0]
				segData[i].Col[c][1] = s.Col[c][1]
				segData[i].Col[c][2] = s.Col[c][2]
			}
		}
	}
	a.mu.Unlock()

	// Build packet: 41 byte header + segments
	pktSize := nodeSyncHeaderLen + numSegs*nodeSyncSegLen
	pkt := make([]byte, pktSize)

	// Header
	pkt[0] = nodeSyncProto
	pkt[1] = 1 // CALL_MODE_DIRECT_CHANGE
	if on {
		pkt[2] = uint8(bri)
	} else {
		pkt[2] = 0
	}
	pkt[3] = col0[0]
	pkt[4] = col0[1]
	pkt[5] = col0[2]
	pkt[6] = nightlightOn
	pkt[7] = nightlightMins
	pkt[8] = uint8(mode)
	pkt[9] = uint8(speed)
	pkt[10] = 0 // col0 W
	pkt[11] = 12 // compat version (WLED 16+ protocol v12)
	pkt[12] = col1[0]
	pkt[13] = col1[1]
	pkt[14] = col1[2]
	pkt[15] = col1[3]
	pkt[16] = uint8(intensity)
	pkt[17] = uint8(transition & 0xFF)
	pkt[18] = uint8(transition >> 8)
	pkt[19] = uint8(palette)
	pkt[20] = col2[0]
	pkt[21] = col2[1]
	pkt[22] = col2[2]
	pkt[23] = col2[3]
	pkt[24] = 0 // followUp
	// Timestamp: millis since boot (approximate)
	now := time.Since(a.start).Milliseconds()
	pkt[25] = uint8(now >> 24)
	pkt[26] = uint8(now >> 16)
	pkt[27] = uint8(now >> 8)
	pkt[28] = uint8(now)
	pkt[29] = 0 // time source (none)
	pkt[30] = 0
	pkt[31] = 0
	pkt[32] = 0
	pkt[33] = 0
	pkt[34] = 0
	pkt[35] = 0
	pkt[36] = uint8(a.cfg.NodeSyncSendGrp)
	pkt[37] = 255 // no CCT
	pkt[38] = 0
	pkt[39] = uint8(numSegs)
	pkt[40] = nodeSyncSegLen

	// Segments
	for i := 0; i < numSegs; i++ {
		s := segData[i]
		ofs := nodeSyncHeaderLen + i*nodeSyncSegLen
		pkt[ofs+0] = uint8(s.ID)
		pkt[ofs+1] = uint8(s.Start >> 8)
		pkt[ofs+2] = uint8(s.Start & 0xFF)
		pkt[ofs+3] = uint8(s.Stop >> 8)
		pkt[ofs+4] = uint8(s.Stop & 0xFF)
		pkt[ofs+5] = uint8(s.Grp)
		pkt[ofs+6] = uint8(s.Spc)
		pkt[ofs+7] = uint8(s.Of >> 8)
		pkt[ofs+8] = uint8(s.Of & 0xFF)
		opts := uint8(0)
		if s.Sel {
			opts |= 0x01
		}
		if s.Rev {
			opts |= 0x02
		}
		if s.On {
			opts |= 0x04
		}
		if s.Mi {
			opts |= 0x08
		}
		pkt[ofs+9] = opts
		pkt[ofs+10] = uint8(s.Bri) // opacity
		pkt[ofs+11] = uint8(s.Fx)
		pkt[ofs+12] = uint8(s.Sx)
		pkt[ofs+13] = uint8(s.Ix)
		pkt[ofs+14] = uint8(s.Pal)
		pkt[ofs+15] = uint8(s.Col[0][0])
		pkt[ofs+16] = uint8(s.Col[0][1])
		pkt[ofs+17] = uint8(s.Col[0][2])
		pkt[ofs+18] = 0
		pkt[ofs+19] = uint8(s.Col[1][0])
		pkt[ofs+20] = uint8(s.Col[1][1])
		pkt[ofs+21] = uint8(s.Col[1][2])
		pkt[ofs+22] = 0
		pkt[ofs+23] = uint8(s.Col[2][0])
		pkt[ofs+24] = uint8(s.Col[2][1])
		pkt[ofs+25] = uint8(s.Col[2][2])
		pkt[ofs+26] = 0
		pkt[ofs+27] = 0 // CCT
		pkt[ofs+28] = 0 // options hi
		pkt[ofs+29] = 0 // custom1
		pkt[ofs+30] = 0 // custom2
		pkt[ofs+31] = 0 // custom3
		pkt[ofs+32] = 0
		pkt[ofs+33] = 0
		pkt[ofs+34] = 0
		pkt[ofs+35] = 0
	}

	// Send to broadcast address
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{
		IP:   net.IPv4(255, 255, 255, 255),
		Port: sendPort,
	})
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = conn.Write(pkt)
}
