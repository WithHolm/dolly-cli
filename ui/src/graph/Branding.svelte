<script lang="ts">
  import { untrack } from "svelte";
  import { graphGet, graphSend, graphPutFile } from "../lib/graphApi";
  import { succeeded } from "../lib/notice.svelte";
  import ConfirmButton from "../lib/ConfirmButton.svelte";
  import Chip from "../lib/Chip.svelte";
  import SignInPreview from "./SignInPreview.svelte";
  import { FLAGS, LIMITS, STREAMS, formOf, imageUrl, patchOf, type BrandingForm, type StreamName, type TextField } from "./branding";
  import type { Branding } from "./types";

  // The branding of the sign-in pages: what a tool reads with GET /organization/{id}/branding, and a preview of the sign-in page of Microsoft with it. The
  // portal uses the same calls as a tool (PATCH for the texts, PUT for an image).
  let { orgId, tenant }: { orgId: string; tenant: string } = $props();

  let locales = $state.raw<Branding[]>([]);
  let selected = $state("0");
  let form = $state<BrandingForm>(formOf(null));
  let loaded = $state(false);
  let newLocale = $state("");

  const base = $derived(`/organization/${orgId}/branding`);
  const current = $derived(locales.find((l) => l.id === selected) ?? null);
  const where = $derived(selected === "0" ? base : `${base}/localizations/${encodeURIComponent(selected)}`);
  const streamPath = (name: string) => `${base}/localizations/${encodeURIComponent(selected)}/${name}`;
  const changes = $derived(patchOf(current, form));
  const dirty = $derived(Object.keys(changes).length > 0);

  async function load(keepForm = false) {
    try {
      locales = (await graphGet<{ value: Branding[] }>(`${base}/localizations`)).value;
    } catch {
      locales = []; // no branding
    }
    if (!locales.some((l) => l.id === selected)) selected = locales[0]?.id ?? "0";
    if (!keepForm) form = formOf(current);
    loaded = true;
  }
  // Load when the tenant is known, and not again. load() reads and writes the state of the page, so it must not be a dependency of the effect: it would run
  // again after every change, ask the API again, and put the form back as it was.
  // The page above replaces its organization object at every poll, so the prop orgId is read again each time, and an effect that reads it runs again. A $derived
  // compares the value, so tenantId changes only when the tenant does.
  const tenantId = $derived(orgId);
  $effect(() => {
    void tenantId;
    untrack(() => load());
  });

  function choose(id: string) {
    selected = id;
    form = formOf(locales.find((l) => l.id === id) ?? null);
  }
  async function save() {
    if (!dirty) return;
    if (await succeeded(() => graphSend("PATCH", where, changes), "Saved the branding.")) await load();
  }
  async function put(name: StreamName, e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (file && (await succeeded(() => graphPutFile(streamPath(name), file), `Put ${file.name}.`))) await load(true);
  }
  async function remove(name: StreamName) {
    if (await succeeded(() => graphSend("DELETE", streamPath(name)), "Removed the file.")) await load(true);
  }
  async function addLocale(e: SubmitEvent) {
    e.preventDefault();
    const id = newLocale.trim();
    if (!id) return;
    if (await succeeded(() => graphSend("POST", `${base}/localizations`, { id }), `Added ${id}.`)) {
      newLocale = "";
      selected = id;
      await load();
    }
  }
  async function removeLocale() {
    if (await succeeded(() => graphSend("DELETE", where), `Deleted ${selected}.`)) {
      selected = "0";
      await load();
    }
  }
  const label = (id: string) => (id === "0" ? "Default" : id);
  const textRows: { field: TextField; label: string; long?: boolean; color?: boolean }[] = [
    { field: "signInPageText", label: "Text at the bottom of the box", long: true },
    { field: "usernameHintText", label: "Hint in the username box" },
    { field: "backgroundColor", label: "Background color", color: true },
    { field: "headerBackgroundColor", label: "Header color", color: true },
  ];
  const linkRows: { field: TextField; label: string }[] = [
    { field: "customForgotMyPasswordText", label: "“Forgot my password” text" },
    { field: "customCannotAccessYourAccountText", label: "“Can't access your account?” text" },
    { field: "customAccountResetCredentialsUrl", label: "Account reset link" },
    { field: "customTermsOfUseText", label: "“Terms of use” text" },
    { field: "customTermsOfUseUrl", label: "“Terms of use” link" },
    { field: "customPrivacyAndCookiesText", label: "“Privacy & cookies” text" },
    { field: "customPrivacyAndCookiesUrl", label: "“Privacy & cookies” link" },
  ];
</script>

<section>
  <h3>Branding</h3>
  <p class="muted hint">
    How the sign-in pages of the tenant look. A tool reads it with <code>GET /organization/{orgId}/branding</code> and changes it with <code>PATCH</code> (the texts) and
    <code>PUT …/localizations/0/bannerLogo</code> (the images). The preview is drawn from the form, before it is saved. The links of the branding are shown, not followed.
  </p>

  {#if loaded}
    <div class="bar">
      {#each locales as l (l.id)}
        <button type="button" class="tab" class:on={l.id === selected} onclick={() => choose(l.id)}>{label(l.id)}</button>
      {/each}
      <form class="add" onsubmit={addLocale}>
        <input type="text" bind:value={newLocale} placeholder="fr-FR" aria-label="Locale of a new localization" autocomplete="off" spellcheck="false" />
        <button type="submit" class="btn ghost" disabled={!newLocale.trim()}>Add a localization</button>
      </form>
    </div>

    {#if !current}
      <p class="muted">There is no default branding. Save a change to make it.</p>
    {/if}

    <div class="grid">
      <div class="edit">
        {#each textRows as r (r.field)}
          <label class="row">
            <span>{r.label} <span class="faint">{form.texts[r.field].length}/{LIMITS[r.field]}</span></span>
            {#if r.long}
              <textarea rows="3" maxlength={LIMITS[r.field]} bind:value={form.texts[r.field]}></textarea>
            {:else if r.color}
              <span class="color">
                <input
                  type="color"
                  value={/^#[0-9a-f]{6}$/i.test(form.texts[r.field]) ? form.texts[r.field] : "#ffffff"}
                  oninput={(e) => (form.texts[r.field] = e.currentTarget.value.toUpperCase())}
                  aria-label={r.label + ", picker"}
                />
                <input type="text" maxlength={LIMITS[r.field]} bind:value={form.texts[r.field]} placeholder="#0067B8" />
              </span>
            {:else}
              <input type="text" maxlength={LIMITS[r.field]} bind:value={form.texts[r.field]} />
            {/if}
          </label>
        {/each}

        <details>
          <summary>Links and texts of the page</summary>
          {#each linkRows as r (r.field)}
            <label class="row">
              <span>{r.label}</span>
              <input type="text" maxlength={LIMITS[r.field]} bind:value={form.texts[r.field]} />
            </label>
          {/each}
          <fieldset>
            <legend>Show on the page</legend>
            {#each FLAGS as [flag, text] (flag)}
              <label class="switch"><input type="checkbox" checked={!form.flags[flag]} onchange={(e) => (form.flags[flag] = !e.currentTarget.checked)} /> {text}</label>
            {/each}
          </fieldset>
        </details>

        <details>
          <summary>Layout</summary>
          <label class="row">
            <span>Template</span>
            <select bind:value={form.layout}>
              <option value="">Default (the box on the background)</option>
              <option value="verticalSplit">Vertical split</option>
            </select>
          </label>
          <label class="switch"><input type="checkbox" bind:checked={form.headerShown} /> Show the header</label>
          <label class="switch"><input type="checkbox" bind:checked={form.footerShown} /> Show the footer</label>
        </details>

        <div class="save">
          <button type="button" class="btn primary" onclick={save} disabled={!dirty}>Save</button>
          <button type="button" class="btn ghost" onclick={() => (form = formOf(current))} disabled={!dirty}>Discard</button>
          {#if selected !== "0"}<ConfirmButton ask="Delete?" onconfirm={removeLocale}>Delete {selected}</ConfirmButton>{/if}
        </div>

        <h4>Images</h4>
        <ul class="streams">
          {#each STREAMS as s (s.name)}
            {@const url = current ? imageUrl(current[s.url]) : null}
            <li>
              <div class="thumb">
                {#if url && s.name !== "customCSS" && s.name !== "favicon"}<img src={url} alt="" />{:else if url}<Chip>set</Chip>{/if}
              </div>
              <div class="what">
                <b>{s.label}</b>
                <span class="muted">{s.hint}</span>
              </div>
              <label class="btn ghost file">
                {url ? "Replace" : "Upload"}
                <input type="file" accept={s.accept} onchange={(e) => put(s.name, e)} disabled={!current} />
              </label>
              {#if url}<ConfirmButton ask="Remove?" onconfirm={() => remove(s.name)}>Remove</ConfirmButton>{/if}
            </li>
          {/each}
        </ul>
      </div>

      <div class="preview">
        <SignInPreview
          {form}
          {tenant}
          banner={current ? imageUrl(current.bannerLogoRelativeUrl) : null}
          background={current ? imageUrl(current.backgroundImageRelativeUrl) : null}
          header={current ? imageUrl(current.headerLogoRelativeUrl) : null}
        />
      </div>
    </div>
  {/if}
</section>

<style>
  section { margin-bottom: 28px; }
  h3 { margin-bottom: 6px; }
  h4 { margin: 20px 0 6px; }
  .hint { margin: 0 0 12px; max-width: 80ch; }
  .bar { display: flex; align-items: center; gap: 4px; flex-wrap: wrap; margin-bottom: 12px; }
  .tab { font: inherit; padding: 4px 12px; border: 1px solid var(--line); border-radius: var(--radius); background: transparent; color: var(--muted); cursor: pointer; }
  .tab.on { color: var(--text); background: var(--sunken); }
  .add { display: inline-flex; gap: 4px; margin-left: 12px; }
  .add input, .row input[type="text"], .row textarea, .row select { font: inherit; padding: 5px 8px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface, var(--bg)); color: var(--text); }
  .add input { width: 90px; }
  .grid { display: grid; grid-template-columns: minmax(300px, 420px) minmax(0, 1fr); gap: 24px; align-items: start; }
  @media (max-width: 900px) { .grid { grid-template-columns: minmax(0, 1fr); } }
  .row { display: grid; gap: 4px; margin-bottom: 10px; }
  .row > span:first-child { color: var(--muted); font-size: 12px; }
  .row textarea { resize: vertical; }
  .color { display: flex; gap: 6px; }
  .color input[type="color"] { width: 36px; height: 30px; padding: 0; border: 1px solid var(--line); border-radius: var(--radius); background: none; }
  .color input[type="text"] { flex: 1; min-width: 0; }
  details { border-top: 1px solid var(--line); padding: 8px 0; }
  summary { cursor: pointer; font-weight: 500; margin-bottom: 8px; }
  fieldset { border: 1px solid var(--line); border-radius: var(--radius); padding: 6px 10px; margin: 6px 0 0; }
  legend { color: var(--muted); font-size: 12px; padding: 0 4px; }
  .switch { display: flex; margin: 6px 0; font-size: 13px; }
  .save { display: flex; gap: 8px; margin-top: 12px; }
  .streams { list-style: none; margin: 0; padding: 0; }
  .streams li { display: grid; grid-template-columns: 56px minmax(0, 1fr) auto auto; gap: 10px; align-items: center; padding: 6px 0; border-top: 1px solid var(--line); }
  .thumb { width: 56px; height: 36px; display: flex; align-items: center; justify-content: center; background: var(--sunken); border-radius: var(--radius); overflow: hidden; }
  .thumb img { max-width: 100%; max-height: 100%; }
  .what { display: grid; font-size: 13px; min-width: 0; }
  .file { position: relative; cursor: pointer; }
  .file input { position: absolute; inset: 0; opacity: 0; cursor: pointer; width: 100%; }
  .preview { position: sticky; top: 64px; min-width: 0; } /* under the bar of the portal (48px), as the pages panel is */
</style>
