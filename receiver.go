// Package heartbeat provides a disposable test receiver for the DayZ heartbeat.
package heartbeat

import (
	"crypto/subtle"
	"io"
	"mime"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	Path = "/api/v1/heartbeat"
	// These public credentials are for the mock only.
	MockID   = "11111111-1111-4111-8111-111111111111"
	MockKey  = "example-only-do-not-use-in-production"
	maxBytes = 8192
)

// Mock models a single disposable credential pair. Set permissions and callbacks
// before serving. Restart with a new Mock to withdraw permissions and clear state.
// Callbacks may run concurrently and never receive a request body.
type Mock struct {
	// AcceptPerformance opts this registration into retaining the latest FPS
	// sample. Recognized fields are always validated, even when discarded.
	AcceptPerformance bool
	AcceptInventory   bool
	AcceptShutdown    bool
	// NextStatus can simulate a fault before a valid request changes state.
	NextStatus func() int
	// Observe receives a fixed, non-sensitive outcome after each HTTP 200.
	Observe func(Outcome)

	mu      sync.Mutex
	history history
}

// Receiver preserves the original convenience constructor.
func Receiver(nextStatus func() int) http.Handler {
	return &Mock{NextStatus: nextStatus}
}

func (m *Mock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	snapshot, status := checkRequest(r)
	if status == http.StatusOK && m.NextStatus != nil {
		status = m.NextStatus()
	}
	if status == http.StatusOK {
		if !m.AcceptPerformance {
			snapshot.hasPerformance, snapshot.serverFPS = false, 0
		}
		if !m.AcceptInventory {
			snapshot.inventoryRevision, snapshot.mods = 0, nil
		}
		if !m.AcceptShutdown {
			snapshot.missionFinish = false
		}
		m.mu.Lock()
		result := m.history.record(snapshot, time.Now())
		m.mu.Unlock()
		if m.Observe != nil {
			m.Observe(result)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
		return
	}
	if status == http.StatusMethodNotAllowed {
		w.Header().Set("Allow", "POST")
	}
	w.WriteHeader(status)
}

func checkRequest(r *http.Request) (snapshot, int) {
	if r.URL.Path != Path {
		return snapshot{}, http.StatusNotFound
	}
	if r.Method != http.MethodPost {
		return snapshot{}, http.StatusMethodNotAllowed
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return snapshot{}, http.StatusUnsupportedMediaType
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if len(body) > maxBytes {
		return snapshot{}, http.StatusRequestEntityTooLarge
	}
	if err != nil || !utf8.Valid(body) {
		return snapshot{}, http.StatusBadRequest
	}
	request := object(body)
	auth := request.child("auth")
	id, key := auth.text("client_id"), auth.text("api_key")
	report, ok := parseReport(request)
	if !ok || len(auth) != 2 || !clientPattern.MatchString(id) || !keyPattern.MatchString(key) {
		return snapshot{}, http.StatusBadRequest
	}
	if id != MockID || subtle.ConstantTimeCompare([]byte(key), []byte(MockKey)) != 1 {
		return snapshot{}, http.StatusUnauthorized
	}
	return report, http.StatusOK
}
