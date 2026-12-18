import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { vi } from 'vitest';
import RebaseDialog from './RebaseDialog';
import ReviewQueues from './ReviewQueues';
import { localAPI } from '../utils/localAPI';
import { historyHash } from '../utils/historyHash';

vi.mock('../utils/localAPI');

test('previews the selected snapshot and submits only the accepted replay for review', async () => {
  const base = ['A', 'B'];
  const original = ['A', 'C'];
  const proposal = { branch: 'Demo@dev', onto: 'Demo', original, base, rewritten: ['D'], cid: 'Plan' };
  const progress = { ready: true, step: 2, total: 2, onto: 'Demo' };
  const contract = {
    getChangesOrProposals: vi.fn(async (name, accepted) => accepted ? name === 'Demo' ? base : original : []),
    proposeRebase: vi.fn(async () => ({ wait: vi.fn() })),
  };
  localAPI.mockImplementation(async (_, { rebase_action }) => ({ result: {
    status: {}, preview: { can_start: true, preview: ['Local · Notes'] }, start: { progress }, publish: { progress, proposal },
  }[rebase_action] }));
  render(<MemoryRouter><RebaseDialog name='Demo@dev' branches={['Demo', 'Demo@dev']} contract={contract} /></MemoryRouter>);
  fireEvent.click(screen.getByText('Rebase'));
  const target = await screen.findByRole('combobox', { name: 'Rebase onto' });
  expect(target.value).toBe('Demo');
  fireEvent.click(screen.getByText('Preview'));
  expect(await screen.findByText('Local · Notes')).toBeTruthy();
  fireEvent.click(screen.getByText('Start rebase'));
  expect(localAPI).toHaveBeenCalledWith('rebase', {
    name: 'Demo@dev', rebase_action: 'start', source_branch: 'Demo', changes: original, source_changes: base,
  });
  fireEvent.click(await screen.findByText('Request review'));
  await waitFor(() => expect(contract.proposeRebase).toHaveBeenCalledWith('Demo@dev', 'Demo', 'Plan', ['D'],
    historyHash(original), historyHash(base)));
});

test('resumes a saved conflict with explicit path choices', async () => {
  localAPI.mockImplementation(async (_, { rebase_action }) => ({ result: rebase_action === 'status'
    ? { progress: { onto: 'Demo', conflicts: ['src/file.txt'], step: 0, total: 1 } }
    : { message: 'Rebase completed' } }));
  render(<MemoryRouter><RebaseDialog name='Demo' branches={['Demo']} resume /></MemoryRouter>);
  fireEvent.click(screen.getByText('Resume rebase'));
  const select = await screen.findByRole('combobox', { name: 'src/file.txt' });
  expect(screen.getByRole('progressbar', { name: 'Commits replayed' }).value).toBe(0);
  expect(screen.getByText('Continue').disabled).toBe(true);
  fireEvent.change(select, { target: { value: 'manual' } });
  fireEvent.click(screen.getByText('Continue'));
  expect(await screen.findByText('Rebase completed')).toBeTruthy();
  expect(localAPI).toHaveBeenCalledWith('rebase', {
    name: 'Demo', rebase_action: 'continue', choices: { 'src/file.txt': 'manual' },
  });
});

test('approving a rebase never appends the proposal CID as a normal commit', async () => {
  localAPI.mockReset().mockResolvedValue({ info: {} });
  const contract = {
    getChangesOrProposals: async () => ['Plan'], getBalance: async () => 1n,
    getReview: async () => ({ source: 'Demo', rebase: true, approvals: 0n, required: 1n, merged: true }),
    voteForReview: async () => ({ wait: vi.fn() }),
  };
  const onAccepted = vi.fn();
  render(<MemoryRouter><ReviewQueues name='Demo@dev' contract={contract} account='0x1' onAccepted={onAccepted} /></MemoryRouter>);
  expect(await screen.findByText('Rebase reviews (1)')).toBeTruthy();
  fireEvent.click(screen.getByText('Approve'));
  await waitFor(() => expect(onAccepted).toHaveBeenCalled());
  expect(localAPI).not.toHaveBeenCalledWith('accept_change', expect.anything());
});
