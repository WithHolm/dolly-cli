<script lang="ts">
  import { graph } from "../lib/api";
  import { attempt } from "../lib/notice.svelte";
  import { poll } from "../lib/poll";
  import { route } from "../lib/route.svelte";
  import Tabs from "../lib/Tabs.svelte";
  import ProvisioningJobs from "./ProvisioningJobs.svelte";
  import ProvisioningRuns from "./ProvisioningRuns.svelte";
  import ProvisioningTarget from "./ProvisioningTarget.svelte";
  import type { SyncJobRow, SyncSettings } from "./provisioning";

  // Provisioning: the synchronization jobs of the service principals (a job reads the users and groups of dollycli and sends them to a SCIM endpoint), the log of
  // their runs, and the SCIM target that dollycli has itself. The address is #/graph/provisioning/<tab>/<service principal>: the last part shows one service principal
  // only. A service principal links here.
  const TABS = [
    { id: "jobs", label: "Jobs" },
    { id: "runs", label: "Runs" },
    { id: "target", label: "SCIM target" },
  ];
  const tab = $derived(TABS.find((t) => t.id === route.segments[2])?.id ?? "jobs");
  const only = $derived(route.segments[3] ?? "");

  let rows = $state.raw<SyncJobRow[]>([]);
  let settings = $state<SyncSettings>({ secretsInMemoryOnly: false });
  let scimUrl = $state("");
  let loaded = $state(false);
  let interval = $state("");
  // the interval is not replaced by a poll while the person types in it
  let editing = $state(false);

  async function load() {
    const [j, s] = await Promise.all([graph.get<{ jobs: SyncJobRow[] | null }>("/sync/jobs"), graph.get<{ settings: SyncSettings; scimUrl: string }>("/sync")]);
    rows = j.jobs ?? [];
    scimUrl = s.scimUrl;
    if (!editing) {
      settings = s.settings;
      interval = s.settings.interval ?? "";
    }
    loaded = true;
  }
  $effect(() => poll(load, 2000));

  async function save(next: SyncSettings) {
    const done = await attempt(() => graph.put<SyncSettings>("/sync", next), "Saved the settings.");
    if (done) {
      settings = done;
      interval = done.interval ?? "";
      editing = false;
    }
  }
  const go = (id: string) => route.go("graph", "provisioning", id, id === "target" ? "" : only);
</script>

<p class="hint">
  Provisioning: a started job reads the users and groups of dollycli, maps them with its schema, and sends them to a SCIM endpoint. What it does is a guess at what Entra
  does (<code>docs/synchronization.md</code> in the repository says which parts). Nothing here is checked against the real Graph.
</p>

<div class="settings" role="group" aria-label="Settings of the jobs">
  <label class="switch" title="The tokens are kept in memory and are not written to the history. They are gone after a restart.">
    <input type="checkbox" checked={settings.secretsInMemoryOnly} onchange={(e) => save({ ...settings, secretsInMemoryOnly: e.currentTarget.checked })} />
    Keep secrets in memory only
  </label>
  <form
    onsubmit={(e) => {
      e.preventDefault();
      void save({ ...settings, interval: interval.trim() });
    }}
  >
    <label>
      Run every
      <input type="text" bind:value={interval} oninput={() => (editing = true)} placeholder="the job's own (PT40M)" size="18" spellcheck="false" aria-describedby="interval-note" />
    </label>
    <button type="submit" class="btn" disabled={!editing}>Save</button>
    <span id="interval-note" class="note">For every job, for example <code>5s</code> or <code>PT1M</code>. Empty: each job's own.</span>
  </form>
</div>

<Tabs items={TABS} selected={tab} onselect={go} label="Provisioning" prefix="prov" />

<div role="tabpanel" id="provpanel-{tab}" aria-labelledby="provtab-{tab}" tabindex="-1">
  {#if tab === "jobs"}
    <ProvisioningJobs {rows} {loaded} {only} {scimUrl} reload={load} />
  {:else if tab === "runs"}
    <ProvisioningRuns {rows} {only} />
  {:else}
    <ProvisioningTarget {scimUrl} />
  {/if}
</div>

<style>
  .hint { margin: 2px 0 12px; color: var(--muted); max-width: 80ch; }
  .settings { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 28px; margin: 0 0 14px; padding: 10px 12px; background: var(--sunken); border-radius: var(--radius); }
  form { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  label { display: inline-flex; align-items: center; gap: 8px; font-weight: 500; }
  .note { color: var(--muted); font-size: 12px; }
  [role="tabpanel"] { padding-top: 14px; }
</style>
