package sink

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/ukiran03/xmof/internal/config"
	"golang.org/x/sys/unix"
)

// Manager owns all active FIFO sink writers and fans out rendered lines.
type Manager struct {
	sinks []*pipeSink
}

type pipeSink struct {
	name string
	path string
	ch   chan string
}

// NewManager ensures every configured FIFO exists and prepares a sink per
// pipe.
func NewManager(pipes []config.PipeConfig) (*Manager, error) {
	m := &Manager{
		sinks: make([]*pipeSink, 0, len(pipes)),
	}

	for _, p := range pipes {
		if err := ensureFIFO(p.Path); err != nil {
			return nil, fmt.Errorf("sink %q (%s): %w", p.Name, p.Path, err)
		}
		m.sinks = append(m.sinks, &pipeSink{
			name: p.Name,
			path: p.Path,
			ch:   make(chan string, 1), // size-1 buffer for latest-frame-wins
		})
	}
	return m, nil
}

// Start launches one writer goroutine per configured pipe.
// All goroutines exit cleanly when ctx is canceled.
func (m *Manager) Start(ctx context.Context) {
	for _, s := range m.sinks {
		go s.run(ctx) // one sink writer goroutine per pipe
	}
}

// Broadcast pushes the latest rendered line to all sinks without blocking.
// If a sink already has a stale frame waiting, it is evicted and replaced.
func (m *Manager) Broadcast(line string) {
	for _, s := range m.sinks {
		select {
		case s.ch <- line:
		default:
			// Drop stale frame, then push the newest one.
			select {
			case <-s.ch:
			default:
			}
			select {
			case s.ch <- line:
			default:
			}
		}
	}
}

func (s *pipeSink) run(ctx context.Context) {
	fd := -1
	closeFD := func() {
		if fd >= 0 {
			_ = unix.Close(fd)
			fd = -1
		}
	}
	defer closeFD()

	for {
		select {
		case <-ctx.Done():
			return

		case line := <-s.ch:
			if fd < 0 {
				var err error
				fd, err = unix.Open(
					s.path,
					unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC,
					0,
				)
				if err != nil {
					// No reader attached yet - normal state, drop the frame.
					if errors.Is(err, unix.ENXIO) {
						continue
					}
					log.Printf("sink %q open %s: %v", s.name, s.path, err)
					continue
				}
			}

			_, err := unix.Write(fd, []byte(line))
			if err == nil {
				continue
			}

			switch {
			case errors.Is(err, unix.EPIPE):
				// Reader closed or restarted; close fd so next update reopens
				// cleanly.
				closeFD()
			case errors.Is(err, unix.EAGAIN), errors.Is(err, unix.EWOULDBLOCK):
			// Reader stalled and pipe buffer is full; drop frame.
			default:
				log.Printf("sink %q write %s: %v", s.name, s.path, err)
				closeFD()
			}
		}
	}
}

// ensureFIFO creates the parent directory and FIFO if it doesn't exist.
func ensureFIFO(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	fi, err := os.Stat(path)
	if err == nil {
		if fi.Mode()&os.ModeNamedPipe == 0 {
			return fmt.Errorf("path exists and is not a FIFO")
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return unix.Mkfifo(path, 0o600)
}

// TODO: use slog.Logger
// [[file:~/Git/cghackthn/assurelab/internal/logger/logger.go::func NewLogger()
// *slog.Logger {]]
