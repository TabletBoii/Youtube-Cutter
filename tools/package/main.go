package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	mainPkg = "./cmd/yt-sound-cutter"

	homepage  = "https://github.com/TabletBoii/yt-sound-cutter"
	publisher = "TabletBoii"
	summaryRU = "Вырезать звук из видео YouTube и скачать в mp3, ogg, wav или m4a"
	summaryEN = "Cut sounds from YouTube videos and save them as mp3, ogg, wav or m4a"
)

var (
	goTool    = filepath.Join(runtime.GOROOT(), "bin", "go")
	appVer    string
	distDir   = "dist"
	buildTime = time.Now().UTC().Truncate(time.Second)
)

func main() {
	only := flag.String("only", "", "собрать только для: windows, macos, linux, android")
	flag.Parse()
	appVer = readVersion()
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		fail(err)
	}
	all := []struct {
		name string
		fn   func() ([]string, error)
	}{
		{"windows", buildWindows},
		{"macos", buildMacOS},
		{"linux", buildLinux},
		{"android", buildAndroid},
	}
	var outputs []string
	for _, t := range all {
		if *only != "" && *only != t.name {
			continue
		}
		fmt.Printf("== %s\n", t.name)
		files, err := t.fn()
		if err != nil {
			fail(fmt.Errorf("%s: %w", t.name, err))
		}
		outputs = append(outputs, files...)
	}
	if err := writeSums(outputs); err != nil {
		fail(err)
	}
	fmt.Println("\nГотово, версия", appVer)
	for _, f := range outputs {
		if st, err := os.Stat(f); err == nil {
			fmt.Printf("  %-55s %5.1f МБ\n", f, float64(st.Size())/(1<<20))
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "Ошибка:", err)
	os.Exit(1)
}

func readVersion() string {
	data, err := os.ReadFile("VERSION")
	if err != nil {
		return "0.0.0"
	}
	return strings.TrimSpace(string(data))
}

func numericVersion() string {
	core, _, _ := strings.Cut(appVer, "-")
	parts := strings.Split(core, ".")
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	return strings.Join(parts[:4], ".")
}

func goBuild(goos, goarch, out string, strip bool) error {
	ldflags := "-X main.version=" + appVer
	if strip {
		ldflags = "-s -w " + ldflags
	}
	cmd := exec.Command(goTool, "build", "-trimpath", "-ldflags", ldflags, "-o", out, mainPkg)
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0", "GOARM=7")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	fmt.Printf("   go build %s/%s -> %s\n", goos, goarch, out)
	return cmd.Run()
}

func buildMacOS() ([]string, error) {
	tmp, err := os.MkdirTemp("", "ytc-mac-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	var parts []string
	for _, arch := range []string{"amd64", "arm64"} {
		out := filepath.Join(tmp, arch)
		if err := goBuild("darwin", arch, out, true); err != nil {
			return nil, err
		}
		parts = append(parts, out)
	}
	bin, err := universal(parts...)
	if err != nil {
		return nil, err
	}
	zipPath, err := macApp(distDir, appVer, bin)
	if err != nil {
		return nil, err
	}
	return []string{zipPath}, nil
}

func buildAndroid() ([]string, error) {
	var outputs []string
	targets := []struct{ goos, arch, abi string }{
		{"android", "arm64", "arm64-v8a"},
		{"linux", "amd64", "x86_64"},
	}
	for _, t := range targets {
		out := filepath.Join("android", "app", "src", "main", "jniLibs", t.abi, "libytcutter.so")
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return nil, err
		}
		if err := goBuild(t.goos, t.arch, out, true); err != nil {
			return nil, err
		}
		outputs = append(outputs, out)
	}
	for dir, size := range map[string]int{"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192} {
		path := filepath.Join("android", "app", "src", "main", "res", "mipmap-"+dir, "ic_launcher.png")
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, pngBytes(drawIcon(size, true)), 0o644); err != nil {
			return nil, err
		}
	}
	return outputs, nil
}

func writeSums(files []string) error {
	var lines []string
	for _, f := range files {
		if !strings.HasPrefix(filepath.ToSlash(f), distDir+"/") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		lines = append(lines, hex.EncodeToString(sum[:])+"  "+filepath.Base(f))
	}
	if len(lines) == 0 {
		return nil
	}
	sort.Strings(lines)
	path := filepath.Join(distDir, "SHA256SUMS.txt")
	if old, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(old)), "\n") {
			name := line[strings.LastIndex(line, " ")+1:]
			if _, err := os.Stat(filepath.Join(distDir, name)); err != nil {
				continue
			}
			if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasSuffix(l, "  "+name) }) {
				lines = append(lines, line)
			}
		}
		sort.Strings(lines)
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}
