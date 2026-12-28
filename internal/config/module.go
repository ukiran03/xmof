package config

// These are the reusable visual building blocks that represent both your
// defaults and any state/threshold overrides from config.toml.

// VisualStyle holds the resolved or partial appearance for a module.
// Empty fields mean "do not override the layer below".
type VisualStyle struct {
	Format    string `toml:"format"`
	Icon      string `toml:"icon"`
	IconColor string `toml:"icon_color"`
	TextColor string `toml:"text_color"`
}

// Threshold applies a VisualStyle override when Reading.Percent >= MinPercent.
type Threshold struct {
	MinPercent float64 `toml:"min_percent"`
	VisualStyle
}

// ModuleConfig defines a module's driver settings and styling rules.
type ModuleConfig struct {
	Driver     string `toml:"driver"` // "syspoll" | "event"
	Enabled    bool   `toml:"enabled"`
	IntervalMs int    `toml:"interval_ms"`
	Key        string `toml:"key"` // defaults to the map key if empty

	// Driver-specific options (ignored by drivers that don't use them)
	Device string `toml:"device"` // e.g., "BAT1"
	Sink   string `toml:"sink"`   // e.g., "@DEFAULT_SINK@"
	Unit   string `toml:"unit"`   // e.g., "percent"

	// Base VisualStyle defaults
	Format           string `toml:"format"`
	DefaultIcon      string `toml:"default_icon"`
	DefaultIconColor string `toml:"default_icon_color"`
	DefaultTextColor string `toml:"default_text_color"`

	// Conditional overrides
	States     map[string]VisualStyle `toml:"states"`
	Thresholds []Threshold            `toml:"thresholds"`
}

type Bundle struct {
	ThemeFile  string                  `toml:"theme_file"`
	SocketPath string                  `toml:"socket_path"`
	DebounceMs int                     `toml:"debounce_ms"`
	Layout     LayoutConfig            `toml:"layout"`
	Pipes      []PipeConfig            `toml:"pipes"`
	Modules    map[string]ModuleConfig `toml:"module"`
}
