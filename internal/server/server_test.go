package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TabletBoii/yt-sound-cutter/internal/config"
	"github.com/TabletBoii/yt-sound-cutter/internal/deps"
	"github.com/TabletBoii/yt-sound-cutter/internal/jobs"
	"github.com/TabletBoii/yt-sound-cutter/internal/testutil"
	"github.com/TabletBoii/yt-sound-cutter/internal/youtube"
)

func TestMain(m *testing.M) {
	if os.Getenv(testutil.FakeEnv) == "1" {
		os.Exit(testutil.FakeYtDlp(os.Args[1:]))
	}
	os.Exit(m.Run())
}

type env struct {
	t      *testing.T
	cfg    *config.Config
	srv    *Server
	http   *httptest.Server
	ffmpeg string
}

func newEnv(t *testing.T) *env {
	ffmpeg := testutil.FFmpeg(t)
	dir := t.TempDir()
	t.Setenv(testutil.FakeEnv, "1")
	t.Setenv(testutil.FakeLogEnv, filepath.Join(dir, "fake.log"))

	cfg := &config.Config{
		Mode:                 config.Desktop,
		Port:                 0,
		DataDir:              dir,
		FileTTL:              time.Hour,
		MaxVideoDuration:     4 * 3600,
		MaxClipDuration:      30,
		PartialDownloadAfter: 20 * 60,
		Workers:              2,
		MaxQueue:             20,
		YtDlpPath:            os.Args[0],
		FFmpegPath:           ffmpeg,
		JSRuntimes:           "deno",
		YtDlpChannel:         "stable",
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithCancel(context.Background())
	hub := NewHub(ctx)
	manager := deps.New(cfg, log, hub.Notify)
	manager.Setup(ctx)
	if st := manager.Status(); !st.Ready {
		t.Fatalf("подготовка не удалась: %+v", st)
	}
	yt := youtube.NewClient(cfg, manager, log)
	jm := jobs.NewManager(cfg, yt, manager, log)
	srv := New(Options{Config: cfg, Deps: manager, YT: yt, Jobs: jm, Hub: hub, Log: log, Version: "test",
		Shutdown: func() {}})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		jm.Shutdown()
		cancel()
	})
	return &env{t: t, cfg: cfg, srv: srv, http: ts, ffmpeg: ffmpeg}
}

func (e *env) request(method, path string, body any) (int, http.Header, []byte) {
	e.t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(b)
	default:
		data, _ := json.Marshal(b)
		r = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, e.http.URL+path, r)
	if r != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, data
}

func (e *env) getJSON(path string) (int, map[string]any) {
	e.t.Helper()
	status, _, data := e.request("GET", path, nil)
	var v map[string]any
	json.Unmarshal(data, &v)
	return status, v
}

func (e *env) postClip(body map[string]any) (int, map[string]any) {
	e.t.Helper()
	if _, ok := body["url"]; !ok {
		body["url"] = "https://youtu.be/testvideo01"
	}
	status, _, data := e.request("POST", "/api/clips", body)
	var v map[string]any
	json.Unmarshal(data, &v)
	return status, v
}

func (e *env) wait(id string) map[string]any {
	e.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		status, job := e.getJSON("/api/clips/" + id)
		if status != 200 {
			e.t.Fatalf("статус задачи: %d %v", status, job)
		}
		if job["status"] == "done" || job["status"] == "error" {
			return job
		}
		time.Sleep(100 * time.Millisecond)
	}
	e.t.Fatal("задача не завершилась")
	return nil
}

func (e *env) download(fileURL, name string) string {
	e.t.Helper()
	status, _, data := e.request("GET", fileURL, nil)
	if status != 200 {
		e.t.Fatalf("файл: %d", status)
	}
	path := filepath.Join(e.t.TempDir(), name)
	os.WriteFile(path, data, 0o644)
	return path
}

func near(a, b, delta float64) bool { return math.Abs(a-b) <= delta }

func TestStaticAndConfig(t *testing.T) {
	e := newEnv(t)
	status, headers, body := e.request("GET", "/", nil)
	if status != 200 || !strings.Contains(headers.Get("Content-Type"), "text/html") || !strings.Contains(string(body), "app.js") {
		t.Fatalf("главная: %d %s", status, headers.Get("Content-Type"))
	}
	_, cfg := e.getJSON("/api/config")
	if cfg["max_clip_duration"] != 30.0 || cfg["can_shutdown"] != true || cfg["can_share"] != true {
		t.Errorf("config = %v", cfg)
	}
	status, health := e.getJSON("/api/health")
	if status != 200 || health["ffmpeg"] != true || health["yt_dlp"] != "2099.01.01" || health["app"] != "yt-sound-cutter" {
		t.Errorf("health = %d %v", status, health)
	}
}

func TestInfo(t *testing.T) {
	e := newEnv(t)
	q := url.QueryEscape("https://www.youtube.com/watch?v=testvideo01&t=3")
	status, info := e.getJSON("/api/info?url=" + q)
	if status != 200 || info["id"] != "testvideo01" || info["duration"] != 12.0 || info["start"] != 3.0 ||
		info["title"] != `Тест: мем/звук "огонь"` {
		t.Fatalf("info = %d %v", status, info)
	}
	e.getJSON("/api/info?url=" + q)
	if calls := testutil.FakeCalls(t); len(calls) != 1 {
		t.Errorf("yt-dlp вызван %d раз, нужно 1", len(calls))
	}
}

func TestInfoErrors(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		url    string
		status int
		text   string
	}{
		{"https://vimeo.com/1", 400, "YouTube"},
		{"privatevid1", 422, "приватное"},
		{"botcheck001", 422, "COOKIES_FILE"},
		{"livestream1", 422, "трансляция"},
		{"unknownvid1", 422, "удалено"},
	}
	for _, c := range cases {
		status, body := e.getJSON("/api/info?url=" + url.QueryEscape(c.url))
		msg, _ := body["error"].(string)
		if status != c.status || !strings.Contains(msg, c.text) {
			t.Errorf("%s: %d %q", c.url, status, msg)
		}
	}
}

func TestFullFlow(t *testing.T) {
	e := newEnv(t)
	status, job := e.postClip(map[string]any{"start": "0:04", "end": "6", "format": "wav", "normalize": false})
	if status != 202 || job["status"] != "queued" {
		t.Fatalf("создание: %d %v", status, job)
	}
	job = e.wait(job["id"].(string))
	if job["status"] != "done" || job["progress"] != 1.0 || job["filename"] != "Тест мем звук огонь (4s-6s).wav" {
		t.Fatalf("job = %v", job)
	}

	fileURL := job["file_url"].(string)
	status, headers, _ := e.request("GET", fileURL, nil)
	if status != 200 || headers.Get("Content-Type") != "audio/wav" ||
		!strings.HasPrefix(headers.Get("Content-Disposition"), "attachment") ||
		!strings.Contains(headers.Get("Content-Disposition"), "filename*=utf-8''") {
		t.Errorf("заголовки файла: %d %v", status, headers)
	}
	path := e.download(fileURL, "clip.wav")
	if d := testutil.Duration(t, e.ffmpeg, path); !near(d, 2, 0.1) {
		t.Errorf("длительность %.3f, нужно 2", d)
	}
	if s := testutil.SilenceEnd(e.ffmpeg, path); !near(s, 1, 0.05) {
		t.Errorf("тишина кончается на %.3f, нужно 1", s)
	}
	_, headers, _ = e.request("GET", fileURL+"?inline=1", nil)
	if !strings.HasPrefix(headers.Get("Content-Disposition"), "inline") {
		t.Errorf("inline: %s", headers.Get("Content-Disposition"))
	}
}

func TestCacheReused(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for _, s := range []float64{1, 5, 8} {
		_, job := e.postClip(map[string]any{"start": s, "end": s + 1, "format": "mp3"})
		ids = append(ids, job["id"].(string))
	}
	for _, id := range ids {
		if job := e.wait(id); job["status"] != "done" {
			t.Fatalf("job = %v", job)
		}
	}
	downloads := 0
	for _, c := range testutil.FakeCalls(t) {
		if c.Download {
			downloads++
		}
	}
	if downloads != 1 {
		t.Errorf("скачиваний %d, нужно 1", downloads)
	}
}

func TestLongVideoDownloadsOnlySection(t *testing.T) {
	e := newEnv(t)
	status, job := e.postClip(map[string]any{"url": "youtu.be/longstream1?t=1h", "start": "1:00:00", "end": "1:00:03", "format": "ogg"})
	if status != 202 {
		t.Fatalf("%d %v", status, job)
	}
	job = e.wait(job["id"].(string))
	if job["status"] != "done" {
		t.Fatalf("job = %v", job)
	}
	var sections []string
	for _, c := range testutil.FakeCalls(t) {
		if c.Download {
			sections = append(sections, c.Sections)
		}
	}
	if len(sections) != 1 || sections[0] != "*3600-3603" {
		t.Errorf("скачивания: %v", sections)
	}
	path := e.download(job["file_url"].(string), "section.ogg")
	if d := testutil.Duration(t, e.ffmpeg, path); !near(d, 3, 0.1) {
		t.Errorf("длительность %.3f, нужно 3", d)
	}
}

func TestEndClampedToDuration(t *testing.T) {
	e := newEnv(t)
	_, job := e.postClip(map[string]any{"start": 10, "end": 20, "format": "mp3"})
	job = e.wait(job["id"].(string))
	if job["status"] != "done" || !strings.Contains(job["filename"].(string), "(10s-12s)") {
		t.Errorf("job = %v", job)
	}
}

func TestJobErrors(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		body map[string]any
		text string
	}{
		{map[string]any{"start": 13, "end": 14}, "за пределами"},
		{map[string]any{"url": "https://youtu.be/privatevid1", "start": 0, "end": 1}, "приватное"},
		{map[string]any{"url": "https://youtu.be/nofilevid01", "start": 0, "end": 1}, "файл с аудио не появился"},
	}
	for _, c := range cases {
		_, job := e.postClip(c.body)
		job = e.wait(job["id"].(string))
		if msg, _ := job["message"].(string); job["status"] != "error" || !strings.Contains(msg, c.text) {
			t.Errorf("%v: %v", c.body, job)
		}
	}
}

func TestValidation(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		body   map[string]any
		status int
		text   string
	}{
		{map[string]any{"start": 5, "end": 3}, 422, "позже начала"},
		{map[string]any{"start": 0, "end": 31}, 422, "слишком длинный"},
		{map[string]any{"start": "abc", "end": 3}, 422, "Начало"},
		{map[string]any{"start": true, "end": 3}, 422, "Начало"},
		{map[string]any{"start": 0, "end": 3, "format": "flac"}, 422, "Формат"},
		{map[string]any{"start": 0, "end": 3, "fade_in": 99}, 422, "Плавное начало"},
		{map[string]any{"start": 0, "end": 3, "normalize": "да"}, 422, "Нормализация"},
		{map[string]any{"start": 0, "end": 3, "url": "https://example.com/watch?v=testvideo01"}, 400, "YouTube"},
		{map[string]any{"start": 0, "end": 3, "url": 5}, 422, "Ссылка"},
		{map[string]any{"end": 3}, 422, "Начало"},
	}
	for _, c := range cases {
		status, resp := e.postClip(c.body)
		msg, _ := resp["error"].(string)
		if status != c.status || !strings.Contains(msg, c.text) {
			t.Errorf("%v: %d %q", c.body, status, msg)
		}
	}
	for _, body := range []string{"", "not json", "[1, 2]"} {
		if status, _, _ := e.request("POST", "/api/clips", body); status != 400 {
			t.Errorf("%q: %d", body, status)
		}
	}
}

func TestUnknownJob(t *testing.T) {
	e := newEnv(t)
	if status, _ := e.getJSON("/api/clips/nope"); status != 404 {
		t.Errorf("статус %d", status)
	}
	if status, _, _ := e.request("GET", "/api/clips/nope/file", nil); status != 404 {
		t.Errorf("файл %d", status)
	}
}

func TestCleanup(t *testing.T) {
	e := newEnv(t)
	_, job := e.postClip(map[string]any{"start": 2, "end": 3, "format": "mp3"})
	id := job["id"].(string)
	e.wait(id)
	path, _, ok := e.srv.Jobs.Get(id).File()
	if !ok {
		t.Fatal("нет файла")
	}
	e.srv.Jobs.ExpireForTest(id, 2*time.Hour)
	old := time.Now().Add(-2 * time.Hour)
	entries, _ := os.ReadDir(e.cfg.CacheDir())
	for _, f := range entries {
		os.Chtimes(filepath.Join(e.cfg.CacheDir(), f.Name()), old, old)
	}
	e.srv.Jobs.Cleanup()
	if _, err := os.Stat(path); err == nil {
		t.Error("файл не удалён")
	}
	if e.srv.Jobs.Get(id) != nil {
		t.Error("задача не удалена")
	}
	if entries, _ := os.ReadDir(e.cfg.CacheDir()); len(entries) != 0 {
		t.Errorf("кэш не очищен: %d файлов", len(entries))
	}
	if status, _ := e.getJSON("/api/clips/" + id); status != 404 {
		t.Errorf("статус %d", status)
	}
}

func TestForeignHostRejected(t *testing.T) {
	e := newEnv(t)
	req, _ := http.NewRequest("GET", e.http.URL+"/api/config", nil)
	req.Host = "evil.example.com"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Errorf("чужой Host: %d", resp.StatusCode)
	}
}

func TestLANNeedsKey(t *testing.T) {
	e := newEnv(t)
	lan := httptest.NewServer(e.srv.lanHandler())
	defer lan.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	resp, _ := client.Get(lan.URL + "/api/config")
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("без ключа: %d", resp.StatusCode)
	}
	resp, _ = client.Get(lan.URL + "/?k=wrong")
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("неверный ключ: %d", resp.StatusCode)
	}
	resp, _ = client.Get(lan.URL + "/?k=" + e.srv.lan.saved.Token)
	resp.Body.Close()
	cookies := resp.Cookies()
	if resp.StatusCode != 302 || resp.Header.Get("Location") != "/" || len(cookies) != 1 {
		t.Fatalf("вход по ключу: %d %v", resp.StatusCode, resp.Header)
	}
	req, _ := http.NewRequest("GET", lan.URL+"/api/config", nil)
	req.AddCookie(cookies[0])
	resp, _ = client.Do(req)
	var cfg map[string]any
	json.NewDecoder(resp.Body).Decode(&cfg)
	resp.Body.Close()
	if resp.StatusCode != 200 || cfg["can_shutdown"] != false || cfg["can_share"] != false {
		t.Fatalf("с cookie: %d %v", resp.StatusCode, cfg)
	}
	req, _ = http.NewRequest("POST", lan.URL+"/api/shutdown", nil)
	req.AddCookie(cookies[0])
	resp, _ = client.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Errorf("выключение с телефона: %d", resp.StatusCode)
	}
}
