# AI brief: build a game from this starter

Give an AI coding agent access to this repository and point it to this file.
Replace every value in angle brackets before implementation.

## Project request

```text
Game concept: <short description>
Slug: <lowercase-hyphenated-slug>
Application ID: <reverse-domain-style-id>
Display name: <human-facing name>
Initial version: 0.1.0
Internal container port: <unused container port>
Unraid host port: <unused host port>
Display-only role required: <yes/no>
Guest access required: <yes/no>
Persistent game data: <Gateway-owned fields, or none; managed-save configuration is required in Gateway mode>
```

## Mandatory reading order

Read these files completely before changing code:

1. [`BUILDING_A_GATEWAY_GAME.md`](BUILDING_A_GATEWAY_GAME.md)
2. [`GAME_INTEGRATION.md`](GAME_INTEGRATION.md)
3. [`AUTHORITATIVE_PROGRESS.md`](AUTHORITATIVE_PROGRESS.md)
4. [`GAME_ASSETS.md`](GAME_ASSETS.md)
5. [`APP_CHROME.md`](APP_CHROME.md)
6. [`../README.md`](../README.md)
7. [`../gateway/manifest.go`](../gateway/manifest.go)
8. [`../gateway/token.go`](../gateway/token.go)
9. [`../gateway/managed_save.go`](../gateway/managed_save.go)
10. [`../gateway/asset_library.go`](../gateway/asset_library.go)
11. [`../asset_library.go`](../asset_library.go)
12. [`../server.go`](../server.go)
13. [`../server_test.go`](../server_test.go)
14. [`../web/app.js`](../web/app.js)
15. [`../Dockerfile`](../Dockerfile)
16. [`../.github/workflows/ci.yml`](../.github/workflows/ci.yml)
17. [`../.github/workflows/container.yml`](../.github/workflows/container.yml)

Treat the Go contract implementation and its tests as authoritative when prose
is ambiguous. Report any conflict before implementing around it.

## Mandatory persistent data policy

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

## Required work

- Preserve the build-version/cache-busting contract in
  [Browser updates and cache busting](../README.md#browser-updates-and-cache-busting).
  Retain `gateway/web_version.go`, the HTML build placeholders, the
  versioned entry script and styles, and `web/version-monitor.js` with its
  uncached version endpoint. The Docker workflow must inject `GAME_VERSION`.
  Replace the starter's update guard with the game's actual action, save,
  authentication and animation-in-flight checks; never refresh while an
  action may still be committing. Keep updates scoped to the application.
  Do not clear shared origin storage or replay one-time Gateway launch tokens.
  Display the build revision in the settings/menu, and test updates and
  expired-session recovery before release.

- Replace all starter identity, module, route, port, cookie, and manifest values.
- Use [fullscreen gameplay by default](BUILDING_A_GATEWAY_GAME.md#6b-default-to-fullscreen-gameplay)
  unless the project specifies otherwise. Fill the viewport and request browser
  fullscreen directly from the local Start or Play gesture when supported.
  Keep play available in the full-viewport layout if the request fails.
- Use the existing tested `web/gateway-app-bar.js` component and stylesheet. Keep the left
  menu game-specific, show application name/status in the center, and use the
  optional app-chrome contract for the registered user and avatar on the right.
- Render an uploaded `avatarUrl` only after it loads, otherwise render the
  verified display-name initial. Ignore legacy symbolic avatar IDs. Restore
  the initial if an image fails. Preserve the shared `web/profile-pictures.js`
  summary decoder: the list uses integer `imageCount`, not an `images` array.
- Accept valid UUID hexadecimal characters case-insensitively and normalize
  app-chrome and profile-picture IDs before comparing them.
- Preserve full launch-token verification and bounded replay prevention.
- Preserve one-time launch exchange into a secure HTTP-only game cookie.
- Preserve standalone mode as an explicit, disabled-by-default development bypass.
- Preserve startup validation via `gateway.ConfigureManagedSaves`, verified
  account/guest classification and `identity.accountOwner()`. Generate
  deployment credentials using Gateway Admin's **Managed-save credentials**;
  document both environment settings and the Gateway hash-map entry. Do not
  generate a key in game startup, client JavaScript, or the manifest.
- Guests get the verified display-name initial, with no avatar chooser. Keep
  verified account identity separate from save status and optional account
  metadata. The starter's `managed` save mode is eligibility/configuration,
  not evidence that progress was committed.
- Replace placeholder state with authoritative, revisioned game state.
- Enforce player, display, and immutable-host authorization server-side.
- Reattach the same signed subject to the same seat on reconnect.
- Add capacity limits, TTL cleanup, readiness, and graceful shutdown.
- Add unit, HTTP, authorization, reconnect, and complete-game tests. Cover a
  registered account with missing/invalid configuration, failed save requests,
  account resume, guest and display restrictions, and standalone isolation.
- Use the backend-only Gateway managed-save client for authoritative gold,
  currency, inventory, rewards, unlocks, and progression. Derive the account
  UUID only from the verified server session and use durable operation receipts
  plus compare-and-swap revisions.
- If the game offers save reset, make it available after verified sign-in
  even when progress cannot load. Require exact Gateway username confirmation
  and reject stale writes using the original save generation. Follow
  [Recovering an unreadable save](AUTHORITATIVE_PROGRESS.md#recovering-an-unreadable-save).
- Keep the non-root container and intentional GHCR publication workflow.
- Document Caddy routing, Unraid parameters, manifest registration, and updates.
- Replace the starter asset placeholder with a committed/embedded standalone
  library and keep `GET /.well-known/gateway-assets` working without Gateway.
- Increment the asset library version when selected keys or PNG bytes change;
  test exact keys, base64 decoding, PNG validity, and wrong-method handling.
- Document the administrator **Update Assets** pull. Never push assets with an
  admin credential or place saves, gold, inventory, or player data in the
  well-known response.
- For public default PNG artwork, use the Gateway asset registry and the
  well-known versioned pull contract; retain manifest bundles as a deployment
  fallback. See [Game assets](GAME_ASSETS.md). Keep standalone development
  functional.

Do not put Gateway’s private signing key in the game, authorize with display
names, trust browser-selected identity or lobby values, connect directly to Gateway’s SQL
database, add another public origin, or commit credentials and player data.

Before handoff, run formatting, tests with the race detector, static analysis,
the production build, and the Docker build. Clearly identify deployment steps
that still require a human administrator.
