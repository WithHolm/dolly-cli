<script lang="ts">
  import Chip from "../lib/Chip.svelte";
  import { route } from "../lib/route.svelte";
  import { columnsOf, createText, findCall, modelOf, typeOf, updateText, USES, useOf, visibleProperties } from "./models";
  import { referenceHref } from "./reference";
  import TypeView from "./TypeView.svelte";
  import type { ApiDocs } from "./types";

  // The page Models: for a kind of object, every property with what a call can do with it (read, make, change,
  // $filter), and the links to other kinds. The address says which model, and for which job:
  // #/api/models/<model>/<get|post|patch>. The menu on the left lists the models.
  let { docs, open, job }: { docs: ApiDocs; open: string; job: string } = $props();

  const models = $derived(docs.models ?? []);
  const types = $derived(docs.types ?? []);
  // the address can name a type (#/api/models/passwordProfile) in place of a model: the page of a part of an object
  const typeModel = $derived(typeOf(types, open));
  const model = $derived(modelOf(models, open) ?? models[0]);
  // a property that is made of a type opens in place, with an example of its value
  let shown = $state<Record<string, boolean>>({});
  const use = $derived(useOf(job));
  const cols = $derived(columnsOf(use));
  let text = $state("");
  const rows = $derived(model ? visibleProperties(model, text, use) : []);
  const hrefOf = (name: string, u = "all") => (u === "all" ? route.href("api", "models", name) : route.href("api", "models", name, u));
  const callHref = (call: string) => {
    const e = findCall(docs.endpoints, call);
    return e ? referenceHref(docs.endpoints, e) : "";
  };
  const hidden = $derived(model ? model.properties.length - rows.length : 0);
  const jobText = $derived(
    {
      all: "",
      get: "What a GET gives when the call has no $select. The other properties need $select.",
      post: "What the POST that makes an object takes. Properties marked needed must be in the body.",
      patch: "What the PATCH that changes an object takes. A property that is not here is refused.",
    }[use],
  );
</script>

{#if typeModel}
  <section>
    <h3 class="mono">{typeModel.name}</h3>
    <p>
      {typeModel.kind === "enum" ? "A list of values." : "A type with properties of its own. It is a part of an object, not an object with an ID."}
      Back to the <a href={route.href("api", "models")}>models</a>.
    </p>
    <TypeView {types} name={typeModel.name} />
  </section>
{:else if model}
  <section>
    <h3 class="mono">{model.name}</h3>
    <p>
      {#if model.base}A kind of <a class="mono" href={hrefOf(model.base)}>{model.base}</a>.{/if}
      {#if model.resource}The calls are on the page <a href={route.href("api", model.resource)}>{model.resource}</a>.{/if}
    </p>

    <!-- the job picks the model that fits it: what a call gives, or what it takes -->
    <div class="controls">
      <div class="uses" role="group" aria-label="The job of the model">
        {#each USES as u (u.id)}
          <a href={hrefOf(model.name, u.id)} class={{ on: use === u.id }} aria-current={use === u.id ? "page" : undefined} title={u.title}>{u.label}</a>
        {/each}
      </div>
      <input type="search" placeholder="Filter the properties" aria-label="Filter the properties" bind:value={text} />
      <span class="faint count">{rows.length} of {model.properties.length}</span>
    </div>
    {#if jobText}<p class="note">{jobText}</p>{/if}
    {#if use === "post" && model.required?.length}
      <p>
        The call needs
        {#each model.required as r, i (r)}<code>{r}</code>{i < model.required.length - 1 ? ", " : ""}{/each}.
      </p>
    {/if}

    <div class="scroll">
      <table class="t props">
        <thead>
          <tr>
            <th>Property</th><th>Type</th>
            {#if cols.read}<th>Read</th>{/if}
            {#if cols.make}<th>Make</th>{/if}
            {#if cols.change}<th>Change</th>{/if}
            {#if cols.filter}<th>$filter</th>{/if}
          </tr>
        </thead>
        <tbody>
          {#each rows as p (p.name)}
            <tr>
              <td class="mono name">{p.name}</td>
              <td>
                {#if p.ref}
                  <button type="button" class="open mono" aria-expanded={!!shown[p.name]} onclick={() => (shown[p.name] = !shown[p.name])} title="Show the parts of {p.ref}, and an example">
                    <span class={["chev", shown[p.name] && "turned"]}>▸</span>{p.type}
                  </button>
                  <a class="page" href={route.href("api", "models", p.ref)} title="Open {p.ref} as a page">page</a>
                {:else}
                  <span class="mono">{p.type}</span>
                {/if}
                {#if p.readOnly}<Chip title="Graph sets this property. A call cannot">read-only</Chip>{/if}
                {#if p.nullable}<Chip title="The value can be null">null</Chip>{/if}
                {#if p.note}<div class="faint note">{p.note}</div>{/if}
              </td>
              {#if cols.read}<td>{p.default ? "default" : "$select"}</td>{/if}
              {#if cols.make}
                <td>
                  {#if p.create === "required"}<Chip tone="amber" title="The call that makes an object needs it">needed</Chip>{:else}{createText(p)}{/if}
                  {#if p.notKept}<Chip title="dollycli takes it and keeps no password">not kept</Chip>{/if}
                </td>
              {/if}
              {#if cols.change}<td>{updateText(p)}</td>{/if}
              {#if cols.filter}<td class="filter">{p.filter ?? ""}</td>{/if}
            </tr>
            {#if p.ref && shown[p.name]}
              <tr class="child">
                <td colspan="6">
                  <TypeView {types} name={p.ref} />
                </td>
              </tr>
            {/if}
          {:else}
            <tr><td colspan="6" class="faint">No property matches.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if hidden && !text && use !== "all"}
      <p class="faint note">{hidden} more properties are not in this view. <a href={hrefOf(model.name)}>Show all</a>.</p>
    {/if}

    <h4>Links to other models</h4>
    <p class="note">A link is read with <code>$expand</code>, or with a call on its path. A call can change some of them, and dollycli has no call for the others.</p>
    {#if model.relations.length}
      <div class="scroll">
        <table class="t">
          <thead><tr><th>Link</th><th>Points to</th><th>Calls of dollycli</th></tr></thead>
          <tbody>
            {#each model.relations as r (r.name)}
              {@const target = modelOf(models, r.type)}
              <tr>
                <td class="mono name">{r.name}</td>
                <td>
                  {#if target}<a class="mono" href={hrefOf(target.name)}>{r.type}</a>{:else}<span class="mono">{r.type}</span>{/if}
                  {#if r.many}<Chip title="A list of objects">many</Chip>{:else}<Chip title="One object">one</Chip>{/if}
                </td>
                <td>
                  {#each r.calls ?? [] as c (c)}
                    {@const href = callHref(c)}
                    <div class="call">{#if href}<a class="mono" {href}>{c}</a>{:else}<span class="mono">{c}</span>{/if}</div>
                  {:else}
                    <span class="faint">Not in dollycli</span>
                  {/each}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <p class="faint">This model has no links in dollycli.</p>
    {/if}

    {#if model.other?.length}
      <details class="more">
        <summary>{model.other.length} more that Graph lists and dollycli does not serve</summary>
        <p class="mono other">{model.other.join(", ")}</p>
      </details>
    {/if}
  </section>
{/if}

<style>
  h3 { margin-bottom: 4px; }
  h4 { margin: 20px 0 4px; font-size: 13px; font-weight: 600; }
  p { max-width: 80ch; margin: 4px 0; }
  .controls { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; margin: 12px 0 8px; }
  .controls input { width: 16rem; max-width: 100%; }
  .uses { display: inline-flex; border: 1px solid var(--line); border-radius: var(--radius); overflow: hidden; }
  .uses a { padding: 4px 12px; color: var(--muted); text-decoration: none; }
  .uses a + a { border-left: 1px solid var(--line); }
  .uses a:hover { color: var(--text); background: var(--sunken); }
  .uses a.on { color: var(--primary); background: var(--primary-soft); font-weight: 600; }
  .count { font-variant-numeric: tabular-nums; }
  table { margin-top: 6px; }
  .t td, .t th { vertical-align: top; }
  .name { white-space: nowrap; }
  .filter { color: var(--muted); font-size: 12px; max-width: 22rem; }
  .call { overflow-wrap: anywhere; }
  .other { overflow-wrap: anywhere; color: var(--muted); }
  .more { margin-top: 12px; }
  .more summary { cursor: pointer; color: var(--muted); font-weight: 500; }
  .scroll { overflow-x: auto; }
  .open { display: inline-flex; align-items: center; gap: 4px; padding: 0; font: inherit; color: var(--primary); background: none; border: 0; cursor: pointer; }
  .chev { display: inline-block; transition: transform 0.12s; }
  .chev.turned { transform: rotate(90deg); }
  .page { margin-left: 6px; font-size: 12px; }
  .note { margin-top: 2px; font-size: 12px; }
  .child > td { padding: 4px 0 10px 18px; background: var(--sunken); }
</style>
