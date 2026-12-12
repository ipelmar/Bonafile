import React from 'react';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { WalletProvider, useWallet } from './WalletContext';

vi.mock('ethers', () => ({
  Contract: vi.fn(),
  BrowserProvider: class { async getSigner() { return {}; } },
  formatEther: vi.fn(),
}));

function WalletStatus() {
  const { account, checkingWallet, connectWallet } = useWallet();
  if (checkingWallet) return <div role="status">Checking wallet</div>;
  if (account) return <div>{account}</div>;
  return <button onClick={connectWallet}>Connect wallet</button>;
}

function renderWallet(request) {
  const ethereum = { request, on: vi.fn(), removeListener: vi.fn() };
  window.ethereum = ethereum;
  render(<WalletProvider><WalletStatus /></WalletProvider>);
  return ethereum;
}

afterEach(() => {
  delete window.ethereum;
});

test('silently restores an authorized account before showing the connect screen', async () => {
  let resolveAccounts;
  const request = vi.fn(() => new Promise(resolve => { resolveAccounts = resolve; }));
  const ethereum = renderWallet(request);
  expect(screen.getByRole('status')).toBeTruthy();
  expect(screen.queryByRole('button')).toBeNull();

  await act(async () => { resolveAccounts(['0x123']); });

  expect(screen.getByText('0x123')).toBeTruthy();
  expect(request.mock.calls).toEqual([[{ method: 'eth_accounts' }]]);

  const listener = ethereum.on.mock.calls.find(([event]) => event === 'accountsChanged')[1];
  act(() => listener([]));
  expect(screen.getByRole('button', { name: 'Connect wallet' })).toBeTruthy();
});

test('only requests wallet authorization after the connect button is clicked', async () => {
  const request = vi.fn()
    .mockResolvedValueOnce([])
    .mockResolvedValueOnce(['0x456']);
  renderWallet(request);

  const connect = await screen.findByRole('button', { name: 'Connect wallet' });
  expect(request.mock.calls).toEqual([[{ method: 'eth_accounts' }]]);

  fireEvent.click(connect);
  await screen.findByText('0x456');
  expect(request).toHaveBeenLastCalledWith({ method: 'eth_requestAccounts' });
});

test('returns to connect on provider disconnect and ignores a stale account list on focus', async () => {
  const request = vi.fn().mockResolvedValue(['0x456']);
  const ethereum = renderWallet(request);
  await screen.findByText('0x456');

  const disconnect = ethereum.on.mock.calls.find(([event]) => event === 'disconnect')[1];
  act(() => disconnect({ code: 4900 }));
  expect(screen.getByRole('button', { name: 'Connect wallet' })).toBeTruthy();

  await act(async () => { fireEvent.focus(window); });
  expect(screen.queryByText('0x456')).toBeNull();
});

test('returns to connect when the wallet silently revokes authorization', async () => {
  const request = vi.fn().mockResolvedValueOnce(['0x456']).mockResolvedValueOnce([]);
  renderWallet(request);
  await screen.findByText('0x456');

  await act(async () => { fireEvent.focus(window); });
  await screen.findByRole('button', { name: 'Connect wallet' });
});
