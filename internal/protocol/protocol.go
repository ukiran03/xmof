package protocol

import (
	"fmt"
	"strings"
)

const MaxLineLen = 8192

// Verb represents a protocol command verb.
type Verb string

const (
	VerbSet    Verb = "SET"
	VerbUnset  Verb = "UNSET"
	VerbGet    Verb = "GET"
	VerbGetAll Verb = "GETALL"
	VerbReload Verb = "RELOAD"
	VerbPing   Verb = "PING"
)

// Error codes returned in "ERR <CODE> <message>" lines.
const (
	ErrBadReq     = "BAD_REQ"
	ErrBadKey     = "BAD_KEY"
	ErrNotFound   = "NOT_FOUND"
	ErrTooLarge   = "TOO_LARGE"
	ErrReloadFail = "RELOAD_FAIL"
)

// Command is a parsed wire command ready to be sent to the state owner
// goroutine.
type Command struct {
	Verb  Verb
	Key   string
	Value string
	// Reply is attached by the socket handler when it needs a response back.
	// The parser leaves this nil.
	Reply chan Response
}

// Response represents a daemon reply to be serialized back over the socket.
type Response struct {
	OK      bool
	ErrCode string
	Message string            // payload for OK, or reason for ERR
	Entries map[string]string // populated only for GETALL
}

// Format turns a Response into its wire-protocol bytes (always
// newline-terminated).
func (r Response) Format() string {
	if !r.OK {
		return fmt.Sprintf("ERR %s %s\n", r.ErrCode, r.Message)
	}

	if r.Entries != nil {
		var b strings.Builder
		b.WriteString("OK\n")
		for k, v := range r.Entries {
			b.WriteString(k)
			b.WriteByte(' ')
			b.WriteString(v)
			b.WriteByte('\n')
		}
		b.WriteString("END\n")
		return b.String()
	}

	if r.Message != "" {
		return "OK " + r.Message + "\n"
	}
	return "OK\n"
}

// ParseCommand parses a single line (without trailing \r\n) into a Command.
// On failure:
// It returns an error code and message ready for Response{OK: false, ...}.
func ParseCommand(line string) (Command, Response) {
	if len(line) > MaxLineLen {
		return Command{}, Response{
			ErrCode: ErrTooLarge,
			Message: "line exceeds max length",
		}
	}

	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return Command{}, Response{
			ErrCode: ErrBadReq,
			Message: "empty command",
		}
	}

	verbStr, rest, _ := strings.Cut(line, " ")
	verb := Verb(strings.ToUpper(verbStr))

	switch verb {
	case VerbSet:
		key, val, hasVal := strings.Cut(rest, " ")
		if !isValidKey(key) {
			return Command{}, Response{
				ErrCode: ErrBadKey,
				Message: "invalid or missing key",
			}
		}
		if !hasVal {
			return Command{}, Response{
				ErrCode: ErrBadReq,
				Message: "SET requires a value",
			}
		}
		if strings.ContainsRune(val, '\n') {
			return Command{}, Response{
				ErrCode: ErrBadReq,
				Message: "value must be single-line",
			}
		}
		return Command{Verb: verb, Key: key, Value: val}, Response{OK: true}

	case VerbUnset, VerbGet:
		if !isValidKey(rest) {
			return Command{}, Response{
				ErrCode: ErrBadKey,
				Message: "invalid or missing key",
			}
		}
		return Command{Verb: verb, Key: rest}, Response{OK: true}

	case VerbGetAll, VerbReload, VerbPing:
		if rest != "" {
			return Command{}, Response{
				ErrCode: ErrBadReq,
				Message: fmt.Sprintf("%s takes no arguments", verb),
			}
		}
		return Command{Verb: verb}, Response{OK: true}

	default:
		return Command{}, Response{
			ErrCode: ErrBadReq,
			Message: "unknown command: " + verbStr,
		}
	}
}

// isValidKey enforces [a-zA-Z0-9_-]+ without allocating or compiling a regex.
func isValidKey(k string) bool {
	if k == "" {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		isAlphaNum := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9')
		if !isAlphaNum && c != '_' && c != '-' {
			return false
		}
	}
	return true
}
