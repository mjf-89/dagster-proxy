package main

import (
	"flag"
	"log"

	"dagster-proxy/internal/config"
	"dagster-proxy/internal/server"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	srv := server.New(server.Config{
		ListenAddr: cfg.ListenAddr,
		CookieName: cfg.Session.CookieName,
	})

	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
