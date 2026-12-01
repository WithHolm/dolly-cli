import type { Branding } from "./types";

// The branding of the sign-in pages, as the Organization page edits it. The form keeps text in every field ("" is not set), and a change is sent as
// a PATCH of the properties that are not what the tenant has.

export const TEXT_FIELDS = [
  "signInPageText",
  "usernameHintText",
  "backgroundColor",
  "headerBackgroundColor",
  "customForgotMyPasswordText",
  "customCannotAccessYourAccountText",
  "customAccountResetCredentialsUrl",
  "customTermsOfUseText",
  "customTermsOfUseUrl",
  "customPrivacyAndCookiesText",
  "customPrivacyAndCookiesUrl",
] as const;
export type TextField = (typeof TEXT_FIELDS)[number];

/** The limits of Graph (from the pages of Microsoft Learn), in characters. */
export const LIMITS: Record<TextField, number> = {
  signInPageText: 1024,
  usernameHintText: 64,
  backgroundColor: 32,
  headerBackgroundColor: 32,
  customForgotMyPasswordText: 256,
  customCannotAccessYourAccountText: 256,
  customAccountResetCredentialsUrl: 128,
  customTermsOfUseText: 256,
  customTermsOfUseUrl: 128,
  customPrivacyAndCookiesText: 256,
  customPrivacyAndCookiesUrl: 128,
};

export const FLAGS = [
  ["hideForgotMyPassword", "Forgot my password"],
  ["hideCannotAccessYourAccount", "Can't access your account?"],
  ["hideAccountResetCredentials", "Account reset link"],
  ["hideResetItNow", "Reset it now"],
  ["hideTermsOfUse", "Terms of use"],
  ["hidePrivacyAndCookies", "Privacy & cookies"],
] as const;

export interface BrandingForm {
  texts: Record<TextField, string>;
  /** the flags that hide a text: true, false, or not set */
  flags: Record<string, boolean>;
  layout: string; // "" is the default one
  headerShown: boolean;
  footerShown: boolean;
}

export function formOf(b: Branding | null): BrandingForm {
  const texts = Object.fromEntries(TEXT_FIELDS.map((f) => [f, b?.[f] ?? ""])) as Record<TextField, string>;
  const flags: Record<string, boolean> = {};
  for (const [k] of FLAGS) flags[k] = b?.loginPageTextVisibilitySettings?.[k] === true;
  const l = b?.loginPageLayoutConfiguration;
  return { texts, flags, layout: l?.layoutTemplateType ?? "", headerShown: l?.isHeaderShown ?? true, footerShown: l?.isFooterShown ?? true };
}

/** What to PATCH to get from the branding to the form: only what is different. An empty text is null, which clears it. */
export function patchOf(b: Branding | null, f: BrandingForm): Record<string, unknown> {
  const was = formOf(b);
  const out: Record<string, unknown> = {};
  for (const k of TEXT_FIELDS) if (f.texts[k] !== was.texts[k]) out[k] = f.texts[k] === "" ? null : f.texts[k];
  const flags: Record<string, boolean> = {};
  for (const [k] of FLAGS) if (f.flags[k] !== was.flags[k]) flags[k] = f.flags[k];
  if (Object.keys(flags).length) out.loginPageTextVisibilitySettings = flags;
  const layout: Record<string, unknown> = {};
  if (f.layout !== was.layout) layout.layoutTemplateType = f.layout === "" ? null : f.layout;
  if (f.headerShown !== was.headerShown) layout.isHeaderShown = f.headerShown;
  if (f.footerShown !== was.footerShown) layout.isFooterShown = f.footerShown;
  if (Object.keys(layout).length) out.loginPageLayoutConfiguration = layout;
  return out;
}

/** The images (and the CSS) of a branding: the name in the path of Graph, what it is, and what Graph allows. */
export const STREAMS = [
  { name: "bannerLogo", label: "Banner logo", url: "bannerLogoRelativeUrl", accept: "image/png,image/jpeg", hint: "PNG or JPEG, up to 245 × 36 pixels" },
  { name: "backgroundImage", label: "Background image", url: "backgroundImageRelativeUrl", accept: "image/png,image/jpeg", hint: "PNG or JPEG, up to 1920 × 1080 pixels" },
  { name: "headerLogo", label: "Header logo", url: "headerLogoRelativeUrl", accept: "image/png,image/jpeg", hint: "PNG or JPEG, up to 245 × 36 pixels" },
  { name: "squareLogo", label: "Square logo", url: "squareLogoRelativeUrl", accept: "image/png,image/jpeg", hint: "PNG or JPEG, up to 240 × 240 pixels and 10 KB" },
  { name: "squareLogoDark", label: "Square logo, dark", url: "squareLogoDarkRelativeUrl", accept: "image/png,image/jpeg", hint: "PNG or JPEG, up to 240 × 240 pixels and 10 KB" },
  { name: "favicon", label: "Favicon", url: "faviconRelativeUrl", accept: "image/png,image/jpeg,image/x-icon", hint: "PNG, JPEG, or ICO" },
  { name: "customCSS", label: "Custom CSS", url: "customCSSRelativeUrl", accept: "text/css,.css", hint: "CSS, up to 25 KB. The preview does not apply it." },
] as const;
export type StreamName = (typeof STREAMS)[number]["name"];

/** The address of an image: dollycli is the CDN, so the host of cdnList is the one of the portal and the path is the relative URL. */
export function imageUrl(rel: string | null | undefined): string | null {
  return rel ? "/" + rel.replace(/^\//, "") : null;
}

/** A color that a style can take, or nothing: a value that is not a hexadecimal color is left out of the preview. */
export function colorOf(v: string): string | undefined {
  return /^#[0-9a-f]{3}([0-9a-f]{3})?$/i.test(v.trim()) ? v.trim() : undefined;
}
