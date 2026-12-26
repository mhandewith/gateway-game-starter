// The HTML shell supplies the identity of the actual loaded frontend, not the
// latest server version. Never replace it with the result of the first poll.
export function createVersionMonitor({ loadedBuild, endpoint, onUpdate, fetchImpl = globalThis.fetch }) {
  let checking = false;
  let latest = null;
  return {
    async check() {
      if (!loadedBuild || checking) return latest;
      checking = true;
      try {
        const response = await fetchImpl(endpoint, {
          cache: 'no-store',
          credentials: 'same-origin',
          headers: { Accept: 'application/json' },
          signal: AbortSignal.timeout(10000),
        });
        if (!response.ok) return latest;
        const data = await response.json();
        if (!data || typeof data.build !== 'string' || !/^[a-f0-9]{64}$/.test(data.build)) return latest;
        const next = data.build === loadedBuild ? null : data;
        if (next?.build !== latest?.build) {
          latest = next;
          onUpdate(latest);
        }
      } catch {
        // A network failure or an older server without this endpoint is not an update.
      } finally {
        checking = false;
      }
      return latest;
    },
    get latest() { return latest; },
  };
}

// A new URL bypasses a previously cached HTML document without clearing any
// other game's cache, preferences, cookies or origin storage.
export function updateURL(href, build) {
  const url = new URL(href);
  url.searchParams.set('build', build);
  const fragment = new URLSearchParams(url.hash.slice(1));
  if (fragment.has('token')) url.hash = '';
  return url.href;
}

export function installVersionNotice({ apiBase, canUpdate = () => true, updateMessage = () => '' }) {
  const loadedBuild = document.querySelector('meta[name="game-build"]')?.content;
  const notice = document.getElementById('game-update');
  const message = document.getElementById('game-update-message');
  const button = document.getElementById('game-update-button');
  if (!notice || !message || !button || !loadedBuild) return;
  const monitor = createVersionMonitor({
    loadedBuild,
    endpoint: apiBase + '/version',
    onUpdate(update) {
      notice.hidden = !update;
      if (update) {
        message.textContent = 'Game update available. ' + updateMessage();
        button.disabled = false;
      }
    },
  });
  let navigating = false;
  button.addEventListener('click', () => {
    if (!monitor.latest || navigating) return;
    if (!canUpdate()) {
      message.textContent = 'Finish the current action, then tap Update now.';
      return;
    }
    navigating = true;
    button.disabled = true;
    window.location.replace(updateURL(window.location.href, monitor.latest.build));
  });
  const checkVisible = () => {
    if (!document.hidden) void monitor.check();
  };
  window.setInterval(checkVisible, 60000);
  document.addEventListener('visibilitychange', checkVisible);
  window.addEventListener('focus', checkVisible);
  window.addEventListener('pageshow', checkVisible);
  void monitor.check();
}
