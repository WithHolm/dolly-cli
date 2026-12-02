import type { Endpoint, Model, ModelProperty, TypeModel } from "./types";

/** The type that a name says, from the list of types. */
export const typeOf = (types: readonly TypeModel[], name: string): TypeModel | undefined => types.find((t) => t.name === name);

const SAMPLES: Record<string, unknown> = {
  string: "string",
  boolean: false,
  integer: 0,
  number: 0,
  dateTime: "2024-01-01T00:00:00Z",
  date: "2024-01-01",
  time: "08:00:00",
  duration: "PT1H",
  guid: "00000000-0000-0000-0000-000000000000",
  binary: "AAAA",
};

/**
 * An example of a value of a type, made from its properties: a string is "string", a number is 0, and a part with properties
 * of its own is an object. A list has one item. The depth is limited, so a type that points to itself ends.
 */
export function exampleOf(types: readonly TypeModel[], name: string, depth = 0): unknown {
  const t = typeOf(types, name);
  if (!t) return null;
  if (t.kind === "enum") return t.values?.[0] ?? "";
  if (depth >= 3) return {};
  const out: Record<string, unknown> = {};
  for (const p of t.properties ?? []) {
    const many = p.type.endsWith("[]");
    const base = many ? p.type.slice(0, -2) : p.type;
    const one = p.ref ? exampleOf(types, p.ref, depth + 1) : (SAMPLES[base] ?? null);
    out[p.name] = many ? [one] : one;
  }
  return out;
}

/** The job that a model is shown for: what a GET gives, what a POST takes, what a PATCH takes, or everything. */
export type Use = "all" | "get" | "post" | "patch";

export const USES: { id: Use; label: string; title: string }[] = [
  { id: "all", label: "All", title: "Every property of the model" },
  { id: "get", label: "Get", title: "What a GET gives when it has no $select. The other properties need $select" },
  { id: "post", label: "Post", title: "What the POST that makes an object takes" },
  { id: "patch", label: "Patch", title: "What the PATCH that changes an object takes" },
];

/** The use that an address says (the last part of #/api/models/user/post); a name that is not a use is all. */
export const useOf = (name: string | undefined): Use => USES.find((u) => u.id === name)?.id ?? "all";

/** The columns of the table of properties that a use needs. */
export const columnsOf = (use: Use) => ({
  read: use === "all" || use === "get",
  make: use === "all" || use === "post",
  change: use === "all" || use === "patch",
  filter: use === "all" || use === "get",
});

/** The properties to show: those that a text is in the name of, and that the use applies to. */
export function visibleProperties(m: Model, text = "", use: Use = "all"): ModelProperty[] {
  const t = text.trim().toLowerCase();
  return m.properties.filter((p) => {
    if (t && !p.name.toLowerCase().includes(t)) return false;
    if (use === "get") return !!p.default;
    if (use === "post") return !!p.create;
    if (use === "patch") return !!p.update;
    return true;
  });
}

/** In a table: what the create call does with the property. */
export const createText = (p: ModelProperty) => (p.create === "required" ? "needed" : p.create === "accepted" ? "yes" : "");

/** In a table: what the change call does with the property. */
export const updateText = (p: ModelProperty) => (p.update ? "yes" : p.create ? "only when made" : "");

/** The call of a link as the call in the list of calls: "GET /v1.0/users/{id}/memberOf" gives that endpoint, if there is one. */
export function findCall(endpoints: readonly Endpoint[], call: string): Endpoint | undefined {
  const [method, path] = call.split(" ");
  return endpoints.find((e) => e.method === method && e.path === path);
}

/** The model that a name says, from the list: the name of a type, as in a link. */
export const modelOf = (models: readonly Model[], name: string): Model | undefined => models.find((m) => m.name === name);
