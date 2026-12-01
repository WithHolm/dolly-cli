// The logic of the API reference, with no Svelte in it: which page a call is on, which calls are
// variants of a main call, and how to read what Graph says about $filter. The tests are in reference.test.ts.

import { fillDates } from "../lib/markdown.ts";
import type { CallExample, Endpoint, PageDoc } from "./types";

const BASE = "/v1.0/";

/** The part of the path after /v1.0/, split. */
const parts = (path: string) => (path.startsWith(BASE) ? path.slice(BASE.length) : path.replace(/^\//, "")).split("/");

/**
 * The key of the page of a call. The server says it, from the markdown files: the first part of the path
 * (users, groups, ...), or the page that covers it (/me is on the page of the users). A call with no
 * page of its own gets the first part of its path.
 */
export const resourceOf = (e: Endpoint) => e.resource ?? parts(e.path)[0];

/** The key of a call, and of its node in the address: GET /v1.0/groups/{id}/members */
export const nodeKey = (e: Pick<Endpoint, "method" | "path">) => `${e.method} ${e.path}`;

/** A call and the variants of it that are folded into it. */
export interface Node {
  key: string;
  main: Endpoint;
  variants: Endpoint[];
  /** A family: calls that differ only in the last part of the path (the seven streams of a branding). main is made from them. */
  family?: { param: string; names: string[]; members: Endpoint[] };
}

// Where calls fold into a family, by a part of their path, and the name of the parameter. A family is set up here,
// not found by itself: relations with summaries of one form (/me/manager, /me/drive) are not one call.
const FAMILY_PARAMS: Record<string, string> = { branding: "stream" };
const PLACE = "\u0000";

/**
 * The key of the family of a node: its method, the path without the last part, and its summary with that part taken
 * out. Nodes with the same key are calls that differ only in that part. A node with variants, a last part that is a
 * parameter or $count, or a summary that does not name the last part, is in no family.
 */
function familyKey(n: Node): string | undefined {
  if (n.variants.length) return undefined;
  const segs = n.main.path.split("/");
  const last = segs.pop() ?? "";
  if (!/^[A-Za-z][A-Za-z0-9]*$/.test(last) || !segs.some((s) => FAMILY_PARAMS[s])) return undefined;
  const template = n.main.summary.split(last).join(PLACE);
  if (!template.includes(PLACE)) return undefined;
  return `${n.main.method} ${segs.join("/")} ${template}`;
}

/** The node of a family: one call with {stream} for the last part, the calls of all, and the text of the member that has one. */
function familyNode(members: Node[]): Node {
  const first = members[0].main;
  const segs = first.path.split("/");
  const last = segs.pop() ?? "";
  const param = segs.map((s) => FAMILY_PARAMS[s]).find(Boolean) ?? "stream";
  const main: Endpoint = {
    ...first,
    path: `${segs.join("/")}/{${param}}`,
    summary: first.summary.split(last).join(`{${param}}`),
    calls: members.reduce((sum, m) => sum + m.main.calls, 0),
    errors: members.reduce((sum, m) => sum + (m.main.errors ?? 0), 0),
    notes: members.find((m) => m.main.notes)?.main.notes,
  };
  return {
    key: nodeKey(main),
    main,
    variants: [],
    family: { param, names: members.map((m) => m.main.path.split("/").pop() ?? ""), members: members.map((m) => m.main) },
  };
}

/** foldFamilies puts three or more calls of one family in one node, where the first of them was. */
function foldFamilies(nodes: Node[]): Node[] {
  const groups = new Map<string, Node[]>();
  for (const n of nodes) {
    const k = familyKey(n);
    if (k) groups.set(k, [...(groups.get(k) ?? []), n]);
  }
  const out: Node[] = [];
  const done = new Set<Node>();
  for (const n of nodes) {
    if (done.has(n)) continue;
    const k = familyKey(n);
    const group = k ? (groups.get(k) ?? []) : [];
    if (group.length >= 3) {
      out.push(familyNode(group));
      group.forEach((m) => done.add(m));
    } else out.push(n);
  }
  return out;
}

export interface Section {
  title: string;
  nodes: Node[];
}

export interface ResourcePage {
  id: string;
  name: string;
  description: string;
  group: string; // "start" (the first page), "usage", or "" for a resource
  sections: Section[];
  count: number; // the calls (main calls, not variants)
  calls: number; // how often a client called them, with the variants
}

// A variant is a GET on a main call with a part added: only one type of member, or only the number.
const VARIANT_SUFFIXES = ["/{type}/$count", "/{type}", "/$count"];

/** The main call that this call is a variant of, or undefined when it is a main call. */
function variantBase(e: Endpoint, gets: Map<string, Endpoint>): Endpoint | undefined {
  if (e.method !== "GET") return undefined;
  for (const suffix of VARIANT_SUFFIXES) {
    if (e.path.endsWith(suffix)) {
      const base = gets.get(e.path.slice(0, -suffix.length));
      if (base) return base;
    }
  }
  return undefined;
}

/**
 * buildNodes makes a node of each main call, and folds the variants into them, and the members of a family (see
 * familyKey) into one node. The order is the order of the server.
 */
export function buildNodes(endpoints: readonly Endpoint[]): Node[] {
  const gets = new Map(endpoints.filter((e) => e.method === "GET").map((e) => [e.path, e]));
  const nodes = new Map<string, Node>();
  for (const e of endpoints) {
    if (!variantBase(e, gets)) nodes.set(nodeKey(e), { key: nodeKey(e), main: e, variants: [] });
  }
  for (const e of endpoints) {
    const base = variantBase(e, gets);
    if (base) nodes.get(nodeKey(base))?.variants.push(e);
  }
  return foldFamilies([...nodes.values()]);
}

/** The main call that an operation is on: itself, or the call that it is a variant of. */
export function mainOf(endpoints: readonly Endpoint[], e: Endpoint): Endpoint {
  const gets = new Map(endpoints.filter((x) => x.method === "GET").map((x) => [x.path, x]));
  return variantBase(e, gets) ?? e;
}

/** camelCase as words: appRoleAssignments gives "App role assignments". */
export function humanize(name: string): string {
  const words = name.replace(/^\$/, "").replace(/([a-z0-9])([A-Z])/g, "$1 $2").toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/**
 * The section of a call on its page: the part of the path after the ID (members, manager, ...), or the main section.
 * A type cast loses microsoft.graph. (microsoft.graph.room is Room), and a path segment loses its colon (root: is Root).
 */
function sectionTitle(e: Endpoint, mainTitle: string): string {
  if (e.section) return e.section;
  const sub = parts(e.path)
    .slice(1)
    .find((p) => !p.startsWith("{") && !p.startsWith("$"));
  return sub ? humanize(sub.replace(/^microsoft\.graph\./, "").replace(/:$/, "")) : mainTitle;
}

/**
 * dollycli answers some paths in two spellings, because Graph does not care about the case (microsoft.graph.roomList and
 * microsoft.graph.roomlist). The reference shows one: the spelling with the most capitals, as Learn writes it.
 */
function oneSpelling(endpoints: readonly Endpoint[]): Endpoint[] {
  const caps = (s: string) => s.replace(/[^A-Z]/g, "").length;
  return endpoints.filter(
    (e) => !endpoints.some((f) => f !== e && f.method === e.method && f.path.toLowerCase() === e.path.toLowerCase() && caps(f.path) > caps(e.path)),
  );
}

/** A call on a directory object (a user, a group, a service principal, an application): some options need more there. */
const DIRECTORY = new Set(["users", "groups", "servicePrincipals", "applications", "me"]);
export const isDirectory = (e: Pick<Endpoint, "path">) => DIRECTORY.has(parts(e.path)[0]) && !/\/drives?(\/|$)/.test(e.path);

/**
 * The path of a call as a person writes it. A route that ends with a wildcard ({rest...}, {path...}) gets the form of
 * Graph, with a name for each part: GET /root:/{path}, PUT /root:/{path}:/content.
 */
export function displayPath(e: Pick<Endpoint, "method" | "path">): string {
  const p = e.path;
  if (p.endsWith("/{path...}")) return p.replace("/{path...}", ":/sites/{site-path}");
  if (p.endsWith("root:/{rest...}")) {
    const tail = e.method === "PUT" ? ":/content" : e.method === "POST" ? ":/children" : "";
    return p.replace("{rest...}", (e.method === "POST" ? "{folder-path}" : "{path}") + tail);
  }
  if (p.endsWith("/{rest...}")) return p.replace("/{rest...}", ":/{name}:/content");
  return p;
}

/** Whether every word of the text is in the call: method, path, or summary. */
export function matches(e: Endpoint, text: string): boolean {
  const hay = `${e.method} ${e.path} ${e.summary}`.toLowerCase();
  return text
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => hay.includes(w));
}

/**
 * buildPages groups the operations into the pages of the reference. The name, the order, and the
 * description of a page come from its markdown file (docs). A call whose page has no file still gets a page,
 * after the others. With a text, only the calls that match it (a main call also matches when one
 * of its variants does) are in the pages. A guide (a page of the group usage with no calls, such as the
 * query options) is a page too, when there is no text.
 */
export function buildPages(endpoints: readonly Endpoint[], text = "", docs: readonly PageDoc[] = []): ResourcePage[] {
  const byResource = new Map<string, Endpoint[]>();
  for (const e of oneSpelling(endpoints)) byResource.set(resourceOf(e), [...(byResource.get(resourceOf(e)) ?? []), e]);

  const known = docs.map((d) => d.resource);
  const order = [...known, ...[...byResource.keys()].filter((k) => !known.includes(k))];
  const isGuide = (id: string) => !byResource.has(id) && docs.some((d) => d.resource === id && (d.group === "usage" || d.group === "start"));
  return order
    .filter((id) => byResource.has(id) || (!text && isGuide(id)))
    .map((id) => {
      const doc = docs.find((d) => d.resource === id);
      const info = { id, name: doc?.name ?? humanize(id), description: doc?.description ?? "" };
      const sections: Section[] = [];
      for (const node of buildNodes(byResource.get(id) ?? [])) {
        if (text && ![node.main, ...node.variants, ...(node.family?.members ?? [])].some((e) => matches(e, text))) continue;
        const title = sectionTitle(node.main, info.name);
        let section = sections.find((s) => s.title === title);
        if (!section) sections.push((section = { title, nodes: [] }));
        section.nodes.push(node);
      }
      // the main section first, then the others in the order that they came
      sections.sort((a, b) => Number(b.title === info.name) - Number(a.title === info.name));
      const nodes = sections.flatMap((s) => s.nodes);
      return {
        id,
        name: info.name,
        description: info.description,
        group: doc?.group ?? "",
        sections,
        count: nodes.length,
        calls: nodes.reduce((sum, n) => sum + [n.main, ...n.variants].reduce((s, e) => s + e.calls, 0), 0),
      };
    });
}

/** The options that the description of Graph lists for a call and that Dolly does not answer. */
export const missingOptions = (e: Endpoint) => (e.graphQuery ?? []).filter((o) => o.startsWith("$") && !(e.query ?? []).includes(o));

/** A call that sends a file, not JSON: the content of a drive item, and the images and CSS of the branding. */
const sendsFile = (e: Pick<Endpoint, "method" | "path">) =>
  e.method === "PUT" && (e.path.endsWith("/content") || e.path.includes("{rest...}") || e.path.includes("/branding/"));

/** A text in single quotes for the shell: nothing in it is read, so $ref, $count, and $filter stay as they are. */
export const shellQuote = (s: string) => `'${s.replaceAll("'", `'\\''`)}'`;

/** A download: Graph answers 302 with the address of the bytes, so curl must follow it (-L). */
const downloads = (e: Pick<Endpoint, "method" | "path">) => e.method === "GET" && e.path.endsWith("/content");

/**
 * curlFor gives a curl command for a call. A call that writes reads its body from a file (body.json, or the file
 * to upload), because the body depends on what the reader wants to send. A DELETE sends no body. /$count on a
 * directory object sends ConsistencyLevel: eventual, because Graph refuses it without.
 */
export function curlFor(e: Pick<Endpoint, "method" | "path">, base: string, token: string): string {
  const parts = ["curl"];
  if (downloads(e)) parts.push("-L");
  parts.push(`-H ${shellQuote(`Authorization: Bearer ${token}`)}`);
  if (e.path.endsWith("/$count") && isDirectory(e)) parts.push(`-H 'ConsistencyLevel: eventual'`);
  if (e.method !== "GET") parts.push(`-X ${e.method}`);
  if (sendsFile(e)) parts.push(`--data-binary @file`);
  else if (e.method === "POST" || e.method === "PATCH" || e.method === "PUT") parts.push(`-H 'Content-Type: application/json' -d @body.json`);
  parts.push(shellQuote(base + displayPath(e)));
  return parts.join(" ");
}

const fillBase = (s: string, base: string) => fillDates(s.replaceAll("{base}", base));

/** exampleRequest gives the request of an example as HTTP text: the line, the headers, and the body. */
export function exampleRequest(x: CallExample, base: string): string {
  const head = [`${x.method} ${fillBase(x.path, base)}`, ...(x.headers ?? []).map((h) => `${h.name}: ${h.value}`)].join("\n");
  return x.body ? `${head}\n\n${fillBase(x.body, base)}` : head;
}

/** exampleCurl gives the request of an example as a curl command, with the body in it. */
export function exampleCurl(x: CallExample, base: string, token: string): string {
  const parts = [`curl -H ${shellQuote(`Authorization: Bearer ${token}`)}`];
  if (x.method !== "GET") parts.push(`-X ${x.method}`);
  for (const h of x.headers ?? []) parts.push(`-H ${shellQuote(`${h.name}: ${h.value}`)}`);
  if (x.body) parts.push(`-d ${shellQuote(fillBase(x.body, base))}`);
  parts.push(shellQuote(fillBase(x.path, base)));
  return parts.join(" ");
}

const STATUS: Record<number, string> = { 200: "OK", 201: "Created", 202: "Accepted", 204: "No Content", 400: "Bad Request", 404: "Not Found" };

/** statusText gives a status with its words: 204 No Content. */
export const statusText = (n: number) => (STATUS[n] ? `${n} ${STATUS[n]}` : String(n));

/** The parts of what Graph says about $filter on a property: "eq, ne, and eq on null values" gives three parts. */
export function filterOperators(note: string): string[] {
  return note
    .split(/\s*,\s*(?:and\s+)?|\s+and\s+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/** The call that answers a request, from the path of the request: /v1.0/groups/abc/members gives GET /v1.0/groups/{id}/members. */
export function matchEndpoint(endpoints: readonly Endpoint[], method: string, path: string): Endpoint | undefined {
  const given = path.split("/");
  let best: { e: Endpoint; literal: number } | undefined;
  for (const e of endpoints) {
    if (e.method !== method) continue;
    const want = e.path.split("/");
    if (want.length !== given.length) continue;
    let literal = 0;
    let ok = true;
    for (let i = 0; i < want.length && ok; i++) {
      if (want[i].startsWith("{")) continue;
      if (want[i].toLowerCase() === given[i].toLowerCase()) literal++;
      else ok = false;
    }
    if (ok && (!best || literal > best.literal)) best = { e, literal };
  }
  return best?.e;
}

/** The address of the page of a call in the reference: #/api/groups/GET%20%2Fv1.0%2F... */
export function referenceHref(endpoints: readonly Endpoint[], given: Endpoint): string {
  // a call in another spelling is shown as the one that the reference keeps
  const shown = oneSpelling(endpoints);
  const e = shown.includes(given) ? given : (shown.find((f) => f.method === given.method && f.path.toLowerCase() === given.path.toLowerCase()) ?? given);
  // the node that shows the call: its own, the one it is a variant of, or the one of its family
  const node = buildNodes(shown.filter((x) => resourceOf(x) === resourceOf(e))).find(
    (n) => n.main === e || n.variants.includes(e) || n.family?.members.includes(e),
  );
  return `#/api/${encodeURIComponent(resourceOf(e))}/${encodeURIComponent(node?.key ?? nodeKey(mainOf(endpoints, e)))}`;
}

/**
 * The reference was a page of Graph (#/graph/api/...), and it is a page of its own now (#/api/...), because it is about the API and not about the tenant. This gives the
 * new address (the parts) for an old one, so a link that was copied or kept still works. It gives null for any other address.
 */
export function legacyReferenceAddress(segments: readonly string[]): string[] | null {
  return segments[0] === "graph" && segments[1] === "api" ? ["api", ...segments.slice(2)] : null;
}
