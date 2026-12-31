package monitor

import (
	"errors"
	"testing"
)

func TestCPUMonitor_Poll(t *testing.T) {
	sample1 := []byte("cpu  100 0 0 300 0 0 0 0\n")
	sample2 := []byte(
		"cpu  125 0 0 375 0 0 0 0\n",
	) // dTotal=100, dIdle=75 -> 25%

	call := 0
	setReadFile(t, func(path string) ([]byte, error) {
		if path != "/proc/stat" {
			t.Fatalf("unexpected path %q", path)
		}
		call++
		if call == 1 {
			return sample1, nil
		}
		return sample2, nil
	})

	m := &CPUMonitor{Key: "cpu.pct"}

	r1, err := m.Poll()
	if err != nil || r1.Percent != 0 || r1.Value != "0" || !r1.HasPercent {
		t.Fatalf("unexpected first reading: r=%+v err=%v", r1, err)
	}

	r2, err := m.Poll()
	if err != nil || r2.Percent != 25 || r2.Value != "25" || !r2.HasPercent {
		t.Fatalf("unexpected second reading: r=%+v err=%v", r2, err)
	}
}

func TestCPUMonitor_Poll_ErrorsAndZeroDelta(t *testing.T) {
	setReadFile(t, func(string) ([]byte, error) {
		return []byte("cpu  10 10 10 70\n"), nil
	})

	mZero := &CPUMonitor{Key: "cpu.pct"}
	if _, err := mZero.Poll(); err != nil {
		t.Fatal(err)
	}
	r, err := mZero.Poll()
	if err != nil || r.Percent != 0 || r.Value != "0" {
		t.Fatalf("expected 0 on zero delta, got r=%+v err=%v", r, err)
	}

	setReadFile(t, func(string) ([]byte, error) {
		return nil, errors.New("read failed")
	})
	mErr := &CPUMonitor{Key: "cpu.pct"}
	if _, err := mErr.Poll(); err == nil {
		t.Fatal("expected error")
	}
}
