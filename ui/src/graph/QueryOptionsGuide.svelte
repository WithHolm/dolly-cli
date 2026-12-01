<script lang="ts">
  import Chip from "../lib/Chip.svelte";
  import CopyButton from "../lib/CopyButton.svelte";
  import { exampleBase } from "../lib/site";
  import type { ApiDocs } from "./types";

  // The page Query options: what each option does, with its forms and an example. The calls link to a
  // section of it (#/api/query-options/$filter), and the section that a link names is scrolled into view.
  let { docs, open }: { docs: ApiDocs; open: string } = $props();

  const base = exampleBase() + "/v1.0/";
  // the resource that an example is for, as a path: the forms of $filter say it
  const collection: Record<string, string> = { user: "users", servicePrincipal: "servicePrincipals", group: "groups" };
  // Authorization is a header of every call, not an option: the site and the portal say it elsewhere
  const options = $derived(docs.options.filter((o) => o.name !== "Authorization"));

  const reveal = (name: string) => (el: HTMLElement) => {
    if (name === open) el.scrollIntoView({ block: "start" });
  };
</script>

{#each options as o (o.name)}
  <section id={o.name} class={{ target: o.name === open }} {@attach reveal(o.name)}>
    <h3 class="mono">{o.name}</h3>
    <p>{o.text}</p>
    {#if o.directory}<p>On a directory object (a user, a group, a service principal, an application): {o.directory}</p>{/if}

    {#if o.usage?.length}
      <div class="forms">
        {#each o.usage as u (u.syntax)}
          <code>{u.syntax}</code>
          <span>{u.note}</span>
        {/each}
      </div>
    {/if}

    {#if o.name === "$filter"}
      <table class="t">
        <thead><tr><th>Form</th><th>Example</th><th>Note</th></tr></thead>
        <tbody>
          {#each docs.filterForms as f (f.name)}
            {@const call = `${base}${collection[f.resource] ?? "users"}?$filter=${f.example}`}
            <tr>
              <td>
                <div>{f.name}</div>
                <code class="faint">{f.syntax}</code>
              </td>
              <td>
                <div class="example">
                  <code>{f.example}</code>
                  <CopyButton text={call} title="Copy the call: {call}" />
                </div>
              </td>
              <td>
                {f.note}
                {#if f.needsConsistency}<Chip tone="amber" title="Send the header ConsistencyLevel: eventual, and $count=true">advanced query</Chip>{/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
      <p>Which properties a form works on is under <em>Supported filters</em> on each call.</p>
    {/if}

    {#if o.name === "$search"}
      {@const s = docs.searchForm}
      {@const call = `${base}users?$search=${s.example}`}
      <p><code>{s.syntax}</code></p>
      <p>{s.note}</p>
      <p class="example">
        <code>{s.example}</code>
        <CopyButton text={call} title="Copy the call: {call}" />
      </p>
    {/if}
  </section>
{/each}

<style>
  section { padding: 12px 0 16px; border-top: 1px solid var(--line); scroll-margin-top: 64px; }
  section.target h3 { color: var(--primary); }
  h3 { margin-bottom: 4px; }
  p { max-width: 80ch; margin-top: 4px; }
  .forms { display: grid; grid-template-columns: minmax(0, 28rem) minmax(0, 1fr); gap: 4px 16px; margin: 8px 0; }
  .forms code { overflow-wrap: anywhere; }
  table { margin-top: 8px; }
  .example { display: flex; align-items: center; gap: 4px; }
  .example code { overflow-wrap: anywhere; }
  @media (max-width: 720px) {
    .forms { grid-template-columns: minmax(0, 1fr); }
  }
</style>
