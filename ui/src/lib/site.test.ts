import { test } from "node:test";
import assert from "node:assert/strict";
import { exampleBase, exampleToken, GRAPH, site } from "./site.ts";

test("the static reference shows calls to the real Graph, with a token to fill in", () => {
  site.isStatic = true;
  try {
    assert.equal(exampleBase(), GRAPH);
    assert.equal(GRAPH, "https://graph.microsoft.com");
    assert.equal(exampleToken(), "{token}");
  } finally {
    site.isStatic = false;
  }
});
