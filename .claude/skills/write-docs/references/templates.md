# Page types and templates

Choose the type from the question that the reader has. One page has one type.

| Type | The reader asks | Shape |
|---|---|---|
| How-to | How do I do X? | The goal, the steps, the result. No background. |
| Reference | What exactly does X do? | Tables and fixed fields. No story. |
| Explanation | Why does X work like this? | Short prose: the reason, the trade-off, what was rejected. |
| Tutorial | Teach me X from the start. | Numbered steps on one path, with a result that works at the end. |

Most pages in `docs/` are a how-to with a reference part. That is fine when the reference part is a table at the end. Background longer than two sentences goes to its own explanation page.

A field that is empty is deleted. Do not write "None" or "Not applicable" as prose.

## How-to

```
# <Do the thing>              a verb and an object: "Run in a container"

<one sentence: what you get at the end>

<the command or the steps, numbered when the order matters>

<the result: what the reader sees when it worked>

## <Variant or setting>        only when it changes what the reader does

## What to know                short bullets: limits, traps, differences from Graph
```

## Reference: one call of the API

```
## <METHOD> <path>

<one line: what it does, verb first>

<a minimal example that works as written: the request, then the response>

| Parameter | In | Type | What it does |       only the parameters that exist

| Status | When | Error code and text |         the exact text, from a real response

Differences from Graph: each one marked *checked* (spec, Learn, or the real Graph) or *guess*.
Permissions: the least that works, delegated and application.
```

## Reference: a command, a setting, a file

A table: the name, what it does, the default, an example. One row for each item. Text under the table only for what does not fit in a row.

## Explanation

```
# <The subject>

<the answer in two sentences>

## Why                         the reason, with the fact that shows it
## What was rejected           the other way, and why not (short)
## Limits                      what this does not do
```

## Tutorial

Numbered steps on one path. Each step is one action and what the reader sees after it. No choices inside a tutorial: put them in a how-to.
