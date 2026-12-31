package heartbeat

import "time"

// Outcome is a local diagnostic. It never changes the HTTP acknowledgment.
type Outcome string

const (
	Fresh       Outcome = "snapshot updated"
	Repeated    Outcome = "stale or repeated sequence ignored"
	Provisional Outcome = "waiting for a higher sequence from this run"
	Conflict    Outcome = "other run ignored, possible shared profile"
)

type watermark struct {
	instance     string
	sequence     int64
	confirmUntil time.Time
}

// This mock serves one credential pair. Keep the current run at index zero,
// followed by up to seven other runs in order of insertion or displacement.
type history struct {
	latest       snapshot
	lastContact  time.Time
	runs         [8]watermark
	currentUntil time.Time
}

func window(interval int64) time.Duration {
	return time.Duration(3*interval) * time.Second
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
		if index >= 0 && s.sequence <= h.runs[index].sequence {
			return Repeated
		}
		mark := watermark{instance: s.instance, sequence: s.sequence}
		switch {
		case h.runs[0].instance == "" || index == 0:
			// The first structured run and current advances need no confirmation.
		case index < 0:
			copy(h.runs[2:], h.runs[1:])
			mark.confirmUntil = now.Add(window(s.interval))
			h.runs[1] = mark
			return Provisional
		case now.Before(h.runs[index].confirmUntil):
			// Only the confirming report can replace the snapshot.
			copy(h.runs[1:index+1], h.runs[:index])
		case now.Before(h.currentUntil):
			h.runs[index] = mark
			return Conflict
		default:
			mark.confirmUntil = now.Add(window(s.interval))
			h.runs[index] = mark
			return Provisional
		}
		h.runs[0] = mark
		h.currentUntil = now.Add(window(s.interval))
		// No evidence accumulated before this advance can confirm a switch.
		for i := range h.runs {
			h.runs[i].confirmUntil = time.Time{}
		}
	}
	s.resolveInventory(h.latest)
	// A legacy request updates the displayed snapshot and contact without
	// altering the independent ordering and freshness of the current run.
	h.latest, h.lastContact = s, now
	return Fresh
}

// Resolve only against the latest accepted snapshot for this run. A cleared
// cache can be repaired by a full refresh even after receiver re-enrollment.
func (s *snapshot) resolveInventory(last snapshot) {
	if s.inventoryRevision == 0 || s.instance != last.instance || last.inventoryRevision == 0 {
		return
	}
	if s.inventoryRevision > last.sequence {
		return // New full list or a reference whose full list was missed.
	}
	// A different revision cannot claim to have started at or before a report
	// that still advertised the previous one. Preserve status on conflicts.
	if s.inventoryRevision != last.inventoryRevision || last.inventoryConflict ||
		(s.mods != nil && last.mods != nil && *s.mods != *last.mods) {
		s.inventoryConflict, s.mods = true, nil
		return
	}
	if s.mods == nil {
		s.mods = last.mods
	}
}
