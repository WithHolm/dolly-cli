---
name: Service principals
resource: servicePrincipals
order: 3
---
The clients and the resources of the tenant: their roles, and who has them. A permission is an app role assignment.

## GET /v1.0/servicePrincipals

### Filtering
`appId eq '<client ID>'` finds a service principal by its client ID. `id` is the object ID, and `appId` is the client ID.

`tags/any(t:t eq 'WindowsAzureActiveDirectoryIntegratedApp')` finds the enterprise applications. Capitals matter in a tag.

`ne`, `not`, `eq null`, and some properties need an advanced query: the header `ConsistencyLevel: eventual` and `$count=true`.

### Sorting
`$orderby=displayName` needs an advanced query for a service principal.

## GET /v1.0/servicePrincipals/{id}
`{id}` is the object ID, or `servicePrincipals(appId='<client ID>')`. The object has the properties that the real Graph gives (checked with the sample tenant): `accountEnabled`, `appOwnerOrganizationId`, `appRoleAssignmentRequired`, `loginUrl`, `notes`, `replyUrls`, `servicePrincipalType`, and the rest. `appOwnerOrganizationId` is this tenant for an app that is registered here (`/applications`), and another tenant for the other apps.

## POST /v1.0/servicePrincipals
Makes the instance of an app. Needs `appId`, and the app must be an app registration of this tenant (`/applications`). The service principal takes its name, `appRoles`, scopes, identifier URIs (as `servicePrincipalNames`), and redirect URIs (as `replyUrls`) from the application. Gives 201. An `appId` that is not a registered app is 400 with the text of the real Graph: "The appId '…' of the service principal does not reference a valid application object." One that has a service principal already is 400.

## PATCH /v1.0/servicePrincipals/{id}
Changes the properties that Learn lists: `accountEnabled`, `appRoleAssignmentRequired`, `displayName`, `homepage`, `loginUrl`, `logoutUrl`, `notes`, `description`, `preferredSingleSignOnMode` (`password`, `saml`, `notSupported`, or `oidc`), `replyUrls`, `servicePrincipalNames`, `tags`, `notificationEmailAddresses`, `appRoles`, `oauth2PermissionScopes`, and more. The tag `WindowsAzureActiveDirectoryIntegratedApp` in `tags` makes it an enterprise application. A property that is read-only (`id`, `appId`, `servicePrincipalType`, …) is 400 "cannot be changed". Gives 204. Microsoft Graph and the service principals that dollycli needs cannot be changed.

## DELETE /v1.0/servicePrincipals/{id}
Deletes it, with its role assignments, its consents, and its synchronization jobs. Its app registration stays. Gives 204. Real Graph is not checked for these writes: they cannot be tried there. The status codes follow the Learn pages, and the texts of the errors are guesses, except the one above.

## GET /v1.0/servicePrincipals/delta
Delta query for service principals. It works as users delta: pages with a `nextLink`, an empty last page with a `deltaLink`, `$select` to choose what is tracked, `$filter` with `id eq '…'` only, and `410 Gone` for a token from before a reset or a rollback. `/servicePrincipals/delta()` is the same call.

Without `$select`, delta tracks 16 properties (checked with the real Graph), and the objects have the roles and the scopes that the list does not have: `accountEnabled`, `appDisplayName`, `appId`, `appOwnerOrganizationId`, `createdDateTime`, `displayName`, `logoutUrl`, `replyUrls`, `servicePrincipalNames`, `servicePrincipalType`, `id`, `appRoles`, `keyCredentials`, `oauth2PermissionScopes`, `passwordCredentials`, and `resourceSpecificApplicationPermissions`. A property that a service principal does not have is left out.

A service principal is made by the first sign-in of a client, or by `POST /servicePrincipals`. A change of a property, a delete, and a new one are all in the delta. The permission mode, the flags, and the credential state are settings of dollycli and not properties of Graph, so they are not changes.

## GET /v1.0/servicePrincipals/{id}/synchronization/templates
Gives the templates of the service principal. Every service principal has one: `scim`, with the factory tag `CustomSCIM`, for a custom app that is provisioned with SCIM. Its `schema` is the default schema that a new job gets.

Provisioning is a test double. The real Graph could not be asked: the sample tenant of Graph Explorer has no permission for these calls (it answers 401). The shapes are from Microsoft Learn, and the page docs/synchronization.md in the repository says which parts are guesses.

## PUT /v1.0/servicePrincipals/{id}/synchronization/secrets
Sets the secrets of the service principal: `{"value": [{"key": "BaseAddress", "value": "https://app.example/scim"}, {"key": "SecretToken", "value": "…"}]}`. They replace the ones it had, and every job of the service principal uses them. A key must be one of the names of the list of Learn (the case does not matter). Gives 204.

`BaseAddress` is the SCIM endpoint (http or https). `SecretToken` is sent as `Authorization: Bearer`. `SyncAll` `False` limits the scope to the users and groups that are assigned to the service principal, and the default is every user and group (Entra's default is the assigned ones: dollycli differs). `SkipOutOfScopeDeletions` `True` stops dollycli from disabling a user that goes out of scope.

The values are never given back. By default they are saved in the history with the other changes. A person can keep them in memory only, with the switch of the admin API (`PUT /_dolly/graph/sync`, `secretsInMemoryOnly`): then they are gone after a restart.

## GET /v1.0/servicePrincipals/{id}/synchronization/jobs
Lists the synchronization jobs of the service principal.

## POST /v1.0/servicePrincipals/{id}/synchronization/jobs
Makes a job from a template. The body is `{"templateId": "scim"}`. Any other property is 400, and so is a template that the service principal does not have. The job has the default schema of the template and is not started: its `schedule.state` is `Disabled` and its `status.code` is `NotConfigured`. Gives 201 (the text of Learn says 201 and its example says 200).

## GET /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}
Gives one job, with `id`, `templateId`, `schedule`, `status`, and `synchronizationJobSettings`.

`status.code` is `NotConfigured` until the job is started and the service principal has a `BaseAddress`, then `NotRun` until the first run ends, then `Active`. It is `Paused` after a pause, and `Quarantine` when the job is in quarantine. After a run, `lastExecution` (and `lastSuccessfulExecution`, and `lastSuccessfulExecutionWithExports`) have the counts of the run, and `synchronizedEntryCountByType` has the number of users and groups that the endpoint has. `schedule.interval` is `PT40M`, and the runner can use another time (see the settings of the admin API).

## DELETE /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}
Deletes the job. It does not delete what it sent to the endpoint. Gives 204.

## POST /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}/start
Gives 204. The schedule becomes `Active`, and the job runs at once and then on its interval. It runs only when the service principal has a `BaseAddress`. A start takes a job out of quarantine.

A run sends the users and the groups to the SCIM endpoint with the attribute mappings of the schema: it looks for each object with its matching attribute (`GET /Users?filter=userName eq "…"`), makes it with `POST` when it is not there, and later sends what changed with `PATCH`. A user or a group that is gone is deleted with `DELETE`. A user that is only out of scope is disabled (`active` false). Dollycli calls the `BaseAddress` and nothing else: it does not follow a redirect to another host.

## POST /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}/pause
Gives 204. The schedule becomes `Paused` and the job stops running. It keeps what it knows about the endpoint.

## POST /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}/restart
Gives 204. The job is `Active`, forgets what it sent, and processes every object again at once. A body is accepted and not read.

## POST /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}/validateCredentials
Asks the endpoint for one user (`GET /Users?count=1`). The body has `credentials` (key and value pairs), or `useSavedCredentials` `true`. Gives 204 when the endpoint answers with a 2xx. Gives 400 with the reason when it cannot be reached, refuses the token (401 or 403), or answers with another error. The text of the 400 is a guess.

## GET /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}/schema
Gives the schema of the job: `directories` (the source directory `Azure Active Directory` and the target `customappsso`, with the attributes of their objects) and `synchronizationRules` (a rule for users and one for groups, with the object mappings and the attribute mappings).

An attribute mapping has a `source` with an `expression`: `[attribute]`, a text in double quotes, or a function. Dollycli knows `Switch`, `Join`, `ToLower`, `ToUpper`, and `Coalesce`. Another function is an error of that entry: the run goes on, the entry counts as failed, and the log says which function it was. The source attributes are the properties of the user (`userPrincipalName`, `mail`, `givenName`, …), `objectId`, and `IsSoftDeleted`. The target path can be `name.givenName`, `emails[type eq "work"].value`, or an attribute of an extension (the URN of the schema, a colon, and the name). A mapping with `matchingPriority` above 0 is how the object is found in the endpoint. The scope filter of an object mapping is not used.

The default schema is a guess from memory of the template of Entra.

## PUT /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}/schema
Replaces the schema. The body is the whole schema: a `directories` and a `synchronizationRules` that it leaves out are empty. Every rule must name a source and a target directory that the schema has, every object mapping needs `sourceObjectName` and `targetObjectName`, and every attribute mapping needs `targetAttributeName` and a `source`. The `version` is a new one each time. Gives 204.

## PATCH /v1.0/servicePrincipals/{id}/synchronization/jobs/{jobId}/schema
Changes the schema: a `directories` or `synchronizationRules` in the body replaces the one of the job, and what it leaves out stays. The same checks as PUT. Gives 204.
