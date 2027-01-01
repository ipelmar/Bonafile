import "@testing-library/jest-dom/vitest";
import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { vi } from 'vitest';
import LocalCheckout from './LocalCheckout';
import { useWallet } from '../utils/WalletContext';
import { localAPI } from '../utils/localAPI';
vi.mock('../utils/localAPI');
vi.mock('../utils/WalletContext');
vi.mock('../hooks/useLiveUpdates', () => ({ default: vi.fn() }));
vi.mock('../components/PrivateProjectGate', () => ({ PrivateProjectLock: () => null }));
vi.mock('../components/WorktreePanel', () => ({ default: () => null }));
const show = () => render(<MemoryRouter><LocalCheckout /></MemoryRouter>);
beforeEach(() => { vi.resetAllMocks(); useWallet.mockReturnValue({ contract: null }); });
test('filters checkouts and preserves special characters in links', async () => {
  localAPI.mockResolvedValue({ projects: ['Zebra', 'Hello #world'] });
  show();
  expect(await screen.findByRole('link', { name: /Hello #world/ })).toHaveAttribute('href', '/local/Hello%20%23world');
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'hello' } });
  expect(screen.queryByRole('link', { name: /Zebra/ })).not.toBeInTheDocument();
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'absent' } });
  expect(screen.getByRole('status')).toHaveTextContent('No checkouts match');
});
test('empty state offers a way to find projects', async () => {
  localAPI.mockResolvedValue({ projects: [] });
  show();
  await screen.findByText('No local checkouts yet');
  expect(screen.getByRole('link', { name: /Browse projects/ })).toHaveAttribute('href', '/');
});
test('failed loads can be retried', async () => {
  localAPI.mockRejectedValueOnce(new Error('API offline')).mockResolvedValue({ projects: ['Recovered'] });
  show();
  expect(await screen.findByRole('alert')).toHaveTextContent('API offline');
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  await screen.findByRole('link', { name: /Recovered/ });
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
});

test('shared checkouts open the repository including the checked-out branch', async () => {
  const getChangesOrProposals = vi.fn().mockResolvedValue(['cid']);
  useWallet.mockReturnValue({ contract: { getChangesOrProposals } });
  localAPI.mockResolvedValue({ projects: ['Hello #world@dev'] });
  show();
  const link = await screen.findByRole('link', { name: /Shared repository/ });
  expect(link).toHaveAttribute('href', '/project/Hello%20%23world%40dev');
  expect(getChangesOrProposals).toHaveBeenCalledWith('Hello #world@dev', true);
});
test('projects absent from the deployment keep their local working tree link', async () => {
  useWallet.mockReturnValue({ contract: { getChangesOrProposals: vi.fn().mockRejectedValue({ reason: 'Project does not exist' }) } });
  localAPI.mockResolvedValue({ projects: ['Local'] });
  show();
  expect(await screen.findByRole('link', { name: /Local working tree/ })).toHaveAttribute('href', '/local/Local');
});
test('RPC failures preserve local access without claiming the project is local-only', async () => {
  useWallet.mockReturnValue({ contract: { getChangesOrProposals: vi.fn().mockRejectedValue(new Error('RPC offline')) } });
  localAPI.mockResolvedValue({ projects: ['Demo'] });
  show();
  expect(await screen.findByRole('link', { name: /Repository unavailable/ })).toHaveAttribute('href', '/local/Demo');
});
