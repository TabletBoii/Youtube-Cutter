package deps

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TabletBoii/yt-sound-cutter/internal/config"
	"github.com/TabletBoii/yt-sound-cutter/internal/testutil"
)

func TestMain(m *testing.M) {
	if os.Getenv(testutil.FakeEnv) == "1" {
		os.Exit(testutil.FakeYtDlp(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func TestSetupWithPythonAndSeed(t *testing.T) {
	t.Setenv(testutil.FakeEnv, "1")
	dir := t.TempDir()
	seed := filepath.Join(dir, "seed-yt-dlp")
	os.WriteFile(seed, []byte("zipapp"), 0o644)
	cfg := &config.Config{
		Mode:         config.Android,
		DataDir:      filepath.Join(dir, "data"),
		YtDlpChannel: "stable",
		YtDlpPython:  os.Args[0],
		YtDlpSeed:    seed,
		FFmpegPath:   os.Args[0],
		JSRuntimes:   "quickjs:/qjs",
	}
	m := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	ctx, cancel := context.WithCancel(context.Background())
	m.Setup(ctx)
	cancel()

	if st := m.Status(); !st.Ready {
		t.Fatalf("не готово: %+v", st)
	}
	tool, args, release, err := m.YtDlp()
	if err != nil {
		t.Fatal(err)
	}
	release()
	managed := filepath.Join(cfg.BinDir(), "yt-dlp")
	if tool.Path != os.Args[0] || len(tool.Args) != 1 || tool.Args[0] != managed {
		t.Errorf("команда yt-dlp: %+v", tool)
	}
	if data, _ := os.ReadFile(managed); string(data) != "zipapp" {
		t.Errorf("yt-dlp не скопирован из APK: %q", data)
	}
	if !slices.Contains(args, "quickjs:/qjs") {
		t.Errorf("нет --js-runtimes: %v", args)
	}
	if info := m.Info(); info.YtDlpVersion != "2099.01.01" || info.JSRuntime != "quickjs" {
		t.Errorf("info = %+v", info)
	}
}

func TestSetupSurvivesDenoFailure(t *testing.T) {
	t.Setenv(testutil.FakeEnv, "1")
	t.Setenv("PATH", "")
	broken := httptest.NewServer(http.NotFoundHandler())
	defer broken.Close()
	cfg := &config.Config{
		Mode:         config.Desktop,
		DataDir:      t.TempDir(),
		YtDlpChannel: "stable",
		YtDlpPath:    os.Args[0],
		FFmpegPath:   os.Args[0],
	}
	m := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	m.assets.deno = &zipAsset{URL: broken.URL + "/deno.zip", Entry: "deno"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Setup(ctx)

	st := m.Status()
	if !st.Ready {
		t.Fatalf("не готово: %+v", st)
	}
	if len(st.Items) != 1 || st.Items[0].Name != "deno" || st.Items[0].State != "error" {
		t.Errorf("items = %+v", st.Items)
	}
	_, args, release, _ := m.YtDlp()
	release()
	if slices.Contains(args, "--js-runtimes") {
		t.Errorf("JS-движка нет, а в аргументах он есть: %v", args)
	}
}

func testManager(t *testing.T) *Manager {
	cfg := &config.Config{DataDir: t.TempDir(), YtDlpChannel: "stable"}
	cfg.EnsureDirs()
	return New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
}

func makeZip() []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	rnd := rand.New(rand.NewPCG(1, 2))
	for _, name := range []string{"pkg/README.txt", "pkg/bin/ffmpeg.exe", "pkg/bin/ffplay.exe"} {
		w, _ := zw.Create(name)
		w.Write([]byte(name + " data "))
		noise := make([]byte, 2<<20)
		for i := range noise {
			noise[i] = byte(rnd.Uint32())
		}
		w.Write(noise)
	}
	zw.Close()
	return buf.Bytes()
}

func rangeServer(t *testing.T, data []byte, ranges bool) (*httptest.Server, *atomic.Int64) {
	var sent atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ranges {
			r.Header.Del("Range")
		}
		http.ServeContent(&countingWriter{w, &sent}, r, "a.zip", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	return srv, &sent
}

type countingWriter struct {
	http.ResponseWriter
	n *atomic.Int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	c.n.Add(int64(len(p)))
	return c.ResponseWriter.Write(p)
}

func TestFetchZipEntryWithRanges(t *testing.T) {
	data := makeZip()
	srv, sent := rangeServer(t, data, true)
	m := testManager(t)
	dst := filepath.Join(t.TempDir(), "ffmpeg.exe")
	if err := m.fetchZipEntry(context.Background(), srv.URL, "bin/ffmpeg.exe", dst, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	if !bytes.HasPrefix(got, []byte("pkg/bin/ffmpeg.exe data")) {
		t.Fatalf("не тот файл: %q", got[:40])
	}
	if sent.Load() >= int64(len(data)) {
		t.Errorf("скачано %d из %d байт — архив качался целиком", sent.Load(), len(data))
	}
}

func TestFetchZipEntryWithoutRanges(t *testing.T) {
	srv, _ := rangeServer(t, makeZip(), false)
	m := testManager(t)
	dst := filepath.Join(t.TempDir(), "ffmpeg.exe")
	if err := m.fetchZipEntry(context.Background(), srv.URL, "bin/ffmpeg.exe", dst, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); !bytes.HasPrefix(got, []byte("pkg/bin/ffmpeg.exe data")) {
		t.Fatal("не тот файл")
	}
	if err := m.fetchZipEntry(context.Background(), srv.URL, "bin/nothing.exe", dst+"2", nil); err == nil {
		t.Error("несуществующий файл должен давать ошибку")
	}
}

func TestPickBtbN(t *testing.T) {
	names := []string{
		"ffmpeg-master-latest-win64-gpl.zip",
		"ffmpeg-n8.1-latest-win64-gpl-8.1.zip",
		"ffmpeg-n9.0-latest-win64-gpl-9.0.zip",
		"ffmpeg-n9.0-latest-win64-lgpl-9.0.zip",
		"ffmpeg-n10.0-latest-winarm64-gpl-10.0.zip",
		"ffmpeg-n9.0-latest-win64-gpl-shared-9.0.zip",
	}
	if got := pickBtbN(names, "win64"); got != "ffmpeg-n9.0-latest-win64-gpl-9.0.zip" {
		t.Errorf("win64: %s", got)
	}
	if got := pickBtbN(names, "winarm64"); got != "ffmpeg-n10.0-latest-winarm64-gpl-10.0.zip" {
		t.Errorf("winarm64: %s", got)
	}
	if got := pickBtbN(names, "linux64"); got != "" {
		t.Errorf("linux64: %s", got)
	}
}

func TestRealDownloads(t *testing.T) {
	if os.Getenv("YTC_NET_TESTS") != "1" {
		t.Skip("сетевой тест: YTC_NET_TESTS=1")
	}
	m := testManager(t)
	dir := os.Getenv("YTC_NET_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	ctx := context.Background()
	if len(m.assets.ffmpeg) > 0 || m.assets.btbn != "" {
		var total int64
		err := m.fetchFFmpeg(ctx, filepath.Join(dir, exe("ffmpeg")), func(_, all int64) { total = all })
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("ffmpeg: скачано %d МБ", total>>20)
	}
	if err := m.installYtDlp(ctx, nil); err != nil {
		t.Fatal(err)
	}
	t.Logf("yt-dlp %s для %s", m.state.YtDlpVersion, runtime.GOOS)
}
