package monitor

import "testing"

func setReadFile(t *testing.T, fn func(string) ([]byte, error)) {
	t.Helper()
	prev := readFile
	readFile = fn
	t.Cleanup(func() {
		readFile = prev
	})
}
