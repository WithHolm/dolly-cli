package api

import "net/http"

// SyncJobsBackend is what the synchronization jobs of a service principal need from the data.
type SyncJobsBackend interface {
	SyncTemplates(spID string) ([]Object, *Error)
	ListSyncJobs(spID string) ([]Object, *Error)
	GetSyncJob(spID, jobID string) (Object, *Error)
	CreateSyncJob(spID string, props map[string]any, a Actor) (Object, *Error)
	// SetSyncJob does one of the actions start, pause, and restart.
	SetSyncJob(spID, jobID, action string, a Actor) *Error
	DeleteSyncJob(spID, jobID string, a Actor) *Error
	GetSyncSchema(spID, jobID string) (Object, *Error)
	// SetSyncSchema changes the schema of a job. replace is true for PUT (the body is the whole schema) and false for PATCH.
	SetSyncSchema(spID, jobID string, props map[string]any, replace bool, a Actor) *Error
	PutSyncSecrets(spID string, props map[string]any, a Actor) *Error
	// ValidateSyncCredentials asks the SCIM endpoint if the credentials work.
	ValidateSyncCredentials(spID, jobID string, props map[string]any) *Error
}

// SynchronizationJobs is the resource for /servicePrincipals/{id}/synchronization: the jobs that provision a service principal, the templates
// that they come from, the schema of a job, and the secrets of the service principal. A started job provisions the users and groups to the SCIM endpoint
// of its secrets (package provision).
func SynchronizationJobs(b SyncJobsBackend) Resource { return syncJobs{b} }

type syncJobs struct{ b SyncJobsBackend }

func (j syncJobs) Register(r *Router) {
	env := r.Env()
	s := r.Scope("/servicePrincipals/{id}/synchronization", "Synchronization")

	s.Handle("GET", "/templates", "List the synchronization templates of a service principal. Every service principal has the template scim (a custom app that is provisioned with SCIM).", []string{"$select", "$top", "$count"},
		func(w http.ResponseWriter, req *http.Request) {
			items, e := j.b.SyncTemplates(req.PathValue("id"))
			if e != nil {
				WriteError(w, e)
				return
			}
			ServeList(w, req, env, items, ListOptions{Context: "servicePrincipals('" + req.PathValue("id") + "')/synchronization/templates"})
		})
	s.Handle("GET", "/jobs", "List the synchronization jobs of a service principal.", []string{"$select", "$top", "$count"},
		func(w http.ResponseWriter, req *http.Request) {
			items, e := j.b.ListSyncJobs(req.PathValue("id"))
			if e != nil {
				WriteError(w, e)
				return
			}
			ServeList(w, req, env, items, ListOptions{Context: "servicePrincipals('" + req.PathValue("id") + "')/synchronization/jobs"})
		})
	s.Handle("POST", "/jobs", "Make a synchronization job from a template. Needs templateId, and the template must be one of the service principal. The job is not started: its schedule is Disabled and its status NotConfigured. Gives 201.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			props, e := ReadJSON(req)
			if e == nil {
				var o Object
				if o, e = j.b.CreateSyncJob(req.PathValue("id"), props, env.Actor(req)); e == nil {
					WriteJSON(w, http.StatusCreated, o)
					return
				}
			}
			WriteError(w, e)
		})
	s.Handle("GET", "/jobs/{jobId}", "Get one synchronization job.", []string{"$select"},
		func(w http.ResponseWriter, req *http.Request) {
			o, e := j.b.GetSyncJob(req.PathValue("id"), req.PathValue("jobId"))
			if e != nil {
				WriteError(w, e)
				return
			}
			WriteJSON(w, http.StatusOK, one("servicePrincipals('"+req.PathValue("id")+"')/synchronization/jobs", o, req, nil, nil, ""))
		})
	s.Handle("DELETE", "/jobs/{jobId}", "Delete a synchronization job. Gives 204.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			respond(w, j.b.DeleteSyncJob(req.PathValue("id"), req.PathValue("jobId"), env.Actor(req)))
		})
	s.Handle("GET", "/jobs/{jobId}/schema", "Get the schema of a job: the directories, and the rules with the attribute mappings that say how a user or a group is sent to the target.", []string{"$select"},
		func(w http.ResponseWriter, req *http.Request) {
			o, e := j.b.GetSyncSchema(req.PathValue("id"), req.PathValue("jobId"))
			if e != nil {
				WriteError(w, e)
				return
			}
			WriteJSON(w, http.StatusOK, one("servicePrincipals('"+req.PathValue("id")+"')/synchronization/jobs('"+req.PathValue("jobId")+"')/schema", o, req, nil, nil, ""))
		})
	for _, m := range []struct {
		method  string
		replace bool
		summary string
	}{
		{"PUT", true, "Replace the schema of a job. The body is the whole schema: directories and synchronizationRules. A rule must name directories of the schema. Gives 204."},
		{"PATCH", false, "Change the schema of a job. directories and synchronizationRules in the body replace the ones of the job, and what it leaves out stays. Gives 204."},
	} {
		s.Handle(m.method, "/jobs/{jobId}/schema", m.summary, nil,
			func(w http.ResponseWriter, req *http.Request) {
				props, e := ReadJSON(req)
				if e == nil {
					e = j.b.SetSyncSchema(req.PathValue("id"), req.PathValue("jobId"), props, m.replace, env.Actor(req))
				}
				respond(w, e)
			})
	}
	s.Handle("PUT", "/secrets", "Set the secrets of the service principal: {\"value\": [{\"key\": \"BaseAddress\", \"value\": \"https://app.example/scim\"}, {\"key\": \"SecretToken\", \"value\": \"…\"}]}. They replace the ones it had, and its jobs use them. SyncAll (True or False) says if every user and group is in scope, or only the assigned ones. Gives 204.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			props, e := ReadJSON(req)
			if e == nil {
				e = j.b.PutSyncSecrets(req.PathValue("id"), props, env.Actor(req))
			}
			respond(w, e)
		})
	s.Handle("POST", "/jobs/{jobId}/validateCredentials", "Check the credentials: dollycli asks the SCIM endpoint for one user. The body has credentials (key and value pairs), or useSavedCredentials true. Gives 204, or 400 with the reason.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			props, e := ReadJSON(req)
			if e == nil {
				e = j.b.ValidateSyncCredentials(req.PathValue("id"), req.PathValue("jobId"), props)
			}
			respond(w, e)
		})
	for _, a := range []struct{ action, summary string }{
		{"start", "Start a synchronization job. The schedule becomes Active, and the job runs at once and then on its interval (see the settings of the runner). It runs only when its service principal has a BaseAddress. A start takes a job out of quarantine. Gives 204."},
		{"pause", "Pause a synchronization job. The schedule becomes Paused and the job stops running. Gives 204."},
		{"restart", "Restart a synchronization job: it becomes Active, forgets what it sent, and processes every object again. Any body is accepted. Gives 204."},
	} {
		s.Handle("POST", "/jobs/{jobId}/"+a.action, a.summary, nil,
			func(w http.ResponseWriter, req *http.Request) {
				respond(w, j.b.SetSyncJob(req.PathValue("id"), req.PathValue("jobId"), a.action, env.Actor(req)))
			})
	}
}
