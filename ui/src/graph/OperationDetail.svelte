<script lang="ts">
  import Chip from "../lib/Chip.svelte";
  import CopyButton from "../lib/CopyButton.svelte";
  import Icon from "../lib/Icon.svelte";
  import Markdown from "../lib/Markdown.svelte";
  import { route } from "../lib/route.svelte";
  import { exampleBase, exampleToken, site } from "../lib/site";
  import { statusTone } from "../lib/format";
  import FilterProperties from "./FilterProperties.svelte";
  import { modelOf } from "./models";
  import { curlFor, displayPath, exampleCurl, exampleRequest, isDirectory, missingOptions, nodeKey, resourceOf, statusText, type Node } from "./reference";
  import type { ApiDocs } from "./types";

  let { node, docs }: { node: Node; docs: ApiDocs } = $props();

  const e = $derived(node.main);
  // the examples call this Dolly; on the static reference they call the real Graph
  const origin = exampleBase();
  const url = $derived(origin + displayPath(e));
  // One line for each option. What an option is, and its forms, are on the page Query options: the name links there.
  // What more an option needs on a directory object is only on those calls. Delta takes one $filter only.
  const delta = $derived(/\/delta(\(\))?$/.test(e.path));
  const options = $derived(
    (e.query ?? []).map((name) => {
      const o = docs.options.find((o) => o.name === name);
      if (delta && name === "$filter") return { name, text: "Only id eq '{id}', joined with or: the round then has these objects only.", usage: [] };
      const text = [o?.text ?? "", isDirectory(e) ? (o?.directory ?? "") : ""].filter(Boolean).join(" ");
      return { name, text, usage: o?.usage ?? [] };
    }),
  );
  const optionHref = (name: string) => route.href("api", "query-options", name);
  const gaps = $derived(missingOptions(e));
  const properties = $derived(e.schema ? (docs.filterProperties[e.schema] ?? []) : []);
  const rules = $derived(e.schema ? docs.filterRules[e.schema] : undefined);
  // what $filter takes on this call: the table of the properties, and the text of the call (closed at first)
  const advanced = $derived(rules ? rules.filter((r) => Object.values(r.operators).some((m) => m === "advanced")).length : 0);

  // a variant is a call that adds a part to the path of this one
  const suffix = (v: { path: string }) => v.path.slice(e.path.length);
  const example = (path: string) => origin + path.replace("{type}", "microsoft.graph.user");

  // the example of the call, when its page has one: the curl then sends its body
  const ex = $derived(e.notes?.example);
  const curl = $derived(ex ? exampleCurl(ex, origin, exampleToken()) : curlFor(e, origin, exampleToken()));
  // a link to this call on this page: the portal of a Dolly, or the static reference
  const link = $derived(site.isStatic ? location.origin + location.pathname + route.href("api", resourceOf(e), nodeKey(e)) : origin + "/" + route.href("api", resourceOf(e), nodeKey(e)));

  // The text of the call from the markdown files. The parts titled Filtering and Search go next to the
  // text that the code makes for $filter and $search. The other parts have a heading of their own.
  const part = (title: string) => e.notes?.sections?.find((s) => s.title.toLowerCase() === title);
  const filterNote = $derived(part("filtering"));
  const searchNote = $derived(part("search"));
  const otherNotes = $derived((e.notes?.sections ?? []).filter((s) => !["filtering", "search"].includes(s.title.toLowerCase())));
</script>

<div class="detail">
  <div class="line">
    <code class="url">{url}</code>
    <CopyButton text={url} label="Copy URL" />
    <CopyButton text={link} label="Copy link to this page" title={site.isStatic ? "A link that opens this call in this reference" : "A link that opens this call in the portal"} />
    {#if e.doc}
      <a class="btn" href={e.doc} target="_blank" rel="noopener noreferrer" title="The page of Microsoft Learn about this call">
        <Icon name="external" /> Microsoft Learn
      </a>
    {/if}
  </div>
  <p class="summary">{e.summary}</p>
  {#snippet modelLink(name: string, job: string, label = name)}
    {#if modelOf(docs.models ?? [], name)}<a class="model-link mono" href={route.href("api", "models", name, job)} title="Open the model {name}: every property, and what a call does with it">{label}</a>{:else}<span class="mono">{label}</span>{/if}
  {/snippet}
  {#if e.returns}
    <!-- what the call answers: the shape, and a link to the model of its objects (the properties are there) -->
    {@const r = e.returns}
    <div class="shape">
      <span class="label">Returns</span>
      <pre><code>{#if r.many}{"{"}
  "@odata.context": "…",
  "value": [ {@render modelLink(r.model, "get")}, … ]{#if r.delta},
  "@odata.nextLink" | "@odata.deltaLink": "…"{/if}
{"}"}{:else}{"{"}
  "@odata.context": "…",
  …the properties of a {@render modelLink(r.model, "get")}
{"}"}{/if}</code></pre>
    </div>
  {/if}
  {#if e.takes}
    <!-- what the call takes in its body -->
    {@const k = e.takes}
    <div class="shape">
      <span class="label">Body</span>
      <pre><code>{"{"}
  …the properties of a {@render modelLink(k.model, k.use)} that this call takes
{"}"}</code></pre>
    </div>
  {/if}
  {#if node.family}
    <p class="family"><code>{`{${node.family.param}}`}</code> is one of: {#each node.family.names as n, i (n)}<code>{n}</code>{i < node.family.names.length - 1 ? ", " : ""}{/each}</p>
  {/if}
  {#if e.notes?.body}
    <div class="notes"><Markdown text={e.notes.body} /></div>
  {/if}

  {#if ex}
    <!-- closed at first: the request and what it gets -->
    <details class="more">
      <summary>Example: {ex.method} → {statusText(ex.status)}</summary>
      <pre class="http"><code>{exampleRequest(ex, origin)}</code></pre>
      <pre class="http answer"><code>HTTP/1.1 {statusText(ex.status)}{ex.response ? "\n\n" + ex.response : ""}</code></pre>
      <CopyButton text={curl} label="Copy as curl" />
    </details>
  {/if}

  {#if node.variants.length}
    <h4>Also possible</h4>
    <p class="muted">These add a part to the path. They are folded into this call.</p>
    <table class="t">
      <tbody>
        {#each node.variants as v (v.path)}
          <tr>
            <td class="mono suffix">…{suffix(v)}</td>
            <td>{v.summary}</td>
            <td class="num"><CopyButton text={example(v.path)} title="Copy an example: {example(v.path)}" /></td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}

  {#if options.length || gaps.length}
    <h4>Query options</h4>
    <table class="t">
      <tbody>
        {#each options as o (o.name)}
          <tr>
            <td class="mono name"><a href={optionHref(o.name)} title="What {o.name} does, and its forms">{o.name}</a></td>
            <td>
              {o.text}
              {#if o.usage.length}
                <!-- the forms, like the help of a command: what to type, and what it does -->
                <div class="usage">
                  {#each o.usage as u (u.syntax)}
                    <div class="form">
                      <code class="syntax">{u.syntax}</code>
                      <span class="note">{u.note}</span>
                      <CopyButton text="{url}?{o.name}={u.example}" title="Copy a call with {o.name}={u.example}" />
                    </div>
                  {/each}
                </div>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#if gaps.length}
      <p class="gap" title="Graph takes these options on this call, and dollycli does not answer them yet">
        Not in dollycli yet: {#each gaps as g, i (g)}<Chip tone="amber">{g}</Chip>{i < gaps.length - 1 ? " " : ""}{/each}
      </p>
    {/if}
  {/if}

  {#if filterNote}
    <div class="callout"><span class="label">$filter on this call</span><Markdown text={filterNote.body} /></div>
  {/if}
  {#if properties.length || rules}
    <!-- the table is long: it is closed until the reader asks for it -->
    <details class="more">
      <summary>
        Supported filters on {e.schema}: {(rules ?? properties).length} properties{#if advanced}, {advanced} with operators that need an advanced query{/if}
      </summary>
      <FilterProperties {rules} {properties} schema={e.schema ?? ""} />
    </details>
  {/if}
  {#if searchNote}
    <div class="callout"><span class="label">$search on this call</span><Markdown text={searchNote.body} /></div>
  {/if}

  {#each otherNotes as n (n.title)}
    <h4>{n.title}</h4>
    <Markdown text={n.body} />
  {/each}

  <h4>Use</h4>
  {#if site.isStatic}
    <!-- the static reference says once, at the top, how to send the calls to dollycli -->
  {:else if e.calls}
    <p>
      Clients called this {e.calls} {e.calls === 1 ? "time" : "times"}.
      {#if e.errors}<Chip tone="red">{e.errors} {e.errors === 1 ? "error" : "errors"}</Chip>{/if}
      {#if e.lastStatus}Last status <Chip tone={statusTone(e.lastStatus)}>{e.lastStatus}</Chip>{/if}
    </p>
  {:else}
    <p class="muted">No client has called this yet.</p>
  {/if}
  <p class="example">
    <code class="curl">{curl}</code>
    <CopyButton text={curl} label="Copy as curl" />
  </p>
</div>

<style>
  .detail :global(h4) { margin: 20px 0 4px; font-size: 13px; font-weight: 600; }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .url { margin-right: 4px; overflow-wrap: anywhere; }
  .summary { margin-top: 10px; max-width: 80ch; }
  .shape { margin-top: 8px; }
  .shape .label { display: block; margin-bottom: 2px; font-size: 12px; font-weight: 600; color: var(--muted); }
  .shape pre { margin: 0; padding: 8px 10px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); overflow-x: auto; }
  .model-link { color: var(--primary); font-weight: 600; text-decoration: underline; }
  .notes { margin-top: 6px; }
  .usage { margin-top: 8px; display: grid; gap: 6px; }
  .usage .form { display: grid; grid-template-columns: minmax(0, 28rem) minmax(0, 1fr) auto; gap: 2px 16px; align-items: start; }
  .usage .syntax { color: var(--text); overflow-wrap: anywhere; }
  @media (max-width: 800px) { .usage .form { grid-template-columns: minmax(0, 1fr) auto; } .usage .note { grid-column: 1; } }
  /* what the files say about this call, next to what the code says about all calls */
  .family { margin-top: 6px; }
  .family code { padding: 0.1em 0.35em; font-size: 0.9em; background: color-mix(in srgb, var(--text) 9%, transparent); border-radius: 4px; }
  .name a { color: var(--primary); text-decoration: none; }
  .name a:hover { text-decoration: underline; }
  .more { margin-top: 10px; }
  .more summary { cursor: pointer; color: var(--muted); font-weight: 500; }
  .more summary:hover { color: var(--text); }
  .more[open] summary { margin-bottom: 6px; }
  .http { margin: 0 0 8px; padding: 8px 10px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); overflow-x: auto; }
  .http.answer { color: var(--muted); }
  .callout { margin-top: 10px; padding: 2px 0 2px 12px; border-left: 2px solid var(--primary); }
  .callout .label { display: block; margin-bottom: 2px; font-size: 12px; font-weight: 600; color: var(--muted); }
  .detail p { margin: 4px 0; }
  .detail table { margin-top: 6px; }
  .detail .t td { padding: 5px 10px; vertical-align: top; }
  .detail .t tbody tr:hover { background: transparent; }
  /* the head of a table in the detail is not sticky, and it has the color of the row that is open */
  .detail :global(.t th) { position: static; background: transparent; }
  .suffix, .name { white-space: nowrap; color: var(--text); width: 1%; }
  .example { display: flex; align-items: center; gap: 4px; }
  .curl { overflow-wrap: anywhere; color: var(--muted); }
  .gap { margin-top: 10px; }
  a.btn { text-decoration: none; }
</style>
