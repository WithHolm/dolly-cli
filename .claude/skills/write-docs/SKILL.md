---
name: write-docs
description: Write or edit documentation in this repo (docs/, graph/docs/, README, any .md page for readers). Use for a new page, a change to a page, or a doc that a code change needs. It sets the page type, the style (ASD-STE100), the checks, and a reader test by a subagent.
---

# write-docs

A page has one job and one reader. Write less, and make every sentence true.

The repo rules in [CLAUDE.md](../../../CLAUDE.md) (section *Writing docs*) also apply: where a page goes, real links, a short README.

## Steps

1. **Choose the page type.** Read [references/templates.md](references/templates.md). Use one type per page. If the text needs two types, make two pages and link them.
2. **Collect the facts first.** Read the code, run the command, call the endpoint. Write down each fact and where it came from. A fact you cannot check is marked *guess* in the page, or left out.
3. **Look for the same text elsewhere.** If another page, a README, or a code comment says it, link to it. Do not say it again.
4. **Write to the template.** Follow [references/style.md](references/style.md). Show the example before you explain it.
5. **Cut.** Read [the cutting pass](references/style.md#the-cutting-pass) and do it on every sentence.
6. **Run the mechanical check** and fix every finding, or say why it stays:

   ```
   go run ./.claude/skills/write-docs/doccheck <file.md>...
   ```

7. **Run the reader test** (below). Apply what it finds. Then run the check of step 6 again.
8. **Report** to the user. Give the page type and the scores of each reader round. Say what you changed, and what you did not change and why.

## The reader test

A subagent reads the page as a reader. Start it with the Agent tool and `model: "haiku"`, the lowest tier. A page that a small model understands is clear. The prompt is in [references/reader-test.md](references/reader-test.md): put the path of the page in it.

- Give it the path of the page only. Do not explain the page to it: the page must stand alone.
- It gives a score from 1 to 10 for each criterion, the questions it still has, and the sentences it would cut.
- **Do not take its words as facts.** It can be wrong about the code. Check each suggestion against the code before you apply it. Reject a suggestion that adds a claim you cannot check.
- Apply what is true and useful. If the lowest score is under 8, run the test again on the new page. Stop after 3 rounds, and tell the user what is still under 8.
- Run it for a new page and for a change to more than a few lines. Skip it for a typo or a link fix.

## Examples

[references/examples.md](references/examples.md) has a good page from this repo and before/after pairs. When the user corrects a doc, add the pair there.
