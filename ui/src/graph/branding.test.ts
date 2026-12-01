import assert from "node:assert/strict";
import { test } from "node:test";
import { colorOf, formOf, imageUrl, patchOf } from "./branding.ts";
import type { Branding } from "./types.ts";

const base = {
  id: "0",
  backgroundColor: "",
  headerBackgroundColor: null,
  signInPageText: "Contoso",
  usernameHintText: "",
  customAccountResetCredentialsUrl: null,
  customCannotAccessYourAccountText: null,
  customForgotMyPasswordText: null,
  customPrivacyAndCookiesText: null,
  customPrivacyAndCookiesUrl: null,
  customTermsOfUseText: null,
  customTermsOfUseUrl: null,
  cdnList: ["localhost:8650"],
  backgroundImageRelativeUrl: null,
  bannerLogoRelativeUrl: "t/logintenantbranding/0/bannerlogo?ts=1",
  headerLogoRelativeUrl: null,
  squareLogoRelativeUrl: null,
  squareLogoDarkRelativeUrl: null,
  faviconRelativeUrl: null,
  customCSSRelativeUrl: null,
  loginPageTextVisibilitySettings: { hideTermsOfUse: null, hidePrivacyAndCookies: true },
  loginPageLayoutConfiguration: { layoutTemplateType: null, isHeaderShown: null, isFooterShown: null },
} as Branding;

test("the form starts from what the branding has: a null is an empty text, and the header and the footer are shown", () => {
  const f = formOf(base);
  assert.equal(f.texts.signInPageText, "Contoso");
  assert.equal(f.texts.customTermsOfUseUrl, "");
  assert.equal(f.flags.hidePrivacyAndCookies, true);
  assert.equal(f.flags.hideTermsOfUse, false);
  assert.deepEqual([f.layout, f.headerShown, f.footerShown], ["", true, true]);
});

test("there is no change when nothing changed", () => {
  assert.deepEqual(patchOf(base, formOf(base)), {});
});

test("only what changed is sent, and an empty text is null", () => {
  const f = formOf(base);
  f.texts.signInPageText = "";
  f.texts.usernameHintText = "first.last@contoso.com";
  f.flags.hideTermsOfUse = true;
  f.layout = "verticalSplit";
  f.footerShown = false;
  assert.deepEqual(patchOf(base, f), {
    signInPageText: null,
    usernameHintText: "first.last@contoso.com",
    loginPageTextVisibilitySettings: { hideTermsOfUse: true },
    loginPageLayoutConfiguration: { layoutTemplateType: "verticalSplit", isFooterShown: false },
  });
});

test("a branding that is not there is made from the changes of an empty form", () => {
  const f = formOf(null);
  f.texts.backgroundColor = "#0078D4";
  assert.deepEqual(patchOf(null, f), { backgroundColor: "#0078D4" });
});

test("the preview reads an image at the host of the portal, since dollycli is the CDN", () => {
  assert.equal(imageUrl("t/logintenantbranding/0/bannerlogo?ts=1"), "/t/logintenantbranding/0/bannerlogo?ts=1");
  assert.equal(imageUrl(null), null);
});

test("the preview takes a hexadecimal color and nothing else, so a value cannot put a style in the page", () => {
  assert.equal(colorOf("#0078D4"), "#0078D4");
  assert.equal(colorOf(" #fff "), "#fff");
  assert.equal(colorOf("red"), undefined);
  assert.equal(colorOf("#fff; background: url(x)"), undefined);
});
