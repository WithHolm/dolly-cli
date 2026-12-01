<script lang="ts">
  import Toasts from "./lib/Toasts.svelte";
  import ApiReference from "./graph/ApiReference.svelte";
  import { apiDocs } from "./graph/docs.svelte";

  // The static API reference (docs/api-reference-site.md): the API page of the portal, with no Dolly behind it.
  const version = $derived(apiDocs.value?.version ?? "");
</script>

<header>
  <div class="bar">
    <a class="brand" href="#/">dollycli</a>
    <span class="title">Graph API reference</span>
    {#if version}<span class="version mono">{version}</span>{/if}
    <a class="repo" href="https://github.com/WithHolm/dolly-cli" target="_blank" rel="noopener noreferrer">GitHub</a>
  </div>
</header>

<main>
  <p class="intro">
    The calls of Microsoft Graph that dollycli answers, and where it differs from Graph. The examples call
    <code>https://graph.microsoft.com</code>. To send them to dollycli, start it with <code>dolly serve</code>, and use
    <code>http://localhost:8650</code> with any token.
  </p>
  <ApiReference />
</main>

<footer>
  <div class="ad">
    <div>
      <strong>Made by dollycli.</strong>
      A local emulator of Microsoft Graph and Entra ID sign-in, with fake data. Test your app with no tenant and no real token, on your own machine.
    </div>
    <a class="btn primary" href="https://github.com/WithHolm/dolly-cli" target="_blank" rel="noopener noreferrer">Get dollycli</a>
  </div>
</footer>

<Toasts />

<style>
  header { position: sticky; top: 0; z-index: 10; background: var(--surface); border-bottom: 1px solid var(--line); }
  .bar { display: flex; align-items: center; gap: 12px; max-width: var(--page-width); margin: 0 auto; padding: 0 24px; height: 48px; }
  .brand { font-weight: 700; font-size: 16px; letter-spacing: -0.02em; color: var(--text); text-decoration: none; }
  .title { color: var(--muted); font-weight: 500; }
  .version { color: var(--faint); }
  .repo { margin-left: auto; color: var(--muted); text-decoration: none; font-weight: 500; }
  .repo:hover { color: var(--text); }
  main { max-width: var(--page-width); margin: 0 auto; padding: 16px 24px 64px; }
  .intro { margin-bottom: 20px; max-width: 80ch; }
  footer { border-top: 1px solid var(--line); background: var(--surface); }
  .ad {
    display: flex; align-items: center; justify-content: space-between; gap: 16px;
    max-width: var(--page-width); margin: 0 auto; padding: 20px 24px; color: var(--muted);
  }
  .ad strong { color: var(--text); }
  .ad a { text-decoration: none; flex-shrink: 0; }

  @media (max-width: 720px) {
    .bar, main, .ad { padding-left: 16px; padding-right: 16px; }
    .ad { flex-direction: column; align-items: flex-start; }
    .title { display: none; }
  }
</style>
