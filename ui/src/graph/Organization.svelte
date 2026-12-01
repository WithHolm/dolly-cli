<script lang="ts">
  import { poll } from "../lib/poll";
  import { route } from "../lib/route.svelte";
  import { dateTime } from "../lib/format";
  import { graphSend } from "../lib/graphApi";
  import { succeeded } from "../lib/notice.svelte";
  import ConfirmButton from "../lib/ConfirmButton.svelte";
  import Avatar from "../lib/Avatar.svelte";
  import Chip from "../lib/Chip.svelte";
  import { getOrganization } from "./directory";
  import TenantId from "./TenantId.svelte";
  import Branding from "./Branding.svelte";
  import type { Domain, Organization } from "./types";

  let org = $state.raw<Organization | null>(null);
  let domains = $state.raw<Domain[]>([]);
  let counts = $state.raw<{ users: number; groups: number; servicePrincipals: number } | null>(null);

  $effect(() =>
    poll(async () => {
      const r = await getOrganization();
      org = r.org;
      domains = r.domains;
      counts = r;
    }, 4000),
  );

  // Add a domain with the calls of Graph: POST /domains, and POST /domains/{id}/verify. Dolly has no DNS to ask, so verify always works.
  let newName = $state("");
  let verifyAtOnce = $state(true);
  let adding = $state(false);
  async function refresh() {
    const r = await getOrganization();
    org = r.org;
    domains = r.domains;
    counts = r;
  }
  async function add(e: SubmitEvent) {
    e.preventDefault();
    const id = newName.trim();
    if (!id) return;
    adding = true;
    try {
      const ok = await succeeded(async () => {
        await graphSend("POST", "/domains", { id });
        if (verifyAtOnce) await graphSend("POST", `/domains/${encodeURIComponent(id.toLowerCase())}/verify`);
      }, verifyAtOnce ? `Added and verified ${id}.` : `Added ${id}. It is not verified yet.`);
      if (ok) newName = "";
      await refresh();
    } finally {
      adding = false;
    }
  }
  async function act(d: Domain, what: "verify" | "default" | "delete") {
    const path = `/domains/${encodeURIComponent(d.id)}`;
    const ok = await succeeded(
      () => (what === "verify" ? graphSend("POST", `${path}/verify`) : what === "default" ? graphSend("PATCH", path, { isDefault: true }) : graphSend("DELETE", path)),
      what === "verify" ? `Verified ${d.id}.` : what === "default" ? `${d.id} is the default domain.` : `Deleted ${d.id}.`,
    );
    if (ok) await refresh();
  }

  // the address, as it is written on an envelope: street, then postal code and city, then state and country
  const address = $derived(
    org
      ? [org.street, [org.postalCode, org.city].filter(Boolean).join(" "), org.state, org.country && org.countryLetterCode ? `${org.country} (${org.countryLetterCode})` : (org.country ?? org.countryLetterCode)]
          .filter(Boolean)
          .join(", ")
      : "",
  );
  const list = (v?: string[]) => (v && v.length ? v.join(", ") : "");
  const number = new Intl.NumberFormat();
</script>

{#if org}
  <header>
    <Avatar name={org.displayName} size={48} square />
    <div>
      <h2>{org.displayName}</h2>
      <p class="muted">{org.tenantType === "AAD" ? "A Microsoft Entra ID tenant" : org.tenantType} · what <code>/organization</code> gives to a client</p>
    </div>
  </header>

  <div class="settings"><TenantId /></div>

  <section>
    <h3>Details</h3>
    <dl>
      {#if address}<dt>Address</dt><dd>{address}</dd>{/if}
      {#if list(org.businessPhones)}<dt>Phone</dt><dd>{list(org.businessPhones)}</dd>{/if}
      {#if org.preferredLanguage}<dt>Language</dt><dd>{org.preferredLanguage}</dd>{/if}
      {#if org.defaultUsageLocation}<dt>Usage location</dt><dd>{org.defaultUsageLocation} <span class="muted">(the default for new users)</span></dd>{/if}
      {#if org.createdDateTime}<dt>Created</dt><dd>{dateTime(org.createdDateTime)}</dd>{/if}
      {#if org.directorySizeQuota}
        <dt>Directory</dt><dd>{number.format(org.directorySizeQuota.used)} of {number.format(org.directorySizeQuota.total)} objects</dd>
      {/if}
      <dt>Sync</dt>
      <dd>
        {#if org.onPremisesSyncEnabled}
          From an on-premises directory{#if org.onPremisesLastSyncDateTime}, last on {dateTime(org.onPremisesLastSyncDateTime)}{/if}
        {:else}
          <span class="muted">Not synced from an on-premises directory</span>
        {/if}
      </dd>
      {#if org.partnerTenantType}<dt>Partner</dt><dd>{org.partnerTenantType}</dd>{/if}
    </dl>
  </section>

  {#if counts}
    <section class="counts">
      <a href={route.href("graph", "users")}><span class="n">{counts.users}</span> users</a>
      <a href={route.href("graph", "groups")}><span class="n">{counts.groups}</span> groups</a>
      <a href={route.href("graph", "service-principals")}><span class="n">{counts.servicePrincipals}</span> service principals</a>
    </section>
  {/if}

  <section>
    <h3>Domains <span class="faint">{domains.length}</span></h3>
    <p class="muted hint">A tool can add a domain with <code>POST /domains</code> and verify it with <code>POST /domains/{"{id}"}/verify</code>. Only verified domains are in <code>verifiedDomains</code>.</p>
    <form class="add" onsubmit={add}>
      <input type="text" bind:value={newName} placeholder="contoso.com" aria-label="Name of the domain" autocomplete="off" spellcheck="false" />
      <label class="check"><input type="checkbox" bind:checked={verifyAtOnce} /> Verify it (dollycli does not check the DNS)</label>
      <button type="submit" class="btn primary" class:busy={adding} disabled={adding || !newName.trim()}>Add domain</button>
    </form>
    <table class="t fixed">
      <colgroup><col /><col style="width: 200px" /><col style="width: 30%" /><col style="width: 280px" /></colgroup>
      <thead><tr><th>Domain</th><th></th><th>Can be used for</th><th></th></tr></thead>
      <tbody>
        {#each domains as d (d.id)}
          <tr>
            <td class="mono cut"><div class="truncate">{d.id}</div></td>
            <td>
              {#if d.isDefault}<Chip tone="primary" title="The default domain of new users">default</Chip>{/if}
              {#if d.isInitial}<Chip title="The domain that the tenant started with">initial</Chip>{/if}
              {#if !d.isVerified}<Chip tone="amber" title="Added, and not verified yet">not verified</Chip>{/if}
            </td>
            <td class="muted cut"><div class="truncate" title={d.supportedServices.join(", ")}>{d.supportedServices.join(", ")}</div></td>
            <td class="actions">
              {#if !d.isVerified}<button type="button" class="btn ghost" onclick={() => act(d, "verify")}>Verify</button>{/if}
              {#if d.isVerified && !d.isDefault}<button type="button" class="btn ghost" onclick={() => act(d, "default")}>Make default</button>{/if}
              {#if !d.isInitial && !d.isDefault}<ConfirmButton ask="Delete?" onconfirm={() => act(d, "delete")}>Delete</ConfirmButton>{/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </section>

  <Branding orgId={org.id} tenant={org.displayName} />

  <section>
    <h3>Notifications and privacy</h3>
    <p class="muted hint">Who gets mail from Microsoft about the tenant. A tool can change these with <code>PATCH /organization/{org.id}</code>.</p>
    <dl>
      <dt>Technical</dt><dd>{list(org.technicalNotificationMails) || "None"}</dd>
      <dt>Marketing</dt><dd>{list(org.marketingNotificationEmails) || "None"}</dd>
      <dt>Security mail</dt><dd>{list(org.securityComplianceNotificationMails) || "None"}</dd>
      <dt>Security phone</dt><dd>{list(org.securityComplianceNotificationPhones) || "None"}</dd>
      <dt>Privacy contact</dt><dd>{org.privacyProfile?.contactEmail || "None"}</dd>
      <dt>Privacy statement</dt><dd>{org.privacyProfile?.statementUrl || "None"}</dd>
    </dl>
  </section>

  <section>
    <h3>Service plans</h3>
    <p class="muted hint">The plans of Microsoft 365 that the tenant has, with the IDs that a tool looks for.</p>
    <details>
      <summary>Assigned plans <span class="faint">{org.assignedPlans?.length ?? 0}</span></summary>
      <table class="t fixed">
        <colgroup><col style="width: 220px" /><col /><col style="width: 110px" /><col style="width: 180px" /></colgroup>
        <thead><tr><th>Service</th><th>Plan ID</th><th>Status</th><th>Assigned</th></tr></thead>
        <tbody>
          {#each org.assignedPlans ?? [] as p (p.servicePlanId)}
            <tr>
              <td>{p.service}</td>
              <td class="mono cut"><div class="truncate">{p.servicePlanId}</div></td>
              <td><Chip tone={p.capabilityStatus === "Enabled" ? "green" : undefined}>{p.capabilityStatus}</Chip></td>
              <td class="muted">{dateTime(p.assignedDateTime)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </details>
    <details>
      <summary>Provisioned plans <span class="faint">{org.provisionedPlans?.length ?? 0}</span></summary>
      <table class="t fixed">
        <colgroup><col /><col style="width: 140px" /><col style="width: 160px" /></colgroup>
        <thead><tr><th>Service</th><th>Status</th><th>Provisioning</th></tr></thead>
        <tbody>
          {#each org.provisionedPlans ?? [] as p, i (p.service + i)}
            <tr>
              <td>{p.service}</td>
              <td><Chip tone={p.capabilityStatus === "Enabled" ? "green" : undefined}>{p.capabilityStatus}</Chip></td>
              <td class="muted">{p.provisioningStatus}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </details>
  </section>
{/if}

<style>
  header { display: flex; align-items: center; gap: 16px; margin-bottom: 16px; }
  header p { margin-top: 2px; }
  .settings { margin-bottom: 16px; }
  section { margin-bottom: 28px; }
  h3 { margin-bottom: 6px; }
  h3 .faint { font-weight: 400; }
  dl { display: grid; grid-template-columns: 140px minmax(0, 1fr); gap: 4px 16px; margin: 0; }
  dt { color: var(--muted); }
  dd { margin: 0; overflow-wrap: anywhere; }
  .hint { margin: 0 0 8px; max-width: 80ch; }
  .add { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; margin: 0 0 10px; }
  .add input[type="text"] { font: inherit; padding: 5px 8px; min-width: 240px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface, var(--bg)); color: var(--text); }
  .check { color: var(--muted); font-size: 12px; display: inline-flex; align-items: center; gap: 6px; }
  .actions { text-align: right; white-space: nowrap; }
  details { border-top: 1px solid var(--line); padding: 8px 0; }
  details table { margin-top: 8px; }
  summary { cursor: pointer; font-weight: 500; }
  .counts { display: flex; gap: 32px; }
  .counts a { color: var(--muted); text-decoration: none; display: flex; align-items: baseline; gap: 6px; }
  .counts a:hover { color: var(--text); }
  .n { font-size: 24px; font-weight: 600; letter-spacing: -0.02em; color: var(--text); font-variant-numeric: tabular-nums; }
</style>
