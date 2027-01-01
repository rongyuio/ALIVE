//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

func withMockPrgname(t *testing.T, name string) {
	t.Helper()
	prev := gGetPrgname
	t.Cleanup(func() { gGetPrgname = prev })
	if name == "" {
		gGetPrgname = func() ptr { return 0 }
		return
	}
	buf := append([]byte(name), 0)
	gGetPrgname = func() ptr { return ptr(unsafe.Pointer(&buf[0])) }
}

func TestAutostartBeforeInitUsesSlugOrExecutable(t *testing.T) {
	prev := gGetPrgname
	gGetPrgname = nil
	t.Cleanup(func() { gGetPrgname = prev })

	t.Run("with slug", func(t *testing.T) {
		cfg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfg)
		a := appController{}

		if a.OpenAtLogin("com.example.app", "my-app", "My App", "--mygo-opened-at-login") {
			t.Fatal("opens at login before SetOpenAtLogin")
		}
		if err := a.SetOpenAtLogin(true, "com.example.app", "my-app", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(cfg, "autostart", "my-app.desktop")
		data, err := os.ReadFile(want)
		if err != nil {
			t.Fatalf("expected autostart entry at %s: %v", want, err)
		}
		if !strings.Contains(string(data), "--mygo-opened-at-login") {
			t.Errorf("unexpected entry contents:\n%s", data)
		}
		if _, err := os.Stat(filepath.Join(cfg, "autostart", "com.example.app.desktop")); !os.IsNotExist(err) {
			t.Errorf("legacy app ID entry should not be created: %v", err)
		}
		if !a.OpenAtLogin("com.example.app", "my-app", "My App", "--mygo-opened-at-login") {
			t.Error("OpenAtLogin = false after SetOpenAtLogin(true)")
		}

		// Disabled in desktop settings.
		if err := os.WriteFile(want, append(data, "Hidden=true\n"...), 0o644); err != nil {
			t.Fatal(err)
		}
		if a.OpenAtLogin("com.example.app", "my-app", "My App", "--mygo-opened-at-login") {
			t.Error("OpenAtLogin = true for Hidden=true entry")
		}

		if err := a.SetOpenAtLogin(false, "com.example.app", "my-app", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(want); !os.IsNotExist(err) {
			t.Errorf("entry still exists after SetOpenAtLogin(false): %v", err)
		}
	})

	t.Run("without slug falls back to executable", func(t *testing.T) {
		cfg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfg)
		a := appController{}

		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(cfg, "autostart", desktopName(filepath.Base(exe))+".desktop")
		if err := a.SetOpenAtLogin(true, "com.example.app", "", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(want); err != nil {
			t.Fatalf("expected autostart entry at %s: %v", want, err)
		}
		if err := a.SetOpenAtLogin(false, "com.example.app", "", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(want); !os.IsNotExist(err) {
			t.Errorf("entry still exists after SetOpenAtLogin(false): %v", err)
		}
	})
}

func TestAutostartUsesGLibProgramName(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	withMockPrgname(t, "org.example.Custom")

	a := appController{}
	if err := a.SetOpenAtLogin(true, "com.example.app", "my-app", "My App", "--mygo-opened-at-login"); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cfg, "autostart", "org.example.Custom.desktop")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected autostart entry at %s: %v", want, err)
	}
	if !a.OpenAtLogin("com.example.app", "my-app", "My App", "--mygo-opened-at-login") {
		t.Error("OpenAtLogin = false after SetOpenAtLogin(true)")
	}
}

func TestAutostartLegacyMigration(t *testing.T) {
	t.Run("enable migrates legacy entry", func(t *testing.T) {
		cfg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfg)
		withMockPrgname(t, "my-app")

		dir := filepath.Join(cfg, "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		legacy := filepath.Join(dir, "com.example.app.desktop")
		if err := os.WriteFile(legacy, []byte("[Desktop Entry]\nType=Application\nName=My App\nExec=/opt/my-app/my-app --mygo-opened-at-login\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		a := appController{}
		if !a.OpenAtLogin("com.example.app", "my-app", "My App", "--mygo-opened-at-login") {
			t.Fatal("OpenAtLogin = false when legacy entry is enabled")
		}
		if err := a.SetOpenAtLogin(true, "com.example.app", "my-app", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "my-app.desktop")); err != nil {
			t.Fatalf("new entry missing: %v", err)
		}
		if _, err := os.Stat(legacy); !os.IsNotExist(err) {
			t.Errorf("legacy entry should be removed on SetOpenAtLogin(true): %v", err)
		}
	})

	t.Run("disable removes legacy entry", func(t *testing.T) {
		cfg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfg)
		withMockPrgname(t, "my-app")

		dir := filepath.Join(cfg, "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		legacy := filepath.Join(dir, "com.example.app.desktop")
		if err := os.WriteFile(legacy, []byte("[Desktop Entry]\nType=Application\nName=My App\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		a := appController{}
		if err := a.SetOpenAtLogin(false, "com.example.app", "my-app", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(legacy); !os.IsNotExist(err) {
			t.Errorf("legacy entry should be removed on SetOpenAtLogin(false): %v", err)
		}
		if a.OpenAtLogin("com.example.app", "my-app", "My App", "--mygo-opened-at-login") {
			t.Error("OpenAtLogin = true after disabling legacy entry")
		}
	})

	t.Run("hidden legacy entry reports false", func(t *testing.T) {
		cfg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfg)
		withMockPrgname(t, "my-app")

		dir := filepath.Join(cfg, "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		legacy := filepath.Join(dir, "com.example.app.desktop")
		if err := os.WriteFile(legacy, []byte("[Desktop Entry]\nType=Application\nX-GNOME-Autostart-enabled=false\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		a := appController{}
		if a.OpenAtLogin("com.example.app", "my-app", "My App", "--mygo-opened-at-login") {
			t.Error("OpenAtLogin = true for disabled legacy entry")
		}
	})

	t.Run("same id and program name keeps entry", func(t *testing.T) {
		cfg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfg)
		withMockPrgname(t, "com.example.app")

		a := appController{}
		if err := a.SetOpenAtLogin(true, "com.example.app", "my-app", "My App", "--mygo-opened-at-login"); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(cfg, "autostart", "com.example.app.desktop")
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("entry missing when id matches program name: %v", err)
		}
	})
}
