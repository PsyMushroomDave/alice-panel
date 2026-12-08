package main

import (
	"encoding/binary"
	"log"
	"net"
	"strings"
	"time"
)

func (a *App) startMDNS() {
	if !a.cfg.MDNS {
		return
	}
	go a.mdnsLoop()
}

func (a *App) mdnsNames() (instance, host, service string) {
	mac := strings.ReplaceAll(strings.ToLower(a.mac), ":", "")
	if len(mac) > 6 {
		mac = mac[len(mac)-6:]
	}
	instance = "WLED-" + mac
	host = "wled-" + mac + ".local"
	service = "_wled._tcp.local"
	return
}

func (a *App) mdnsLoop() {
	for {
		err := a.mdnsServe()
		if err != nil {
			log.Printf("mdns: %v (retrying in 5s)", err)
			time.Sleep(5 * time.Second)
		}
	}
}

func (a *App) mdnsServe() error {
	group := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	conn, err := net.ListenMulticastUDP("udp4", nil, group)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetReadBuffer(1 << 20)
	log.Printf("mdns responder active")

	go func() {
		// Unsolicited announcement, useful right after boot.
		buf := a.mdnsPacket("", true)
		_, _ = conn.WriteToUDP(buf, group)
	}()

	buf := make([]byte, 9000)
	for {
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			return err
		}
		q, ok := mdnsQuestion(buf[:n])
		if !ok {
			continue
		}
		resp := a.mdnsPacket(q, false)
		if resp == nil {
			continue
		}
		_, _ = conn.WriteToUDP(resp, src)
		_, _ = conn.WriteToUDP(resp, group)
	}
}

func (a *App) mdnsPacket(question string, announce bool) []byte {
	instance, host, service := a.mdnsNames()
	instanceFQDN := instance + "." + service
	httpService := "_http._tcp.local"
	httpInstance := instance + "." + httpService

	q := strings.ToLower(strings.TrimSuffix(question, "."))

	var answers, additionals [][]byte
	ptr := func(name, target string) []byte {
		return dnsRecord(name, 12, 0x0001, encodeName(target))
	}
	srv := func(name, target string, port uint16) []byte {
		rd := make([]byte, 6, 6+len(encodeName(target)))
		binary.BigEndian.PutUint16(rd[0:2], 0)
		binary.BigEndian.PutUint16(rd[2:4], 0)
		binary.BigEndian.PutUint16(rd[4:6], port)
		rd = append(rd, encodeName(target)...)
		return dnsRecord(name, 33, 0x8001, rd)
	}
	txt := func(name string, entries ...string) []byte {
		var rd []byte
		for _, e := range entries {
			if len(e) > 255 {
				e = e[:255]
			}
			rd = append(rd, byte(len(e)))
			rd = append(rd, e...)
		}
		return dnsRecord(name, 16, 0x8001, rd)
	}
	arec := func(name string) []byte {
		ip := net.ParseIP(a.currentIP()).To4()
		if ip == nil {
			ip = net.IPv4(127, 0, 0, 1).To4()
		}
		return dnsRecord(name, 1, 0x8001, ip)
	}
	answered := false
	switch {
	case announce || q == "":
	case q == service || q == httpService:
		if q == service {
			answers = append(answers, ptr(service, instanceFQDN))
		} else {
			answers = append(answers, ptr(httpService, httpInstance))
		}
		answers = append(answers, srv(instanceFQDN, host, uint16(a.cfg.HTTPPort)))
		answers = append(answers, txt(instanceFQDN, "ver=0.14.4", "mac="+a.macPlain(), "name="+a.cfg.Name, "dt="))
		additionals = append(additionals, arec(host))
		answered = true
	case q == instanceFQDN || q == instance:
		answers = append(answers, srv(instanceFQDN, host, uint16(a.cfg.HTTPPort)))
		answers = append(answers, txt(instanceFQDN, "ver=0.14.4", "mac="+a.macPlain(), "name="+a.cfg.Name, "dt="))
		additionals = append(additionals, arec(host))
		answered = true
	case q == strings.TrimSuffix(host, "."):
		answers = append(answers, arec(host))
		answered = true
	}
	if !announce && !answered {
		return nil
	}
	if announce {
		answers = append(answers,
			ptr(service, instanceFQDN),
			srv(instanceFQDN, host, uint16(a.cfg.HTTPPort)),
			txt(instanceFQDN, "ver=0.14.4", "mac="+a.macPlain(), "name="+a.cfg.Name, "dt="),
			arec(host),
		)
	}
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[2:4], 0x8400) // response, authoritative
	binary.BigEndian.PutUint16(hdr[6:8], uint16(len(answers)))
	binary.BigEndian.PutUint16(hdr[10:12], uint16(len(additionals)))
	out := hdr
	for _, r := range answers {
		out = append(out, r...)
	}
	for _, r := range additionals {
		out = append(out, r...)
	}
	return out
}

func dnsRecord(name string, typ uint16, class uint16, rdata []byte) []byte {
	b := encodeName(name)
	tmp := make([]byte, 10)
	binary.BigEndian.PutUint16(tmp[0:2], typ)
	binary.BigEndian.PutUint16(tmp[2:4], class)
	binary.BigEndian.PutUint32(tmp[4:8], 120)
	binary.BigEndian.PutUint16(tmp[8:10], uint16(len(rdata)))
	b = append(b, tmp...)
	b = append(b, rdata...)
	return b
}

func encodeName(name string) []byte {
	name = strings.TrimSuffix(name, ".")
	var out []byte
	for _, label := range strings.Split(name, ".") {
		if label == "" {
			continue
		}
		if len(label) > 63 {
			label = label[:63]
		}
		out = append(out, byte(len(label)))
		out = append(out, label...)
	}
	return append(out, 0)
}

func decodeName(buf []byte, off int) (string, int, bool) {
	var labels []string
	for i := 0; i < 128; i++ {
		if off >= len(buf) {
			return "", off, false
		}
		l := int(buf[off])
		if l == 0 {
			off++
			return strings.Join(labels, "."), off, true
		}
		if l&0xc0 == 0xc0 {
			if off+1 >= len(buf) {
				return "", off, false
			}
			ptr := int(buf[off]&0x3f)<<8 | int(buf[off+1])
			sub, _, ok := decodeName(buf, ptr)
			if ok {
				labels = append(labels, strings.Split(sub, ".")...)
			}
			return strings.Join(labels, "."), off + 2, true
		}
		off++
		if off+l > len(buf) {
			return "", off, false
		}
		labels = append(labels, string(buf[off:off+l]))
		off += l
	}
	return "", off, false
}

func mdnsQuestion(buf []byte) (string, bool) {
	if len(buf) < 12 {
		return "", false
	}
	qd := int(binary.BigEndian.Uint16(buf[4:6]))
	off := 12
	for i := 0; i < qd; i++ {
		name, next, ok := decodeName(buf, off)
		if !ok {
			return "", false
		}
		off = next
		if off+4 > len(buf) {
			return "", false
		}
		typ := binary.BigEndian.Uint16(buf[off : off+2])
		off += 4
		if typ == 12 || typ == 1 || typ == 33 || typ == 16 {
			if i == 0 {
				return name, true
			}
		}
	}
	return "", false
}
