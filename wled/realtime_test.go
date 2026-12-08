package main

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func testApp() *App {
	return &App{cfg: &Config{LEDCount: 24}}
}

func TestE131ParsesSlotsAfterStartCode(t *testing.T) {
	a := testApp()
	slots := make([]byte, 72)
	for i := 0; i < 24; i++ {
		slots[i*3] = 255 // red
	}
	pkt := make([]byte, 126+len(slots))
	copy(pkt[4:16], "ASC-E1.17\x00\x00\x00")
	pkt[113], pkt[114] = 0, 1 // universe 1
	pkt[125] = 0              // DMX start code
	copy(pkt[126:], slots)

	a.handleE131(pkt, 1)
	frame, ok := a.rt.get()
	if !ok {
		t.Fatal("realtime frame not active")
	}
	if len(frame) != 24 {
		t.Fatalf("got %d pixels", len(frame))
	}
	if frame[0].R != 1 || frame[0].G != 0 || frame[0].B != 0 {
		t.Fatalf("pixel 0 = %+v, want red", frame[0])
	}
	if frame[23].R != 1 || frame[23].G != 0 || frame[23].B != 0 {
		t.Fatalf("pixel 23 = %+v, want red", frame[23])
	}
}

func TestE131RejectsBadStartCode(t *testing.T) {
	a := testApp()
	pkt := make([]byte, 127+72)
	copy(pkt[4:16], "ASC-E1.17\x00\x00\x00")
	pkt[113], pkt[114] = 0, 1
	pkt[125] = 0xDD // non-zero start code (RDM etc.)
	a.handleE131(pkt, 1)
	if _, ok := a.rt.get(); ok {
		t.Fatal("frame with non-zero start code must be ignored")
	}
}

func TestRealtimeProtocols(t *testing.T) {
	count := 24
	cases := []struct {
		name string
		pkt  []byte
		want RGB
		idx  int
	}{
		{"DRGB", append([]byte{2, 5}, repeat(10, 20, 30, count)...), RGB{10.0 / 255, 20.0 / 255, 30.0 / 255}, 0},
		{"DRGBW", append([]byte{3, 5}, repeatRGBW(40, 50, 60, 0, count)...), RGB{40.0 / 255, 50.0 / 255, 60.0 / 255}, 5},
		{"WARLS", []byte{1, 5, 3, 70, 80, 90}, RGB{70.0 / 255, 80.0 / 255, 90.0 / 255}, 2},
		{"DNRGB", append([]byte{4, 5, 0, 10}, repeat(100, 110, 120, 2)...), RGB{100.0 / 255, 110.0 / 255, 120.0 / 255}, 10},
	}
	for _, c := range cases {
		frame, _, ok := parseRealtimePacket(c.pkt, count)
		if !ok {
			t.Fatalf("%s: not parsed", c.name)
		}
		if frame[c.idx] != c.want {
			t.Fatalf("%s: pixel %d = %+v, want %+v", c.name, c.idx, frame[c.idx], c.want)
		}
	}
}

func repeat(r, g, b byte, n int) []byte {
	out := make([]byte, 0, n*3)
	for i := 0; i < n; i++ {
		out = append(out, r, g, b)
	}
	return out
}

func repeatRGBW(r, g, b, w byte, n int) []byte {
	out := make([]byte, 0, n*4)
	for i := 0; i < n; i++ {
		out = append(out, r, g, b, w)
	}
	return out
}

func TestArtPollReplyLayout(t *testing.T) {
	reply := artPollReply("192.168.1.104", "3C:0B:4F:60:EC:D8", "Station Midi")
	if len(reply) != 239 {
		t.Fatalf("length = %d, want 239", len(reply))
	}
	if string(reply[0:8]) != "Art-Net\x00" {
		t.Fatal("bad ID")
	}
	if got := binary.LittleEndian.Uint16(reply[8:10]); got != 0x2100 {
		t.Fatalf("opcode = %#x", got)
	}
	if got := binary.LittleEndian.Uint16(reply[14:16]); got != 0x1936 {
		t.Fatalf("port = %#x", got)
	}
	if got := binary.BigEndian.Uint16(reply[172:174]); got != 1 {
		t.Fatalf("num ports = %d", got)
	}
	if got := net.IP(reply[207:211]).String(); got != "192.168.1.104" {
		t.Fatalf("bind ip = %s", got)
	}
	if got := net.HardwareAddr(reply[201:207]).String(); got != "3c:0b:4f:60:ec:d8" {
		t.Fatalf("mac = %s", got)
	}
}

func TestRTFrameExpires(t *testing.T) {
	var rt RT
	rt.set([]RGB{{1, 0, 0}}, 30*time.Millisecond)
	if _, ok := rt.get(); !ok {
		t.Fatal("fresh frame should be active")
	}
	time.Sleep(50 * time.Millisecond)
	if _, ok := rt.get(); ok {
		t.Fatal("expired frame should be inactive")
	}
}
