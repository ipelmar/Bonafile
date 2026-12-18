const unlocked = new Map();
const labels = new Map();

export const repositoryID = name => name?.split('@')[0] || '';
export const isPrivateProject = name => /^private-Qm[1-9A-HJ-NP-Za-km-z]{44}$/.test(repositoryID(name));

export function rememberPrivateProject(name, key, label) {
  unlocked.set(repositoryID(name), key);
  labels.set(name, label);
}

export function forgetPrivateProject(name) {
  const id = repositoryID(name);
  unlocked.delete(id);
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
  return unlocked.has(repositoryID(name));
}

export function privateHeaders(name) {
  const route = window.location.hash.startsWith('#/project/')
    ? window.location.hash.slice(1) : window.location.pathname;
  const [, , id] = route.split('/');
  let current = '';
  if (route.startsWith('/project/') && id) {
    try { current = decodeURIComponent(id); } catch (_) { /* Ignore malformed routes. */ }
  }
  const key = unlocked.get(repositoryID(name)) || unlocked.get(repositoryID(current));
  return key ? { 'X-Bonafile-Project-Key': key } : {};
}
