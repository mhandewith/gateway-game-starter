# Shared name generation

Gateway Lobby includes a stateless name generator that games can use for
character names, guest-name suggestions, NPCs, and world-building labels. The
generator package and its datasets are compiled into Gateway. Calling it does
not contact an external service and requires no API key or game-specific
credential.

Because Gateway and games share one public origin, a game browser client calls
the Gateway path directly. Do not place the route under the game's
`/api/apps/<slug>/v1` prefix.

## Discover profiles

Fetch the cacheable catalog before presenting choices:

```http
GET /api/gateway/v1/name-profiles
Accept: application/json
```

The response contains `generatorVersion` and a `profiles` array. Each profile
has a stable `id`, `label`, `genre`, and optional `ancestry` or BCP 47-style
`locale`. Prefer storing and sending the exact profile ID after a player has
selected one.

```js
const response = await fetch('/api/gateway/v1/name-profiles', {
  headers: { Accept: 'application/json' },
});
if (!response.ok) throw new Error('Name profiles are unavailable');
const { profiles } = await response.json();
```

## Generate names

Send an exact profile ID for the most stable game integration:

```js
export async function generateCharacterNames(profile, count = 1, seed) {
  const response = await fetch('/api/gateway/v1/names/generate', {
    method: 'POST',
    credentials: 'same-origin',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      profile,
      gender: 'any',
      parts: 'full',
      count,
      ...(seed ? { seed } : {}),
    }),
  });
  if (!response.ok) throw new Error('Name generation failed');
  const result = await response.json();
  return result.names;
}

const names = await generateCharacterNames('fantasy.elf', 3);
// [{ full: '...', given: '...', family: '...' }, ...]
```

Games may alternatively resolve player-entered choices with:

```json
{"genre":"fantasy","ancestry":"dwarf","count":3}
```

or:

```json
{"country":"Japan","gender":"feminine","count":1}
```

Supported selectors are:

- `profile`: exact catalog ID;
- `genre` with `ancestry` (or the compatibility alias `race`);
- `locale`, `country`, or `nationality` for real-world-inspired profiles;
- `gender`: `any`, `masculine`, or `feminine`;
- `parts`: `full`, `given`, or `family`;
- `count`: 1 through 20;
- `seed`: an optional string of at most 128 bytes.

Do not combine `profile` with the discovery selectors. Conflicting selectors
return `400 Bad Request`; a valid but unsupported profile or selector returns
`422 Unprocessable Entity`.

## Seeds and authoritative game state

When `seed` is omitted, Gateway creates a cryptographically random seed and
returns it. The same profile, seed, generator version, and request options
produce the same sequence. Persist the returned seed and `generatorVersion`
when a generated name must be reproducible.

Name generation is not an authority boundary. For an authoritative NPC or
world entity, the game server must decide when generation is allowed and store
the accepted name or seed in authoritative state. Do not let a browser choose
another player's name or use a generated name as an identity, account key, or
authorization value.

All generated full names are valid UTF-8 and no more than the Gateway display
name limit of 40 bytes. Render them as text, never HTML. Real-world profile
labels say `-inspired` deliberately; generated suggestions are not a complete
model of a culture's naming practices.

## Standalone mode

The shared endpoints belong to Gateway and therefore are not present when this
starter runs with `GAME_STANDALONE=true`. A game that needs name generation in
standalone development should either:

- disable or hide the suggestion control while Gateway is absent; or
- provide a clearly development-only in-memory fallback.

Do not ship a second production generator or call an Internet name service as
a fallback. Production behavior should use Gateway so every game shares the
same profiles, limits, versioning, and data policy.
