package config

import (
	"os"
	"path/filepath"
	"testing"
)

func fakeExecutable(t *testing.T, dir string) {
	t.Helper()
	old := executable
	executable = func() (string, error) { return filepath.Join(dir, "yt-sound-cutter.exe"), nil }
	t.Cleanup(func() { executable = old })
	t.Setenv("DATA_DIR", "")
}

func TestPortableDataDir(t *testing.T) {
	dir := t.TempDir()
	fakeExecutable(t, dir)
	if err := os.WriteFile(filepath.Join(dir, PortableMarker), []byte("portable"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := FromEnv(Desktop)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "data"); cfg.DataDir != want {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, want)
	}
	entries, _ := os.ReadDir(cfg.DataDir)
	if len(entries) != 0 {
		t.Fatalf("после проверки записи в папке остались файлы: %v", entries)
	}

	if cfg, _ := FromEnv(Server); cfg.DataDir != "data" {
		t.Fatalf("server DataDir = %q", cfg.DataDir)
	}
	other := t.TempDir()
	t.Setenv("DATA_DIR", other)
	if cfg, _ := FromEnv(Desktop); cfg.DataDir != other {
		t.Fatalf("DATA_DIR не учтён: %q", cfg.DataDir)
	}
}

func TestNoPortableMarker(t *testing.T) {
	dir := t.TempDir()
	fakeExecutable(t, dir)
	cfg, err := FromEnv(Desktop)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DataDir == filepath.Join(dir, "data") {
		t.Fatal("без portable.txt данные должны храниться в папке пользователя")
	}
	if _, err := os.Stat(filepath.Join(dir, "data")); err == nil {
		t.Fatal("без portable.txt папка data рядом с программой создаваться не должна")
	}
}
