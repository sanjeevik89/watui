package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings are user preferences persisted between runs in ~/.watui/settings.json.
type Settings struct {
	Theme string `json:"theme,omitempty"`
	// AttachDir is the folder you last attached a file from (a).
	AttachDir string `json:"attach_dir,omitempty"`
}

// DefaultSettingsPath returns ~/.watui/settings.json.
func DefaultSettingsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".watui", "settings.json")
	}
	return filepath.Join(home, ".watui", "settings.json")
}

// LoadSettings reads settings from path. A missing or unreadable file yields
// zero-value settings rather than an error, so a fresh install just works.
func LoadSettings(path string) Settings {
	var s Settings
	data, err := os.ReadFile(path)
	if err != nil {
		return Settings{}
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}
	}
	return s
}

// SaveSettings writes settings to path, creating the parent directory. Unknown keys
// already in the file are preserved so other tools or newer versions can share it.
func SaveSettings(path string, s Settings) error {
	merged := map[string]interface{}{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &merged)
	}

	current, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(current, &fields); err != nil {
		return err
	}
	for k, v := range fields {
		merged[k] = v
	}

	out, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}
