package server

import (
	"log"
	"net/http"
)

type Config struct {
	ListenAddr string
	CookieName string
}

type Server struct {
	config Config
	mux    *http.ServeMux
}

func New(config Config) *Server {
	mux := http.NewServeMux()
	server := &Server{config: config, mux: mux}
	server.registerRoutes()
	return server
}

func (s *Server) ListenAndServe() error {
	log.Printf("dagster-proxy listening on %s", s.config.ListenAddr)
	return http.ListenAndServe(s.config.ListenAddr, s.mux)
}
