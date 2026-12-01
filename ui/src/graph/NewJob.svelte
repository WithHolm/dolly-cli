<script lang="ts">
  import { graphAll, graphCreate } from "../lib/graphApi";
  import Dialog from "../lib/Dialog.svelte";
  import { notices } from "../lib/notice.svelte";

  // A job made from the portal: the same call that a tool makes (POST .../synchronization/jobs with the template scim). It is not started: it needs its secrets first.
  let { only, ondone, onclose }: { only: string; ondone: (jobId: string) => void | Promise<void>; onclose: () => void } = $props();

  interface Sp {
    id: string;
    displayName: string;
  }
  let sps = $state.raw<Sp[]>([]);
  let picked = $state("");
  let busy = $state(false);
  let error = $state("");
  let loaded = $state(false);

  $effect(() => {
    // sorted here: dollycli does not sort service principals by name
    graphAll<Sp>("/servicePrincipals?$select=id,displayName&$top=100")
      .then((all) => {
        const l = all.toSorted((a, b) => a.displayName.localeCompare(b.displayName));
        sps = l;
        if (!picked) picked = (l.some((s) => s.id === only) ? only : l[0]?.id) ?? "";
      })
      .catch((e) => (error = e instanceof Error ? e.message : String(e)))
      .finally(() => (loaded = true));
  });

  async function create(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    busy = true;
    try {
      const job = await graphCreate<{ id: string }>(`/servicePrincipals/${picked}/synchronization/jobs`, { templateId: "scim" });
      notices.info("Made the job. Set its secrets, then start it.");
      await ondone(job.id);
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    } finally {
      busy = false;
    }
  }
</script>

<Dialog title="New synchronization job" {onclose}>
  <form onsubmit={create}>
    <label>
      Service principal
      <select bind:value={picked} disabled={!loaded}>
        {#each sps as s (s.id)}<option value={s.id}>{s.displayName}</option>{/each}
      </select>
    </label>
    <p class="note">The job has the template <code>scim</code> and the default schema. It does nothing until it has secrets and is started.</p>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <div class="actions">
      <button type="button" class="btn ghost" onclick={onclose}>Cancel</button>
      <button type="submit" class="btn primary" class:busy disabled={busy || !picked}>Create</button>
    </div>
  </form>
</Dialog>

<style>
  form { display: grid; gap: 14px; min-width: min(460px, 80vw); }
  label { display: grid; gap: 4px; font-weight: 500; }
  .note { margin: 0; color: var(--muted); font-size: 12px; }
  .error { margin: 0; color: var(--red); }
  .actions { display: flex; justify-content: flex-end; gap: 8px; }
</style>
