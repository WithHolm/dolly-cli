# The API reference site

The *API* page of the [portal](portal.md) is also a static site on GitHub Pages, at `https://withholm.github.io/dolly-cli/`. It has no server behind it. A release tag publishes it.

## Build it

You need Go and Node. You do not need a running Dolly. In the root of the repository:

```
make apidocs VERSION=v1.2.3
cd ui && npx vite preview --config vite.apidocs.config.ts
```

The first command runs `npm ci` in `ui/` if needed, and writes the site to `ui/dist-docs/`. `VERSION` sets the version in the header (default `dev`). The second command serves `ui/dist-docs/` at `http://localhost:4173`. Open it: you see the list of resources, and the header shows `v1.2.3`.

## Publish it

1. Once, before the first publish: set *Settings*, *Pages*, *Build and deployment*, *Source* to *GitHub Actions*. Without it, the deploy step fails.
2. Push a release tag, for example `v1.2.3`. [Releases](release.md) says how.
3. In the *Actions* tab, open the run of *API reference* ([pages.yml](../.github/workflows/pages.yml)). The jobs *build* and *deploy* pass.
4. Open `https://withholm.github.io/dolly-cli/`. The header shows the tag as you typed it (`v1.2.3`).

Each publish replaces the site, also when the tag is older. To publish a tag again, run the workflow by hand from the *Actions* tab, and choose the tag. A tag with a `-` in it, such as `v1.2.3-rc1`, is a pre-release: the workflow skips it, also when you run it by hand.

## How it differs from the portal

| | Portal | GitHub Pages |
|---|---|---|
| Data | `GET /_dolly/api` of the running Dolly | `api.json` next to the page. [cmd/apidocs](../cmd/apidocs/main.go) makes it from a Dolly with fresh data, in memory, with no port open. |
| What clients called | Shown | Not shown: no client calls the site |
| Address in examples | The address of the running Dolly | `https://graph.microsoft.com`, with `Bearer {token}`. A note at the top says to use `http://localhost:8650` with any token for dollycli. |
| Values in examples | From the data of the running Dolly: its departments, its groups, its users | Placeholders (`{group-id}`) and values such as `Sales` and `contoso.com` |

The text of each call is the same. Both use the same components: [src/apidocs.ts](../ui/src/apidocs.ts) sets `site.isStatic`, and the components act as the *GitHub Pages* column says.
