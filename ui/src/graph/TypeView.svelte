<script lang="ts">
  import { exampleOf } from "./models";
  import TypeTree from "./TypeTree.svelte";
  import type { TypeModel } from "./types";

  // A type, in two views that are tabs: the schema (its parts, in a table) or an example of its value.
  let { types, name }: { types: TypeModel[]; name: string } = $props();

  let tab = $state<"schema" | "example">("schema");
  const example = $derived(JSON.stringify(exampleOf(types, name), null, 2));
  const tabs = [
    { id: "schema", label: "Schema" },
    { id: "example", label: "Example" },
  ] as const;
</script>

<div class="tabs" role="tablist" aria-label="View of {name}">
  {#each tabs as t (t.id)}
    <button type="button" role="tab" aria-selected={tab === t.id} class={{ on: tab === t.id }} onclick={() => (tab = t.id)}>{t.label}</button>
  {/each}
</div>
<div role="tabpanel">
  {#if tab === "schema"}
    <TypeTree {types} {name} />
  {:else}
    <pre class="example"><code>{example}</code></pre>
  {/if}
</div>

<style>
  .tabs { display: flex; gap: 2px; margin-bottom: 6px; border-bottom: 1px solid var(--line); }
  .tabs button { padding: 4px 12px; margin-bottom: -1px; font: inherit; color: var(--muted); background: none; border: 0; border-bottom: 2px solid transparent; cursor: pointer; }
  .tabs button:hover { color: var(--text); }
  .tabs button.on { color: var(--primary); border-bottom-color: var(--primary); font-weight: 600; }
  .example { margin: 0; padding: 8px 10px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); overflow-x: auto; max-height: 20rem; }
</style>
