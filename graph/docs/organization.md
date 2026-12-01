---
name: Organization
order: 6
---
The tenant. There is one organization. Its `id` is the tenant ID that the sign-in API puts in its tokens. You can change the ID on the *Organization* page of the portal.

It has every property of the [organization resource](https://learn.microsoft.com/graph/api/resources/organization). A property with no value is `null`, and a list with no items is `[]`. The service plans are real plans of Microsoft 365, with their real IDs.

#### Branding

The branding is how the sign-in pages look: the logos, the background, the colors, the texts, and the links.

| | |
|---|---|
| `{locale}` | `0` is the default branding. A localization has the ID of its locale, such as `fr-FR`. A locale that the organization does not have gives `404`, and the message names the organization, not the locale (*checked*). |
| `{stream}` | An image or the CSS: `backgroundImage`, `bannerLogo`, `customCSS`, `favicon`, `headerLogo`, `squareLogo`, or `squareLogoDark`. A stream is only below `localizations/{locale}`. |
| Writes | Need `OrganizationalBranding.ReadWrite.All`. They follow the pages of Microsoft Learn. Their error texts are a guess. |
| A new tenant | Has a default branding with nothing set. |

## GET /v1.0/organization
Without `$select` the call gives the 28 properties that Graph gives. `$select` can also name `mobileDeviceManagementAuthority` and the relations, which are not in the answer by default.

`directorySizeQuota` is worked out when you ask. `used` is the number of users, groups, and service principals. `total` is 50000. Whether the real Graph counts the same objects was not checked.

Graph refuses some options on this call, and so does dollycli. `$filter` is `Request_UnsupportedQuery` (*Filtered searches against this resource are not supported.*). `$orderby` is `Request_UnsupportedQuery` (*Sorting is not supported for tenant queries.*). `$skip` is `Request_BadRequest`. `$count=true` is left out of the answer, with the header `ConsistencyLevel` or without it. `$top` must be from 1 to 999.

## GET /v1.0/organization/$count
Graph does not count the organization. The answer is `Request_UnsupportedQuery`, with the header `ConsistencyLevel` or without it.

## GET /v1.0/organization/{id}
Another tenant ID is `400` with `Request_BadRequest` (*Invalid tenant identifier; it must match that of the requested tenant.*), and not `404`.

## PATCH /v1.0/organization/{id}
Only five properties can change, as in the page of Microsoft Learn: `marketingNotificationEmails`, `privacyProfile`, `securityComplianceNotificationMails`, `securityComplianceNotificationPhones`, and `technicalNotificationMails`. `privacyProfile` is merged, so you can set `contactEmail` and keep `statementUrl`. A list cannot be `null`.

The answer is `204`. The change is in the history of the portal, and it is still there after a restart.

Another property is `400`. The text of that error is a guess: the proxy of Graph Explorer reads only, so it was not checked against the real Graph.

## GET /v1.0/organization/{id}/branding
Checked against the real Graph: the properties are the ones of the real answer, and the images are not in it. `backgroundColor` and `usernameHintText` are `""` when they are not set, and the other texts, the colors, and the links are `null`. `loginPageTextVisibilitySettings`, `loginPageLayoutConfiguration`, and `contentCustomization` are objects whose values are `null`. Another tenant ID is `400` (checked).

Each image has a relative URL, such as `bannerLogoRelativeUrl`: `00000000-0000-0000-0000-000000000000/logintenantbranding/0/bannerlogo?ts=639…`. It is `null` when the image is not set. A client puts a host of `cdnList` before it, and gets the image with no token. In the real Graph the host is one of Microsoft. **In dollycli `cdnList` has the host of the call**, and dollycli serves the images there: `GET /{tenant}/logintenantbranding/{locale}/{name}` is not a Graph call (it has no `/v1.0`), it needs no token, its `Content-Type` is the one that the image was put with, and an image that is not set is `404`. The names in the URL are `illustration` (backgroundImage), `bannerlogo`, `tilelogo` (squareLogo), and `squarelogodark` (checked). `headerlogo`, `favicon`, and `customcss` are a guess. `ts` changes when the image does.

## PATCH /v1.0/organization/{id}/branding
The texts, the colors, and the links change, and the answer is `204`. `null` clears one. `loginPageTextVisibilitySettings` and `loginPageLayoutConfiguration` are merged with what they have. The limits are from the pages of Learn: `signInPageText` 1024 characters, `usernameHintText` 64, the other texts 256, and a link 128 (ASCII, starting with `http://` or `https://`). A color is `#` and three or six hexadecimal digits. The texts of these errors are a guess. A stream (`bannerLogo`) is not changed here: it has its own call. A PATCH of the default branding makes it again when it was deleted (a guess).

## DELETE /v1.0/organization/{id}/branding
The answer is `204`. A branding that has images is not deleted: remove them first (from the pages of Learn). The default branding is not deleted while it has localizations (a guess).

## GET /v1.0/organization/{id}/branding/localizations
The default branding first, then the localizations (checked: the real Graph lists the default as a localization too). `$select` works. `/$count` is `Request_UnsupportedQuery`, and `$filter` is `400` with Graph's message about the types in a resource set (both checked).

## POST /v1.0/organization/{id}/branding/localizations
Adds a localization. The body has `id` (the locale) and the properties that PATCH takes. The answer is `201`. `0` and a locale that is there are `400` (the text is a guess).

## GET /v1.0/organization/{id}/branding/localizations/{locale}
`0` and `default` are the default branding (checked). An id that is not a locale (`0000`, `bannerLogo`) is `400` *Invalid locale id value … It must be a valid ISO-639 locale.* (checked). A locale that is not there is `404`, and the message names the organization, as the real Graph does.

## PATCH /v1.0/organization/{id}/branding/localizations/{locale}
The same as PATCH of the default branding. The answer is `204`.

## DELETE /v1.0/organization/{id}/branding/localizations/{locale}
The answer is `204`. A localization that has images is not deleted: remove them first.

## GET /v1.0/organization/{id}/branding/localizations/{locale}/bannerLogo
Gives the bytes. A stream that is not set is an empty `200` (*checked*). The `Content-Type` is `image/*` for an image (*checked*) and `text/css` for the CSS (*guess*).

## PUT /v1.0/organization/{id}/branding/localizations/{locale}/bannerLogo
The body is the bytes. Send the type in `Content-Type`. The answer is `204`. A body is up to 4 MB.

| `{stream}` | Type | Limit (from Learn) |
|---|---|---|
| `bannerLogo`, `headerLogo` | PNG or JPEG | 245 × 36 pixels |
| `squareLogo`, `squareLogoDark` | PNG or JPEG | 240 × 240 pixels, 10 KB |
| `backgroundImage` | PNG or JPEG | 1920 × 1080 pixels |
| `favicon` | PNG, JPEG, or `image/x-icon` | |
| `customCSS` | `text/css` | 25 KB |

dollycli reads the size of an image. Learn also says that the background is at least 300 KB; dollycli does not check that.

## DELETE /v1.0/organization/{id}/branding/localizations/{locale}/bannerLogo
The answer is `204`.
