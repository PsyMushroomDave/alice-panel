package main

import (
	_ "embed"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
)

//go:embed web/index.html
var webIndex []byte

//go:embed web/station-top.png
var webStationTop []byte

func main() {
	configPath := flag.String("config", "/data/opt/wled/config.json", "path to config.json")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	log.SetFlags(log.Ltime)
	log.Printf("wled-station %s starting, ring=%d leds, http=:%d", version, cfg.LEDCount, cfg.HTTPPort)

	app := newApp(cfg)

	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigs
		log.Printf("shutting down, restoring firmware LED triggers")
		app.Shutdown()
		os.Exit(0)
	}()

	app.startRealtime()
	app.startMDNS()
	go app.startHTTP()
	app.Run()
}
