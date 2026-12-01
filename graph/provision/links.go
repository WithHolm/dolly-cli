package provision

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// The links of a job (which object of the target is which object of the source, and what was sent) are kept in memory while dolly runs, and saved in the data folder
// (sync-links.json) after each run. Without them, a restart forgets what it sent, and a user that leaves the source while dolly is stopped is never taken out of the
// target (the cleanup only walks the links). A world with no folder keeps nothing.
//
// A job's links are of one epoch (a restart of the job starts over) and of one BaseAddress (another endpoint knows none of the IDs): the runner drops them when either
// has changed, as it does with the links in memory.

const linksFile = "sync-links.json"

type savedLink struct {
	Target  string            `json:"target"`
	State   map[string]string `json:"state,omitempty"`
	Members []string          `json:"members,omitempty"` // nil: the mapping has no members
}

type savedJob struct {
	Epoch int                  `json:"epoch"`
	Base  string               `json:"base"`
	Links map[string]savedLink `json:"links"`
}

// snapshotLinks copies the links of a job. The caller holds the run lock of the job.
func snapshotLinks(st *jobState) savedJob {
	out := savedJob{Epoch: st.epoch, Base: st.base, Links: make(map[string]savedLink, len(st.links))}
	for k, lk := range st.links {
		sl := savedLink{Target: lk.target, State: map[string]string{}}
		for p, v := range lk.st {
			sl.State[p] = v
		}
		if lk.members != nil {
			sl.Members = sortedKeys(lk.members)
			if sl.Members == nil {
				sl.Members = []string{}
			}
		}
		out.Links[k] = sl
	}
	return out
}

// loadLinks reads the saved links into the states of the jobs. Called by Start, before any run.
func (r *Runner) loadLinks() {
	dir := r.log.Dir()
	if dir == "" {
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, linksFile))
	if err != nil {
		return
	}
	var all map[string]savedJob
	if err := json.Unmarshal(data, &all); err != nil {
		slog.Warn("Dolly cannot read the links of the synchronization jobs. The jobs find their objects in the targets again.", "error", err)
		return
	}
	r.saved = all
	for id, sj := range all {
		st := r.state(id)
		st.epoch, st.base, st.links = sj.Epoch, sj.Base, map[string]*link{}
		for k, sl := range sj.Links {
			lk := &link{target: sl.Target, st: state(sl.State)}
			if lk.st == nil {
				lk.st = state{}
			}
			if sl.Members != nil {
				lk.members = map[string]bool{}
				for _, t := range sl.Members {
					lk.members[t] = true
				}
			}
			st.links[k] = lk
		}
	}
}

// saveLinks writes the links of one job (with the others as they were saved). The caller holds the run lock of the job. It writes only when something changed.
func (r *Runner) saveLinks(jobID string, st *jobState) {
	dir := r.log.Dir()
	if dir == "" {
		return
	}
	sj := snapshotLinks(st)
	r.mu.Lock()
	if r.saved == nil {
		r.saved = map[string]savedJob{}
	}
	key := strings.ToLower(jobID)
	r.saved[key] = sj
	for id := range r.saved { // a job that is gone takes its links with it
		if _, ok := r.w.SyncJobConfig(id); !ok {
			delete(r.saved, id)
		}
	}
	data, err := json.Marshal(r.saved)
	same := err == nil && bytes.Equal(data, r.savedBytes)
	if err == nil {
		r.savedBytes = data
	}
	r.mu.Unlock()
	if err != nil || same {
		return
	}
	r.fileMu.Lock()
	defer r.fileMu.Unlock()
	path := filepath.Join(dir, linksFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		err = os.Rename(tmp, path)
		if err != nil {
			slog.Warn("Dolly cannot save the links of the synchronization jobs.", "error", err)
		}
	} else {
		slog.Warn("Dolly cannot save the links of the synchronization jobs.", "error", err)
	}
}
