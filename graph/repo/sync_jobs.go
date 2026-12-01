package repo

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// The synchronization jobs of a service principal: /servicePrincipals/{id}/synchronization/jobs. A tool that sets up provisioning (a SCIM job, for
// example) sets the secrets (the address of the SCIM endpoint and its token), edits the schema, makes a job, starts it, and reads its status.
//
// This file holds the data: the jobs, their schema, the secrets, and the settings. The runner (package provision) reads it through SyncJobConfig and
// SyncDataFor, and writes what a run did through SyncJobRun. The shapes come from Microsoft Learn only: the real Graph could not be asked (the sample
// tenant has no permission for it, and answers 401). See docs/synchronization.md.

// Events that these make.
const (
	evSyncJobCreate = "syncjob.create" // a job was made (SyncJob, with its schema)
	evSyncJobState  = "syncjob.state"  // start, pause, or restart: SyncJob has the new state
	evSyncJobSchema = "syncjob.schema" // the schema of a job was replaced (SyncJob has it)
	evSyncJobDelete = "syncjob.delete" // a job is gone (SyncJob)
	evSyncSecrets   = "sync.secrets"   // the secrets of a service principal were set (SyncSecrets; no values when SyncRedacted)
	evSyncSettings  = "sync.settings"  // the settings of the runner changed (SyncCfg)
)

// The states of the schedule of a job. The status code follows from it (see syncCode).
const (
	SyncDisabled = "Disabled" // a new job: it is not started
	SyncActive   = "Active"
	SyncPaused   = "Paused"
)

// The actions on a job.
const (
	SyncStart   = "start"
	SyncPause   = "pause"
	SyncRestart = "restart"
)

// DefaultSyncInterval is the interval of a new job (ISO 8601). It is a guess from what Entra gives.
const DefaultSyncInterval = "PT40M"

// SyncJob is a synchronization job of a service principal.
type SyncJob struct {
	ID                 string `json:"id"`
	ServicePrincipalID string `json:"servicePrincipal"` // the object ID of the service principal
	TemplateID         string `json:"templateId"`
	State              string `json:"state"`           // the state of the schedule: Disabled, Active, or Paused
	Epoch              int    `json:"epoch,omitempty"` // a restart makes it one more: the runner starts over
	Schema             Object `json:"schema,omitempty"`

	// Run is what the runner did. It is in memory only: the log of the runs (sync-runs.jsonl) is what stays.
	Run *SyncRun `json:"-"`
}

// SyncSettings are the settings of the runner. They are not Graph: a person sets them through the admin API.
type SyncSettings struct {
	// SecretsInMemoryOnly keeps the secrets of the service principals (the token) in memory. They are not in the state file, and they are gone after a
	// restart. Without it they are in the history, in plain text: dollycli is for development on one machine.
	SecretsInMemoryOnly bool `json:"secretsInMemoryOnly"`
	// Interval is the time between two runs of every job, in place of the interval of the job: 5s, 1m, or PT1M. Empty uses the interval of the job.
	Interval string `json:"interval,omitempty"`
}

// SyncExecution is one run of a job, as synchronizationTaskExecution has it.
type SyncExecution struct {
	ActivityID                   string    `json:"activityIdentifier"`
	Began                        time.Time `json:"timeBegan"`
	Ended                        time.Time `json:"timeEnded"`
	State                        string    `json:"state"` // Succeeded, Failed, or EntryLevelErrors
	CountEntitled                int64     `json:"countEntitled"`
	CountEntitledForProvisioning int64     `json:"countEntitledForProvisioning"`
	CountEscrowed                int64     `json:"countEscrowed"`
	CountExported                int64     `json:"countExported"`
	CountExports                 int64     `json:"countExports"`
	CountImported                int64     `json:"countImported"`
	CountImportedDeltas          int64     `json:"countImportedDeltas"`
	Error                        *SyncErr  `json:"error,omitempty"`
}

// SyncErr is the error of a run.
type SyncErr struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// SyncQuarantine is why a job is in quarantine.
type SyncQuarantine struct {
	Began       time.Time `json:"currentBegan"`
	SeriesBegan time.Time `json:"seriesBegan"`
	SeriesCount int64     `json:"seriesCount"`
	NextAttempt time.Time `json:"nextAttempt"`
	Reason      string    `json:"reason"`
	Error       *SyncErr  `json:"error,omitempty"`
}

// SyncRun is the state that the runner keeps for a job.
type SyncRun struct {
	Last, LastSuccessful, LastWithExports *SyncExecution
	FirstSteady, LastSteady               time.Time
	FailedRuns                            int64
	Quarantine                            *SyncQuarantine
	Counts                                map[string]int64 // by the type of the object: User, Group
}

const syncNever = "0001-01-01T00:00:00Z"

func timeText(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func (e *SyncExecution) object() any {
	if e == nil {
		return nil
	}
	o := Object{
		"activityIdentifier": e.ActivityID, "state": e.State, "timeBegan": timeText(e.Began), "timeEnded": timeText(e.Ended),
		"countEntitled": e.CountEntitled, "countEntitledForProvisioning": e.CountEntitledForProvisioning, "countEscrowed": e.CountEscrowed,
		"countEscrowedRaw": e.CountEscrowed, "countExported": e.CountExported, "countExports": e.CountExports, "countImported": e.CountImported,
		"countImportedDeltas": e.CountImportedDeltas, "countImportedReferenceDeltas": int64(0), "error": nil,
	}
	if e.Error != nil {
		o["error"] = Object{"code": e.Error.Code, "message": e.Error.Message, "tenantActionable": false, "reportableIdentifier": nil}
	}
	return o
}

func (q *SyncQuarantine) object() any {
	if q == nil {
		return nil
	}
	o := Object{
		"currentBegan": timeText(q.Began), "seriesBegan": timeText(q.SeriesBegan), "seriesCount": q.SeriesCount, "nextAttempt": timeText(q.NextAttempt),
		"reason": q.Reason, "error": nil,
	}
	if q.Error != nil {
		o["error"] = Object{"code": q.Error.Code, "message": q.Error.Message, "tenantActionable": false, "reportableIdentifier": nil}
	}
	return o
}

// syncSecretKeys are the keys that a secret can have (the enum synchronizationSecret of Learn).
var syncSecretKeys = []string{"None", "UserName", "Password", "SecretToken", "AppKey", "BaseAddress", "ClientIdentifier", "ClientSecret", "SingleSignOnType", "Sandbox", "Url",
	"Domain", "ConsumerKey", "ConsumerSecret", "TokenKey", "TokenExpiration", "Oauth2AccessToken", "Oauth2AccessTokenCreationTime", "Oauth2RefreshToken", "SyncAll",
	"InstanceName", "Oauth2ClientId", "Oauth2ClientSecret", "CompanyId", "UpdateKeyOnSoftDelete", "SynchronizationSchedule", "SystemOfRecord", "SandboxName", "EnforceDomain",
	"SyncNotificationSettings", "SkipOutOfScopeDeletions", "Oauth2AuthorizationCode", "Oauth2RedirectUri", "ApplicationTemplateIdentifier", "Oauth2TokenExchangeUri",
	"Oauth2AuthorizationUri", "AuthenticationType", "Server", "PerformInboundEntitlementGrants", "HardDeletesEnabled", "SyncAgentCompatibilityKey", "SyncAgentADContainers",
	"ValidateDomain", "TestReferences", "ConnectionString"}

// syncTemplateObject gives the template scim, with its default schema.
func syncTemplateObject() Object {
	return Object{"id": "scim", "factoryTag": "CustomSCIM", "schema": defaultSCIMSchema(), "metadata": []any{}}
}

func (w *World) syncCode(j *SyncJob) string {
	switch {
	case j.State == SyncPaused:
		return "Paused"
	case j.State != SyncActive || w.syncSecret(j.ServicePrincipalID, "BaseAddress") == "":
		return "NotConfigured"
	case j.Run != nil && j.Run.Quarantine != nil:
		return "Quarantine"
	case j.Run != nil && j.Run.Last != nil:
		return "Active"
	}
	return "NotRun"
}

// syncJobObject gives a job as Graph writes it. Call it with the lock held.
func (w *World) syncJobObject(j *SyncJob) Object {
	run := j.Run
	if run == nil {
		run = &SyncRun{}
	}
	counts := []any{}
	keys := make([]string, 0, len(run.Counts))
	for k := range run.Counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		counts = append(counts, Object{"key": k, "value": run.Counts[k]})
	}
	steady := func(t time.Time) any {
		if t.IsZero() {
			return syncNever
		}
		return timeText(t)
	}
	return Object{
		"id":         j.ID,
		"templateId": j.TemplateID,
		"schedule":   Object{"expiration": nil, "interval": DefaultSyncInterval, "state": j.State},
		"status": Object{
			"code": w.syncCode(j), "countSuccessiveCompleteFailures": run.FailedRuns, "escrowsPruned": false,
			"synchronizedEntryCountByType": counts, "troubleshootingUrl": nil, "quarantine": run.Quarantine.object(), "progress": []any{},
			"steadyStateFirstAchievedTime": steady(run.FirstSteady), "steadyStateLastAchievedTime": steady(run.LastSteady),
			"lastExecution": run.Last.object(), "lastSuccessfulExecution": run.LastSuccessful.object(),
			"lastSuccessfulExecutionWithExports": run.LastWithExports.object(),
		},
		"synchronizationJobSettings": []any{},
	}
}

// syncJob finds a job of a service principal. Call it with the lock held.
func (w *World) syncJob(sp *ServicePrincipal, id string) (int, *SyncJob) {
	i := slices.IndexFunc(w.SyncJobs, func(j *SyncJob) bool { return isID(j.ServicePrincipalID, sp.ID) && isID(j.ID, id) })
	if i < 0 {
		return -1, nil
	}
	return i, w.SyncJobs[i]
}

func (w *World) syncSecret(spID, key string) string {
	return w.syncSecrets[strings.ToLower(spID)][key]
}

// syncJobOf finds a service principal and one of its jobs, or says what is not there. Call it with the lock held.
func (w *World) syncJobOf(spID, jobID string) (*ServicePrincipal, *SyncJob, *apiError) {
	sp := w.sps[strings.ToLower(spID)]
	if sp == nil {
		return nil, nil, notFound("servicePrincipal", spID)
	}
	_, j := w.syncJob(sp, jobID)
	if j == nil {
		return nil, nil, notFound("synchronizationJob", jobID)
	}
	return sp, j, nil
}

// SyncTemplates lists the synchronization templates of a service principal.
func (w *World) SyncTemplates(spID string) ([]Object, *apiError) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.sps[strings.ToLower(spID)] == nil {
		return nil, notFound("servicePrincipal", spID)
	}
	return []Object{syncTemplateObject()}, nil
}

// ListSyncJobs lists the synchronization jobs of a service principal.
func (w *World) ListSyncJobs(spID string) ([]Object, *apiError) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	sp := w.sps[strings.ToLower(spID)]
	if sp == nil {
		return nil, notFound("servicePrincipal", spID)
	}
	items := []Object{}
	for _, j := range w.SyncJobs {
		if isID(j.ServicePrincipalID, sp.ID) {
			items = append(items, w.syncJobObject(j))
		}
	}
	return items, nil
}

// GetSyncJob gives one synchronization job of a service principal.
func (w *World) GetSyncJob(spID, jobID string) (Object, *apiError) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	_, j, e := w.syncJobOf(spID, jobID)
	if e != nil {
		return nil, e
	}
	return w.syncJobObject(j), nil
}

// CreateSyncJob makes a job from a template. It needs templateId. The job has the schema of the template, and is not started: its schedule is Disabled and its
// status NotConfigured.
func (w *World) CreateSyncJob(spID string, props map[string]any, a Actor) (Object, *apiError) {
	if e := checkProps(props, map[string]propKind{"templateId": kString}, "synchronizationJob"); e != nil {
		return nil, e
	}
	templateID := str(props["templateId"])
	if templateID == "" {
		return nil, missing("templateId")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	sp := w.sps[strings.ToLower(spID)]
	if sp == nil {
		return nil, notFound("servicePrincipal", spID)
	}
	tmpl := syncTemplateObject()
	if !strings.EqualFold(str(tmpl["id"]), templateID) {
		return nil, badRequest("The synchronization template '%s' was not found for the service principal '%s'.", templateID, sp.ID)
	}
	templateID = str(tmpl["id"])
	j := &SyncJob{ID: templateID + "." + strings.ReplaceAll(newGUID(), "-", "") + "." + newGUID(), ServicePrincipalID: sp.ID, TemplateID: templateID, State: SyncDisabled,
		Schema: tmpl["schema"].(Object)}
	w.SyncJobs = append(w.SyncJobs, j)
	w.record(Event{Type: evSyncJobCreate, Actor: a, SyncJob: j.forEvent(), PrincipalName: sp.Name})
	return w.syncJobObject(j), nil
}

// forEvent copies a job for an event, so that a later change of the job does not change the event.
func (j *SyncJob) forEvent() *SyncJob {
	cp := *j
	cp.Run = nil
	if j.Schema != nil {
		cp.Schema = deepCopy(j.Schema)
	}
	return &cp
}

// SetSyncJob does start, pause, or restart on a job. start and restart make the schedule Active, and pause makes it Paused. A start takes a job out of
// quarantine. A restart also tells the runner to start over: it processes every object again.
func (w *World) SetSyncJob(spID, jobID, action string, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	sp, j, e := w.syncJobOf(spID, jobID)
	if e != nil {
		return e
	}
	switch action {
	case SyncPause:
		j.State = SyncPaused
	case SyncRestart:
		j.State = SyncActive
		j.Epoch++
		j.Run = nil
	default:
		j.State = SyncActive
		if j.Run != nil {
			j.Run.Quarantine = nil
		}
	}
	w.record(Event{Type: evSyncJobState, Actor: a, SyncJob: j.forEvent(), PrincipalName: sp.Name, Field: action})
	return nil
}

// DeleteSyncJob takes a job away.
func (w *World) DeleteSyncJob(spID, jobID string, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	sp, j, e := w.syncJobOf(spID, jobID)
	if e != nil {
		return e
	}
	gone := j.forEvent()
	w.SyncJobs = slices.DeleteFunc(w.SyncJobs, func(x *SyncJob) bool { return x == j })
	w.record(Event{Type: evSyncJobDelete, Actor: a, SyncJob: gone, PrincipalName: sp.Name})
	return nil
}

// ---- the schema ----

// GetSyncSchema gives the schema of a job.
func (w *World) GetSyncSchema(spID, jobID string) (Object, *apiError) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	_, j, e := w.syncJobOf(spID, jobID)
	if e != nil {
		return nil, e
	}
	return deepCopy(j.Schema), nil
}

// SetSyncSchema changes the schema of a job. replace says that the body is the whole schema (PUT, as Learn has it): directories and synchronizationRules that it
// leaves out are empty. Without it (PATCH) only what the body has changes.
func (w *World) SetSyncSchema(spID, jobID string, props map[string]any, replace bool, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	sp, j, e := w.syncJobOf(spID, jobID)
	if e != nil {
		return e
	}
	next := deepCopy(j.Schema)
	if replace {
		next = Object{"id": next["id"], "directories": []any{}, "synchronizationRules": []any{}}
	}
	for k, v := range deepCopy(props) {
		switch {
		case k == "id" || k == "version" || strings.HasPrefix(k, "@"):
		case k == "directories" || k == "synchronizationRules":
			next[k] = v
		default:
			return badRequest("Property '%s' does not exist as declared property or extension property.", k)
		}
	}
	if e := checkSyncSchema(next); e != nil {
		return e
	}
	next["version"] = newGUID()
	j.Schema = next
	w.record(Event{Type: evSyncJobSchema, Actor: a, SyncJob: j.forEvent(), PrincipalName: sp.Name})
	return nil
}

// ---- the secrets ----

// PutSyncSecrets sets the secrets of a service principal (the body is {"value": [{"key": ..., "value": ...}]}), and replaces the ones it had. In the setting
// SecretsInMemoryOnly the values are not in the history, and they are gone after a restart.
func (w *World) PutSyncSecrets(spID string, props map[string]any, a Actor) *apiError {
	if e := checkProps(props, map[string]propKind{"value": kList}, "synchronization"); e != nil {
		return e
	}
	list, _ := props["value"].([]any)
	secrets := map[string]string{}
	for _, item := range list {
		pair, ok := item.(map[string]any)
		if !ok {
			return badRequest("Invalid value specified for property 'value' of resource 'synchronization'.")
		}
		if e := checkProps(pair, map[string]propKind{"key": kString, "value": kString}, "synchronizationSecretKeyStringValuePair"); e != nil {
			return e
		}
		key := str(pair["key"])
		if key == "" {
			return missing("key")
		}
		i := slices.IndexFunc(syncSecretKeys, func(k string) bool { return strings.EqualFold(k, key) })
		if i < 0 {
			return badRequest("The key '%s' is not a synchronization secret.", key)
		}
		secrets[syncSecretKeys[i]] = str(pair["value"])
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	sp := w.sps[strings.ToLower(spID)]
	if sp == nil {
		return notFound("servicePrincipal", spID)
	}
	w.saveSyncSecrets(sp, secrets, a)
	return nil
}

// saveSyncSecrets sets the secrets and writes the event. Call it with the lock held.
func (w *World) saveSyncSecrets(sp *ServicePrincipal, secrets map[string]string, a Actor) {
	ev := Event{Type: evSyncSecrets, Actor: a, PrincipalName: sp.Name, SyncSP: sp.ID, SyncSecrets: secrets}
	if w.syncSettings.SecretsInMemoryOnly {
		ev.SyncRedacted = true
		ev.SyncSecrets = map[string]string{}
		for k := range secrets {
			ev.SyncSecrets[k] = ""
		}
	}
	w.setSyncSecrets(sp.ID, secrets)
	w.record(ev)
}

// MergeSyncSecrets changes some of the secrets and keeps the others. A key with an empty value is taken away. This is not a Graph call (the call of Graph replaces
// all of them, and the portal does not know the values): the admin API uses it.
func (w *World) MergeSyncSecrets(spID string, changes map[string]string, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	sp := w.sps[strings.ToLower(spID)]
	if sp == nil {
		return notFound("servicePrincipal", spID)
	}
	secrets := map[string]string{}
	for k, v := range w.syncSecrets[strings.ToLower(sp.ID)] {
		secrets[k] = v
	}
	for key, v := range changes {
		i := slices.IndexFunc(syncSecretKeys, func(k string) bool { return strings.EqualFold(k, key) })
		if i < 0 {
			return badRequest("The key '%s' is not a synchronization secret.", key)
		}
		if v == "" {
			delete(secrets, syncSecretKeys[i])
		} else {
			secrets[syncSecretKeys[i]] = v
		}
	}
	w.saveSyncSecrets(sp, secrets, a)
	return nil
}

// SyncValues gives the values of the secrets that are settings and not credentials (the address, the scope, and the flag of the deletions). The token and the others
// are never given.
func (w *World) SyncValues(spID string) map[string]string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := map[string]string{}
	for _, k := range []string{"BaseAddress", "SyncAll", "SkipOutOfScopeDeletions"} {
		if v := w.syncSecrets[strings.ToLower(spID)][k]; v != "" {
			out[k] = v
		}
	}
	return out
}

func (w *World) setSyncSecrets(spID string, secrets map[string]string) {
	if w.syncSecrets == nil {
		w.syncSecrets = map[string]map[string]string{}
	}
	w.syncSecrets[strings.ToLower(spID)] = secrets
}

// SyncSecretKeys gives the keys of the secrets of a service principal, sorted. The values are not given.
func (w *World) SyncSecretKeys(spID string) []string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	keys := make([]string, 0)
	for k := range w.syncSecrets[strings.ToLower(spID)] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ---- the settings ----

// SyncSettingsNow gives the settings of the runner.
func (w *World) SyncSettingsNow() SyncSettings {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.syncSettings
}

// SetSyncSettings changes the settings of the runner. The values that the history has kept stay in it (it is only ever added to): turning on SecretsInMemoryOnly
// stops new values from going in.
func (w *World) SetSyncSettings(s SyncSettings, a Actor) *apiError {
	if s.Interval != "" {
		if d, err := ParseInterval(s.Interval); err != nil || d <= 0 {
			return badRequest("The interval '%s' is not a duration. Use 5s, 1m, or PT1M.", s.Interval)
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.syncSettings = s
	cp := s
	w.record(Event{Type: evSyncSettings, Actor: a, SyncCfg: &cp})
	return nil
}

// ---- what the runner reads and writes ----

// SyncJobRef is a job that the runner may run.
type SyncJobRef struct {
	ID, ServicePrincipalID string
	Epoch                  int
	Quarantined            bool
}

// SyncActiveJobs lists the jobs that are started (their schedule is Active).
func (w *World) SyncActiveJobs() []SyncJobRef {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []SyncJobRef
	for _, j := range w.SyncJobs {
		if j.State == SyncActive {
			out = append(out, SyncJobRef{ID: j.ID, ServicePrincipalID: j.ServicePrincipalID, Epoch: j.Epoch, Quarantined: j.Run != nil && j.Run.Quarantine != nil})
		}
	}
	return out
}

// SyncConfig is what a run of a job needs: the secrets and the schema.
type SyncConfig struct {
	JobID, ServicePrincipalID, ServicePrincipalName string
	Epoch                                           int
	State                                           string
	Interval                                        string // of the job (ISO 8601)
	Secrets                                         map[string]string
	Schema                                          Object
}

// SyncJobConfig gives a copy of what a run of a job needs.
func (w *World) SyncJobConfig(jobID string) (SyncConfig, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	for _, j := range w.SyncJobs {
		if !isID(j.ID, jobID) {
			continue
		}
		cfg := SyncConfig{JobID: j.ID, ServicePrincipalID: j.ServicePrincipalID, Epoch: j.Epoch, State: j.State, Interval: DefaultSyncInterval, Schema: deepCopy(j.Schema),
			Secrets: map[string]string{}}
		for k, v := range w.syncSecrets[strings.ToLower(j.ServicePrincipalID)] {
			cfg.Secrets[k] = v
		}
		if sp := w.sps[strings.ToLower(j.ServicePrincipalID)]; sp != nil {
			cfg.ServicePrincipalName = sp.Name
		}
		return cfg, true
	}
	return SyncConfig{}, false
}

// SyncObject is an object of the source directory: its ID and the attributes that the mappings read (the names of the properties of Graph, and objectId).
type SyncObject struct {
	ID      string
	Attrs   Object
	Members []string // of a group: the IDs of the users
}

// SyncData is the users and the groups that a job provisions.
type SyncData struct{ Users, Groups []SyncObject }

// SyncDataFor gives the users and groups in the scope of a service principal. all gives every user and every group. Without it only the users and the groups that
// are assigned to the service principal are in it (and the users of an assigned group), as in Entra.
func (w *World) SyncDataFor(spID string, all bool) SyncData {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.syncDataLocked(spID, all)
}

// SyncSources gives, under one lock, the data in the scope of a service principal and every user and group (the second tells what still exists). found is false
// when the service principal is gone: the data is then empty because the principal is not there, not because the directory is empty.
func (w *World) SyncSources(spID string, all bool) (scoped, everything SyncData, found bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.sps[strings.ToLower(spID)] == nil {
		return SyncData{}, SyncData{}, false
	}
	return w.syncDataLocked(spID, all), w.syncDataLocked(spID, true), true
}

// syncDataLocked is SyncDataFor with w.mu held.
func (w *World) syncDataLocked(spID string, all bool) SyncData {
	sp := w.sps[strings.ToLower(spID)]
	var data SyncData
	if sp == nil {
		return data
	}
	userIDs := map[string]bool{}
	groupIDs := map[string]bool{}
	if all {
		for _, u := range w.Users {
			userIDs[strings.ToLower(str(u["id"]))] = true
		}
		for _, g := range w.Groups {
			groupIDs[strings.ToLower(g.ID)] = true
		}
	} else {
		for _, as := range w.Assignments {
			if !isID(as.ResourceID, sp.ID) {
				continue
			}
			switch as.PrincipalType {
			case PrincipalUser:
				userIDs[strings.ToLower(as.PrincipalID)] = true
			case PrincipalGroup:
				if g := w.groups[strings.ToLower(as.PrincipalID)]; g != nil {
					groupIDs[strings.ToLower(g.ID)] = true
					for _, m := range g.Members {
						if w.users[strings.ToLower(m)] != nil {
							userIDs[strings.ToLower(m)] = true
						}
					}
				}
			}
		}
	}
	for _, u := range w.Users {
		if !userIDs[strings.ToLower(str(u["id"]))] {
			continue
		}
		attrs := deepCopy(u)
		attrs["objectId"], attrs["IsSoftDeleted"] = str(u["id"]), false
		data.Users = append(data.Users, SyncObject{ID: str(u["id"]), Attrs: attrs})
	}
	for _, g := range w.Groups {
		if !groupIDs[strings.ToLower(g.ID)] {
			continue
		}
		var members []string
		for _, m := range g.Members {
			if userIDs[strings.ToLower(m)] && w.users[strings.ToLower(m)] != nil {
				members = append(members, m)
			}
		}
		attrs := Object{"objectId": g.ID, "id": g.ID, "displayName": g.Name, "mailNickname": g.MailNickname, "description": g.Description, "IsSoftDeleted": false}
		data.Groups = append(data.Groups, SyncObject{ID: g.ID, Attrs: attrs, Members: members})
	}
	return data
}

// SyncJobRun changes the state that the runner keeps for a job, with the lock held. It does nothing for a job that is gone.
func (w *World) SyncJobRun(jobID string, fn func(*SyncRun)) {
	w.syncJobRun(jobID, -1, fn)
}

// SyncJobRunAt is SyncJobRun for a run of the given epoch. It does nothing, and says false, when the job was restarted since (its epoch is another): the result
// of the old run must not touch the status of the new one.
func (w *World) SyncJobRunAt(jobID string, epoch int, fn func(*SyncRun)) bool {
	return w.syncJobRun(jobID, epoch, fn)
}

func (w *World) syncJobRun(jobID string, epoch int, fn func(*SyncRun)) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, j := range w.SyncJobs {
		if isID(j.ID, jobID) {
			if epoch >= 0 && j.Epoch != epoch {
				return false
			}
			if j.Run == nil {
				j.Run = &SyncRun{}
			}
			fn(j.Run)
			return true
		}
	}
	return false
}

// ---- the history ----

func syncJobEventText(e Event) (string, bool) {
	switch e.Type {
	case evSyncSecrets:
		keys := make([]string, 0, len(e.SyncSecrets))
		for k := range e.SyncSecrets {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		where := ""
		if e.SyncRedacted {
			where = " (the values are in memory only)"
		}
		return fmt.Sprintf("Set the synchronization secrets of %s: %s%s", e.PrincipalName, strings.Join(keys, ", "), where), true
	case evSyncSettings:
		if e.SyncCfg == nil {
			return "", false
		}
		return fmt.Sprintf("Changed the settings of the synchronization runner: secrets in memory only %t, interval %q", e.SyncCfg.SecretsInMemoryOnly, e.SyncCfg.Interval), true
	}
	if e.SyncJob == nil {
		return "", false
	}
	switch e.Type {
	case evSyncJobCreate:
		return fmt.Sprintf("Made the synchronization job %s of %s (template %s)", e.SyncJob.ID, e.PrincipalName, e.SyncJob.TemplateID), true
	case evSyncJobState:
		return fmt.Sprintf("Did %s on the synchronization job %s of %s: the schedule is %s", e.Field, e.SyncJob.ID, e.PrincipalName, e.SyncJob.State), true
	case evSyncJobSchema:
		return fmt.Sprintf("Changed the schema of the synchronization job %s of %s", e.SyncJob.ID, e.PrincipalName), true
	case evSyncJobDelete:
		return fmt.Sprintf("Deleted the synchronization job %s of %s", e.SyncJob.ID, e.PrincipalName), true
	}
	return "", false
}

func (w *World) applySyncJobEvent(e Event) bool {
	switch e.Type {
	case evSyncJobCreate:
		if e.SyncJob != nil {
			w.SyncJobs = append(w.SyncJobs, e.SyncJob.forEvent())
		}
	case evSyncJobState:
		if e.SyncJob != nil {
			for _, j := range w.SyncJobs {
				if isID(j.ID, e.SyncJob.ID) {
					j.State, j.Epoch = e.SyncJob.State, e.SyncJob.Epoch
				}
			}
		}
	case evSyncJobSchema:
		if e.SyncJob != nil {
			for _, j := range w.SyncJobs {
				if isID(j.ID, e.SyncJob.ID) {
					j.Schema = deepCopy(e.SyncJob.Schema)
				}
			}
		}
	case evSyncJobDelete:
		if e.SyncJob != nil {
			w.SyncJobs = slices.DeleteFunc(w.SyncJobs, func(j *SyncJob) bool { return isID(j.ID, e.SyncJob.ID) })
		}
	case evSyncSecrets:
		if e.SyncRedacted {
			delete(w.syncSecrets, strings.ToLower(e.SyncSP)) // the values were never saved: after a restart there are none
		} else {
			w.setSyncSecrets(e.SyncSP, e.SyncSecrets)
		}
	case evSyncSettings:
		if e.SyncCfg != nil {
			w.syncSettings = *e.SyncCfg
		}
	default:
		return false
	}
	return true
}
