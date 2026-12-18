import React from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { vi } from 'vitest';
import RepositoryBranches from './RepositoryBranches';
import { localAPI } from '../utils/localAPI';

vi.mock('../utils/localAPI');

function renderBranches() {
  const contract = {
    getBranches: async () => ['Demo@feature'],
    getOrigin: async () => ({ repository: 'Demo', source: 'Demo' }),
    getChangesOrProposals: async () => ['Base'],
    createBranch: vi.fn(async () => ({ wait: vi.fn() })),
    forkProject: vi.fn(async () => ({ wait: vi.fn() })),
  };
  localAPI.mockReset().mockResolvedValue({ result: {} });
  render(<MemoryRouter><RepositoryBranches contract={contract} projectName='Demo@feature' /></MemoryRouter>);
  return contract;
}

test('branch actions open individual dialogs and leave the panel free of name fields', async () => {
  renderBranches();
  const tools = within(await screen.findByRole('group', { name: 'Branch actions' }));
  expect(screen.queryByRole('textbox')).toBeNull();
  for (const [button, title] of [['New branch', 'New branch'], ['Fork', 'Fork repository'], ['Rebase', 'Rebase']]) {
    fireEvent.click(tools.getByRole('button', { name: button }));
    const dialog = await screen.findByRole('dialog', { name: title });
    const close = within(dialog).getByRole('button', { name: 'Close dialog' });
    await waitFor(() => expect(dialog.textContent).not.toContain('Working…'));
    fireEvent.click(close);
    expect(screen.queryByRole('dialog')).toBeNull();
  }
});

test.each([
  ['New branch', 'Create', 'createBranch'],
  ['Fork', 'Fork', 'forkProject'],
])('%s preserves input on wallet errors and submits against the selected branch', async (action, submit, method) => {
  const contract = renderBranches();
  contract[method].mockRejectedValueOnce(new Error('Wallet cancelled'));
  fireEvent.click(await screen.findByRole('button', { name: action }));
  const modal = within(screen.getByRole('dialog'));
  const input = modal.getByRole('textbox');
  const button = modal.getByRole('button', { name: submit });
  expect(button.disabled).toBe(true);
  fireEvent.change(input, { target: { value: 'demo-next' } });
  fireEvent.click(button);
  expect((await modal.findByRole('alert')).textContent).toBe('Wallet cancelled');
  expect(input.value).toBe('demo-next');
  fireEvent.click(button);
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  expect(contract[method]).toHaveBeenCalledWith('Demo@feature', 'demo-next');
  if (method === 'createBranch') {
    expect(localAPI).toHaveBeenCalledWith('checkout_branch', { current_name: 'Demo@feature', name: 'Demo@demo-next', changes: ['Base'] });
  } else {
    expect(localAPI).not.toHaveBeenCalled();
  }
});
