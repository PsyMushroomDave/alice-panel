package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config is stored as JSON next to the binary.
type Config struct {
	HTTPPort       int     `json:"http_port"`
	UDPPort        int     `json:"udp_port"`
	FPS            int     `json:"fps"`
	Gamma          float64 `json:"gamma"`
	Name           string  `json:"name"`
	LEDCount       int     `json:"led_count"`
	MaxBrightness  int     `json:"max_brightness"`
	AutoYield      bool    `json:"auto_yield"`
	Trigger        string  `json:"trigger"`
	Framebuffer    string  `json:"framebuffer"`
	TTSLease       string  `json:"tts_lease"`
	E131           bool    `json:"e131"`
	ArtNet         bool    `json:"artnet"`
	MDNS           bool    `json:"mdns"`
	StatePath      string  `json:"state_path"`
	PresetsPath    string  `json:"presets_path"`
	DebugUDP       bool    `json:"debug_udp"`
	StartOff       bool    `json:"start_off"`
	Language       string  `json:"language"`        // "en" or "ru"
	Color          string  `json:"color"`           // корпус: graphite|white|gray|blue (для визуализации)
	UDPSync        bool    `json:"udp_sync"`        // enable Standard UDP Sync (WLED 16+, multicast 21325)
	UDPSyncPort    int     `json:"udp_sync_port"`   // port for Standard UDP Sync (default 21325)
	UDPSend        bool    `json:"udp_send"`        // send state changes via Standard UDP Sync
	UDPRecv        bool    `json:"udp_recv"`        // receive state changes via Standard UDP Sync
	UDPSendGrp     int     `json:"udp_send_grp"`    // send groups bitmask (1-255)
	UDPRecvGrp     int     `json:"udp_recv_grp"`    // receive groups bitmask (1-255)
	NodeSync       bool    `json:"node_sync"`       // enable Node Sync (legacy WLED 14.x, unicast/broadcast)
	NodeSyncPort   int     `json:"node_sync_port"`  // port for Node Sync recv (default 21324)
	NodeSyncSendPort int   `json:"node_sync_send_port"` // port for Node Sync send (default 65506)
	NodeSyncSend   bool    `json:"node_sync_send"`  // send state changes via Node Sync
	NodeSyncRecv   bool    `json:"node_sync_recv"`  // receive state changes via Node Sync
	NodeSyncSendGrp int    `json:"node_sync_send_grp"` // send groups bitmask (1-255)
	NodeSyncRecvGrp int    `json:"node_sync_recv_grp"` // receive groups bitmask (1-255)
}

func defaultConfig() *Config {
	return &Config{
		HTTPPort:          80,
		UDPPort:           21324,
		FPS:               60,
		Gamma:             2.2,
		Name:              "Station Midi",
		LEDCount:          24,
		MaxBrightness:     255,
		AutoYield:         true,
		Trigger:           "ledfb-ring",
		Framebuffer:       "/dev/fb0",
		TTSLease:          "/tmp/alisa-standalone/tts.lease",
		E131:              true,
		ArtNet:            true,
		MDNS:              true,
		StatePath:         "/data/opt/wled/state.json",
		PresetsPath:       "/data/opt/wled/presets.json",
		StartOff:          false,
		Language:          "ru",
		Color:             "graphite",
		UDPSync:           false,
		UDPSyncPort:       21325,
		UDPSend:           false,
		UDPRecv:           false,
		UDPSendGrp:        0,
		UDPRecvGrp:        0,
		NodeSync:          false,
		NodeSyncPort:      21324,
		NodeSyncSendPort:  65506,
		NodeSyncSend:      false,
		NodeSyncRecv:      false,
		NodeSyncSendGrp:   0,
		NodeSyncRecvGrp:   0,
	}
}

func loadConfig(path string) (*Config, error) {
	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if err := saveJSON(path, cfg); err != nil {
				return nil, err
			}
			return cfg, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	if cfg.FPS < 1 || cfg.FPS > 120 {
		cfg.FPS = 60
	}
	if cfg.Gamma <= 0 {
		cfg.Gamma = 2.2
	}
	if cfg.LEDCount < 1 {
		cfg.LEDCount = 24
	}
	if cfg.Trigger == "" {
		cfg.Trigger = "ledfb-ring"
	}
	if cfg.Framebuffer == "" {
		cfg.Framebuffer = "/dev/fb0"
	}
	if cfg.TTSLease == "" {
		cfg.TTSLease = "/tmp/alisa-standalone/tts.lease"
	}
	if cfg.StatePath == "" {
		cfg.StatePath = "/data/opt/wled/state.json"
	}
	if cfg.PresetsPath == "" {
		cfg.PresetsPath = "/data/opt/wled/presets.json"
	}
	_ = os.MkdirAll(filepath.Dir(cfg.StatePath), 0755)
	_ = os.MkdirAll(filepath.Dir(cfg.PresetsPath), 0755)
	return cfg, nil
}

func saveJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
