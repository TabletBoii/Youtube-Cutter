package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	Desktop = "desktop"
	Server  = "server"
	Android = "android"
)

const AppName = "YTSoundCutter"

const PortableMarker = "portable.txt"

var executable = os.Executable

type Config struct {
	Mode string
	Host string
	Port int

	DataDir              string
	FileTTL              time.Duration
	MaxVideoDuration     float64
	MaxClipDuration      float64
	PartialDownloadAfter float64
	Workers              int
	MaxQueue             int

	CookiesFile      string
	Proxy            string
	JSRuntimes       string
	RemoteComponents string
	YtDlpChannel     string

	YtDlpPath   string
	YtDlpPython string
	YtDlpSeed   string
	FFmpegPath  string
	DenoPath    string

	OpenBrowser bool
	IdleExit    time.Duration
	ForceUpdate bool
}

func (c *Config) BinDir() string        { return filepath.Join(c.DataDir, "bin") }
func (c *Config) CacheDir() string      { return filepath.Join(c.DataDir, "cache") }
func (c *Config) ClipsDir() string      { return filepath.Join(c.DataDir, "clips") }
func (c *Config) YtDlpCacheDir() string { return filepath.Join(c.DataDir, "yt-dlp-cache") }

func (c *Config) EnsureDirs() error {
	for _, dir := range []string{c.BinDir(), c.CacheDir(), c.ClipsDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func FromEnv(mode string) (*Config, error) {
	e := &envReader{}
	c := &Config{
		Mode:                 mode,
		Host:                 "127.0.0.1",
		Port:                 e.int("PORT", 8000),
		DataDir:              e.str("DATA_DIR", ""),
		MaxVideoDuration:     float64(e.int("MAX_VIDEO_MINUTES", 240) * 60),
		MaxClipDuration:      e.float("MAX_CLIP_SECONDS", 600),
		PartialDownloadAfter: float64(e.int("PARTIAL_DOWNLOAD_AFTER_MINUTES", 20) * 60),
		Workers:              max(1, e.int("WORKERS", 2)),
		MaxQueue:             max(1, e.int("MAX_QUEUE", 20)),
		CookiesFile:          e.str("COOKIES_FILE", ""),
		Proxy:                e.str("YTDLP_PROXY", ""),
		JSRuntimes:           e.str("YTDLP_JS_RUNTIMES", ""),
		RemoteComponents:     e.str("YTDLP_REMOTE_COMPONENTS", ""),
		YtDlpChannel:         e.str("YTDLP_CHANNEL", "stable"),
		YtDlpPath:            e.str("YTDLP_PATH", ""),
		YtDlpPython:          e.str("YTDLP_PYTHON", ""),
		YtDlpSeed:            e.str("YTDLP_SEED", ""),
		FFmpegPath:           e.str("FFMPEG_PATH", ""),
		DenoPath:             e.str("DENO_PATH", ""),
	}
	ttlMinutes := 60
	if mode != Server {
		ttlMinutes = 24 * 60
	}
	if mode == Desktop {
		c.OpenBrowser = true
		c.IdleExit = 90 * time.Second
	}
	c.FileTTL = time.Duration(e.int("FILE_TTL_MINUTES", ttlMinutes)) * time.Minute
	if mode == Server {
		c.Host = e.str("HOST", "0.0.0.0")
	}
	if c.DataDir == "" {
		c.DataDir = defaultDataDir(mode)
	}
	if c.YtDlpChannel != "stable" && c.YtDlpChannel != "nightly" {
		e.fail("YTDLP_CHANNEL", c.YtDlpChannel)
	}
	if e.err != nil {
		return nil, e.err
	}
	return c, nil
}

func defaultDataDir(mode string) string {
	if mode != Desktop {
		return "data"
	}
	if dir := portableDataDir(); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
			return filepath.Join(dir, AppName)
		}
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", AppName)
	default:
		if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
			return filepath.Join(dir, "yt-sound-cutter")
		}
		return filepath.Join(home, ".local", "share", "yt-sound-cutter")
	}
	return filepath.Join(home, AppName)
}

func portableDataDir() string {
	exe, err := executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, PortableMarker)); err != nil {
		return ""
	}
	data := filepath.Join(dir, "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		return ""
	}
	probe, err := os.CreateTemp(data, ".write-test-*")
	if err != nil {
		return ""
	}
	probe.Close()
	os.Remove(probe.Name())
	return data
}

type envReader struct{ err error }

func (e *envReader) str(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

func (e *envReader) int(name string, def int) int {
	raw := e.str(name, "")
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		e.fail(name, raw)
		return def
	}
	return v
}

func (e *envReader) float(name string, def float64) float64 {
	raw := e.str(name, "")
	if raw == "" {
		return def
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		e.fail(name, raw)
		return def
	}
	return v
}

func (e *envReader) fail(name, value string) {
	if e.err == nil {
		e.err = fmt.Errorf("неверное значение переменной %s: %q", name, value)
	}
}
