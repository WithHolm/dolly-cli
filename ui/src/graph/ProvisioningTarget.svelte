<script lang="ts">
  import { graph } from "../lib/api";
  import { succeeded } from "../lib/notice.svelte";
  import { poll } from "../lib/poll";
  import { timeOfDay } from "../lib/format";
  import Chip from "../lib/Chip.svelte";
  import ConfirmButton from "../lib/ConfirmButton.svelte";
  import CopyButton from "../lib/CopyButton.svelte";
  import { callTone, type TargetRequest } from "./provisioning";

  // The SCIM server that dollycli has itself: a job can use it as its BaseAddress, so a job runs with no app of your own. It is in memory only, and it takes any
  // bearer token. This page shows what it holds and the calls it got. See docs/scim-server.md.
  let { scimUrl }: { scimUrl: string } = $props();

  type Doc = Record<string, unknown> & { id: string; meta?: { created?: string } };
  let users = $state.raw<Doc[]>([]);
  let groups = $state.raw<Doc[]>([]);
  let counts = $state({ users: 0, groups: 0 });
  let requests = $state.raw<TargetRequest[]>([]);
  let loaded = $state(false);
  let show = $state<"users" | "groups">("users");

  async function load() {
    const [c, u, g, r] = await Promise.all([
      graph.get<{ users: number; groups: number }>("/sync/target"),
      graph.get<{ resources: Doc[] | null }>("/sync/target/users"),
      graph.get<{ resources: Doc[] | null }>("/sync/target/groups"),
      graph.get<{ requests: TargetRequest[] | null }>("/sync/target/requests?limit=50"),
    ]);
    counts = c;
    users = u.resources ?? [];
    groups = g.resources ?? [];
    requests = r.requests ?? [];
    loaded = true;
  }
  $effect(() => poll(load, 2000));

  async function empty() {
    if (await succeeded(() => graph.del("/sync/target"), "Emptied the SCIM target.")) await load();
  }

  const emailOf = (d: Doc) => ((d.emails as { value?: string }[] | undefined)?.[0]?.value ?? "");
  const members = (d: Doc) => (d.members as unknown[] | undefined)?.length ?? 0;
  const pretty = (body?: string) => {
    try {
      return JSON.stringify(JSON.parse(body ?? ""), null, 2);
    } catch {
      return body ?? "";
    }
  };
</script>

<div class="top">
  <div>
    <p class="hint">A SCIM 2.0 server in dollycli. Give a job this address as its <code>BaseAddress</code> (any bearer token is accepted). It is empty after a restart.</p>
    <div class="url">
      <code>{scimUrl || "(dollycli does not know its own address)"}</code>
      {#if scimUrl}<CopyButton text={scimUrl} title="Copy the address" />{/if}
    </div>
  </div>
  <ConfirmButton plain ask="Empty it?" onconfirm={empty}>Empty the target</ConfirmButton>
</div>

<div class="switch-row" role="group" aria-label="What the target holds">
  <button type="button" class="btn" class:primary={show === "users"} onclick={() => (show = "users")}>Users <span class="n">{counts.users.toLocaleString()}</span></button>
  <button type="button" class="btn" class:primary={show === "groups"} onclick={() => (show = "groups")}>Groups <span class="n">{counts.groups.toLocaleString()}</span></button>
</div>

{#if loaded && !(show === "users" ? users : groups).length}
  <div class="empty"><strong>Nothing here</strong>Start a job with this target as its address. A job makes the users and groups.</div>
{:else if show === "users"}
  <table class="t" aria-label="Users in the SCIM target">
    <thead><tr><th>userName</th><th>displayName</th><th>Email</th><th>Active</th><th>id</th></tr></thead>
    <tbody>
      {#each users as u (u.id)}
        <tr>
          <td>{u.userName}</td><td>{u.displayName ?? ""}</td><td class="muted">{emailOf(u)}</td>
          <td>{#if u.active === false}<Chip tone="amber">disabled</Chip>{:else}<Chip tone="green">active</Chip>{/if}</td>
          <td class="mono muted">{u.id}</td>
        </tr>
      {/each}
    </tbody>
  </table>
  {#if counts.users > users.length}<p class="muted note">The first {users.length} of {counts.users.toLocaleString()} are shown.</p>{/if}
{:else}
  <table class="t" aria-label="Groups in the SCIM target">
    <thead><tr><th>displayName</th><th class="num">Members</th><th>id</th></tr></thead>
    <tbody>
      {#each groups as g (g.id)}
        <tr><td>{g.displayName}</td><td class="num">{members(g)}</td><td class="mono muted">{g.id}</td></tr>
      {/each}
    </tbody>
  </table>
  {#if counts.groups > groups.length}<p class="muted note">The first {groups.length} of {counts.groups.toLocaleString()} are shown.</p>{/if}
{/if}

<h3>Calls it got</h3>
{#if loaded && !requests.length}
  <p class="muted">None yet.</p>
{:else if requests.length}
  <table class="t" aria-label="Calls that the SCIM target got">
    <thead><tr><th>Time</th><th>Call</th><th>Answer</th></tr></thead>
    <tbody>
      {#each requests as r, i (r.time + i)}
        <tr>
          <td class="muted">{timeOfDay(r.time)}</td>
          <td>
            <span class="mono">{r.method} {r.path}{r.query ? `?${decodeURIComponent(r.query.replace(/\+/g, " "))}` : ""}</span>
            {#if r.body}<details><summary>Body</summary><pre>{pretty(r.body)}</pre></details>{/if}
          </td>
          <td><Chip tone={callTone(r.status)}>{r.status}</Chip></td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .top { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; margin: 0 0 12px; }
  .hint { margin: 0 0 6px; color: var(--muted); max-width: 80ch; }
  .url { display: flex; align-items: center; gap: 4px; }
  .switch-row { display: flex; gap: 6px; margin: 0 0 10px; }
  .n { opacity: 0.7; margin-left: 4px; }
  h3 { margin: 22px 0 6px; }
  .note { font-size: 12px; margin: 8px 0 0; }
  details summary { cursor: pointer; color: var(--muted); font-size: 12px; margin-top: 2px; }
  pre { margin: 4px 0 0; padding: 8px; background: var(--sunken); border-radius: var(--radius); font-size: 12px; overflow: auto; max-width: 70ch; }
</style>
