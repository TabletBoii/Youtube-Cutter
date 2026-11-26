package youtube

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/TabletBoii/yt-sound-cutter/internal/timeparse"
)

var youtubeHosts = map[string]bool{
	"youtube.com":              true,
	"www.youtube.com":          true,
	"m.youtube.com":            true,
	"music.youtube.com":        true,
	"youtu.be":                 true,
	"www.youtu.be":             true,
	"youtube-nocookie.com":     true,
	"www.youtube-nocookie.com": true,
}

var (
	idRe     = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	schemeRe = regexp.MustCompile(`(?i)^[a-z]+://`)
)

var pathPrefixes = map[string]bool{"shorts": true, "embed": true, "live": true, "v": true, "e": true}

type ParsedURL struct {
	VideoID string
	Start   *float64
}

func WatchURL(videoID string) string {
	return "https://www.youtube.com/watch?v=" + videoID
}

func ParseURL(raw string) (ParsedURL, error) {
	text := strings.TrimSpace(raw)
	if idRe.MatchString(text) {
		return ParsedURL{VideoID: text}, nil
	}
	if !schemeRe.MatchString(text) {
		text = "https://" + text
	}
	u, err := url.Parse(text)
	host := ""
	if err == nil {
		host = strings.ToLower(u.Hostname())
	}
	if !youtubeHosts[host] {
		return ParsedURL{}, &Error{"Нужна ссылка на видео YouTube (youtube.com или youtu.be)"}
	}

	query := u.Query()
	var parts []string
	for _, p := range strings.Split(u.Path, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	videoID := ""
	switch {
	case strings.HasSuffix(host, "youtu.be"):
		if len(parts) > 0 {
			videoID = parts[0]
		}
	case len(parts) > 0 && parts[0] == "watch":
		videoID = first(query["v"])
	case len(parts) >= 2 && pathPrefixes[parts[0]]:
		videoID = parts[1]
	}
	if !idRe.MatchString(videoID) {
		return ParsedURL{}, &Error{"В ссылке не найден id видео — скопируйте ссылку из адресной строки"}
	}

	result := ParsedURL{VideoID: videoID}
	fragment, _ := url.ParseQuery(u.Fragment)
	rawT := first(query["t"])
	if rawT == "" {
		rawT = first(query["start"])
	}
	if rawT == "" {
		rawT = first(fragment["t"])
	}
	if rawT != "" {
		if start, err := timeparse.Parse(rawT); err == nil {
			result.Start = &start
		}
	}
	return result, nil
}

func first(values []string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
