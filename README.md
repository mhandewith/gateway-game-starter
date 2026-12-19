# Gateway Game Starter

A cloneable Go starting point for games launched by Gateway Lobby. The starter
is intentionally a complete integration slice with no game rules: it verifies
a one-use Gateway launch token, exchanges it for an HTTP-only game cookie, and
returns a revisioned authoritative placeholder state.

## What is included

- Gateway-compatible manifest and route prefixes;
- Ed25519 launch-token validation with bounded replay prevention;
- secure production cookies and an explicit loopback development mode;
- player/display/host identity retained only in server-side sessions;
- bounded session and lobby state with expiry cleanup;
- embedded browser client, readiness endpoint, and graceful shutdown;
- non-root multi-stage container and local Compose configuration;
- contract, HTTP, security, and manifest tests;
- CI plus intentionally triggered GHCR publication.

Read [Building a Gateway game](docs/BUILDING_A_GATEWAY_GAME.md) before adding
game logic. Use [the AI implementation brief](docs/AI_NEW_GAME_BRIEF.md) when
starting a game with a coding agent.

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

## Local checks

```powershell
go mod tidy
gofmt -w .
go test ./...
go vet ./...
docker build -t gateway-game-starter .
```

Generate a development signing key pair:

```powershell
go run ./cmd/game-keygen
```

Give the private value only to a local Gateway instance. Copy `.env.example`
to `.env`, place the public value there, and run:

```powershell
docker compose up -d --build --wait
curl.exe --fail http://localhost:8088/health/ready
```

The application page requires a real launch token and is intentionally served
at `/apps/example-game/`, not `/`.

## Container publication

Normal pushes and pull requests run CI without publishing. The container
workflow publishes to `ghcr.io/<owner>/<repository>` only when a `v*` tag is
pushed or the workflow is run manually. Production Unraid deployments should
use the immutable `sha-<full-commit>` tag rather than `latest`.

## Security boundary

`GATEWAY_GAME_TOKEN_PRIVATE_KEY` belongs only to Gateway Lobby. A game receives
only `GATEWAY_GAME_TOKEN_PUBLIC_KEY`. Never commit either key, a real `.env`,
registry credentials, or player data.
