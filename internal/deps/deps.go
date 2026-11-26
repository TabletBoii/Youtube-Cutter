package deps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TabletBoii/yt-sound-cutter/internal/config"
	"github.com/TabletBoii/yt-sound-cutter/internal/procutil"
)

var userAgent = "yt-sound-cutter"

func SetVersion(v string) { userAgent = "yt-sound-cutter/" + v }

const (
	updateEvery    = 7 * 24 * time.Hour
	recheckOnError = time.Hour
)

var ErrNotReady = errors.New("программа ещё готовится к работе — подождите немного")

type Tool struct {
	Path string
	Args []string
}

func (t Tool) Command(ctx context.Context, args ...string) *procutil.Cmd {
	return procutil.CommandContext(ctx, t.Path, append(slices.Clone(t.Args), args...)...)
}

type Item struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

type Status struct {
	Ready   bool   `json:"ready"`
	Busy    bool   `json:"busy"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
	Items   []Item `json:"items,omitempty"`
}

type Info struct {
	YtDlpVersion string `json:"yt_dlp"`
	FFmpeg       bool   `json:"ffmpeg"`
	JSRuntime    string `json:"js_runtime"`
}

type Manager struct {
	cfg    *config.Config
	log    *slog.Logger
	client *http.Client
	assets assets
	notify func()

	mu      sync.Mutex
	status  Status
	running bool
	ytdlp   Tool
	managed bool
	ffmpeg  string
	js      []string
	state   state
	bgCtx   context.Context

	ytdlpLock sync.RWMutex
	updating  sync.Mutex
}

type state struct {
	YtDlpVersion string    `json:"yt_dlp_version"`
	YtDlpChecked time.Time `json:"yt_dlp_checked"`
}

func New(cfg *config.Config, log *slog.Logger, notify func()) *Manager {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	if cfg.Proxy != "" {
		if u, err := url.Parse(cfg.Proxy); err == nil {
			transport.Proxy = http.ProxyURL(u)
		}
	}
	m := &Manager{
		cfg:    cfg,
		log:    log,
		client: &http.Client{Transport: transport},
		assets: platformAssets(runtime.GOOS, runtime.GOARCH, cfg.Mode == config.Android),
		notify: notify,
		status: Status{Busy: true, Message: "Проверяю компоненты…"},
		bgCtx:  context.Background(),
	}
	m.loadState()
	return m
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.status
	s.Items = slices.Clone(s.Items)
	return s
}

func (m *Manager) Ready() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status.Ready
}

func (m *Manager) Info() Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	js := ""
	if len(m.js) > 0 {
		js, _, _ = strings.Cut(m.js[0], ":")
	}
	return Info{YtDlpVersion: m.state.YtDlpVersion, FFmpeg: m.ffmpeg != "", JSRuntime: js}
}

func (m *Manager) YtDlp() (tool Tool, args []string, release func(), err error) {
	m.ytdlpLock.RLock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.status.Ready {
		m.ytdlpLock.RUnlock()
		return Tool{}, nil, nil, ErrNotReady
	}
	args = []string{"--ffmpeg-location", m.ffmpeg}
	for _, js := range m.js {
		args = append(args, "--js-runtimes", js)
	}
	return m.ytdlp, args, m.ytdlpLock.RUnlock, nil
}

func (m *Manager) FFmpeg() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.status.Ready {
		return "", ErrNotReady
	}
	return m.ffmpeg, nil
}

func (m *Manager) Setup(ctx context.Context) {
	m.mu.Lock()
	if m.status.Ready || m.running {
		m.mu.Unlock()
		return
	}
	m.running = true
	m.bgCtx = ctx
	m.status = Status{Busy: true, Message: "Проверяю компоненты…", Items: []Item{}}
	m.mu.Unlock()
	m.changed()

	err := m.setup(ctx)
	m.mu.Lock()
	m.running = false
	if err != nil {
		m.status.Busy = false
		m.status.Error = err.Error()
		m.status.Message = "Не получилось подготовить программу к работе"
	} else {
		m.status = Status{Ready: true, Message: "Всё готово", Items: m.status.Items}
	}
	version, ffmpeg, js := m.state.YtDlpVersion, m.ffmpeg, m.js
	m.mu.Unlock()
	m.changed()
	if err != nil {
		m.log.Error("подготовка не удалась", "err", err)
		return
	}
	m.log.Info("компоненты готовы", "yt-dlp", version, "ffmpeg", ffmpeg, "js", js)
	go m.updateLoop(ctx)
}

type optional struct{ error }

func (m *Manager) setup(ctx context.Context) error {
	if err := m.cfg.EnsureDirs(); err != nil {
		return err
	}
	var jobs []func() error

	ffmpeg, download, err := m.findFFmpeg()
	if err != nil {
		return err
	}
	if download {
		jobs = append(jobs, m.downloadJob(ctx, "ffmpeg", func(p progressFunc) error {
			return m.fetchFFmpeg(ctx, ffmpeg, p)
		}))
	}

	ytdlp, managed, err := m.findYtDlp()
	if err != nil {
		return err
	}
	installYtDlp := managed && !fileExists(m.managedYtDlpPath())
	if installYtDlp && m.cfg.YtDlpSeed != "" {
		if err := copyFile(m.cfg.YtDlpSeed, m.managedYtDlpPath()); err != nil {
			return fmt.Errorf("не удалось подготовить yt-dlp: %w", err)
		}
		m.mu.Lock()
		m.state.YtDlpChecked = time.Time{}
		m.mu.Unlock()
	} else if installYtDlp {
		jobs = append(jobs, m.downloadJob(ctx, "yt-dlp", func(p progressFunc) error {
			return m.installYtDlp(ctx, p)
		}))
	}

	js, denoPath := m.findJSRuntime()
	m.mu.Lock()
	m.ffmpeg, m.ytdlp, m.managed, m.js = ffmpeg, ytdlp, managed, js
	m.mu.Unlock()
	if denoPath != "" {
		jobs = append(jobs, m.downloadJob(ctx, "deno", func(p progressFunc) error {
			err := m.fetchZipEntry(ctx, m.assets.deno.URL, m.assets.deno.Entry, denoPath, p)
			if err == nil || ctx.Err() != nil {
				return err
			}
			m.mu.Lock()
			m.js = nil
			if node, lerr := exec.LookPath("node"); lerr == nil {
				m.js = []string{"node:" + node}
			}
			m.mu.Unlock()
			return optional{err}
		}))
	}

	if len(jobs) > 0 {
		m.setMessage("Скачиваю программы, без которых нарезка не работает. Это нужно только один раз")
		var wg sync.WaitGroup
		errs := make([]error, len(jobs))
		for i, job := range jobs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = job()
			}()
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return err
		}
	}

	if installYtDlp || !managed || m.state.YtDlpVersion == "" {
		version, err := m.ytdlpVersion(ctx)
		if err != nil {
			return fmt.Errorf("yt-dlp не запускается: %w", err)
		}
		m.mu.Lock()
		m.state.YtDlpVersion = version
		m.mu.Unlock()
		if managed {
			m.saveState()
		}
	}
	if len(js) == 0 {
		m.log.Warn("не найден JS-движок для yt-dlp (deno или node): часть видео может не скачиваться")
	}
	return nil
}

func (m *Manager) downloadJob(ctx context.Context, name string, fetch func(progressFunc) error) func() error {
	m.mu.Lock()
	idx := len(m.status.Items)
	m.status.Items = append(m.status.Items, Item{Name: name, State: "waiting"})
	m.mu.Unlock()
	m.changed()

	var last time.Time
	progress := func(done, total int64) {
		m.mu.Lock()
		item := &m.status.Items[idx]
		item.State, item.Done, item.Total = "downloading", done, total
		m.mu.Unlock()
		if time.Since(last) > 200*time.Millisecond || done == total {
			last = time.Now()
			m.changed()
		}
	}
	return func() error {
		m.log.Info("скачиваю", "name", name)
		progress(0, 0)
		err := fetch(progress)
		m.mu.Lock()
		if err != nil {
			m.status.Items[idx].State = "error"
		} else {
			m.status.Items[idx].State = "done"
		}
		m.mu.Unlock()
		m.changed()
		var opt optional
		if errors.As(err, &opt) {
			m.log.Warn("не удалось скачать, работаю без него", "name", name, "err", opt.error)
			return nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("не удалось скачать %s: %w. Проверьте интернет и нажмите «Повторить»", name, err)
		}
		return nil
	}
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func copyFile(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return writeAtomically(dst, f, nil)
}

func lookPath(name string) (string, error) {
	if strings.ContainsAny(name, `/\`) {
		if fileExists(name) {
			return name, nil
		}
		return "", fmt.Errorf("файл %s не найден", name)
	}
	return exec.LookPath(name)
}

func (m *Manager) findFFmpeg() (path string, download bool, err error) {
	if m.cfg.FFmpegPath != "" {
		p, err := lookPath(m.cfg.FFmpegPath)
		if err != nil {
			return "", false, fmt.Errorf("FFMPEG_PATH: %w", err)
		}
		return p, false, nil
	}
	own := filepath.Join(m.cfg.BinDir(), exe("ffmpeg"))
	if fileExists(own) {
		return own, false, nil
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p, false, nil
	}
	if !m.assets.canDownloadFFmpeg() {
		return "", false, errors.New("не найден ffmpeg: установите его или укажите путь в FFMPEG_PATH")
	}
	return own, true, nil
}

func (m *Manager) managedYtDlpPath() string {
	if m.cfg.YtDlpPython != "" {
		return filepath.Join(m.cfg.BinDir(), "yt-dlp")
	}
	return filepath.Join(m.cfg.BinDir(), exe("yt-dlp"))
}

func (m *Manager) findYtDlp() (tool Tool, managed bool, err error) {
	script := m.cfg.YtDlpPath
	if script != "" {
		p, err := lookPath(script)
		if err != nil {
			return Tool{}, false, fmt.Errorf("YTDLP_PATH: %w", err)
		}
		script = p
	} else {
		if m.assets.ytdlp == "" {
			return Tool{}, false, errors.New("для этой системы нет готового yt-dlp: укажите путь в YTDLP_PATH")
		}
		script = m.managedYtDlpPath()
		managed = true
	}
	if m.cfg.YtDlpPython != "" {
		return Tool{Path: m.cfg.YtDlpPython, Args: []string{script}}, managed, nil
	}
	return Tool{Path: script}, managed, nil
}

func (m *Manager) findJSRuntime() (runtimes []string, download string) {
	if m.cfg.JSRuntimes != "" {
		for _, item := range strings.Split(m.cfg.JSRuntimes, ",") {
			if item = strings.TrimSpace(item); item != "" {
				runtimes = append(runtimes, item)
			}
		}
		return runtimes, ""
	}
	if m.cfg.DenoPath != "" {
		return []string{"deno:" + m.cfg.DenoPath}, ""
	}
	own := filepath.Join(m.cfg.BinDir(), exe("deno"))
	if fileExists(own) {
		return []string{"deno:" + own}, ""
	}
	if p, err := exec.LookPath("deno"); err == nil {
		return []string{"deno:" + p}, ""
	}
	if m.assets.deno != nil {
		return []string{"deno:" + own}, own
	}
	if p, err := exec.LookPath("node"); err == nil {
		return []string{"node:" + p}, ""
	}
	return nil, ""
}

func (m *Manager) ytdlpRepo() string {
	if m.cfg.YtDlpChannel == "nightly" {
		return "yt-dlp/yt-dlp-nightly-builds"
	}
	return "yt-dlp/yt-dlp"
}

func (m *Manager) latestYtDlp(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://github.com/"+m.ytdlpRepo()+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	client := *m.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Timeout = 30 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if !strings.Contains(loc, "/releases/tag/") {
		return "", fmt.Errorf("не удалось узнать последнюю версию yt-dlp (%s)", resp.Status)
	}
	return path.Base(loc), nil
}

func (m *Manager) installYtDlp(ctx context.Context, progress progressFunc) error {
	tag, err := m.latestYtDlp(ctx)
	if err != nil {
		return err
	}
	return m.installYtDlpTag(ctx, tag, progress)
}

func (m *Manager) installYtDlpTag(ctx context.Context, tag string, progress progressFunc) error {
	base := "https://github.com/" + m.ytdlpRepo() + "/releases/download/" + tag + "/"
	sums, err := m.fetchSums(ctx, base+"SHA2-256SUMS")
	if err != nil {
		return err
	}
	want, ok := sums[m.assets.ytdlp]
	if !ok {
		return fmt.Errorf("в релизе yt-dlp %s нет файла %s", tag, m.assets.ytdlp)
	}
	dst := m.managedYtDlpPath()
	tmp := dst + ".new"
	got, err := m.fetchFile(ctx, base+m.assets.ytdlp, tmp, progress)
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if got != want {
		os.Remove(tmp)
		return errors.New("контрольная сумма yt-dlp не совпала — файл повреждён при скачивании")
	}
	m.ytdlpLock.Lock()
	err = replaceFile(tmp, dst)
	m.ytdlpLock.Unlock()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	m.mu.Lock()
	m.state.YtDlpVersion = tag
	m.state.YtDlpChecked = time.Now()
	m.mu.Unlock()
	m.saveState()
	m.log.Info("yt-dlp установлен", "version", tag)
	return nil
}

func (m *Manager) fetchSums(ctx context.Context, url string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	resp, err := m.get(ctx, url, nil, http.StatusOK)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 {
			sums[strings.TrimPrefix(fields[1], "*")] = strings.ToLower(fields[0])
		}
	}
	return sums, nil
}

func (m *Manager) ytdlpVersion(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	m.ytdlpLock.RLock()
	defer m.ytdlpLock.RUnlock()
	stdout, stderr, err := m.ytdlp.Command(ctx, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(stderr)))
	}
	return strings.TrimSpace(string(stdout)), nil
}

func (m *Manager) CheckUpdate(ctx context.Context) error {
	if !m.managed {
		return nil
	}
	if !m.updating.TryLock() {
		return nil
	}
	defer m.updating.Unlock()
	tag, err := m.latestYtDlp(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	current := m.state.YtDlpVersion
	m.mu.Unlock()
	if tag == current {
		m.mu.Lock()
		m.state.YtDlpChecked = time.Now()
		m.mu.Unlock()
		m.saveState()
		return nil
	}
	m.log.Info("обновляю yt-dlp", "from", current, "to", tag)
	return m.installYtDlpTag(ctx, tag, nil)
}

func (m *Manager) ReportFailure() {
	m.mu.Lock()
	due := m.status.Ready && time.Since(m.state.YtDlpChecked) > recheckOnError
	ctx := m.bgCtx
	m.mu.Unlock()
	if due {
		go func() {
			if err := m.CheckUpdate(ctx); err != nil {
				m.log.Warn("не удалось проверить обновление yt-dlp", "err", err)
			}
		}()
	}
}

func (m *Manager) updateLoop(ctx context.Context) {
	for {
		m.mu.Lock()
		due := m.cfg.ForceUpdate || time.Since(m.state.YtDlpChecked) > updateEvery
		m.cfg.ForceUpdate = false
		m.mu.Unlock()
		if due {
			if err := m.CheckUpdate(ctx); err != nil {
				m.log.Warn("не удалось проверить обновление yt-dlp", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}

func (m *Manager) setMessage(msg string) {
	m.mu.Lock()
	m.status.Message = msg
	m.mu.Unlock()
	m.changed()
}

func (m *Manager) changed() {
	if m.notify != nil {
		m.notify()
	}
}

func (m *Manager) statePath() string { return filepath.Join(m.cfg.BinDir(), "state.json") }

func (m *Manager) loadState() {
	data, err := os.ReadFile(m.statePath())
	if err == nil {
		json.Unmarshal(data, &m.state)
	}
	if !fileExists(m.managedYtDlpPath()) {
		m.state.YtDlpVersion = ""
	}
}

func (m *Manager) saveState() {
	m.mu.Lock()
	data, _ := json.MarshalIndent(m.state, "", "  ")
	m.mu.Unlock()
	if err := os.WriteFile(m.statePath(), data, 0o644); err != nil {
		m.log.Warn("не удалось сохранить state.json", "err", err)
	}
}
