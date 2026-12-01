# Synchronization jobs

A tool that sets up provisioning (for example a SCIM job) sets the secrets of a service principal, makes a *synchronization job*, edits its schema, starts it, and
reads its status. Dollycli serves these calls, and a started job runs: it reads the users and groups of the world, maps them with the schema, and sends them to the
SCIM endpoint of the secrets. It is a test double of the provisioning service of Entra, for development on one machine.

**What a run does is a guess.** The real Graph could not be asked (see [What was checked](#what-was-checked)), and what Entra sends to a SCIM endpoint was not checked. Do
not trust a job here as a test of what Entra does. It tells you if your endpoint answers the usual SCIM calls.

## Set up a job

1. Have a service principal (for example `POST /servicePrincipals` with the `appId` of an app).
2. `PUT /servicePrincipals/{id}/synchronization/secrets` with `{"value": [{"key": "BaseAddress", "value": "http://localhost:5000/scim"}, {"key": "SecretToken", "value": "…"}]}`.
3. `POST /servicePrincipals/{id}/synchronization/jobs` with `{"templateId": "scim"}`. The job has the default schema.
4. Change the schema if you need to: `GET`, then `PUT` or `PATCH` on `…/jobs/{jobId}/schema`.
5. `POST …/jobs/{jobId}/validateCredentials` with `{"useSavedCredentials": true}` to see that the endpoint answers.
6. `POST …/jobs/{jobId}/start`. The job runs at once, and then on its interval.

To try a job with no app of your own, use [the SCIM target](scim-server.md) of dollycli as the `BaseAddress`.

## What is served

| Call | What it does |
| --- | --- |
| `GET /servicePrincipals/{id}/synchronization/templates` | One template for every service principal: `scim` (factory tag `CustomSCIM`), with the default schema. |
| `PUT …/synchronization/secrets` | Sets the secrets. They replace the old ones. Gives 204. The values are never given back. |
| `GET`, `POST …/jobs` | List the jobs, and make one from `{"templateId": "scim"}`. Gives 201. |
| `GET`, `DELETE …/jobs/{jobId}` | Read or delete a job. |
| `POST …/jobs/{jobId}/start`, `pause`, `restart` | Change the state. They give 204. |
| `GET`, `PUT`, `PATCH …/jobs/{jobId}/schema` | Read the schema, replace it, or change it. |
| `POST …/jobs/{jobId}/validateCredentials` | Ask the endpoint for one user. Gives 204, or 400 with the reason. |

Jobs, schemas, and secrets are kept like other objects: they are in the [history](development.md), they stay after a restart, a rollback brings them back or takes
them away, and they go when their service principal is deleted.

### Status of a job

| `status.code` | When |
| --- | --- |
| `NotConfigured` | The job is not started, or its service principal has no `BaseAddress`. |
| `NotRun` | It is started and has a `BaseAddress`, and no run has ended yet. |
| `Active` | A run ended. `lastExecution` has the counts, and `synchronizedEntryCountByType` the users and groups that the endpoint has. |
| `Paused` | After a pause. |
| `Quarantine` | See [Quarantine](#quarantine). |

## What a run does

The scope is every user and group, unless the secret `SyncAll` is `False`: then only the users and groups that are assigned to the service principal (and the users
of an assigned group). `SyncAll` is what the portal of Entra calls the provisioning scope (*Sync only assigned users and groups*, or *Sync all users and groups*), and the page of the job
in the portal sets it that way. Entra's default is the assigned ones. Dollycli's is everyone when the secret is not there, so a job works in a fresh world with no assignments.
Then the [scoping filters](#scoping-filters) of the object mappings keep out what does not pass.

- **First run** (and the first after a restart of dollycli, or after `restart`): for each object, `GET /Users?filter=userName eq "…"` (the attribute with the lowest
  `matchingPriority` above 0). When the endpoint has it, `PATCH` makes it the same. When not, `POST /Users` makes it. The same for `/Groups`, after the users, with the
  `members` that the endpoint gave the users.
- **Next runs**: the object is mapped again, and only what changed is sent, as `PATCH` with `Operations` (`Replace`, `Remove`, and `Add` or `Remove` of `members`). A run
  with nothing to send makes no call, and is a steady state.
- **Gone**: a user or group that was deleted in dollycli is deleted with `DELETE`. A user that is only out of scope is disabled (`active` false), unless the secret
  `SkipOutOfScopeDeletions` is `True`. A group that is out of scope is deleted.
- **Mappings**: the schema says it. An attribute mapping has a `source` with an `expression`: `[attribute]`, `"text"`, or a function (`Switch`, `Join`, `ToLower`,
  `ToUpper`, `Coalesce`). Another function is an error of its entry. The object mapping's `flowTypes` (`Add`, `Update`, `Delete`), `enabled`, and `scope` are used.

A call that answers with an error counts as a failed entry (`countEscrowed`), and the run goes on. The run is `Succeeded`, `EntryLevelErrors` (some entries failed), or
`Failed` (the endpoint could not be reached, or it refused the credentials).

### Scoping filters

The `scope` of an object mapping has `groups` of `clauses` (Learn: [filter](https://learn.microsoft.com/graph/api/resources/synchronization-filter), filterGroup, filterClause, filterOperand). A clause tests one attribute of the user or group
(`sourceOperandName`) with an operator (`operatorName`) against `targetOperand.values`. All the clauses of a group must be true, and an object that passes **any** group is in scope.
With no groups, every object that the scope setting lets through is in scope. An object that does not pass is treated as not assigned: a user that was sent before is disabled (unless
`SkipOutOfScopeDeletions` is `True`), and a group is deleted.

The page of Entra [Scoping users or groups to be provisioned with scoping filters](https://learn.microsoft.com/entra/identity/app-provisioning/define-conditional-rules-for-provisioning-user-accounts) says what the
operators do, and dollycli follows it: text is compared with the case; `GREATER_THAN` and the other number operators need integers on both sides; a clause on an empty value is false
(except `IS_NULL`); a clause on a multi-valued attribute is false. A clause with several values is true when any of them fits, and the negative operators (`NOT_EQUALS`, `NOT_REGEX_MATCH`) when none does.
An attribute that the operator cannot read, an operator that is not known, or a pattern that is not valid, fails the entry (`countEscrowed`) and the object is not sent.

**The operator names are a guess.** Learn names only `EQUALS` (in the example of `filterOperators`), and dollycli does not serve `filterOperators()`. Dollycli reads `EQUALS`, `NOT_EQUALS`, `REGEX_MATCH`,
`NOT_REGEX_MATCH`, `INCLUDES`, `STARTS_WITH`, `ENDS_WITH`, `GREATER_THAN`, `GREATER_THAN_OR_EQUALS`, `LESS_THAN`, `LESS_THAN_OR_EQUALS`, `IS_TRUE`, `IS_FALSE`, `IS_NULL`, and `IS_NOT_NULL`, in any case, with a space or an
underscore. These are the names that the Entra page uses for its operators. `IsMemberOf` is not supported in Entra either, and neither is the `members` attribute of a group.
`inputFilterGroups` and `categoryFilterGroups` (marked experimental in Learn) are not used.

### The interval

A job runs every `schedule.interval` (`PT40M`). The setting `interval` of the runner replaces it for every job, for example `5s`, so that a test does not wait. A
person can also run a job on demand and wait for it: `POST /_dolly/graph/sync/jobs/{jobId}/run` gives the run (a job that is not started can be run too).

### Quarantine

A run that is refused with 401 or 403 puts the job in `Quarantine` at once (reason `EncounteredQuarantineException`). Three runs in a row that cannot reach the
endpoint do the same. A run in which at least 10 entries failed, and half or more of the entries that it sent, does it with `EncounteredEscrowProportionThreshold`.
The job runs again at `nextAttempt` (four intervals later), and a good run ends the quarantine. `start` takes the job out of quarantine and it runs at once. The
thresholds are guesses.

## The settings and the log (not Graph)

These are in the admin API, at `/_dolly/graph/…` (the status page uses the same routes).

| Call | What it does |
| --- | --- |
| `GET /sync`, `PUT /sync` | The settings: `{"secretsInMemoryOnly": false, "interval": ""}`. They are in the history. `GET` also gives `scimUrl`, the address of [the SCIM target](scim-server.md). |
| `GET /sync/jobs` | Every job, with the keys of the secrets of its service principal, and `values` (the address, `SyncAll`, and `SkipOutOfScopeDeletions`). The token and the others are never given. |
| `PATCH /sync/service-principals/{id}/secrets` | Change some of the secrets and keep the others: `{"SyncAll": "False"}`. An empty value takes a key away. The Graph call replaces all of them, and the portal does not know the token. Gives 204. |
| `POST /sync/jobs/{jobId}/run` | Run a job now, and wait for it. 409 when a run is in progress. |
| `GET /sync/runs?job=&kind=&run=&limit=` | The log, newest first. `kind` is `run` (a summary), `call` (one request to the endpoint), or `note`. |
| `DELETE /sync/runs` | Empty the log. |

**Secrets.** By default the secrets are saved in the history (`state.jsonl`), in plain text, so a job survives a restart. Dollycli is for development on one machine. With
`secretsInMemoryOnly` the history has only the keys: the values are kept in memory and are gone after a restart. A value that was saved before stays in the history, which
is only ever added to. A new seed (`dolly graph generate --force`) is what removes it.

**The log of the runs.** It is always saved: every request that a run sent (method, path, status, time, and the error text), a note for an entry that failed, and a
summary of every run. It is the file `sync-runs.jsonl` in the data folder, and not part of the history: a rollback does not take it back. It keeps the **last 50,000
entries**; the oldest go first. A dollycli with no data folder keeps them in memory. The token is never in it. After a restart, the last run of each job is read back
from it, so `lastExecution` is still there.

## What is not served

`provisionOnDemand`, `bulkUpload`, `acquireAccessToken`, `discover`, `schema/directories`, `filterOperators()`, `functions()`, `parseExpression`, GET and PUT of the
`synchronization` object itself, the same routes under `/applications/{id}`,. Most functions of the
expression language. The SCIM protocol is not a Graph resource: the target inside dollycli is on its own page, [The SCIM target](scim-server.md).

## Things to know

- **Dollycli now sends requests.** A started job calls the `BaseAddress` of its service principal, and only that: it accepts `http` and `https`, does not follow a redirect to
  another host, waits at most 15 seconds for an answer, and reads at most 1 MB. It does not stop an address on your network (`localhost` is the usual one). Do not give it an
  address that you would not call yourself.
- **A job that is started runs after a restart** of dollycli, and runs again from the start (it finds each object in the endpoint first, so it makes no copies).
- **A mapping that works here may not work in Entra**, and the other way round.

## What was checked

The real Graph could not be asked. The sample tenant of Graph Explorer has no permission for these calls: `jobs`, `templates`, `secrets`, and `jobs/{id}` give 401 with an
empty message, and `/synchronization` gives 404. So **every behavior here is a guess from the pages of Microsoft Learn**, at the commit that dollycli pins. What Learn
was read for, and what it said:

- **Read from Learn:** the properties of a job, its status and schedule, the status codes and what each means, `synchronizationTaskExecution` (the counts and `state`),
  `synchronizationQuarantine` (the reasons), the schema (directories, rules, object mappings, attribute mappings, sources), the list of keys of a secret and what
  `BaseAddress`, `SecretToken`, `SyncAll`, and `SkipOutOfScopeDeletions` mean, `validateCredentials` (the body and the 204), `PUT …/schema` (204), and the 204 of `start`,
  `pause`, and `restart`.
- **Guess:** the 201 of a new job (the text of Learn says 201 and its example says 200); the id `scim` of the template; the default schema; the format of the id of a
  job; the interval `PT40M`; the quarantine thresholds; the texts of the errors; that `PATCH` of the schema is a merge of its two lists; the order and the form of
  the SCIM calls of a run (`filter` look-up, `POST`, `PATCH` with `Operations`, `DELETE`), which is from memory of the SCIM guidance of Microsoft; and the default scope
  (everyone).
- **The description of Graph has `PATCH` for the schema, and Learn has `PUT`.** Dollycli answers both.
