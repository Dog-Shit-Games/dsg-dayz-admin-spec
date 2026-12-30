package heartbeat

import (
	"bytes"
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
		{"duplicate", "{", `{"player_count":8,`, 400},
		{"duplicate auth", `"client_id":`, `"api_key":"duplicate","client_id":`, 400},
		{"case", "mod_version", "Mod_Version", 400},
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
