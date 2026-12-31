package heartbeat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func status(t *testing.T, receiver http.Handler, body string) int {
	t.Helper()
	r := httptest.NewRequest("POST", Path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	w := httptest.NewRecorder()
	receiver.ServeHTTP(w, r)
	if w.Code == http.StatusOK {
		if w.Header().Get("Content-Type") != "application/json" || w.Body.String() != "{}" {
			t.Fatal("expected application/json with an empty object")
		}
	} else if w.Body.Len() != 0 {
		t.Fatal("expected an empty error response")
	}
	return w.Code
}

func TestFaultRecovery(t *testing.T) {
	statuses := []int{429, 503, 200}
	receiver := Receiver(func() int {
		code := statuses[0]
		statuses = statuses[1:]
		return code
	})
	for _, want := range []int{429, 503, 200} {
		if got := status(t, receiver, string(fixture(t, "bad-key"))); got != 401 {
			t.Fatalf("bad credentials returned %d", got)
		}
		if got := status(t, receiver, string(fixture(t, "heartbeat"))); got != want {
			t.Fatalf("got %d, want %d", got, want)
		}
	}
}

func TestReceiver(t *testing.T) {
	good := string(fixture(t, "heartbeat"))
	receiver := Receiver(nil)
	for _, tc := range []struct {
		name, from, to string
		want           int
	}{
		{"unknown", "{", `{"command":true,`, 400},
		{"duplicate", "{", `{"sequence_number":8,`, 400},
		{"duplicate auth", `"client_id":`, `"api_key":"duplicate","client_id":`, 400},
		{"case", "version", "Version", 400},
		{"bad UUID", MockID, "invalid", 400},
		{"other UUID", MockID, "21111111-1111-4111-8111-111111111111", 401},
		{"empty key", MockKey, "", 400},
		{"key whitespace", MockKey, "a b", 400},
		{"long key", MockKey, strings.Repeat("a", 257), 400},
		{"blank label", "chernarusplus", "  ", 400},
		{"control character", "chernarusplus", `map\n`, 400},
		{"unicode limit", "chernarusplus", strings.Repeat("é", 64), 200},
		{"oversize label", "chernarusplus", strings.Repeat("a", 65), 400},
		{"invalid utf8", "chernarusplus", string([]byte{0xff}), 400},
		{"null value", `"player_count": 12`, `"player_count": null`, 400},
		{"empty server", `"player_count": 12`, `"player_count": 0`, 200},
		{"over capacity", `"player_count": 12`, `"player_count": 61`, 400},
		{"decimal", "3821", "3.5", 400},
		{"negative", "3821", "-1", 400},
		{"uptime overflow", "3821", "2147483648", 400},
		{"max interval", ": 15", ": 3600", 200},
		{"min interval", ": 15", ": 5", 200},
		{"high interval", ": 15", ": 3601", 400},
		{"sequence fraction", `"sequence_number": 1`, `"sequence_number": 1.0`, 400},
		{"sequence exponent", `"sequence_number": 1`, `"sequence_number": 1e0`, 400},
		{"duplicate in agent", `"agent": {`, `"agent": {"name":null,`, 400},
		{"duplicate in server", `"server": {`, `"server": {"name":null,`, 400},
		{"duplicate in status", `"status": {`, `"status": {"player_count":0,`, 400},
		{"duplicate extension", "{", `{"extensions":{"demo":{},"demo":{}},`, 400},
		{"duplicate escaped key in nested array", "{", `{"extensions":{"demo":{"a":[{"x":null,"\u0078":2}]}},`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(good, tc.from, tc.to, 1)
			if body == good {
				t.Fatal("fixture did not match")
			}
			if got := status(t, receiver, body); got != tc.want {
				t.Fatalf("got %d want %d", got, tc.want)
			}
		})
	}
	if status(t, receiver, good+"{}") != 400 || status(t, receiver, good+"x") != 400 {
		t.Error("unexpected trailing data accepted")
	}
	if status(t, receiver, good+strings.Repeat(" ", 8192-len(good))) != 200 {
		t.Error("8192-byte body rejected")
	}
	r := httptest.NewRequest("GET", Path, bytes.NewReader(nil))
	w := httptest.NewRecorder()
	receiver.ServeHTTP(w, r)
	if w.Code != 405 || w.Header().Get("Allow") != "POST" {
		t.Error("expected POST only")
	}
}

func TestShapes(t *testing.T) {
	receiver := Receiver(nil)
	for _, prefix := range []string{"", "legacy/"} {
		original := fixture(t, prefix+"heartbeat")
		mutate := func(name string, want int, edit func(fields)) {
			t.Helper()
			t.Run(prefix+name, func(t *testing.T) {
				value := object(original)
				edit(value)
				data, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				if got := status(t, receiver, string(data)); got != want {
					t.Fatalf("got %d, want %d", got, want)
				}
			})
		}
		mutate("exact shape", 200, func(fields) {})
		for name := range object(original) {
			mutate("missing "+name, 400, func(f fields) { delete(f, name) })
		}
		mutate("invalid nested auth", 400, func(f fields) { f.child("auth")["tenant_id"] = 123 })
		if prefix != "" {
			for _, name := range []string{"status", "agent", "server", "capabilities", "instance_id", "extensions", "sequence_number"} {
				mutate("extra "+name, 400, func(f fields) { f[name] = fields{} })
			}
			continue
		}
		for _, group := range []string{"agent", "server", "status"} {
			mutate(group+" null", 400, func(f fields) { f[group] = nil })
			mutate(group+" extra field", 400, func(f fields) { f.child(group)["unused"] = true })
			for name := range object(original).child(group) {
				mutate("missing "+group+"."+name, 400, func(f fields) { delete(f.child(group), name) })
			}
		}
		for _, name := range []string{"name", "version"} {
			mutate("agent blank "+name, 400, func(f fields) { f.child("agent")[name] = "  " })
			mutate("agent long "+name, 400, func(f fields) { f.child("agent")[name] = strings.Repeat("x", 65) })
		}
		for _, tc := range []struct {
			name, field string
			value       any
			want        int
		}{
			{"hybrid", "server_name", "old", 400},
			{"uppercase uuid", "instance_id", "22222222-2222-4222-8222-22222222222A", 400},
			{"wrong version", "instance_id", "22222222-2222-5222-8222-222222222222", 400},
			{"wrong variant", "instance_id", "22222222-2222-4222-7222-222222222222", 400},
			{"zero sequence", "sequence_number", 0, 400},
			{"last sequence", "sequence_number", 2147483647, 200},
			{"overflow sequence", "sequence_number", int64(2147483648), 400},
			{"sequence string", "sequence_number", "1", 400},
			{"capability null", "capabilities", nil, 400},
			{"capability missing", "capabilities", []string{"other"}, 400},
			{"capability repeated", "capabilities", []string{"reports_status", "reports_status"}, 400},
			{"capability bad type", "capabilities", []any{"reports_status", 1}, 400},
			{"capability invalid", "capabilities", []string{"reports_status", "Bad"}, 400},
			{"empty extensions", "extensions", fields{}, 200},
			{"extensions array", "extensions", []any{}, 400},
			{"extensions null", "extensions", nil, 400},
			{"invalid name", "extensions", fields{"1name": fields{}}, 400},
			{"empty name", "extensions", fields{"": fields{}}, 400},
			{"long name", "extensions", fields{strings.Repeat("x", 65): fields{}}, 400},
			{"null value", "extensions", fields{"x": nil}, 400},
			{"list value", "extensions", fields{"x": []any{}}, 400},
			{"unknown object", "extensions", fields{"future": fields{"nested": []any{true, nil, fields{}}}}, 200},
		} {
			mutate(tc.name, tc.want, func(f fields) { f[tc.field] = tc.value })
		}
		for _, tc := range []struct{ extra, extensions, want int }{{31, 16, 200}, {32, 16, 400}, {31, 17, 400}} {
			mutate(fmt.Sprintf("extra %d extensions %d", tc.extra, tc.extensions), tc.want, func(f fields) {
				list := []string{"reports_status"}
				for i := 0; i < tc.extra; i++ {
					list = append(list, fmt.Sprintf("other_%d", i))
				}
				ext := fields{}
				for i := 0; i < tc.extensions; i++ {
					ext[fmt.Sprintf("vendor_%d", i)] = fields{}
				}
				f["capabilities"], f["extensions"] = list, ext
			})
		}
	}
}

func TestRejectedRequestsDoNotAdvanceOrdering(t *testing.T) {
	m := &Mock{}
	good := string(fixture(t, "heartbeat"))
	if status(t, m, good) != 200 {
		t.Fatal("expected initial acceptance")
	}
	before := m.history
	for _, tc := range []struct {
		body string
		want int
	}{
		{strings.Replace(good, "22222222-2222-4222-8222-222222222222", MockID, 1), 400},
		{string(fixture(t, "bad-key")), 401},
		{string(fixture(t, "invalid-interval")), 400},
	} {
		body := strings.Replace(tc.body, `"sequence_number": 1`, `"sequence_number": 99`, 1)
		if status(t, m, body) != tc.want || m.history != before {
			t.Fatal("rejected report changed state or returned unexpected status")
		}
	}
	m.NextStatus = func() int { return 503 }
	next := strings.Replace(good, `"sequence_number": 1`, `"sequence_number": 2`, 1)
	if status(t, m, next) != 503 || m.history != before {
		t.Fatal("simulated outage changed state")
	}
	m.NextStatus = nil
	if status(t, m, next) != 200 || m.history.latest.sequence != 2 {
		t.Fatal("failed to recover after an outage")
	}
	after := m.history
	if status(t, m, next) != 200 || status(t, m, good) != 200 || m.history != after {
		t.Fatal("repeated or delayed delivery refreshed contact")
	}
}

func TestPerformance(t *testing.T) {
	sample := string(fixture(t, "performance"))
	baseline := string(fixture(t, "heartbeat"))
	unprovisioned := &Mock{}
	if status(t, unprovisioned, sample) != 200 || unprovisioned.history.latest.sequence != 2 ||
		unprovisioned.history.latest.hasPerformance || unprovisioned.history.latest.serverFPS != 0 {
		t.Fatal("unprovisioned receiver must discard FPS and update baseline")
	}
	for _, tc := range []struct {
		value string
		fps   int64
	}{
		{"0", 0}, {"42", 42}, {"1000", 1000},
	} {
		m := &Mock{AcceptPerformance: true}
		body := strings.Replace(sample, `"server_fps": 42`, `"server_fps": `+tc.value, 1)
		if status(t, m, body) != 200 || !m.history.latest.hasPerformance || m.history.latest.serverFPS != tc.fps {
			t.Fatal("failed to retain a valid sample")
		}
		before := m.history
		if status(t, m, baseline) != 200 || m.history != before {
			t.Fatal("stale baseline removed a sample")
		}
		if status(t, m, string(fixture(t, "legacy/heartbeat"))) != 200 || m.history.latest.hasPerformance ||
			m.history.latest.serverFPS != 0 || status(t, m, body) != 200 || m.history.latest.hasPerformance {
			t.Fatal("legacy snapshot or repeated sequence retained a sample")
		}
	}
}

func TestInvalidPerformance(t *testing.T) {
	sample := string(fixture(t, "performance"))
	for _, provisioned := range []bool{false, true} {
		m := &Mock{AcceptPerformance: provisioned}
		if status(t, m, sample) != 200 {
			t.Fatal("initial performance fixture rejected")
		}
		before := m.history
		for _, tc := range []struct{ from, to string }{
			{"reports_performance", "example_future"},
			{`"performance"`, `"example_future"`},
			{`"server_fps": 42`, ""},
			{`"server_fps"`, `"Server_FPS"`},
			{`"server_fps":`, `"extra":0,"server_fps":`},
			{`"server_fps":`, `"server_fps":0,"server_fps":`},
			{`"server_fps": 42`, `"server_fps": -1`},
			{`"server_fps": 42`, `"server_fps": 1001`},
			{`"server_fps": 42`, `"server_fps": 42.0`},
			{`"server_fps": 42`, `"server_fps": 42e0`},
			{`"server_fps": 42`, `"server_fps": "42"`},
			{`"server_fps": 42`, `"server_fps": null`},
			{`"server_fps": 42`, `"server_fps": true`},
		} {
			body := strings.Replace(sample, tc.from, tc.to, 1)
			if status(t, m, body) != 400 || m.history != before {
				t.Errorf("failed to reject %q on a repeated sequence", tc.to)
			}
		}
	}
}

func TestOtherRunCannotOverwritePerformance(t *testing.T) {
	m := &Mock{AcceptPerformance: true}
	current := string(fixture(t, "performance"))
	other := strings.Replace(current, "22222222-2222-4222-8222-222222222222", "33333333-3333-4333-8333-333333333333", 1)
	other = strings.Replace(other, `"server_fps": 42`, `"server_fps": 17`, 1)
	advance := func(s string) string {
		return strings.Replace(s, `"sequence_number": 2`, `"sequence_number": 3`, 1)
	}
	for _, s := range []string{current, other, advance(current), advance(other)} {
		if status(t, m, s) != 200 || !m.history.latest.hasPerformance || m.history.latest.serverFPS != 42 {
			t.Fatal("provisional or conflicting report replaced the current sample")
		}
	}
}
