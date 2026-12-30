package heartbeat

import (
	"fmt"
	"testing"
	"time"
)

func TestOrderingAndConflict(t *testing.T) {
	start := time.Unix(1000, 0)
	var h history
	for _, step := range []struct {
		second        int
		instance      string
		seq, interval int64
		want          Outcome
	}{
		{0, "B", 1, 15, Fresh},
		{1, "A", 1, 15, Provisional}, // Delayed first delivery from the previous process.
		{2, "B", 2, 15, Fresh},
		{3, "A", 1, 15, Repeated},
		{4, "A", 2, 15, Conflict}, // B's progress canceled A's confirmation.
		{5, "A", 2, 15, Repeated},
		{46, "B", 3, 15, Fresh}, // B still reports after A's original window.
		{47, "C", 5, 15, Provisional},
		{48, "C", 4, 60, Repeated},
		{49, "C", 9, 15, Fresh}, // Gaps are allowed during confirmation.
		{50, "B", 3, 60, Repeated},
		{51, "B", 4, 60, Conflict},
		{93, "B", 5, 60, Conflict},
		{94, "B", 5, 60, Repeated}, // Exactly three C intervals. No automatic switch.
		{95, "B", 6, 15, Provisional},
		{96, "", 0, 60, Fresh},
		{97, "", 0, 60, Fresh},
		{98, "B", 6, 15, Repeated},
		{99, "B", 7, 15, Fresh}, // Automatic recovery after expiry.
		{100, "D", 1, 5, Provisional},
		{115, "D", 2, 5, Conflict}, // Confirmation expired while current was fresh.
		{144, "D", 3, 5, Provisional},
		{159, "D", 4, 5, Provisional}, // Expired evidence cannot confirm.
		{160, "D", 5, 5, Fresh},
		{161, "E", 1, 15, Provisional},
		{162, "F", 1, 15, Provisional},
		{163, "E", 2, 15, Fresh},
		{164, "F", 2, 15, Conflict},
	} {
		before := h
		now := start.Add(time.Duration(step.second) * time.Second)
		report := snapshot{instance: step.instance, sequence: step.seq, interval: step.interval}
		if got := h.record(report, now); got != step.want {
			t.Fatalf("second %d got %q want %q", step.second, got, step.want)
		}
		if step.want == Fresh {
			if h.latest != report || !h.lastContact.Equal(now) {
				t.Fatalf("fresh report not recorded at second %d", step.second)
			}
			if report.instance == "" && (h.runs != before.runs || h.currentUntil != before.currentUntil) {
				t.Fatal("legacy report changed current run")
			}
		} else if h.latest != before.latest || h.lastContact != before.lastContact || h.currentUntil != before.currentUntil || h.runs[0] != before.runs[0] {
			t.Fatalf("ignored report changed current state at second %d", step.second)
		}
	}
}

func TestBoundedRunRetention(t *testing.T) {
	var h history
	now := time.Unix(1000, 0)
	for i := 0; i < 9; i++ {
		report := snapshot{instance: fmt.Sprint(i), sequence: 1, interval: 15}
		if i > 0 {
			if h.record(report, now) != Provisional {
				t.Fatal("missing provisional run")
			}
			report.sequence++
		}
		if h.record(report, now) != Fresh {
			t.Fatal("failed to switch")
		}
	}
	if h.record(snapshot{instance: "1", sequence: 1, interval: 15}, now) != Repeated {
		t.Fatal("lost retained run")
	}
	if h.record(snapshot{instance: "0", sequence: 1, interval: 15}, now) != Provisional {
		t.Fatal("evicted run should need confirmation")
	}
}
