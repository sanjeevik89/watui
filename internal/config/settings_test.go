package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")

	if got := LoadSettings(path); got.Theme != "" {
		t.Fatalf("missing file should give empty settings, got %+v", got)
	}
	if err := SaveSettings(path, Settings{Theme: "nord"}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if got := LoadSettings(path); got.Theme != "nord" {
		t.Fatalf("theme = %q, want nord", got.Theme)
	}
}

func TestSaveSettingsKeepsUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"theme":"ocean","future_option":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SaveSettings(path, Settings{Theme: "amber"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if got := string(data); !strings.Contains(got, `"future_option": true`) || !strings.Contains(got, `"theme": "amber"`) {
		t.Fatalf("unexpected settings file: %s", got)
	}
}

func TestLoadSettingsIgnoresCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{not json"), 0o644)
	if got := LoadSettings(path); got.Theme != "" {
		t.Fatalf("corrupt file should give empty settings, got %+v", got)
	}
}

func TestDefaultConfigDownloadDir(t *testing.T) {
	t.Setenv("WATUI_DOWNLOAD_DIR", "/tmp/custom-downloads")
	if got := DefaultConfig().DownloadDir; got != "/tmp/custom-downloads" {
		t.Fatalf("DownloadDir = %q", got)
	}
	t.Setenv("WATUI_DOWNLOAD_DIR", "")
	if got := DefaultConfig().DownloadDir; filepath.Base(got) != "watui" {
		t.Fatalf("default DownloadDir = %q, want .../Downloads/watui", got)
	}
}
