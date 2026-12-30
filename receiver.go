// Package heartbeat provides a disposable test receiver for the DayZ heartbeat.
package heartbeat

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	Path = "/api/v1/heartbeat"
	// These public credentials are for the mock only.
	MockID   = "11111111-1111-4111-8111-111111111111"
	MockKey  = "example-only-do-not-use-in-production"
	maxBytes = 8192
)

var (
	clientPattern = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
	keyPattern    = regexp.MustCompile("^[!-~]{1,256}$")
)

// Receiver returns a stateless mock. nextStatus can simulate faults for
// otherwise valid requests. If non-nil, it must be safe for concurrent use.
func Receiver(nextStatus func() int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := checkRequest(r)
		if status == http.StatusOK && nextStatus != nil {
			status = nextStatus()
		}
		if status == http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, "{}")
			return
		}
		if status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", "POST")
		}
		w.WriteHeader(status)
	})
}

func checkRequest(r *http.Request) int {
	if r.URL.Path != Path {
		return http.StatusNotFound
	}
	if r.Method != http.MethodPost {
		return http.StatusMethodNotAllowed
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return http.StatusUnsupportedMediaType
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if len(body) > maxBytes {
		return http.StatusRequestEntityTooLarge
	}
	if err != nil || !utf8.Valid(body) {
		return http.StatusBadRequest
	}
	snapshot := object(body)
	auth := object(snapshot["auth"])
	id, key := auth.text("client_id"), auth.text("api_key")
	if len(snapshot) != 9 || len(auth) != 2 ||
		!clientPattern.MatchString(id) || !keyPattern.MatchString(key) ||
		!snapshot.label("server_name", 128) || !snapshot.label("map", 64) ||
		!snapshot.label("game_version", 64) || !snapshot.label("mod_version", 64) {
		return http.StatusBadRequest
	}
	capacity := snapshot.integer("max_players")
	count := snapshot.integer("player_count")
	uptime := snapshot.integer("uptime_seconds")
	interval := snapshot.integer("heartbeat_interval_seconds")
	if capacity < 1 || capacity > 10000 || count < 0 || count > capacity ||
		uptime < 0 || uptime > 2147483647 || interval < 5 || interval > 3600 {
		return http.StatusBadRequest
	}
	if id != MockID || subtle.ConstantTimeCompare([]byte(key), []byte(MockKey)) != 1 {
		return http.StatusUnauthorized
	}
	return http.StatusOK
}

type fields map[string]json.RawMessage

// Preserve exact field names and reject duplicate keys. A struct decode
// would match keys case-insensitively and silently use the last duplicate.
func object(data []byte) fields {
	d := json.NewDecoder(bytes.NewReader(data))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil
	}
	result := make(fields)
	for d.More() {
		token, err := d.Token()
		name, ok := token.(string)
		if err != nil || !ok || result[name] != nil {
			return nil
		}
		var raw json.RawMessage
		if d.Decode(&raw) != nil {
			return nil
		}
		result[name] = raw
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return nil
	}
	if _, err := d.Token(); err != io.EOF {
		return nil
	}
	return result
}

func (f fields) text(name string) string {
	var value string
	if json.Unmarshal(f[name], &value) != nil {
		return ""
	}
	return value
}

func (f fields) label(name string, limit int) bool {
	s := f.text(name)
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= limit && strings.IndexFunc(s, unicode.IsControl) < 0
}

// All integer fields are nonnegative. Use -1 for missing, null or malformed.
func (f fields) integer(name string) int64 {
	value := int64(-1)
	if json.Unmarshal(f[name], &value) != nil {
		return -1
	}
	return value
}
