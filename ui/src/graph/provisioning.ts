// Synchronization jobs (provisioning): the shapes of the admin API (/_dolly/graph/sync) and of the Graph routes under /servicePrincipals/{id}/synchronization, and the
// small functions that the Provisioning page uses. The page is in Provisioning.svelte. What a job does is in docs/synchronization.md.

export interface SyncError {
  code: string;
  message: string;
}

export interface SyncExecution {
  activityIdentifier: string;
  timeBegan: string;
  timeEnded: string;
  state: "Succeeded" | "Failed" | "EntryLevelErrors";
  countEntitled: number;
  countEscrowed: number;
  countExported: number;
  countImported: number;
  error?: SyncError | null;
}

export interface SyncQuarantine {
  currentBegan: string;
  seriesCount: number;
  nextAttempt: string;
  reason: string;
  error?: SyncError | null;
}

export interface SyncJob {
  id: string;
  templateId: string;
  schedule: { state: "Active" | "Disabled" | "Paused"; interval: string };
  status: {
    code: "NotConfigured" | "NotRun" | "Active" | "Paused" | "Quarantine";
    lastExecution: SyncExecution | null;
    quarantine: SyncQuarantine | null;
    synchronizedEntryCountByType: { key: string; value: number }[];
  };
}

/** A job with its service principal, as GET /sync/jobs gives it. `secrets` are the keys that are set: the values are never given. */
export interface SyncJobRow {
  servicePrincipal: string;
  displayName: string;
  secrets: string[] | null;
  values?: SyncValues | null;
  job: SyncJob;
}

export interface SyncSettings {
  secretsInMemoryOnly: boolean;
  interval?: string;
}

export interface SyncRunEntry {
  seq: number;
  time: string;
  job: string;
  servicePrincipal: string;
  run: string;
  kind: "run" | "call" | "note";
  level?: string;
  message?: string;
  object?: string;
  method?: string;
  path?: string;
  status?: number;
  millis?: number;
}

export interface TargetRequest {
  time: string;
  method: string;
  path: string;
  query?: string;
  status: number;
  body?: string;
}

/** What GET /sync/jobs gives for the secrets that are settings and not credentials: the address and the scope. The token is never given. */
export type SyncValues = Partial<Record<"BaseAddress" | "SyncAll" | "SkipOutOfScopeDeletions", string>>;

/**
 * The provisioning scope of Entra ("Sync only assigned users and groups", or "Sync all users and groups"). It is the secret SyncAll in Graph: `False` is the assigned ones.
 * Dollycli syncs everyone when the secret is not there (a new world has no assignments), and Entra's default is the assigned ones.
 */
export type Scope = "assigned" | "all";
export const scopeOfValues = (v?: SyncValues | null): Scope => (v?.SyncAll?.toLowerCase() === "false" ? "assigned" : "all");
export const SCOPES: { id: Scope; label: string }[] = [
  { id: "assigned", label: "Sync only assigned users and groups" },
  { id: "all", label: "Sync all users and groups" },
];

// ---- scoping filters (the scope of an object mapping: Learn filter, filterGroup, filterClause) ----

export interface FilterClause {
  sourceOperandName: string;
  operatorName: string;
  targetOperand: { values: string[] };
}
export interface FilterGroup {
  name?: string;
  clauses: FilterClause[];
}

/** The operators of a clause, as the portal of Entra names them. A unary operator has no value. The names are what dollycli reads: Learn does not list them. */
export const OPERATORS = [
  { name: "EQUALS", label: "EQUALS", unary: false },
  { name: "NOT_EQUALS", label: "NOT EQUALS", unary: false },
  { name: "REGEX_MATCH", label: "REGEX MATCH", unary: false },
  { name: "NOT_REGEX_MATCH", label: "NOT REGEX MATCH", unary: false },
  { name: "INCLUDES", label: "Includes", unary: false },
  { name: "STARTS_WITH", label: "STARTS WITH", unary: false },
  { name: "ENDS_WITH", label: "ENDS WITH", unary: false },
  { name: "GREATER_THAN", label: "Greater Than", unary: false },
  { name: "GREATER_THAN_OR_EQUALS", label: "Greater Than Or Equals", unary: false },
  { name: "LESS_THAN", label: "Less Than", unary: false },
  { name: "LESS_THAN_OR_EQUALS", label: "Less Than Or Equals", unary: false },
  { name: "IS_TRUE", label: "IS TRUE", unary: true },
  { name: "IS_FALSE", label: "IS FALSE", unary: true },
  { name: "IS_NULL", label: "IS NULL", unary: true },
  { name: "IS_NOT_NULL", label: "IS NOT NULL", unary: true },
] as const;

export const isUnary = (op: string) => OPERATORS.find((o) => o.name === op)?.unary ?? false;
export const operatorLabel = (op: string) => OPERATORS.find((o) => o.name === op)?.label ?? op;

type Schema = Record<string, any>;

/** The object mapping of a kind (User or Group) in a schema: the first one whose source object has that name. */
function mappingOf(schema: Schema, kind: "User" | "Group"): Schema | undefined {
  for (const rule of (schema.synchronizationRules as Schema[] | undefined) ?? []) {
    for (const m of (rule.objectMappings as Schema[] | undefined) ?? []) if (m.sourceObjectName === kind) return m;
  }
  return undefined;
}

/** The scoping filters of a kind. A mapping with no scope has none, and then every object in scope is provisioned. */
export function scopeGroups(schema: Schema, kind: "User" | "Group"): FilterGroup[] {
  const groups = (mappingOf(schema, kind)?.scope?.groups as Schema[] | undefined) ?? [];
  return groups.map((g) => ({
    name: g.name ?? undefined,
    clauses: ((g.clauses as Schema[] | undefined) ?? []).map((c) => ({
      sourceOperandName: String(c.sourceOperandName ?? ""),
      operatorName: String(c.operatorName ?? "EQUALS"),
      targetOperand: { values: ((c.targetOperand?.values as unknown[] | undefined) ?? []).map(String) },
    })),
  }));
}

/** A copy of the schema with the scoping filters of a kind set. No filters make `scope` null, as in a new job. Filters with no clause are left out. */
export function withScope(schema: Schema, kind: "User" | "Group", groups: FilterGroup[]): Schema {
  const copy = structuredClone(schema);
  const m = mappingOf(copy, kind);
  if (!m) throw new Error(`The schema has no object mapping for ${kind === "User" ? "users" : "groups"}.`);
  const kept = groups.filter((g) => g.clauses.length);
  m.scope = kept.length
    ? {
        categoryFilterGroups: [],
        groups: kept.map((g, i) => ({
          name: g.name || `Scoping filter ${i + 1}`,
          clauses: g.clauses.map((c) => ({
            operatorName: c.operatorName,
            sourceOperandName: c.sourceOperandName,
            targetOperand: { values: isUnary(c.operatorName) ? [] : c.targetOperand.values },
          })),
        })),
        inputFilterGroups: [],
      }
    : null;
  return copy;
}

/** The attributes of the source object (the names that a clause can test), from the source directory of the schema. */
export function sourceAttributes(schema: Schema, kind: "User" | "Group"): string[] {
  const rule = ((schema.synchronizationRules as Schema[] | undefined) ?? []).find((r) => (r.objectMappings as Schema[] | undefined)?.some((m) => m.sourceObjectName === kind));
  const dir = ((schema.directories as Schema[] | undefined) ?? []).find((d) => d.name === rule?.sourceDirectoryName);
  const obj = ((dir?.objects as Schema[] | undefined) ?? []).find((o) => o.name === kind);
  return ((obj?.attributes as Schema[] | undefined) ?? []).map((a) => String(a.name)).filter(Boolean);
}

/** The tabs of the dialog of a job. */
export type JobTab = "credentials" | "scoping" | "schema";

export type Tone ="" | "green" | "amber" | "red" | "primary";

/** The tone and the words for the status of a job. */
export function statusLook(job: SyncJob): { tone: Tone; text: string; title?: string } {
  switch (job.status.code) {
    case "Active": {
      const run = job.status.lastExecution?.state;
      if (run === "Failed") return { tone: "red", text: "Last run failed", title: job.status.lastExecution?.error?.message };
      if (run === "EntryLevelErrors") return { tone: "amber", text: "Some entries failed" };
      return { tone: "green", text: "Active" };
    }
    case "Quarantine":
      return { tone: "red", text: "Quarantine", title: job.status.quarantine?.error?.message ?? job.status.quarantine?.reason };
    case "NotRun":
      return { tone: "primary", text: "Waiting for its first run" };
    case "Paused":
      return { tone: "amber", text: "Paused" };
    default:
      return { tone: "", text: job.schedule.state === "Active" ? "Not configured" : "Not started", title: "A job runs when it is started and the service principal has a BaseAddress." };
  }
}

/** The actions that make sense for a job in its state. A started job can be paused, and a paused or not started one can be started. */
export function actionsFor(job: SyncJob): ("start" | "pause" | "restart")[] {
  return job.schedule.state === "Active" ? ["pause", "restart"] : ["start"];
}

/** The counts of the last run as one line: "528 sent, 0 failed". */
export function runLine(e: SyncExecution | null): string {
  if (!e) return "No run yet";
  const failed = e.countEscrowed ? `, ${e.countEscrowed} failed` : "";
  return `${e.countExported.toLocaleString()} sent${failed}`;
}

/** How many of one type a job has synchronized. */
export function countOf(job: SyncJob, type: "User" | "Group"): number {
  return job.status.synchronizedEntryCountByType.find((c) => c.key === type)?.value ?? 0;
}

/** Reads the text of a schema editor. It must be an object with `directories` and `synchronizationRules`, as the server wants; the server says the rest. */
export function parseSchema(text: string): { schema?: Record<string, unknown>; error?: string } {
  let v: unknown;
  try {
    v = JSON.parse(text);
  } catch (e) {
    return { error: `This is not JSON: ${e instanceof Error ? e.message : String(e)}` };
  }
  if (!v || typeof v !== "object" || Array.isArray(v)) return { error: "The schema must be a JSON object." };
  const o = v as Record<string, unknown>;
  if (!Array.isArray(o.directories) || !Array.isArray(o.synchronizationRules)) return { error: "The schema needs a list `directories` and a list `synchronizationRules`." };
  return { schema: o };
}

/** The status tone of a call in the run log, by its status code. */
export function callTone(status = 0): Tone {
  if (status >= 200 && status < 300) return "green";
  if (status >= 400 || status === 0) return "red";
  return "amber";
}
