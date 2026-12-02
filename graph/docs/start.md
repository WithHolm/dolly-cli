---
name: Start
resource: start
group: start
order: 0
---
This is the reference of the calls of Microsoft Graph that dollycli answers. It also says where dollycli differs from Graph.

#### Send a call

dollycli answers a call in the same way as Graph. The examples of this reference call `{base}`. To send them to dollycli, start it with `dolly serve`, and use `http://localhost:8650` as the host. Use any value as the token. dollycli does not check it.

```bash
curl '{base}/v1.0/users?$top=3' \
  -H 'Authorization: Bearer {token}'
```

To use the Microsoft Graph PowerShell module or an SDK with dollycli, see [Sign-in](../../docs/sign-in.md).

#### Read a call

- **Resources.** The list on the left has one page for each resource, such as Users and Groups. Each page lists its calls.
- **A call.** Click a call to open it. It shows the URL, the query options that it takes, and a curl command to copy.
- **Differences.** A call says what is different from Graph, such as a filter that Graph has and dollycli does not answer.

#### How to use the API

- [Query options](/api/query-options) says what `$filter`, `$select`, `$orderby`, `$search`, and the other options do. It also says what an advanced query is.
- [Models](/api/models) shows every property of a user, a group, and the other objects. It says what each call takes, and how the models link.
- [Batch](/api/$batch) sends many calls in one request.
- [Metadata](/api/$metadata) is the description of the types of Graph.
