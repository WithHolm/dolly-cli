package provision

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/withholm/dolly-cli/graph/repo"
)

// The log of the runs: every call that a run sent, and a summary of every run. It is always saved in the data folder (sync-runs.jsonl, next to the history, and not
// in it: the history is for changes of the data, and a run makes many lines). It keeps the last MaxLogEntries lines, and a world with no folder keeps them in memory.

// MaxLogEntries is the number of entries that the log keeps.
const MaxLogEntries = 50000

const logFile = "sync-runs.jsonl"

// Entry is one line of the log.
type Entry struct {
	Seq     int64     `json:"seq"`
	Time    time.Time `json:"time"`
	Job     string    `json:"job"`
	SP      string    `json:"servicePrincipal"`
	Run     string    `json:"run"`  // the activity identifier of the run
	Kind    string    `json:"kind"` // call, note, or run
	Level   string    `json:"level,omitempty"`
	Message string    `json:"message,omitempty"`
	Object  string    `json:"object,omitempty"` // the user or the group, for a call
	Method  string    `json:"method,omitempty"`
	Path    string    `json:"path,omitempty"`
	Status  int       `json:"status,omitempty"`
	Millis  float64   `json:"millis,omitempty"`
	// Summary is the state of the job at the end of a run (kind run). A restart reads it back.
	Summary *repo.SyncRun `json:"summary,omitempty"`
}

// Log keeps the entries.
type Log struct {
	mu      sync.Mutex
	dir     string
	max     int
	entries []Entry
	f       *os.File
	seq     int64
	lines   int // in the file
}

// Dir gives the data folder of the log ("" for a log in memory).
func (l *Log) Dir() string { return l.dir }

// OpenLog opens the log of a data folder. An empty folder is a log in memory. max is the number of entries to keep (MaxLogEntries when 0).
func OpenLog(dir string, max int) (*Log, error) {
	if max <= 0 {
		max = MaxLogEntries
	}
	l := &Log{dir: dir, max: max}
	if dir == "" {
		return l, nil
	}
	path := filepath.Join(dir, logFile)
	if data, err := os.ReadFile(path); err == nil {
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) != nil {
				continue // a line that is cut
			}
			l.entries = append(l.entries, e)
			l.seq = max64(l.seq, e.Seq)
			l.lines++
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("dolly: opening %q: %w", path, err)
	}
	l.f = f
	l.trim()
	return l, nil
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// trim keeps the last max entries. The file is written again when it has more than a tenth too many lines, so a call does not write the whole file.
func (l *Log) trim() {
	if len(l.entries) > l.max {
		l.entries = append([]Entry(nil), l.entries[len(l.entries)-l.max:]...)
	}
	if l.f == nil || l.lines <= len(l.entries)+l.max/10 {
		return
	}
	path := filepath.Join(l.dir, logFile)
	tmp := path + ".tmp"
	var buf bytes.Buffer
	for _, e := range l.entries {
		b, _ := json.Marshal(e)
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		slog.Error("Dolly could not make the log of the synchronization runs smaller.", "err", err)
		return
	}
	_ = l.f.Close()
	if err := os.Rename(tmp, path); err != nil {
		slog.Error("Dolly could not make the log of the synchronization runs smaller.", "err", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		slog.Error("Dolly could not open the log of the synchronization runs again. It keeps the log in memory.", "err", err)
		l.f = nil
		return
	}
	l.f, l.lines = f, len(l.entries)
}

// Add writes an entry. It gives the entry its number and its time.
func (l *Log) Add(e Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	e.Seq = l.seq
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	l.entries = append(l.entries, e)
	if l.f != nil {
		b, _ := json.Marshal(e)
		if _, err := l.f.Write(append(b, '\n')); err != nil {
			slog.Error("Dolly could not write to the log of the synchronization runs.", "err", err)
		} else {
			l.lines++
		}
	}
	l.trim()
}

// Query gives the last entries, newest first. job and kind filter when they are not empty, run too.
func (l *Log) Query(job, kind, run string, limit int) []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var out []Entry
	for i := len(l.entries) - 1; i >= 0 && len(out) < limit; i-- {
		e := l.entries[i]
		if (job == "" || e.Job == job) && (kind == "" || e.Kind == kind) && (run == "" || e.Run == run) {
			out = append(out, e)
		}
	}
	return out
}

// Len is the number of entries.
func (l *Log) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// Summaries gives the last summary of each job.
func (l *Log) Summaries() map[string]*repo.SyncRun {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string]*repo.SyncRun{}
	for _, e := range l.entries {
		if e.Kind == "run" && e.Summary != nil {
			out[e.Job] = e.Summary
		}
	}
	return out
}

// Clear takes every entry away.
func (l *Log) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = nil
	if l.f != nil {
		_ = l.f.Truncate(0)
		l.lines = 0
	}
}

// Close closes the file.
func (l *Log) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		_ = l.f.Close()
		l.f = nil
	}
}
