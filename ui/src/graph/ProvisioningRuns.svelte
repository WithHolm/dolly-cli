<script lang="ts">
  import { graph } from "../lib/api";
  import { succeeded } from "../lib/notice.svelte";
  import { poll } from "../lib/poll";
  import { dateTime, timeOfDay } from "../lib/format";
  import Chip from "../lib/Chip.svelte";
  import ConfirmButton from "../lib/ConfirmButton.svelte";
  import { callTone, type SyncJobRow, type SyncRunEntry } from "./provisioning";

  // What the jobs did: a summary of every run, each request that a run sent to the endpoint, and a note for each entry that failed. The log is a file in the data folder
  // and keeps the last 50,000 entries, so it stays after a restart.
  let { rows, only }: { rows: SyncJobRow[]; only: string } = $props();

  let entries = $state.raw<SyncRunEntry[]>([]);
  let total = $state(0);
  let max = $state(0);
  let kept = $state(false);
  let loaded = $state(false);
  let kind = $state("");
  let jobFilter = $state("");
  const job = $derived(jobFilter || rows.find((r) => r.servicePrincipal === only)?.job.id || "");
  const names = $derived(new Map(rows.map((r) => [r.job.id, r.displayName])));

  async function load() {
    const q = new URLSearchParams({ limit: "200" });
    if (job) q.set("job", job);
    if (kind) q.set("kind", kind);
    const r = await graph.get<{ entries: SyncRunEntry[] | null; total: number; max: number; kept: boolean }>(`/sync/runs?${q}`);
    entries = r.entries ?? [];
    total = r.total;
    max = r.max;
    kept = r.kept;
    loaded = true;
  }
  $effect(() => {
    void job, kind; // read again when a filter changes
    return poll(load, 2000);
  });

  async function clear() {
    if (await succeeded(() => graph.del("/sync/runs"), "Emptied the log.")) await load();
  }
  const text = (e: SyncRunEntry) => (e.kind === "call" ? `${e.method} ${e.path}` : (e.message ?? ""));
</script>

<div class="top">
  <div class="filters">
    <label>
      Job
      <select bind:value={jobFilter}>
        <option value="">{only && job ? "This service principal" : "All jobs"}</option>
        {#each rows as r (r.job.id)}<option value={r.job.id}>{r.displayName}</option>{/each}
      </select>
    </label>
    <label>
      Show
      <select bind:value={kind}>
        <option value="">Everything</option>
        <option value="run">Runs</option>
        <option value="call">Requests</option>
        <option value="note">Notes (failed entries)</option>
      </select>
    </label>
  </div>
  <span class="count muted">{total.toLocaleString()} of {max.toLocaleString()} entries, {kept ? "saved in the data folder" : "in memory (no data folder)"}</span>
  <ConfirmButton plain ask="Empty it?" onconfirm={clear}>Empty the log</ConfirmButton>
</div>

{#if loaded && !entries.length}
  <div class="empty"><strong>Nothing in the log</strong>Start a job, or use <em>Run now</em> on the Jobs tab.</div>
{:else if entries.length}
  <table class="t" aria-label="The log of the runs">
    <thead><tr><th>Time</th><th>Job</th><th>What</th><th>Answer</th><th class="num">ms</th></tr></thead>
    <tbody>
      {#each entries as e (e.seq)}
        <tr class:run={e.kind === "run"}>
          <td class="muted" title={dateTime(e.time)}>{timeOfDay(e.time)}</td>
          <td>{names.get(e.job) ?? e.job}</td>
          <td class={["what", e.level === "error" && "err"]}>
            {#if e.kind === "run"}<Chip tone="primary">run</Chip>{:else if e.kind === "note"}<Chip tone="amber">note</Chip>{/if}
            <span class={e.kind === "call" ? "mono" : ""}>{text(e)}</span>
          </td>
          <td>{#if e.kind === "call"}<Chip tone={callTone(e.status)}>{e.status || "no answer"}</Chip>{/if}</td>
          <td class="num">{e.millis ? e.millis.toFixed(1) : ""}</td>
        </tr>
      {/each}
    </tbody>
  </table>
  {#if total > entries.length}<p class="muted note">The newest {entries.length} are shown.</p>{/if}
{/if}

<style>
  .top { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 12px 20px; margin: 0 0 12px; }
  .filters { display: flex; gap: 14px; flex: 1; }
  label { display: grid; gap: 3px; font-weight: 500; font-size: 12px; }
  .count { font-size: 12px; }
  tr.run td { background: var(--sunken); font-weight: 500; }
  .what { overflow-wrap: anywhere; max-width: 60ch; }
  .err { color: var(--red); }
  .note { font-size: 12px; margin: 8px 0 0; }
</style>
