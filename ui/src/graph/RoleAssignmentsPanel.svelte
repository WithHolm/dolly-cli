<script lang="ts">
  import { graph } from "../lib/api";
  import { succeeded } from "../lib/notice.svelte";
  import { poll } from "../lib/poll";
  import { route } from "../lib/route.svelte";
  import Chip from "../lib/Chip.svelte";
  import Dialog from "../lib/Dialog.svelte";
  import Icon from "../lib/Icon.svelte";
  import ObjectPicker from "./ObjectPicker.svelte";
  import { assignableRoles, roleLabel } from "./roles";
  import type { RoleAssignment, RoleAssignments, ServicePrincipal } from "./types";

  // Who has the app roles of a service principal: users, groups, and other apps. It is the tab Users and groups. When someone signs in to the app, the values of
  // the roles they have (also through a group they are a direct member of) are in the claim roles of the token. The roles are defined on the app registration.
  let { sp }: { sp: ServicePrincipal } = $props();

  type Kind = RoleAssignment["principalType"];
  const KINDS: { id: Kind; label: string }[] = [
    { id: "User", label: "User" },
    { id: "Group", label: "Group" },
    { id: "ServicePrincipal", label: "Service principal" },
  ];

  let data = $state.raw<RoleAssignments | null>(null);
  let kind = $state<Kind>("User");
  let principal = $state("");
  let roleId = $state("");
  let fresh = $state(0); // a new number makes a new picker, with nobody chosen
  let assigning = $state(false); // the dialog to assign a role is open

  async function load() {
    data = await graph.get<RoleAssignments>(`/service-principals/${sp.appId}/role-assignments`);
  }
  $effect(() => poll(load, 2000));

  const roles = $derived(data?.roles ?? []);
  const options = $derived(assignableRoles(roles, kind));
  // the chosen role must be one of the options for this kind of principal
  const chosen = $derived(options.some((r) => r.id === roleId) ? roleId : (options[0]?.id ?? ""));

  async function assign(e: SubmitEvent) {
    e.preventDefault();
    if (await succeeded(() => graph.post(`/service-principals/${sp.appId}/role-assignments`, { principalId: principal, appRoleId: chosen }), "Assigned the role.")) {
      principal = "";
      fresh++;
      assigning = false;
      await load();
    }
  }
  async function unassign(a: RoleAssignment) {
    if (await succeeded(() => graph.del(`/service-principals/${sp.appId}/role-assignments/${encodeURIComponent(a.id)}`), `Removed the role of ${a.principalDisplayName}.`)) await load();
  }
  const typeLabel = (t: Kind) => KINDS.find((k) => k.id === t)?.label ?? t;
  // A user and a group have a page: a click on the name opens it. A service principal is listed by its object ID, and its page is by client ID, so it has no link.
  const pageOf = (a: RoleAssignment) =>
    a.principalType === "User" ? route.href("graph", "users", a.principalId) : a.principalType === "Group" ? route.href("graph", "groups", a.principalId) : "";
  const summary = $derived.by(() => {
    const count = (t: Kind) => data?.assignments.filter((a) => a.principalType === t).length ?? 0;
    const parts: [number, string][] = [[count("User"), "user"], [count("Group"), "group"], [count("ServicePrincipal"), "app"]];
    return parts.filter(([n]) => n).map(([n, word]) => `${n} ${word}${n === 1 ? "" : "s"}`).join(", ");
  });
</script>

{#if sp.builtin}
  <p class="muted">This is a built-in service principal. Its roles are the application permissions of Microsoft Graph, and they are given on the tab Permissions of the app that asks for them.</p>
{:else}
  <p class="hint">
    A user, a group, or another app that has a role of this app gets the <code>value</code> of the role in the claim <code>roles</code> when it signs in to the app.
    The members of a group have the roles of the group (a group in a group does not count).
    {#if sp.application}
      The roles are defined on <a href={route.href("graph", "app-registrations", sp.appId)}>the app registration</a>.
    {:else}
      The app registration is in another tenant, and it defines the roles there.
    {/if}
  </p>

  {#if data && !roles.length}
    <div class="empty"><strong>This app has no roles</strong>{#if sp.application}Add app roles on its app registration, and then assign them here.{:else}A role that only this tenant needs can be set on the service principal with the Graph API.{/if}</div>
  {:else if data}
    <section>
      <div class="head">
        <h3>
          Assigned <span class="count">{data.assignments.length}</span>{#if summary}<span class="sum">{summary}</span>{/if}
          {#if data.totalUsers}<span class="sum" title="Users that are assigned, or are members of an assigned group. Each is counted once.">· {data.totalUsers.toLocaleString()} {data.totalUsers === 1 ? "user" : "users"} in all</span>{/if}
        </h3>
        <button type="button" class="btn primary" onclick={() => (assigning = true)}>Assign role</button>
      </div>
      {#if data.assignments.length}
        <table class="t" aria-label="Who has a role of {sp.displayName}">
          <thead><tr><th>Who</th><th>Role</th><th></th></tr></thead>
          <tbody>
            {#each data.assignments as a (a.id)}
              <tr>
                <td>
                  {#if pageOf(a)}
                    <a href={pageOf(a)} class="who"><strong>{a.principalDisplayName || a.principalId}</strong></a>
                  {:else}
                    <strong>{a.principalDisplayName || a.principalId}</strong>
                  {/if}
                  <Chip>{typeLabel(a.principalType)}</Chip>
                  {#if a.principalType === "Group" && a.userCount !== undefined}
                    <span class="members" title="Users that are direct members of the group">{a.userCount.toLocaleString()} {a.userCount === 1 ? "user" : "users"}</span>
                  {/if}
                </td>
                <td>{roleLabel(roles, a.appRoleId)}</td>
                <td class="actions">
                  <button type="button" class="btn icon ghost danger" title="Take the role away from {a.principalDisplayName}" onclick={() => unassign(a)}><Icon name="trash" /></button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {:else}
        <p class="none">Nobody has a role of this app yet.</p>
      {/if}
    </section>

    {#if assigning}
      <Dialog title="Assign a role" onclose={() => (assigning = false)}>
      <form class="form" onsubmit={assign} aria-label="Assign a role">
        <fieldset class="kinds">
          <legend>Who</legend>
          {#each KINDS as k (k.id)}
            <label><input type="radio" name="kind" value={k.id} bind:group={kind} onchange={() => (principal = "")} /> {k.label}</label>
          {/each}
        </fieldset>
        {#key `${kind}:${fresh}`}
          <ObjectPicker kind={kind === "User" ? "user" : kind === "Group" ? "group" : "servicePrincipal"} bind:id={principal} label={typeLabel(kind)} />
        {/key}
        <label class="role">
          Role
          <select bind:value={roleId} disabled={!options.length} aria-label="Role">
            {#each options as r (r.id)}<option value={r.id}>{roleLabel(roles, r.id)}</option>{/each}
          </select>
          {#if !options.length}<span class="hint">No enabled role is for this kind of principal ({kind === "ServicePrincipal" ? "it needs Applications" : "it needs Users and groups"}).</span>{/if}
        </label>
        <div class="buttons">
          <button type="button" class="btn ghost" onclick={() => (assigning = false)}>Cancel</button>
          <button type="submit" class="btn primary" disabled={!principal || !chosen}>Assign</button>
        </div>
      </form>
      </Dialog>
    {/if}
  {/if}
{/if}

<style>
  .hint { margin: 2px 0 12px; color: var(--muted); max-width: 72ch; }
  .none { color: var(--faint); }
  section { margin-top: 20px; }
  section:first-of-type { margin-top: 4px; }
  .actions { text-align: right; white-space: nowrap; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .head h3 { margin: 0; }
  .count { margin-left: 6px; padding: 0 7px; border-radius: 999px; background: var(--sunken); color: var(--muted); font-size: 12px; font-weight: 600; }
  .sum { margin-left: 8px; color: var(--muted); font-size: 12px; font-weight: 400; }
  .members { margin-left: 6px; color: var(--muted); font-size: 12px; }
  .who { color: inherit; text-decoration: none; }
  .who:hover strong { text-decoration: underline; }
  .buttons { display: flex; justify-content: flex-end; gap: 8px; }
  .form { display: grid; gap: 10px; min-width: min(480px, 80vw); }
  .kinds { display: flex; gap: 16px; margin: 0; padding: 0; border: 0; }
  .kinds legend { padding: 0; margin-bottom: 4px; font-weight: 500; }
  .role { display: grid; gap: 2px; font-weight: 500; }
  .role .hint { margin: 2px 0 0; font-size: 12.5px; font-weight: 400; }
</style>
