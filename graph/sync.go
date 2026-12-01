package graph

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/withholm/dolly-cli/graph/api"
	"github.com/withholm/dolly-cli/graph/provision"
	"github.com/withholm/dolly-cli/graph/scimserver"
	"github.com/withholm/dolly-cli/graph/repo"
)

// The synchronization jobs: the Graph routes are in api/sync_jobs.go and the data in repo/sync_jobs.go. This file is what runs them (package provision) and the
// admin API that is not Graph: the settings of the runner, a run on demand, and the log of the runs.

// syncRuntime makes the runner and its log when they are first needed, and starts it. Most servers never start a job, so most servers never have it.
func (s *Server) syncRuntime() *provision.Runner {
	s.syncOnce.Do(func() {
		log, err := provision.OpenLog(s.world.Dir(), provision.MaxLogEntries)
		if err != nil {
			slog.Error("Dolly cannot open the log of the synchronization runs. It keeps the log in memory.", "error", err)
			log, _ = provision.OpenLog("", provision.MaxLogEntries)
		}
		s.runner = provision.New(s.world, log, provision.Options{Tick: s.opt.SyncTick})
		s.runner.Start()
	})
	return s.runner
}

// syncBackend is what api.SyncJobsBackend needs: the world, and what only the server can do.
type syncBackend struct {
	*World
	s *Server
}

// SetSyncJob does the action, and makes sure that the runner is there to run the job.
func (b syncBackend) SetSyncJob(spID, jobID, action string, a Actor) *apiError {
	e := b.World.SetSyncJob(spID, jobID, action, a)
	if e == nil && action != "pause" {
		b.s.syncRuntime()
	}
	return e
}

// ValidateSyncCredentials asks the SCIM endpoint for one user, with the credentials in the body or the saved ones (useSavedCredentials).
func (b syncBackend) ValidateSyncCredentials(spID, jobID string, props map[string]any) *apiError {
	if _, e := b.World.GetSyncJob(spID, jobID); e != nil {
		return e
	}
	cfg, _ := b.World.SyncJobConfig(jobID)
	secrets := cfg.Secrets
	if use, _ := props["useSavedCredentials"].(bool); !use {
		secrets = map[string]string{}
		list, _ := props["credentials"].([]any)
		for _, item := range list {
			if pair, ok := item.(map[string]any); ok {
				if k, _ := pair["key"].(string); k != "" {
					secrets[k], _ = pair["value"].(string)
				}
			}
		}
	}
	if secrets["BaseAddress"] == "" {
		return badRequest("The credentials have no BaseAddress.")
	}
	c, err := provision.NewClient(secrets["BaseAddress"], secrets["SecretToken"])
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err = c.Validate(ctx)
	}
	if err != nil {
		return badRequest("Credential validation failed: %s", err.Error())
	}
	return nil
}

func (s *Server) syncMount() api.Resource { return api.SynchronizationJobs(syncBackend{s.world, s}) }

// ---- the admin API ----

func (s *Server) syncAdminRoutes() {
	a := s.admin
	s.scimAdminRoutes()
	a.HandleFunc("GET /sync", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"settings": s.world.SyncSettingsNow(), "maxLogEntries": provision.MaxLogEntries, "scimUrl": s.scimURL()})
	})
	a.HandleFunc("PUT /sync", func(w http.ResponseWriter, r *http.Request) {
		var st SyncSettings
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&st); err != nil {
			writeError(w, badRequest("The body must be {\"secretsInMemoryOnly\": true or false, \"interval\": \"\" or a time like 5s}."))
			return
		}
		if e := s.world.SetSyncSettings(st, adminActor); e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, s.world.SyncSettingsNow())
	})
	// the jobs of every service principal, with the keys of their secrets (not the values)
	a.HandleFunc("GET /sync/jobs", func(w http.ResponseWriter, _ *http.Request) {
		out := []map[string]any{}
		for _, sp := range s.world.ListServicePrincipals() {
			id, _ := sp["id"].(string)
			jobs, _ := s.world.ListSyncJobs(id)
			for _, j := range jobs {
				out = append(out, map[string]any{"servicePrincipal": id, "displayName": sp["displayName"], "secrets": s.world.SyncSecretKeys(id), "values": s.world.SyncValues(id), "job": j})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"jobs": out})
	})
	// Change some secrets and keep the others ({"BaseAddress": "...", "SyncAll": "False"}; "" takes a key away). The Graph call replaces all of them, and a page that
	// does not know the token could not use it.
	a.HandleFunc("PATCH /sync/service-principals/{id}/secrets", func(w http.ResponseWriter, r *http.Request) {
		var changes map[string]string
		if err := json.NewDecoder(r.Body).Decode(&changes); err != nil || changes == nil {
			writeError(w, badRequest("The body must be an object of keys and values, for example {\"BaseAddress\": \"http://localhost:5000/scim\"}. An empty value takes a key away."))
			return
		}
		if e := s.world.MergeSyncSecrets(r.PathValue("id"), changes, adminActor); e != nil {
			writeError(w, e)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// run a job now, and wait for it: a test does not wait for the timer
	a.HandleFunc("POST /sync/jobs/{jobId}/run", func(w http.ResponseWriter, r *http.Request) {
		exec, err := s.syncRuntime().RunNow(r.Context(), r.PathValue("jobId"))
		switch {
		case errors.Is(err, provision.ErrNoJob):
			writeError(w, api.NotFound("synchronizationJob", r.PathValue("jobId")))
		case errors.Is(err, provision.ErrBusy):
			writeError(w, apiErr(http.StatusConflict, "Conflict", err.Error()))
		case err != nil:
			writeError(w, badRequest("%s", err.Error()))
		default:
			writeJSON(w, http.StatusOK, exec)
		}
	})
	a.HandleFunc("GET /sync/runs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		log := s.syncRuntime().Log()
		writeJSON(w, http.StatusOK, map[string]any{
			"entries": log.Query(q.Get("job"), q.Get("kind"), q.Get("run"), limit), "total": log.Len(), "max": provision.MaxLogEntries, "kept": s.world.Dir() != "",
		})
	})
	a.HandleFunc("DELETE /sync/runs", func(w http.ResponseWriter, _ *http.Request) {
		s.syncRuntime().Log().Clear()
		w.WriteHeader(http.StatusNoContent)
	})
}

// ScimPath is where dollycli is a SCIM server itself (package scimserver): a job can use it as its BaseAddress, to provision to dollycli with no app of the user.
const ScimPath = "/dolly-scim/v2"

// scimURL is the BaseAddress for the SCIM target. It is empty until the server knows its own address.
func (s *Server) scimURL() string {
	if s.graphURL == "" {
		return ""
	}
	return strings.TrimSuffix(s.graphURL, BasePath) + ScimPath
}

// scimAdminRoutes is the admin API of the SCIM target: what it holds, what it was sent, and a way to empty it.
func (s *Server) scimAdminRoutes() {
	a := s.admin
	list := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			docs, total, _ := s.scim.Store.List(name, r.URL.Query().Get("filter"), 1, scimserver.MaxCount)
			writeJSON(w, http.StatusOK, map[string]any{"totalResults": total, "resources": docs})
		}
	}
	a.HandleFunc("GET /sync/target", func(w http.ResponseWriter, _ *http.Request) {
		users, groups := s.scim.Store.Counts()
		writeJSON(w, http.StatusOK, map[string]any{"url": s.scimURL(), "users": users, "groups": groups})
	})
	a.HandleFunc("GET /sync/target/users", list("Users"))
	a.HandleFunc("GET /sync/target/groups", list("Groups"))
	a.HandleFunc("GET /sync/target/requests", func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		writeJSON(w, http.StatusOK, map[string]any{"requests": s.scim.Store.Requests(limit)})
	})
	a.HandleFunc("DELETE /sync/target", func(w http.ResponseWriter, _ *http.Request) {
		s.scim.Store.Reset()
		w.WriteHeader(http.StatusNoContent)
	})
}

// SyncSettings are the settings of the runner.
type SyncSettings = repo.SyncSettings
