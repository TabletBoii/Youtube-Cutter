package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/rpmpack"
)

const (
	pkgName    = "yt-sound-cutter"
	maintainer = publisher + " <" + publisher + "@users.noreply.github.com>"
	rpmLicense = "Freeware"
)

var linuxTargets = []struct{ goarch, label, deb, rpm string }{
	{"amd64", "x64", "amd64", "x86_64"},
	{"arm64", "ARM64", "arm64", "aarch64"},
}

const desktopEntry = `[Desktop Entry]
Type=Application
Name=YT Sound Cutter
Name[ru]=Нарезка звуков
GenericName=YouTube sound cutter
GenericName[ru]=Нарезка звуков с YouTube
Comment=` + summaryEN + `
Comment[ru]=` + summaryRU + `
Exec=yt-sound-cutter
Icon=yt-sound-cutter
Terminal=false
StartupNotify=false
Categories=AudioVideo;Audio;AudioVideoEditing;
Keywords=youtube;audio;sound;clip;cut;mp3;ogg;wav;soundboard;yt-dlp;звук;нарезка;ютуб;мем;
`

const linuxPortableReadme = `Нарезка звуков — переносная версия

Запуск: ./yt-sound-cutter в терминале (или двойной клик, если файловый
менеджер разрешает запускать программы). Интерфейс откроется в браузере.
При первом запуске программа сама скачает yt-dlp, ffmpeg и deno (около 130 МБ).

Пока этот файл лежит рядом с программой, всё, что ей нужно, хранится
в папке data рядом с ней. Папку целиком можно переносить на флешке.
Чтобы удалить программу, удалите эту папку.
Если удалить этот файл, данные будут храниться в ~/.local/share/yt-sound-cutter.

Установить с пунктом в меню приложений: пакеты .deb (Debian, Ubuntu, Mint)
и .rpm (Fedora, openSUSE) на странице ` + homepage + `/releases

---
YT Sound Cutter, portable edition. Run ./yt-sound-cutter to start.
While this file sits next to the program, all its data is kept in the "data"
folder beside it. Delete this file to use ~/.local/share/yt-sound-cutter instead.
`

const pkgDescription = summaryEN + `.
Paste a YouTube link, mark the fragment in the built-in player and get a
sound file. Clips stay on a soundboard for instant playback. yt-dlp, ffmpeg
and deno are downloaded and updated automatically on first start.
The interface is in Russian.`

type pkgFile struct {
	path string
	data []byte
	mode int64
}

func buildLinux() ([]string, error) {
	work := filepath.Join(distDir, "linux")
	os.RemoveAll(work)
	var outputs []string
	for _, t := range linuxTargets {
		binPath := filepath.Join(work, t.goarch, pkgName)
		if err := goBuild("linux", t.goarch, binPath, true); err != nil {
			return nil, err
		}
		bin, err := os.ReadFile(binPath)
		if err != nil {
			return nil, err
		}
		base := filepath.Join(distDir, "YT-Sound-Cutter-Linux-"+t.label)

		portable := base + "-Portable.tar.gz"
		const folder = "/yt-sound-cutter/"
		if err := writeTarGzFile(portable, []pkgFile{
			{folder + pkgName, bin, 0o755},
			{folder + "portable.txt", []byte(linuxPortableReadme), 0o644},
		}); err != nil {
			return nil, err
		}

		files := linuxFiles(bin)
		deb := base + ".deb"
		if err := writeDeb(deb, t.deb, files); err != nil {
			return nil, fmt.Errorf("deb: %w", err)
		}
		rpm := base + ".rpm"
		if err := writeRPM(rpm, t.rpm, files); err != nil {
			return nil, fmt.Errorf("rpm: %w", err)
		}
		fmt.Println("   portable, deb, rpm ->", base+"*")
		outputs = append(outputs, portable, deb, rpm)
	}
	return outputs, nil
}

func linuxFiles(bin []byte) []pkgFile {
	files := []pkgFile{
		{"/usr/bin/" + pkgName, bin, 0o755},
		{"/usr/share/applications/" + pkgName + ".desktop", []byte(desktopEntry), 0o644},
	}
	for _, size := range []int{48, 64, 128, 256, 512} {
		p := fmt.Sprintf("/usr/share/icons/hicolor/%dx%d/apps/%s.png", size, size, pkgName)
		files = append(files, pkgFile{p, pngBytes(drawIcon(size, true)), 0o644})
	}
	return files
}

func tarGz(files []pkgFile, prefix string) ([]byte, error) {
	dirs := map[string]bool{}
	for _, f := range files {
		for d := path.Dir(f.path); d != "/" && d != "."; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	sorted := make([]string, 0, len(dirs))
	for d := range dirs {
		sorted = append(sorted, d)
	}
	sort.Strings(sorted)

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := func(name string, mode int64, size int, typ byte) *tar.Header {
		return &tar.Header{
			Name: name, Mode: mode, Size: int64(size), Typeflag: typ, ModTime: buildTime,
			Uname: "root", Gname: "root", Format: tar.FormatGNU,
		}
	}
	if prefix != "" {
		if err := tw.WriteHeader(hdr(prefix+"/", 0o755, 0, tar.TypeDir)); err != nil {
			return nil, err
		}
	}
	for _, d := range sorted {
		if err := tw.WriteHeader(hdr(prefix+d+"/", 0o755, 0, tar.TypeDir)); err != nil {
			return nil, err
		}
	}
	for _, f := range files {
		if err := tw.WriteHeader(hdr(prefix+f.path, f.mode, len(f.data), tar.TypeReg)); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeTarGzFile(dest string, files []pkgFile) error {
	rel := make([]pkgFile, len(files))
	for i, f := range files {
		rel[i] = pkgFile{strings.TrimPrefix(f.path, "/"), f.data, f.mode}
	}
	data, err := tarGz(rel, "")
	if err != nil {
		return err
	}
	return os.WriteFile(dest, data, 0o644)
}

func writeDeb(dest, arch string, files []pkgFile) error {
	data, err := tarGz(files, ".")
	if err != nil {
		return err
	}
	var size int64
	var sums strings.Builder
	for _, f := range files {
		size += int64(len(f.data))
		sum := md5.Sum(f.data)
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(sum[:]), strings.TrimPrefix(f.path, "/"))
	}
	var long strings.Builder
	for _, line := range strings.Split(pkgDescription, "\n")[1:] {
		long.WriteString(" " + line + "\n")
	}
	control := fmt.Sprintf(`Package: %s
Version: %s
Architecture: %s
Maintainer: %s
Installed-Size: %d
Section: sound
Priority: optional
Homepage: %s
Recommends: xdg-utils
Description: %s
%s`, pkgName, appVer, arch, maintainer, (size+1023)/1024, homepage, summaryEN, long.String())
	ctrl, err := tarGz([]pkgFile{
		{"/control", []byte(control), 0o644},
		{"/md5sums", []byte(sums.String()), 0o644},
	}, ".")
	if err != nil {
		return err
	}

	var ar bytes.Buffer
	ar.WriteString("!<arch>\n")
	for _, m := range []struct {
		name string
		data []byte
	}{
		{"debian-binary", []byte("2.0\n")},
		{"control.tar.gz", ctrl},
		{"data.tar.gz", data},
	} {
		fmt.Fprintf(&ar, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", m.name, buildTime.Unix(), 0, 0, "100644", len(m.data))
		ar.Write(m.data)
		if len(m.data)%2 == 1 {
			ar.WriteByte('\n')
		}
	}
	return os.WriteFile(dest, ar.Bytes(), 0o644)
}

func writeRPM(dest, arch string, files []pkgFile) error {
	r, err := rpmpack.NewRPM(rpmpack.RPMMetaData{
		Name:        pkgName,
		Version:     strings.ReplaceAll(appVer, "-", "~"),
		Release:     "1",
		Arch:        arch,
		Summary:     summaryEN,
		Description: pkgDescription,
		URL:         homepage,
		Vendor:      publisher,
		Packager:    maintainer,
		Group:       "Applications/Multimedia",
		Licence:     rpmLicense,
		Compressor:  "gzip",
		BuildTime:   buildTime,
	})
	if err != nil {
		return err
	}
	for _, f := range files {
		r.AddFile(rpmpack.RPMFile{
			Name: f.path, Body: f.data, Mode: uint(f.mode),
			Owner: "root", Group: "root", MTime: uint32(buildTime.Unix()),
		})
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	if err := r.Write(out); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
