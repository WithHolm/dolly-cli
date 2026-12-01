/**
 * Where the page runs. In the portal, a Dolly serves the page and answers its calls. The static API reference
 * (src/apidocs.ts, see docs/api-reference-site.md) has no Dolly: it reads its data from a file, it shows no use
 * of the calls, and its examples call the real Graph. Its entry point sets `isStatic` before it mounts anything.
 */
export const site = {
  isStatic: false,
};

/** The address of the real Graph, which the examples of the static reference call. */
export const GRAPH = "https://graph.microsoft.com";

/** The address of a Dolly that 'dolly serve' starts with no flags. The static reference says to use it to test. */
export const DEFAULT_DOLLY = "http://localhost:8650";

/** The address that the examples of calls start with: this Dolly, or the real Graph on the static reference. */
export function exampleBase(): string {
  return site.isStatic ? GRAPH : location.origin;
}

/** The token in the examples: Dolly takes any token, the real Graph needs one. */
export function exampleToken(): string {
  return site.isStatic ? "{token}" : "any";
}
