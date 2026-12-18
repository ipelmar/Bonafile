import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { vi } from 'vitest';
import PrivateProjectGate, { PrivateProjectLock } from './PrivateProjectGate';
import { forgetPrivateProject, isUnlocked, privateLabel, rememberPrivateProject } from '../utils/privateProjects';
import { localAPI } from '../utils/localAPI';

vi.mock('../utils/localAPI');

const name = 'private-Qm' + 'a'.repeat(44);

function renderProject(projectName = name) {
  return render(
    <MemoryRouter initialEntries={['/project/' + projectName]}>
      <Routes>
        <Route path='/project/:projectName' element={
          <PrivateProjectGate><h1>Project contents</h1><PrivateProjectLock /></PrivateProjectGate>
        } />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => {
  forgetPrivateProject(name);
  localAPI.mockReset();
});

test('holds private project content behind its password prompt', async () => {
  localAPI.mockRejectedValueOnce(new Error('Check the password'))
    .mockResolvedValueOnce({ key: 'test-key', label: 'Secret project' });
  renderProject();
  expect(screen.getByRole('heading', { name: 'Private project' })).toBeTruthy();
  expect(screen.queryByText('Project contents')).toBeNull();
  const input = screen.getByLabelText('Project password');
  fireEvent.change(input, { target: { value: 'wrong password' } });
  fireEvent.click(screen.getByRole('button', { name: 'Unlock project' }));
  expect((await screen.findByRole('alert')).textContent).toBe('Check the password');
  expect(screen.queryByText('Project contents')).toBeNull();
  fireEvent.change(input, { target: { value: 'correct password' } });
  fireEvent.click(screen.getByRole('button', { name: 'Unlock project' }));
  expect(await screen.findByText('Project contents')).toBeTruthy();
  expect(localAPI).toHaveBeenLastCalledWith('unlock_project', { name, password: 'correct password' });
  expect(isUnlocked(name)).toBe(true);
  fireEvent.click(screen.getByRole('button', { name: 'Lock project' }));
  expect(isUnlocked(name)).toBe(false);
  expect(privateLabel(name)).toBe('Private project');
  expect(screen.queryByText('Project contents')).toBeNull();
  expect(screen.getByLabelText('Project password').value).toBe('');
});

test('reopens an unlocked project without contacting the label API', () => {
  rememberPrivateProject(name, 'test-key', 'Secret project');
  const project = renderProject();
  expect(screen.getByText('Project contents')).toBeTruthy();
  project.unmount();
  renderProject();
  expect(screen.getByText('Project contents')).toBeTruthy();
  expect(screen.queryByLabelText('Project password')).toBeNull();
  expect(localAPI).not.toHaveBeenCalled();
});

test('keeps the repository unlocked when an uncached branch label is unavailable', async () => {
  const branch = `${name}@Qm${'b'.repeat(44)}`;
  rememberPrivateProject(name, 'test-key', 'Secret project');
  localAPI.mockRejectedValueOnce(new Error('IPFS did not return the label'));
  renderProject(branch);
  expect(screen.getByRole('status').textContent).toBe('Opening project…');
  expect(screen.queryByLabelText('Project password')).toBeNull();
  expect(await screen.findByText('Project contents')).toBeTruthy();
  expect(isUnlocked(branch)).toBe(true);
  expect(localAPI).toHaveBeenCalledExactlyOnceWith('private_label', { name: branch });
});
