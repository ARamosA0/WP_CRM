// Package httpserver provides the base HTTP server shared by the backend
// processes: a pattern-based router, the health check and JSON helpers.
package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
)

// Server is the HTTP router of a process. Routes are registered with Handle
// before the server starts serving.
type Server struct {
	logger *slog.Logger
	mux    *http.ServeMux
	routes []string
}

// New creates a Server with GET /healthz already registered.
func New(logger *slog.Logger) *Server {
	s := &Server{logger: logger, mux: http.NewServeMux()}
	s.Handle("GET /healthz", http.HandlerFunc(healthz))
	return s
}

// Handle registers h for pattern, using net/http ServeMux pattern syntax
// (for example "GET /api/organization").
func (s *Server) Handle(pattern string, h http.Handler) {
	s.mux.Handle(pattern, h)
	s.routes = append(s.routes, pattern)
}

// Handler returns the http.Handler that serves every registered route.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// Routes returns the registered patterns in registration order.
func (s *Server) Routes() []string {
	return slices.Clone(s.routes)
}

// WriteJSON writes v as a JSON response with the given status code.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
