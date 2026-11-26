package testutil

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const SilenceUntil = 5.0

func FFmpeg(t testing.TB) string {
	t.Helper()
	if p := os.Getenv("FFMPEG_PATH"); p != "" {
		return p
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" && runtime.GOOS == "windows" {
		if p := filepath.Join(dir, "YTSoundCutter", "bin", "ffmpeg.exe"); fileExists(p) {
			return p
		}
	}
	t.Skip("нужен ffmpeg (FFMPEG_PATH или PATH)")
	return ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func MakeSourceAudio(ffmpeg, path string, duration, offset float64) error {
	expr := fmt.Sprintf("if(lt(t+%g,%g),0,0.5*sin(2*PI*440*t))", offset, SilenceUntil)
	out, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", fmt.Sprintf("aevalsrc='%s':s=48000:d=%g", expr, duration),
		"-c:a", "libopus", "-b:a", "96k", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

func probe(ffmpeg, path string, extra ...string) string {
	args := append([]string{"-hide_banner", "-i", path}, extra...)
	out, _ := exec.Command(ffmpeg, args...).CombinedOutput()
	return string(out)
}

var durationRe = regexp.MustCompile(`Duration: (\d+):(\d+):([\d.]+)`)

func Duration(t testing.TB, ffmpeg, path string) float64 {
	t.Helper()
	m := durationRe.FindStringSubmatch(probe(ffmpeg, path))
	if m == nil {
		t.Fatalf("не удалось узнать длительность %s", path)
	}
	h, _ := strconv.ParseFloat(m[1], 64)
	min, _ := strconv.ParseFloat(m[2], 64)
	s, _ := strconv.ParseFloat(m[3], 64)
	return h*3600 + min*60 + s
}

var silenceRe = regexp.MustCompile(`silence_end: ([\d.]+)`)

func SilenceEnd(ffmpeg, path string) float64 {
	m := silenceRe.FindStringSubmatch(probe(ffmpeg, path, "-af", "silencedetect=noise=-45dB:d=0.2", "-f", "null", "-"))
	if m == nil {
		return -1
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	return v
}

var titleRe = regexp.MustCompile(`(?m)^\s+title\s+: (.*)$`)

func Title(ffmpeg, path string) string {
	m := titleRe.FindStringSubmatch(probe(ffmpeg, path))
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

const FakeEnv = "YTC_FAKE_YTDLP"

const FakeLogEnv = "YTC_FAKE_LOG"

type fakeVideo struct {
	title      string
	duration   any
	liveStatus string
	err        string
	noFile     bool
}

var fakeVideos = map[string]fakeVideo{
	"testvideo01": {title: `Тест: мем/звук "огонь"`, duration: 12.0},
	"longstream1": {title: "Длинный стрим", duration: 3 * 3600.0},
	"privatevid1": {err: "Private video. Sign in if you've been granted access to this video"},
	"botcheck001": {err: "Sign in to confirm you're not a bot. This helps protect our community."},
	"livestream1": {title: "Эфир", liveStatus: "is_live"},
	"nofilevid01": {title: "Без файла", duration: 8.0, noFile: true},
}

type FakeCall struct {
	ID       string `json:"id"`
	Download bool   `json:"download"`
	Sections string `json:"sections"`
}

func FakeCalls(t testing.TB) []FakeCall {
	t.Helper()
	data, _ := os.ReadFile(os.Getenv(FakeLogEnv))
	var calls []FakeCall
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var c FakeCall
		if json.Unmarshal([]byte(line), &c) == nil {
			calls = append(calls, c)
		}
	}
	return calls
}

func FakeYtDlp(args []string) int {
	var target, dir, tmpl, sections, ffmpeg string
	dump := false
	has := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		has[a] = true
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch a {
		case "--version":
			fmt.Println("2099.01.01")
			return 0
		case "-J":
			dump = true
		case "-P":
			dir = next()
		case "-o":
			tmpl = next()
		case "--download-sections":
			sections = next()
		case "--ffmpeg-location":
			ffmpeg = next()
		case "-f":
			has["format:"+next()] = true
		case "--":
			target = next()
		}
	}
	u, _ := url.Parse(target)
	id := u.Query().Get("v")
	if f, err := os.OpenFile(os.Getenv(FakeLogEnv), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		line, _ := json.Marshal(FakeCall{ID: id, Download: !dump, Sections: sections})
		f.Write(append(line, '\n'))
		f.Close()
	}

	video, ok := fakeVideos[id]
	if !ok {
		fmt.Fprintf(os.Stderr, "ERROR: [youtube] %s: Video unavailable\n", id)
		return 1
	}
	if video.err != "" {
		fmt.Fprintf(os.Stderr, "\x1b[0;31mERROR:\x1b[0m [youtube] %s: %s\n", id, video.err)
		return 1
	}
	if !has["--no-playlist"] {
		fmt.Fprintln(os.Stderr, "ERROR: нет --no-playlist")
		return 2
	}
	info := map[string]any{
		"id": id, "title": video.title, "duration": video.duration, "uploader": "Тестовый канал",
		"thumbnail": "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg", "live_status": "not_live",
	}
	if video.liveStatus != "" {
		info["live_status"] = video.liveStatus
	}
	if dump {
		json.NewEncoder(os.Stdout).Encode(info)
		return 0
	}

	if !has["format:bestaudio/best"] || dir == "" || tmpl == "" || ffmpeg == "" {
		fmt.Fprintln(os.Stderr, "ERROR: не хватает ключей для скачивания")
		return 2
	}
	length, offset := video.duration.(float64), 0.0
	if sections != "" {
		var a, b float64
		if _, err := fmt.Sscanf(strings.TrimPrefix(sections, "*"), "%g-%g", &a, &b); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR: непонятный --download-sections", sections)
			return 2
		}
		offset, length = a, b-a
	}
	if length > 600 {
		fmt.Fprintln(os.Stderr, "ERROR: тест не должен генерировать часы звука")
		return 2
	}
	for _, frac := range []int{300, 700, 1000} {
		fmt.Printf("[ytc]%d|1000|NA\n", frac)
	}
	if video.noFile {
		return 0
	}
	path := filepath.Join(dir, strings.ReplaceAll(tmpl, "%(ext)s", "webm"))
	if err := MakeSourceAudio(ffmpeg, path, length, offset); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		return 1
	}
	return 0
}
