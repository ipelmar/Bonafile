const unlocked = new Map();
const labels = new Map();

export const repositoryID = name => name?.split('@')[0] || '';
export const isPrivateProject = name => /^private-(?:Qm[1-9A-HJ-NP-Za-km-z]{44}|bafy[a-z2-7]{55})$/.test(repositoryID(name));

const sessionKey = id => `bonafile:private-project-key:${id}`;

function projectKey(name) {
  const id = repositoryID(name);
  if (!id || unlocked.has(id)) return unlocked.get(id);
  try {
    return window.sessionStorage.getItem(sessionKey(id));
  } catch {
    return null;
  }
}

export function rememberPrivateProject(name, key, label) {
  const id = repositoryID(name);
  unlocked.set(id, key);
  labels.set(name, label);
  try {
    window.sessionStorage.setItem(sessionKey(id), key);
  } catch {
    // Keep the in-memory unlock when browser storage is unavailable.
  }
}

export function forgetPrivateProject(name) {
  const id = repositoryID(name);
  unlocked.delete(id);
  try {
    window.sessionStorage.removeItem(sessionKey(id));
  } catch {
    // The in-memory unlock is already cleared.
  }
  for (const key of labels.keys()) {
    if (repositoryID(key) === id) labels.delete(key);
  }
}

export function rememberPrivateLabel(name, label) {
  if (isUnlocked(name)) labels.set(name, label);
}

export function hasPrivateLabel(name) {
  return labels.has(name);
}

export function privateLabel(name) {
  return labels.get(name) || (isPrivateProject(name) ? 'Private project' : name);
}

export function isUnlocked(name) {
  return Boolean(projectKey(name));
}

export function privateHeaders(name) {
  const route = window.location.hash.startsWith('#/project/')
    ? window.location.hash.slice(1) : window.location.pathname;
  const [, , id] = route.split('/');
  let current = '';
  if (route.startsWith('/project/') && id) {
    try { current = decodeURIComponent(id); } catch (_) { /* Ignore malformed routes. */ }
  }
  const key = projectKey(name) || projectKey(current);
  return key ? { 'X-Bonafile-Project-Key': key } : {};
}
