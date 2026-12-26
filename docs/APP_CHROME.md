# Standard Gateway application bar

Gateway-hosted browser applications use one persistent three-column bar:

- a game-owned menu on the left;
- the application name and one concise application status in the center;
- a standard Gateway identity control on the right.

The game owns menu contents, verified game identity, status, application
session, and any leave confirmation. Gateway owns optional registered-account
presentation metadata, profile pictures, account logout, and the return
destination. Account presentation data must never replace or authorize the
identity established from the verified launch token and game session.

## Account bootstrap

Only request account chrome after the game session establishes that the player
is a verified registered account in Gateway mode (using the starter's
`accountBootstrap` flag). This identity is independent of managed-save
availability: a save error does not make a signed-in player a guest.

Request:

```http
GET /api/gateway/v1/app-chrome
Accept: application/json
credentials: same-origin
cache: no-store
```

The schema-version 1 response is:

```json
{
  "schemaVersion": 1,
  "account": {
    "username": "ada",
    "displayName": "Ada",
    "avatarId": "star",
    "avatarObjectId": "71dc7b8d-389f-45ea-b1f7-47f9548c5313",
    "avatarUrl": "/api/gateway/v1/objects/71dc7b8d-389f-45ea-b1f7-47f9548c5313/images/0",
    "preferencesVersion": 4
  },
  "links": {
    "gatewayHome": "/",
    "accountLogout": "/api/gateway/v1/sessions/current",
    "profileAvatar": "/api/gateway/v1/profile/avatar",
    "profilePictures": "/api/gateway/v1/objects?type=profile-picture"
  }
}
```

The two avatar fields are omitted when no cloud picture is selected. Without
a valid Gateway account cookie, `account` is `null`. Keep the game usable when
bootstrap is unavailable or invalid: retain the verified display name, show an
initial in place of the image, and present a nonblocking account-controls
error only inside the account popover.

Validate `schemaVersion`, documented fields, types, and every returned link.
Links must be same-origin paths beginning with one `/`, never a scheme,
protocol-relative URL, backslash path, or string containing control
characters.

## UUID handling

Gateway emits lowercase hyphenated UUIDs from current app-chrome and
cloud-object responses. UUID hexadecimal text is case-insensitive, however,
and clients must remain compatible with uppercase or mixed-case values.

- Validate UUID structure case-insensitively.
- Normalize every accepted UUID to lowercase before storing or comparing it.
- Apply the same rule to `account.avatarObjectId` and every profile-picture
  object ID.
- Reject malformed UUIDs, but never reject an otherwise valid account
  bootstrap solely because a UUID uses uppercase letters.

A JavaScript validator can use a case-insensitive expression and normalize on
acceptance:

```js
const UUID_PATTERN =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function normalizedUUID(value) {
  return typeof value === 'string' && UUID_PATTERN.test(value)
    ? value.toLowerCase()
    : null;
}
```

Tests must cover lowercase, uppercase, mixed-case, and malformed values.

## Avatar rendering and picker

Gateway exposes two different avatar sources. They are not interchangeable:

- `account.avatarUrl` is present only when the account has selected an uploaded
  cloud `profile-picture` object.
- `account.avatarId` is the built-in symbolic avatar selected on the Gateway
  profile (`star`, `moon`, or `sun`). It is an identifier, not an image URL.

Render them in this precedence order:

1. A valid `account.avatarUrl`, after the image has loaded successfully.
2. A recognized built-in `account.avatarId` rendered locally as a symbol or
   bundled game asset (`star` as `★`, `moon` as `☾`, and `sun` as `☀`).
3. The first character of the verified game-session display name.

A guest has no account avatar selection: render the uppercase first character
of the verified guest display name directly. Do not fetch app-chrome or account
profile pictures for a guest or standalone player. The built-in avatar values
above are legacy registered-account presentation metadata only and must never
be used to classify identity or authorize persistence.

Never put `avatarId` into an image `src`, construct an undocumented Gateway URL
from it, or accept arbitrary markup from it. Treat it as an allowlisted enum;
an unknown value falls through to the verified display-name initial.

Use `object-fit: cover` and an empty image `alt` when the surrounding button
supplies the accessible name. Keep the built-in/initial fallback visible until
the uploaded image fires `load`. On `error`, hide and clear the failed image and
restore the fallback. Reset the failed-image state whenever `avatarUrl` changes
so selecting a new picture can recover without a page reload. Do not expose a
broken-image icon while the request is loading or after it fails.

A minimal built-in mapping is:

```js
const BUILTIN_AVATARS = Object.freeze({ star: '★', moon: '☾', sun: '☀' });

function avatarFallback(account, verifiedDisplayName) {
  return BUILTIN_AVATARS[account?.avatarId]
    ?? Array.from(verifiedDisplayName.trim())[0]?.toUpperCase()
    ?? 'P';
}
```

Load choices lazily when the account popover first opens by requesting
`links.profilePictures` with same-origin credentials and no-store caching.
Keep valid objects of type `profile-picture` with at least one image. Sort
newest first and keep only the newest object for repeated case-insensitive,
trimmed names. Render frame zero at:

```text
/api/gateway/v1/objects/<normalized-object-id>/images/0
```

Select a picture with:

```http
PUT <links.profileAvatar>
Content-Type: application/json

{"objectId":"<normalized-object-uuid>"}
```

Clear it with `DELETE <links.profileAvatar>`. After success, update the header
and popover immediately. Keep the verified display name unchanged, prevent
duplicate pending mutations, and show failures inline without blocking play.

Guests and standalone sessions do not call account-only bootstrap, object, or
avatar-mutation endpoints and do not show unusable picker controls.

## Return, sign-out, and session ownership

- **Return to Gateway** navigates to `links.gatewayHome` without signing out.
- **Sign out and return** deletes the game-owned application session, deletes
  `links.accountLogout`, and then navigates to `links.gatewayHome`.
- A guest may end only the game-owned session; do not invent a Gateway guest
  logout endpoint.

Every game should provide an idempotent
`DELETE /api/apps/<slug>/v1/session` that revokes its opaque session and clears
only its own cookie.

## Accessibility and completion checklist

The component should provide keyboard-reachable semantic buttons, visible
focus, `aria-expanded` and `aria-controls`, Escape and outside-click closing,
focus restoration, 44-by-44-pixel minimum touch targets, safe-area padding,
and a polite status live region that changes only for meaningful status
updates. Only one game menu or account popover should be open at a time.

Before completion, verify registered, guest, and standalone modes; all three
built-in avatar IDs; unknown built-in IDs; uploaded, cleared, loading, broken,
changed, and unavailable avatar URLs; uppercase and mixed-case UUIDs; selection
and clearing failures; mobile sizing; return without logout; and the exact
application-session-before-account-session sign-out order.
