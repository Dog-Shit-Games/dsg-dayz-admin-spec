package heartbeat

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func optionalBody(t *testing.T, name string, seq int, edit func(fields)) string {
	t.Helper()
	f := object(fixture(t, name))
	f["sequence_number"] = seq
	if edit != nil {
		edit(f)
	}
	body, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestOptionalValidation(t *testing.T) {
	m := &Mock{}
	if status(t, m, string(fixture(t, "inventory"))) != 200 {
		t.Fatal("valid inventory rejected")
	}
	before := m.history
	localConfig := optionalBody(t, "heartbeat", 4, func(f fields) {
		f["capabilities"] = fields{"performance": true, "inventory": true, "shutdown": true}
	})
	if status(t, m, localConfig) != 400 || m.history != before {
		t.Fatal("local configuration accepted as wire capabilities")
	}
	reject := func(body string) {
		t.Helper()
		if status(t, m, body) != 400 || m.history != before {
			t.Errorf("invalid optional report accepted or changed state")
		}
	}
	for _, feature := range []string{"inventory", "shutdown"} {
		reject(optionalBody(t, feature, 3, func(f fields) { delete(f, "extensions") }))
		reject(optionalBody(t, feature, 3, func(f fields) { f["capabilities"] = []string{"reports_status"} }))
		reject(optionalBody(t, feature, 3, func(f fields) { f.child("extensions").child(feature)["extra"] = true }))
	}
	for _, invalid := range []any{false, nil, 1, "true", fields{}, []any{}} {
		reject(optionalBody(t, "shutdown", 3, func(f fields) { f.child("extensions").child("shutdown")["mission_finish"] = invalid }))
	}
	for _, rev := range []any{0, 4, "1", true, nil, json.Number("1.0"), json.Number("1e0")} {
		reject(optionalBody(t, "inventory", 3, func(f fields) { f.child("extensions").child("inventory")["revision"] = rev }))
	}
	reject(optionalBody(t, "inventory-reference", 3, nil))
	names := []string{}
	for i := 0; i < 33; i++ {
		names = append(names, fmt.Sprint(i))
	}
	for _, mods := range []any{nil, 1, "A", fields{}, []any{false}, []any{nil}, names, []string{"A", "A"}} {
		reject(optionalBody(t, "inventory", 3, func(f fields) { f.child("extensions").child("inventory")["mods"] = mods }))
	}
	for _, bad := range []string{"", "é", "/path", "C:\\path", "a/b", " a", "a ", "a\n", "_abc", strings.Repeat("x", 65)} {
		reject(optionalBody(t, "inventory", 3, func(f fields) { f.child("extensions").child("inventory")["mods"] = []string{bad} }))
	}
	names[0] = strings.Repeat("a", 64)
	if status(t, m, optionalBody(t, "inventory", 4, func(f fields) { f.child("extensions").child("inventory")["mods"] = names[:32] })) != 200 {
		t.Fatal("valid maximum list rejected")
	}
}

func TestOptionalCapabilitiesAndContact(t *testing.T) {
	for flags := 0; flags < 8; flags++ {
		inventory, shutdown, performance := flags&1 != 0, flags&2 != 0, flags&4 != 0
		combined := optionalBody(t, "heartbeat", 5, func(f fields) {
			caps := []string{"reports_status"}
			ext := fields{}
			if inventory {
				caps = append(caps, "reports_inventory")
				ext["inventory"] = fields{"revision": 5, "mods": []string{}}
			}
			if shutdown {
				caps = append(caps, "reports_shutdown")
				ext["shutdown"] = fields{"mission_finish": true}
			}
			if performance {
				caps = append(caps, "reports_performance")
				ext["performance"] = fields{"server_fps": 0}
			}
			f["capabilities"] = caps
			if len(ext) != 0 {
				f["extensions"] = ext
			}
		})
		m := &Mock{}
		if status(t, m, combined) != 200 {
			t.Fatalf("combined report rejected for flags %d", flags)
		}
		h := m.history
		s := h.latest
		if s.missionFinish != shutdown || (s.mods != nil) != inventory || (s.inventoryRevision != 0) != inventory ||
			s.hasPerformance != performance || h.currentUntil != h.lastContact.Add(window(s.interval)) {
			t.Fatalf("reported capabilities or expiry mismatch for flags %d", flags)
		}
		if status(t, m, combined) != 200 || status(t, m, string(fixture(t, "inventory"))) != 200 || m.history != h {
			t.Fatal("stale report changed contact")
		}
		m.NextStatus = func() int { return 503 }
		if status(t, m, optionalBody(t, "heartbeat", 6, nil)) != 503 || m.history != h {
			t.Fatal("failed report changed state")
		}
		m.NextStatus = nil
		if status(t, m, optionalBody(t, "heartbeat", 6, nil)) != 200 || m.history.latest.missionFinish || m.history.latest.mods != nil || m.history.latest.hasPerformance {
			t.Fatal("fresh omission failed to clear optional fields")
		}
		if status(t, m, combined) != 200 || m.history.latest.missionFinish {
			t.Fatal("late finish replaced status")
		}
	}
}

func TestInventoryRepair(t *testing.T) {
	m := &Mock{}
	post := func(seq, revision int, mods []string, want string) {
		t.Helper()
		body := optionalBody(t, "inventory-reference", seq, func(f fields) {
			inv := f.child("extensions").child("inventory")
			inv["revision"] = revision
			if mods != nil {
				inv["mods"] = mods
			}
		})
		if status(t, m, body) != 200 || m.history.latest.sequence != int64(seq) {
			t.Fatal("baseline failed")
		}
		got := "unknown"
		if list := m.history.latest.mods; list != nil {
			got = list[0]
		}
		if got != want {
			t.Fatalf("sequence %d got %q want %q", seq, got, want)
		}
	}
	post(1, 1, []string{"A"}, "A")
	post(2, 1, nil, "A")
	post(4, 3, nil, "unknown")
	post(5, 3, []string{}, "")
	post(6, 3, nil, "")
	post(7, 3, []string{"B"}, "unknown")
	post(8, 3, nil, "unknown")
	post(9, 9, []string{"C"}, "C")
	post(10, 3, []string{"A"}, "unknown")
	post(11, 11, []string{"D"}, "D")
	post(15, 11, nil, "D")
	post(16, 12, []string{"E"}, "unknown")
	// Sequence 17 was lost. A reference to the unseen list cannot repair it.
	post(18, 17, nil, "unknown")
	post(20, 17, []string{"F"}, "F")
	if status(t, m, string(fixture(t, "legacy/heartbeat"))) != 200 || m.history.latest.mods != nil {
		t.Fatal("legacy snapshot failed to clear cache")
	}
	post(21, 17, nil, "unknown")
}

func TestInventorySwitch(t *testing.T) {
	m := &Mock{}
	if status(t, m, string(fixture(t, "inventory"))) != 200 {
		t.Fatal("initial report rejected")
	}
	last := m.history.latest
	other := func(name string, seq int) string {
		return optionalBody(t, name, seq, func(f fields) {
			f["instance_id"] = "33333333-3333-4333-8333-333333333333"
		})
	}
	if status(t, m, other("inventory", 3)) != 200 || m.history.latest != last {
		t.Fatal("provisional report changed state")
	}
	if status(t, m, other("inventory-reference", 4)) != 200 || m.history.latest.mods != nil {
		t.Fatal("reference reused a provisional or displaced list")
	}
	if status(t, m, other("inventory", 5)) != 200 || m.history.latest.mods == nil {
		t.Fatal("refresh did not repair missed full")
	}
	last = m.history.latest
	if status(t, m, optionalBody(t, "shutdown", 6, nil)) != 200 || m.history.latest != last {
		t.Fatal("conflicting finish changed current run")
	}
}
