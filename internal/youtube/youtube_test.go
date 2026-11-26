package youtube

import (
	"strings"
	"testing"
)

const vid = "testvideo01"

func TestParseURLForms(t *testing.T) {
	urls := []string{
		"https://www.youtube.com/watch?v=" + vid,
		"https://youtube.com/watch?feature=share&v=" + vid + "&list=PL123",
		"http://m.youtube.com/watch?v=" + vid,
		"https://music.youtube.com/watch?v=" + vid,
		"https://youtu.be/" + vid,
		"youtu.be/" + vid + "?si=abc",
		"https://www.youtube.com/shorts/" + vid,
		"https://www.youtube.com/embed/" + vid,
		"https://www.youtube.com/live/" + vid + "?feature=share",
		"https://www.youtube-nocookie.com/embed/" + vid,
		"  www.youtube.com/watch?v=" + vid + "  ",
		"HTTPS://WWW.YOUTUBE.COM/watch?v=" + vid,
		vid,
	}
	for _, u := range urls {
		p, err := ParseURL(u)
		if err != nil || p.VideoID != vid {
			t.Errorf("ParseURL(%q) = %+v, %v", u, p, err)
		}
	}
}

func TestParseURLTimestamp(t *testing.T) {
	cases := map[string]float64{
		"https://youtu.be/" + vid + "?t=83":                83,
		"https://youtube.com/watch?v=" + vid + "&t=1m23s":  83,
		"https://youtube.com/watch?v=" + vid + "#t=90":     90,
		"https://youtube.com/watch?v=" + vid + "&start=12": 12,
	}
	for u, want := range cases {
		p, err := ParseURL(u)
		if err != nil || p.Start == nil || *p.Start != want {
			t.Errorf("ParseURL(%q).Start = %v, %v; want %v", u, p.Start, err, want)
		}
	}
	if p, _ := ParseURL("https://youtu.be/" + vid + "?t=junk"); p.Start != nil {
		t.Errorf("непонятная метка должна игнорироваться, получено %v", *p.Start)
	}
}

func TestParseURLRejects(t *testing.T) {
	for _, u := range []string{
		"",
		"https://vimeo.com/123456",
		"https://evil.com/watch?v=" + vid,
		"https://youtube.com.evil.com/watch?v=" + vid,
		"http://127.0.0.1/watch?v=" + vid,
		"file:///etc/passwd",
		"https://www.youtube.com/watch?v=short",
		"https://www.youtube.com/@channel",
		"https://www.youtube.com/playlist?list=PL123",
	} {
		if p, err := ParseURL(u); err == nil {
			t.Errorf("ParseURL(%q) должен отказать, получено %+v", u, p)
		}
	}
}

func TestWatchURLIsCanonical(t *testing.T) {
	p, _ := ParseURL("https://youtu.be/" + vid + "?list=x&t=5")
	if got := WatchURL(p.VideoID); got != "https://www.youtube.com/watch?v="+vid {
		t.Errorf("WatchURL = %s", got)
	}
}

func TestHumanizeError(t *testing.T) {
	cases := map[string]string{
		"ERROR: [youtube] x: Sign in to confirm you're not a bot": "бота",
		"ERROR: Private video":                      "приватное",
		"Sign in to confirm your age":               "возрастное",
		"\x1b[0;31mERROR:\x1b[0m Video unavailable": "удалено",
		"[youtube] x: Downloading webpage\nERROR: [youtube] x: Requested format is not available": "аудиодорожку",
	}
	for in, want := range cases {
		if got := HumanizeError(in); !strings.Contains(got, want) {
			t.Errorf("HumanizeError(%q) = %q, должно содержать %q", in, got, want)
		}
	}
	generic := HumanizeError("ERROR: something odd happened")
	if !strings.HasPrefix(generic, "Не удалось получить видео: something odd") {
		t.Errorf("generic = %q", generic)
	}
	if e := (&Error{generic}); e.Known() {
		t.Error("непонятная ошибка не должна считаться известной")
	}
	if e := (&Error{HumanizeError("ERROR: Private video")}); !e.Known() {
		t.Error("приватное видео — известная ошибка")
	}
	if got := HumanizeError("restricted page"); strings.Contains(got, "возрастное") {
		t.Errorf("got %q", got)
	}
}

func TestParseProgress(t *testing.T) {
	cases := []struct {
		line string
		want float64
		ok   bool
	}{
		{"[ytc]500|1000|NA", 0.5, true},
		{"[ytc]500|NA|2000", 0.25, true},
		{"[ytc]500|NA|NA", 0, false},
		{"[download] 50%", 0, false},
		{"[ytc]3000|1000|NA", 1, true},
	}
	for _, c := range cases {
		got, ok := parseProgress(c.line)
		if ok != c.ok || got != c.want {
			t.Errorf("parseProgress(%q) = %v, %v", c.line, got, ok)
		}
	}
}
