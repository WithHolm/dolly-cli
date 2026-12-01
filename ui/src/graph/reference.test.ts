import assert from "node:assert/strict";
import { test } from "node:test";
import {
  buildNodes,
  curlFor,
  displayPath,
  isDirectory,
  exampleCurl,
  exampleRequest,
  statusText,
  buildPages,
  filterOperators,
  humanize,
  legacyReferenceAddress,
  matchEndpoint,
  matches,
  missingOptions,
  referenceHref,
  resourceOf,
} from "./reference.ts";
import type { Endpoint } from "./types.ts";

const ep = (method: string, path: string, extra: Partial<Endpoint> = {}): Endpoint => ({
  method,
  path,
  area: "",
  summary: `${method} ${path}`,
  writes: method !== "GET",
  calls: 0,
  errors: 0,
  ...extra,
});

const groups = [
  ep("GET", "/v1.0/groups", { query: ["$select", "$filter"] }),
  ep("GET", "/v1.0/groups/{id}"),
  ep("POST", "/v1.0/groups"),
  ep("GET", "/v1.0/groups/{id}/members", { calls: 2 }),
  ep("GET", "/v1.0/groups/{id}/members/{type}", { calls: 1 }),
  ep("GET", "/v1.0/groups/{id}/members/$count"),
  ep("GET", "/v1.0/groups/{id}/members/{type}/$count"),
  ep("POST", "/v1.0/groups/{id}/members/$ref"),
  ep("GET", "/v1.0/groups/{id}/appRoleAssignments"),
];

test("the page of a call is the first part of its path", () => {
  assert.equal(resourceOf(ep("GET", "/v1.0/groups/{id}/members")), "groups");
  assert.equal(resourceOf(ep("POST", "/v1.0/$batch")), "$batch");
});

test("the server says the page of a call, and the section when the page only covers it", () => {
  const covered = { resource: "users", section: "Signed-in user" };
  const calls = [
    ep("GET", "/v1.0/users"),
    ep("GET", "/v1.0/users/{id}"),
    ep("GET", "/v1.0/users/{id}/manager"),
    ep("GET", "/v1.0/me", covered),
    ep("PATCH", "/v1.0/me", covered),
    ep("GET", "/v1.0/me/manager", covered),
  ];
  assert.equal(resourceOf(calls[3]), "users");
  const pages = buildPages(calls);
  assert.deepEqual(pages.map((p) => p.id), ["users"]);
  assert.deepEqual(
    pages[0].sections.map((s) => [s.title, s.nodes.length]),
    [["Users", 2], ["Manager", 1], ["Signed-in user", 3]],
  );
  // a call to /me finds its page in the reference
  assert.equal(matchEndpoint(calls, "GET", "/v1.0/me/manager")?.path, "/v1.0/me/manager");
  assert.match(referenceHref(calls, calls[5]), /^#\/api\/users\/GET%20%2Fv1.0%2Fme%2Fmanager$/);
});

test("the {type} and $count calls are folded into the main call", () => {
  const nodes = buildNodes(groups);
  const members = nodes.find((n) => n.key === "GET /v1.0/groups/{id}/members");
  assert.deepEqual(
    members?.variants.map((v) => v.path),
    ["/v1.0/groups/{id}/members/{type}", "/v1.0/groups/{id}/members/$count", "/v1.0/groups/{id}/members/{type}/$count"],
  );
  // they are not nodes of their own, and a POST on a $ref path is a call of its own
  assert.equal(nodes.some((n) => n.main.path.endsWith("/$count") || n.main.path.endsWith("/{type}")), false);
  assert.ok(nodes.some((n) => n.key === "POST /v1.0/groups/{id}/members/$ref"));
  assert.equal(nodes.length, groups.length - 3);
});

test("a call that ends like a variant, and has no main call, stays a call", () => {
  const nodes = buildNodes([ep("GET", "/v1.0/things/$count")]);
  assert.equal(nodes.length, 1);
});

test("the sections are the parts of the path, and the main section is first", () => {
  const [page] = buildPages(groups, "", [{ resource: "groups", name: "Groups", order: 1, description: "" }]);
  assert.equal(page.name, "Groups");
  assert.deepEqual(page.sections.map((s) => s.title), ["Groups", "Members", "App role assignments"]);
  assert.equal(page.count, groups.length - 3);
  assert.equal(page.calls, 3, "the calls of the variants are counted for the main call");
});

test("the name, the order, and the text of a page are from its file, and a call with no file comes last", () => {
  const docs = [
    { resource: "users", name: "People", order: 1, description: "The **people**." },
    { resource: "$batch", name: "Batch", order: 2, description: "Many in one." },
    { resource: "unused", name: "Unused", order: 3, description: "No call is on it." },
  ];
  const pages = buildPages([ep("GET", "/v1.0/widgets"), ep("POST", "/v1.0/$batch"), ep("GET", "/v1.0/users")], "", docs);
  assert.deepEqual(pages.map((p) => p.id), ["users", "$batch", "widgets"], "a page with no calls is not shown");
  assert.deepEqual(pages.map((p) => p.name), ["People", "Batch", "Widgets"]);
  assert.equal(pages[0].description, "The **people**.");
  assert.equal(pages[2].description, "");
});

test("the start page is a guide, and it is the first page", () => {
  const docs = [
    { resource: "start", name: "Start", order: 0, description: "Welcome.", group: "start" },
    { resource: "users", name: "Users", order: 1, description: "" },
  ];
  const pages = buildPages([ep("GET", "/v1.0/users")], "", docs);
  assert.deepEqual(pages.map((p) => [p.id, p.group, p.count]), [["start", "start", 0], ["users", "", 1]]);
});

test("a guide of the group usage is a page with no calls, and every page says its group", () => {
  const docs = [
    { resource: "users", name: "Users", order: 1, description: "" },
    { resource: "query-options", name: "Query options", order: 1, description: "Ask for less.", group: "usage" },
    { resource: "$batch", name: "Batch", order: 2, description: "", group: "usage" },
    { resource: "unused", name: "Unused", order: 3, description: "A resource page with no calls." },
  ];
  const pages = buildPages([ep("POST", "/v1.0/$batch"), ep("GET", "/v1.0/users")], "", docs);
  assert.deepEqual(pages.map((p) => [p.id, p.group]), [["users", ""], ["query-options", "usage"], ["$batch", "usage"]]);
  assert.equal(pages[1].count, 0);
  // a filter text hides a guide, as it hides a page with no matching call
  assert.deepEqual(buildPages([ep("GET", "/v1.0/users")], "users", docs).map((p) => p.id), ["users"]);
});

test("a text keeps the calls that match, and a main call matches by its variants", () => {
  const [page] = buildPages(groups, "type");
  assert.deepEqual(page.sections.flatMap((s) => s.nodes.map((n) => n.key)), ["GET /v1.0/groups/{id}/members"]);
  assert.equal(buildPages(groups, "zzz").length, 1, "the page stays, with no calls");
  assert.equal(buildPages(groups, "zzz")[0].count, 0);
  assert.equal(matches(groups[0], "get GROUPS"), true);
  assert.equal(matches(groups[0], "users"), false);
});

test("humanize", () => {
  assert.equal(humanize("appRoleAssignments"), "App role assignments");
  assert.equal(humanize("directReports"), "Direct reports");
  assert.equal(humanize("$batch"), "Batch");
});

test("what Graph lists and Dolly does not answer", () => {
  const e = ep("GET", "/v1.0/users", { query: ["$select", "$filter"], graphQuery: ["$orderby", "$select", "$expand", "@id"] });
  assert.deepEqual(missingOptions(e), ["$orderby", "$expand"]);
  assert.deepEqual(missingOptions(ep("GET", "/v1.0/x")), []);
});

test("the words of Graph about $filter are read into parts", () => {
  assert.deepEqual(filterOperators("eq, ne, not, ge, le, in, startsWith, and eq on null values"), [
    "eq", "ne", "not", "ge", "le", "in", "startsWith", "eq on null values",
  ]);
  assert.deepEqual(filterOperators("eq and not"), ["eq", "not"]);
  assert.deepEqual(filterOperators("eq, not, /$count eq 0, /$count ne 0"), ["eq", "not", "/$count eq 0", "/$count ne 0"]);
});

test("a request is matched with the most specific call", () => {
  const list = [...groups, ep("GET", "/v1.0/groups/{id}/members/{type}/$count"), ep("GET", "/v1.0/places/{id}"), ep("GET", "/v1.0/places/{id}/{kind}")];
  assert.equal(matchEndpoint(list, "GET", "/v1.0/groups/abc/members")?.path, "/v1.0/groups/{id}/members");
  assert.equal(matchEndpoint(list, "GET", "/v1.0/groups/abc/members/microsoft.graph.user")?.path, "/v1.0/groups/{id}/members/{type}");
  assert.equal(matchEndpoint(list, "GET", "/v1.0/groups/abc/members/$count")?.path, "/v1.0/groups/{id}/members/$count", "$count is a literal part, and it wins over {type}");
  assert.equal(matchEndpoint(list, "POST", "/v1.0/groups")?.method, "POST");
  assert.equal(matchEndpoint(list, "GET", "/v1.0/devices"), undefined);
  assert.equal(matchEndpoint(list, "DELETE", "/v1.0/groups"), undefined);
});

test("the address of a call is the address of its main call", () => {
  const variant = groups[4];
  assert.equal(referenceHref(groups, variant), "#/api/groups/" + encodeURIComponent("GET /v1.0/groups/{id}/members"));
  assert.equal(referenceHref(groups, groups[0]), "#/api/groups/" + encodeURIComponent("GET /v1.0/groups"));
});

test("the reference was a page of Graph (#/graph/api/...) and is a page of its own (#/api/...): an old address goes to the new one", () => {
  assert.deepEqual(legacyReferenceAddress(["graph", "api"]), ["api"]);
  assert.deepEqual(legacyReferenceAddress(["graph", "api", "groups"]), ["api", "groups"]);
  assert.deepEqual(legacyReferenceAddress(["graph", "api", "groups", "GET /v1.0/groups"]), ["api", "groups", "GET /v1.0/groups"]);
  // any other address stays
  assert.equal(legacyReferenceAddress(["graph", "users"]), null);
  assert.equal(legacyReferenceAddress(["graph"]), null);
  assert.equal(legacyReferenceAddress(["api", "groups"]), null);
  assert.equal(legacyReferenceAddress([]), null);
});

test("calls that differ only in the last part of the path, with the same summary, are one call with a parameter", () => {
  const base = "/v1.0/organization/{id}/branding/localizations/{locale}";
  const streams = ["bannerLogo", "customCSS", "favicon"];
  const calls = [
    ep("GET", "/v1.0/organization/{id}/branding"),
    ...streams.map((s) => ep("GET", `${base}/${s}`, { summary: `Get the ${s} of a branding.`, calls: 2 })),
    ...streams.map((s) => ep("PUT", `${base}/${s}`, { summary: `Put the ${s} of a branding.`, notes: s === "bannerLogo" ? { key: "", body: "PNG or JPEG." } : undefined })),
    // summaries of one form on different relations: not a family (only a path that is set up as one folds)
    ep("GET", "/v1.0/users/{id}/manager", { summary: "The same as GET /users/{id}/manager, for the user of the token." }),
    ep("GET", "/v1.0/users/{id}/memberOf", { summary: "The same as GET /users/{id}/memberOf, for the user of the token." }),
    ep("GET", "/v1.0/users/{id}/photo", { summary: "The same as GET /users/{id}/photo, for the user of the token." }),
  ];
  const nodes = buildNodes(calls);
  assert.deepEqual(nodes.map((n) => n.key), [
    "GET /v1.0/organization/{id}/branding",
    `GET ${base}/{stream}`,
    `PUT ${base}/{stream}`,
    "GET /v1.0/users/{id}/manager",
    "GET /v1.0/users/{id}/memberOf",
    "GET /v1.0/users/{id}/photo",
  ]);
  const get = nodes[1];
  assert.equal(get.main.summary, "Get the {stream} of a branding.");
  assert.deepEqual(get.family?.names, streams);
  assert.equal(get.main.calls, 6, "the calls of the members are added up");
  assert.equal(nodes[2].main.notes?.body, "PNG or JPEG.", "the text is the one of the member that has it");
  // a link to one member opens the call of its family, and a search finds it by the name of a member
  assert.equal(referenceHref(calls, calls[2]), `#/api/organization/${encodeURIComponent(`GET ${base}/{stream}`)}`);
  assert.deepEqual(buildPages(calls, "customCSS").flatMap((p) => p.sections.flatMap((s) => s.nodes.map((n) => n.key))), [`GET ${base}/{stream}`, `PUT ${base}/{stream}`]);
});

test("an example is shown as an HTTP request, and copied as curl, with the address of the page", () => {
  const x = {
    method: "POST",
    path: "{base}/v1.0/groups/g1/members/$ref",
    headers: [{ name: "Content-Type", value: "application/json" }],
    body: `{ "@odata.id": "{base}/v1.0/directoryObjects/u1" }`,
    status: 204,
  };
  const base = "https://graph.microsoft.com";
  assert.equal(
    exampleRequest(x, base),
    `POST https://graph.microsoft.com/v1.0/groups/g1/members/$ref\nContent-Type: application/json\n\n{ "@odata.id": "https://graph.microsoft.com/v1.0/directoryObjects/u1" }`,
  );
  assert.equal(
    exampleCurl(x, base, "{token}"),
    `curl -H 'Authorization: Bearer {token}' -X POST -H 'Content-Type: application/json' -d '{ "@odata.id": "https://graph.microsoft.com/v1.0/directoryObjects/u1" }' 'https://graph.microsoft.com/v1.0/groups/g1/members/$ref'`,
  );
  // a ' in the body is closed and opened again, as a shell needs
  assert.match(exampleCurl({ ...x, body: `{"a":"it's"}` }, base, "any"), /-d '\{"a":"it'\\''s"\}'/);
  // a GET has no -X and no body
  assert.equal(exampleCurl({ method: "GET", path: "{base}/v1.0/groups", status: 200 }, base, "any"), `curl -H 'Authorization: Bearer any' 'https://graph.microsoft.com/v1.0/groups'`);
  // {future-date} is a date in the future, made when the page shows it
  assert.match(exampleRequest({ method: "POST", path: "{base}/v1.0/subscriptions", body: `{"expirationDateTime":"{future-date}"}`, status: 201 }, base), /"expirationDateTime":"\d{4}-\d\d-\d\dT\d\d:00:00Z"/);
  assert.equal(statusText(204), "204 No Content");
  assert.equal(statusText(201), "201 Created");
});

test("curlFor sends the method and a body only where the call takes one", () => {
  const base = "https://graph.microsoft.com";
  assert.equal(curlFor(ep("GET", "/v1.0/users"), base, "{token}"), `curl -H 'Authorization: Bearer {token}' 'https://graph.microsoft.com/v1.0/users'`);
  assert.equal(curlFor(ep("DELETE", "/v1.0/users/{id}"), base, "any"), `curl -H 'Authorization: Bearer any' -X DELETE 'https://graph.microsoft.com/v1.0/users/{id}'`);
  // in single quotes, the shell keeps $ref as it is
  assert.equal(
    curlFor(ep("POST", "/v1.0/groups/{id}/members/$ref"), base, "any"),
    `curl -H 'Authorization: Bearer any' -X POST -H 'Content-Type: application/json' -d @body.json 'https://graph.microsoft.com/v1.0/groups/{id}/members/$ref'`,
  );
  // a PUT is a write: without -X, curl sends a GET
  assert.match(curlFor(ep("PUT", "/v1.0/users/{id}/manager/$ref"), base, "any"), /-X PUT -H 'Content-Type: application\/json' -d @body.json/);
  assert.match(curlFor(ep("PUT", "/v1.0/drives/{drive}/items/{item}/content"), base, "any"), /-X PUT --data-binary @file '/);
  assert.match(curlFor(ep("PUT", "/v1.0/organization/{id}/branding/localizations/{locale}/bannerLogo"), base, "any"), /--data-binary @file/);
});

test("curlFor follows a download, and sends ConsistencyLevel where Graph needs it", () => {
  const base = "https://graph.microsoft.com";
  assert.match(curlFor(ep("GET", "/v1.0/drives/{drive}/items/{item}/content"), base, "any"), /^curl -L /);
  assert.doesNotMatch(curlFor(ep("GET", "/v1.0/drives/{drive}/items/{item}"), base, "any"), /-L/);
  assert.match(curlFor(ep("GET", "/v1.0/users/$count"), base, "any"), /-H 'ConsistencyLevel: eventual'/);
  // /$count on a resource that is not a directory object needs no header
  assert.doesNotMatch(curlFor(ep("GET", "/v1.0/oauth2PermissionGrants/$count"), base, "any"), /ConsistencyLevel/);
  assert.ok(isDirectory(ep("GET", "/v1.0/me/memberOf")) && !isDirectory(ep("GET", "/v1.0/me/drive")) && !isDirectory(ep("GET", "/v1.0/sites")));
});

test("a route with a wildcard is shown in the form of Graph", () => {
  assert.equal(displayPath(ep("GET", "/v1.0/drives/{drive}/root:/{rest...}")), "/v1.0/drives/{drive}/root:/{path}");
  assert.equal(displayPath(ep("PUT", "/v1.0/me/drive/root:/{rest...}")), "/v1.0/me/drive/root:/{path}:/content");
  assert.equal(displayPath(ep("POST", "/v1.0/me/drive/root:/{rest...}")), "/v1.0/me/drive/root:/{folder-path}:/children");
  assert.equal(displayPath(ep("PUT", "/v1.0/drives/{drive}/items/{item}/{rest...}")), "/v1.0/drives/{drive}/items/{item}:/{name}:/content");
  assert.equal(displayPath(ep("GET", "/v1.0/sites/{host}/{path...}")), "/v1.0/sites/{host}:/sites/{site-path}");
  assert.equal(displayPath(ep("GET", "/v1.0/users")), "/v1.0/users");
  assert.match(curlFor(ep("PUT", "/v1.0/me/drive/root:/{rest...}"), "https://graph.microsoft.com", "any"), /'https:\/\/graph.microsoft.com\/v1.0\/me\/drive\/root:\/\{path\}:\/content'$/);
});

test("a path in two spellings is shown once, and a section title has no type cast or colon", () => {
  const eps = [
    ep("GET", "/v1.0/places/{list}/microsoft.graph.roomlist/rooms"),
    ep("GET", "/v1.0/places/{list}/microsoft.graph.roomList/rooms"),
    ep("GET", "/v1.0/drives/{drive}/root:/{rest...}", { resource: "places" }),
  ];
  const [page] = buildPages(eps);
  assert.deepEqual(page.sections.map((s) => s.title), ["Room list", "Root"]);
  assert.deepEqual(page.sections[0].nodes.map((n) => n.main.path), ["/v1.0/places/{list}/microsoft.graph.roomList/rooms"]);
  // a link to the other spelling goes to the one that is shown
  assert.match(referenceHref(eps, eps[0]), /microsoft.graph.roomList/);
});
