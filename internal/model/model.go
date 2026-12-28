package model

// Reading represents a single raw snapshot emitted by a monitor or CLI call.
type Reading struct {
	Key        string  // e.g., "bat", "vol", "cpu", "mem"
	Value      string  // display value, e.g., "65", "4.2G", "MUTED"
	Percent    float64 // 0..100 for threshold matching
	HasPercent bool    // distinguishes an explicit 0% from a non-numeric reading
	State      string  // e.g., "charging", "discharging", "muted", "unmuted", ""
}
