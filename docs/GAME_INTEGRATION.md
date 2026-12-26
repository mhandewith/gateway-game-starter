# Game integration contract

For the complete build, security, deployment, registration, and testing guide,
read [Building a game for Gateway Lobby](BUILDING_A_GATEWAY_GAME.md). To start
a separate AI coding chat, use [AI brief: implement a new Gateway Lobby
game](AI_NEW_GAME_BRIEF.md).

This repository is the minimal integration implementation for
Gateway-integrated games. It proves secure launch and session establishment
without imposing game rules. Gateway Lobby's Tic-Tac-Toe remains the
feature-complete multiplayer reference.

For local development without Gateway, the starter also has an explicit
standalone mode. That mode creates local server-side identities through a
separate endpoint which is not registered unless `GAME_STANDALONE=true`.
Standalone mode is never valid for shared or production deployment.

## Gateway responsibilities

Gateway owns identity, lobby membership, and launch authorization. A game must
not accept a lobby ID, player role, or player identity directly from browser
JSON. The browser asks Gateway to launch a lobby member and supplies the
selected profile display name. Gateway validates the request and places these
claims in a short-lived, audience-scoped, one-use signed token:

- stable Gateway subject;
- selected display name;
- whether the member is the immutable lobby host;
- application audience;
- lobby ID;
- `player` or `display` role;
- issue, expiry, and unique token identifiers.

The `host` claim is optional on the wire: Gateway emits `"host": true` for the
immutable lobby owner and omits the claim for everyone else. Games must treat
an absent `host` as `false`, while rejecting a present non-boolean value. They
must not require an exact launch-token payload field count. The optional
`assets` claim is likewise omitted when no Gateway assets were selected.

The game verifies and consumes that token, then exchanges it for its own
secure, HTTP-only session cookie. The launch token is carried in a URL fragment
and removed from browser history immediately after exchange.

Display names are labels, not authorization identifiers. Games must authorize
with the signed subject, lobby, and role and must render display names as plain
text. The current contract limits display names to 40 bytes.

## Game responsibilities

The game owns its authoritative rules and round state. The reference game
demonstrates these baseline behaviors:

- reconnecting the same subject returns the same player seat;
- player and display roles have different permissions;
- every state response has a monotonically increasing revision;
- clients poll for a newer authoritative snapshot and never decide results
  locally;
- completed rounds identify the winning mark and its display name;
- only the signed lobby host may start the next round;
- starting a new round updates shared server state so every connected client
  converges on the same board;
- invalid, out-of-turn, duplicate-reset, and unauthorized actions are rejected
  by the server;
- health, capacity, session expiry, and idle-game cleanup are explicit.

Games may use WebSockets or another transport later, but the same authority,
identity, revision, reconnect, role, and round-transition rules still apply.

## Mandatory persistent data policy

For current protected endpoints, credentials, compare-and-swap semantics,
authoritative gold/inventory examples, and failure handling, read
[Authoritative player progress](AUTHORITATIVE_PROGRESS.md). The game backend
computes every mutation; Gateway supplies protected storage, not game rules.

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

## Application asset discovery

The game serves its immutable default PNG selection at
`GET /.well-known/gateway-assets` from the same internal authority as its
health endpoint. Gateway administrators explicitly pull this versioned
baseline with **Update Assets**. The response is available in standalone mode,
contains no credentials or player state, and is built from the same local
bytes used for standalone rendering. Gateway overrides remain authoritative
over the copied baseline. See [Game assets](GAME_ASSETS.md).

## Reference round API

Tic-Tac-Toe exposes its game-owned endpoints beneath
`/api/apps/tic-tac-toe/v1`:

- `POST /session` exchanges a Gateway launch token for a game session;
- `GET /state` returns the authoritative board, player names, roles, result,
  and revision;
- `POST /moves` attempts one move;
- `POST /new-game` starts another round after a win or draw.

`POST /new-game` preserves lobby membership and X/O seats, clears the board
and winner, restores X's turn, and increments the revision. It returns `403`
for non-host players and display sessions, and `409` while a round is still
active.

Future party mode remains a Gateway responsibility and does not require a
separate service. Gateway will retain the party roster and overall score,
display a countdown ballot after each result, show live vote totals and which
players have voted, close early when everyone votes, and randomly choose among
tied leaders. If nobody votes, it will randomly choose an eligible game. A
game will report its authoritative result and return players to that Gateway
flow; it will not implement voting or party scoring itself.
