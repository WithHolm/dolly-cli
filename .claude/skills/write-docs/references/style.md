# Style

The base is ASD-STE100 (Simplified Technical English). The rules below are the parts that matter most here.

## Sentences

- A step: 20 words at most. A description: 25 words at most. `doccheck` counts them.
- One instruction in one sentence. Two actions are two steps.
- Imperative in a step: "Run `make apidocs`." Not "You can run" or "You should run".
- Active voice and present tense: "Dolly writes the file." Not "The file is written" or "Dolly will write".
- Say the condition first: "If the port is in use, set `--port`."
- Use the exact value: `8650`, `GET /v1.0/users`, `404`. Not "the default port", "the users endpoint", "an error".

## Words

- One word for one thing. Do not change the word to sound varied. The terms of this repo:

  | Use | Not |
  |---|---|
  | dollycli (the product), Dolly (the running server) | the tool, the emulator, the app |
  | the portal | the UI, the web app, the dashboard |
  | call (one request to an endpoint) | request, API call, query (for a whole call) |
  | route (a method and a path that Dolly serves) | endpoint (when you mean the route) |
  | the real Graph | Microsoft Graph production, live Graph |

- Do not use these words. `doccheck` finds them: `simply`, `just`, `easily`, `obviously`, `of course`, `note that`, `please note`, `it is worth noting`, `in order to`, `basically`, `actually`, `seamless`, `powerful`, `robust`, `leverage`, `utilize`.
- No hedge without a reason. "Usually" needs the case where it is not. "Should work" means "not checked": say *guess*.

## Shapes that are not allowed

- An opening that says what the page will say, or an ending that repeats what it said.
- A heading that is a question or a teaser ("Why does this matter?").
- A list of more than 5 bullets of the form "**Label.** Text". Use a table, or headings.
- A list of differences or features longer than 5 items. Keep the ones that change what the reader does.
- Text about how we built it, in a page for users. That goes in [development](../../../../docs/development.md), or in a code comment.
- Typographic punctuation: em-dash, en-dash, curly quotes, the ellipsis character. Use `-`, `"`, `'`, `...`.

## Examples

- The example comes before the text that explains it.
- An example works as written: no `...` inside a command, no value the reader must guess.
- One small example. A second one only when it shows a different behavior.

## The cutting pass

Do this as the last step, on every sentence and every bullet. Ask:

1. Does it change what the reader does or knows? If not, delete it.
2. Does another page or the code say it? Then link to it, and delete it here.
3. Is it about the authors (how it was built, what was hard), not the reader? Delete it, or move it to the development docs.
4. Can it be half as long with the same facts? Make it so.
5. Is it true now, and did you check it? If not, check it, or mark it *guess*.

Then look at the whole page: if the reader can do the task with the first screen alone, the rest must earn its place.
