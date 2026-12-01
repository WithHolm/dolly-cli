// The text of the pages of the API reference, as the site shows them, with every call opened in turn.
// Run it with the Playwright tool browser_evaluate on any page of http://localhost:4318/, with
// filename tmp/apidocs-review/_all.json. The result is one text for each resource. Split it into files
// with the command in api-pages.md. Set `ids` to the resources to capture (the keys of `pages` in api.json).
async () => {
  const ids = ["users", "groups", "servicePrincipals", "applications", "oauth2PermissionGrants", "organization", "places", "$batch", "$metadata", "subscriptions", "sites", "drives", "domains"];
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));
  const sections = () => document.querySelectorAll(".content section");
  const rows = (s) => s.querySelectorAll(":scope > ul > li"); // not the lists inside the text of a call
  const capture = async () => {
    const header = document.querySelector(".content header");
    const out = ["# " + header.querySelector("h2").innerText, header.innerText.split("\n").slice(1).join("\n")];
    for (let si = 0; si < sections().length; si++) {
      out.push("\n## " + sections()[si].querySelector("h3").innerText.replace(/\s+\d+$/, ""));
      for (let i = 0; i < rows(sections()[si]).length; i++) {
        const row = rows(sections()[si])[i].querySelector(":scope > button.row");
        const head = [...row.querySelectorAll(".method, .path, .hints")].map((e) => e.innerText.trim()).filter(Boolean).join(" ");
        row.click();
        await wait(120);
        const detail = rows(sections()[si])[i].querySelector(":scope > .detail");
        out.push("\n### " + head + "\n\n" + (detail ? detail.innerText.trim() : "(did not open)"));
      }
    }
    return out.join("\n");
  };
  const all = {};
  for (const id of ids) {
    location.hash = "#/api/" + encodeURIComponent(id);
    await wait(400);
    all[id] = await capture();
  }
  return all;
};
