package monitor

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ukiran03/xmof/internal/model"
)

type BrightnessMonitor struct {
	Key    string
	Device string // e.g., "intel_backlight"
}

func (m *BrightnessMonitor) Poll() (model.Reading, error) {
	if m.Device == "" {
		return model.Reading{}, fmt.Errorf("missing the device name")
	}

	base := filepath.Join("/sys/class/backlight", m.Device)
	curB, err := readFile(filepath.Join(base, "brightness"))
	if err != nil {
		return model.Reading{}, err
	}
	maxB, err := readFile(filepath.Join(base, "max_brightness"))
	if err != nil {
		return model.Reading{}, err
	}

	cur, err := strconv.ParseFloat(strings.TrimSpace(string(curB)), 64)
	if err != nil {
		return model.Reading{}, fmt.Errorf("parse brightness: %w", err)
	}
	max, err := strconv.ParseFloat(strings.TrimSpace(string(maxB)), 64)
	if err != nil {
		return model.Reading{}, fmt.Errorf("parse max_brightness: %w", err)
	}

	if max <= 0 {
		return model.Reading{}, fmt.Errorf("invalid max_brightness")
	}

	pct := (cur / max) * 100
	return model.Reading{
		Key:        m.Key,
		Value:      fmt.Sprintf("%.0f", pct),
		Percent:    pct,
		HasPercent: true,
	}, nil
}
