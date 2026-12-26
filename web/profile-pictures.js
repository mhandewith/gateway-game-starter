// Gateway profile-picture summaries; shared with the Gateway game starter.
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
function isRecord(value) {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function isCanonicalUUID(value) {
  return typeof value === 'string' && UUID_PATTERN.test(value);
}

export function displayInitial(displayName) {
  const text = typeof displayName === 'string' ? displayName.trim() : '';
  if (!text) return '?';
  let first = '';
  if (typeof Intl !== 'undefined' && typeof Intl.Segmenter === 'function') {
    const segments = new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(text);
    const next = segments[Symbol.iterator]().next();
    if (!next.done && next.value && typeof next.value.segment === 'string') first = next.value.segment;
  }
  if (!first) first = Array.from(text)[0] || '?';
  return first.toLocaleUpperCase();
}

export function validateProfilePicturesResponse(data) {
  const objects = isRecord(data) && Array.isArray(data.objects) ? data.objects : null;
  if (!objects) return null;
  const valid = [];
  for (const item of objects) {
    if (!isRecord(item)) continue;
    if (!isCanonicalUUID(item.id)) continue;
    if (item.type !== 'profile-picture') continue;
    if (typeof item.name !== 'string' || item.name.trim() === '') continue;
    if (!Number.isInteger(item.imageCount) || item.imageCount < 1) continue;
    if (typeof item.updatedAt !== 'string' || !Number.isFinite(Date.parse(item.updatedAt))) continue;
    const revision = Number.isInteger(item.revision) && item.revision >= 0 ? item.revision : null;
    valid.push({
      id: item.id.toLowerCase(),
      name: item.name.trim(),
      updatedAt: item.updatedAt,
      updatedTime: Date.parse(item.updatedAt),
      revision,
    });
  }
  valid.sort((left, right) => {
    if (right.updatedTime !== left.updatedTime) return right.updatedTime - left.updatedTime;
    return right.id.localeCompare(left.id);
  });
  const names = new Set();
  const result = [];
  for (const item of valid) {
    const key = item.name.toLocaleLowerCase();
    if (names.has(key)) continue;
    names.add(key);
    result.push({ id: item.id, name: item.name, revision: item.revision, updatedAt: item.updatedAt });
  }
  return result;
}

export function profilePictureImageUrl(objectId, revision = null) {
  if (!isCanonicalUUID(objectId)) return '';
  const normalizedObjectId = objectId.toLowerCase();
  const url = `/api/gateway/v1/objects/${encodeURIComponent(normalizedObjectId)}/images/0`;
  return Number.isInteger(revision) && revision >= 0 ? `${url}?v=${encodeURIComponent(String(revision))}` : url;
}

