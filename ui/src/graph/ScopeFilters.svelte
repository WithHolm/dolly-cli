<script lang="ts">
  import { graphGet, graphSend } from "../lib/graphApi";
  import { notices } from "../lib/notice.svelte";
  import { isUnary, OPERATORS, scopeGroups, sourceAttributes, withScope, type FilterGroup, type SyncJobRow } from "./provisioning";

  // Scoping filters, as the page "Scoping filters" of Entra has them: one list for users and one for groups. A filter has clauses (an attribute, an operator, and a value), and
  // all the clauses of a filter must be true. An object that passes any of the filters is in scope. With no filter, everything that the scope setting lets through is provisioned.
  // They are the `scope` of the object mapping in the schema, so a save is the same PUT of the schema that a tool makes.
  let { row, onsaved }: { row: SyncJobRow; onsaved?: () => void } = $props();

  type Kind = "User" | "Group";
  const schemaPath = $derived(`/servicePrincipals/${row.servicePrincipal}/synchronization/jobs/${row.job.id}/schema`);

  let kind = $state<Kind>("User");
  let schema = $state.raw<Record<string, unknown> | null>(null);
  let drafts = $state<Record<Kind, FilterGroup[]>>({ User: [], Group: [] });
  let error = $state("");
  let saving = $state(false);

  async function load() {
    error = "";
    try {
      const s = await graphGet<Record<string, unknown>>(schemaPath);
      schema = s;
      drafts = { User: scopeGroups(s, "User"), Group: scopeGroups(s, "Group") };
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }
  $effect(() => {
    void load();
  });

  const attributes = $derived(schema ? sourceAttributes(schema, kind) : []);
  const groups = $derived(drafts[kind]);
  const noun = $derived(kind === "User" ? "users" : "groups");

  const blank = () => ({ sourceOperandName: attributes[0] ?? "", operatorName: "EQUALS", targetOperand: { values: [""] } });
  function addFilter() {
    drafts[kind] = [...groups, { clauses: [blank()] }];
  }
  function removeFilter(i: number) {
    drafts[kind] = groups.filter((_, j) => j !== i);
  }
  function addClause(g: FilterGroup) {
    g.clauses.push(blank());
  }
  function removeClause(g: FilterGroup, i: number) {
    g.clauses.splice(i, 1);
  }
  const setValue = (c: FilterGroup["clauses"][number], v: string) => (c.targetOperand = { values: v === "" ? [] : [v] });

  async function save() {
    // read the schema again: it may have been changed in the Schema tab, and only the scope of this kind is ours
    // what is saved is what was on the screen at the click: the kind, the path, and a copy of the drafts are taken before the first await
    const path = schemaPath;
    const saveKind = kind;
    const saveNoun = noun;
    const toSave: FilterGroup[] = $state.snapshot(groups);
    saving = true;
    error = "";
    try {
      const bad = toSave.flatMap((g) => g.clauses).find((c) => !c.sourceOperandName.trim() || (!isUnary(c.operatorName) && !c.targetOperand.values[0]?.trim()));
      if (bad) throw new Error("Every clause needs an attribute, and a value unless the operator is IS TRUE, IS FALSE, IS NULL, or IS NOT NULL.");
      const current = await graphGet<Record<string, unknown>>(path);
      const next = withScope(current, saveKind, toSave);
      await graphSend("PUT", path, next);
      notices.info(`Saved the scoping filters for ${saveNoun}.`);
      await load();
      onsaved?.();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      saving = false;
    }
  }
</script>

<div class="kinds" role="group" aria-label="Which objects">
  <button type="button" class="btn" class:primary={kind === "User"} disabled={saving} onclick={() => (kind = "User")}>Users <span class="n">{drafts.User.length}</span></button>
  <button type="button" class="btn" class:primary={kind === "Group"} disabled={saving} onclick={() => (kind = "Group")}>Groups <span class="n">{drafts.Group.length}</span></button>
</div>

<p class="note">
  A scoping filter keeps {noun} out of the provisioning by what they are. All the clauses of one filter must be true, and a {kind === "User" ? "user" : "group"} that passes <em>any</em> filter is
  in scope. A filter on a value that is empty is false, except IS NULL. A multi-valued attribute cannot be filtered. Text is compared with the case (EQUALS, INCLUDES, REGEX MATCH).
  A {kind === "User" ? "user" : "group"} that was sent and then leaves the scope is {kind === "User" ? "disabled in the target" : "deleted in the target"}.
</p>

{#if !schema && !error}
  <p class="note">Loading the schema…</p>
{:else if schema}
  {#if !groups.length}
    <p class="none">No scoping filters for {noun}. Everything that the scope setting lets through is provisioned.</p>
  {/if}

  {#each groups as g, i (i)}
    <fieldset disabled={saving}>
      <legend>Scoping filter {i + 1}</legend>
      {#each g.clauses as c, j (j)}
        <div class="clause">
          <label class="a">
            <span class="sr">Attribute</span>
            <input type="text" list="attrs-{kind}" bind:value={c.sourceOperandName} placeholder="Attribute" spellcheck="false" />
          </label>
          <label class="o">
            <span class="sr">Operator</span>
            <select bind:value={c.operatorName}>
              {#each OPERATORS as o (o.name)}<option value={o.name}>{o.label}</option>{/each}
            </select>
          </label>
          <label class="v">
            <span class="sr">Value</span>
            <input type="text" value={c.targetOperand.values[0] ?? ""} oninput={(e) => setValue(c, e.currentTarget.value)} disabled={isUnary(c.operatorName)} placeholder={isUnary(c.operatorName) ? "" : "Value"} spellcheck="false" />
          </label>
          <button type="button" class="btn ghost" title="Remove the clause" onclick={() => removeClause(g, j)}>Remove</button>
        </div>
        {#if j < g.clauses.length - 1}<div class="and">AND</div>{/if}
      {/each}
      <div class="foot">
        <button type="button" class="btn ghost" onclick={() => addClause(g)}>Add clause</button>
        <button type="button" class="btn ghost danger" onclick={() => removeFilter(i)}>Remove the filter</button>
      </div>
    </fieldset>
    {#if i < groups.length - 1}<div class="or">OR</div>{/if}
  {/each}

  <datalist id="attrs-{kind}">{#each attributes as a (a)}<option value={a}></option>{/each}</datalist>
{/if}

{#if error}<p class="error" role="alert">{error}</p>{/if}
<div class="actions">
  <button type="button" class="btn" onclick={addFilter} disabled={!schema || saving}>Add scoping filter</button>
  <button type="button" class="btn primary" class:busy={saving} onclick={save} disabled={saving || !schema}>Save</button>
</div>

<style>
  .kinds { display: flex; gap: 6px; margin: 0 0 10px; }
  .n { opacity: 0.7; margin-left: 4px; }
  .note { margin: 0 0 10px; color: var(--muted); font-size: 12px; max-width: 72ch; }
  .none { color: var(--faint); }
  fieldset { border: 1px solid var(--line); border-radius: var(--radius); padding: 10px 12px; margin: 0; display: grid; gap: 6px; }
  legend { font-weight: 600; padding: 0 6px; }
  .clause { display: grid; grid-template-columns: minmax(130px, 1fr) minmax(150px, 1fr) minmax(130px, 1fr) auto; gap: 8px; align-items: center; }
  .clause label { display: block; }
  .clause input, .clause select { width: 100%; box-sizing: border-box; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .and, .or { color: var(--faint); font-size: 11px; font-weight: 600; letter-spacing: 0.06em; }
  .and { padding-left: 4px; }
  .or { text-align: center; margin: 6px 0; }
  .foot { display: flex; gap: 8px; margin-top: 4px; }
  .error { margin: 8px 0 0; color: var(--red); }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 12px; }
</style>
