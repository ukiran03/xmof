package monitor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ukiran03/xmof/internal/model"
)

type CPUMonitor struct {
	Key       string
	prevIdle  uint64
	prevTotal uint64
	hasPrev   bool
}

func (m *CPUMonitor) Poll() (model.Reading, error) {
	data, err := readFile("/proc/stat")
	if err != nil {
		return model.Reading{}, err
	}

	// First line: "cpu  user nice system idle iowait irq softirq steal ..."
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return model.Reading{}, fmt.Errorf("unexpected /proc/stat format")
	}

	var total, idle uint64
	for i := 1; i < len(fields); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += v
		// Field 4 = idle, Field 5 = iowait (if present)
		if i == 4 || i == 5 {
			idle += v
		}
	}

	// First sample only seeds the baseline.
	if !m.hasPrev {
		m.prevIdle = idle
		m.prevTotal = total
		m.hasPrev = true
		return model.Reading{
			Key:        m.Key,
			Value:      "0",
			Percent:    0,
			HasPercent: true,
		}, nil
	}

	dTotal := total - m.prevTotal
	dIdle := idle - m.prevIdle
	m.prevTotal = total
	m.prevIdle = idle

	pct := 0.0
	if dTotal > 0 {
		pct = (float64(dTotal-dIdle) / float64(dTotal)) * 100.0
	}

	return model.Reading{
		Key:        m.Key,
		Value:      fmt.Sprintf("%.0f", pct),
		Percent:    pct,
		HasPercent: true,
	}, nil
}
