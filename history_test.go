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
		{0, "first", 5, 15, Fresh}, // A gap before the first observed attempt.
		{1, "first", 5, 60, Repeated},
		{2, "first", 4, 60, Repeated},
		{3, "first", 9, 60, Fresh},
		{4, "second", 1, 15, Fresh}, // Immediate restart.
		{5, "first", 9, 60, Superseded},
		{6, "first", 10, 60, Conflict},
		{7, "first", 10, 60, Superseded},
		{8, "", 0, 60, Fresh}, // Rolling back to legacy preserves watermarks.
		{9, "", 0, 60, Fresh},
		{10, "second", 1, 30, Repeated},
		{48, "first", 11, 15, Conflict},
		{49, "first", 12, 15, Superseded}, // Exactly three intervals from second's receipt.
		{50, "second", 4, 30, Fresh},
		{51, "first", 12, 60, Superseded},
		{52, "first", 13, 60, Conflict},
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
		if h.record(report, now) != Fresh {
			t.Fatal("new run ignored")
		}
	}
	if h.record(snapshot{instance: "1", sequence: 1, interval: 15}, now) != Superseded {
		t.Fatal("lost a retained run")
	}
	if h.record(snapshot{instance: "0", sequence: 1, interval: 15}, now) != Fresh {
		t.Fatal("oldest run was not evicted")
	}
}
