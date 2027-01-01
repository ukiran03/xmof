package monitor

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"

	"github.com/ukiran03/xmof/internal/model"
	"github.com/ukiran03/xmof/internal/protocol"
)

// VolumeMonitor listens to PulseAudio/PipeWire sink events via `pactl subscribe`
// and emits volume readings whenever the default sink changes.
type VolumeMonitor struct {
	Key  string
	Sink string // e.g., "@DEFAULT_SINK@"
}

// Run emits the initial volume reading immediately, then blocks listening for
// `pactl subscribe` events until ctx is canceled.
func (m *VolumeMonitor) Run(
	ctx context.Context, cmds chan<- protocol.Command,
) {
	sink := m.Sink
	if sink == "" {
		sink = "@DEFAULT_SINK@"
	}

	emit := func() {
		if ctx.Err() != nil {
			return
		}

		reading, err := m.pollOnceCtx(ctx, sink)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("monitor volume: read error: %v", err)
			}
			return
		}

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

	// Seed the bar immediately on startup / reload.
	emit()
	if ctx.Err() != nil {
		return
	}

	cmd := exec.CommandContext(ctx, "pactl", "subscribe")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("monitor volume: stdout pipe error: %v", err)
		return
	}

	if err := cmd.Start(); err != nil {
		log.Printf("monitor volume: failed to start pactl subscribe: %v", err)
		return
	}
	defer func() {
		if err := cmd.Wait(); err != nil && ctx.Err() == nil {
			log.Printf(
				"monitor volume: pactl subscribe exited with error: %v",
				err,
			)
		}
	}()

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		// Lines look like: "Event 'change' on sink #42"
		if strings.Contains(line, "on sink") &&
			(strings.Contains(line, "'change'") ||
				strings.Contains(line, "'new'") ||
				strings.Contains(line, "'remove'")) {
			emit()
		}
	}

	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		log.Printf("monitor volume: pactl subscribe scan error: %v", err)
	}
}

func (m *VolumeMonitor) pollOnceCtx(
	ctx context.Context,
	sink string,
) (model.Reading, error) {
	volOut, err := exec.CommandContext(
		ctx, "pactl", "get-sink-volume", sink,
	).Output()
	if err != nil {
		return model.Reading{}, fmt.Errorf("get-sink-volume: %w", err)
	}
	muteOut, err := exec.CommandContext(
		ctx, "pactl", "get-sink-mute", sink,
	).Output()
	if err != nil {
		return model.Reading{}, fmt.Errorf("get-sink-mute: %w", err)
	}

	pct, err := parsePactlVolume(string(volOut))
	if err != nil {
		return model.Reading{}, err
	}

	state := "speaker"
	if strings.Contains(strings.ToLower(string(muteOut)), "yes") {
		state = "muted"
	} else {
		if sinkOut, err := exec.CommandContext(
			ctx, "pactl", "list", "sinks",
		).Output(); err == nil {
			state = detectAudioMode(string(sinkOut))
		}
	}

	return model.Reading{
		Key:        m.Key,
		Value:      strconv.Itoa(pct),
		Percent:    float64(pct),
		HasPercent: true,
		State:      state,
	}, nil
}

// detectAudioMode inspects `pactl list sinks` for the active port/device.
func detectAudioMode(out string) string {
	lower := strings.ToLower(out)
	for line := range strings.SplitSeq(lower, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "active port:") {
			switch {
			case strings.Contains(line, "headphone"),
				strings.Contains(line, "headset"):
				return "headphones"
			case strings.Contains(line, "speaker"):
				return "speaker"
			}
		}
		if strings.HasPrefix(line, "name:") &&
			strings.Contains(line, "bluez") {
			return "bluetooth"
		}
	}
	return "speaker"
}

// parsePactlVolume extracts the first percentage from output like:
// Volume: front-left: 22937 / 35% / -27.36 dB, front-right: 22937 / 35% /
//
//	-27.36 dB balance 0.00
func parsePactlVolume(out string) (int, error) {
	for field := range strings.FieldsSeq(out) {
		if before, ok := strings.CutSuffix(field, "%"); ok {
			num := before
			if v, err := strconv.Atoi(num); err == nil {
				return v, nil
			}
		}
	}
	return 0, fmt.Errorf("no percentage found in pactl output: %q", out)
}
