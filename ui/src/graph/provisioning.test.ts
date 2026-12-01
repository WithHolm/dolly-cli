import assert from "node:assert/strict";
import { test } from "node:test";
import { actionsFor, callTone, countOf, parseSchema, runLine, scopeGroups, scopeOfValues, sourceAttributes, statusLook, withScope, type SyncExecution, type SyncJob } from "./provisioning.ts";

const exec = (over: Partial<SyncExecution> = {}): SyncExecution => ({
  activityIdentifier: "a", timeBegan: "", timeEnded: "", state: "Succeeded", countEntitled: 5, countEscrowed: 0, countExported: 528, countImported: 5, ...over,
});
const job = (code: SyncJob["status"]["code"], state: SyncJob["schedule"]["state"] = "Active", last: SyncExecution | null = null): SyncJob => ({
  id: "j", templateId: "scim", schedule: { state, interval: "PT40M" },
  status: { code, lastExecution: last, quarantine: null, synchronizedEntryCountByType: [{ key: "User", value: 500 }, { key: "Group", value: 28 }] },
});

test("statusLook: a job says what it does, and a bad last run shows", () => {
  assert.deepEqual(statusLook(job("Active", "Active", exec())), { tone: "green", text: "Active" });
  assert.equal(statusLook(job("Active", "Active", exec({ state: "Failed", error: { code: "x", message: "no route" } }))).tone, "red");
  assert.equal(statusLook(job("Active", "Active", exec({ state: "EntryLevelErrors" }))).tone, "amber");
  assert.equal(statusLook(job("Quarantine")).text, "Quarantine");
  assert.equal(statusLook(job("NotConfigured", "Disabled")).text, "Not started");
  assert.equal(statusLook(job("NotConfigured", "Active")).text, "Not configured");
  assert.equal(statusLook(job("Paused", "Paused")).tone, "amber");
});

test("actionsFor: a started job can be paused or restarted, any other can be started", () => {
  assert.deepEqual(actionsFor(job("Active")), ["pause", "restart"]);
  assert.deepEqual(actionsFor(job("Paused", "Paused")), ["start"]);
  assert.deepEqual(actionsFor(job("NotConfigured", "Disabled")), ["start"]);
});

test("runLine and countOf", () => {
  assert.equal(runLine(null), "No run yet");
  assert.equal(runLine(exec()), "528 sent");
  assert.equal(runLine(exec({ countEscrowed: 3 })), "528 sent, 3 failed");
  assert.equal(countOf(job("Active"), "User"), 500);
  assert.equal(countOf({ ...job("Active"), status: { ...job("Active").status, synchronizedEntryCountByType: [] } }, "Group"), 0);
});

test("parseSchema: it must be an object with the two lists", () => {
  assert.ok(parseSchema('{"directories":[],"synchronizationRules":[]}').schema);
  assert.match(parseSchema("{").error ?? "", /not JSON/);
  assert.match(parseSchema("[]").error ?? "", /object/);
  assert.match(parseSchema('{"directories":[]}').error ?? "", /synchronizationRules/);
});

test("callTone", () => {
  assert.equal(callTone(201), "green");
  assert.equal(callTone(404), "red");
  assert.equal(callTone(0), "red");
  assert.equal(callTone(302), "amber");
});

const schema = () => ({
  directories: [{ name: "Azure Active Directory", objects: [{ name: "User", attributes: [{ name: "department" }, { name: "city" }] }, { name: "Group", attributes: [{ name: "displayName" }] }] }],
  synchronizationRules: [
    { sourceDirectoryName: "Azure Active Directory", objectMappings: [{ sourceObjectName: "User", scope: null }] },
    { sourceDirectoryName: "Azure Active Directory", objectMappings: [{ sourceObjectName: "Group", scope: null }] },
  ],
});

test("scopeOfValues: the scope of Entra is the secret SyncAll", () => {
  assert.equal(scopeOfValues({ SyncAll: "False" }), "assigned");
  assert.equal(scopeOfValues({ SyncAll: "false" }), "assigned");
  assert.equal(scopeOfValues({ SyncAll: "True" }), "all");
  assert.equal(scopeOfValues({}), "all"); // dollycli syncs everyone when it is not set
  assert.equal(scopeOfValues(null), "all");
});

test("scoping filters: read from the schema, and written to the object mapping of one kind", () => {
  const s = schema();
  assert.deepEqual(scopeGroups(s, "User"), []);
  assert.deepEqual(sourceAttributes(s, "User"), ["department", "city"]);
  assert.deepEqual(sourceAttributes(s, "Group"), ["displayName"]);
  const next = withScope(s, "User", [
    { clauses: [{ sourceOperandName: "department", operatorName: "EQUALS", targetOperand: { values: ["Sales"] } }, { sourceOperandName: "city", operatorName: "IS_NOT_NULL", targetOperand: { values: ["x"] } }] },
    { clauses: [] }, // a filter with no clause is left out
  ]);
  const groups = scopeGroups(next, "User");
  assert.equal(groups.length, 1);
  assert.equal(groups[0].name, "Scoping filter 1");
  assert.deepEqual(groups[0].clauses[1].targetOperand.values, []); // a unary operator has no value
  assert.deepEqual(scopeGroups(next, "Group"), []);
  assert.equal(s.synchronizationRules[0].objectMappings[0].scope, null); // the schema that was given is not changed
  assert.equal(withScope(next, "User", []).synchronizationRules[0].objectMappings[0].scope, null);
  assert.throws(() => withScope({ synchronizationRules: [] }, "User", []), /no object mapping/);
});
