package heartbeat

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("examples/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestCompatibility runs without network access outside loopback by default.
// Explicitly target a test deployment with DSG_CHECK_URL and disposable keys.
func TestCompatibility(t *testing.T) {
	origin := os.Getenv("DSG_CHECK_URL")
	id, key := MockID, MockKey
	if origin == "" {
		srv := httptest.NewServer(Receiver(nil))
		defer srv.Close()
		origin = srv.URL
	} else {
		u, err := url.Parse(origin)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery ||
			u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			t.Fatal("DSG_CHECK_URL must be an origin without credentials, path, query or fragment")
		}
		localHTTP := u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()
		if u.Scheme != "https" && !localHTTP {
			t.Fatal("use HTTPS or numeric loopback HTTP with mock credentials")
		}
		origin = strings.TrimSuffix(origin, "/")
		if os.Getenv("DSG_CHECK_ID") != "" || os.Getenv("DSG_CHECK_KEY") != "" {
			id, key = os.Getenv("DSG_CHECK_ID"), os.Getenv("DSG_CHECK_KEY")
			if localHTTP || !clientPattern.MatchString(id) || !keyPattern.MatchString(key) {
				t.Fatal("custom credentials require HTTPS and a valid test ID and key")
			}
		}
	}

	withAuth := func(name, secret string) []byte {
		body := fixture(t, name)
		if id == MockID && key == MockKey {
			return body
		}
		values := object(body)
		if values == nil {
			t.Fatalf("invalid JSON in fixture %s", name)
		}
		values["auth"] = fields{"client_id": id, "api_key": secret}
		body, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	good := withAuth("heartbeat", key)
	incorrect := "intentionally-incorrect-test-key"
	if incorrect == key {
		incorrect += "2"
	}
	wrong := withAuth("bad-key", incorrect)
	legacy := withAuth("legacy/heartbeat", key)
	variant := func(edit func(fields)) []byte {
		data := object(good)
		if data == nil {
			t.Fatal("expected a JSON report")
		}
		edit(data)
		body, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	gap := variant(func(f fields) {
		f["sequence_number"] = 3
		f["capabilities"] = []string{"reports_status", "example_future"}
		f["extensions"] = fields{"example_future": fields{"sample": true}}
	})
	hybrid := variant(func(f fields) { f["server_name"] = "legacy field" })
	noStatus := variant(func(f fields) { f["capabilities"] = []string{"example_future"} })
	duplicate := variant(func(f fields) {
		f["extensions"] = json.RawMessage(`{"example_future":{"list":[{"k":1,"k":2}]}}`)
	})

	client := &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for _, tc := range []struct {
		name, path, media string
		body              []byte
		want              int
	}{
		{"legacy", Path, "application/json", legacy, 200},
		{"legacy repeat", Path, "application/json", legacy, 200},
		{"legacy bad key", Path, "application/json", withAuth("legacy/bad-key", incorrect), 401},
		{"legacy bad interval", Path, "application/json", withAuth("legacy/invalid-interval", key), 400},
		{"valid", Path, "application/json", good, 200},
		{"repeat", Path, "application/json", good, 200},
		{"gap and unknown vocabulary", Path, "application/json", gap, 200},
		{"stale", Path, "application/json", good, 200},
		{"hybrid", Path, "application/json", hybrid, 400},
		{"missing reports_status", Path, "application/json", noStatus, 400},
		{"duplicate in extension", Path, "application/json", duplicate, 400},
		{"bad key", Path, "application/json", wrong, 401},
		{"bad interval", Path, "application/json", withAuth("invalid-interval", key), 400},
		{"malformed", Path, "application/json", []byte("{"), 400},
		{"oversize", Path, "application/json", bytes.Repeat([]byte(" "), 8193), 413},
		{"wrong media", Path, "text/plain", []byte("{}"), 415},
		{"unsupported version", "/api/v999/heartbeat", "application/json", []byte("{}"), 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := client.Post(origin+tc.path, tc.media, bytes.NewReader(tc.body))
			if err != nil {
				t.Fatalf("request failed (%T), check endpoint and TLS", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Errorf("got HTTP %d, want %d", resp.StatusCode, tc.want)
			}
			data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
			if err != nil || len(data) > maxBytes {
				t.Error("invalid response body")
			}
			if tc.want == http.StatusOK {
				media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
				ack := object(data)
				if err != nil || media != "application/json" || ack == nil || len(ack) != 0 {
					t.Error("expected application/json with an empty object")
				}
			}
			if bytes.Contains(data, []byte(MockKey)) || (len(key) >= 12 && bytes.Contains(data, []byte(key))) {
				t.Error("response disclosed a credential")
			}
		})
	}
}
