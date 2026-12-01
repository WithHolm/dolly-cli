<script lang="ts">
  import { colorOf, type BrandingForm } from "./branding";

  // A preview of the sign-in page of Microsoft Entra, as it looks with the branding of the form. It is drawn, not loaded: dollycli has no sign-in page of the kind. The
  // colors and the sizes are the ones of the page of Microsoft (the blue #0067b8, the text #1b1b1b, Segoe UI, a box of 440 pixels). Nothing in it is a link: the
  // texts and the links of the branding are only shown. The texts are text, and a color that is not a hexadecimal color is left out.
  let {
    form,
    tenant,
    banner,
    background,
    header,
  }: { form: BrandingForm; tenant: string; banner: string | null; background: string | null; header: string | null } = $props();

  let step = $state<"username" | "password">("username");

  const t = $derived(form.texts);
  const split = $derived(form.layout === "verticalSplit");
  const bg = $derived(colorOf(t.backgroundColor));
  const headerBg = $derived(colorOf(t.headerBackgroundColor));
  const show = (flag: string) => !form.flags[flag];
</script>

<div class="wrap">
  <div class="steps" role="tablist" aria-label="The step to preview">
    <button type="button" role="tab" aria-selected={step === "username"} class:on={step === "username"} onclick={() => (step = "username")}>Username</button>
    <button type="button" role="tab" aria-selected={step === "password"} class:on={step === "password"} onclick={() => (step = "password")}>Password</button>
  </div>

  <div class="page" class:split style:background-color={bg ?? "#f2f2f2"} aria-label="Preview of the sign-in page">
    {#if background && !split}<img class="bg" src={background} alt="" />{/if}
    {#if split}
      <div class="side" style:background-color={bg ?? "#f2f2f2"}>{#if background}<img class="bg" src={background} alt="" />{/if}</div>
    {/if}

    <div class="main" class:panel={split}>
      {#if form.headerShown}
        <div class="header" style:background-color={headerBg ?? "transparent"}>
          {#if header}<img src={header} alt="" />{:else}<span class="name">{tenant}</span>{/if}
        </div>
      {/if}

      <div class="center">
        <div class="box" class:flat={split}>
          {#if banner}<img class="banner" src={banner} alt="" />{:else}<div class="name big">{tenant}</div>{/if}

          {#if step === "username"}
            <h1>Sign in</h1>
            <div class="field"><span class="input placeholder">{t.usernameHintText || "Email, phone, or Skype"}</span></div>
            <p class="small">No account? <span class="link">Create one!</span></p>
            {#if show("hideCannotAccessYourAccount")}
              <p class="small"><span class="link">{t.customCannotAccessYourAccountText || "Can’t access your account?"}</span></p>
            {/if}
            <div class="buttons"><span class="action back">Back</span><span class="action next">Next</span></div>
          {:else}
            <p class="who">← alex@{tenant.toLowerCase().replace(/\s+/g, "") || "contoso"}.com</p>
            <h1>Enter password</h1>
            <div class="field"><span class="input placeholder">Password</span></div>
            {#if show("hideForgotMyPassword")}
              <p class="small"><span class="link">{t.customForgotMyPasswordText || "Forgot my password"}</span></p>
            {/if}
            <div class="buttons"><span class="action next">Sign in</span></div>
          {/if}

          {#if t.signInPageText}<p class="note">{t.signInPageText}</p>{/if}
        </div>

        {#if !split}
          <div class="options">
            <svg width="20" height="20" viewBox="0 0 20 20" aria-hidden="true"><circle cx="6.5" cy="10" r="3.5" fill="none" stroke="#1b1b1b" stroke-width="1.4" /><path d="M10 10h8M15 10v3M18 10v2" fill="none" stroke="#1b1b1b" stroke-width="1.4" /></svg>
            <span>Sign-in options</span>
          </div>
        {/if}
      </div>

      {#if form.footerShown}
        <div class="footer">
          {#if show("hideTermsOfUse")}<span>{t.customTermsOfUseText || "Terms of use"}</span>{/if}
          {#if show("hidePrivacyAndCookies")}<span>{t.customPrivacyAndCookiesText || "Privacy & cookies"}</span>{/if}
          <span>…</span>
        </div>
      {/if}
    </div>
  </div>
</div>

<style>
  /* The page of Microsoft, in its own colors: it does not follow the theme of the portal. */
  .wrap { min-width: 0; }
  .steps { display: inline-flex; gap: 2px; margin-bottom: 8px; }
  .steps button { font: inherit; font-size: 12px; padding: 3px 10px; border: 1px solid var(--line); background: transparent; color: var(--muted); cursor: pointer; }
  .steps button:first-child { border-radius: var(--radius) 0 0 var(--radius); }
  .steps button:last-child { border-radius: 0 var(--radius) var(--radius) 0; }
  .steps button.on { color: var(--text); background: var(--sunken); }

  .page { position: relative; display: flex; min-height: 440px; overflow: hidden; border: 1px solid var(--line); border-radius: var(--radius); font-family: "Segoe UI", "Segoe UI Web (West European)", -apple-system, system-ui, Roboto, "Helvetica Neue", sans-serif; color: #1b1b1b; }
  .page.split { background: #fff !important; }
  .bg { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  .side { position: relative; flex: 1 1 50%; min-width: 0; }
  .main { position: relative; flex: 1 1 auto; min-width: 0; display: flex; flex-direction: column; }
  .main.panel { flex: 1 1 50%; background: #fff; }

  .header { height: 48px; display: flex; align-items: center; padding: 0 16px; }
  .header img { max-height: 36px; max-width: 245px; }
  .name { font-size: 15px; font-weight: 600; color: #1b1b1b; }
  .name.big { font-size: 20px; margin-bottom: 16px; }

  .center { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; padding: 16px; }
  .box { width: min(440px, 100%); box-sizing: border-box; padding: 44px; background: #fff; box-shadow: 0 2px 6px rgba(0, 0, 0, 0.2); }
  .box.flat { box-shadow: none; padding: 24px; }
  .banner { display: block; max-height: 36px; max-width: 245px; margin-bottom: 16px; }
  h1 { margin: 0 0 12px; font-size: 24px; font-weight: 600; line-height: 1.2; }
  .who { margin: 0 0 12px; font-size: 15px; }
  .field { margin: 0 0 12px; }
  .input { display: block; padding: 6px 0; border-bottom: 1px solid #666; font-size: 15px; }
  .placeholder { color: #605e5c; }
  .small { margin: 0 0 12px; font-size: 13px; }
  .link { color: #0067b8; }
  .buttons { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin-top: 24px; }
  .action { min-width: 84px; padding: 6px 12px; text-align: center; font-size: 15px; line-height: 20px; }
  .back { background: #cbcbcb; color: #1b1b1b; }
  .next { background: #0067b8; color: #fff; }
  .note { margin: 20px 0 0; font-size: 13px; line-height: 1.4; color: #1b1b1b; white-space: pre-wrap; overflow-wrap: anywhere; }
  .options { width: min(440px, 100%); box-sizing: border-box; display: flex; align-items: center; gap: 10px; padding: 12px 44px; background: rgba(255, 255, 255, 0.8); font-size: 15px; }

  .footer { display: flex; justify-content: flex-end; gap: 16px; padding: 8px 16px; font-size: 12px; color: #1b1b1b; }
  .page:not(.split) .footer { background: rgba(255, 255, 255, 0.6); }
</style>
