package state

import (
	"context"
	"maps"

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

// Run starts the single-owner actor loop. It blocks until ctx is canceled.
func (s *Store) Run(ctx context.Context) {
	data := make(
		map[string]string,
	) // NOTE: enforcing ownership at compile/scope time.

	for {
		select {
		case <-ctx.Done():
			return

		case cmd := <-s.Cmds:
			resp := handleCommand(data, cmd)
			if cmd.Reply != nil {
				cmd.Reply <- resp
			}
		}
	}
}

func handleCommand(
	data map[string]string,
	cmd protocol.Command,
) protocol.Response {
	switch cmd.Verb {
	case protocol.VerbSet:
		data[cmd.Key] = cmd.Value
		// TODO: mark dirty = true and kick the debounce timer here
		return protocol.Response{OK: true}

	case protocol.VerbUnset:
		delete(data, cmd.Key)
		// TODO: mark dirty = true here too,
		return protocol.Response{OK: true}

	case protocol.VerbGet:
		val, ok := data[cmd.Key]
		if !ok {
			return protocol.Response{
				OK:      false,
				ErrCode: protocol.ErrNotFound,
				Message: "key not found: " + cmd.Key,
			}
		}
		return protocol.Response{OK: true, Message: val}

	case protocol.VerbGetAll:
		// Clone the map so handleConn never races with the owner loop.
		return protocol.Response{
			OK:      true,
			Entries: maps.Clone(data),
		}

	case protocol.VerbPing:
		return protocol.Response{OK: true, Message: "PONG"}

	case protocol.VerbReload:
		// TODO: config hot-reload
		return protocol.Response{OK: true}

	default:
		return protocol.Response{
			OK:      false,
			ErrCode: protocol.ErrBadReq,
			Message: "unsupported command",
		}
	}
}
