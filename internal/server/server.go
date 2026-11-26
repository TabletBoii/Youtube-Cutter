package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/TabletBoii/yt-sound-cutter/internal/config"
	"github.com/TabletBoii/yt-sound-cutter/internal/deps"
	"github.com/TabletBoii/yt-sound-cutter/internal/jobs"
	"github.com/TabletBoii/yt-sound-cutter/internal/youtube"
	"github.com/TabletBoii/yt-sound-cutter/web"
)

type Options struct {
	Config   *config.Config
	Deps     *deps.Manager
	YT       *youtube.Client
	Jobs     *jobs.Manager
	Hub      *Hub
	Log      *slog.Logger
	Version  string
	Shutdown func()
}

type Server struct {
	Options
	mux *http.ServeMux
	lan *LAN
}

type ctxKey int

const localKey ctxKey = 0

func New(o Options) *Server {
	s := &Server{Options: o, mux: http.NewServeMux()}
	if o.Config.Mode == config.Desktop {
		s.lan = newLAN(o.Config, o.Log)
		s.lan.handler = s.lanHandler()
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /api/config", s.getConfig)
	m.HandleFunc("GET /api/health", s.health)
	m.HandleFunc("GET /api/info", s.videoInfo)
	m.HandleFunc("POST /api/clips", s.createClip)
	m.HandleFunc("GET /api/clips/{id}", s.clipStatus)
	m.HandleFunc("GET /api/clips/{id}/file", s.clipFile)
	m.HandleFunc("GET /api/events", s.events)
	m.HandleFunc("GET /api/setup", s.setupStatus)
	m.HandleFunc("POST /api/setup/retry", s.setupRetry)
	m.HandleFunc("GET /api/lan", s.local(s.lanStatus))
	m.HandleFunc("POST /api/lan", s.local(s.lanToggle))
	m.HandleFunc("GET /api/lan/qr.png", s.local(s.lanQR))
	m.HandleFunc("POST /api/shutdown", s.local(s.shutdown))

	files := http.FileServerFS(web.Files)
	m.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	}))
}

func (s *Server) Handler() http.Handler {
	return s.common(s.mux, true)
}

func (s *Server) lanHandler() http.Handler {
	return s.common(s.lan.auth(s.mux), false)
}

func (s *Server) LAN() *LAN { return s.lan }

func (s *Server) common(next http.Handler, local bool) http.Handler {
	desktop := s.Config.Mode != config.Server
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if desktop && !s.allowedHost(r.Host, local) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), localKey, local && desktop)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) allowedHost(hostport string, local bool) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	if local {
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback())
}

func isLocal(r *http.Request) bool {
	v, _ := r.Context().Value(localKey).(bool)
	return v
}

func (s *Server) local(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			writeError(w, "Доступно только на компьютере, где запущена программа", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, message string, status int) {
	writeJSON(w, status, map[string]string{"error": message})
}
