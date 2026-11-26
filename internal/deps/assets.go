package deps

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

const (
	btbnAPI      = "https://api.github.com/repos/BtbN/FFmpeg-Builds/releases/tags/latest"
	btbnDownload = "https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/"
	gyanRelease  = "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"
	ffmpegRiedl  = "https://ffmpeg.martin-riedl.de/redirect/latest/"
	denoLatest   = "https://github.com/denoland/deno/releases/latest/download/"
)

type zipAsset struct {
	URL   string
	Entry string
}

type assets struct {
	ytdlp  string
	btbn   string
	ffmpeg []zipAsset
	deno   *zipAsset
}

func platformAssets(goos, goarch string, android bool) assets {
	if android {
		return assets{ytdlp: "yt-dlp"}
	}
	riedl := func(osName, arch string) []zipAsset {
		return []zipAsset{{ffmpegRiedl + osName + "/" + arch + "/release/ffmpeg.zip", "ffmpeg"}}
	}
	btbn := func(arch string) zipAsset {
		return zipAsset{btbnDownload + "ffmpeg-n9.0-latest-" + arch + "-gpl-9.0.zip", "bin/ffmpeg.exe"}
	}
	deno := func(triple, exe string) *zipAsset {
		return &zipAsset{denoLatest + "deno-" + triple + ".zip", exe}
	}
	switch goos + "/" + goarch {
	case "windows/amd64":
		return assets{
			ytdlp:  "yt-dlp.exe",
			btbn:   "win64",
			ffmpeg: []zipAsset{btbn("win64"), {gyanRelease, "bin/ffmpeg.exe"}},
			deno:   deno("x86_64-pc-windows-msvc", "deno.exe"),
		}
	case "windows/arm64":
		return assets{
			ytdlp:  "yt-dlp_arm64.exe",
			btbn:   "winarm64",
			ffmpeg: []zipAsset{btbn("winarm64")},
			deno:   deno("aarch64-pc-windows-msvc", "deno.exe"),
		}
	case "darwin/amd64":
		return assets{ytdlp: "yt-dlp_macos", ffmpeg: riedl("macos", "amd64"), deno: deno("x86_64-apple-darwin", "deno")}
	case "darwin/arm64":
		return assets{ytdlp: "yt-dlp_macos", ffmpeg: riedl("macos", "arm64"), deno: deno("aarch64-apple-darwin", "deno")}
	case "linux/amd64":
		return assets{ytdlp: "yt-dlp_linux", ffmpeg: riedl("linux", "amd64"), deno: deno("x86_64-unknown-linux-gnu", "deno")}
	case "linux/arm64":
		return assets{ytdlp: "yt-dlp_linux_aarch64", ffmpeg: riedl("linux", "arm64"), deno: deno("aarch64-unknown-linux-gnu", "deno")}
	}
	return assets{}
}

func (a assets) canDownloadFFmpeg() bool { return a.btbn != "" || len(a.ffmpeg) > 0 }

func (m *Manager) fetchFFmpeg(ctx context.Context, dst string, progress progressFunc) error {
	sources := m.assets.ffmpeg
	if m.assets.btbn != "" {
		if latest, err := m.latestBtbN(ctx, m.assets.btbn); err == nil {
			sources = append([]zipAsset{latest}, sources...)
		} else {
			m.log.Warn("не удалось узнать свежую сборку ffmpeg", "err", err)
		}
	}
	var err error
	for _, src := range sources {
		if err = m.fetchZipEntry(ctx, src.URL, src.Entry, dst, progress); err == nil || ctx.Err() != nil {
			return err
		}
		m.log.Warn("источник ffmpeg не сработал", "url", src.URL, "err", err)
	}
	return err
}

var btbnRe = regexp.MustCompile(`^ffmpeg-n(\d+)\.(\d+)-latest-([a-z0-9]+)-gpl-\d+\.\d+\.zip$`)

func pickBtbN(names []string, arch string) string {
	best, bestMajor, bestMinor := "", -1, -1
	for _, name := range names {
		m := btbnRe.FindStringSubmatch(name)
		if m == nil || m[3] != arch {
			continue
		}
		major, _ := strconv.Atoi(m[1])
		minor, _ := strconv.Atoi(m[2])
		if major > bestMajor || (major == bestMajor && minor > bestMinor) {
			best, bestMajor, bestMinor = name, major, minor
		}
	}
	return best
}

func (m *Manager) latestBtbN(ctx context.Context, arch string) (zipAsset, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := m.get(ctx, btbnAPI, http.Header{"Accept": {"application/vnd.github+json"}}, http.StatusOK)
	if err != nil {
		return zipAsset{}, err
	}
	defer resp.Body.Close()
	var release struct {
		Assets []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&release); err != nil {
		return zipAsset{}, err
	}
	names := make([]string, len(release.Assets))
	for i, a := range release.Assets {
		names[i] = a.Name
	}
	name := pickBtbN(names, arch)
	if name == "" {
		return zipAsset{}, fmt.Errorf("в релизе BtbN нет стабильной сборки для %s", arch)
	}
	return zipAsset{btbnDownload + name, "bin/ffmpeg.exe"}, nil
}
