package heartbeat

import "time"

// Outcome is a local diagnostic. It never changes the HTTP acknowledgment.
type Outcome string

const (
	Fresh      Outcome = "snapshot updated"
	Repeated   Outcome = "stale or repeated sequence ignored"
	Superseded Outcome = "superseded run ignored"
	Conflict   Outcome = "superseded run ignored, possible shared profile"
)

type watermark struct {
	instance string
	sequence int64
}

// This mock serves one credential pair. Keep the current run at index zero,
// followed by up to seven previous runs in order of replacement.
type history struct {
	latest       snapshot
	lastContact  time.Time
	runs         [8]watermark
	currentUntil time.Time
}

func (h *history) record(s snapshot, now time.Time) Outcome {
	if s.instance != "" {
		index := -1
		for i, r := range h.runs {
			if r.instance == s.instance {
				index = i
				break
			}
		}
		switch {
		case index < 0:
			copy(h.runs[1:], h.runs[:len(h.runs)-1])
		case index > 0:
			// Advance only the retired watermark. A retry of this same
			// sequence must not signal a new conflict.
			if s.sequence > h.runs[index].sequence {
				h.runs[index].sequence = s.sequence
				if now.Before(h.currentUntil) {
					return Conflict
				}
			}
			return Superseded
		case s.sequence <= h.runs[0].sequence:
			return Repeated
		}
		h.runs[0] = watermark{s.instance, s.sequence}
		h.currentUntil = now.Add(time.Duration(3*s.interval) * time.Second)
	}
	// A legacy request updates the displayed snapshot and contact without
	// altering the independent ordering and freshness of the current run.
	h.latest, h.lastContact = s, now
	return Fresh
}
