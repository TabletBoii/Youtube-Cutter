package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/TabletBoii/yt-sound-cutter/internal/config"
	"github.com/TabletBoii/yt-sound-cutter/internal/deps"
	"github.com/TabletBoii/yt-sound-cutter/internal/jobs"
	"github.com/TabletBoii/yt-sound-cutter/internal/server"
	"github.com/TabletBoii/yt-sound-cutter/internal/youtube"
)

var version = "dev"

const cleanupEvery = 5 * time.Minute

func main() {
	os.Exit(run())
}

func run() int {
	serverMode := flag.Bool("server", false, "режим сервера: слушать HOST:PORT, не открывать браузер, не выключаться")
	androidMode := flag.Bool("android", false, "режим Android-приложения (запускается самим приложением)")
	host := flag.String("host", "", "адрес, на котором слушать (режим сервера)")
	port := flag.Int("port", 0, "порт (по умолчанию 8000)")
	dataDir := flag.String("data", "", "папка для программ, кэша и готовых файлов")
	noBrowser := flag.Bool("no-browser", false, "не открывать браузер")
	update := flag.Bool("update", false, "проверить обновление yt-dlp сразу, не дожидаясь недели")
	showVersion := flag.Bool("version", false, "показать версию и выйти")
	healthcheck := flag.Bool("healthcheck", false, "проверить, что запущенный сервис отвечает (для Docker)")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return 0
	}
	if *healthcheck {
		return checkHealth(*port)
	}

	mode := config.Desktop
	switch {
	case *androidMode:
		mode = config.Android
	case *serverMode:
		mode = config.Server
	}
	cfg, err := config.FromEnv(mode)
	if err != nil {
		return fatal(mode, err.Error())
	}
	if *host != "" {
		cfg.Host = *host
	}
	if *port != 0 {
		cfg.Port = *port
	}
	if *dataDir != "" {
		cfg.DataDir = *dataDir
	}
	if *noBrowser {
		cfg.OpenBrowser = false
	}
	cfg.ForceUpdate = *update
	if abs, err := filepath.Abs(cfg.DataDir); err == nil {
		cfg.DataDir = abs
	}
	if err := cfg.EnsureDirs(); err != nil {
		return fatal(mode, "Не удалось создать папку с данными: "+err.Error())
	}
	if mode == config.Android {
		useFallbackDNS()
	}
	if mode == config.Desktop {
		holdAppMutex()
	}
	setConsoleTitle("Нарезка звуков")

	logger, closeLog := newLogger(cfg)
	defer closeLog()
	deps.SetVersion(version)

	if mode == config.Desktop {
		if url, ok := runningInstance(cfg.Port); ok {
			fmt.Println("Нарезка звуков уже запущена:", url)
			if cfg.OpenBrowser {
				openBrowser(url)
			}
			return 0
		}
	}

	ln, err := listen(cfg)
	if err != nil {
		return fatal(mode, "Не удалось занять порт: "+err.Error())
	}
	addr := ln.Addr().(*net.TCPAddr)
	cfg.Port = addr.Port

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := make(chan string, 1)
	requestStop := func(reason string) {
		select {
		case stop <- reason:
		default:
		}
	}

	hub := server.NewHub(ctx)
	manager := deps.New(cfg, logger, hub.Notify)
	yt := youtube.NewClient(cfg, manager, logger)
	jobManager := jobs.NewManager(cfg, yt, manager, logger)
	opts := server.Options{
		Config: cfg, Deps: manager, YT: yt, Jobs: jobManager, Hub: hub, Log: logger, Version: version,
	}
	if mode == config.Desktop {
		opts.Shutdown = func() { requestStop("выключено из интерфейса") }
	}
	srv := server.New(opts)
	httpServer := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP-сервер остановился", "err", err)
			requestStop("ошибка сервера")
		}
	}()

	go manager.Setup(ctx)
	go func() {
		for {
			jobManager.Cleanup()
			select {
			case <-ctx.Done():
				return
			case <-time.After(cleanupEvery):
			}
		}
	}()

	url := localURL(cfg, addr)
	if lan := srv.LAN(); lan != nil && lan.WasEnabled() {
		if st, err := lan.Enable(); err == nil {
			fmt.Println("Доступ с телефона:", st.URL)
		}
	}
	printBanner(cfg, url)
	if cfg.OpenBrowser {
		openBrowser(url)
	}
	if mode == config.Desktop && cfg.IdleExit > 0 {
		go watchIdle(ctx, cfg, hub, jobManager, requestStop)
	}
	if mode == config.Android {
		go func() {
			io.Copy(io.Discard, os.Stdin)
			requestStop("приложение закрыто")
		}()
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	var reason string
	select {
	case s := <-signals:
		reason = "сигнал " + s.String()
	case reason = <-stop:
	}
	logger.Info("выключаюсь", "reason", reason)

	hub.Close()
	time.Sleep(200 * time.Millisecond)
	if lan := srv.LAN(); lan != nil {
		lan.Disable(false)
	}
	shutdownCtx, done := context.WithTimeout(context.Background(), 3*time.Second)
	httpServer.Shutdown(shutdownCtx)
	done()
	cancel()
	jobManager.Shutdown()
	return 0
}

func listen(cfg *config.Config) (net.Listener, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil && cfg.Mode == config.Desktop {
		ln, err = net.Listen("tcp", net.JoinHostPort(cfg.Host, "0"))
	}
	return ln, err
}

func localURL(cfg *config.Config, addr *net.TCPAddr) string {
	host := cfg.Host
	if host == "0.0.0.0" || host == "::" || host == "" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(addr.Port))
}

func runningInstance(port int) (string, bool) {
	url := "http://127.0.0.1:" + strconv.Itoa(port)
	client := http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(url + "/api/health")
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var body struct {
		App string `json:"app"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body)
	return url, body.App == "yt-sound-cutter"
}

func checkHealth(port int) int {
	if port == 0 {
		port, _ = strconv.Atoi(os.Getenv("PORT"))
	}
	if port == 0 {
		port = 8000
	}
	client := http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "сервис не готов:", resp.Status)
		return 1
	}
	return 0
}

func watchIdle(ctx context.Context, cfg *config.Config, hub *server.Hub, jm *jobs.Manager, stop func(string)) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if idle, ok := hub.Idle(); ok && idle > cfg.IdleExit && jm.Active() == 0 {
				stop("все вкладки закрыты")
				return
			}
		}
	}
}

func printBanner(cfg *config.Config, url string) {
	fmt.Println()
	fmt.Println("  Нарезка звуков", version)
	fmt.Println("  Адрес:", url)
	switch cfg.Mode {
	case config.Desktop:
		fmt.Println("  Программа выключится сама, когда вы закроете вкладку в браузере.")
		fmt.Println("  Можно и просто закрыть это окно.")
	case config.Server:
		fmt.Println("  Режим сервера. Остановить: Ctrl+C")
	}
	fmt.Println("  Данные:", cfg.DataDir)
	fmt.Println()
}

func newLogger(cfg *config.Config) (*slog.Logger, func()) {
	path := filepath.Join(cfg.DataDir, "log.txt")
	if st, err := os.Stat(path); err == nil && st.Size() > 2<<20 {
		os.Rename(path, filepath.Join(cfg.DataDir, "log.old.txt"))
	}
	var out io.Writer = os.Stderr
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		out = io.MultiWriter(os.Stderr, file)
	}
	level := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") != "" {
		level.UnmarshalText([]byte(os.Getenv("LOG_LEVEL")))
	}
	handler := slog.NewTextHandler(out, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && len(groups) == 0 {
				return slog.String(slog.TimeKey, a.Value.Time().Format("2006-01-02 15:04:05"))
			}
			return a
		},
	})
	return slog.New(handler), func() {
		if file != nil {
			file.Close()
		}
	}
}

func fatal(mode, message string) int {
	fmt.Fprintln(os.Stderr, "Ошибка:", message)
	if mode == config.Desktop {
		showFatal(message)
	}
	return 1
}
