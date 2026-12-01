<script lang="ts">
  import { graph } from "../lib/api";
  import { graphCreate } from "../lib/graphApi";
  import { attempt, notices } from "../lib/notice.svelte";
  import { poll } from "../lib/poll";
  import { route } from "../lib/route.svelte";
  import ProvisioningJobs from "./ProvisioningJobs.svelte";
  import type { SyncJobRow } from "./provisioning";

  // The tab "Provisioning" of a service principal. With no job it says so, and "Set up provisioning" makes the job (the template scim) and opens its settings: the address,
  // the token, and the scope. The scoping filters and the schema are in the same dialog. With a job it shows the job, with the buttons to start it and to run it now.
  let { sp }: { sp: { id: string; displayName: string } } = $props();

  let rows = $state.raw<SyncJobRow[]>([]);
  let scimUrl = $state("");
  let loaded = $state(false);
  let making = $state(false);
  let made = $state("");

  async function load() {
    const [j, s] = await Promise.all([graph.get<{ jobs: SyncJobRow[] | null }>("/sync/jobs"), graph.get<{ scimUrl: string }>("/sync")]);
    rows = (j.jobs ?? []).filter((r) => r.servicePrincipal === sp.id);
    scimUrl = s.scimUrl;
    loaded = true;
  }
  $effect(() => poll(load, 2000));

  async function setUp() {
    making = true;
    const job = await attempt(() => graphCreate<{ id: string }>(`/servicePrincipals/${sp.id}/synchronization/jobs`, { templateId: "scim" }));
    making = false;
    if (!job) return;
    notices.info("Made the job. Set where it sends the users and groups, then start it.");
    await load();
    made = job.id;
  }
</script>

{#if loaded && !rows.length}
  <div class="empty">
    <strong>Provisioning is not set up for {sp.displayName}</strong>
    A synchronization job sends the users and groups of dollycli to a SCIM endpoint for this app, as the provisioning of Entra does.
    <div class="go"><button type="button" class="btn primary" class:busy={making} disabled={making} onclick={setUp}>Set up provisioning</button></div>
  </div>
{:else if rows.length}
  <ProvisioningJobs {rows} {loaded} only={sp.id} {scimUrl} reload={load} compact openJob={made} />
  <p class="more"><a href={route.href("graph", "provisioning", "runs", sp.id)}>The log of the runs</a> · <a href={route.href("graph", "provisioning", "target")}>The built-in SCIM target</a></p>
{/if}

<style>
  .go { margin-top: 14px; }
  .more { margin: 12px 0 0; font-size: 12px; color: var(--muted); }
</style>
