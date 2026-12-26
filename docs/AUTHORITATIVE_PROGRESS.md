# Authoritative player progress

Use Gateway's server-managed save API for gold, currency, inventory, character
progression, unlocks, achievements, reward claims, cheat-sensitive scores, and
other durable state controlled by the game backend. Gateway schema level 23 or
newer is required.

Gateway owns durable SQL storage and compare-and-swap revisions. The game
backend remains authoritative for gameplay rules, commands, reward
calculation, idempotency, schema migration, and deciding the complete next
snapshot. The browser is only a view and input device.

## Non-negotiable authority boundary

- Derive the player from the verified launch-token subject retained in the
  server-side game session. `gateway.AccountIDFromSubject` accepts only a
  hyphenated `account:<uuid>` subject. Accept valid uppercase, lowercase and
  mixed-case UUID text (Gateway can return SQL Server UUIDs with uppercase
  hexadecimal digits), normalize the verified UUID to lowercase, and reject
  malformed or zero UUIDs. Do not alter the token before signature verification.
- Never accept an account UUID, save owner, gold balance, inventory, reward
  amount, score, or complete next save from browser JSON.
- Browser requests contain commands such as `claimBattleReward` or
  `buyItem`, plus the minimum command parameters. The backend verifies the
  authenticated session, role, current game state, prices, prerequisites, and
  command-specific operation ID before computing the mutation.
- Display sessions and guests cannot mutate protected account progress. Guest
  play may use bounded server memory, but must be labeled non-durable.
- Report success only after Gateway acknowledges the protected write. Never
  update the browser optimistically as if a failed write were durable.
- Do not use the browser-writable `/game-saves/` API for authoritative gold,
  inventory, rewards, purchases, scores, or progression.
- Do not add a game database, SQLite file, JSON save file, browser local
  storage, persistent game-container volume, or direct Gateway SQL connection.

A compromised browser must be unable to grant itself value by changing a
request body. A compromised game backend or leaked managed-save key can access
protected saves for that application, so protect and rotate that key.

## Backend configuration

Generate a different random 32-byte hexadecimal credential for every game.
In the authenticated Gateway admin page, select the registered application
under **Managed-save credentials** and click **Generate managed-save key**.
Copy the raw 64-character token into the game backend's
`GATEWAY_MANAGED_SAVE_KEY`; merge the displayed application slug/hash entry
into Gateway's existing `GATEWAY_MANAGED_SAVE_KEY_HASHES` JSON object. Preserve
every unrelated application's entry. Generation is browser-local: it does not
activate, persist, or rotate credentials. Apply the configuration to both
containers. This key is separate from the Gateway launch-token signing keys.

Alternatively, generate the token and hash privately from a shell. Give
Gateway the SHA-256 digest of the token's ASCII text:

```sh
key=$(openssl rand -hex 32)
printf '%s' "$key" | sha256sum
```

Gateway configuration:

```text
GATEWAY_MANAGED_SAVE_KEY_HASHES={"example-game":"<sha256-hex-digest>"}
```

Game backend configuration:

```text
GATEWAY_MANAGED_SAVE_BASE_URL=http://gatewaylobby:8086
GATEWAY_MANAGED_SAVE_KEY=<raw-64-character-token>
```

Use a trusted private container network or HTTPS. Prefer blocking the managed
save path at the public edge. Never place the raw key in a manifest, browser
bundle, URL, log, error message, repository, or client-visible response. The
manifest does not provision this credential.

The starter enforces this deployment contract through
`gateway.ConfigureManagedSaves` and rejects missing or invalid settings in
Gateway mode, including a service built without a managed-save client.
Standalone mode requires both settings to be empty; use an in-memory test
adapter only.

## Registered identity and save failures

Derive account eligibility only from the verified game session and player role.
The starter's `identity.accountOwner()` checks both and rejects guests,
standalone sessions and displays. A malformed account subject is rejected at
launch, not treated as a guest. The `identityKind` and `accountBootstrap`
snapshot fields describe verified identity independently from `saveMode`.
The starter's `managed` mode means configured eligibility, not a successful
save. Implement game-specific authoritative load/write endpoints and status.

Never use a failed managed-save request or missing app-chrome/avatars to change
an account into a guest. Only an authoritative slot-not-found response permits
creating a new save. On forbidden credentials, timeouts, incompatible data or
other load errors, retain the registered identity, show a clear error and
prevent unsaved account progression. On failed writes, never acknowledge
progress as saved; preserve the prior committed state and allow safe retry.

## HTTP contract

The included client calls:

```text
GET /api/gateway/v1/managed-game-saves/<application>/<account-uuid>/<slot>
PUT /api/gateway/v1/managed-game-saves/<application>/<account-uuid>/<slot>
Authorization: Bearer <application-specific-backend-key>
```

The application is fixed when the client is constructed. The UUID comes only
from the verified account subject. Application and slot names are lowercase
letters/digits separated by single hyphens, up to 64 characters.

Create a missing slot without `expectedRevision`:

```json
{
  "formatVersion": 1,
  "data": {
    "gold": 0,
    "inventory": [],
    "unlocks": [],
    "claimedOperations": []
  }
}
```

Gateway returns the stored snapshot and metadata:

```json
{
  "application": "example-game",
  "slot": "progress",
  "formatVersion": 1,
  "revision": 1,
  "data": {
    "gold": 0,
    "inventory": [],
    "unlocks": [],
    "claimedOperations": []
  },
  "createdAt": "2030-01-02T03:04:05Z",
  "updatedAt": "2030-01-02T03:04:05Z"
}
```

Every update sends the complete next snapshot with the last observed revision:

```json
{
  "formatVersion": 1,
  "expectedRevision": 1,
  "data": {
    "gold": 100,
    "inventory": ["starter-sword"],
    "unlocks": [],
    "claimedOperations": ["battle:01JEXAMPLE"]
  }
}
```

The game owns `formatVersion` and must explicitly migrate recognized older
formats. Unknown newer formats are a hard compatibility error, never an empty
save. Gateway permits 32 protected slots per account/application and 256 KiB
of JSON per slot. Keep snapshots and receipt histories bounded.

## Recovering an unreadable save

Gateway schema level 25 adds a backend-only reset for all managed slots in one account/application scope. Deploy Gateway with migration 0025 before enabling this feature. Wire the menu after the game verifies the registered player session, before loading progress, and keep it available on the load-error screen.

Use the same private application credential as managed slot requests:

```text
GET    /api/gateway/v1/managed-game-saves/<application>/<account-uuid>
DELETE /api/gateway/v1/managed-game-saves/<application>/<account-uuid>
```

The account GET returns the trusted `username` and current `generation` without reading save data. Derive the account UUID from the verified game session and the application from backend configuration. Require a registered player, enforce the game's same-origin mutation checks, and keep the credential on the backend.

Warn that the action permanently deletes the player's server-side saves for this game and that the player cannot recover them. Require the exact Gateway username. Send DELETE as JSON with `username` (the typed confirmation) and `resetToken` (a unique token for that action, 16–128 ASCII letters, digits, underscores, or hyphens). Gateway verifies the username and deletes by storage key, so a broken payload can still be removed. Success returns `generation` and `deletedSlots`. Reuse the same token if the response is lost. A replay returns `alreadyReset: true` and leaves newer saves intact. Show success after Gateway confirms the reset. Clear stale client state and let the player explicitly start fresh.

An omitted generation in a slot response means zero. After reset, every managed PUT, including creation, must send `expectedGeneration` alongside the usual revision rules. Bind the generation to the original profile state, battle, or action. On HTTP 409 with `generation_conflict`, discard the stale operation and reload. Reusing it with the new generation would restore stale progress. When starting fresh with no slot, read the current generation from the account GET and use it when creating the slot.

The starter's included client illustrates the slot API. Games adding reset must extend the client to handle the account endpoints and generation fields before enabling the menu. Test recovery with an unreadable save, wrong-username rejection, stale battle and tab writes, retry after a lost response, and account/application isolation.

## Go client

The starter includes `gateway.ManagedSaveClient`:

```go
accountID, ok := session.accountOwner()
if !ok {
    // Guest, display, standalone, or malformed subject: reject the request.
    return
}

save, err := s.managedSaves.Load(ctx, accountID, "progress")
if errors.Is(err, gateway.ErrManagedSaveNotFound) {
    // Initialize a new bounded progress snapshot and create it with nil revision.
}

nextJSON, err := json.Marshal(nextProgress)
saved, err := s.managedSaves.Store(
    ctx, accountID, "progress", progressFormatVersion, nextJSON, &save.Revision,
)
```

The client exposes distinct errors for invalid input, forbidden credentials,
missing slots, revision conflict, quota, rate limiting, and unavailability.
Do not send the credential or Gateway error body to the browser.

## Safe gold, reward, and inventory mutations

Use this server-side sequence:

1. Authenticate the opaque game cookie and retrieve the server-side identity.
2. Require `player`; reject displays and guests for durable mutations.
3. Derive the account UUID with `gateway.AccountIDFromSubject`.
4. Validate the command against authoritative match/campaign state.
5. Load the protected progress slot. Treat only `ErrManagedSaveNotFound` as a
   new account; forbidden, unavailable, and unknown-format errors are failures.
6. Check the command's unique operation ID in the durable receipt collection.
   If already present, return the previously committed result without paying
   again.
7. Compute the complete next snapshot on the backend. Use checked arithmetic,
   enforce nonnegative balances, inventory limits, prices, prerequisites, and
   reward caps.
8. Record the operation receipt and resulting progress in the same snapshot.
9. Store with `expectedRevision` from the load.
10. On conflict, reload and reevaluate the command. On an ambiguous network
    failure, reload and check the operation receipt before retrying.
11. Return success only from the committed Gateway response.

Never remove `expectedRevision` to force an update. Nil means create-only, not
last-write-wins. An in-process mutex is insufficient across replicas and
restarts. If a transaction must atomically span multiple accounts or slots,
request a Gateway capability rather than approximating it.

Receipts are part of the security design. If old receipts must be pruned, use
an expiry or sequence policy that cannot make an old externally supplied
operation ID payable again. Prefer backend-generated, unpredictable IDs bound
to an authoritative event.

## Browser-writable saves

Gateway also has an account-cookie API at:

```text
GET|PUT /api/gateway/v1/game-saves/<application>/<slot>
```

It is appropriate only for player-controlled preferences or imports where
tampering has no security or economy consequence. It is a separate table and
cannot read or modify server-managed saves. Never promote browser-writable
currency or inventory into authoritative state merely because it is stored by
Gateway.

## Required tests

Test at least:

- uppercase, lowercase and mixed-case account UUIDs resolve to one protected
  save owner and one game-session identity;
- account subjects succeed while guest/display/standalone identities cannot
  mutate durable progress;
- missing, partial, invalid managed-save configuration fails Gateway startup,
  and standalone rejects managed-save keys;
- malformed signed account subjects are rejected, and registered identity
  remains registered on save failures or unavailable account metadata;
- browser-supplied owner IDs, balances, prices, rewards, and next snapshots are
  ignored or rejected;
- duplicate reward and purchase operation IDs do not pay twice;
- stale revisions reload and reevaluate rather than overwrite;
- ambiguous write failures reconcile by durable receipt;
- checked arithmetic, insufficient funds, capacity, and prerequisite failures;
- save-format migrations and unknown future formats;
- Gateway 403, 404, 409, 422, 429, timeout, invalid response, and 503 behavior;
- save/load across game-container restarts;
- application and account isolation;
- the managed-save key never appears in logs, snapshots, HTML, JavaScript, or
  API responses.

Before production, test against a Gateway with schema level 23 or newer and
the application-specific key digest configured. The game container must never
run Gateway migrations.
