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

var readFile = os.ReadFile

type Poller interface {
	Poll() (model.Reading, error)
}

// Start launches a polling goroutine for evrey enabled syspoll module in cfg.
// It returns a wait function or stops automatically when ctx is canceled.
func Start(
	ctx context.Context,
	cfg config.Config,
	cmds chan<- protocol.Command,
) {
	var wg sync.WaitGroup

	for name, mCfg := range cfg.Modules {
		if mCfg.Enabled || mCfg.Driver != "syspoll" {
			continue
		}

		poller, ok := buildReader(name, mCfg)
		if !ok {
			log.Printf("monitor: unknown syspoll module %q, skipping", name)
			continue
		}

		interval := time.Duration(mCfg.IntervalMs) * time.Millisecond
		if interval <= 0 {
			interval = 2 * time.Second
		}

		wg.Add(1)
		go func(modName string, p Poller, every time.Duration) {
			defer wg.Done()
			runPoller(ctx, modName, p, every, cmds)
		}(name, poller, interval)
	}

	go func() {
		<-ctx.Done()
		wg.Wait()
	}()
}

// runPoller polls immediately on startup, then on every tick.
func runPoller(
	ctx context.Context,
	name string,
	p Poller,
	interval time.Duration,
	cmds chan<- protocol.Command,
) {
	emit := func() {
		reading, err := p.Poll()
		if err != nil {
			log.Printf("monitor %s: read error: %v", name, err)
			return
		}

		val := reading.Value
		if reading.State != "" {
			val = val + " " + reading.State
		}

		cmd := protocol.Command{
			Verb:  protocol.VerbSet,
			Key:   reading.Key,
			Value: val,
		}

		select {
		case cmds <- cmd:
		case <-ctx.Done():
		}
	}

	// Populate the bar immediately instead of waiting for the first tick.
	emit()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			emit()
		}
	}
}

// buildReader maps a [module.<name>] entry to its concrete Poller.
func buildReader(name string, cfg config.ModuleConfig) (Poller, bool) {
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
	default:
		return nil, false
	}
}
