<script lang="ts">
  import { fillDates, render } from "./markdown";
  import { exampleBase, exampleToken } from "./site";

  // The text of a documentation file. render() escapes all of it, so {@html} cannot add a tag.
  // {base} and {token} are the address and the token of the examples: this dollycli, or the real Graph on the static site.
  let { text }: { text: string } = $props();
  const html = $derived(render(fillDates(text).replaceAll("{base}", exampleBase()).replaceAll("{token}", exampleToken())));
</script>

<div class="md">{@html html}</div>

<style>
  .md { max-width: 80ch; }
  .md :global(p) { margin: 6px 0; }
  .md :global(ul), .md :global(ol) { margin: 6px 0; padding-left: 20px; }
  .md :global(li) { margin: 2px 0; }
  /* inline code: a light tint of the text color, so it shows on any background (the page, an open call, a callout) in both themes */
  .md :global(code) { padding: 0.1em 0.35em; font-size: 0.9em; background: color-mix(in srgb, var(--text) 9%, transparent); border-radius: 4px; overflow-wrap: anywhere; }
  .md :global(pre) { margin: 8px 0; padding: 8px 10px; overflow-x: auto; font-size: 12.5px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
  .md :global(pre code) { padding: 0; background: none; border: 0; overflow-wrap: normal; }
  .md :global(table) { margin: 8px 0; border-collapse: collapse; font-size: 13px; }
  .md :global(th), .md :global(td) { padding: 4px 12px 4px 0; text-align: left; vertical-align: top; border-bottom: 1px solid var(--line); }
  .md :global(th) { font-weight: 600; color: var(--muted); }
  /* the first column names a thing ({locale}, a stream): it stays on one line */
  .md :global(td:first-child) { white-space: nowrap; }
  .md :global(a) { color: var(--primary); }
  .md :global(h4), .md :global(h5), .md :global(h6) { margin: 12px 0 2px; font-size: 13px; font-weight: 600; }
  .md :global(:first-child) { margin-top: 0; }
  .md :global(:last-child) { margin-bottom: 0; }
</style>
