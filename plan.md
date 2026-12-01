# Plan: make synchronization jobs run (SCIM provisioning)

Status: steps A to D are implemented (see [synchronization.md](docs/synchronization.md) and [scim-server.md](docs/scim-server.md)). Step D decisions: the target is in memory only, and any non-empty bearer token is accepted. Decisions: the token is saved by default, with a switch for memory only (admin API, not Graph); run results are always saved in `sync-runs.jsonl`, 50,000 entries at most; the interval is a setting of the admin API, and there is no `--sync-interval` flag.

The first step (the jobs API, see [synchronization.md](docs/synchronization.md)) is done: a job is a record with a state, and nothing runs. This plan is the step after it: a started job
runs on a timer and provisions the users and groups of the world to a SCIM endpoint.

## Goal

A tool (or a person) can set up a SCIM provisioning job against dollycli exactly as against Entra: set the credentials, read and edit the schema, start the job, and watch it
run. The job calls the SCIM endpoint that was set, and `status` shows what happened. Dollycli is a test double for the Graph side, so the SCIM endpoint under test is the app of
the user.

## What was checked

| Source | What it said |
| --- | --- |
| Spec ([graph-v1.0.json](graph/spec/graph-v1.0.json)) | The routes exist: `PUT` and `GET .../synchronization/secrets`, `GET` and `PATCH .../jobs/{id}/schema`, `POST .../jobs/{id}/validateCredentials`, `POST .../jobs/{id}/provisionOnDemand`, `GET .../schema/directories`, `POST .../directories/{id}/discover`, `GET .../schema/functions()` and `filterOperators()`, `POST .../schema/parseExpression`. **No schemas** for the types: shapes come from Learn. |
| Learn (commit pinned in [SOURCE.json](graph/cost/raw/SOURCE.json)) | `synchronizationStatus`, `synchronizationTaskExecution` (counts, `state`: `Succeeded`, `Failed`, `EntryLevelErrors`), `synchronizationProgress`, `synchronizationQuarantine` (reasons, `nextAttempt`) are read. The job runs "periodically in the background, polling for changes in one directory, and pushing them to another". Not yet read: the schema, rule, and attribute-mapping pages, `secrets`, `validateCredentials`, `provisionOnDemand`. Reading them is step 1. |
| Real Graph (Graph Explorer proxy) | **Blocked** for the whole `synchronization` tree: 401 on `jobs`, `templates`, `secrets`, 404 on `/synchronization` (see the first plan). Nothing here can be checked against it. |
| What the SCIM calls of Entra look like | From memory of the SCIM guidance of Microsoft: `GET /Users?filter=userName eq "x"` to look up, `POST /Users`, `PATCH /Users/{id}` with `Operations`, `DELETE`, the same for `/Groups`, and a first `GET /Users?filter=...` as the credentials test. **Guess** until Learn is read in step 1. |

## Behaviors

All are *guess* unless marked. The real service cannot be asked.

| Behavior | Mark |
| --- | --- |
| `PUT .../synchronization/secrets` takes `{"value":[{"key":"BaseAddress","value":"…"},{"key":"SecretToken","value":"…"}]}` and answers 204. `GET` gives the keys, with the token value left out. | guess (the keys are from memory; Learn names them in the page of `secrets`, to read) |
| `GET .../jobs/{id}/schema` gives `directories` and `synchronizationRules` (object mappings with attribute mappings). A new `scim` job has a default schema: users and groups, `userName`, `displayName`, `emails`, `active`, `externalId` | guess |
| `PATCH .../jobs/{id}/schema` replaces the rules and directories it is given | guess |
| `POST .../validateCredentials` calls `GET {BaseAddress}/Users?count=1` with the token and answers 204, or 400 with the reason | guess |
| A job with no `BaseAddress` stays `NotConfigured` after `start`. With credentials, `start` makes it run | guess (Learn says `NotConfigured` is "no authorization was provided") |
| A run (a cycle) is the first one: it provisions every user and group in scope. Later ones send only the changes since the last | checked in Learn (initial and incremental cycles are in the overview of Entra); the exact calls are a guess |
| The scope is the users and groups that are **assigned** to the service principal (the app role assignments dollycli has), unless the schema scopes otherwise | guess (it is the default of Entra, from memory) |
| A run writes `status.lastExecution`, `lastSuccessfulExecution`, `synchronizedEntryCountByType`, `steadyState*Time`, with the counts of `synchronizationTaskExecution` | checked in Learn (the property names); the values are what the run did |
| Too many failed entries puts the job in `Quarantine`, with a reason and `nextAttempt`. `start` clears it | checked in Learn (the codes); the threshold is a guess |
| `schedule.interval` is the time between runs. Dollycli runs on a shorter, settable interval (see the question) | decision |
| A job only calls the `BaseAddress` that was set. Nothing else leaves dollycli | decision |

## Scope

In, in this order (each is a step that can stop there):

- **Step A: credentials and schema.** `PUT` and `GET` secrets, `GET` and `PATCH` of the schema, `validateCredentials`, a default `scim` schema.
- **Step B: the runner.** A scheduler that runs the active jobs on an interval, a manual trigger (admin API, and a call to the portal later) so a test does not wait, and the run results in `status`.
- **Step C: the SCIM client.** The initial cycle and the incremental cycle against `BaseAddress`, with the attribute mappings that the schema has (copy of an attribute, a constant, and a few expressions: see the risks). Quarantine on a high error rate.
- **Step D: the SCIM server of dollycli (optional).** A `/scim/v2` target, so a job has an endpoint to provision to with no app of the user. It is not a Graph resource.

Out:

- `provisionOnDemand`, `bulkUpload`, `acquireAccessToken`, `discover`, the same routes under `/applications/{id}`, the portal page. Maybe later.
- Writing back (a job that provisions *into* Entra from an HR system). Only Entra to SCIM.
- Real expression language: only the functions that the default schema needs.

## Files that change

Follows [Add a route to Graph](docs/development.md#add-a-route-to-graph).

1. Spec and metadata: the types of the schema (by hand, `make graph-spec` has no schemas for them).
2. Docs: extend [synchronization.md](docs/synchronization.md), and the page of the API ([graph/docs](graph/docs/service-principals.md)).
3. Store ([graph/repo/sync_jobs.go](graph/repo/sync_jobs.go)): the credentials, the schema, and the run state. New events (`syncjob.secrets`, `syncjob.schema`). Whether the token and the runs are in the journal is the second question below.
4. A new package, for example `graph/provision`, with the scheduler and the SCIM client. It reads the world through a small interface, and it has no import of the server.
5. Routes in [graph/api/sync_jobs.go](graph/api/sync_jobs.go), a new file for the schema, and the mount.
6. Tests that fail first. The SCIM client is tested against an `httptest` SCIM server that the test writes. The scheduler is tested with a fake clock.
7. Permission data (`make update-operation-permissions`) and the cost default (the routes are in no table).
8. Check: `go test ./...`. The portal is not changed in A to C, so no `npm` run.

## Risks

- **A secret in the data.** `SecretToken` is a credential. The state file is plain JSON and it is a history, so a token in an event stays there. [principal.go](graph/repo/principal.go) keeps only a hash for a client secret for this reason.
- **Calls out of dollycli.** Until now dollycli only answered. A job now sends HTTP to an address that a tool gave. It must call only the `BaseAddress` of a started job, never follow a redirect to another host, have a timeout, and not run at all unless the job was started. Any call can reach a private address: say so in the docs.
- **Looks real, but is not.** The attribute mappings of Entra have an expression language (`Switch`, `Join`, `ToLower`, and more). Dollycli would run a few, and refuse or skip the rest. A mapping that works here may not work in Entra, and the reverse. The docs say so.
- **Wrong shape.** The schema is the largest shape and all of it is a guess from Learn.
- **A run must not change what a test sees.** A job that runs in the background makes calls at times that a test does not choose. It is off unless a job is started, and the manual trigger makes tests exact.
- **Load.** One goroutine for the scheduler, a limit on the calls of a run, and a stop when the job is paused or deleted, or dollycli closes.

## Open questions

Two choices are yours. Both have a recommendation.

1. **How far in this round?**
   - **Recommended: A, B and C.** A job that is started with credentials really provisions to the endpoint of the user. This is what makes the feature worth having, and the pieces depend on each other.
   - A only: credentials and schema, with no run. It makes the API complete, and still nothing runs.
   - A to D: also a built-in SCIM server. The most useful for a quick test, and the largest.
2. **Where do the token and the run results live?**
   - **Recommended: in memory only, and the schema in the journal.** The token and the runs are gone after a restart, and the tool sets the secrets again (as a client secret is shown once). No credential is written to disk.
   - In the journal, with the token: survives a restart, but a token is in `state.jsonl` for good.

Also, **the run interval**: recommended is `schedule.interval` for the job (`PT40M` by default, as the real one), and a setting `--sync-interval` that overrides it for a test (for example `5s`), plus the manual trigger. Say if you want something else.

## Report at the end

Will say what was checked against the real Graph (nothing, because of the 401), which Learn pages were read for each shape, what is a guess, and what was left out.
