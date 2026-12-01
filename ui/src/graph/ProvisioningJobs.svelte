<script lang="ts">
  import { graph } from "../lib/api";
  import { graphSend } from "../lib/graphApi";
  import { attempt, notices, succeeded } from "../lib/notice.svelte";
  import { relative } from "../lib/format";
  import Chip from "../lib/Chip.svelte";
  import ConfirmButton from "../lib/ConfirmButton.svelte";
  import JobDialog from "./JobDialog.svelte";
  import NewJob from "./NewJob.svelte";
  import { actionsFor, countOf, runLine, statusLook, type JobTab, type SyncExecution, type SyncJobRow } from "./provisioning";

  let {
    rows,
    loaded,
    only,
    scimUrl,
    reload,
    compact = false,
    openJob = "",
  }: {
    rows: SyncJobRow[];
    loaded: boolean;
    only: string;
    scimUrl: string;
    reload: () => Promise<void>;
    /** In the tab of a service principal: no "New job" button and no text above the table. */
    compact?: boolean;
    /** A job to open the dialog of when it is there (the one that was just made). */
    openJob?: string;
  } = $props();

  const shown = $derived(only ? rows.filter((r) => r.servicePrincipal === only) : rows);
  let creating = $state(false);
  let open = $state<{ id: string; tab: JobTab } | null>(null);
  let opened = "";
  $effect(() => {
    if (openJob && openJob !== opened && rows.some((r) => r.job.id === openJob)) {
      opened = openJob;
      open = { id: openJob, tab: "credentials" };
    }
  });
  const openRow = $derived(open ? rows.find((r) => r.job.id === open!.id) : undefined);
  let running = $state<string | null>(null);

  const path = (r: SyncJobRow) => `/servicePrincipals/${r.servicePrincipal}/synchronization/jobs/${r.job.id}`;

  async function act(r: SyncJobRow, action: "start" | "pause" | "restart") {
    if (await succeeded(() => graphSend("POST", `${path(r)}/${action}`), action === "start" ? "Started the job." : action === "pause" ? "Paused the job." : "Restarted the job.")) await reload();
  }

  async function runNow(r: SyncJobRow) {
    running = r.job.id;
    const e = await attempt(() => graph.post<SyncExecution>(`/sync/jobs/${r.job.id}/run`));
    running = null;
    if (e) notices.info(`Ran the job: ${runLine(e)}${e.state === "Succeeded" ? "." : ` (${e.state}).`}`);
    await reload();
  }

  async function remove(r: SyncJobRow) {
    if (await succeeded(() => graphSend("DELETE", path(r)), "Deleted the job.")) await reload();
  }
  const keys = (r: SyncJobRow) => r.secrets ?? [];
</script>

<div class="top" hidden={compact}>
  <p class="hint">
    {#if only}Only the jobs of one service principal. <a href="#/graph/provisioning/jobs">Show all</a>.{:else}A job needs the secrets of its service principal
      (<code>BaseAddress</code>, and the token) and a start. It runs at once, and then on its interval.{/if}
  </p>
  <button type="button" class="btn primary" onclick={() => (creating = true)}>New job</button>
</div>

{#if creating}
  <NewJob
    {only}
    onclose={() => (creating = false)}
    ondone={async (jobId) => {
      creating = false;
      await reload();
      open = { id: jobId, tab: "credentials" }; // the secrets come next
    }}
  />
{/if}

{#if openRow}
  <JobDialog row={openRow} tab={open!.tab} {scimUrl} onclose={() => (open = null)} navigate={(tab) => (open = { id: openRow.job.id, tab })} changed={reload} />
{/if}

{#if loaded && !shown.length}
  <div class="empty"><strong>No jobs</strong>Make one with the button, or a tool makes one with <code>POST /v1.0/servicePrincipals/{"{id}"}/synchronization/jobs</code>.</div>
{:else if shown.length}
  <table class="t" aria-label="Synchronization jobs">
    <thead><tr><th>Service principal</th><th>Status</th><th>Last run</th><th class="num">Users</th><th class="num">Groups</th><th></th></tr></thead>
    <tbody>
      {#each shown as r (r.job.id)}
        {@const look = statusLook(r.job)}
        {@const last = r.job.status.lastExecution}
        <tr>
          <td>
            {r.displayName}
            <div class="muted small mono" title="The secrets that are set">{keys(r).length ? keys(r).join(", ") : "no secrets"}</div>
          </td>
          <td>
            <Chip tone={look.tone} title={look.title}>{look.text}</Chip>
            {#if r.job.status.quarantine}
              <div class="muted small">Tries again {relative(new Date(r.job.status.quarantine.nextAttempt).getTime())}</div>
            {/if}
          </td>
          <td>
            {runLine(last)}
            {#if last}<div class="muted small" title={last.timeEnded}>{relative(new Date(last.timeEnded).getTime())} · every {r.job.schedule.interval}</div>{/if}
            {#if last?.error}<div class="small err">{last.error.message}</div>{/if}
          </td>
          <td class="num">{countOf(r.job, "User").toLocaleString()}</td>
          <td class="num">{countOf(r.job, "Group").toLocaleString()}</td>
          <td class="act">
            {#each actionsFor(r.job) as a (a)}
              <button type="button" class="btn ghost" onclick={() => act(r, a)}>{a === "start" ? "Start" : a === "pause" ? "Pause" : "Restart"}</button>
            {/each}
            <button type="button" class="btn ghost" class:busy={running === r.job.id} disabled={running !== null} onclick={() => runNow(r)} title="Run it now, and wait for the run">Run now</button>
            <button type="button" class="btn ghost" onclick={() => (open = { id: r.job.id, tab: "credentials" })}>Settings</button>
            <button type="button" class="btn ghost" onclick={() => (open = { id: r.job.id, tab: "scoping" })}>Scoping</button>
            <button type="button" class="btn ghost" onclick={() => (open = { id: r.job.id, tab: "schema" })}>Schema</button>
            <ConfirmButton plain ask="Delete it?" onconfirm={() => remove(r)}>Delete</ConfirmButton>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .top { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; margin: 0 0 12px; }
  .hint { margin: 0; color: var(--muted); max-width: 80ch; }
  .small { font-size: 12px; }
  .err { color: var(--red); max-width: 40ch; }
  .act { text-align: right; white-space: nowrap; }
</style>
