package monitor

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ukiran03/xmof/internal/model"
)

type BatMonitor struct {
	Key    string
	Device string // e.g., "BAT1"
}

func (m *BatMonitor) Poll() (model.Reading, error) {
	dev := m.Device
	if dev == "" {
		dev = "BAT1"
	}
	base := filepath.Join("/sys/class/power_supply", dev)

	capBytes, err := readFile(filepath.Join(base, "capacity"))
	if err != nil {
		return model.Reading{}, err
	}
	capStr := strings.TrimSpace(string(capBytes))
	pct, err := strconv.ParseFloat(capStr, 64)
	if err != nil {
		return model.Reading{}, fmt.Errorf(
			"parse battery capacity %q: %w",
			capStr,
			err,
		)
	}

	state := ""
	if stBytes, err := readFile(filepath.Join(base, "status")); err == nil {
		state = strings.ToLower(strings.TrimSpace(string(stBytes)))
	}

	return model.Reading{
		Key:        m.Key,
		Value:      capStr,
		Percent:    pct,
		HasPercent: true,
		State:      state,
	}, nil
}
