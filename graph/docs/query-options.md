---
name: Query options
resource: query-options
group: usage
order: 1
---
A query option changes what a call gives. `$select` keeps some fields, and `$filter` and `$search` keep some objects. `$orderby` sorts, `$top` sets the page size, and `$count` counts. Each call lists the options that it takes, with a link to this page.

#### Advanced query

On a directory object (a user, a group, a service principal, an application), some options need an **advanced query**. An advanced query is a call with two parts:

| Part | Why |
|---|---|
| The header `ConsistencyLevel: eventual` | Graph then uses an index that can be some seconds behind. `$search`, `endsWith`, `not`, and some uses of `$orderby` need it. |
| `$count=true` | Some operators need it too, such as `ne`. It also adds `@odata.count`, the number of objects that match. |

Send both, and the call always works. Without the header, a call that needs it gets `400` with the error text of Graph. `$count=true` without the header gets `200`, with no count. The table *Supported filters* of each call says which operators need an advanced query.

The example gets the users whose mail ends with `@{domain}`, and how many there are.

```http
GET {base}/v1.0/users?$filter=endsWith(mail,'@{domain}')&$count=true&$select=displayName,mail
ConsistencyLevel: eventual
```

curl (bash). `-G` and `--data-urlencode` encode the quotes and the parentheses:

```bash
curl -G '{base}/v1.0/users' \
  -H 'Authorization: Bearer {token}' \
  -H 'ConsistencyLevel: eventual' \
  --data-urlencode "\$filter=endsWith(mail,'@{domain}')" \
  --data-urlencode '$count=true' \
  --data-urlencode '$select=displayName,mail'
```

Microsoft Graph PowerShell (the module `Microsoft.Graph.Users`). `-ConsistencyLevel eventual` sends the header, and `-CountVariable` adds `$count=true` and keeps the count:

```powershell
Connect-MgGraph -Scopes User.Read.All
Get-MgUser -Filter "endsWith(mail,'@{domain}')" -ConsistencyLevel eventual -CountVariable count -Property displayName,mail -All
$count
```

To connect the module to dollycli, run `iwr http://localhost:8650/pwsh | iex` in place of `Connect-MgGraph`. See [Sign-in](../../docs/sign-in.md).

The Azure CLI cannot make an advanced query. `az ad user list --filter` does not send `ConsistencyLevel` (*from the code of az 2.83*), so this filter gets `400`. Use curl or PowerShell for it. `az ad user list --filter "startsWith(displayName,'A')"` works, because `startsWith` needs no advanced query.
