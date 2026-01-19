package server

import (
	"encoding/json"
	"net/http"
)

type graphqlError struct {
	Message string `json:"message"`
}

type graphqlErrorResponse struct {
	Errors []graphqlError `json:"errors"`
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/auth/login", s.handleLogin)
	s.mux.HandleFunc("/auth/callback", s.handleCallback)
	s.mux.HandleFunc("/auth/logout", s.handleLogout)
	s.mux.HandleFunc("/graphql", s.handleGraphQL)
	s.mux.HandleFunc("/", s.handleRoot)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	// TODO: start OIDC authorization code flow.
	w.WriteHeader(http.StatusNotImplemented)
	_, _ = w.Write([]byte("login not implemented"))
}

func (s *Server) handleCallback(w http.ResponseWriter, r *http.Request) {
	// TODO: exchange code, validate ID token, issue session cookie.
	w.WriteHeader(http.StatusNotImplemented)
	_, _ = w.Write([]byte("callback not implemented"))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.config.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if !s.isAuthenticated(r) {
		http.Redirect(w, r, "/auth/login", http.StatusFound)
		return
	}

	w.WriteHeader(http.StatusNotImplemented)
	_, _ = w.Write([]byte("proxy not implemented"))
}

func (s *Server) handleGraphQL(w http.ResponseWriter, r *http.Request) {
	if !s.isAuthenticated(r) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(graphqlErrorResponse{
			Errors: []graphqlError{{Message: "unauthenticated"}},
		})
		return
	}

	// TODO: parse GraphQL, enforce adapter rules, proxy upstream, filter response.
	w.WriteHeader(http.StatusNotImplemented)
	_ = json.NewEncoder(w).Encode(graphqlErrorResponse{
		Errors: []graphqlError{{Message: "graphql proxy not implemented"}},
	})
}

func (s *Server) isAuthenticated(r *http.Request) bool {
	cookie, err := r.Cookie(s.config.CookieName)
	if err != nil {
		return false
	}

	return cookie.Value != ""
}
