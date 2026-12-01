# The pages of the API reference (graph/docs)

These pages are the text of the *API* page of the portal and of the [static site](../../../../docs/api-reference-site.md). The format is in [graph/docs/README.md](../../../../graph/docs/README.md). Read it first.

## The reader

A developer who writes code against Microsoft Graph, and uses dollycli to test it. They know HTTP, REST, OData, and tokens. They come to a call to learn two things: how to use it, and where Dolly is not the same as the real Graph.

## What the page writes, and what the code writes

The site shows each call with text from the code: the summary, the query options, the forms of `$filter`, the properties, the permissions. The page adds only what is special about the call. Before you write, look at the call as the site shows it (the capture below). Do not write again what the code shows.

If the code shows something wrong or not useful for a call (an example that does not fit the resource, an option with no text), fix the code, not the page.

## A call

```
## GET /v1.0/groups/delta
<What is special, in one to three sentences. Not the summary again: the site shows it above.>

| What | Dolly | (a table when there are more than three facts of the same kind)

### Filtering
<Only what differs from the generated forms: what works, what needs an advanced query, what Dolly refuses.>

### Differences from Graph
- <behavior>. *Checked* against the real Graph.
- <behavior>. *Guess*: the proxy only reads, so this was not checked.
```

- Every behavior is marked: *checked* (against the real Graph, through the proxy in [CLAUDE.md](../../../../CLAUDE.md)), or *guess*. A behavior of Dolly alone is checked against the running Dolly.
- Errors: the status and the exact text, from a real answer.
- An example request is complete: the headers it needs (`ConsistencyLevel: eventual`), and the query encoded as the reader types it.
- A call that writes gets an `### Example` (the format is in [graph/docs/README.md](../../../../graph/docs/README.md)). Use `{base}` and the id placeholders, never an id of the data. `TestAPIDocs_EveryExampleOfACallWorks` sends it to Dolly.
- General text about a query option goes on the page [Query options](../../../../graph/docs/query-options.md), not on a call.

## Review the pages

1. Build the site and serve it: `make apidocs`, then `npx vite preview --config vite.apidocs.config.ts --port 4318` in `ui/`. Start the dev Dolly (air, port 8651; see [CLAUDE.md](../../../../CLAUDE.md)).
2. Open `http://localhost:4318/` with the Playwright tools. Run [capture.js](capture.js) with `browser_evaluate` and `filename: tmp/apidocs-review/_all.json`. Split it into one file for each resource:

   ```
   cd tmp/apidocs-review && node -e "const fs=require('fs');for(const [id,t] of Object.entries(JSON.parse(fs.readFileSync('_all.json','utf8'))))fs.writeFileSync(id.replace('\$','')+'.md',t)"
   ```

3. Start one reviewer for each page, all at the same time: the Agent tool, `model: "haiku"`, and the prompt in [api-review.md](api-review.md). Each one reads files only, so they do not share a browser.
4. Run each request that a reviewer wrote against `http://127.0.0.1:8651`, with `Authorization: Bearer any`. A request that fails, or an answer that is not what the reviewer expected, is a gap in the page.
5. Sort the findings: a fix in the page (`graph/docs/<resource>.md`), a fix in the code that makes the generated text, or no change. Check each one against the code before you change anything.
