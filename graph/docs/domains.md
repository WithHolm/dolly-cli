---
name: Domains
order: 13
---
The domains of the tenant: the ones that are verified and the ones that are not yet. A domain is added, then verified, and then it is in `verifiedDomains` of [the organization](/api/organization). `Domain.ReadWrite.All` is the permission for a write, as in the real Graph.

Dolly has no DNS to ask, so `verify` always works. The records that it gives are made from the name of the domain. Which behaviors were checked against the real Graph (the sample tenant of Graph Explorer, which can only be read) is said for each call. The writes are from the pages of Microsoft Learn, and the texts of their errors are a guess.

## GET /v1.0/domains
Checked against the real Graph: the properties are the ones of the real answer (`authenticationType`, `availabilityStatus`, `id`, `isAdminManaged`, `isDefault`, `isInitial`, `isRoot`, `isVerified`, `supportedServices`, `passwordValidityPeriodInDays`, `passwordNotificationWindowInDays`, and `state`). The initial domain comes first. A domain that is not verified has `isVerified` `false` and `isRoot` `false`.

Graph refuses some options on this call, and so does dollycli. `$filter` is `Request_UnsupportedQuery` (*Filtered searches against this resource are not supported.*). `$orderby` is `Request_UnsupportedQuery` (*Sorting is not suported for Domain queries.*, with the typo of Graph). `$skip` is `Request_BadRequest`. `$count=true` is left out of the answer. `$top` must be from 1 to 999.

## GET /v1.0/domains/$count
Graph does not count the domains. The answer is `Request_UnsupportedQuery` (checked).

## GET /v1.0/domains/{id}
The ID is the name of the domain. Another name is `404` with `Request_ResourceNotFound` (checked).

## POST /v1.0/domains
The body has `id`, the name of the domain, and nothing else. The name is kept in lower case. The answer is `201` with the domain, which is not verified. A name that is not a domain name, a name that the tenant has already, and another property are `400`. The texts of these errors are a guess.

## POST /v1.0/domains/{id}/verify
The domain is verified at once, and it is added to `verifiedDomains` of the organization. The answer is `200` with the domain, and `availabilityStatus` is `AvailableImmediately` (Graph gives this property only for this call). The body `forceTakeover` is accepted, and it does nothing.

## GET /v1.0/domains/{id}/verificationDnsRecords
One TXT record, as Microsoft 365 asks for (`MS=ms` and a number). The real Graph answered `403` for the initial domain of the sample tenant, so the answer for a domain of your own is from the page of Microsoft Learn (a guess).

## PATCH /v1.0/domains/{id}
Two properties can change: `isDefault` and `supportedServices`. `isDefault: true` makes the domain the default one, and the old default stops being it. Only a verified domain can be the default one, and the default domain cannot be set to `false` (make another domain the default one). The answer is `204`.

## DELETE /v1.0/domains/{id}
The answer is `204`. The initial domain, the default domain, and a domain that a user has in the user principal name cannot be deleted: `400` (the text is a guess).
