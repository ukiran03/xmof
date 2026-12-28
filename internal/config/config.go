package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type PipeConfig struct {
	Name string `toml:"name"`
	Path string `toml:"path"`
}

type LayoutConfig struct {
	Separator string   `toml:"separator"`
	Order     []string `toml:"order"`
}

type Config struct {
	ThemeFile  string                  `toml:"theme_file"`
	SocketPath string                  `toml:"socket_path"`
	DebounceMs int                     `toml:"debounce_ms"`
	Layout     LayoutConfig            `toml:"layout"`
	Pipes      []PipeConfig            `toml:"pipes"`
	Modules    map[string]ModuleConfig `toml:"module"`
}

// ResolveConfigPath returns
//   - $XDG_CONFIG_HOME/xmofd/config.toml (or)
//   - ~/.config/xmofd/config.toml.
func ResolveConfigPath() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "xmofd", "config.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "xmofd", "config.toml"), nil
}

// Load parses the TOML config at path and applies defaults for missing fields.
func Load(path string) (Config, error) {
	var cfg Config
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config %s: %w", path, err)
	}

	if cfg.SocketPath == "" {
		cfg.SocketPath = ResolveSocketPath()
	}
	if cfg.DebounceMs <= 0 {
		cfg.DebounceMs = 8
	}
	if cfg.Layout.Separator == "" {
		cfg.Layout.Separator = " | "
	}

	if strings.HasPrefix(cfg.ThemeFile, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			cfg.ThemeFile = filepath.Join(home, cfg.ThemeFile[2:])
		}
	}

	for name, m := range cfg.Modules {
		if m.Key == "" {
			m.Key = name
		}
		if m.Driver == "syspoll" && m.IntervalMs <= 0 {
			m.IntervalMs = 2000
		}
		cfg.Modules[name] = m
	}

	return cfg, nil
}

func (c Config) DebounceDuration() time.Duration {
	return time.Duration(c.DebounceMs) * time.Millisecond
}

func ResolveSocketPath() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "xmofd", "control.sock")
	}
	return filepath.Join(
		os.TempDir(),
		fmt.Sprintf("xmofd-%d", os.Getuid()),
		"control.sock",
	)
}
