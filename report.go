package heartbeat

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	clientPattern   = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
	keyPattern      = regexp.MustCompile("^[!-~]{1,256}$")
	instancePattern = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
	registryPattern = regexp.MustCompile("^[a-z][a-z0-9_]{0,63}$")
	modNamePattern  = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$")
)

// A snapshot omits credentials, arbitrary extension values and unknown capabilities.
type snapshot struct {
	instance                            string
	sequence                            int64
	agent, version                      string
	name, game, world                   string
	capacity, players, uptime, interval int64
	serverFPS                           int64
	hasPerformance                      bool
	inventoryRevision                   int64
	inventoryConflict                   bool
	// nil means unknown. An allocated empty list means no eligible names.
	mods          *[32]string
	missionFinish bool
}

func parseReport(f fields) (snapshot, bool) {
	var s snapshot
	server, status := f, f
	name := "server_name"
	if _, legacy := f[name]; legacy {
		if len(f) != 9 || !f.label("mod_version", 64) {
			return snapshot{}, false
		}
		s.version = f.text("mod_version")
	} else {
		expected := 7
		if raw, present := f["extensions"]; present {
			expected++
			ext, ok := raw.(fields)
			if !ok || len(ext) > 16 {
				return snapshot{}, false
			}
			for k, value := range ext {
				if _, object := value.(fields); !object || !registryPattern.MatchString(k) {
					return snapshot{}, false
				}
			}
		}
		extensions := f.child("extensions")
		performance := extensions.child("performance")
		if performance != nil {
			s.serverFPS = performance.integer("server_fps")
			if len(performance) != 1 || s.serverFPS < 0 || s.serverFPS > 2147483647 {
				return snapshot{}, false
			}
			s.hasPerformance = true
		}
		s.instance, s.sequence = f.text("instance_id"), f.integer("sequence_number")
		if len(f) != expected || !instancePattern.MatchString(s.instance) || s.instance == f.child("auth").text("client_id") ||
			s.sequence < 1 || s.sequence > 2147483647 || !validCapabilities(f["capabilities"], extensions) {
			return snapshot{}, false
		}
		if inventory := extensions.child("inventory"); inventory != nil && !s.parseInventory(inventory) {
			return snapshot{}, false
		}
		if shutdown := extensions.child("shutdown"); shutdown != nil {
			if len(shutdown) != 1 || shutdown["mission_finish"] != true {
				return snapshot{}, false
			}
			s.missionFinish = true
		}
		agent := f.child("agent")
		if len(agent) != 2 || !agent.label("name", 64) || !agent.label("version", 64) {
			return snapshot{}, false
		}
		s.agent, s.version = agent.text("name"), agent.text("version")
		server, status = f.child("server"), f.child("status")
		if len(server) != 4 || len(status) != 3 {
			return snapshot{}, false
		}
		name = "name"
	}

	if !server.label(name, 128) || !server.label("map", 64) || !server.label("game_version", 64) {
		return snapshot{}, false
	}
	s.name, s.game, s.world = server.text(name), server.text("game_version"), server.text("map")
	s.capacity = server.integer("max_players")
	s.players = status.integer("player_count")
	s.uptime = status.integer("uptime_seconds")
	s.interval = status.integer("heartbeat_interval_seconds")
	if s.capacity < 1 || s.capacity > 10000 || s.players < 0 || s.players > s.capacity ||
		s.uptime < 0 || s.uptime > 2147483647 || s.interval < 5 || s.interval > 3600 {
		return snapshot{}, false
	}
	return s, true
}

func (s *snapshot) parseInventory(inventory fields) bool {
	s.inventoryRevision = inventory.integer("revision")
	if s.inventoryRevision < 1 || s.inventoryRevision > s.sequence {
		return false
	}
	raw, full := inventory["mods"]
	if !full {
		return len(inventory) == 1 && s.inventoryRevision < s.sequence
	}
	names, ok := raw.([]any)
	if !ok || len(inventory) != 2 || len(names) > 32 {
		return false
	}
	s.mods = new([32]string)
	seen := make(map[string]bool, len(names))
	for i, item := range names {
		name, ok := item.(string)
		if !ok || seen[name] || !modNamePattern.MatchString(name) || strings.HasSuffix(name, " ") {
			return false
		}
		seen[name] = true
		s.mods[i] = name
	}
	return true
}

func validCapabilities(raw any, extensions fields) bool {
	list, ok := raw.([]any)
	if !ok || len(list) < 1 || len(list) > 32 {
		return false
	}
	seen := make(map[string]bool, len(list))
	for _, item := range list {
		name, ok := item.(string)
		if !ok || seen[name] || !registryPattern.MatchString(name) {
			return false
		}
		seen[name] = true
	}
	for _, feature := range []string{"performance", "inventory", "shutdown"} {
		if seen["reports_"+feature] != (extensions.child(feature) != nil) {
			return false
		}
	}
	return seen["reports_status"]
}

type fields map[string]any

func object(data []byte) fields {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	value, ok := readValue(d)
	if !ok {
		return nil
	}
	if _, err := d.Token(); err != io.EOF {
		return nil
	}
	result, _ := value.(fields)
	return result
}

// Parse once, preserving exact casing and numeric spelling. Token decoding
// exposes duplicate names even inside an array in an unknown extension.
func readValue(d *json.Decoder) (any, bool) {
	token, err := d.Token()
	if err != nil {
		return nil, false
	}
	switch token {
	case json.Delim('{'):
		obj := make(fields)
		for d.More() {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok {
				return nil, false
			}
			if _, present := obj[name]; present {
				return nil, false
			}
			value, ok := readValue(d)
			if !ok {
				return nil, false
			}
			obj[name] = value
		}
		end, err := d.Token()
		return obj, err == nil && end == json.Delim('}')
	case json.Delim('['):
		var list []any
		for d.More() {
			value, ok := readValue(d)
			if !ok {
				return nil, false
			}
			list = append(list, value)
		}
		end, err := d.Token()
		return list, err == nil && end == json.Delim(']')
	default:
		return token, true
	}
}

func (f fields) child(name string) fields {
	child, _ := f[name].(fields)
	return child
}

func (f fields) text(name string) string {
	value, _ := f[name].(string)
	return value
}

func (f fields) label(name string, limit int) bool {
	s := f.text(name)
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= limit && strings.IndexFunc(s, unicode.IsControl) < 0
}

// All integer fields are nonnegative. Use -1 for missing, null or malformed.
func (f fields) integer(name string) int64 {
	n, ok := f[name].(json.Number)
	if !ok {
		return -1
	}
	value, err := n.Int64()
	if err != nil {
		return -1
	}
	return value
}
