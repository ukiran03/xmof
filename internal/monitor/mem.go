package monitor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ukiran03/xmof/internal/model"
)

type MemMonitor struct {
	Key string
}

func (m *MemMonitor) Poll() (model.Reading, error) {
	data, err := readFile("/proc/meminfo")
	if err != nil {
		return model.Reading{}, err
	}

	var totalKB, availKB uint64
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			totalKB, _ = strconv.ParseUint(fields[1], 10, 64)
		case "MemAvailable:":
			availKB, _ = strconv.ParseUint(fields[1], 10, 64)
		}
		if totalKB > 0 && availKB > 0 {
			break
		}
	}

	if totalKB == 0 {
		return model.Reading{}, fmt.Errorf(
			"MemTotal not found in /proc/meminfo",
		)
	}

	usedKB := totalKB - availKB
	usedGiB := float64(usedKB) / (1024.0 * 1024.0)
	pct := (float64(usedKB) / float64(totalKB)) * 100.0

	return model.Reading{
		Key:        m.Key,
		Value:      fmt.Sprintf("%.1f", usedGiB), // e.g., "4.2"
		Percent:    pct,                          // keeps thresholds working!
		HasPercent: true,
	}, nil
}
