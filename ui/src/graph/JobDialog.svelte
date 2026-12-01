<script lang="ts">
  import { untrack } from "svelte";
  import { graph } from "../lib/api";
  import { graphGet, graphSend } from "../lib/graphApi";
  import { notices } from "../lib/notice.svelte";
  import Chip from "../lib/Chip.svelte";
  import Dialog from "../lib/Dialog.svelte";
  import Tabs from "../lib/Tabs.svelte";
  import { parseSchema, SCOPES, scopeOfValues, type JobTab, type Scope, type SyncJobRow } from "./provisioning";
  import ScopeFilters from "./ScopeFilters.svelte";

  // One job: its settings (the address, the token, and the scope), its scoping filters, and its schema as JSON. The settings go through the admin API, which changes only the
  // secrets that are sent (the Graph call replaces all of them, and the page does not know the token). The scoping filters and the schema are the PUT of the schema that a tool makes.
  let {
    row,
    tab,
    scimUrl,
    onclose,
    navigate,
    changed,
  }: { row: SyncJobRow; tab: JobTab; scimUrl: string; onclose: () => void; navigate: (tab: JobTab) => void; changed: () => Promise<void> } = $props();

  const TABS = [
    { id: "credentials", label: "Admin credentials" },
    { id: "scoping", label: "Scoping filters" },
    { id: "schema", label: "Schema" },
  ];
  const sync = $derived(`/servicePrincipals/${row.servicePrincipal}/synchronization`);
  const has = (key: string) => (row.secrets ?? []).includes(key);

  // ---- admin credentials and the scope ----
  // The token is never given back, so its field starts empty: empty means "keep it". The address and the scope start with what is saved.
  // (the page reads the jobs every 2 seconds, so `row` changes while the person types: the form takes the saved values once)
  let url = $state(untrack(() => row.values?.BaseAddress ?? ""));
  let token = $state("");
  let scope = $state<Scope>(untrack(() => scopeOfValues(row.values)));
  // what the form started with: a field is sent only when the person changed it from this, so a value that another client saved meanwhile is not put back
  let baseUrl = $state(untrack(() => row.values?.BaseAddress ?? ""));
  let baseScope = $state<Scope>(untrack(() => scopeOfValues(row.values)));
  let saving = $state(false);
  let error = $state("");
  const dirty = $derived(url.trim() !== baseUrl || token !== "" || scope !== baseScope);

  async function saveSettings(e?: SubmitEvent) {
    e?.preventDefault();
    error = "";
    saving = true;
    try {
      const changes: Record<string, string> = {};
      if (url.trim() !== baseUrl) changes.BaseAddress = url.trim();
      if (token) changes.SecretToken = token;
      if (scope !== baseScope) changes.SyncAll = scope === "assigned" ? "False" : "True";
      await graph.patch(`/sync/service-principals/${row.servicePrincipal}/secrets`, changes);
      token = "";
      baseUrl = url.trim();
      baseScope = scope;
      notices.info("Saved the settings.");
      await changed();
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    } finally {
      saving = false;
    }
  }
  function useTarget() {
    url = scimUrl;
    if (!token && !has("SecretToken")) token = "dolly"; // the target takes any token, and the job needs one
  }

  async function test() {
    error = "";
    try {
      await graphSend("POST", `${sync}/jobs/${row.job.id}/validateCredentials`, { useSavedCredentials: true });
      notices.info("The endpoint answered.");
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    }
  }

  // ---- schema ----
  let text = $state("");
  let loadedSchema = $state(false);
  let schemaError = $state("");
  let savingSchema = $state(false);

  async function loadSchema() {
    schemaError = "";
    try {
      text = JSON.stringify(await graphGet(`${sync}/jobs/${row.job.id}/schema`), null, 2);
      loadedSchema = true;
    } catch (err) {
      schemaError = err instanceof Error ? err.message : String(err);
    }
  }
  $effect(() => {
    if (tab === "schema" && !loadedSchema) void loadSchema();
  });

  async function saveSchema() {
    const { schema, error: bad } = parseSchema(text);
    if (!schema) {
      schemaError = bad!;
      return;
    }
    savingSchema = true;
    schemaError = "";
    try {
      await graphSend("PUT", `${sync}/jobs/${row.job.id}/schema`, schema);
      notices.info("Saved the schema.");
      await loadSchema(); // the version is new, and the server may have filled in what was left out
    } catch (err) {
      schemaError = err instanceof Error ? err.message : String(err);
    } finally {
      savingSchema = false;
    }
  }
</script>

<Dialog title="Provisioning of {row.displayName}" {onclose}>
  {#snippet subtitle()}<span class="faint">Job</span><code>{row.job.id}</code>{/snippet}
  {#snippet tabs()}<Tabs items={TABS} selected={tab} onselect={(id) => navigate(id as JobTab)} label="Details of the job" prefix="job" />{/snippet}

  <div role="tabpanel" id="jobpanel-{tab}" aria-labelledby="jobtab-{tab}" tabindex="-1">
    {#if tab === "credentials"}
      <form onsubmit={saveSettings}>
        <div class="builtin">
          <button type="button" class="btn" onclick={useTarget} disabled={!scimUrl} title="Fill in the address of the SCIM server that dollycli has">Use the built-in SCIM target</button>
          <span class="hint">A SCIM server in dollycli, to try a job with no app of your own.</span>
        </div>
        <label>
          <span class="key">Tenant URL <span class="hint">(<code>BaseAddress</code>)</span></span>
          <input type="text" bind:value={url} placeholder="http://localhost:5000/scim" autocomplete="off" spellcheck="false" />
          <span class="hint">The SCIM endpoint. A job calls this address and no other.</span>
        </label>
        <label>
          <span class="key">Secret token {#if has("SecretToken")}<Chip tone="green">set</Chip>{:else}<Chip>not set</Chip>{/if}</span>
          <input type="password" bind:value={token} autocomplete="off" spellcheck="false" placeholder={has("SecretToken") ? "(saved: type to replace it)" : ""} />
          <span class="hint">Sent to the endpoint as a bearer token. It is never shown again.</span>
        </label>
        <label>
          <span class="key">Scope</span>
          <select bind:value={scope}>
            {#each SCOPES as s (s.id)}<option value={s.id}>{s.label}</option>{/each}
          </select>
          <span class="hint">
            {#if scope === "assigned"}The users and groups that are assigned to the app (the tab <em>Users and groups</em> of the service principal), and the members of an assigned group.
            {:else}Every user and group. Entra's default is the assigned ones.{/if}
          </span>
        </label>
        <p class="hint">Saved in the history with the other changes, unless <em>Keep secrets in memory only</em> is on.</p>
        {#if error}<p class="error" role="alert">{error}</p>{/if}
        <div class="actions">
          <button type="button" class="btn" onclick={test} disabled={!has("BaseAddress") || dirty} title={dirty ? "Save first: it tests what is saved" : "Ask the endpoint for one user, with the saved settings"}>Test connection</button>
          <button type="submit" class="btn primary" class:busy={saving} disabled={saving || !dirty}>Save</button>
        </div>
      </form>
    {:else if tab === "scoping"}
      <ScopeFilters {row} />
    {:else}
      <p class="note">
        The schema as the job uses it: the directories, and the rules with their attribute mappings. A save replaces the whole schema (<code>PUT</code>). The functions
        that a mapping can use are <code>Switch</code>, <code>Join</code>, <code>ToLower</code>, <code>ToUpper</code> and <code>Coalesce</code>.
      </p>
      <textarea bind:value={text} spellcheck="false" rows="22" aria-label="The schema as JSON" disabled={!loadedSchema}></textarea>
      {#if schemaError}<p class="error" role="alert">{schemaError}</p>{/if}
      <div class="actions">
        <button type="button" class="btn ghost" onclick={loadSchema} title="Read the schema from the server again">Reload</button>
        <button type="button" class="btn primary" class:busy={savingSchema} disabled={savingSchema || !loadedSchema} onclick={saveSchema}>Save the schema</button>
      </div>
    {/if}
  </div>
</Dialog>

<style>
  form { display: grid; gap: 14px; min-width: min(560px, 80vw); }
  label { display: grid; gap: 4px; }
  .key { font-weight: 500; display: inline-flex; align-items: center; gap: 8px; }
  .builtin { display: flex; align-items: center; gap: 12px; padding: 10px 12px; background: var(--sunken); border-radius: var(--radius); }
  .hint { color: var(--muted); font-size: 12px; font-weight: 400; margin: 0; }
  .note { margin: 0 0 10px; color: var(--muted); font-size: 12px; max-width: 70ch; }
  input[type="password"] { font: inherit; padding: 5px 8px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface, var(--bg)); color: var(--text); }
  textarea {
    width: min(760px, 80vw); box-sizing: border-box; font: 12px/1.45 var(--mono, ui-monospace, monospace); padding: 8px; resize: vertical;
    border: 1px solid var(--line); border-radius: var(--radius); background: var(--sunken); color: var(--text);
  }
  .error { margin: 8px 0 0; color: var(--red); }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 10px; }
</style>
