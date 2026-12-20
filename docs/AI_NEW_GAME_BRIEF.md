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
Persistence required: <none or game-owned database description>
```

## Mandatory reading order

Read these files completely before changing code:

1. [`BUILDING_A_GATEWAY_GAME.md`](BUILDING_A_GATEWAY_GAME.md)
2. [`GAME_INTEGRATION.md`](GAME_INTEGRATION.md)
3. [`GAME_ASSETS.md`](GAME_ASSETS.md)
4. [`../README.md`](../README.md)
5. [`../gateway/manifest.go`](../gateway/manifest.go)
6. [`../gateway/token.go`](../gateway/token.go)
7. [`../server.go`](../server.go)
8. [`../server_test.go`](../server_test.go)
9. [`../web/app.js`](../web/app.js)
10. [`../Dockerfile`](../Dockerfile)
11. [`../.github/workflows/ci.yml`](../.github/workflows/ci.yml)
12. [`../.github/workflows/container.yml`](../.github/workflows/container.yml)

Treat the Go contract implementation and its tests as authoritative when prose
is ambiguous. Report any conflict before implementing around it.

## Required work

- Replace all starter identity, module, route, port, cookie, and manifest values.
- Preserve full launch-token verification and bounded replay prevention.
- Preserve one-time launch exchange into a secure HTTP-only game cookie.
- Preserve standalone mode as an explicit, disabled-by-default development bypass.
- Replace placeholder state with authoritative, revisioned game state.
- Enforce player, display, and immutable-host authorization server-side.
- Reattach the same signed subject to the same seat on reconnect.
- Add capacity limits, TTL cleanup, readiness, and graceful shutdown.
- Add unit, HTTP, authorization, reconnect, and complete-game tests.
- Keep the non-root container and intentional GHCR publication workflow.
- Document Caddy routing, Unraid parameters, manifest registration, and updates.
- For public default PNG artwork, use the Gateway asset registry and versioned
  registration bundle when Gateway schema level 21 is available; see
  [Game assets](GAME_ASSETS.md). Keep standalone development functional.

Do not put Gateway’s private signing key in the game, authorize with display
names, trust browser-selected identity or lobby values, share Gateway’s SQL
database, add another public origin, or commit credentials and player data.

Before handoff, run formatting, tests with the race detector, static analysis,
the production build, and the Docker build. Clearly identify deployment steps
that still require a human administrator.
