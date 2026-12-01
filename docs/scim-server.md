# The SCIM target

Dollycli is also a small SCIM 2.0 server. A [synchronization job](synchronization.md) can provision to it, so you can try a job with no app of your own. It is not a Graph
resource: it has no Graph token, and its calls are not in the call log of the portal.

**It is a lenient test double.** It follows RFC 7643 and 7644 as they were read for this page, and nothing was checked against the real Graph or a real SCIM app. If a
job works here, your mappings produce usable bodies. It does not show that your own endpoint accepts them.

## Use it

1. `GET /_dolly/graph/sync` gives `scimUrl`, for example `http://localhost:8650/dolly-scim/v2`. (It is empty when dollycli does not know its own address.)
2. Set the secrets of a service principal: `BaseAddress` is that address, and `SecretToken` is any text.
3. Make a job, start it, and run it (see [Set up a job](synchronization.md#set-up-a-job)).
4. Look at what it holds: `GET /_dolly/graph/sync/target`.

## What is served

At `/dolly-scim/v2`. Every call needs `Authorization: Bearer <something>`: any text is good, and no token gets 401. Answers are `application/scim+json`, and errors have the
`urn:ietf:params:scim:api:messages:2.0:Error` form with `status`, `scimType`, and `detail`.

| Call | What it does |
| --- | --- |
| `GET /Users`, `GET /Groups` | List, with `filter`, `startIndex` (from 1), `count` (100 by default, 200 at most; 0 gives the total only), `attributes`, `excludedAttributes`. |
| `POST /Users`, `POST /Groups` | Make one. `userName` (users) or `displayName` (groups) is needed, and a second one with the same name (any case) gives 409 `uniqueness`. Gives 201 and `Location`. |
| `GET /Users/{id}`, `GET /Groups/{id}` | Read one. 404 when it is not there. |
| `PUT …/{id}` | Replace the resource. Only the `id` and the creation time stay. |
| `PATCH …/{id}` | `add`, `replace`, and `remove` operations. Gives 200 and the resource. When one operation fails, none is kept. |
| `DELETE …/{id}` | Delete. Gives 204. A group that has the user as a member is not changed. |
| `GET /ServiceProviderConfig`, `/ResourceTypes`, `/Schemas` | What the server can do. The schemas name the User and Group types, and do not list their attributes. |

**Filters** have `eq`, `ne`, `co`, `sw`, `ew`, `gt`, `ge`, `lt`, `le`, `pr`, with `and`, `or`, `not`, and brackets. Text does not depend on the case. A path can have
a filter in it (`emails[type eq "work"].value`).

**Paths** in `PATCH` are dotted (`name.givenName`), can have a filter (`emails[type eq "work"].value`, `members[value eq "x"]`), and can start with the URN of an
extension (`urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department`). A `replace` of a path that picks nothing makes the element, when the filter is one
`attribute eq value`. An `add` to `members` adds the ones that are not there. A `remove` of a path that is not there is not an error. `id` and `meta` cannot change. An operation
with no `path` takes an object of attributes.

**Not served:** `/Bulk`, `/Me`, `sortBy`, ETags and `If-Match`, `/.search`, passwords, and any check that a member of a group is a user that exists.

## The admin API (not SCIM)

At `/_dolly/graph/…`.

| Call | What it does |
| --- | --- |
| `GET /sync/target` | `url`, and how many users and groups it holds. |
| `GET /sync/target/users`, `GET /sync/target/groups` | What it holds. `?filter=` takes a SCIM filter. At most 200 are given. |
| `GET /sync/target/requests?limit=` | The last 500 calls that it got, newest first: time, method, path, query, status, and the body (cut at 4 KB). The token is not kept. |
| `DELETE /sync/target` | Empty it, and forget the calls. |

## Things to know

- **It is in memory only.** A restart empties it. A started job runs again from the start, finds nothing, and makes everything again.
- **It has no data of its own to protect.** Anything that can reach dollycli can read and change it, as with the rest of dollycli. Do not put real data in it.
- **A job that targets dollycli calls it over HTTP**, so the address in `BaseAddress` must be one that dollycli can reach: the one of `scimUrl`.
