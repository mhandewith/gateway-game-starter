# Standard Gateway application bar

The starter includes the working `web/gateway-app-bar.js` component and
`web/app-bar.css`, adapted from Sentinel Guild. Initialize it with the game
container, name, game session endpoint, verified snapshot and menu callbacks
as shown in `web/app.js`. Preserve this behavior when replacing the starter UI.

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

Render a valid `account.avatarUrl` once the image loads. Otherwise use the
uppercase first grapheme of the verified game-session display name, including
for guests. Legacy `account.avatarId` (star, moon, sun) is presentation metadata,
not an image URL or a choice for guests; ignore it for the game avatar fallback.

Keep the initial visible during loading and restore it on image error. Use
`object-fit: cover` and an empty image alt when the button has an accessible
name. Never replace the verified session identity with account metadata.

Load choices lazily when the registered account popover opens, or immediately
after account bootstrap completes if the popover is already open. Request
`links.profilePictures` with same-origin credentials and no-store caching.
The Gateway list response is an object of the form:

```json
{"objects":[{"id":"71dc7b8d-389f-45ea-b1f7-47f9548c5313","type":"profile-picture","name":"Hero","imageCount":1,"revision":4,"updatedAt":"2026-01-01T00:00:00Z"}]}
```

These entries are **summaries**: check integer `imageCount > 0`, not an
`images` array (which belongs to individual object detail responses).
Validate UUIDs, names and timestamps. Normalize UUIDs to lowercase, sort
newest first, and retain only the newest picture per case-insensitive trimmed
name. Render frame zero at
`/api/gateway/v1/objects/<normalized-object-id>/images/0`, appending
`?v=<revision>` when the revision is available.

Use the shared `web/profile-pictures.js` decoder and URL helper rather than
reimplementing these rules. Show a retry action for failed requests and a clear
empty state if no choices exist.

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

Before completion, verify registered, guest, and standalone modes; legacy avatar IDs ignored in the initial fallback; uploaded, cleared, loading, broken,
changed, and unavailable avatar URLs; uppercase and mixed-case UUIDs; selection
and clearing failures; mobile sizing; return without logout; and the exact
application-session-before-account-session sign-out order.
