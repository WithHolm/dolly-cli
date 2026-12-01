package provision

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/withholm/dolly-cli/graph/repo"
)

// The runner makes a started job run: on a timer (the interval of the job, or the setting of the runner), and when a person asks (RunNow). A run (a cycle) reads
// the users and the groups in the scope of the job, works out what each one should look like in the target with the attribute mappings of the schema, and sends
// what is new or changed. The first run of a job (and the first after a restart of dollycli) finds each object in the target before it makes it. A later run sends
// only what changed since the run before. An object that is gone is deleted in the target, and a user that is out of scope is disabled.
//
// What the calls look like is from the SCIM guidance of Microsoft, from memory. The thresholds of the quarantine are guesses.

// Options set the runner. The zero value is fine.
type Options struct {
	// Tick is how often the runner looks at the jobs. 0 is 250 ms.
	Tick time.Duration
	// Now gives the time. nil is the clock.
	Now func() time.Time
}

// Runner runs the jobs of a world.
type Runner struct {
	w    *repo.World
	log  *Log
	tick time.Duration
	now  func() time.Time

	base context.Context // ends when the runner is closed: every run, timer or manual, ends with it
	stop context.CancelFunc
	runs sync.WaitGroup // the manual runs (RunNow) that are in progress

	fileMu sync.Mutex // one write of the links file at a time

	mu         sync.Mutex
	jobs       map[string]*jobState
	saved      map[string]savedJob // the links as last saved (guarded by mu)
	savedBytes []byte
	done   chan struct{}
	started bool
	closed  bool
}

type jobState struct {
	run         sync.Mutex       // held for a run
	dueEpoch    int              // the epoch that due has seen (guarded by Runner.mu)
	epoch       int              // the epoch that the links are of (guarded by run)
	base        string           // the BaseAddress that the links are of (guarded by run)
	links      map[string]*link // "User:<id>" and "Group:<id>": what the target has
	next        time.Time        // when the next run is due. Zero is at once
	running     bool
	failed      int  // runs in a row that could not reach the target
	quarantined bool // the last run put the job in quarantine
}

type link struct {
	target  string
	st      state
	members map[string]bool
}

// New makes a runner. It does nothing until Start.
func New(w *repo.World, log *Log, opt Options) *Runner {
	r := &Runner{w: w, log: log, tick: opt.Tick, now: opt.Now, jobs: map[string]*jobState{}}
	if r.tick <= 0 {
		r.tick = 250 * time.Millisecond
	}
	if r.now == nil {
		r.now = func() time.Time { return time.Now().UTC() }
	}
	r.base, r.stop = context.WithCancel(context.Background())
	return r
}

// Log gives the log of the runs.
func (r *Runner) Log() *Log { return r.log }

// Start reads back what the log says about the jobs, and runs the jobs that are started on their timers. Calling it twice does nothing.
func (r *Runner) Start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started || r.closed {
		return
	}
	r.started = true
	r.loadLinks()
	for job, sum := range r.log.Summaries() {
		cp := *sum
		r.w.SyncJobRun(job, func(sr *repo.SyncRun) {
			if sr.Last == nil {
				*sr = cp
			}
		})
	}
	r.done = make(chan struct{})
	go r.loop(r.base, r.done)
}

// Close stops the runner: it takes no new run, cancels the runs that go on (the ones on a timer and the manual ones), and waits for them to end before it closes the
// log.
func (r *Runner) Close() {
	r.mu.Lock()
	r.closed = true
	done := r.done
	r.done = nil
	r.mu.Unlock()
	r.stop()
	if done != nil {
		<-done
	}
	r.runs.Wait()
	r.log.Close()
}

func (r *Runner) loop(ctx context.Context, done chan struct{}) {
	defer close(done) // Close clears r.done, so the loop gets its own channel
	var wg sync.WaitGroup
	defer wg.Wait()
	t := time.NewTicker(r.tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for _, id := range r.due() {
				wg.Add(1)
				go func() {
					defer wg.Done()
					_, _ = r.runJob(ctx, id, true)
				}()
			}
		}
	}
}

func (r *Runner) state(id string) *jobState {
	key := strings.ToLower(id)
	st := r.jobs[key]
	if st == nil {
		st = &jobState{links: map[string]*link{}}
		r.jobs[key] = st
	}
	return st
}

// due gives the jobs that must run now, and marks them as running.
func (r *Runner) due() []string {
	refs := r.w.SyncActiveJobs()
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	active := map[string]bool{}
	var out []string
	for _, ref := range refs {
		active[strings.ToLower(ref.ID)] = true
		st := r.state(ref.ID)
		if st.dueEpoch != ref.Epoch { // a restart: the job runs at once (the run forgets what it sent)
			st.dueEpoch, st.next, st.quarantined = ref.Epoch, time.Time{}, false
		}
		if st.quarantined && !ref.Quarantined { // a start took the job out of quarantine
			st.quarantined, st.next = false, time.Time{}
		}
		if !st.running && (st.next.IsZero() || !now.Before(st.next)) {
			st.running = true
			out = append(out, ref.ID)
		}
	}
	for id, st := range r.jobs {
		if active[id] {
			continue
		}
		if _, ok := r.w.SyncJobConfig(id); !ok {
			delete(r.jobs, id) // the job is gone
		} else if !st.running {
			st.next = time.Time{} // paused: it runs at once when it is started again
		}
	}
	return out
}

// Errors of a run that did not start.
var (
	ErrBusy          = errors.New("a run of this job is in progress")
	ErrNotConfigured = errors.New("the job has no BaseAddress: set the secrets of the service principal")
	ErrNoJob         = errors.New("there is no such job")
	ErrClosed        = errors.New("the runner is closed")
)

// RunNow runs a job once, and gives what the run did. It runs whether the job is started or not, and when its time has not come.
func (r *Runner) RunNow(ctx context.Context, jobID string) (*repo.SyncExecution, error) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil, ErrClosed
	}
	st := r.state(jobID)
	if st.running {
		r.mu.Unlock()
		return nil, ErrBusy
	}
	st.running = true
	r.runs.Add(1)
	r.mu.Unlock()
	defer r.runs.Done()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(r.base, cancel)() // closing the runner ends the run
	return r.runJob(ctx, jobID, false)
}

// runJob runs a job. The caller has set running. timer is true for a run that the timer started: it runs only a job that is started, while a manual run runs a
// paused job too.
func (r *Runner) runJob(ctx context.Context, jobID string, timer bool) (*repo.SyncExecution, error) {
	r.mu.Lock()
	st := r.state(jobID)
	r.mu.Unlock()
	st.run.Lock()
	defer func() {
		st.run.Unlock()
		r.mu.Lock()
		st.running = false
		r.mu.Unlock()
	}()
	cfg, ok := r.w.SyncJobConfig(jobID)
	if !ok {
		return nil, ErrNoJob
	}
	if timer && cfg.State != repo.SyncActive { // paused after the timer chose it
		return nil, nil
	}
	if st.epoch != cfg.Epoch { // a restart: every object is processed again
		st.epoch, st.links, st.failed = cfg.Epoch, map[string]*link{}, 0
	}
	defer r.saveLinks(cfg.JobID, st) // runs before the run lock is let go
	// the links hold the IDs that one endpoint gave: another endpoint knows none of them. A new token for the same endpoint keeps them.
	if base := strings.TrimRight(strings.TrimSpace(cfg.Secrets["BaseAddress"]), "/"); st.base != base {
		st.base, st.links = base, map[string]*link{}
	}
	interval := intervalOf(r.w.SyncSettingsNow(), cfg)
	if cfg.Secrets["BaseAddress"] == "" {
		r.after(st, interval)
		return nil, ErrNotConfigured
	}
	client, err := NewClient(cfg.Secrets["BaseAddress"], cfg.Secrets["SecretToken"])
	if err != nil {
		r.after(st, interval)
		return nil, err
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	c := &cycle{r: r, cfg: cfg, st: st, client: client, ctx: ctx}
	c.exec = &repo.SyncExecution{ActivityID: guid(), Began: r.now()}
	c.run()
	if c.abort == nil {
		switch {
		case parent.Err() != nil: // canceled (the runner is closed, or the caller left): that says nothing of the job, so it records no result and no steady state
			return nil, parent.Err()
		case ctx.Err() != nil:
			c.abort = &abortErr{code: "Timeout", msg: "The run took longer than 10 minutes."}
		}
	}
	exec := c.exec
	exec.Ended = r.now()
	exec.CountImportedDeltas = exec.CountExports
	switch {
	case c.abort != nil:
		exec.State, exec.Error = "Failed", &repo.SyncErr{Code: c.abort.code, Message: c.abort.msg}
	case exec.CountEscrowed > 0:
		exec.State = "EntryLevelErrors"
	default:
		exec.State = "Succeeded"
	}
	r.finish(st, c, interval)
	return exec, nil
}

func (r *Runner) after(st *jobState, interval time.Duration) {
	r.mu.Lock()
	st.next = r.now().Add(interval)
	r.mu.Unlock()
}

// finish writes what a run did to the job and to the log, and works out when the next run is due.
func (r *Runner) finish(st *jobState, c *cycle, interval time.Duration) {
	exec, now := c.exec, c.exec.Ended
	var quarantine *repo.SyncQuarantine
	switch {
	case c.abort != nil && c.abort.quarantine:
		quarantine = &repo.SyncQuarantine{Reason: "EncounteredQuarantineException", Error: &repo.SyncErr{Code: c.abort.code, Message: c.abort.msg}}
	case c.abort != nil:
		if st.failed++; st.failed >= 3 {
			quarantine = &repo.SyncQuarantine{Reason: "EncounteredQuarantineException", Error: &repo.SyncErr{Code: c.abort.code, Message: c.abort.msg}}
		}
	case exec.CountEscrowed >= 10 && exec.CountEscrowed*2 >= exec.CountExports:
		quarantine = &repo.SyncQuarantine{Reason: "EncounteredEscrowProportionThreshold",
			Error: &repo.SyncErr{Code: "EscrowThreshold", Message: fmt.Sprintf("%d of %d entries failed.", exec.CountEscrowed, exec.CountExports)}}
	}
	if c.abort == nil {
		st.failed = 0
	}
	var next time.Time
	var snap repo.SyncRun
	// a run that was started before a restart of the job must not write the status or the schedule of the new epoch
	if !r.w.SyncJobRunAt(c.cfg.JobID, c.cfg.Epoch, func(sr *repo.SyncRun) {
		sr.Last = exec
		if exec.State == "Succeeded" {
			sr.LastSuccessful = exec
			if exec.CountExported == 0 {
				sr.LastSteady = now
				if sr.FirstSteady.IsZero() {
					sr.FirstSteady = now
				}
			}
		}
		if exec.CountExported > 0 {
			sr.LastWithExports = exec
		}
		if c.abort != nil {
			sr.FailedRuns++
		} else {
			sr.FailedRuns = 0
		}
		sr.Counts = c.counts()
		if quarantine != nil {
			quarantine.Began, quarantine.SeriesBegan, quarantine.SeriesCount = now, now, 1
			if q := sr.Quarantine; q != nil {
				quarantine.SeriesBegan, quarantine.SeriesCount = q.SeriesBegan, q.SeriesCount+1
			}
			quarantine.NextAttempt = now.Add(4 * interval)
			sr.Quarantine = quarantine
		} else if c.abort == nil {
			sr.Quarantine = nil
		}
		next = now.Add(interval)
		if sr.Quarantine != nil {
			next = sr.Quarantine.NextAttempt
		}
		snap = *sr
	}) {
		return
	}
	r.mu.Lock()
	if st.dueEpoch <= c.cfg.Epoch { // the timer has not seen a restart since: after one, the job is due at once, and the old deadline must not hold it back
		st.next, st.quarantined = next, snap.Quarantine != nil
	}
	r.mu.Unlock()
	msg := fmt.Sprintf("%s: %d read, %d to send, %d sent, %d failed", exec.State, exec.CountImported, exec.CountExports, exec.CountExported, exec.CountEscrowed)
	if exec.Error != nil {
		msg += ". " + exec.Error.Message
	}
	level := "info"
	if exec.State != "Succeeded" {
		level = "error"
	}
	r.log.Add(Entry{Time: now, Job: c.cfg.JobID, SP: c.cfg.ServicePrincipalID, Run: exec.ActivityID, Kind: "run", Level: level, Message: msg, Summary: &snap})
}

// intervalOf is the time between two runs: the setting of the runner, or the interval of the job. A time that cannot be read is the default.
func intervalOf(s repo.SyncSettings, cfg repo.SyncConfig) time.Duration {
	for _, text := range []string{s.Interval, cfg.Interval, repo.DefaultSyncInterval} {
		if text == "" {
			continue
		}
		if d, err := repo.ParseInterval(text); err == nil && d > 0 {
			return d
		}
	}
	return 40 * time.Minute
}

func guid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// ---- one run ----

type abortErr struct {
	code, msg  string
	quarantine bool // the job goes in quarantine at once
}

type cycle struct {
	r      *Runner
	cfg    repo.SyncConfig
	st     *jobState
	client *Client
	ctx    context.Context
	exec   *repo.SyncExecution
	abort  *abortErr
}

func (c *cycle) counts() map[string]int64 {
	n := map[string]int64{"User": 0, "Group": 0}
	for k := range c.st.links {
		if strings.HasPrefix(k, "User:") {
			n["User"]++
		} else {
			n["Group"]++
		}
	}
	return n
}

func (c *cycle) note(level, format string, args ...any) {
	c.r.log.Add(Entry{Job: c.cfg.JobID, SP: c.cfg.ServicePrincipalID, Run: c.exec.ActivityID, Kind: "note", Level: level, Message: fmt.Sprintf(format, args...)})
}

// call sends one request, and logs it. It sets c.abort when the run cannot go on: the endpoint cannot be reached, or it refuses the credentials.
func (c *cycle) call(object, method, path string, body any) (Result, bool) {
	if c.abort != nil || c.ctx.Err() != nil {
		return Result{}, false
	}
	res, err := c.client.Do(c.ctx, method, path, body)
	e := Entry{Job: c.cfg.JobID, SP: c.cfg.ServicePrincipalID, Run: c.exec.ActivityID, Kind: "call", Level: "info", Object: object, Method: method, Path: path, Status: res.Status, Millis: res.Millis}
	ok := true
	switch {
	case err != nil:
		e.Level, e.Message, ok = "error", err.Error(), false
		c.abort = &abortErr{code: "ConnectionFailed", msg: "Could not reach the SCIM endpoint: " + err.Error()}
	case res.Status == http.StatusUnauthorized || res.Status == http.StatusForbidden:
		e.Level, e.Message, ok = "error", cut(res.Body), false
		c.abort = &abortErr{code: "AuthenticationFailed", msg: fmt.Sprintf("The SCIM endpoint refused the credentials (%d).", res.Status), quarantine: true}
	case res.Status >= 400:
		e.Level, e.Message = "error", cut(res.Body)
	}
	c.r.log.Add(e)
	return res, ok
}

func cut(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

func (c *cycle) fail() { c.exec.CountEscrowed++ }

func quote(v any) string {
	s := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(text(v))
	return `"` + s + `"`
}

func (c *cycle) run() {
	syncAll := !strings.EqualFold(c.cfg.Secrets["SyncAll"], "false")
	data, everything, found := c.r.w.SyncSources(c.cfg.ServicePrincipalID, syncAll)
	if !found { // not an empty directory: the principal is gone, and the cleanup below would delete what the target has
		c.abort = &abortErr{code: "ServicePrincipalNotFound", msg: "The service principal of the job is gone."}
		return
	}
	exists := map[string]bool{}
	for _, u := range everything.Users {
		exists["User:"+u.ID] = true
	}
	for _, g := range everything.Groups {
		exists["Group:"+g.ID] = true
	}
	maps := mappingsOf(c.cfg.Schema)
	for _, kind := range []string{"User", "Group"} {
		objs := data.Users
		if kind == "Group" {
			objs = data.Groups
		}
		for _, m := range maps {
			if m.Source == kind {
				c.objects(kind, m, objs, exists)
				break
			}
		}
	}
}

// objects sends the objects of one kind: the new ones, the changed ones, and then what is gone.
func (c *cycle) objects(kind string, m mapping, objs []repo.SyncObject, exists map[string]bool) {
	// the scoping filter of the mapping: an object that does not pass is as if it was not assigned. One that was sent before is disabled (a user) or deleted (a group)
	// with the ones that left the scope in another way.
	if len(m.Scope) > 0 {
		var in []repo.SyncObject
		for _, o := range objs {
			ok, err := m.Scope.match(o.Attrs)
			if err != nil {
				c.fail()
				c.note("error", "%s %s: %v", kind, o.ID, err)
			}
			if ok {
				in = append(in, o)
			}
		}
		objs = in
	}
	c.exec.CountImported += int64(len(objs))
	c.exec.CountEntitled += int64(len(objs))
	c.exec.CountEntitledForProvisioning += int64(len(objs))
	seen := map[string]bool{}
	userTarget := func(id string) (string, bool) {
		lk := c.st.links["User:"+id]
		if lk == nil {
			return "", false
		}
		return lk.target, true
	}
	sort.SliceStable(objs, func(i, j int) bool { return objs[i].ID < objs[j].ID })
	for _, o := range objs {
		if c.abort != nil || c.ctx.Err() != nil {
			return
		}
		key := kind + ":" + o.ID
		seen[key] = true
		attrs := o.Attrs
		if kind == "Group" {
			attrs["members"] = o.Members
		}
		pairs, err := m.pairsOf(attrs)
		if err != nil {
			c.fail()
			c.note("error", "%s %s: %v", kind, o.ID, err)
			continue
		}
		var want map[string]bool // the members, for a group
		if kind == "Group" {
			want = m.membersOf(pairs, userTarget) // nil when the mapping has no members: they are not sent, and not kept
		}
		lk :=c.st.links[key]
		switch {
		case lk == nil && (m.Add || m.Update): // an Update-only mapping finds the object and updates it, but does not make it
			c.create(kind, m, o, pairs, want, userTarget)
		case lk != nil && m.Update:
			ops := diff(lk.st, pairs)
			ops = append(ops, memberOps(lk.members, want)...)
			if len(ops) == 0 {
				continue
			}
			c.exec.CountExports++
			if res, ok := c.call(o.ID, http.MethodPatch, m.Resource+"/"+url.PathEscape(lk.target), patchBody(ops)); ok && res.Status < 300 {
				lk.st, lk.members = stateOf(pairs), want
				c.exec.CountExported++
			} else if ok {
				c.fail()
				if res.Status == http.StatusNotFound { // the target lost the object: forget the ID, and the next run finds or makes it again
					delete(c.st.links, key)
				}
			}
		}
	}
	// what is gone from the scope
	var keys []string
	for k := range c.st.links {
		if strings.HasPrefix(k, kind+":") && !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		if c.abort != nil || c.ctx.Err() != nil {
			return
		}
		lk := c.st.links[key]
		id := strings.TrimPrefix(key, kind+":")
		switch {
		case !exists[key] && m.Delete, exists[key] && kind == "Group" && m.Delete:
			c.exec.CountExports++
			res, ok := c.call(id, http.MethodDelete, m.Resource+"/"+url.PathEscape(lk.target), nil)
			switch {
			case ok && (res.Status < 300 || res.Status == http.StatusNotFound):
				delete(c.st.links, key)
				c.exec.CountExported++
			case ok:
				c.fail()
			}
		case exists[key] && kind == "User" && m.Update && m.Delete && !strings.EqualFold(c.cfg.Secrets["SkipOutOfScopeDeletions"], "true") && lk.st["active"] != "false":
			// a user that is out of scope is disabled, not deleted (SkipOutOfScopeDeletions says if it is)
			c.exec.CountExports++
			res, ok := c.call(id, http.MethodPatch, m.Resource+"/"+url.PathEscape(lk.target), patchBody([]op{{Op: "Replace", Path: "active", Value: false}}))
			if ok && res.Status < 300 {
				lk.st["active"] = "false"
				c.exec.CountExported++
			} else if ok {
				c.fail()
			}
		}
	}
}

// create finds the object in the target by its matching attribute, and makes it when it is not there.
func (c *cycle) create(kind string, m mapping, o repo.SyncObject, pairs []pair, want map[string]bool, userTarget func(string) (string, bool)) {
	c.exec.CountExports++
	var target string
	for _, mp := range m.matching(pairs) { // in the order of the priority, up to the first that finds it
		filter := mp.Path + " eq " + quote(mp.Value)
		res, ok := c.call(o.ID, http.MethodGet, m.Resource+"?filter="+url.QueryEscape(filter), nil)
		if !ok {
			return
		}
		if res.Status >= 300 { // the lookup failed: it is not known that the object is missing, so it is not made. The next run looks again
			c.fail()
			return
		}
		if target = firstID(res.Body); target != "" {
			break
		}
	}
	if target != "" { // it is in the target already: make it the same (only when the mapping updates)
		if m.Update {
			ops := diff(state{}, pairs)
			if want != nil { // the target group may have members that the source does not: the mapping owns the list, so it replaces it
				var members []any
				for _, t := range sortedKeys(want) {
					members = append(members, map[string]any{"value": t})
				}
				ops = append(ops, op{Op: "Replace", Path: "members", Value: append([]any{}, members...)})
			}
			if res, ok := c.call(o.ID, http.MethodPatch, m.Resource+"/"+url.PathEscape(target), patchBody(ops)); !ok || res.Status >= 300 {
				if ok {
					c.fail()
				}
				return
			}
		}
	} else {
		if !m.Add { // an Update-only mapping does not make what the target does not have
			c.exec.CountExports--
			return
		}
		res, ok := c.call(o.ID, http.MethodPost, m.Resource, m.body(pairs, userTarget))
		if !ok {
			return
		}
		if res.Status >= 300 {
			c.fail()
			return
		}
		if target = idOf(res.Body); target == "" {
			c.fail()
			c.note("error", "%s %s: the answer of the SCIM endpoint has no id", kind, o.ID)
			return
		}
	}
	c.st.links[kind+":"+o.ID] = &link{target: target, st: stateOf(pairs), members: want}
	c.exec.CountExported++
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// memberOps gives the operations that turn the members that the target has into the ones that it should have.
func memberOps(have, want map[string]bool) []op {
	var add, remove []string
	for t := range want {
		if !have[t] {
			add = append(add, t)
		}
	}
	for t := range have {
		if !want[t] {
			remove = append(remove, t)
		}
	}
	sort.Strings(add)
	sort.Strings(remove)
	var ops []op
	if len(add) > 0 {
		var vals []any
		for _, t := range add {
			vals = append(vals, map[string]any{"value": t})
		}
		ops = append(ops, op{Op: "Add", Path: "members", Value: vals})
	}
	for _, t := range remove {
		ops = append(ops, op{Op: "Remove", Path: `members[value eq "` + t + `"]`})
	}
	return ops
}
