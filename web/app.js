import { installVersionNotice } from './version-monitor.js';
import { createGatewayAppBar } from './gateway-app-bar.js';

const apiBase = '/api/apps/example-game/v1';
const status = document.querySelector('#status');
const identity = document.querySelector('#identity');
const menu = document.querySelector('#game-menu');
let appBar;
function toggleMenu(open) {
  menu.hidden = !open;
  appBar.setMenuOpen(open);
  if (open) menu.querySelector('button').focus();
}
document.querySelector('#return-to-gateway').addEventListener('click', () => appBar.returnToGateway());
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && !menu.hidden) {
    toggleMenu(false);
    appBar.menuButton.focus();
  }
});
document.addEventListener('click', event => {
  if (!menu.hidden && !menu.contains(event.target) && !appBar.menuButton.contains(event.target)) toggleMenu(false);
});

async function request(path, options = {}) {
  const response = await fetch(`${apiBase}/${path}`, { cache: 'no-store', ...options });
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
  appBar = createGatewayAppBar({
    container: document.querySelector('#app-bar'),
    applicationName: document.title,
    sessionUrl: `${apiBase}/session`,
    mode: snapshot.identityKind === 'standalone' ? 'standalone' : snapshot.role === 'display' ? 'display' : 'gateway',
    displayName: snapshot.displayName,
    durable: snapshot.accountBootstrap,
    isGuest: snapshot.identityKind === 'guest',
    statusText: snapshot.role === 'display' ? 'Read-only display' : 'Ready',
    onMenuClick: () => { appBar.closePopover(false); toggleMenu(menu.hidden); },
    onPopoverOpen: () => toggleMenu(false),
  });
  void appBar.bootstrapAccount();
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
    document.querySelector('#relaunch').hidden = false;
  }
}

void start().finally(() => installVersionNotice({
  apiBase,
  updateMessage: () => 'You may need to launch again from Gateway.',
  // Replace with your game's action/save/animation guard when implementing gameplay.
  canUpdate: () => true,
}));
