import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { vi } from 'vitest';
import PrivateProjectGate, { PrivateProjectLock } from './PrivateProjectGate';
import { isUnlocked, privateLabel } from '../utils/privateProjects';
import { localAPI } from '../utils/localAPI';

vi.mock('../utils/localAPI');

test('holds private project content behind its password prompt', async () => {
  const name = 'private-Qm' + 'a'.repeat(44);
  localAPI.mockRejectedValueOnce(new Error('Check the password'))
    .mockResolvedValueOnce({ key: 'test-key', label: 'Secret project' });
  render(
    <MemoryRouter initialEntries={['/project/' + name]}>
      <Routes>
        <Route path='/project/:projectName' element={
          <PrivateProjectGate><h1>Project contents</h1><PrivateProjectLock /></PrivateProjectGate>
        } />
      </Routes>
    </MemoryRouter>,
  );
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
