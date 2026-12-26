package match

// Motion supplements timed replays without participating in possession or skill decisions.
type Motion struct {
	Version  int             `json:"version"`
	Segments []MotionSegment `json:"segments,omitempty"`
	Attempts []MotionAttempt `json:"attempts,omitempty"`
}

// A role holds on [StartMS, EndMS). Points are [ms, x, y] in event coordinates
// and may include the closing position for interpolation.
type MotionSegment struct {
	Actor   int      `json:"actor"`
	Role    string   `json:"role"`
	Target  *int     `json:"target,omitempty"`
	StartMS int      `json:"start_ms"`
	EndMS   int      `json:"end_ms"`
	Points  [][3]int `json:"points,omitempty"`
}

// EventIndex is zero-based in Report.Events, not a timestamp. A late run may have no event.
type MotionAttempt struct {
	Actor      int    `json:"actor"`
	MS         int    `json:"ms"`
	Kind       string `json:"kind"`
	EventIndex *int   `json:"event_index,omitempty"`
}
