// Package monitor implements built-in status monitors (CPU, memory, battery)
// that read directly from /proc and /sys and emit SET commands to the Store.
package monitor

import (
	"context"
	"log"
	"os"
	"sync"
	"time"

	"github.com/ukiran03/xmof/internal/config"
	"github.com/ukiran03/xmof/internal/model"
	"github.com/ukiran03/xmof/internal/protocol"
)

// readFile is indirection for os.ReadFile so unit tests can inject fake /proc
// and /sys payloads without touching the filesystem.
var readFile = os.ReadFile

// Poller is implemented by syspoll monitors that sample a single metric on
// demand.
type Poller interface {
	Poll() (model.Reading, error)
}

// Runner is implemented by event-driven monitors that block until ctx is
// canceled.
type Runner interface {
	Run(ctx context.Context, cmds chan<- protocol.Command)
}

// Manager owns the lifecycle of all active syspoll monitor goroutines.  All
// cancellation and waitgroup coordination happens inside Run, so no mutex is
// required.
type Manager struct {
	cmds     chan<- protocol.Command
	reloadCh chan config.Config
}

// NewManager returns a Manager that forwards monitor readings into cmds.
func NewManager(cmds chan<- protocol.Command) *Manager {
	return &Manager{
		cmds:     cmds,
		reloadCh: make(chan config.Config, 1),
	}
}

// Reload requests a monitor restart with cfg without blocking the caller.
// Because reloadCh has buffer size 1, rapid reloads (e.g., repeated SIGHUPs)
// drop the stale queued config and coalesce to the latest one.
func (m *Manager) Reload(cfg config.Config) {
	select {
	case m.reloadCh <- cfg:
	default:
		// Replace the queued config with newest one.
		select {
		case <-m.reloadCh:
		default:
		}
		m.reloadCh <- cfg
	}
}

// Run starts pollers for initial and then loops until ctx is canceled.
// On each reload request, it cancels the current generation of pollers, waits
// for them to exit so keys never overlap, and spawns the new set.
func (m *Manager) Run(ctx context.Context, initial config.Config) {
	var (
		childCancel context.CancelFunc
		wg          sync.WaitGroup
	)

	stopCurrent := func() {
		if childCancel != nil {
			childCancel()
			wg.Wait()
			childCancel = nil
		}
	}

	startNew := func(cfg config.Config) {
		childCtx, cancel := context.WithCancel(ctx)
		childCancel = cancel

		for name, mCfg := range cfg.Modules {
			if !mCfg.Enabled {
				continue
			}

			switch mCfg.Driver {
			case "syspoll":
				poller, ok := buildPoller(name, mCfg)
				if !ok {
					log.Printf(
						"monitor: unknown syspoll module %q, skipping",
						name,
					)
					continue
				}
				interval := time.Duration(mCfg.IntervalMs) * time.Millisecond
				if interval <= 0 {
					interval = 2 * time.Second
				}

				wg.Add(1)
				go func(modName string, p Poller, every time.Duration) {
					defer wg.Done()
					runPoller(childCtx, modName, p, every, m.cmds)
				}(name, poller, interval)

			case "event":
				if runner, ok := buildRunner(name, mCfg); ok {
					wg.Add(1)
					go func(r Runner) {
						defer wg.Done()
						r.Run(childCtx, m.cmds)
					}(runner)
				}

			case "external":
				// If a built-in poller exists for this external module
				// (e.g. brightness), seed it once on startup/reload without
				// starting a goroutine.
				if poller, ok := buildPoller(name, mCfg); ok {
					emitOnce(childCtx, name, poller, m.cmds)
				}
			}
		}
	}

	// Initial startup.
	startNew(initial)
	defer stopCurrent()

	for {
		select {
		case <-ctx.Done():
			return
		case newCfg := <-m.reloadCh:
			stopCurrent()
			startNew(newCfg)
		}
	}
}

// runPoller samples p immediately on startup, then once every interval until
// ctx is canceled. Read errors are logged and skipped without stopping the loop.
func runPoller(
	ctx context.Context,
	name string,
	p Poller,
	interval time.Duration,
	cmds chan<- protocol.Command,
) {
	// Populate the bar immediately instead of waiting for the first tick.
	emitOnce(ctx, name, p, cmds)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			emitOnce(ctx, name, p, cmds)
		}
	}
}

// emitOnce polls p once and sends the reading into cmds.
func emitOnce(
	ctx context.Context,
	name string,
	p Poller,
	cmds chan<- protocol.Command,
) {
	reading, err := p.Poll()
	if err != nil {
		log.Printf("monitor %s: read error: %v", name, err)
		return
	}

	// Encode optional state after the value so Store's parseReading
	// reconstructs Value, Percent, and State cleanly.
	val := reading.Value
	if reading.State != "" {
		val = val + " " + reading.State
	}

	select {
	case cmds <- protocol.Command{
		Verb:  protocol.VerbSet,
		Key:   reading.Key,
		Value: val,
	}:
	case <-ctx.Done():
	}
}

// buildPoller maps a [module.<name>] config block to its concrete Poller.
// It returns false for unrecognized module names so callers can log and skip.
func buildPoller(name string, cfg config.ModuleConfig) (Poller, bool) {
	key := cfg.Key
	if key == "" {
		key = name
	}

	switch name {
	case "cpu":
		return &CPUMonitor{Key: key}, true
	case "memory", "mem":
		return &MemMonitor{Key: key}, true
	case "battery", "bat":
		return &BatMonitor{Key: key, Device: cfg.Device}, true
	case "brightness":
		return &BrightnessMonitor{Key: key, Device: cfg.Device}, true
	default:
		return nil, false
	}
}

func buildRunner(name string, cfg config.ModuleConfig) (Runner, bool) {
	key := cfg.Key
	if key == "" {
		key = name
	}

	switch name {
	case "volume", "vol":
		return &VolumeMonitor{Key: key, Sink: cfg.Sink}, true
	default:
		return nil, false
	}
}
