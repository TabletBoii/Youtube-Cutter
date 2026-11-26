package main

import (
	"archive/zip"
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	appName   = "Нарезка звуков"
	bundleID  = "com.ytsoundcutter.desktop"
	macBinary = "yt-sound-cutter"
)

func universal(paths ...string) ([]byte, error) {
	const align = 14
	type slice struct {
		data         []byte
		cpu, subCPU  uint32
		offset, size uint32
	}
	var slices []slice
	offset := uint32(1 << align)
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		f, err := macho.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		slices = append(slices, slice{data, uint32(f.Cpu), f.SubCpu, offset, uint32(len(data))})
		offset += (uint32(len(data)) + 1<<align - 1) &^ (1<<align - 1)
	}
	var out bytes.Buffer
	binary.Write(&out, binary.BigEndian, []uint32{0xcafebabe, uint32(len(slices))})
	for _, s := range slices {
		binary.Write(&out, binary.BigEndian, []uint32{s.cpu, s.subCPU, s.offset, s.size, align})
	}
	for _, s := range slices {
		out.Write(make([]byte, int(s.offset)-out.Len()))
		out.Write(s.data)
	}
	return out.Bytes(), nil
}

func infoPlist(version string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>` + appName + `</string>
	<key>CFBundleDisplayName</key><string>` + appName + `</string>
	<key>CFBundleIdentifier</key><string>` + bundleID + `</string>
	<key>CFBundleExecutable</key><string>` + macBinary + `</string>
	<key>CFBundleIconFile</key><string>AppIcon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>` + version + `</string>
	<key>CFBundleVersion</key><string>` + version + `</string>
	<key>CFBundleDevelopmentRegion</key><string>ru</string>
	<key>LSMinimumSystemVersion</key><string>12.0</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>LSUIElement</key><true/>
</dict>
</plist>
`
}

const macReadme = `Как открыть «Нарезку звуков» на Mac

1. Перетащите «Нарезка звуков» в папку «Программы».
2. Откройте её двойным кликом. При первом запуске программа сама скачает
   всё нужное (около 100 МБ) и откроет страницу в браузере.

Программа не подписана сертификатом Apple, поэтому macOS при первом
запуске может её не пустить:

• «Не удалось проверить…» или «…от неустановленного разработчика».
  Откройте «Системные настройки» → «Конфиденциальность и безопасность»,
  внизу нажмите «Всё равно открыть» и подтвердите. На старых macOS можно
  просто нажать на программу правой кнопкой → «Открыть».

• «Программа повреждена». Откройте «Терминал» и выполните:
      xattr -cr "/Applications/Нарезка звуков.app"
  затем запустите программу снова.

Программа выключается сама, когда вы закрываете вкладку в браузере.
`

type zipEntry struct {
	name string
	data []byte
	mode os.FileMode
}

func macApp(dist, version string, binary []byte) (string, error) {
	app := appName + ".app/Contents/"
	entries := []zipEntry{
		{appName + ".app/", nil, os.ModeDir | 0o755},
		{app, nil, os.ModeDir | 0o755},
		{app + "Info.plist", []byte(infoPlist(version)), 0o644},
		{app + "PkgInfo", []byte("APPL????"), 0o644},
		{app + "MacOS/", nil, os.ModeDir | 0o755},
		{app + "MacOS/" + macBinary, binary, 0o755},
		{app + "Resources/", nil, os.ModeDir | 0o755},
		{app + "Resources/AppIcon.icns", icns(), 0o644},
	}

	dir := filepath.Join(dist, "macos")
	os.RemoveAll(dir)
	for _, e := range entries {
		path := filepath.Join(dir, filepath.FromSlash(e.name))
		if e.mode.IsDir() {
			if err := os.MkdirAll(path, 0o755); err != nil {
				return "", err
			}
		} else if err := os.WriteFile(path, e.data, e.mode.Perm()); err != nil {
			return "", err
		}
	}

	entries = append(entries, zipEntry{"Как открыть на Mac.txt", []byte(macReadme), 0o644})
	out := filepath.Join(dist, "YT-Sound-Cutter-macOS.zip")
	return out, writeZip(out, entries)
}

func writeZip(path string, entries []zipEntry) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: time.Now()}
		if e.mode.IsDir() {
			h.Method = zip.Store
		}
		h.SetMode(e.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		w.Write(e.data)
	}
	return zw.Close()
}
