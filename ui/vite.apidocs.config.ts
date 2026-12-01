import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// The static API reference (docs/api-reference-site.md). It is built apart from the portal, into dist-docs/,
// so the dist/ that the Go program embeds does not change. 'go run ./cmd/apidocs' writes its data,
// dist-docs/api.json, after this build ('make apidocs' does both).
export default defineConfig({
  root: "apidocs",
  plugins: [svelte({ configFile: "../svelte.config.js" })], // the config is in ui/, not in the root of this build
  base: "./",
  publicDir: false,
  build: { outDir: "../dist-docs", emptyOutDir: true },
});
