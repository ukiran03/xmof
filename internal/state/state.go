package state

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/ukiran03/xmof/internal/config"
	"github.com/ukiran03/xmof/internal/model"
	"github.com/ukiran03/xmof/internal/protocol"
	"github.com/ukiran03/xmof/internal/render"
	"github.com/ukiran03/xmof/internal/theme"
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
	thm theme.Theme,
	onRender func(line string),
	onReload func() (config.Config, theme.Theme, error),
) {
	data := make(
		map[string]model.Reading,
	) // NOTE: enforcing ownership at compile/scope time.

	timer := time.NewTimer(0)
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
				onRender(renderLine(data, cfg, thm))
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

				newCfg, newThm, err := onReload()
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
				thm = newThm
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
	data map[string]model.Reading,
	cmd protocol.Command,
) (protocol.Response, bool) {
	switch cmd.Verb {
	case protocol.VerbSet:
		r := parseReading(cmd.Key, cmd.Value)
		if prev, exists := data[cmd.Key]; exists && prev == r {
			return protocol.Response{OK: true}, false // skip redundant render
		}

		data[cmd.Key] = r
		return protocol.Response{OK: true}, true

	case protocol.VerbUnset:
		if _, exists := data[cmd.Key]; !exists {
			return protocol.Response{OK: true}, false
		}
		delete(data, cmd.Key)
		return protocol.Response{OK: true}, true

	case protocol.VerbGet:
		r, ok := data[cmd.Key]
		if !ok {
			return protocol.Response{
				OK:      false,
				ErrCode: protocol.ErrNotFound,
				Message: "key not found: " + cmd.Key,
			}, false
		}
		return protocol.Response{OK: true, Message: r.Value}, false

	case protocol.VerbGetAll:
		entries := make(map[string]string, len(data))
		for k, r := range data {
			if r.State != "" {
				entries[k] = r.Value + " " + r.State
			} else {
				entries[k] = r.Value
			}
		}
		return protocol.Response{OK: true, Entries: entries}, false

	case protocol.VerbPing:
		return protocol.Response{OK: true, Message: "PONG"}, false

	default:
		return protocol.Response{
			OK:      false,
			ErrCode: protocol.ErrBadReq,
			Message: "unsupported command",
		}, false
	}
}

func parseReading(key, raw string) model.Reading {
	first, rest, hasRest := strings.Cut(strings.TrimSpace(raw), " ")
	// Strip trailing '%' if a caller sends "85%" instead of "85"
	numStr := strings.TrimSuffix(first, "%")

	if pct, err := strconv.ParseFloat(numStr, 64); err == nil {
		r := model.Reading{
			Key:        key,
			Value:      numStr,
			Percent:    pct,
			HasPercent: true,
		}
		if hasRest {
			r.State = strings.TrimSpace(rest)
		}
		return r
	}
	return model.Reading{Key: key, Value: raw}
}

func renderLine(
	data map[string]model.Reading,
	cfg config.Config,
	thm theme.Theme,
) string {
	byKey := make(map[string]config.ModuleConfig, len(cfg.Modules))
	for name, m := range cfg.Modules {
		k := m.Key
		if k == "" {
			k = name
		}
		byKey[k] = m
	}

	var parts []string
	for _, key := range cfg.Layout.Order {
		mCfg, hasCfg := byKey[key]

		// Static modules (like separators) always render from config.toml
		// without needing an entry in `data`.
		if hasCfg && mCfg.Driver == "static" {
			parts = append(
				parts,
				render.Format(model.Reading{Key: key}, mCfg, thm),
			)
			continue
		}

		r, ok := data[key]
		if !ok || r.Value == "" {
			continue
		}
		if hasCfg {
			parts = append(parts, render.Format(r, mCfg, thm))
		} else {
			parts = append(parts, r.Value)
		}
	}

	return strings.Join(parts, cfg.Layout.Separator) + "\n"
}
