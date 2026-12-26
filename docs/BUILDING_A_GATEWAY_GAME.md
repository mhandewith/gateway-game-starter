# Building a game for Gateway Lobby

This is the authoritative implementation guide for adding a new game to
Gateway Lobby. It is written to be usable by a developer or by an AI coding
agent with access to this repository.

Start here, then use this repository's [`server.go`](../server.go) as the
executable integration skeleton. It deliberately stops after secure launch and
authoritative placeholder state. Gateway Lobby's standalone Tic-Tac-Toe
service remains the feature-complete game reference.

## 1. Architecture and ownership

Gateway and each game are separate services, containers, and security
boundaries. They share one public browser origin through path-based reverse
proxying.

```text
Browser
  |
  | https://games.handewith.family
  v
Caddy
  |-- /apps/<slug>/*            -> game container
  |-- /api/apps/<slug>/v1/*     -> game container
  `-- everything else           -> Gateway container
```

Gateway owns:

- guest and account sessions;
- profiles and display names;
- shared, stateless name-generation profiles;
- the application catalog and access policy;
- lobby creation, QR invitations, membership, roles, ownership, and launch;
- signing short-lived game launch tokens;
- future party-mode roster, voting, and overall scoring.

The game owns:

- its rules and authoritative game state;
- its browser assets and game-specific API;
- its own secure browser session after launch-token exchange;
- reconnect behavior, revisioning, capacity, and cleanup;
- game-specific save schemas and validation; durable storage is owned by Gateway.

Do not rebuild Gateway lobby or QR behavior inside a game. Do not let browser
JSON choose a subject, lobby ID, role, host permission, or result.

Gateway also exposes a compiled-in name generator at
`/api/gateway/v1/names/generate`. Games can discover its available profiles at
`/api/gateway/v1/name-profiles`; see [Shared name generation](NAME_GENERATION.md)
for the request contract, browser example, deterministic seeds, and standalone
development behavior. Keep these calls in the Gateway namespace rather than
adding a duplicate generator to the game API.

## Mandatory persistent data policy

Gateway schema level 23 provides the protected backend-only API described in
[Authoritative player progress](AUTHORITATIVE_PROGRESS.md). The included
`gateway.ManagedSaveClient` implements its credential, validation,
bounded-response, revision, and error contract. Use it for authoritative gold,
inventory, rewards, unlocks, scores, and progression.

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

## 2. Choose the application identity

Choose these values before writing code:

| Value | Example | Rules |
|---|---|---|
| Slug | `tic-tac-toe` | Lowercase letters and digits, with single hyphens between components. Keep it at most 64 characters. It is permanent. |
| Application ID | `com.handewith.tic-tac-toe` | Lowercase dot- or hyphen-separated identifier with at least two components. |
| Display name | `Tic-Tac-Toe` | Human-facing, 1–128 bytes. |
| Version | `0.1.0` | Semantic version, optionally with a prerelease suffix. |
| Container port | `8087` | Internal listener; assign a distinct host port in Unraid. |
| Image name | `ghcr.io/mhandewith/<repository-or-package>` | Publish immutable `sha-<full-commit>` tags. |

The slug determines both public path prefixes:

```text
/apps/<slug>
/api/apps/<slug>/v1
```

Do not place the game at another browser origin. The current launch and cookie
design assumes the game and Gateway are reached through the same HTTPS host.

## 3. Create the manifest

Every new game needs a complete JSON manifest. Unknown or missing fields are
rejected. This is the current schema:

```json
{
  "schemaVersion": "1.0",
  "id": "com.handewith.example-game",
  "slug": "example-game",
  "displayName": "Example Game",
  "version": "0.1.0",
  "basePath": "/apps/example-game",
  "apiBasePath": "/api/apps/example-game/v1",
  "healthUrl": "http://example-game:8088/health/ready",
  "capabilities": {
    "lobby": true,
    "displayRole": true
  },
  "minimumGatewayContract": "1.0",
  "access": {
    "default": "public",
    "allowGuests": true
  }
}
```

Manifest rules enforced by [`gateway/manifest.go`](../gateway/manifest.go):

- `schemaVersion` must be `1.0`.
- `basePath` must be exactly `/apps/<slug>`.
- `apiBasePath` must be exactly `/api/apps/<slug>/v1`.
- `healthUrl` must be an absolute HTTP or HTTPS URL reachable from the
  deployment network. It is not the public Caddy URL.
- `minimumGatewayContract` must currently be `1.0`.
- `access.default` is `public`, `registered`, or `closed`.
- `allowGuests: true` is valid only with `default: "public"`.
- Both capability booleans are required. Set `displayRole` to `false` if the
  game has no non-playing shared display.

The manifest declares intent, but actual access is closed by default after
approval. An administrator must explicitly save the access policy. Public
guest access is the `guest:*` grant; registered-user access can use
`account:*`, exact usernames, groups, or privileges.

The current catalog supports a new application's initial manifest import. It
does not yet provide a general manifest-version update workflow for an already
registered slug. Do not assume that changing a manifest file automatically
updates the catalog. Gateway schema level 21 optionally supports asset-only
updates through a versioned registration bundle; see [Game assets](GAME_ASSETS.md)
for packaging and serving default artwork separately from the starter's base
manifest.

## 4. Implement the health endpoint

Provide:

```http
GET /health/ready
```

Return `200 OK` only when the game can accept launches. The reference service
returns a small `ready` text body. A game with a required Gateway persistence API or other required
dependency should include that dependency in readiness.

The game container should also:

- listen on `HTTP_ADDR` or an equivalently documented environment variable;
- use an HTTP server read-header timeout;
- handle `SIGTERM` with bounded graceful shutdown;
- run as a non-root user;
- expose only its application port;
- log configuration failures without printing secrets.

## 4a. Replace and expose the standalone asset library

The starter always serves `GET /.well-known/gateway-assets`, including in
standalone mode. Replace the placeholder in `asset_library.go` with the game's
committed or deterministically generated PNGs, while retaining those same
bytes for local rendering and network fallback. Increment the independent
library version whenever the Gateway-selected membership or bytes change.

Do not put saves, gold, inventory, account state, credentials, or mutable data
in this endpoint. It is immutable application metadata. Gateway discovers the
source from the approved `healthUrl` and an administrator explicitly clicks
**Update Assets**; the game never pushes assets and receives no administrator
credential. See [Game assets](GAME_ASSETS.md) for limits and tests.

### Standalone local development

The starter can run without Gateway when `GAME_STANDALONE=true`. In this mode
the browser obtains a generated local identity from a separate server endpoint
and then uses the same HTTP-only cookie and authoritative state path as a real
launch. This is useful while implementing game rules and browser behavior.

Standalone mode is an authentication bypass, not an alternate deployment
architecture. The endpoint must remain unregistered by default, direct local
runs should bind to loopback, and the flag must never be enabled on Unraid or
any shared or publicly routed instance. Production still requires the Gateway
public key and signed launch exchange described below.

## 5. Understand the signed launch token

Gateway launches only existing lobby members. The browser sends its selected
profile display name to Gateway. Gateway derives the application, lobby, role,
and immutable host status from server-side lobby state, then signs a one-use
token with Ed25519.

The token has three unpadded base64url components:

```text
base64url(header).base64url(payload).base64url(signature)
```

The signature covers the two encoded components plus the period between them.
The decoded header must be exactly:

```json
{"alg":"EdDSA","typ":"GLT"}
```

The payload fields are:

| Claim | Meaning |
|---|---|
| `iss` | Always `gatewaylobby`. |
| `sub` | Stable opaque Gateway identity. Registered users use their account principal; guests use the selected browser profile identity. Use this for player identity and local-data partitioning. |
| `displayName` | Human-facing label selected at launch. Render as text, never HTML. Do not authorize with it. |
| `host` | Optional on the wire. Present as `true` only for the immutable lobby owner; when absent, it means `false`. Use for host-only game actions such as rematch. |
| `aud` | Application slug. It must equal this game's slug. |
| `lobby` | Gateway lobby ID. This scopes the game instance. |
| `role` | `player` or `display`. |
| `assets` | Optional map of Gateway-selected asset kinds to UUIDs. When absent, no assets were selected. |
| `iat` | Unix issue time in seconds. |
| `exp` | Unix expiry time in seconds. |
| `jti` | Unique UUID token identifier used for replay prevention. |

Gateway omits optional claims when they have their zero value. In particular,
a non-host launch does not contain a `host` member; it does not contain
`"host": false`. A verifier must accept an absent `host` claim and interpret it
as `false`. If `host` is present, it must be a JSON boolean. Do not require an
exact payload field count. Validate the required claims, reject claims outside
the current allowed set, and validate each optional claim when present.

The production Gateway currently issues one-minute launch tokens. A verifier
must reject tokens with a lifetime above five minutes.

The Gateway-side launch exchange is:

```http
POST /api/gateway/v1/lobbies/<lobby-id>/launch
Content-Type: application/json

{"displayName":"Riley"}
```

Gateway authorizes the current Gateway cookie, verifies lobby membership, and
returns `201 Created`:

```json
{
  "application": "example-game",
  "lobbyId": "<opaque-lobby-id>",
  "role": "player",
  "token": "<signed-one-use-token>",
  "launchPath": "/apps/example-game/#token=<url-escaped-token>"
}
```

Ordinary game code does not call this endpoint itself. Gateway's browser shell
calls it and navigates to `launchPath`.

If the game is written in Go from this starter, use
[`gateway.GameTokenVerifier`](../gateway/token.go). For another
language or repository, reproduce all of its validation rules and add
cross-language fixtures before deployment. Do not merely decode the payload.

Required validation:

1. Reject tokens longer than 4096 bytes.
2. Require exactly three components and canonical unpadded base64url encoding.
3. Require the exact header above.
4. Verify the Ed25519 signature with `GATEWAY_GAME_TOKEN_PUBLIC_KEY`.
5. Reject unknown or trailing JSON fields. The current allowed set includes
   the optional `host` and `assets` claims described above; do not enforce an
   exact field count.
6. Require `iss == "gatewaylobby"`, a nonempty subject, the exact application
   audience, and a UUID `jti`.
7. Require a nonempty lobby and a role of `player` or `display` for a lobby
   launch.
8. Treat an absent `host` as `false`; if present, require a JSON boolean.
   Validate every `assets` entry when the optional map is present.
9. Reject expired tokens, an expiry at or before issue time, lifetimes above
   five minutes, or issue times more than 30 seconds in the future.
10. Consume each `jti` only once. Keep a bounded replay cache and remove entries
   after expiry.

Token integration tests must include payloads emitted by Gateway's actual
`GameTokenIssuer` (or checked-in fixtures produced by it) for both an owner and
a non-owner. A handcrafted map containing `"host": false` is not equivalent to
a real non-owner token, because Gateway omits that claim.

Generate the keypair once with:

```sh
go run ./cmd/game-keygen
```

Secrets and configuration:

- Gateway alone receives `GATEWAY_GAME_TOKEN_PRIVATE_KEY`.
- Each game receives only the matching `GATEWAY_GAME_TOKEN_PUBLIC_KEY`.
- Never put the private key in a game container, browser bundle, repository,
  Caddyfile, or manifest.

## 6. Exchange the launch token for a game session

The Gateway response contains a launch path like:

```text
/apps/example-game/#token=<signed-token>
```

The URL fragment is not sent in the HTTP request or proxy logs. Browser code
must read it and exchange it with the game API. The reference convention is:

```http
POST /api/apps/example-game/v1/session
Authorization: Bearer <signed-token>
```

After successful verification:

1. Find or create game state keyed by the signed `lobby` claim.
2. Reattach an existing signed `sub` to the same seat when reconnecting.
3. Store subject, lobby, role, display name, and host permission in a
   server-side session.
4. Issue a cryptographically random, opaque, HTTP-only cookie.
5. Return the caller's authoritative game snapshot.
6. Immediately remove the fragment from browser history with
   `history.replaceState`.

Production cookie requirements:

```text
Secure
HttpOnly
SameSite=Strict
Path=/
no Domain attribute
```

Use a unique `__Host-<game>` cookie name so multiple games do not collide. A
separate, non-prefixed cookie may be used for explicit loopback development
when HTTPS is unavailable. Never store the Gateway token or game session token
in local storage.

All authenticated game API responses should use `Cache-Control: no-store`.
Fingerprint static asset filenames or make HTML, JavaScript, and CSS revalidate
so a deployment cannot leave one player running an old client.

## 6a. Add the standard application bar

Every browser application should use the standard three-column bar: a
game-owned menu on the left, application name and meaningful current status in
the center, and the verified player identity on the right. In Gateway mode,
the right control uses `GET /api/gateway/v1/app-chrome` for optional account
presentation, the selected profile picture, stable navigation links, and the
profile-picture picker.

`avatarUrl` and `avatarId` represent different sources. An uploaded profile
picture supplies `avatarUrl`; the built-in Gateway choice supplies the symbolic
`avatarId` (`star`, `moon`, or `sun`). Prefer a successfully loaded URL, then a
locally rendered allowlisted built-in symbol, then the verified display-name
initial. Keep the fallback visible while the image loads and restore it on an
image error. See [Standard Gateway application bar](APP_CHROME.md) for the
required state transitions and test cases.

Account metadata is presentation-only. Never replace the display name,
subject, role, lobby, host permission, or authorization established by the
verified game session. Guests use the uppercase first character of their
verified display name; there is no guest avatar selection. Guests and
standalone sessions do not call account-only avatar endpoints. Missing profile
metadata or a failed managed-save request must not turn an account into a guest.

Gateway emits lowercase UUIDs, but UUID hexadecimal text is case-insensitive.
Clients must accept valid lowercase, uppercase, and mixed-case UUIDs and
normalize accepted values before storage and equality checks. Reject malformed
UUIDs, not valid identifiers with different letter casing. See [Standard
Gateway application bar](APP_CHROME.md) for the complete bootstrap, picker,
logout, failure, security, accessibility, and test contract.

## 6b. Default to fullscreen gameplay

Unless the project specifies a different presentation, make active gameplay
fill the available viewport in portrait and landscape. Use
`width=device-width, initial-scale=1, viewport-fit=cover`, size the game shell
with `100dvh` and a `100vh` fallback, and use safe-area insets for menus, HUD,
and touch controls. Keep the play surface free of page scrolling while allowing
menus and dialogs to scroll when needed.

Request browser fullscreen on the game shell that contains the play surface and
its controls, or on the document root. Call `requestFullscreen()` directly from
the player's local Start or Play click or tap, before awaiting a network request.
For players whose match starts remotely, provide a Fullscreen control they can
activate locally. Provide a menu control to enter and exit fullscreen. If the API
is unavailable or the request is refused, continue in the full-viewport layout.

Resize the play surface on viewport and fullscreen changes, including phone
rotation. Preserve the active session, game state, and input mapping. Verify
Start, exit, and rotation on Android Chrome, and check that play still works
when fullscreen is unavailable or refused.

## 7. Implement authoritative multiplayer behavior

The browser is a view and input device. The server decides whether every move
is legal and computes every result.

The reference game demonstrates the baseline expected of multiplayer games:

- state is keyed by signed lobby ID;
- subjects, not display names, identify players;
- the same subject reconnects to the same seat;
- display sessions may observe but cannot call player mutations;
- host-only mutations verify the signed host permission server-side;
- each accepted state change increments a monotonically increasing revision;
- clients obtain a complete snapshot initially and after gaps;
- invalid, duplicate, out-of-turn, or completed-game actions fail safely;
- winner and draw results are computed on the server;
- names are inserted with text APIs such as `textContent`, not `innerHTML`;
- in-memory games and sessions have explicit maximum counts and TTL cleanup;
- persistent games use Gateway-owned persistence APIs and Gateway-managed migrations.

- browsers submit commands, never authoritative balances or complete saves;
- gold, inventory, rewards, unlocks, and cheat-sensitive progression use the
  backend-only managed-save API with durable operation receipts and CAS.

Derive a protected-save owner only with `gateway.AccountIDFromSubject` from
the verified identity retained in the game session. Guests and displays cannot
mutate protected progress. See
[Authoritative player progress](AUTHORITATIVE_PROGRESS.md) for initialization,
safe reward/purchase algorithms, conflict reconciliation, and required tests.
Polling is acceptable for a small reference game. A game may own its own
WebSocket endpoint, but Caddy must route it under the game's API prefix and the
same authentication and authoritative-state rules still apply.

For a round-based game, the current reference pattern is:

- show the named winner or draw to everyone;
- expose rematch capability only to the signed lobby host;
- keep the same subjects and seats for a rematch;
- reset shared server state and increment the revision;
- let other clients observe the reset through normal synchronization.

Future party mode belongs to Gateway, not to individual game containers. A
game should eventually report an authoritative result and return players to
Gateway's timed voting flow. Do not build independent party voting or
cross-game scoring into a new game.

## 8. Required public and internal routes

At minimum, implement these routes or equivalent game-specific endpoints under
the same prefixes:

| Route | Purpose |
|---|---|
| `GET /health/ready` | Internal container readiness. |
| `GET /apps/<slug>/` | Browser entry point and static assets. |
| `POST /api/apps/<slug>/v1/session` | One-use Gateway-token exchange. |
| `GET /api/apps/<slug>/v1/state` | Recommended complete authoritative snapshot. |

All game APIs must remain under `/api/apps/<slug>/v1`. Do not add game APIs to
Gateway's `/api/gateway/v1` namespace.

## 9. Container and Unraid deployment

Create a multi-stage Dockerfile that:

- uses pinned base-image versions;
- downloads dependencies before copying frequently changing source where
  practical;
- compiles a production artifact;
- copies only runtime files into the final image;
- runs as a dedicated non-root user;
- declares the internal application port;
- contains no credentials.

In Unraid **Docker → Add Container**, the game normally needs:

- the private GHCR image with an immutable `sha-<full-commit>` tag;
- bridge networking;
- one host-port to container-port mapping;
- `HTTP_ADDR=:<container-port>`;
- `GATEWAY_GAME_TOKEN_PUBLIC_KEY=<matching public key>`;
- game-specific capacity, TTL, cookie, and dependency variables;
- no Gateway database URL and no Gateway private signing key.
- `GATEWAY_MANAGED_SAVE_BASE_URL=<private backend-reachable Gateway URL>` (required
  in Gateway mode);
- `GATEWAY_MANAGED_SAVE_KEY=<application-specific raw token>` as a required secret.

After registering the application, use Gateway Admin → **Managed-save
credentials** to generate the raw key and hash entry. Merge that entry into
Gateway's existing `GATEWAY_MANAGED_SAVE_KEY_HASHES` map, preserving the other
applications. Set the raw token only on the game container; recreate both
containers with the updated environment. See [Authoritative player
progress](AUTHORITATIVE_PROGRESS.md#backend-configuration).

Keep the public-key value synchronized with Gateway. A key rotation must deploy
compatible verification keys to games before Gateway begins signing only with
the new private key.

## 10. Add Caddy routing

Add a matcher before Gateway's fallback handler:

```caddyfile
@example_game path /apps/example-game/* /api/apps/example-game/v1/*
handle @example_game {
    reverse_proxy {$EXAMPLE_GAME_UPSTREAM}
}
```

Add `EXAMPLE_GAME_UPSTREAM` to the Caddy container, for example
`192.168.86.127:8092`. This is the game's Unraid host port, not its container
port unless both happen to match.

Validate and reload Caddy:

```sh
docker exec caddy-gateway caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
docker exec caddy-gateway caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile
```

Test the private Caddy port and public origin. Do not cache `/api/*`, launch
responses, or authenticated state. WebSocket upgrades are handled by Caddy's
`reverse_proxy`.

## 11. Register the game in Gateway

Deployment and catalog registration are separate operations. The game can be
healthy but invisible until registration is complete.

In Gateway's administrator UI:

1. Paste the complete manifest JSON and select **Import for review**.
2. Enter the exact slug in **Review pending manifest** and approve it.
3. Activate the resulting draft application.
4. Open **Access** for the application.
5. Add the intended grants and select **Confirm and save policy**. For the
   public guest model used by Tic-Tac-Toe, add `guest:*`.
6. Confirm that the application shows `available` and the expected public
   status.

This uses existing Gateway catalog tables. Adding a game does not require a
Gateway SQL schema migration. A game that needs persistence uses Gateway-owned storage; missing capabilities require an approved Gateway change.

## 12. CI and image publication

A game repository should run, at minimum:

- formatter checks;
- static analysis or linting;
- unit tests for game rules;
- token validation tests, including wrong audience, expiry, tampering, and
  replay;
- HTTP tests for role and host authorization;
- reconnect and authoritative-snapshot tests;
- an end-to-end test from Gateway lobby launch through gameplay;
- a production Docker build;
- dependency and vulnerability checks.

The starter's [`container.yml`](../.github/workflows/container.yml) publishes
release tags and immutable full-commit SHA tags only after an intentional tag
push or manual run. Production Unraid deployments should use the immutable
tag. A game may add publication from `main` after that policy is deliberate.

## 13. Definition of done

A new game is ready for a first deployment only when all of these are true:

- [ ] The manifest passes `gateway.ParseManifest` or an equivalent fixture.
- [ ] The container runs as non-root and has a working readiness endpoint.
- [ ] The private signing key exists only in Gateway; the game has the public
      key.
- [ ] Launch tokens are fully verified and one-use.
- [ ] The browser exchanges the fragment token for an HTTP-only game cookie
      and removes the fragment.
- [ ] The standard application bar preserves verified identity, renders the
      selected uploaded or built-in Gateway avatar for durable accounts,
      falls back cleanly while images load or fail, and keeps its menu
      application-specific.
- [ ] App-chrome and profile-picture UUID validation accepts valid hexadecimal
      letter casing and normalizes IDs before comparisons.
- [ ] Unless the project specifies otherwise, gameplay fills the viewport,
      the local Start or Play gesture requests supported fullscreen, and play
      continues through rotation, fullscreen exit, and unsupported fullscreen.
- [ ] Server-side sessions retain signed subject, lobby, role, display name,
      and host permission.
- [ ] Player, display, and host permissions are enforced by the server.
- [ ] Game state and results are authoritative and revisioned.
- [ ] Reconnect returns the same seat and current state.
- [ ] Capacity and cleanup are bounded.
- [ ] Static assets cannot remain stale across deployments.
- [ ] The embedded standalone asset library and
      `/.well-known/gateway-assets` contain the same selected PNG bytes.
- [ ] Asset-library membership or byte changes increment the library version,
      and the Gateway administrator's **Update Assets** action is verified.
- [ ] Both public path prefixes are routed through Caddy.
- [ ] The image is published with an immutable tag and installed in Unraid.
- [ ] The manifest is imported, approved, activated, and given an explicit
      access policy.
- [ ] Gateway Admin generated a unique managed-save credential; the per-game
      Gateway hash and game backend raw key are configured, with no other
      application's entries removed. Missing or invalid configuration blocks
      Gateway-mode startup.
- [ ] Registered accounts stay registered on load/write failure; the game shows
      a save error rather than guest progress. True guests use the verified
      display-name initial and cannot mutate protected saves.
- [ ] Authoritative gold, inventory, rewards, scores, unlocks, and progression
      are computed by the backend and stored through protected managed saves.
- [ ] Durable mutations use CAS and idempotent operation receipts; guests,
      displays, and browser-supplied owners or balances cannot mutate them.
- [ ] Where save reset is offered, an unreadable save can be deleted after
      username confirmation and old battles cannot write into the new generation.
      See [Recovering an unreadable save](AUTHORITATIVE_PROGRESS.md#recovering-an-unreadable-save).
- [ ] Required durable data is stored through Gateway persistence APIs; no separate production store exists.
- [ ] Tests cover the complete Gateway-to-game launch and at least one game
      completion.

## 14. Source-of-truth files

When documentation and assumptions disagree, inspect and test these files:

- Manifest parser: [`gateway/manifest.go`](../gateway/manifest.go)
- Launch-token contract: [`gateway/token.go`](../gateway/token.go)
- Asset pull contract: [`gateway/asset_library.go`](../gateway/asset_library.go)
- Game asset selection: [`asset_library.go`](../asset_library.go)
- Gateway lobby launch: [`internal/lobby/http.go`](https://github.com/mhandewith/gatewaylobby/blob/main/internal/lobby/http.go)
- Starter service: [`server.go`](../server.go)
- Starter browser: [`web`](../web)
- Starter HTTP/contract proof: [`server_test.go`](../server_test.go)
- Starter Dockerfile: [`Dockerfile`](../Dockerfile)
- CI workflow: [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)
- Image workflow: [`.github/workflows/container.yml`](../.github/workflows/container.yml)
- Gateway source and feature-complete reference: [mhandewith/gatewaylobby](https://github.com/mhandewith/gatewaylobby)
