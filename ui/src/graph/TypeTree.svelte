<script lang="ts">
  import Self from "./TypeTree.svelte";
  import Chip from "../lib/Chip.svelte";
  import { route } from "../lib/route.svelte";
  import { typeOf } from "./models";
  import type { TypeModel } from "./types";

  // The parts of a type that a property is made of (passwordProfile has its own properties). A part that is a type
  // itself opens in place, one level at a time, so a type that points to itself does no harm.
  let { types, name }: { types: TypeModel[]; name: string } = $props();

  const t = $derived(typeOf(types, name));
  let open = $state<Record<string, boolean>>({});
</script>

{#if t?.kind === "enum"}
  <p class="values">
    One of:
    {#each t.values ?? [] as v, i (v)}<code>{v}</code>{i < (t.values?.length ?? 0) - 1 ? ", " : ""}{/each}
  </p>
{:else if t}
  <table class="t nested">
    <thead><tr><th>Property</th><th>Type</th></tr></thead>
    <tbody>
      {#each t.properties ?? [] as p (p.name)}
        <tr>
          <td class="mono name">{p.name}</td>
          <td>
            {#if p.ref}
              <button type="button" class="open mono" aria-expanded={!!open[p.name]} onclick={() => (open[p.name] = !open[p.name])} title="Show the parts of {p.ref}">
                <span class={["chev", open[p.name] && "turned"]}>▸</span>{p.type}
              </button>
              <a class="page" href={route.href("api", "models", p.ref)} title="Open {p.ref} as a page">page</a>
            {:else}
              <span class="mono">{p.type}</span>
            {/if}
            {#if p.nullable}<Chip title="The value can be null">null</Chip>{/if}
          </td>
        </tr>
        {#if p.ref && open[p.name]}
          <tr class="child"><td colspan="2"><Self {types} name={p.ref} /></td></tr>
        {/if}
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .values { margin: 4px 0; }
  .nested { margin: 4px 0 4px 0; }
  .child > td { padding: 0 0 6px 18px; border-left: 2px solid var(--line); }
  .open { display: inline-flex; align-items: center; gap: 4px; padding: 0; font: inherit; color: var(--primary); background: none; border: 0; cursor: pointer; }
  .chev { display: inline-block; transition: transform 0.12s; }
  .chev.turned { transform: rotate(90deg); }
  .page { margin-left: 6px; font-size: 12px; }
</style>
