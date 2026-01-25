package config

import (
	"os"
	"path/filepath"
)

// Config holds application configuration
type Config struct {
	DBPath      string
	CachePath   string
	LogLevel    string
	Theme       string
	VimMode     bool
	AutoReconnect bool
}

// DefaultConfig returns a default configuration
func DefaultConfig() *Config {
	homeDir, _ := os.UserHomeDir()
	watUIDir := filepath.Join(homeDir, ".watui")

	return &Config{
		DBPath:        filepath.Join(watUIDir, "watui.db"),
		CachePath:     filepath.Join(watUIDir, "cache"),
		LogLevel:      "info",
		Theme:         "default",
		VimMode:       true,
		AutoReconnect: true,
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
