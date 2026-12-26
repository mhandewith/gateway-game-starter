import { displayInitial, isCanonicalUUID, validateProfilePicturesResponse, profilePictureImageUrl } from './profile-pictures.js';
export { displayInitial, isCanonicalUUID, validateProfilePicturesResponse, profilePictureImageUrl };

// Dependency-free Gateway application bar.
//
// The component owns the three-column bar, the verified-identity control,
// account popover, avatar picker, return/logout actions, focus handling and
// responsive behavior. Game code supplies the left-menu callback and status
// text. Account data from /api/gateway/v1/app-chrome is presentation-only and
// never replaces the verified display name or permissions.

export const APP_CHROME_URL = '/api/gateway/v1/app-chrome';

export const DEFAULT_GATEWAY_LINKS = Object.freeze({
  gatewayHome: '/',
  accountLogout: '/api/gateway/v1/sessions/current',
  profileAvatar: '/api/gateway/v1/profile/avatar',
  profilePictures: '/api/gateway/v1/objects?type=profile-picture',
});

const ACCOUNT_KEYS = new Set(['username', 'displayName', 'avatarId', 'avatarObjectId', 'avatarUrl', 'preferencesVersion']);
const LINK_KEYS = new Set(['gatewayHome', 'accountLogout', 'profileAvatar', 'profilePictures']);

function isRecord(value) {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function isSameOriginPath(value) {
  return typeof value === 'string' && value.startsWith('/') && !value.startsWith('//')
    && !value.includes('\\') && !/[\u0000-\u001f\u007f]/.test(value);
}

export function validateAppChromeResponse(data) {
  if (!isRecord(data) || data.schemaVersion !== 1) {
    return { ok: false, error: 'Invalid app-chrome response.' };
  }
  if (!isRecord(data.links)) return { ok: false, error: 'Missing app-chrome links.' };
  for (const key of Object.keys(data.links)) {
    if (!LINK_KEYS.has(key)) return { ok: false, error: 'Unknown app-chrome link.' };
  }
  const links = {};
  for (const key of LINK_KEYS) {
    const value = data.links[key];
    if (!isSameOriginPath(value)) return { ok: false, error: `Invalid ${key} link.` };
    links[key] = value;
  }
  if (data.account === null) return { ok: true, account: null, links };
  if (!isRecord(data.account)) return { ok: false, error: 'Invalid app-chrome account.' };
  for (const key of Object.keys(data.account)) {
    if (!ACCOUNT_KEYS.has(key)) return { ok: false, error: 'Unknown app-chrome account field.' };
  }
  const account = data.account;
  if (typeof account.username !== 'string' || typeof account.displayName !== 'string'
    || typeof account.avatarId !== 'string' || !Number.isInteger(account.preferencesVersion)) {
    return { ok: false, error: 'Invalid app-chrome account fields.' };
  }
  let avatarObjectId = '';
  if (account.avatarObjectId !== undefined && account.avatarObjectId !== null) {
    if (typeof account.avatarObjectId !== 'string') return { ok: false, error: 'Invalid avatar object ID.' };
    if (account.avatarObjectId !== '' && !isCanonicalUUID(account.avatarObjectId)) {
      return { ok: false, error: 'Invalid avatar object ID.' };
    }
    avatarObjectId = account.avatarObjectId.toLowerCase();
  }
  let avatarUrl = '';
  if (account.avatarUrl !== undefined && account.avatarUrl !== null) {
    if (!isSameOriginPath(account.avatarUrl)) return { ok: false, error: 'Invalid avatar URL.' };
    avatarUrl = account.avatarUrl;
  }
  return {
    ok: true,
    account: {
      username: account.username,
      displayName: account.displayName,
      avatarId: account.avatarId,
      avatarObjectId,
      avatarUrl,
      preferencesVersion: account.preferencesVersion,
    },
    links,
  };
}

export function createGatewayAppBar(options = {}) {
  const doc = options.document || globalThis.document;
  if (!options.sessionUrl || !isSameOriginPath(options.sessionUrl)) throw new Error('A game-owned session URL is required.');
  if (!doc || !options.container) throw new Error('An app bar container and document are required.');

  const fetchImpl = options.fetchImpl || ((...args) => globalThis.fetch(...args));
  const onNavigate = options.onNavigate || ((url) => { globalThis.location.assign(url); });
  const onMenuClick = options.onMenuClick || (() => {});
  const onPopoverOpen = options.onPopoverOpen || (() => {});
  const onBeforeNavigate = options.onBeforeNavigate || (() => {});
  const statusId = options.statusId || 'gateway-app-status';
  const menuId = options.menuId || 'game-menu';
  const popoverId = options.popoverId || 'gateway-account-popover';

  let applicationName = options.applicationName || 'Gateway Game';
  let displayName = options.displayName || 'Player';
  let durable = Boolean(options.durable);
  let isGuest = options.isGuest !== undefined ? Boolean(options.isGuest) : !durable;
  let mode = ['standalone', 'display'].includes(options.mode) ? options.mode : 'gateway';
  let account = null;
  let accountLoaded = false;
  let accountLoading = false;
  let accountError = '';
  let links = { ...DEFAULT_GATEWAY_LINKS };
  let avatarFailed = false;
  let popoverOpen = false;
  let popoverError = '';
  let busy = '';
  let pictures = [];
  let picturesLoaded = false;
  let picturesLoading = false;
  let picturesError = '';

  function make(tag, className, text) {
    const node = doc.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = text;
    return node;
  }

  // ---------- header ----------

  const header = make('header', 'gateway-app-bar');
  header.setAttribute('data-app-bar', '');
  const left = make('div', 'gateway-app-bar-left');
  const menuButton = make('button', 'app-bar-menu-button');
  menuButton.type = 'button';
  menuButton.setAttribute('aria-label', 'Menu');
  menuButton.setAttribute('aria-controls', menuId);
  menuButton.setAttribute('aria-expanded', 'false');
  const menuIcon = make('span', 'app-bar-menu-icon', '\u2630');
  menuIcon.setAttribute('aria-hidden', 'true');
  const menuLabel = make('span', 'app-bar-menu-label', 'Menu');
  menuButton.append(menuIcon, menuLabel);
  left.append(menuButton);

  const center = make('div', 'gateway-app-bar-center');
  const titleNode = make('span', 'app-bar-title', applicationName);
  const statusNode = make('span', 'app-bar-status');
  statusNode.id = statusId;
  statusNode.setAttribute('role', 'status');
  statusNode.setAttribute('aria-live', 'polite');
  statusNode.setAttribute('aria-atomic', 'true');
  const initialStatusTone = ['normal', 'busy', 'warning', 'error'].includes(options.statusTone)
    ? options.statusTone : 'normal';
  statusNode.dataset.tone = initialStatusTone;
  statusNode.textContent = options.statusText || '';
  center.append(titleNode, statusNode);

  const right = make('div', 'gateway-app-bar-right');
  const identityButton = make('button', 'app-bar-identity');
  identityButton.type = 'button';
  identityButton.setAttribute('aria-haspopup', 'dialog');
  identityButton.setAttribute('aria-expanded', 'false');
  identityButton.setAttribute('aria-controls', popoverId);
  const headerAvatar = make('span', 'app-bar-avatar');
  const identityName = make('span', 'app-bar-identity-name');
  identityButton.append(headerAvatar, identityName);
  right.append(identityButton);

  header.append(left, center, right);
  options.container.append(header);

  // ---------- account popover layer ----------

  const layer = make('div', 'app-bar-layer');
  layer.hidden = true;
  const backdrop = make('div', 'app-bar-popover-backdrop');
  const popover = make('div', 'account-popover');
  popover.id = popoverId;
  popover.setAttribute('role', 'dialog');
  popover.setAttribute('aria-modal', 'true');
  popover.setAttribute('aria-labelledby', 'account-popover-title');
  popover.hidden = true;
  layer.append(backdrop, popover);
  (doc.body || options.container).append(layer);

  function currentAvatarUrl() {
    if (account && isSameOriginPath(account.avatarUrl) && account.avatarUrl) return account.avatarUrl;
    return '';
  }

  function renderAvatar(container, large = false) {
    container.replaceChildren();
    container.classList.toggle('is-large', large);
    const url = currentAvatarUrl();
    const initial = make('span', 'app-bar-avatar-initial', displayInitial(displayName));
    initial.setAttribute('aria-hidden', 'true');
    container.append(initial);
    if (url && !avatarFailed) {
      const image = make('img', 'app-bar-avatar-image');
      image.alt = '';
      image.draggable = false;
      image.hidden = true;
      image.addEventListener('load', () => {
        if (currentAvatarUrl() !== url || !container.contains(image)) return;
        initial.hidden = true;
        image.hidden = false;
      });
      image.addEventListener('error', () => {
        if (currentAvatarUrl() !== url || !container.contains(image)) return;
        avatarFailed = true;
        renderHeader();
        if (popoverOpen) renderPopover();
      });
      container.append(image);
      image.src = url;
    }
  }

  function renderHeader() {
    titleNode.textContent = applicationName;
    identityName.textContent = displayName;
    identityButton.setAttribute('aria-label', `Open account menu for ${displayName}`);
    renderAvatar(headerAvatar, false);
  }

  function setStatus(text, tone = 'normal', detail = '') {
    const next = typeof text === 'string' ? text : '';
    const safeTone = ['normal', 'busy', 'warning', 'error'].includes(tone) ? tone : 'normal';
    const changed = statusNode.textContent !== next;
    if (changed) statusNode.textContent = next;
    statusNode.dataset.tone = safeTone;
    statusNode.title = detail || next;
    return changed;
  }

  // ---------- navigation actions ----------

  function gatewayHome() {
    return isSameOriginPath(links.gatewayHome) ? links.gatewayHome : '/';
  }

  function leaveTo(url) {
    try {
      onBeforeNavigate();
    } finally {
      onNavigate(url);
    }
  }

  function returnToGateway() {
    if (busy) return;
    closePopover(false);
    leaveTo(gatewayHome());
  }

  async function signOutDurable() {
    if (busy) return;
    busy = 'logout';
    popoverError = '';
    renderPopover();
    try {
      const sessionResponse = await fetchImpl(options.sessionUrl, {
        method: 'DELETE',
        credentials: 'same-origin',
      });
      if (!sessionResponse.ok) throw new Error('session');
      const accountResponse = await fetchImpl(links.accountLogout, {
        method: 'DELETE',
        credentials: 'same-origin',
      });
      if (!accountResponse.ok) throw new Error('account');
      busy = '';
      closePopover(false);
      leaveTo(gatewayHome());
    } catch {
      busy = '';
      popoverError = 'Sign out could not be completed. Try again.';
      if (popoverOpen) renderPopover();
    }
  }

  async function endGuestSession() {
    if (busy) return;
    busy = 'guest';
    popoverError = '';
    renderPopover();
    try {
      const response = await fetchImpl(options.sessionUrl, {
        method: 'DELETE',
        credentials: 'same-origin',
      });
      if (!response.ok) throw new Error('session');
      busy = '';
      closePopover(false);
      leaveTo('/');
    } catch {
      busy = '';
      popoverError = 'The game session could not be ended. Try again.';
      if (popoverOpen) renderPopover();
    }
  }

  // ---------- account bootstrap and avatar controls ----------

  async function bootstrapAccount() {
    account = null;
    accountLoaded = false;
    accountError = '';
    links = { ...DEFAULT_GATEWAY_LINKS };
    pictures = [];
    picturesLoaded = false;
    picturesLoading = false;
    picturesError = '';
    avatarFailed = false;
    if (mode !== 'gateway' || !durable || isGuest) {
      renderHeader();
      if (popoverOpen) renderPopover();
      return null;
    }
    accountLoading = true;
    if (popoverOpen) renderPopover();
    try {
      const response = await fetchImpl(options.appChromeUrl || APP_CHROME_URL, {
        method: 'GET',
        credentials: 'same-origin',
        cache: 'no-store',
        headers: { Accept: 'application/json' },
      });
      if (!response.ok) throw new Error('unavailable');
      const body = await response.json();
      const validated = validateAppChromeResponse(body);
      if (!validated.ok) throw new Error(validated.error);
      account = validated.account;
      links = validated.links;
      accountLoaded = true;
      accountError = account ? '' : 'Account controls are currently unavailable.';
      avatarFailed = false;
    } catch {
      account = null;
      accountLoaded = false;
      accountError = 'Account controls are currently unavailable.';
    } finally {
      accountLoading = false;
      renderHeader();
      if (popoverOpen) {
        renderPopover();
        if (account && durable && !isGuest) ensurePicturesLoaded();
      }
    }
    return account;
  }

  async function loadPictures() {
    if (picturesLoading || !account || accountError) return;
    picturesLoading = true;
    picturesError = '';
    if (popoverOpen) renderPopover();
    try {
      const response = await fetchImpl(links.profilePictures, {
        method: 'GET',
        credentials: 'same-origin',
        cache: 'no-store',
        headers: { Accept: 'application/json' },
      });
      if (!response.ok) throw new Error('unavailable');
      const body = await response.json();
      const validated = validateProfilePicturesResponse(body);
      if (!validated) throw new Error('Invalid picture list');
      pictures = validated;
      picturesLoaded = true;
    } catch {
      picturesLoaded = false;
      picturesError = 'Profile pictures are currently unavailable.';
    } finally {
      picturesLoading = false;
      if (popoverOpen) renderPopover();
    }
  }

  function ensurePicturesLoaded() {
    if (!durable || isGuest || mode !== 'gateway' || !account || accountError) return;
    if (picturesLoaded || picturesLoading) return;
    void loadPictures();
  }

  async function selectAvatar(objectId) {
    if (busy || !account || accountError || !isCanonicalUUID(objectId)) return;
    const normalizedObjectId = objectId.toLowerCase();
    busy = 'avatar';
    popoverError = '';
    renderPopover();
    try {
      const response = await fetchImpl(links.profileAvatar, {
        method: 'PUT',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify({ objectId: normalizedObjectId }),
      });
      if (!response.ok) throw new Error('avatar');
      account = {
        ...account,
        avatarObjectId: normalizedObjectId,
        avatarUrl: profilePictureImageUrl(normalizedObjectId, pictures.find(item => item.id === normalizedObjectId)?.revision),
      };
      avatarFailed = false;
      renderHeader();
    } catch {
      popoverError = 'Profile picture could not be changed. Try again.';
    } finally {
      busy = '';
      if (popoverOpen) renderPopover();
    }
  }

  async function clearAvatar() {
    if (busy || !account || accountError) return;
    busy = 'avatar';
    popoverError = '';
    renderPopover();
    try {
      const response = await fetchImpl(links.profileAvatar, {
        method: 'DELETE',
        credentials: 'same-origin',
      });
      if (!response.ok) throw new Error('avatar');
      account = { ...account, avatarObjectId: '', avatarUrl: '' };
      avatarFailed = false;
      renderHeader();
    } catch {
      popoverError = 'Profile picture could not be cleared. Try again.';
    } finally {
      busy = '';
      if (popoverOpen) renderPopover();
    }
  }

  // ---------- popover ----------

  function popoverButton(label, className, handler) {
    const button = make('button', `app-bar-action${className ? ` ${className}` : ''}`, label);
    button.type = 'button';
    button.addEventListener('click', handler);
    return button;
  }

  function renderPopover() {
    if (!popoverOpen) return;
    popover.replaceChildren();

    const head = make('div', 'account-popover-head');
    const heading = make('div', 'account-popover-heading');
    const kind = mode === 'display' ? 'Display screen' : mode === 'standalone' ? 'Standalone session' : (durable && !isGuest ? 'Gateway account' : 'Guest profile');
    heading.append(make('p', 'account-popover-kind', kind));
    const title = make('h2', 'account-popover-name', displayName);
    title.id = 'account-popover-title';
    heading.append(title);
    if (durable && !isGuest && account && account.username) {
      heading.append(make('p', 'account-popover-username', `@${account.username}`));
    }
    const close = make('button', 'account-popover-close', '\u2715');
    close.type = 'button';
    close.setAttribute('aria-label', 'Close account menu');
    close.addEventListener('click', () => closePopover(true));
    head.append(heading, close);
    popover.append(head);

    if (mode === 'display') {
      popover.append(make('p', 'account-popover-note', 'Read-only lobby display.'));
      popover.append(popoverButton('Return to Gateway', '', () => returnToGateway()));
      return;
    }

    if (mode === 'standalone') {
      const avatar = make('div', 'account-popover-avatar');
      renderAvatar(avatar, true);
      popover.append(avatar);
      popover.append(make('p', 'account-popover-note',
        'Local standalone session. No Gateway account is connected.'));
      return;
    }

    if (!durable || isGuest) {
      const avatar = make('div', 'account-popover-avatar');
      renderAvatar(avatar, true);
      popover.append(avatar);
      popover.append(make('p', 'account-popover-note',
        'Guest progress lasts for this session. Cloud avatars require a Gateway account.'));
      if (popoverError) popover.append(make('p', 'app-bar-inline-error', popoverError));
      const actions = make('div', 'account-popover-actions');
      const returnButton = popoverButton('Return to Gateway', '', () => returnToGateway());
      returnButton.disabled = Boolean(busy);
      const endButton = popoverButton(
        busy === 'guest' ? 'Ending session\u2026' : 'End game session and return',
        'app-bar-danger', () => endGuestSession());
      endButton.disabled = Boolean(busy);
      actions.append(returnButton, endButton);
      popover.append(actions);
      return;
    }

    // Durable Gateway account.
    if (accountError) {
      const error = make('p', 'account-popover-note app-bar-inline-error', accountError);
      error.setAttribute('role', 'status');
      popover.append(error);
    } else if (accountLoading) {
      popover.append(make('p', 'account-popover-note', 'Loading account controls\u2026'));
    }

    if (account && !accountError) {
      const profile = make('div', 'account-profile-picture');
      const avatar = make('div', 'account-popover-avatar');
      renderAvatar(avatar, true);
      const avatarCopy = make('div', 'account-profile-copy');
      avatarCopy.append(make('h3', '', 'Profile picture'));
      const clear = popoverButton(
        busy === 'avatar' ? 'Updating\u2026' : 'Clear avatar', 'app-bar-clear-avatar', () => clearAvatar());
      clear.disabled = Boolean(busy) || !account.avatarObjectId;
      clear.setAttribute('aria-label', 'Clear profile picture');
      avatarCopy.append(clear);
      profile.append(avatar, avatarCopy);
      popover.append(profile);

      if (picturesLoading) {
        popover.append(make('p', 'account-popover-note', 'Loading profile pictures\u2026'));
      } else if (picturesError) {
        popover.append(make('p', 'app-bar-inline-error', picturesError));
        const retry = popoverButton('Retry avatar choices', '', () => { void loadPictures(); });
        retry.disabled = Boolean(busy);
        popover.append(retry);
      } else if (picturesLoaded) {
        if (pictures.length === 0) {
          popover.append(make('p', 'account-popover-note', 'No cloud profile pictures yet.'));
        } else {
          const grid = make('ul', 'app-bar-picture-grid');
          grid.setAttribute('aria-label', 'Profile pictures');
          for (const picture of pictures) {
            const selected = account.avatarObjectId === picture.id;
            const item = make('li', selected ? 'selected' : '');
            const button = make('button', 'app-bar-picture-button');
            button.type = 'button';
            button.disabled = Boolean(busy);
            button.setAttribute('aria-pressed', selected ? 'true' : 'false');
            button.setAttribute('aria-label', `Use ${picture.name} as profile picture`);
            const image = make('img');
            image.src = profilePictureImageUrl(picture.id, picture.revision);
            image.alt = '';
            image.loading = 'lazy';
            image.draggable = false;
            const label = make('span', '', busy === 'avatar' && selected ? 'Updating\u2026' : picture.name);
            if (selected) label.textContent = `${picture.name} \u00b7 Selected`;
            button.append(image, label);
            button.addEventListener('click', () => selectAvatar(picture.id));
            item.append(button);
            grid.append(item);
          }
          popover.append(grid);
        }
      }
    }

    if (popoverError) popover.append(make('p', 'app-bar-inline-error', popoverError));
    const actions = make('div', 'account-popover-actions');
    const returnButton = popoverButton('Return to Gateway', '', () => returnToGateway());
    returnButton.disabled = Boolean(busy);
    const signOut = popoverButton(
      busy === 'logout' ? 'Signing out\u2026' : 'Sign out and return to Gateway',
      'app-bar-danger', () => signOutDurable());
    signOut.disabled = Boolean(busy);
    actions.append(returnButton, signOut);
    popover.append(actions);
  }

  function openPopover() {
    if (popoverOpen) return;
    onPopoverOpen();
    popoverOpen = true;
    popoverError = '';
    layer.hidden = false;
    popover.hidden = false;
    identityButton.setAttribute('aria-expanded', 'true');
    renderPopover();
    if (durable && !isGuest && mode === 'gateway' && account && !accountError) ensurePicturesLoaded();
    const close = popover.querySelector('.account-popover-close');
    if (close) close.focus();
  }

  function closePopover(restoreFocus = true) {
    if (!popoverOpen) return;
    popoverOpen = false;
    popoverError = '';
    layer.hidden = true;
    popover.hidden = true;
    popover.replaceChildren();
    identityButton.setAttribute('aria-expanded', 'false');
    if (restoreFocus) identityButton.focus();
  }

  // ---------- events ----------

  menuButton.addEventListener('click', (event) => {
    event.stopPropagation();
    onMenuClick();
  });
  identityButton.addEventListener('click', (event) => {
    event.stopPropagation();
    if (popoverOpen) closePopover(true);
    else openPopover();
  });
  backdrop.addEventListener('click', () => closePopover(true));

  function onKeydown(event) {
    if (popoverOpen && event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      closePopover(true);
    }
  }
  doc.addEventListener('keydown', onKeydown, true);

  renderHeader();

  return {
    element: header,
    menuButton,
    identityButton,
    statusElement: statusNode,
    popover,
    setStatus,
    setIdentity(next = {}) {
      if (typeof next.displayName === 'string' && next.displayName.trim()) displayName = next.displayName;
      if (next.durable !== undefined) durable = Boolean(next.durable);
      if (next.isGuest !== undefined) isGuest = Boolean(next.isGuest);
      avatarFailed = false;
      renderHeader();
      if (popoverOpen) renderPopover();
    },
    setMode(nextMode) {
      mode = ['standalone', 'display'].includes(nextMode) ? nextMode : 'gateway';
      if (popoverOpen) renderPopover();
    },
    setApplicationName(name) {
      if (typeof name === 'string' && name.trim()) applicationName = name;
      titleNode.textContent = applicationName;
    },
    setMenuOpen(open) {
      const value = Boolean(open);
      menuButton.setAttribute('aria-expanded', value ? 'true' : 'false');
      menuButton.classList.toggle('active', value);
    },
    bootstrapAccount,
    openPopover,
    closePopover,
    returnToGateway,
    getGatewayHome: gatewayHome,
    getAccount: () => account,
    getLinks: () => ({ ...links }),
    isGatewayMode: () => mode === 'gateway',
    destroy() {
      doc.removeEventListener('keydown', onKeydown, true);
      header.remove();
      layer.remove();
    },
  };
}
