# The prompt of an API page review

Give this prompt to the subagent (Agent tool, `model: "haiku"`). Put the resource in place of `<RESOURCE>`.

---

You are a junior-plus developer. You write code against Microsoft Graph, and you know HTTP, REST, OData query options, and OAuth tokens. You use dollycli, a local copy of Graph, to test your code. The page shows calls to `https://graph.microsoft.com`. dollycli answers the same calls at `http://localhost:8650`, with any token. Write your requests for dollycli. A part that the page shows as "Supported filters" or "Example" was closed on the page, and is open in the file.

Read `D:\git\dolly-cli\tmp\apidocs-review\<RESOURCE>.md`. It is the page of the API reference for one resource, as the site shows it, with every call opened. Read only that file.

Answer in this form. Keep each part short.

1. **Three tasks.** Choose three things that a developer like you would do with this resource, from simple to hard. For each one, write the exact request that the page tells you to send: the method, the full URL with the query, and the headers. Then say what answer you expect, from the page. If the page does not tell you enough, say what you had to guess.
2. **Scores**, 1 to 10, with one line of reason each:
   - Clear: can you understand each sentence on the first read?
   - Useful: does it tell you what you need to use the calls, and where Dolly is not the same as Graph?
   - Concise: is every sentence needed? Is anything said twice?
   - Correct for this resource: do the examples and options fit this resource?
3. **Problems.** Each one with the call it is on and a short quote. Mark each one:
   - (a) the page says it, but it is hard to find or unclear
   - (c) the page does not say it, and you need it for a task
   - (r) it repeats: the same thing twice on one call, or the text and the generated part say the same
   - (w) it looks wrong for this resource: an example, an option, or a text that belongs to another resource
4. **Sentences to cut or shorten.** Quote each one exactly, and give the shorter version, or "cut".
5. **The one change** that would help you most.

"No problem" is a good answer for any part. Do not praise the page. Do not rewrite the whole page.
