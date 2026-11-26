package youtube

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TabletBoii/yt-sound-cutter/internal/config"
	"github.com/TabletBoii/yt-sound-cutter/internal/deps"
)

const (
	infoTTL         = 10 * time.Minute
	infoTimeout     = 2 * time.Minute
	downloadTimeout = 30 * time.Minute
	progressMark    = "[ytc]"
)

type Tools interface {
	YtDlp() (tool deps.Tool, args []string, release func(), err error)
	ReportFailure()
}

type VideoInfo struct {
	ID        string
	Title     string
	Duration  float64
	Uploader  string
	Thumbnail string
}

type AudioSource struct {
	Path    string
	Offset  float64
	Partial bool
}

type cachedInfo struct {
	at   time.Time
	info VideoInfo
}

type Client struct {
	cfg   *config.Config
	tools Tools
	log   *slog.Logger

	infoMu sync.Mutex
	info   map[string]cachedInfo

	locksMu sync.Mutex
	locks   map[string]*sync.Mutex

	pinMu  sync.Mutex
	pinned map[string]int
}

func NewClient(cfg *config.Config, tools Tools, log *slog.Logger) *Client {
	return &Client{
		cfg:    cfg,
		tools:  tools,
		log:    log,
		info:   map[string]cachedInfo{},
		locks:  map[string]*sync.Mutex{},
		pinned: map[string]int{},
	}
}

func (c *Client) baseArgs() []string {
	args := []string{
		"--ignore-config", "--no-playlist", "--no-warnings",
		"--socket-timeout", "30", "--retries", "5", "--fragment-retries", "5",
		"--cache-dir", c.cfg.YtDlpCacheDir(),
	}
	if c.cfg.CookiesFile != "" {
		args = append(args, "--cookies", c.cfg.CookiesFile)
	}
	if c.cfg.Proxy != "" {
		args = append(args, "--proxy", c.cfg.Proxy)
	}
	if c.cfg.RemoteComponents != "" {
		args = append(args, "--remote-components", c.cfg.RemoteComponents)
	}
	return args
}

func (c *Client) run(ctx context.Context, args []string, onLine func(string)) ([]byte, error) {
	tool, common, release, err := c.tools.YtDlp()
	if err != nil {
		return nil, &Error{err.Error()}
	}
	defer release()

	full := append(append(c.baseArgs(), common...), args...)
	cmd := tool.Command(ctx, full...)
	var stdout bytes.Buffer
	stderr := &limitedBuffer{max: 64 << 10}
	cmd.Stderr = stderr
	if onLine == nil {
		cmd.Stdout = &stdout
		err = cmd.Run()
	} else {
		pipe, perr := cmd.StdoutPipe()
		if perr != nil {
			return nil, perr
		}
		if err = cmd.Start(); err == nil {
			scanLines(pipe, onLine)
			err = cmd.Wait()
		}
	}
	if err == nil {
		return stdout.Bytes(), nil
	}
	if ctx.Err() == context.DeadlineExceeded {
		return nil, &Error{"YouTube слишком долго не отвечает — попробуйте позже"}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var execErr *exec.Error
	if errors.As(err, &execErr) {
		return nil, &Error{"Не удалось запустить yt-dlp: " + execErr.Err.Error()}
	}
	out := strings.ToValidUTF8(stderr.String(), "?")
	c.log.Warn("yt-dlp завершился с ошибкой", "err", err, "stderr", lastLines(out, 5))
	e := &Error{HumanizeError(out)}
	if !e.Known() {
		c.tools.ReportFailure()
	}
	return nil, e
}

func (c *Client) GetInfo(ctx context.Context, videoID string) (VideoInfo, error) {
	now := time.Now()
	c.infoMu.Lock()
	cached, ok := c.info[videoID]
	c.infoMu.Unlock()
	if ok && now.Sub(cached.at) < infoTTL {
		return cached.info, nil
	}

	ctx, cancel := context.WithTimeout(ctx, infoTimeout)
	defer cancel()
	out, err := c.run(ctx, []string{"-J", "--", WatchURL(videoID)}, nil)
	if err != nil {
		return VideoInfo{}, err
	}
	var raw struct {
		Title      string   `json:"title"`
		Duration   *float64 `json:"duration"`
		Uploader   string   `json:"uploader"`
		Channel    string   `json:"channel"`
		Thumbnail  string   `json:"thumbnail"`
		LiveStatus string   `json:"live_status"`
		IsLive     *bool    `json:"is_live"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return VideoInfo{}, &Error{"YouTube не вернул данные о видео"}
	}
	if raw.LiveStatus == "is_live" || (raw.IsLive != nil && *raw.IsLive) {
		return VideoInfo{}, &Error{"Идёт прямая трансляция — нарезать можно после её окончания"}
	}
	if raw.LiveStatus == "is_upcoming" {
		return VideoInfo{}, &Error{"Трансляция ещё не началась"}
	}
	if raw.Duration == nil || *raw.Duration <= 0 {
		return VideoInfo{}, &Error{"Не удалось узнать длительность видео"}
	}
	info := VideoInfo{
		ID:        videoID,
		Title:     raw.Title,
		Duration:  *raw.Duration,
		Uploader:  raw.Uploader,
		Thumbnail: raw.Thumbnail,
	}
	if info.Title == "" {
		info.Title = videoID
	}
	if info.Uploader == "" {
		info.Uploader = raw.Channel
	}

	c.infoMu.Lock()
	c.info[videoID] = cachedInfo{now, info}
	if len(c.info) > 500 {
		for key, item := range c.info {
			if now.Sub(item.at) >= infoTTL {
				delete(c.info, key)
			}
		}
	}
	c.infoMu.Unlock()
	return info, nil
}

func (c *Client) ClearInfoCache() {
	c.infoMu.Lock()
	c.info = map[string]cachedInfo{}
	c.infoMu.Unlock()
}

func (c *Client) AudioSource(ctx context.Context, info VideoInfo, start, end float64, progress func(float64)) (AudioSource, func(), error) {
	lock := c.lockFor(info.ID)
	lock.Lock()
	var src AudioSource
	var err error
	if info.Duration > c.cfg.PartialDownloadAfter {
		src, err = c.downloadSection(ctx, info, start, end, progress)
	} else {
		src, err = c.downloadFull(ctx, info, start, progress)
	}
	if err == nil {
		c.pin(src.Path)
	}
	lock.Unlock()
	if err != nil {
		return AudioSource{}, nil, err
	}
	return src, func() { c.unpin(src.Path) }, nil
}

func (c *Client) downloadFull(ctx context.Context, info VideoInfo, start float64, progress func(float64)) (AudioSource, error) {
	prefix := info.ID + "."
	if cached := c.findCached(prefix); cached != "" {
		c.log.Info("аудио из кэша", "file", filepath.Base(cached))
		touch(cached)
		return AudioSource{Path: cached, Offset: start}, nil
	}
	path, err := c.download(ctx, info.ID, prefix, nil, progress)
	return AudioSource{Path: path, Offset: start}, err
}

func (c *Client) downloadSection(ctx context.Context, info VideoInfo, start, end float64, progress func(float64)) (AudioSource, error) {
	prefix := fmt.Sprintf("%s_%d-%d.", info.ID, int64(math.RoundToEven(start*1000)), int64(math.RoundToEven(end*1000)))
	if cached := c.findCached(prefix); cached != "" {
		touch(cached)
		return AudioSource{Path: cached, Partial: true}, nil
	}
	section := "*" + strconv.FormatFloat(start, 'f', -1, 64) + "-" + strconv.FormatFloat(end, 'f', -1, 64)
	path, err := c.download(ctx, info.ID, prefix, []string{"--download-sections", section}, progress)
	return AudioSource{Path: path, Partial: true}, err
}

func (c *Client) download(ctx context.Context, videoID, prefix string, extra []string, progress func(float64)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	args := []string{
		"-f", "bestaudio/best", "--no-mtime",
		"-P", c.cfg.CacheDir(), "-o", prefix + "%(ext)s",
		"--newline", "--progress", "--progress-template",
		"download:" + progressMark + "%(progress.downloaded_bytes)s|%(progress.total_bytes)s|%(progress.total_bytes_estimate)s",
	}
	args = append(append(args, extra...), "--", WatchURL(videoID))
	_, err := c.run(ctx, args, func(line string) {
		if frac, ok := parseProgress(line); ok && progress != nil {
			progress(frac)
		}
	})
	if err != nil {
		return "", err
	}
	found := c.findCached(prefix)
	if found == "" {
		return "", &Error{"yt-dlp завершился, но файл с аудио не появился"}
	}
	touch(found)
	return found, nil
}

func parseProgress(line string) (float64, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), progressMark)
	if !ok {
		return 0, false
	}
	parts := strings.Split(rest, "|")
	if len(parts) != 3 {
		return 0, false
	}
	done, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return 0, false
	}
	total, err := strconv.ParseFloat(parts[1], 64)
	if err != nil || total <= 0 {
		total, err = strconv.ParseFloat(parts[2], 64)
	}
	if err != nil || total <= 0 {
		return 0, false
	}
	return min(done/total, 1), true
}

func (c *Client) findCached(prefix string) string {
	entries, err := os.ReadDir(c.cfg.CacheDir())
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) && e.Type().IsRegular() && !isTemp(e.Name()) {
			return filepath.Join(c.cfg.CacheDir(), e.Name())
		}
	}
	return ""
}

func isTemp(name string) bool {
	switch filepath.Ext(name) {
	case ".part", ".ytdl", ".temp", ".tmp":
		return true
	}
	return strings.Contains(name, ".part-Frag")
}

func touch(path string) {
	now := time.Now()
	os.Chtimes(path, now, now)
}

func (c *Client) lockFor(videoID string) *sync.Mutex {
	c.locksMu.Lock()
	defer c.locksMu.Unlock()
	lock, ok := c.locks[videoID]
	if !ok {
		lock = &sync.Mutex{}
		c.locks[videoID] = lock
	}
	return lock
}

func (c *Client) pin(path string) {
	c.pinMu.Lock()
	c.pinned[path]++
	c.pinMu.Unlock()
}

func (c *Client) unpin(path string) {
	c.pinMu.Lock()
	if c.pinned[path] <= 1 {
		delete(c.pinned, path)
	} else {
		c.pinned[path]--
	}
	c.pinMu.Unlock()
}

func (c *Client) CleanupCache(maxAge time.Duration) int {
	entries, err := os.ReadDir(c.cfg.CacheDir())
	if err != nil {
		return 0
	}
	c.pinMu.Lock()
	pinned := make(map[string]bool, len(c.pinned))
	for p := range c.pinned {
		pinned[p] = true
	}
	c.pinMu.Unlock()

	removed := 0
	for _, e := range entries {
		path := filepath.Join(c.cfg.CacheDir(), e.Name())
		if !e.Type().IsRegular() || pinned[path] {
			continue
		}
		st, err := e.Info()
		if err != nil || time.Since(st.ModTime()) <= maxAge {
			continue
		}
		if len(e.Name()) >= 11 {
			c.locksMu.Lock()
			lock := c.locks[e.Name()[:11]]
			c.locksMu.Unlock()
			if lock != nil {
				if !lock.TryLock() {
					continue
				}
				lock.Unlock()
			}
		}
		if os.Remove(path) == nil {
			removed++
		}
	}
	return removed
}

func scanLines(r io.Reader, onLine func(string)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
			return i + 1, data[:i], nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for sc.Scan() {
		onLine(sc.Text())
	}
	io.Copy(io.Discard, r)
}

type limitedBuffer struct {
	buf []byte
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = b.buf[len(b.buf)-b.max:]
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string { return string(b.buf) }

func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}
