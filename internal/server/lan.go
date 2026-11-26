package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"github.com/TabletBoii/yt-sound-cutter/internal/config"
)

const lanCookie = "ytc_key"

type LAN struct {
	cfg     *config.Config
	log     *slog.Logger
	handler http.Handler

	mu    sync.Mutex
	saved lanState
	srv   *http.Server
	url   string
}

type lanState struct {
	Token   string `json:"token"`
	Enabled bool   `json:"enabled"`
}

type LANStatus struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url,omitempty"`
	Error   string `json:"error,omitempty"`
}

func newLAN(cfg *config.Config, log *slog.Logger) *LAN {
	l := &LAN{cfg: cfg, log: log}
	if data, err := os.ReadFile(l.path()); err == nil {
		json.Unmarshal(data, &l.saved)
	}
	if l.saved.Token == "" {
		b := make([]byte, 10)
		rand.Read(b)
		l.saved.Token = strings.ToLower(base32.StdEncoding.EncodeToString(b))
	}
	return l
}

func (l *LAN) path() string { return filepath.Join(l.cfg.DataDir, "lan.json") }

func (l *LAN) save() {
	data, _ := json.MarshalIndent(l.saved, "", "  ")
	os.WriteFile(l.path(), data, 0o600)
}

func (l *LAN) WasEnabled() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.saved.Enabled
}

func (l *LAN) Status() LANStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return LANStatus{Enabled: l.srv != nil, URL: l.url}
}

func (l *LAN) Enable() (LANStatus, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.srv != nil {
		return LANStatus{Enabled: true, URL: l.url}, nil
	}
	ip := lanIP()
	if ip == nil {
		return LANStatus{}, errors.New("компьютер не подключён к локальной сети (Wi‑Fi или кабель)")
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(ip.String(), fmt.Sprint(l.cfg.Port)))
	if err != nil {
		ln, err = net.Listen("tcp", net.JoinHostPort(ip.String(), "0"))
	}
	if err != nil {
		return LANStatus{}, fmt.Errorf("не удалось открыть доступ из сети: %w", err)
	}
	srv := &http.Server{Handler: l.handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			l.log.Error("доступ из сети остановлен", "err", err)
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	l.srv = srv
	l.url = fmt.Sprintf("http://%s:%d/?k=%s", ip, port, l.saved.Token)
	l.saved.Enabled = true
	l.save()
	l.log.Info("открыт доступ из локальной сети", "addr", ln.Addr().String())
	return LANStatus{Enabled: true, URL: l.url}, nil
}

func (l *LAN) Disable(remember bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.srv != nil {
		l.srv.Close()
		l.srv = nil
		l.url = ""
	}
	if remember {
		l.saved.Enabled = false
		l.save()
	}
}

func (l *LAN) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		token := l.saved.Token
		l.mu.Unlock()
		same := func(s string) bool { return subtle.ConstantTimeCompare([]byte(s), []byte(token)) == 1 }

		if k := r.URL.Query().Get("k"); k != "" && same(k) {
			http.SetCookie(w, &http.Cookie{
				Name: lanCookie, Value: token, Path: "/", HttpOnly: true,
				SameSite: http.SameSiteLaxMode, MaxAge: 365 * 24 * 3600,
			})
			q := r.URL.Query()
			q.Del("k")
			target := r.URL.Path
			if len(q) > 0 {
				target += "?" + q.Encode()
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		if c, err := r.Cookie(lanCookie); err == nil && same(c.Value) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, "Нет доступа: отсканируйте QR-код на компьютере заново", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`+
			`<title>Нарезка звуков</title><body style="font:17px/1.5 system-ui,sans-serif;padding:24px;max-width:32em">`+
			`<h1 style="font-size:22px">Нет доступа</h1><p>Откройте на компьютере «Нарезку звуков», нажмите «С телефона» `+
			`и отсканируйте QR-код ещё раз.</p></body>`)
	})
}

func lanIP() net.IP {
	if conn, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		ip := conn.LocalAddr().(*net.UDPAddr).IP
		conn.Close()
		if ip.IsPrivate() {
			return ip
		}
	}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		name := strings.ToLower(iface.Name)
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 ||
			strings.Contains(name, "vethernet") || strings.Contains(name, "virtualbox") ||
			strings.Contains(name, "vmware") || strings.Contains(name, "docker") || strings.Contains(name, "wsl") {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				return n.IP
			}
		}
	}
	return nil
}

func (s *Server) lanStatus(w http.ResponseWriter, r *http.Request) {
	if s.lan == nil {
		writeError(w, "Недоступно в этом режиме", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, s.lan.Status())
}

func (s *Server) lanToggle(w http.ResponseWriter, r *http.Request) {
	if s.lan == nil {
		writeError(w, "Недоступно в этом режиме", http.StatusNotFound)
		return
	}
	var body struct {
		Enable bool `json:"enable"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body)
	if !body.Enable {
		s.lan.Disable(true)
		writeJSON(w, http.StatusOK, s.lan.Status())
		return
	}
	st, err := s.lan.Enable()
	if err != nil {
		writeError(w, capitalize(err.Error()), http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) lanQR(w http.ResponseWriter, r *http.Request) {
	st := LANStatus{}
	if s.lan != nil {
		st = s.lan.Status()
	}
	if !st.Enabled {
		writeError(w, "Доступ с телефона выключен", http.StatusNotFound)
		return
	}
	code, err := qr.Encode(st.URL, qr.M)
	if err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	code.Scale = 8
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(code.PNG())
}
