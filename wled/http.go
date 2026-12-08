package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type server struct {
	app *App
}

func (a *App) startHTTP() {
	s := &server{app: a}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.index)
	mux.HandleFunc("/win", s.index)
	mux.HandleFunc("/station-top.png", s.stationTop)
	mux.HandleFunc("/json/info", s.jsonInfo)
	mux.HandleFunc("/json/state", s.jsonState)
	mux.HandleFunc("/json/si", s.jsonSI)
	mux.HandleFunc("/json/effects", s.jsonEffects)
	mux.HandleFunc("/json/palettes", s.jsonPalettes)
	mux.HandleFunc("/json/presets", s.presets)
	mux.HandleFunc("/json/cfg", s.jsonCfg)
	mux.HandleFunc("/json", s.jsonRoot)
	mux.HandleFunc("/presets.json", s.presets)
	mux.HandleFunc("/ws", s.websocket)
	mux.HandleFunc("/api/status", s.status)
	mux.HandleFunc("/api/frame", s.frame)
	mux.HandleFunc("/api/mode", s.mode)
	mux.HandleFunc("/api/release", s.release)
	mux.HandleFunc("/api/reclaim", s.reclaim)
	mux.HandleFunc("/api/sync", s.syncConfig)
	mux.HandleFunc("/api/config", s.config)
	addr := fmt.Sprintf("0.0.0.0:%d", a.cfg.HTTPPort)
	srv := &http.Server{
		Addr:              addr,
		Handler:           cors(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	logf("http listening on %s", addr)
	if err := srv.ListenAndServe(); err != nil {
		logf("http: %v", err)
	}
}

func logf(format string, args ...any) {
	println(time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) stationTop(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(webStationTop)
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/win" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(webIndex)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

func (s *server) jsonInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.app.Info())
}

func (s *server) jsonState(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		st := s.app.StateSnapshot()
		writeJSON(w, st)
	case http.MethodPost:
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		var p StatePatch
		if err := json.Unmarshal(body, &p); err != nil {
			http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
			return
		}
		s.app.ApplyPatch(p)
		// WLED answers a verbose request with the complete new state.
		if p.V != nil && *p.V {
			writeJSON(w, s.app.StateSnapshot())
			return
		}
		writeJSON(w, map[string]any{"success": true})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *server) jsonRoot(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		s.jsonState(w, r)
		return
	}
	writeJSON(w, map[string]any{
		"state":    s.app.StateSnapshot(),
		"info":     s.app.Info(),
		"effects":  s.app.EffectsJSON(),
		"palettes": s.app.PalettesJSON(),
	})
}

// jsonSI is WLED's compact "state + info" endpoint used for polling.
func (s *server) jsonSI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"state": s.app.StateSnapshot(),
		"info":  s.app.Info(),
	})
}

// jsonCfg exposes the small part of the device configuration that clients
// (Home Assistant, the WLED app) use to learn the LED setup.
func (s *server) jsonCfg(w http.ResponseWriter, r *http.Request) {
	count := s.app.cfg.LEDCount
	writeJSON(w, map[string]any{
		"hw": map[string]any{
			"led": map[string]any{
				"total": count,
				"count": 1,
				"ins": []map[string]any{{
					"start": 0,
					"len":   count,
					"pin":   []int{2},
					"order": 0,
					"rev":   false,
					"skip":  0,
					"type":  22,
					"ref":   false,
					"rgbwm": 255,
					"freq":  0,
				}},
			},
		},
	})
}

func (s *server) jsonEffects(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.app.EffectsJSON())
}

func (s *server) jsonPalettes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.app.PalettesJSON())
}

func (s *server) presets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, s.app.Presets())
	case http.MethodPost:
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		var in map[string]Preset
		if err := json.Unmarshal(body, &in); err != nil {
			http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
			return
		}
		if err := s.app.SavePresets(in); err != nil {
			http.Error(w, `{"error":"save failed"}`, http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"success": true})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *server) status(w http.ResponseWriter, r *http.Request) {
	mode, yielding := s.app.Mode()
	st := s.app.StateSnapshot()
	writeJSON(w, map[string]any{
		"mode":      mode,
		"yielding":  yielding,
		"on":        st.On,
		"owned":     s.app.out.Owned(),
		"fps":       s.app.cfg.FPS,
		"led_count": s.app.cfg.LEDCount,
		"ip":        s.app.ip,
		"mac":       s.app.mac,
		"name":      s.app.cfg.Name,
		"version":   version,
		"uptime":    int(time.Since(s.app.start).Seconds()),
		"live":      s.app.rt.active(),
		"color":     s.app.cfg.Color,
	})
}

func (s *server) frame(w http.ResponseWriter, r *http.Request) {
	frame, bri, _ := s.app.FrameSnapshot()
	out := make([]string, len(frame))
	for i, c := range frame {
		r := int(clamp01(c.R)*255 + 0.5)
		g := int(clamp01(c.G)*255 + 0.5)
		b := int(clamp01(c.B)*255 + 0.5)
		out[i] = fmt.Sprintf("#%02x%02x%02x", r, g, b)
	}
	writeJSON(w, map[string]any{
		"frame": out,
		"bri":   bri,
		"live":  s.app.rt.active(),
	})
}

func (s *server) mode(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var body struct {
			Mode string `json:"mode"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.EqualFold(body.Mode, "alice") {
			s.app.SetMode("alice")
		} else if strings.EqualFold(body.Mode, "wled") {
			s.app.SetMode("wled")
		}
	}
	mode, yielding := s.app.Mode()
	writeJSON(w, map[string]any{"mode": mode, "yielding": yielding})
}

func (s *server) release(w http.ResponseWriter, r *http.Request) {
	s.app.SetMode("alice")
	writeJSON(w, map[string]any{"mode": "alice"})
}

func (s *server) reclaim(w http.ResponseWriter, r *http.Request) {
	s.app.SetMode("wled")
	writeJSON(w, map[string]any{"mode": "wled"})
}

func (s *server) syncConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.app.cfg
	if r.Method == http.MethodPost {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		var p struct {
			Language           *string `json:"language"`
			UDPSync            *bool   `json:"udp_sync"`
			UDPSyncPort        *int    `json:"udp_sync_port"`
			UDPSend            *bool   `json:"udp_send"`
			UDPRecv            *bool   `json:"udp_recv"`
			UDPSendGrp         *int    `json:"udp_send_grp"`
			UDPRecvGrp         *int    `json:"udp_recv_grp"`
			NodeSync           *bool   `json:"node_sync"`
			NodeSyncPort       *int    `json:"node_sync_port"`
			NodeSyncSendPort   *int    `json:"node_sync_send_port"`
			NodeSyncSend       *bool   `json:"node_sync_send"`
			NodeSyncRecv       *bool   `json:"node_sync_recv"`
			NodeSyncSendGrp    *int    `json:"node_sync_send_grp"`
			NodeSyncRecvGrp    *int    `json:"node_sync_recv_grp"`
		}
		if err := json.Unmarshal(body, &p); err != nil {
			http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
			return
		}
		if p.Language != nil {
			cfg.Language = *p.Language
			s.app.cfg.Language = *p.Language
		}
		if p.UDPSync != nil {
			cfg.UDPSync = *p.UDPSync
			s.app.cfg.UDPSync = *p.UDPSync
		}
		if p.UDPSyncPort != nil {
			cfg.UDPSyncPort = *p.UDPSyncPort
			s.app.cfg.UDPSyncPort = *p.UDPSyncPort
		}
		if p.UDPSend != nil {
			cfg.UDPSend = *p.UDPSend
			s.app.cfg.UDPSend = *p.UDPSend
		}
		if p.UDPRecv != nil {
			cfg.UDPRecv = *p.UDPRecv
			s.app.cfg.UDPRecv = *p.UDPRecv
		}
		if p.UDPSendGrp != nil {
			cfg.UDPSendGrp = *p.UDPSendGrp
			s.app.cfg.UDPSendGrp = *p.UDPSendGrp
		}
		if p.UDPRecvGrp != nil {
			cfg.UDPRecvGrp = *p.UDPRecvGrp
			s.app.cfg.UDPRecvGrp = *p.UDPRecvGrp
		}
		if p.NodeSync != nil {
			cfg.NodeSync = *p.NodeSync
			s.app.cfg.NodeSync = *p.NodeSync
		}
		if p.NodeSyncPort != nil {
			cfg.NodeSyncPort = *p.NodeSyncPort
			s.app.cfg.NodeSyncPort = *p.NodeSyncPort
		}
		if p.NodeSyncSendPort != nil {
			cfg.NodeSyncSendPort = *p.NodeSyncSendPort
			s.app.cfg.NodeSyncSendPort = *p.NodeSyncSendPort
		}
		if p.NodeSyncSend != nil {
			cfg.NodeSyncSend = *p.NodeSyncSend
			s.app.cfg.NodeSyncSend = *p.NodeSyncSend
		}
		if p.NodeSyncRecv != nil {
			cfg.NodeSyncRecv = *p.NodeSyncRecv
			s.app.cfg.NodeSyncRecv = *p.NodeSyncRecv
		}
		if p.NodeSyncSendGrp != nil {
			cfg.NodeSyncSendGrp = *p.NodeSyncSendGrp
			s.app.cfg.NodeSyncSendGrp = *p.NodeSyncSendGrp
		}
		if p.NodeSyncRecvGrp != nil {
			cfg.NodeSyncRecvGrp = *p.NodeSyncRecvGrp
			s.app.cfg.NodeSyncRecvGrp = *p.NodeSyncRecvGrp
		}
		_ = saveJSON("/data/opt/wled/config.json", cfg)
	}
	writeJSON(w, map[string]any{
		"language":            cfg.Language,
		"udp_sync":            cfg.UDPSync,
		"udp_sync_port":       cfg.UDPSyncPort,
		"udp_send":            cfg.UDPSend,
		"udp_recv":            cfg.UDPRecv,
		"udp_send_grp":        cfg.UDPSendGrp,
		"udp_recv_grp":        cfg.UDPRecvGrp,
		"node_sync":           cfg.NodeSync,
		"node_sync_port":      cfg.NodeSyncPort,
		"node_sync_send_port": cfg.NodeSyncSendPort,
		"node_sync_send":      cfg.NodeSyncSend,
		"node_sync_recv":      cfg.NodeSyncRecv,
		"node_sync_send_grp":  cfg.NodeSyncSendGrp,
		"node_sync_recv_grp":  cfg.NodeSyncRecvGrp,
	})
}

func (s *server) config(w http.ResponseWriter, r *http.Request) {
	cfg := s.app.cfg
	if r.Method == http.MethodPost {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		var p map[string]any
		if err := json.Unmarshal(body, &p); err != nil {
			http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
			return
		}
		// Update config fields that are safe to change at runtime
		if v, ok := p["name"].(string); ok {
			cfg.Name = v
			s.app.cfg.Name = v
		}
		if v, ok := p["led_count"].(float64); ok {
			cfg.LEDCount = int(v)
			s.app.cfg.LEDCount = int(v)
		}
		if v, ok := p["fps"].(float64); ok {
			cfg.FPS = int(v)
			s.app.cfg.FPS = int(v)
		}
		if v, ok := p["max_brightness"].(float64); ok {
			cfg.MaxBrightness = int(v)
			s.app.cfg.MaxBrightness = int(v)
		}
		if v, ok := p["gamma"].(float64); ok {
			cfg.Gamma = v
			s.app.cfg.Gamma = v
		}
		if v, ok := p["start_off"].(bool); ok {
			cfg.StartOff = v
			s.app.cfg.StartOff = v
		}
		if v, ok := p["auto_yield"].(bool); ok {
			cfg.AutoYield = v
			s.app.cfg.AutoYield = v
		}
		if v, ok := p["e131"].(bool); ok {
			cfg.E131 = v
			s.app.cfg.E131 = v
		}
		if v, ok := p["artnet"].(bool); ok {
			cfg.ArtNet = v
			s.app.cfg.ArtNet = v
		}
		if v, ok := p["mdns"].(bool); ok {
			cfg.MDNS = v
			s.app.cfg.MDNS = v
		}
		if v, ok := p["debug_udp"].(bool); ok {
			cfg.DebugUDP = v
			s.app.cfg.DebugUDP = v
		}
		if v, ok := p["framebuffer"].(string); ok {
			cfg.Framebuffer = v
			s.app.cfg.Framebuffer = v
		}
		if v, ok := p["tts_lease"].(string); ok {
			cfg.TTSLease = v
			s.app.cfg.TTSLease = v
		}
		if v, ok := p["trigger"].(string); ok {
			cfg.Trigger = v
			s.app.cfg.Trigger = v
		}
		if v, ok := p["state_path"].(string); ok {
			cfg.StatePath = v
			s.app.cfg.StatePath = v
		}
		if v, ok := p["presets_path"].(string); ok {
			cfg.PresetsPath = v
			s.app.cfg.PresetsPath = v
		}
		if v, ok := p["language"].(string); ok {
			cfg.Language = v
			s.app.cfg.Language = v
		}
		_ = saveJSON("/data/opt/wled/config.json", cfg)
	}
	writeJSON(w, map[string]any{
		"http_port":       cfg.HTTPPort,
		"udp_port":        cfg.UDPPort,
		"fps":             cfg.FPS,
		"gamma":           cfg.Gamma,
		"name":            cfg.Name,
		"led_count":       cfg.LEDCount,
		"max_brightness":  cfg.MaxBrightness,
		"auto_yield":      cfg.AutoYield,
		"trigger":         cfg.Trigger,
		"framebuffer":     cfg.Framebuffer,
		"tts_lease":       cfg.TTSLease,
		"e131":            cfg.E131,
		"artnet":          cfg.ArtNet,
		"mdns":            cfg.MDNS,
		"state_path":      cfg.StatePath,
		"presets_path":    cfg.PresetsPath,
		"debug_udp":       cfg.DebugUDP,
		"start_off":       cfg.StartOff,
		"language":        cfg.Language,
		"udp_sync":        cfg.UDPSync,
		"udp_sync_port":   cfg.UDPSyncPort,
		"udp_send":        cfg.UDPSend,
		"udp_recv":        cfg.UDPRecv,
		"udp_send_grp":    cfg.UDPSendGrp,
		"udp_recv_grp":    cfg.UDPRecvGrp,
		"node_sync":       cfg.NodeSync,
		"node_sync_port":  cfg.NodeSyncPort,
		"node_sync_send_port": cfg.NodeSyncSendPort,
		"node_sync_send":  cfg.NodeSyncSend,
		"node_sync_recv":  cfg.NodeSyncRecv,
		"node_sync_send_grp": cfg.NodeSyncSendGrp,
		"node_sync_recv_grp": cfg.NodeSyncRecvGrp,
	})
}
