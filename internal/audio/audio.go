package audio

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/TabletBoii/yt-sound-cutter/internal/procutil"
)

type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

type Format struct {
	Ext        string
	Mime       string
	SampleRate int
	CodecArgs  []string
}

var FormatNames = []string{"mp3", "ogg", "wav", "m4a"}

var Formats = map[string]Format{
	"mp3": {"mp3", "audio/mpeg", 44100, []string{"-c:a", "libmp3lame", "-q:a", "2"}},
	"ogg": {"ogg", "audio/ogg", 48000, []string{"-c:a", "libopus", "-b:a", "128k"}},
	"wav": {"wav", "audio/wav", 48000, []string{"-c:a", "pcm_s16le"}},
	"m4a": {"m4a", "audio/mp4", 44100, []string{"-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart"}},
}

type Options struct {
	Start     float64
	Duration  float64
	Format    string
	Normalize bool
	FadeIn    float64
	FadeOut   float64
	Title     string
}

func ff(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

func BuildArgs(src, dst string, o Options) []string {
	out := Formats[o.Format]
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
	if o.Start > 0 {
		args = append(args, "-ss", ff(o.Start))
	}
	args = append(args, "-i", src, "-t", ff(o.Duration), "-map", "0:a:0", "-vn", "-sn", "-dn")

	var filters []string
	if o.Normalize {
		filters = append(filters, "loudnorm=I=-14:TP=-1.5:LRA=11")
	}
	fadeIn, fadeOut := min(o.FadeIn, o.Duration), min(o.FadeOut, o.Duration)
	if fadeIn > 0 {
		filters = append(filters, "afade=t=in:st=0:d="+ff(fadeIn))
	}
	if fadeOut > 0 {
		filters = append(filters, "afade=t=out:st="+ff(max(o.Duration-fadeOut, 0))+":d="+ff(fadeOut))
	}
	if len(filters) > 0 {
		args = append(args, "-af", strings.Join(filters, ","))
	}

	args = append(args, "-ar", strconv.Itoa(out.SampleRate))
	args = append(args, out.CodecArgs...)
	args = append(args, "-map_metadata", "-1")
	if o.Title != "" {
		args = append(args, "-metadata", "title="+o.Title)
	}
	return append(args, dst)
}

func Render(ctx context.Context, ffmpeg, src, dst string, o Options) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute+time.Duration(o.Duration*float64(time.Second)))
	defer cancel()
	cmd := procutil.CommandContext(ctx, ffmpeg, BuildArgs(src, dst, o)...)
	_, stderr, err := cmd.Output()
	if err != nil {
		os.Remove(dst)
		var notFound *exec.Error
		switch {
		case errors.As(err, &notFound):
			return &Error{"Не найден ffmpeg"}
		case ctx.Err() == context.DeadlineExceeded:
			return &Error{"ffmpeg не уложился по времени"}
		case ctx.Err() != nil:
			return ctx.Err()
		}
		return &Error{"ffmpeg не смог обработать звук: " + tail(string(stderr), 3)}
	}
	if st, err := os.Stat(dst); err != nil || st.Size() == 0 {
		os.Remove(dst)
		return &Error{"ffmpeg не смог обработать звук: " + tail(string(stderr), 3)}
	}
	return nil
}

func tail(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	if s := strings.Join(lines, " "); s != "" {
		return s
	}
	return "неизвестная ошибка"
}
