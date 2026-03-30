package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	defaultArch      = "arm64"
	defaultOutputDir = "."
)

// Config holds user-editable settings persisted to disk.
type Config struct {
	// DefaultArch is the default CPU architecture for APK downloads. Default: "arm64".
	DefaultArch string `json:"default_arch"`
	// OutputDir is the default directory for downloaded APK files. Default: ".".
	OutputDir string `json:"output_dir"`
	// DispenserURL is the Aurora Store token dispenser endpoint. Uses default if empty.
	DispenserURL string `json:"dispenser_url,omitempty"`
}

// Load reads the config file, creating it with defaults if it does not exist.
// The file lives at ~/.config/apkdl-mcp/config.json.
func Load() (*Config, error) {
	path := defaultConfigPath()

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		cfg := &Config{DefaultArch: defaultArch, OutputDir: defaultOutputDir}
		if err := save(path, cfg); err != nil {
			return nil, fmt.Errorf("create default config: %w", err)
		}
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	if c.DefaultArch != "arm64" && c.DefaultArch != "armv7" {
		return fmt.Errorf("default_arch must be arm64 or armv7, got %q", c.DefaultArch)
	}
	return nil
}

func save(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(home, ".config", "apkdl-mcp", "config.json")
}
