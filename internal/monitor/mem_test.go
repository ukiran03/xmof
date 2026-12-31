package monitor

import (
	"errors"
	"math"
	"testing"
)

func TestMemMonitor_Poll(t *testing.T) {
	data := []byte(
		"MemTotal:       16384000 kB\n" +
			"MemFree:         2000000 kB\n" +
			"MemAvailable:    4096000 kB\n",
	)

	setReadFile(t, func(path string) ([]byte, error) {
		if path != "/proc/meminfo" {
			t.Fatalf("unexpected path %q", path)
		}
		return data, nil
	})

	m := &MemMonitor{Key: "mem.used"}
	r, err := m.Poll()
	if err != nil {
		t.Fatalf("Poll() unexpected error: %v", err)
	}

	if r.Key != "mem.used" || !r.HasPercent || r.Value != "75" ||
		math.Abs(r.Percent-75.0) > 1e-9 {
		t.Fatalf("unexpected reading: %+v", r)
	}
}

func TestMemMonitor_Poll_Errors(t *testing.T) {
	setReadFile(t, func(string) ([]byte, error) {
		return []byte("MemAvailable: 1024 kB\n"), nil
	})
	mMissing := &MemMonitor{Key: "mem.used"}
	if _, err := mMissing.Poll(); err == nil {
		t.Fatal("expected error when MemTotal is missing")
	}

	setReadFile(t, func(string) ([]byte, error) {
		return nil, errors.New("no such file")
	})

	mErr := &MemMonitor{Key: "mem.used"}
	if _, err := mErr.Poll(); err == nil {
		t.Fatal("expected error on read failure")
	}
}
