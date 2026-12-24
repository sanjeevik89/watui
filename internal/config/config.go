package config

import (
	"os"
	"path/filepath"
)

// Config holds application configuration (Bridge mode only)
type Config struct {
	DBPath        string
	CachePath     string
	LogLevel      string
	Theme         string
	VimMode       bool
	AutoReconnect bool
	BridgeURL     string // URL of WhatsApp bridge API (e.g., "http://localhost:8080")
	SettingsPath  string // Persisted user preferences (theme); empty disables persistence
	DownloadDir   string // Where downloaded media is copied (WATUI_DOWNLOAD_DIR)
}

// DefaultConfig returns a default configuration
func DefaultConfig() *Config {
	homeDir, _ := os.UserHomeDir()
	watUIDir := filepath.Join(homeDir, ".watui")

	// Read environment variables for bridge configuration
	bridgeURL := os.Getenv("WATUI_BRIDGE_URL")
	if bridgeURL == "" {
		bridgeURL = "http://localhost:8080"
	}

	downloadDir := os.Getenv("WATUI_DOWNLOAD_DIR")
	if downloadDir == "" {
		downloadDir = filepath.Join(homeDir, "Downloads", "watui")
	}

	return &Config{
		SettingsPath:  filepath.Join(watUIDir, "settings.json"),
		DownloadDir:   downloadDir,
		DBPath:        filepath.Join(watUIDir, "watui.db"),
		CachePath:     filepath.Join(watUIDir, "cache"),
		LogLevel:      "info",
		Theme:         "default",
		VimMode:       true,
		AutoReconnect: true,
		BridgeURL:     bridgeURL,
	}
}

// Init creates necessary directories
func (c *Config) Init() error {
	dirs := []string{
		filepath.Dir(c.DBPath),
		c.CachePath,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}

	return nil
}
