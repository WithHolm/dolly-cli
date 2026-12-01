---
name: Groups
order: 2
---
Security and Microsoft 365 groups, with their members, owners, and app role assignments. A member can be a user, a group, or a service principal.

## GET /v1.0/groups

### Filtering
`displayName eq 'text'`, `startsWith(displayName,'grp.app')`, and `securityEnabled eq true` work by default. Filter on a list of values with `any`: `groupTypes/any(c:c eq 'Unified')` finds Microsoft 365 groups, and `groupTypes/any(c:c eq 'DynamicMembership')` finds dynamic groups.

`ne`, `not`, `eq null`, and a few properties (for example `description`) need an advanced query: the header `ConsistencyLevel: eventual` and `$count=true`. `createdDateTime` does not support `eq`.

### Search
`"displayName:sales"` finds groups with a word that starts with `sales`. A dot or a dash starts a new word, so it finds `sg-dept.sales`. `"description:text"` works the same way.

### Sorting
`$orderby=displayName` works by default. `createdDateTime` needs an advanced query. No other property sorts.

## POST /v1.0/groups

### Example
```http
POST {base}/v1.0/groups
Content-Type: application/json

{
  "displayName": "Sales team",
  "mailEnabled": false,
  "mailNickname": "sales-team",
  "securityEnabled": true
}
```
```http
HTTP/1.1 201 Created

{
  "id": "{new-id}",
  "displayName": "Sales team",
  "mailEnabled": false,
  "mailNickname": "sales-team",
  "securityEnabled": true
}
```

## PATCH /v1.0/groups/{id}

### Example
```http
PATCH {base}/v1.0/groups/{group-id}
Content-Type: application/json

{ "description": "The people who sell." }
```
```http
HTTP/1.1 204 No Content
```

## POST /v1.0/groups/{id}/members/$ref

### Example
```http
POST {base}/v1.0/groups/{group-id}/members/$ref
Content-Type: application/json

{ "@odata.id": "{base}/v1.0/directoryObjects/{user-id}" }
```
```http
HTTP/1.1 204 No Content
```

## DELETE /v1.0/groups/{id}/members/{member}/$ref

### Example
```http
DELETE {base}/v1.0/groups/{group-id}/members/{member-id}/$ref
```
```http
HTTP/1.1 204 No Content
```

## GET /v1.0/groups/delta
It works as users delta: pages with a `nextLink`, and an empty last page with a `deltaLink`. A deleted group has `@removed`. A token from before a reset or a rollback gets `410 Gone`. `/groups/delta()` is the same call.

### Filtering
Only `id eq '{id}'`, as in users delta.

### What it gives
| | |
|---|---|
| Properties | Without `$select`, the real Graph tracks `createdDateTime`, `description`, `displayName`, `mailEnabled`, `mailNickname`, `renewedDateTime`, `securityEnabled`, `securityIdentifier`, `visibility`, and `id` (*checked*). dollycli gives the ones that it keeps for the group. For a group of the default data, that is `displayName`, `mailEnabled`, `securityEnabled`, and `id`. |
| `members@delta` | The first round lists the members, each with its `@odata.type` and `id` (*checked*). A later round lists the members that went in, and the ones that went out with `@removed`. |
| A change of members | The group shows, even when no property changed. This includes the members that a dynamic group takes or loses, and a deleted user. |
| A deleted member | It has no `@odata.type`, because the object is not there. *Guess*: the real Graph may give one. |
| `$select` | Without `members`, there is no `members@delta`. `$select=displayName,members` brings it back (*checked*). |
| Owners | Not tracked. |
