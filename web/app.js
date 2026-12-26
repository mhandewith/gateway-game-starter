const apiBase = '/api/apps/example-game/v1';
const status = document.querySelector('#status');
const identity = document.querySelector('#identity');

async function request(path, options = {}) {
  const response = await fetch(`${apiBase}/${path}`, options);
  if (!response.ok) {
    const error = new Error((await response.text()) || `Request failed (${response.status})`);
    error.status = response.status;
    throw error;
  }
  return response.json();
}

function render(snapshot) {
  status.textContent = snapshot.message;
  document.querySelector('#display-name').textContent = snapshot.displayName || 'Unnamed player';
  document.querySelector('#identity-kind').textContent = ({
    account: 'Registered account',
    guest: 'Guest profile',
    standalone: 'Local development',
  })[snapshot.identityKind] || 'Identity unavailable';
  document.querySelector('#role').textContent = snapshot.role;
  // Never derive the guest label from an unavailable managed-save connection.
  const saveLabels = {
    managed: 'Gateway managed saves configured (no game progress yet)',
    guest: 'Guest progress is temporary',
    standalone: 'Local development only',
    spectator: 'Read-only display',
    unavailable: 'Save unavailable',
  };
  document.querySelector('#save-mode').textContent = saveLabels[snapshot.saveMode] || 'Save unavailable';
  document.querySelector('#host').textContent = snapshot.host ? 'Yes' : 'No';
  document.querySelector('#revision').textContent = String(snapshot.revision);
  identity.hidden = false;
}

async function start() {
  const token = new URLSearchParams(location.hash.slice(1)).get('token');
  try {
    if (token) {
      render(await request('session', { method: 'POST', headers: { Authorization: `Bearer ${token}` } }));
      history.replaceState({}, '', location.pathname);
      return;
    }
    try {
      render(await request('state'));
    } catch (error) {
      if (error.status !== 401) throw error;
      const role = new URLSearchParams(location.search).get('role') || 'player';
      render(await request(`standalone-session?role=${encodeURIComponent(role)}`, { method: 'POST' }));
    }
  } catch (error) {
    status.textContent = `Launch this game from Gateway: ${error.message}`;
  }
}

start();
