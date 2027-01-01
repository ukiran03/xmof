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
		targetSink := sink
		if targetSink == "@DEFAULT_SINK@" {
			if defOut, err := exec.CommandContext(
				ctx, "pactl", "get-default-sink",
			).Output(); err == nil {
				targetSink = strings.TrimSpace(string(defOut))
			}
		}

		if sinkOut, err := exec.CommandContext(
			ctx, "pactl", "list", "sinks",
		).Output(); err == nil {
			state = detectAudioMode(string(sinkOut), targetSink)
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

// detectAudioMode inspects only the sink block matching targetSink in
// `pactl list sinks` so idle Bluetooth or HDMI sinks don't interfere.
func detectAudioMode(out, targetSink string) string {
	target := strings.ToLower(strings.TrimSpace(targetSink))
	inTarget := false
	isBluez := false

	for line := range strings.SplitSeq(strings.ToLower(out), "\n") {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "sink #") {
			// If we already finished scanning the matching sink block, stop.
			if inTarget {
				break
			}
			isBluez = false
			continue
		}

		if strings.HasPrefix(trimmed, "name:") {
			name := strings.TrimSpace(strings.TrimPrefix(trimmed, "name:"))
			inTarget = target == "" || name == target
			if inTarget && strings.Contains(name, "bluez") {
				isBluez = true
			}
			continue
		}

		if !inTarget {
			continue
		}

		if isBluez {
			return "bluetooth"
		}

		if strings.HasPrefix(trimmed, "active port:") {
			switch {
			case strings.Contains(trimmed, "headphone"),
				strings.Contains(trimmed, "headset"):
				return "headphones"
			case strings.Contains(trimmed, "speaker"):
				return "speaker"
			}
		}
	}

	if isBluez {
		return "bluetooth"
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
