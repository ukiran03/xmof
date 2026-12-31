package monitor

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBatMonitor_Poll(t *testing.T) {
	files := map[string][]byte{
		filepath.Join("/sys/class/power_supply/BAT1", "capacity"): []byte(
			"84\n",
		),
		filepath.Join("/sys/class/power_supply/BAT1", "status"): []byte(
			"Discharging\n",
		),
	}
	setReadFile(t, func(path string) ([]byte, error) {
		b, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return b, nil
	})

	m := &BatMonitor{Key: "bat.pct"}
	r, err := m.Poll()
	if err != nil {
		t.Fatalf("Poll() unexpected error: %v", err)
	}
	if r.Key != "bat.pct" || r.Value != "84" || r.Percent != 84 ||
		!r.HasPercent ||
		r.State != "discharging" {
		t.Fatalf("unexpected reading: %+v", r)
	}
}

func TestBatMonitor_Poll_CustomDeviceAndErrors(t *testing.T) {
	capPath := filepath.Join("/sys/class/power_supply/BAT0", "capacity")
	setReadFile(t, func(path string) ([]byte, error) {
		if path == capPath {
			return []byte("100"), nil
		}
		return nil, errors.New("status missing")
	})

	mCustom := &BatMonitor{Key: "bat0", Device: "BAT0"}
	r, err := mCustom.Poll()
	if err != nil {
		t.Fatalf("Poll() unexpected error: %v", err)
	}
	if r.State != "" || r.Percent != 100 || r.Value != "100" {
		t.Fatalf("unexpected reading: %+v", r)
	}

	setReadFile(t, func(string) ([]byte, error) {
		return []byte("not-a-number\n"), nil
	})
	mBad := &BatMonitor{Key: "bat.pct"}
	if _, err := mBad.Poll(); err == nil {
		t.Fatal("expected parse error for non-numeric capacity")
	}
}
