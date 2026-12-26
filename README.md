# Gateway Game Starter

A cloneable Go starting point for games launched by Gateway Lobby. The starter
is intentionally a complete integration slice with no game rules: it verifies
a one-use Gateway launch token, exchanges it for an HTTP-only game cookie, and
returns a revisioned authoritative placeholder state.

## What is included

- Gateway-compatible manifest and route prefixes;
- an explicit standalone mode for development without Gateway Lobby;
- Ed25519 launch-token validation with bounded replay prevention;
- secure production cookies and an explicit loopback development mode;
- player/display/host identity retained only in server-side sessions;
- explicit registered, guest, standalone and spectator identity/save-mode indicators;
- required managed-save configuration in Gateway mode with backend-owned account authorization;
- bounded session and lobby state with expiry cleanup;
- embedded browser client, readiness endpoint, and graceful shutdown;
- non-root multi-stage container and local Compose configuration;
- contract, HTTP, security, and manifest tests;
- CI plus intentionally triggered GHCR publication.

Read [Building a Gateway game](docs/BUILDING_A_GATEWAY_GAME.md) before adding
game logic. Use [the AI implementation brief](docs/AI_NEW_GAME_BRIEF.md) when
starting a game with a coding agent. For Gateway-hosted default artwork, see
[Game assets](docs/GAME_ASSETS.md). For authoritative gold, inventory, rewards,
and progression, read [Authoritative player progress](docs/AUTHORITATIVE_PROGRESS.md)
before implementing save or economy endpoints. For shared fantasy and
real-world-inspired character-name suggestions, see
[Shared name generation](docs/NAME_GENERATION.md). Every browser game should
also follow the [standard Gateway application bar](docs/APP_CHROME.md),
including its case-insensitive UUID validation and avatar-picker contract. The
working app bar in `web/gateway-app-bar.js` is already wired into the starter
UI; preserve it as you build the game.

The starter serves a validated example asset library at
`GET /.well-known/gateway-assets` in both standalone and Gateway modes. Replace
the placeholder in `asset_library.go`, keep those bytes available to standalone
rendering, and increment its independent library version whenever a selected
key or PNG changes. Gateway administrators can then use **Update Assets**.

## Start a new game

Clone this repository into the intended game repository, then replace every
starter identity consistently:

1. Change the Go module path in `go.mod` and imports.
2. Replace `example-game`, `Example Game`, and
   `com.handewith.example-game` throughout the repository.
3. Choose the internal container port and update `manifest.json`,
   `Dockerfile`, `compose.yaml`, and deployment documentation together.
4. Set `displayRole` and guest access to the game’s actual requirements.
5. Replace the placeholder lobby state with authoritative game rules while
   keeping identity, role, host, and lobby values server-derived.
6. Add game-rule, authorization, reconnect, and complete-game tests.

Use `rg -n "example-game|Example Game|com.handewith.example-game|8087"` to
confirm that no starter identity remains accidentally.

## Mandatory persistent data policy

Gateway provides a protected backend-only managed-save API for bounded
authoritative account progression. The starter includes an application-scoped
Go client in `gateway/managed_save.go`. Use it for gold, currency, inventory,
unlocks, reward receipts, and cheat-sensitive progress; see
[Authoritative player progress](docs/AUTHORITATIVE_PROGRESS.md).

Gateway Lobby owns all durable game data and stores it in its existing SQL database. This includes saved games, character progression, inventories, achievements, scores and future leaderboard records. Games own gameplay rules, not durable storage infrastructure.

- Use documented Gateway persistence APIs from the game backend. Inspect the current Gateway source and contract before implementation. Never assume an endpoint exists.
- Do not create a game-owned database, JSON save file, SQLite store, persistent Docker volume, or browser-local durable account save as a substitute. Do not connect directly to Gateway SQL or distribute its SQL credentials.
- Scope data by application slug and verified Gateway account subject, with server-enforced authorization. Never trust browser-supplied ownership or allow cross-game access. Guest gameplay state may be temporary in memory; account durability and purge behavior must follow Gateway account policy.
- Use versioned save payloads, bounded sizes, revision/conflict checks and idempotent writes where appropriate. Validate game results server-side before persisting authoritative progression.
- If a required persistence capability is missing, stop that integration work and request a Gateway change. Create a documented change request describing the use case, proposed API and data contract, authorization, SQL migration, retention/purge behavior, concurrency, and acceptance tests. Submit it to the Gateway repository or provide it to the maintainer for approval. Do not silently invent APIs, modify Gateway without approval, or ship a separate persistence fallback.
- Standalone development may use an in-memory test adapter only. It must not become a production persistence fallback. Report missing Gateway capabilities as deployment blockers.
- Keep registered identity independent of save availability and avatar metadata. Use the verified session's canonical `account:<uuid>` subject and player role; guests use signed `guest-profile:` (or legacy `guest:`) subjects. Never infer guest status from a missing key, failed save, or missing account chrome.
- Gateway mode requires both `GATEWAY_MANAGED_SAVE_BASE_URL` and `GATEWAY_MANAGED_SAVE_KEY` at startup; standalone requires neither. Use the shared `gateway.ConfigureManagedSaves` helper and provision the unique key through Gateway Admin → **Managed-save credentials**. A failed account load/write must show a save error and block unsaved durable changes, not create a guest or temporary account game.
- Test save/load across game container restarts, account and application isolation, guest restrictions, concurrent writes, and Gateway failure handling. A failed save must be reported as failed, not acknowledged as durable.

This policy supersedes any older game-owned persistence guidance.

## Local checks

```powershell
go mod tidy
gofmt -w .
go test ./...
go vet ./...
docker build -t gateway-game-starter .
```

### Standalone development

No Gateway or signing key is required for the default Compose workflow:

```powershell
docker compose up -d --build --wait
start http://localhost:8088/
```

Standalone mode redirects `/` to the game path. The first standalone player
becomes the local lobby host. Additional browsers
or private windows join the same local lobby as non-host players. Add
`?role=display` to the application URL to create a display session.

Standalone mode is an explicit authentication bypass. Its endpoint is not
registered unless `GAME_STANDALONE=true`. A direct non-container run also binds
to `127.0.0.1:8087` by default in this mode. Never enable standalone mode in an
Unraid, shared, or publicly routed deployment.

### Real Gateway development

Generate a development signing key pair:

```powershell
go run ./cmd/game-keygen
```

Give the private signing value only to a local Gateway instance. Copy
`.env.example` to `.env`, set `GAME_STANDALONE=false`, and place the public
signing value there. Then register the application in Gateway and, in its admin
page, select the application under **Managed-save credentials** and click
**Generate managed-save key**. Merge the generated slug/hash entry into the
Gateway container's existing `GATEWAY_MANAGED_SAVE_KEY_HASHES` JSON object
without removing other applications. Set the generated raw token as
`GATEWAY_MANAGED_SAVE_KEY` and the private backend-reachable Gateway address as
`GATEWAY_MANAGED_SAVE_BASE_URL` in the game's environment. Recreate Gateway
with the updated environment before launching the game.

The signing public key and managed-save credential are separate keys. Never
reuse a managed-save credential across applications. Now run:

```powershell
docker compose up -d --build --wait
curl.exe --fail http://localhost:8088/health/ready
```

In Gateway mode the application requires a real launch token and valid
managed-save configuration. The starter snapshot exposes `identityKind`,
`accountBootstrap`, and `saveMode` independently. Its `managed` mode means
only that a registered player is eligible for configured managed saves; the
placeholder does not store any game progress. Implement actual load, validation,
CAS writes and error handling before shipping gameplay. In both modes it is
intentionally served at `/apps/example-game/`, not `/`.

## Container publication

Normal pushes and pull requests run CI without publishing. The container
workflow publishes to `ghcr.io/<owner>/<repository>` only when a `v*` tag is
pushed or the workflow is run manually. Production Unraid deployments should
use the immutable `sha-<full-commit>` tag rather than `latest`.

## Security boundary

`GATEWAY_GAME_TOKEN_PRIVATE_KEY` belongs only to Gateway Lobby. A game receives
only `GATEWAY_GAME_TOKEN_PUBLIC_KEY`. Never commit either key, a real `.env`,
registry credentials, or player data. `GAME_STANDALONE` must remain `false` or
unset in every shared or production environment.


## Browser updates and cache busting

The container workflow injects the Git revision using `GAME_VERSION`. The
server fingerprints that revision plus embedded resources, so an updated
JavaScript dependency or stylesheet also changes the frontend build ID.

- `GET /api/apps/example-game/v1/version` returns
  `{"version":"<git revision>","build":"<resource fingerprint>"}` with
  `Cache-Control: no-store`. It needs no player session.
- The HTML shell is never cached. All its scripts/styles use
  `_build/<build>/...` paths, including relative module and CSS dependencies.
  Current build-specific assets are immutable; legacy unversioned assets
  revalidate. Requests for an obsolete build are not served new bytes.
- The browser checks at startup, every 60 seconds while visible, and on
  focus/resume. When a new build is detected, **Update now** navigates to
  the game's own HTML URL with a new build query parameter. No origin-wide
  cache clearing, service-worker changes, cookies or local storage deletion.
- The game menu displays the running Git revision. Updates must wait for
  pending gameplay actions, saves and animations. A container replacement
  invalidates memory-only game sessions: return to Gateway for a fresh
  launch token if necessary. Registered progress resumes from Gateway; guest
  and standalone progress may be lost.
- Keep Caddy forwarding the full application and API prefixes. Configure
  Cloudflare to honor the origin headers (do not cache HTML or APIs with a
  Cache Everything rule). If an earlier deployment is already cached, one
  initial hard refresh or app-specific Cloudflare purge may be required.

For diagnosis, compare the version endpoint through the published site with
the same endpoint on the game container's host port. If the direct response
still has the old Git revision, pull/recreate the Docker container; the
browser cannot update an old running image. If the direct response is newer
than the public response, investigate the proxy/CDN cache. For artwork served
by Gateway's asset registry, continue to increment the independent asset
library version and refresh its registration when artwork changes.

For local container builds, pass `--build-arg GAME_VERSION=<git SHA>` to
identify backend changes as well. The fingerprint also changes when
embedded frontend resources change even without a supplied Git SHA.
