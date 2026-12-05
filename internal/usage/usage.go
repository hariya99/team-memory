// Package usage records which notes agents retrieve and whether they helped,
// so the team can promote useful lessons and prune ones nobody uses.
// The log is local (in the state folder) and never committed.
package usage

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Event is one line of the usage log.
type Event struct {
	Time    time.Time `json:"time"` // set by Add when zero
	Kind    string    `json:"kind"` // "hit", "read", "feedback"
	NoteID  string    `json:"note"` // scope-qualified, e.g. "project:billing/refunds"
	Query   string    `json:"query,omitempty"`
	Helpful *bool     `json:"helpful,omitempty"` // only for feedback; nil means not rated
	Comment string    `json:"comment,omitempty"`
}

// Log is an append-only usage log stored as JSON lines in <dir>/usage.jsonl.
// A nil *Log is valid: Add does nothing and Stats returns nothing, which is
// how tracking is turned off.
type Log struct{ path string }

// Open returns the log kept in dir, or nil (tracking off) if dir is empty.
// The file is created on the first Add, not here.
func Open(dir string) *Log {
	if dir == "" {
		return nil
	}
	return &Log{path: filepath.Join(dir, "usage.jsonl")}
}

// Add appends events to the log, timestamping any without a time. Errors are
// ignored on purpose: usage tracking must never break a search or a read.
func (l *Log) Add(events ...Event) {
	if l == nil || len(events) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, e := range events {
		if e.Time.IsZero() {
			e.Time = time.Now().UTC()
		}
		_ = enc.Encode(e)
	}
}

// Stat summarises one note's usage.
type Stat struct {
	NoteID    string
	Hits      int       // times it appeared in search results
	Reads     int       // times it was read in full
	Helpful   int       // feedback saying it helped
	Unhelpful int       // feedback saying it did not
	LastUsed  time.Time // time of its latest event of any kind
}

// Stats reads the whole log and returns one Stat per note, most read first,
// with ties broken by ID. Malformed lines are skipped, so a partly corrupted
// log still gives useful numbers. A log that does not exist yet has no stats.
func (l *Log) Stats() ([]Stat, error) {
	if l == nil {
		return nil, nil
	}
	f, err := os.Open(l.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m := map[string]*Stat{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.NoteID == "" {
			continue
		}
		s := m[e.NoteID]
		if s == nil {
			s = &Stat{NoteID: e.NoteID}
			m[e.NoteID] = s
		}
		switch e.Kind {
		case "hit":
			s.Hits++
		case "read":
			s.Reads++
		case "feedback":
			if e.Helpful != nil && *e.Helpful {
				s.Helpful++
			} else if e.Helpful != nil {
				s.Unhelpful++
			}
		}
		if e.Time.After(s.LastUsed) {
			s.LastUsed = e.Time
		}
	}
	out := make([]Stat, 0, len(m))
	for _, s := range m {
		out = append(out, *s)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Reads != out[b].Reads {
			return out[a].Reads > out[b].Reads
		}
		return out[a].NoteID < out[b].NoteID
	})
	return out, sc.Err()
}
