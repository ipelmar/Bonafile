import { afterEach, expect, test, vi } from 'vitest';

const project = `private-Qm${'a'.repeat(44)}`;
const branch = `${project}@Qm${'b'.repeat(44)}`;
const otherProject = `private-Qm${'c'.repeat(44)}`;

function reloadProjectUtils() {
  vi.resetModules();
  return import('./privateProjects');
}

afterEach(() => {
  vi.restoreAllMocks();
  window.sessionStorage.clear();
});

test('keeps the project and its branches unlocked after a page refresh', async () => {
  const beforeRefresh = await reloadProjectUtils();
  beforeRefresh.rememberPrivateProject(project, 'derived-key', 'Project name');

  const afterRefresh = await reloadProjectUtils();
  expect(afterRefresh.hasPrivateLabel(project)).toBe(false);
  expect(afterRefresh.isUnlocked(project)).toBe(true);
  expect(afterRefresh.privateHeaders(branch)).toEqual({ 'X-Bonafile-Project-Key': 'derived-key' });
  expect(afterRefresh.privateHeaders(otherProject)).toEqual({});
});

test('locking a branch clears the saved key for the whole project', async () => {
  const beforeLock = await reloadProjectUtils();
  beforeLock.rememberPrivateProject(project, 'derived-key', 'Project name');
  beforeLock.rememberPrivateProject(otherProject, 'other-key', 'Other project');

  const afterRefresh = await reloadProjectUtils();
  afterRefresh.forgetPrivateProject(branch);
  expect(afterRefresh.isUnlocked(project)).toBe(false);

  const afterLock = await reloadProjectUtils();
  expect(afterLock.isUnlocked(branch)).toBe(false);
  expect(afterLock.isUnlocked(otherProject)).toBe(true);
});

test('still unlocks and locks in memory when session storage is unavailable', async () => {
  vi.spyOn(window, 'sessionStorage', 'get').mockImplementation(() => {
    throw new DOMException('Storage is unavailable', 'SecurityError');
  });
  const projects = await reloadProjectUtils();
  projects.rememberPrivateProject(project, 'derived-key', 'Project name');
  expect(projects.isUnlocked(branch)).toBe(true);
  projects.forgetPrivateProject(project);
  expect(projects.isUnlocked(branch)).toBe(false);
});
