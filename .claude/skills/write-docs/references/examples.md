# Examples

## A good page: docs/mcp.md

[docs/mcp.md](../../../../docs/mcp.md) does what a page should:

- The first sentence says what the thing is and who uses it.
- The setup is one command, before any explanation.
- The tools are a table: name, what it does. No prose about each tool.
- *What to know* has only the traps: what the data comes from, what is not safe, what is not there yet.

Two of its sentences are over 25 words. They are long because they hold a list of facts, and each fact is needed. That is the one case where a long sentence can stay.

## Before and after

### An opening that told the story of the page (docs/api-reference-site.md)

Before:

> The *API* page of the portal is also a static site on GitHub Pages. It lists the calls of Microsoft Graph that dollycli answers, with the same text: the paths, the query options, the forms of `$filter`, and the notes from graph/docs. It has no Dolly behind it, so it cannot send a call.

After:

> The *API* page of the portal is also a static site on GitHub Pages, at `https://withholm.github.io/dolly-cli/`. It has no server behind it. A release tag publishes it.

Why: the old second sentence listed what the API page shows, which the portal page already says. The new one gives what the reader needs first: where the site is, and what publishes it.

### Steps with no check (the same page, found by the reader test)

Before: "Push a release tag. The workflow builds the site and publishes it."

After: numbered steps, with the one-time setting first. Each step says what the reader sees when it worked: "The jobs *build* and *deploy* pass."

Why: a reader cannot tell if a step worked without a check.

### A list of differences as bullets (the same page)

Before: four bullets of the form "The data is a file...", "The site shows no use...", "The examples use...", "The header shows the version...".

After: a table with three rows (data, use of the calls, address in examples), with the portal and the site side by side.

Why: a difference is a comparison, and a table shows both sides at once. The fourth bullet (the version in the header) moved to the build step, where the reader sets it.

### Build and publish mixed with how it works (the same page)

Before: *What is different*, then *Build it*, then *How it is published*. The build had two code blocks, with text between them.

After: *Build it* (one code block with both commands), *Publish it*, and *How it differs* at the end.

Why: the reader comes to do a task. The task goes first. How it works is reference, and goes last.
