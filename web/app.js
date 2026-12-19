const apiBase = '/api/apps/example-game/v1';
const status = document.querySelector('#status');
const identity = document.querySelector('#identity');

async function request(path, options = {}) {
  const response = await fetch(`${apiBase}/${path}`, options);
  if (!response.ok) throw new Error((await response.text()) || `Request failed (${response.status})`);
  return response.json();
}

function render(snapshot) {
  status.textContent = snapshot.message;
  document.querySelector('#display-name').textContent = snapshot.displayName || 'Unnamed player';
  document.querySelector('#role').textContent = snapshot.role;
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
    render(await request('state'));
  } catch (error) {
    status.textContent = `Launch this game from Gateway: ${error.message}`;
  }
}

start();
