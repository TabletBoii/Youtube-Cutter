package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

const (
	winExe   = "YT-Sound-Cutter.exe"
	winSetup = "YT-Sound-Cutter-Setup.exe"
	issFile  = "tools/package/windows/setup.iss"
)

var winTargets = []struct{ arch, dir, label string }{
	{"amd64", "x64", "x64"},
	{"arm64", "arm64", "ARM64"},
}

const winPortableReadme = "Нарезка звуков — переносная версия\r\n" +
	"\r\n" +
	"Запуск: двойной клик по YT-Sound-Cutter.exe. Программа откроется в браузере.\r\n" +
	"При первом запуске она сама скачает yt-dlp, ffmpeg и deno (около 130 МБ).\r\n" +
	"\r\n" +
	"Если Windows пишет «Система Windows защитила ваш компьютер», нажмите\r\n" +
	"«Подробнее» → «Выполнить в любом случае». Так бывает с программами\r\n" +
	"без платной цифровой подписи.\r\n" +
	"\r\n" +
	"Пока этот файл лежит рядом с программой, всё, что ей нужно, хранится\r\n" +
	"в папке data рядом с ней. Папку целиком можно переносить на флешке.\r\n" +
	"Чтобы удалить программу, удалите эту папку.\r\n" +
	"Если удалить этот файл, данные будут храниться в %LOCALAPPDATA%\\YTSoundCutter.\r\n" +
	"\r\n" +
	homepage + "\r\n" +
	"\r\n" +
	"---\r\n" +
	"YT Sound Cutter, portable edition. Double-click YT-Sound-Cutter.exe to start.\r\n" +
	"While this file sits next to the program, all its data is kept in the \"data\"\r\n" +
	"folder beside it. Delete this file to use the per-user data folder instead.\r\n"

func buildWindows() ([]string, error) {
	work := filepath.Join(distDir, "windows")
	os.RemoveAll(work)
	var outputs []string
	for _, t := range winTargets {
		syso := filepath.Join("cmd", "yt-sound-cutter", "rsrc_windows_"+t.arch+".syso")
		if err := writeSyso(syso, t.arch); err != nil {
			return nil, err
		}
		exe := filepath.Join(work, t.dir, winExe)
		err := goBuild("windows", t.arch, exe, false)
		os.Remove(syso)
		if err != nil {
			return nil, err
		}
		bin, err := os.ReadFile(exe)
		if err != nil {
			return nil, err
		}
		zipPath := filepath.Join(distDir, "YT-Sound-Cutter-Windows-"+t.label+"-Portable.zip")
		const folder = "YT Sound Cutter/"
		if err := writeZip(zipPath, []zipEntry{
			{folder, nil, os.ModeDir | 0o755},
			{folder + winExe, bin, 0o755},
			{folder + "portable.txt", []byte(winPortableReadme), 0o644},
		}); err != nil {
			return nil, err
		}
		fmt.Println("   portable ->", zipPath)
		outputs = append(outputs, zipPath)
	}

	setup, err := buildInstaller(work)
	if err != nil {
		return nil, fmt.Errorf("установщик: %w", err)
	}
	if setup != "" {
		outputs = append(outputs, setup)
	}
	return outputs, nil
}

func writeSyso(path, arch string) error {
	rs := winres.ResourceSet{}
	icon, err := winres.NewIconFromResizedImage(drawIcon(256, false), nil)
	if err != nil {
		return err
	}
	rs.SetIcon(winres.ID(1), icon)

	vi := version.Info{}
	vi.SetFileVersion(numericVersion())
	vi.SetProductVersion(numericVersion())
	vi.Set(0, version.ProductName, appName)
	vi.Set(0, version.FileDescription, appName+" с YouTube")
	vi.Set(0, version.ProductVersion, appVer)
	vi.Set(0, version.FileVersion, appVer)
	vi.Set(0, version.CompanyName, publisher)
	vi.Set(0, version.OriginalFilename, winExe)
	vi.Set(0, version.InternalName, "yt-sound-cutter")
	rs.SetVersionInfo(vi)

	rs.SetManifest(winres.AppManifest{
		Description:         appName,
		ExecutionLevel:      winres.AsInvoker,
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
		LongPathAware:       true,
	})
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return rs.WriteObject(f, winres.Arch(arch))
}

func buildInstaller(work string) (string, error) {
	iscc := findISCC()
	if iscc == "" {
		if os.Getenv("CI") != "" {
			return "", errors.New("не найден Inno Setup (ISCC.exe)")
		}
		fmt.Println("   установщик пропущен: нет Inno Setup (ISCC.exe). build.ps1 скачивает его сам")
		return "", nil
	}
	ico := filepath.Join(work, "app.ico")
	if err := writeICO(ico); err != nil {
		return "", err
	}
	absWork, err := filepath.Abs(work)
	if err != nil {
		return "", err
	}
	absDist, err := filepath.Abs(distDir)
	if err != nil {
		return "", err
	}
	cmd := exec.Command(iscc, "/Qp",
		"/DAppVersion="+appVer,
		"/DAppVersionNumeric="+numericVersion(),
		"/DSourceDir="+absWork,
		"/O"+absDist,
		filepath.FromSlash(issFile))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	fmt.Println("   Inno Setup ->", filepath.Join(distDir, winSetup))
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return filepath.Join(distDir, winSetup), nil
}

func findISCC() string {
	if p := os.Getenv("ISCC"); p != "" {
		return p
	}
	for _, name := range []string{"ISCC.exe", "iscc"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	candidates := []string{filepath.Join(".tools", "innosetup", "ISCC.exe")}
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
		if base == "" {
			continue
		}
		for _, v := range []string{"7", "6"} {
			candidates = append(candidates, filepath.Join(base, "Inno Setup "+v, "ISCC.exe"))
		}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func writeICO(path string) error {
	icon, err := winres.NewIconFromResizedImage(drawIcon(256, false), nil)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return icon.SaveICO(f)
}
