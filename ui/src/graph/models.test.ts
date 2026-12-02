import assert from "node:assert/strict";
import { test } from "node:test";
import { columnsOf, createText, exampleOf, findCall, modelOf, typeOf, updateText, useOf, visibleProperties } from "./models.ts";
import type { Endpoint, Model } from "./types.ts";

const model: Model = {
  name: "user",
  base: "directoryObject",
  resource: "users",
  required: ["displayName"],
  properties: [
    { name: "displayName", type: "string", default: true, create: "required", update: true },
    { name: "jobTitle", type: "string", create: "accepted", update: true },
    { name: "groupTypes", type: "array", create: "accepted" },
    { name: "id", type: "string", readOnly: true, default: true },
  ],
  relations: [],
};

test("a use shows only the properties that it applies to", () => {
  const names = (use: "all" | "get" | "post" | "patch", text = "") => visibleProperties(model, text, use).map((p) => p.name);
  assert.deepEqual(names("all"), ["displayName", "jobTitle", "groupTypes", "id"]);
  assert.deepEqual(names("get"), ["displayName", "id"]);
  assert.deepEqual(names("post"), ["displayName", "jobTitle", "groupTypes"]);
  assert.deepEqual(names("patch"), ["displayName", "jobTitle"]);
  assert.deepEqual(names("all", " TITLE "), ["jobTitle"], "a text finds a name, with any case");
  assert.deepEqual(names("post", "id"), [], "a text and a use both apply");
});

test("the table says what the make and change calls do", () => {
  const [name, , fixed, id] = model.properties;
  assert.equal(createText(name), "needed");
  assert.equal(createText(fixed), "yes");
  assert.equal(createText(id), "");
  assert.equal(updateText(name), "yes");
  assert.equal(updateText(fixed), "only when made");
  assert.equal(updateText(id), "");
});

test("a call of a link finds its endpoint, and a model is found by its name", () => {
  const eps = [{ method: "GET", path: "/v1.0/users/{id}/memberOf" }] as Endpoint[];
  assert.equal(findCall(eps, "GET /v1.0/users/{id}/memberOf"), eps[0]);
  assert.equal(findCall(eps, "POST /v1.0/users/{id}/memberOf"), undefined);
  assert.equal(modelOf([model], "user"), model);
  assert.equal(modelOf([model], "group"), undefined);
});

test("an address names the use, and each use has its columns", () => {
  assert.equal(useOf("post"), "post");
  assert.equal(useOf("nonsense"), "all");
  assert.equal(useOf(undefined), "all");
  assert.deepEqual(columnsOf("post"), { read: false, make: true, change: false, filter: false });
  assert.deepEqual(columnsOf("get"), { read: true, make: false, change: false, filter: true });
  assert.deepEqual(columnsOf("all"), { read: true, make: true, change: true, filter: true });
});

test("an example of a type is made from its properties, and a type that points to itself ends", () => {
  const types = [
    { name: "passwordProfile", kind: "complex" as const, properties: [{ name: "password", type: "string" }, { name: "forceChange", type: "boolean" }] },
    { name: "assignedLicense", kind: "complex" as const, properties: [{ name: "skuId", type: "guid" }, { name: "disabledPlans", type: "guid[]" }] },
    { name: "color", kind: "enum" as const, values: ["red", "blue"] },
    { name: "tree", kind: "complex" as const, properties: [{ name: "name", type: "string" }, { name: "kids", type: "tree[]", ref: "tree" }, { name: "color", type: "color", ref: "color" }] },
  ];
  assert.deepEqual(exampleOf(types, "passwordProfile"), { password: "string", forceChange: false });
  assert.deepEqual(exampleOf(types, "assignedLicense"), { skuId: "00000000-0000-0000-0000-000000000000", disabledPlans: ["00000000-0000-0000-0000-000000000000"] });
  assert.equal(exampleOf(types, "color"), "red");
  assert.equal(exampleOf(types, "missing"), null);
  const tree = exampleOf(types, "tree") as { kids: { kids: { kids: unknown[] }[] }[] };
  assert.deepEqual(tree.kids[0].kids[0].kids, [{}], "it stops at a depth");
  assert.equal(typeOf(types, "color")?.kind, "enum");
});
