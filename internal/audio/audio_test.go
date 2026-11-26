package audio

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/TabletBoii/yt-sound-cutter/internal/testutil"
)

func TestBuildArgsShape(t *testing.T) {
	args := BuildArgs("a.webm", "b.mp3", Options{Start: 0, Duration: 2, Format: "mp3"})
	if slices.Contains(args, "-ss") || slices.Contains(args, "-af") {
		t.Errorf("лишние ключи: %v", args)
	}
	args = BuildArgs("a.webm", "b.ogg", Options{Start: 1.5, Duration: 2, Format: "ogg", FadeIn: 5, FadeOut: 0.5})
	if got := args[slices.Index(args, "-ss")+1]; got != "1.500" {
		t.Errorf("-ss = %s", got)
	}
	af := args[slices.Index(args, "-af")+1]
	if !strings.Contains(af, "afade=t=in:st=0:d=2.000") || !strings.Contains(af, "afade=t=out:st=1.500:d=0.500") {
		t.Errorf("-af = %s", af)
	}
	if !slices.Contains(args, "libopus") {
		t.Errorf("нет libopus: %v", args)
	}
}

func source(t *testing.T) (ffmpeg, dir, src string) {
	ffmpeg = testutil.FFmpeg(t)
	dir = t.TempDir()
	src = filepath.Join(dir, "source.webm")
	if err := testutil.MakeSourceAudio(ffmpeg, src, 12, 0); err != nil {
		t.Fatal(err)
	}
	return
}

func TestRenderAllFormats(t *testing.T) {
	ffmpeg, dir, src := source(t)
	for _, name := range FormatNames {
		dst := filepath.Join(dir, "clip."+Formats[name].Ext)
		if err := Render(context.Background(), ffmpeg, src, dst, Options{Start: 4, Duration: 2, Format: name}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if d := testutil.Duration(t, ffmpeg, dst); math.Abs(d-2) > 0.1 {
			t.Errorf("%s: длительность %.3f, нужно 2", name, d)
		}
	}
}

func TestCutIsSampleAccurate(t *testing.T) {
	ffmpeg, dir, src := source(t)
	dst := filepath.Join(dir, "accuracy.wav")
	if err := Render(context.Background(), ffmpeg, src, dst, Options{Start: 4, Duration: 2, Format: "wav"}); err != nil {
		t.Fatal(err)
	}
	if end := testutil.SilenceEnd(ffmpeg, dst); math.Abs(end-1) > 0.05 {
		t.Errorf("тишина кончается на %.3f, нужно 1.0", end)
	}
}

func TestFiltersAndTitle(t *testing.T) {
	ffmpeg, dir, src := source(t)
	dst := filepath.Join(dir, "filtered.mp3")
	err := Render(context.Background(), ffmpeg, src, dst, Options{
		Start: 5, Duration: 3, Format: "mp3", Normalize: true, FadeIn: 0.5, FadeOut: 1, Title: "Мем «тест»",
	})
	if err != nil {
		t.Fatal(err)
	}
	if d := testutil.Duration(t, ffmpeg, dst); math.Abs(d-3) > 0.1 {
		t.Errorf("длительность %.3f, нужно 3", d)
	}
	if title := testutil.Title(ffmpeg, dst); title != "Мем «тест»" {
		t.Errorf("title = %q", title)
	}
}

func TestBrokenSource(t *testing.T) {
	ffmpeg := testutil.FFmpeg(t)
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.webm")
	os.WriteFile(bad, []byte("not audio"), 0o644)
	dst := filepath.Join(dir, "x.mp3")
	err := Render(context.Background(), ffmpeg, bad, dst, Options{Duration: 1, Format: "mp3"})
	if _, ok := err.(*Error); !ok {
		t.Fatalf("ожидалась ошибка обработки, получено %v", err)
	}
	if _, err := os.Stat(dst); err == nil {
		t.Error("недоделанный файл не удалён")
	}
}

func TestMissingFFmpeg(t *testing.T) {
	err := Render(context.Background(), filepath.Join(t.TempDir(), "no-ffmpeg"), "a", "b.mp3", Options{Duration: 1, Format: "mp3"})
	if e, ok := err.(*Error); !ok || !strings.Contains(e.Message, "ffmpeg") {
		t.Fatalf("получено %v", err)
	}
}
