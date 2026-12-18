import { renderHook, cleanup } from '@testing-library/react';
import { id } from 'ethers';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import useLiveUpdates from './useLiveUpdates';
import { LIVE_UPDATE_INITIAL_BACKOFF_MS } from '../utils/constants';

let sockets;
beforeEach(() => {
  sockets = [];
  vi.stubGlobal('WebSocket', class {
    constructor() { sockets.push(this); }
    close() { this.onclose?.(); }
  });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

test.each(['ReviewVote', 'CommitAccepted', 'MergeProposed', 'MergeAccepted', 'CommitProposed'])(
  '%s refreshes the correct branch for indexed names', async event => {
    const changed = vi.fn();
    const contract = { on: vi.fn(), off: vi.fn() };
    const hook = renderHook(() => useLiveUpdates('Demo@dev', contract, changed));
    const listener = contract.on.mock.calls.find(([name]) => name === event)[1];
    listener({ hash: id('Other') }, 'CID');
    expect(changed).not.toHaveBeenCalled();
    listener({ hash: id('Demo@dev') }, 'CID');
    expect(changed).toHaveBeenCalledTimes(1);
    hook.unmount();
    await Promise.resolve();
    expect(contract.off).toHaveBeenCalledWith(event, listener);
    listener({ hash: id('Demo@dev') });
    expect(changed).toHaveBeenCalledTimes(1);
  },
);

test('resyncs once after an outage and stops retrying after unmount', () => {
  vi.useFakeTimers();
  const changed = vi.fn();
  const hook = renderHook(() => useLiveUpdates('Demo', null, changed));
  sockets[0].onopen();
  sockets[0].onmessage({ data: 'bad json' });
  sockets[0].onmessage({ data: JSON.stringify({ name: 'Other' }) });
  expect(changed).not.toHaveBeenCalled();
  sockets[0].close();
  vi.advanceTimersByTime(LIVE_UPDATE_INITIAL_BACKOFF_MS);
  sockets[1].onopen();
  expect(changed).toHaveBeenCalledTimes(1);
  sockets[1].onmessage({ data: JSON.stringify({ name: 'Demo@feature' }) });
  expect(changed).toHaveBeenCalledTimes(2);
  sockets[1].close();
  hook.unmount();
  vi.runAllTimers();
  expect(sockets).toHaveLength(2);
});

test('handles rejected event subscriptions on older deployments', async () => {
  const contract = { on: vi.fn().mockRejectedValue(new Error('unknown event')) };
  renderHook(() => useLiveUpdates('Demo', contract, vi.fn()));
  await Promise.resolve();
  expect(contract.on).toHaveBeenCalled();
});
