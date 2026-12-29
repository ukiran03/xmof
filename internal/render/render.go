package render

import (
	"fmt"
	"strings"

	"github.com/ukiran03/xmof/internal/config"
	"github.com/ukiran03/xmof/internal/model"
	"github.com/ukiran03/xmof/internal/theme"
)

// Format resolves the winning style for r, applies theme colors, and returns
// the final xmobar-formatted string.
func Format(r model.Reading, cfg config.ModuleConfig, th theme.Theme) string {
	style := ResolveStyle(r, cfg)

	icon := style.Icon
	// Wrap icon in <fn=N> and <fc=...> (if set).
	if icon != "" && style.IconFont > 0 {
		icon = fmt.Sprintf("<fn=%d>%s</fn>", style.IconFont, icon)
	}
	// Color the icon(+font) independently (if present and color resolves)
	if hex := th.Color(style.IconColor); hex != "" && icon != "" {
		icon = fmt.Sprintf("<fc=%s>%s</fc>", hex, icon)
	}

	// Substitute {icon} and {value} into the format template
	format := style.Format
	if format == "" {
		format = "{value}"
	}

	text := strings.ReplaceAll(format, "{value}", r.Value)
	text = strings.ReplaceAll(text, "{icon}", icon)

	// Wrap the whole module string in its text color (if resolved)
	if hex := th.Color(style.TextColor); hex != "" {
		return fmt.Sprintf("<fc=%s>%s</fc>", hex, text)
	}
	return text
}

// ResolveStyle merges style layers in strict precedence order:
// Base defaults -> Best matching Threshold -> State override
func ResolveStyle(
	r model.Reading, cfg config.ModuleConfig,
) config.VisualStyle {
	out := config.VisualStyle{
		Format:    cfg.Format,
		Icon:      cfg.DefaultIcon,
		IconColor: cfg.DefaultIconColor,
		TextColor: cfg.DefaultTextColor,
		IconFont:  cfg.DefaultIconFont,
	}

	// Layer 2: highest MinPercent threshold, satisfies r.Percent >= MinPercent.
	// Searching for the best match here means thresholds in config.toml don't
	// even have to be pre-sorted.
	if r.HasPercent && len(cfg.Thresholds) > 0 {
		var best *config.Threshold
		for i := range cfg.Thresholds {
			t := &cfg.Thresholds[i]
			if r.Percent >= t.MinPercent {
				if best == nil || t.MinPercent > best.MinPercent {
					best = t
				}
			}
		}
		if best != nil {
			out = mergeStyle(out, best.VisualStyle)
		}
	}

	// Layer 3: state override (e.g., "charging", "muted").
	if r.State != "" && cfg.States != nil {
		if st, ok := cfg.States[r.State]; ok {
			out = mergeStyle(out, st)
		}
	}

	return out
}

// mergeStyle copies only non-empty fields from override onto base.
func mergeStyle(base, override config.VisualStyle) config.VisualStyle {
	if override.Format != "" {
		base.Format = override.Format
	}
	if override.Icon != "" {
		base.Icon = override.Icon
	}
	if override.IconColor != "" {
		base.IconColor = override.IconColor
	}
	if override.TextColor != "" {
		base.TextColor = override.TextColor
	}
	if override.IconFont > 0 {
		base.IconFont = override.IconFont
	}

	return base
}
