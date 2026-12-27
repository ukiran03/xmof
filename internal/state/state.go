package state

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/ukiran03/xmof/internal/config"
	"github.com/ukiran03/xmof/internal/protocol"
)

// Store owns the module state map exclusively inside a single goroutine.
// All reads & writes are serialized through the Cmds channel.
type Store struct {
	Cmds chan protocol.Command
}

// New returns a Store with a buffered command channel.
func New(bufferSize int) *Store {
	if bufferSize <= 0 {
		bufferSize = 64
	}
	return &Store{
		Cmds: make(chan protocol.Command, bufferSize),
	}
}

// Run starts the single-owner actor loop with debounced rendering.
// It blocks until ctx is canceled.
func (s *Store) Run(
	ctx context.Context,
	cfg config.Config,
	onRender func(line string),
	onReload func() (config.Config, error),
) {
	data := make(
		map[string]string,
	) // NOTE: enforcing ownership at compile/scope time.

	timer := time.NewTimer(0) // a nil initially
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	var timerC <-chan time.Time
	dirty := false

	scheduleRender := func() {
		if !dirty {
			dirty = true
			timer.Reset(cfg.DebounceDuration())
			timerC = timer.C
		}
	}

	for {
		select {
		case <-ctx.Done():
			return

		case <-timerC:
			timerC = nil
			dirty = false
			if onRender != nil {
				onRender(renderLine(data, cfg.Layout))
			}

		case cmd := <-s.Cmds:
			if cmd.Verb == protocol.VerbReload {
				if onReload == nil {
					if cmd.Reply != nil {
						cmd.Reply <- protocol.Response{
							OK:      false,
							ErrCode: protocol.ErrReloadFail,
							Message: "reload handler not configured",
						}
					}
					continue
				}

				newCfg, err := onReload()
				if err != nil {
					if cmd.Reply != nil {
						cmd.Reply <- protocol.Response{
							OK:      false,
							ErrCode: protocol.ErrReloadFail,
							Message: err.Error(),
						}
					}
					continue
				}

				cfg = newCfg
				scheduleRender()
				if cmd.Reply != nil {
					cmd.Reply <- protocol.Response{OK: true}
				}
				continue
			}

			resp, changed := handleCommand(data, cmd)
			if changed {
				scheduleRender()
			}
			if cmd.Reply != nil {
				cmd.Reply <- resp
			}
		}
	}
}

func handleCommand(
	data map[string]string,
	cmd protocol.Command,
) (protocol.Response, bool) {
	switch cmd.Verb {
	case protocol.VerbSet:
		if prev, exists := data[cmd.Key]; exists && prev == cmd.Value {
			return protocol.Response{OK: true}, false // skip redundant render
		}
		data[cmd.Key] = cmd.Value
		return protocol.Response{OK: true}, true

	case protocol.VerbUnset:
		if _, exists := data[cmd.Key]; !exists {
			return protocol.Response{OK: true}, false
		}
		delete(data, cmd.Key)
		return protocol.Response{OK: true}, true

	case protocol.VerbGet:
		val, ok := data[cmd.Key]
		if !ok {
			return protocol.Response{
				OK:      false,
				ErrCode: protocol.ErrNotFound,
				Message: "key not found: " + cmd.Key,
			}, false
		}
		return protocol.Response{OK: true, Message: val}, false

	case protocol.VerbGetAll:
		// Clone the map so handleConn never races with the owner loop.
		return protocol.Response{
			OK:      true,
			Entries: maps.Clone(data),
		}, false

	case protocol.VerbPing:
		return protocol.Response{OK: true, Message: "PONG"}, false

	case protocol.VerbReload:
		// TODO: wire config hot-reload here, later
		return protocol.Response{OK: true}, false

	default:
		return protocol.Response{
			OK:      false,
			ErrCode: protocol.ErrBadReq,
			Message: "unsupported command",
		}, false
	}
}

// renderLine joins present, non-empty module key-value pairs in the configured
// layout order.
// TODO: this is going to be modified respective to each module, later
func renderLine(data map[string]string, layout config.LayoutConfig) string {
	var parts []string
	for _, key := range layout.Order {
		if val, ok := data[key]; ok && val != "" {
			parts = append(parts, fmt.Sprintf("%s: %s", key, val))
		}
	}
	return strings.Join(parts, layout.Separator) + "\n"
}
