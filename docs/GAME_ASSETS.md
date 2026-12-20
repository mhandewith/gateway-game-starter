# Game-owned default artwork

This optional integration requires a Gateway Lobby release supporting schema
level 21. Gateway's application asset registry is independent of account-owned
cloud objects and lobby asset selection.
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

For a game using the starter slug (replace it with your actual slug):

```js
const sprite = key => "/api/gateway/v1/applications/example-game/assets/" + key;
const assetURLs = {
  player: sprite("player"),
  enemy: sprite("enemy")
};
```

## Include assets when importing a manifest (recommended)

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

Keep `manifest.json` as the asset-free starter manifest. The starter's local
`gateway.ParseManifest` validates that base manifest and rejects unknown
fields; `manifest-with-assets.json` is a separate, generated Gateway import
payload, not an input to the starter's local validator. No game runtime
code needs to parse the bundled artwork. For standalone development, use
local placeholder artwork or an explicit standalone-only asset fallback;
Gateway asset URLs require a running Gateway.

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
- New versions add new keys and replace changed bytes; unchanged bytes retain
  their timestamps. Omitted keys are not deleted automatically; use DELETE
  deliberately. To roll back artwork, publish the old images under a *new*
  bundle version. A same-version retry does not overwrite manual changes.
- All successful manifest imports (including an asset-only import or retry)
  return 201. Do not click Review for an already approved game.
- The manifest must be explicitly re-imported at deployment time; there is no
  background polling or automatic trust of a running game process.

The bundle supports at most 16 images. Each follows the limits below. The
manifest handler caps the entire JSON body at 6 MiB and the Gateway-wide
`HTTP_REQUEST_MAX_BYTES` cap still applies (1 MiB by default). Use small
optimized PNGs or raise the configured cap deliberately for a larger bundle
(up to 6291456 bytes); individual uploads below remain available for
larger asset collections. Existing asset-free manifests have the same 64 KiB
limit. A manifest with no bundle has the original registration semantics.

## Manage individual assets

All admin endpoints require an administrator session or an account with
`applications.manage`. Mutations also enforce the existing Origin check.

| Method | Path | Result |
|---|---|---|
| GET | `/api/gateway/v1/admin/applications/<slug>/assets` | JSON `{"assets":[...]}` with key, media type, dimensions, byte size, SHA-256, URL and timestamps |
| PUT | `/api/gateway/v1/admin/applications/<slug>/assets/<key>` | Multipart with exactly one file field named `file`; create/replace (204) |
| DELETE | `/api/gateway/v1/admin/applications/<slug>/assets/<key>` | Remove one asset (204), 404 if absent |

Example (the cookie jar must contain an authorized existing Gateway session;
use your actual https origin):

```sh
curl -b gateway.cookies -H 'Origin: https://games.example.com' \
  -X PUT -F 'file=@player.png;type=image/png' \
  https://games.example.com/api/gateway/v1/admin/applications/example-game/assets/player
```

Upload limits: PNG only, 1–1024 pixels in each dimension, 256 KiB of
decoded file bytes at most. Asset keys are lowercase ASCII alphanumeric
segments separated by hyphens, up to 64 characters. The server checks both
PNG dimensions and full PNG decoding; it computes the content hash itself.
One asset per application and key. These endpoints require a registered,
non-retired application for writes.

Manual actions are audited, as are manifest imports and version changes.
Neither uploads nor asset bundles grant public access.

## Scope and rollout

The Gateway administrator must apply Gateway database upgrade
`0021_game_assets.sql` and deploy the matching Gateway release before using
this integration. The game container must not run Gateway database migrations.
Import the generated manifest with a bundle (or upload the PNGs manually);
approve and activate if new. Grant guest access as intended, then verify the
public URLs in guest and account sessions. Remove local production default
artwork only after verification. No Caddy route or launch token changes are
required.

Private-app asset authorization, animations, a dedicated upload UI,
and generalized lobby overrides are separate follow-ups.
