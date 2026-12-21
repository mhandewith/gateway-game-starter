# Game-owned default artwork

Gateway schema level 21 adds an application asset registry, independent of
account-owned cloud objects and lobby asset selection. See the Gateway
repository for the platform-side object contract.
Schema level 24 separates game-shipped baselines from Gateway-published
overrides.
Games should use these assets for default sprites, icons and other small PNG
images; keep JavaScript, CSS and other game code in the game deployment.

## Read artwork

`GET /api/gateway/v1/applications/<slug>/assets/<key>`

The URL is stable across game updates. No cookie or launch token is needed.
The same public catalog rule applies: the application must be available,
unavailable or in maintenance and have a `guest:*` access policy. Draft,
retired, private, unknown applications and missing keys return 404.
An account cookie does not bypass this rule.

Responses contain `Content-Type: image/png`, `Content-Length`,
`X-Content-Type-Options: nosniff`, a quoted SHA-256 hex ETag, and
`Cache-Control: public, max-age=300`. HEAD is supported. Conditional GET
returns 304 for a matching ETag. Changes or access revocation may take up to
five minutes to reach an existing public cache; do not store secrets here.

For a game created from this starter:

```js
const sprite = key => "/api/gateway/v1/applications/example-game/assets/" + key;
const assetURLs = {
  player: sprite("player"),
  enemy: sprite("enemy")
};
```

## Let Gateway pull the running game's library (recommended)

This starter registers `GET /.well-known/gateway-assets` on the same internal
server as `/health/ready`. Gateway discovers its scheme and authority from the
approved manifest `healthUrl`; the browser cannot provide a fetch URL.

The starter's `asset_library.go` constructs a validated immutable library at
startup and `gateway/asset_library.go` precomputes this response:

```json
{
  "schemaVersion": 1,
  "application": "example-game",
  "assetBundle": {
    "version": 1,
    "images": {
      "player": "<base64 raw PNG bytes>"
    }
  }
}
```

Replace the one-pixel placeholder with the game's committed or generated local
PNG library. Keep the same bytes available to standalone rendering and as the
browser's Gateway-network-error fallback. `NewAssetLibrary` validates the slug,
version, key format, count, decoded PNG size, dimensions, and complete PNG
contents. The handler encodes once during startup, requires GET, and needs no
Gateway, database, cookie, launch token, or administrator credential.

In Gateway Administration → Applications, choose **Update Assets**. Gateway
requests the fixed well-known path from the application's internal address,
copies the returned baseline, and preserves any editor-published overrides.
Same version and content is an idempotent success. Increment the version when
selected membership or any selected PNG bytes change; stale versions and a
changed library under a reused version are rejected.

The selected Gateway bundle supports at most 16 images of 256 KiB each. A game
may retain a larger standalone library and expose only the stable keys Gateway
needs. The entire response must remain below 6 MiB.

Operator check from the deployment network:

```sh
curl -sS http://example-game:8087/.well-known/gateway-assets
```

The administrative action calls:

```http
POST /api/gateway/v1/admin/applications/example-game/assets/update
```

Only an administrator or account with `applications.manage` can invoke it;
games never call that endpoint themselves. Successful pulls are audited.

## Include assets when importing a manifest

Add the optional `assetBundle` property to a complete, otherwise valid game
manifest (schema 1.0). The image values are **base64 PNG bytes**, not URLs
or data URIs. Gateway never fetches a URL from a manifest. No game service
needs Gateway database credentials or administrator credentials.

```json
{
  "assetBundle": {
    "version": 1,
    "images": {
      "player": "<base64 PNG bytes>",
      "enemy": "<base64 PNG bytes>"
    }
  }
}
```

Example PowerShell from the game repository (adjust image and manifest paths):

```powershell
$manifest = Get-Content .\manifest.json -Raw | ConvertFrom-Json
$images = @{}
foreach ($key in @("player", "enemy")) {
    $path = (Resolve-Path ".\assets\$key.png").Path
    $images[$key] = [Convert]::ToBase64String([IO.File]::ReadAllBytes($path))
}
$manifest | Add-Member -Force -NotePropertyName assetBundle -NotePropertyValue @{
    version = 1
    images = $images
}
$json = $manifest | ConvertTo-Json -Depth 10
[IO.File]::WriteAllText((Join-Path (Get-Location) "manifest-with-assets.json"), $json, [Text.UTF8Encoding]::new($false))
```

Keep `manifest.json` as the asset-free starter manifest. The local
`gateway.ParseManifest` intentionally rejects the import-only `assetBundle`.
Generate `manifest-with-assets.json` as a separate deployment artifact. Commit
or deterministically generate the same PNGs into the game image: standalone
mode always uses local files, and Gateway mode must fall back to them on a
network or 404 error without retrying forever.

### Asset publication checklist

1. Keep stable logical keys in a checked-in asset-library manifest. Never save
   absolute Gateway asset URLs in player or game state.
2. Regenerate and validate every PNG. Keys must be unique and use lowercase
   alphanumeric segments separated by single hyphens.
3. Increment `assetBundle.version` when any included key or PNG byte changes.
   It is independent of the application semantic version.
4. Generate the import artifact deterministically from the complete base
   manifest and local PNGs. Do not hand-edit base64.
5. Deploy the well-known source and click **Update Assets**, or import the
   generated manifest through the fallback administrator workflow below.
   Same version/same content is an idempotent retry; changed content under a
   reused version is rejected.
6. Check the admin asset list and request every public URL, verifying the ETag,
   dimensions, and image.
7. Deploy and test standalone local assets, Gateway effective assets, and
   network-error fallback. Never remove local defaults after publication.

Paste the generated complete manifest in Gateway's existing administrator
manifest-import form, or POST that JSON to
`/api/gateway/v1/admin/application-manifests` with the usual authenticated
administrator or `applications.manage` account and same-origin header.

- **New game:** the bundle is validated and staged with the pending manifest.
  Approval creates the draft and inserts all its artwork in the same database
  transaction. The staged PNG bytes are removed from the manifest record.
  Rejecting the manifest discards the staged bytes. Activate the draft and
  explicitly grant guest access before the artwork is public.
- **Already approved game:** re-import a manifest with the same slug and
  application ID and an asset bundle. This is an asset-only update and does
  not re-open review or modify routing, version, access policy, capabilities,
  state or launch tokens.
- The integer **asset bundle version** starts at 1 and increases independently
  of the game version whenever its artwork changes. Gateway checks the
  stored version and a deterministic SHA-256 digest of all supplied keys and
  images. Same version/same contents succeeds without writing; an older
  version or reused version with different contents returns 409. Invalid
  images return 400 and no bundle changes are committed.
- New versions add new baseline keys and replace changed baseline bytes;
  unchanged bytes retain their timestamps. Published overrides remain
  effective across later bundle imports. Omitted baseline keys are not deleted
  automatically. To roll back bundled artwork, publish the old images under a
  *new* bundle version.
- All successful manifest imports (including an asset-only import or retry)
  return 201. Do not click Review for an already approved game.
- Gateway never polls automatically. An administrator deliberately clicks
  **Update Assets**, calls the protected update endpoint, or re-imports a
  manifest bundle.

The bundle supports at most 16 images. Each follows the limits below. The
manifest handler caps the entire JSON body at 6 MiB and the Gateway-wide
`HTTP_REQUEST_MAX_BYTES` cap still applies (1 MiB by default). Use small
optimized PNGs or raise the configured cap deliberately for a larger bundle
(up to 6291456 bytes); individual uploads below remain available for
larger asset collections. Existing asset-free manifests have the same 64 KiB
limit. A manifest with no bundle has the original registration semantics.

## Manage and override individual assets

Public reads resolve each key as `override`, then `baseline`. PUT publishes an
override; DELETE resets that override and reveals the latest bundled baseline.
Neither operation changes the bundle version. An override can also introduce a
key that has no baseline.

All admin endpoints require an administrator session or an account with
`applications.manage`. Mutations also enforce the existing Origin check.

| Method | Path | Result |
|---|---|---|
| POST | `/api/gateway/v1/admin/applications/<slug>/assets/update` | Pull the fixed well-known bundle and update baselines while preserving overrides |
| GET | `/api/gateway/v1/admin/applications/<slug>/assets` | Effective assets with source, effective/baseline hashes, optional editor lineage, dimensions, URL and timestamps |
| GET | `/api/gateway/v1/admin/applications/<slug>/assets/<key>/source` | Copied editable JSON for an editor-published override; 404 when unavailable |
| PUT | `/api/gateway/v1/admin/applications/<slug>/assets/<key>` | Multipart with one `file`; publish/replace a PNG override (204) |
| DELETE | `/api/gateway/v1/admin/applications/<slug>/assets/<key>` | Reset an override (204), 404 if no override exists |
| PUT | `/api/gateway/v1/admin/applications/<slug>/assets/<key>/objects/<uuid>` | Copy frame zero and editable JSON from an owned `sprite` cloud object into an override (204) |

Cloud-object publication requires an account session with
`applications.manage`. Gateway copies the PNG and source JSON, so later changes
or deletion of the account object do not affect the published artwork. The list
response includes `source`, `sourceObjectId`, `sourceObjectRevision`,
`baselineSha256`, and `overrideBaseSha256` when applicable. An editor can use
the last two hashes to warn that a bundled baseline changed after publication.

Example (the cookie jar must contain an authorized existing Gateway session;
use your actual https origin):

```sh
curl -b gateway.cookies -H 'Origin: https://games.example.com' \
  -X PUT -F 'file=@player.png;type=image/png' \
  https://games.example.com/api/gateway/v1/admin/applications/example-game/assets/player
```

The game backend never receives administrator credentials and never publishes
assets through an administrator endpoint at startup or runtime. Its only role
is serving immutable, non-sensitive defaults from the well-known GET endpoint.

Upload limits: PNG only, 1–1024 pixels in each dimension, 256 KiB of
decoded file bytes at most. Asset keys are lowercase ASCII alphanumeric
segments separated by hyphens, up to 64 characters. The server checks both
PNG dimensions and full PNG decoding; it computes the content hash itself.
One asset per application and key. These endpoints require a registered,
non-retired application for writes.

Manual actions are audited, as are manifest imports and version changes.
Neither uploads nor asset bundles grant public access.

## Scope and rollout

The Gateway administrator applies platform upgrades `0021_game_assets.sql`
and `0024_game_asset_overrides.sql`; the game container never runs Gateway
migrations. Deploy the matching Gateway and game, approve/activate the game
when new, then use **Update Assets** (or the manifest import fallback). Grant
intended access and verify public URLs in guest and account sessions. Retain
the same PNGs in the game image for standalone use and network fallback. The
well-known path uses the existing direct internal app connection; no public
Caddy route or launch-token change is required.

Private-app asset authorization, animations, override history, and generalized
lobby overrides are separate follow-ups.
