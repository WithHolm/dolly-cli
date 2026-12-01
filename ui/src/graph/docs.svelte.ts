import { graph } from "../lib/api";
import { site } from "../lib/site";
import type { ApiDocs } from "./types";

/** What the server says about its operations. The API reference polls it, and a page that links to a call reads it. */
class ApiDocsStore {
  value = $state.raw<ApiDocs | null>(null);

  async load() {
    // the static reference has no server: its data is a file next to the page (cmd/apidocs writes it)
    this.value = site.isStatic ? await loadFile("./api.json") : await graph.get<ApiDocs>("/api");
  }
}

async function loadFile(url: string): Promise<ApiDocs> {
  // no-cache asks the server if the file changed (a new release), and uses the copy of the browser only when not
  const res = await fetch(url, { cache: "no-cache" });
  if (!res.ok) throw new Error(`The data of the reference did not load (status ${res.status}).`);
  return (await res.json()) as ApiDocs;
}

export const apiDocs = new ApiDocsStore();
