.PHONY: build release tag serve generate test ui apidocs ui-dev dev compat graph-spec update-cost update-query update-permissions update-operation-permissions

# Windows needs the .exe suffix on the binary.
ifeq ($(OS),Windows_NT)
EXE := .exe
endif

build:
	@go build -o bin/dolly$(EXE) ./cmd/dolly

# A release build: make release VERSION=1.2.3. It has no --docs flag.
release:
	@go build -ldflags "-X main.version=$(VERSION)" -o bin/dolly$(EXE) ./cmd/dolly

# Tag HEAD with the next semver tag (asks major, minor, or patch). See docs/release.md.
tag:
	@go run ./scripts/tag

serve: ui
	@go run ./cmd/dolly serve

generate:
	@go run ./cmd/dolly graph generate --force

test:
	@go test ./...

# Build the portal (the Svelte app in ui/src) into ui/dist, which the Go program embeds. It checks the
# types and runs the tests of the logic first. ui/dist is in the repo, so Node is needed only after a
# change in ui/src. Commit the new ui/dist with the change.
ui:
	@cd ui && npm ci && npm run check && npm test && npm run build

# The static API reference for GitHub Pages, into ui/dist-docs: the API page of the portal, with its data from
# cmd/apidocs. VERSION is the version it shows (dev by default). See docs/api-reference-site.md.
apidocs: ui/node_modules
	@cd ui && npm run build:apidocs
	@go run ./cmd/apidocs -o ui/dist-docs/api.json -version "$(or $(VERSION),dev)"

# The portal with live reload on http://localhost:5173. It needs 'dolly serve' on port 8650.
ui-dev:
	@cd ui && npm run dev

# Dolly on http://127.0.0.1:8651 with data in memory. It builds the portal and the program again at every change
# (see .air.toml). It is for development, and for the checks that need a running server.
dev: ui/node_modules
	@air --build.bin ./tmp/dolly$(EXE)

# The portal dependencies. They install the first time, and again when package-lock.json changes.
ui/node_modules: ui/package-lock.json
	@npm --prefix ui ci
	@touch ui/node_modules

# Check that sign-in libraries (MSAL, @azure/identity, oidc-client-ts, openid-client) work with dollycli. It builds dollycli, starts
# it on ports 8661 and 8662, and checks every case. It needs Node and Chromium. See docs/compat/README.md.
compat:
	@cd docs/compat && npm ci && npm run check

# Make the extract of Microsoft's OpenAPI description of Graph that Dolly is
# checked against (graph/spec). It downloads 44 MB. Run it when you want newer data,
# and commit the extract. The description is MIT licensed.
graph-spec:
	@curl -sfL --create-dirs -o tmp/graph-openapi-v1.0.yaml https://raw.githubusercontent.com/microsoftgraph/msgraph-metadata/master/openapi/v1.0/openapi.yaml
	@curl -sfL --create-dirs -o tmp/graph-v1.0-metadata.xml https://raw.githubusercontent.com/microsoftgraph/msgraph-metadata/master/clean_v10_metadata/cleanMetadata.xml
	@go run ./graph/spec/gen -in tmp/graph-openapi-v1.0.yaml -out graph/spec/graph-v1.0.json -csdl tmp/graph-v1.0-metadata.xml -csdl-out graph/spec/metadata-v1.0.xml

# Download Microsoft's documents about Graph throttling (the cost of each call, and the
# limits) into graph/cost/raw. It changes nothing else. Then ask Claude to make
# graph/cost/cost.json from them: the steps are in graph/cost/README.md.
update-cost:
	@go run ./graph/cost/fetch -out graph/cost/raw
	@echo "Next: ask Claude to make graph/cost/cost.json (see graph/cost/README.md), then run: go test ./graph/cost"

# Download the list of the permissions of Microsoft Graph (names, IDs, descriptions) into
# graph/permissions/raw. Dolly reads that file as it is: nothing else is to be made.
update-query:
	@go run ./graph/query/fetch -out graph/query/raw -matrix graph/query/matrix.json
	@go test ./graph/query

update-permissions:
	@go run ./graph/permissions/fetch -out graph/permissions/raw

# Which permissions each call of Graph needs, from the pages of Microsoft Learn about the calls: the map of every
# call (graph/permissions/operations/all.json) and the part that dollycli serves (operations.json). It reads about
# 3,900 pages, and takes about a minute. Run it when dollycli serves a new route: a test fails until you do.
# Set COMMIT=<sha> to read an older commit (the default is the latest).
update-operation-permissions:
	@go run ./graph/permissions/opfetch -out graph/permissions/operations $(if $(COMMIT),-commit $(COMMIT))
	@go test ./graph/permissions ./graph -run 'Operation'
	@go test ./graph/permissions
