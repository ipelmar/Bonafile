import React from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { vi } from 'vitest';
import ReviewQueues from './ReviewQueues';
import { localAPI } from '../utils/localAPI';

vi.mock('../utils/localAPI');

test('lets a proposer vote and applies a request locally when a vote accepts it automatically', async () => {
  const reviewer = '0x0000000000000000000000000000000000000001';
  let acceptedCID = '';
  const onAccepted = vi.fn();
  const wait = vi.fn().mockResolvedValue();
  const contract = {
    getChangesOrProposals: vi.fn().mockResolvedValue(['CommitCID', 'MergeCID']),
    getBalance: vi.fn().mockResolvedValue(1n),
    getReview: vi.fn(async (_, cid) => ({
      source: cid === 'MergeCID' ? 'Demo@other' : '',
      proposer: reviewer,
      approvals: BigInt(acceptedCID === cid ? 1 : 0),
      required: 1n,
      voted: false,
      stale: false,
      merged: acceptedCID === cid,
    })),
    voteForReview: vi.fn(async (_, cid) => ({ wait: async () => { acceptedCID = cid; await wait(); } })),
  };
  localAPI.mockImplementation(async (method, { patch }) => method === 'get_patch_info' ? {
    info: { title: patch === 'MergeCID' ? 'Merge feature' : 'Change README' },
  } : { message: 352 });

  render(
    <MemoryRouter>
      <ReviewQueues name='Demo@feature' contract={contract} account={reviewer} onAccepted={onAccepted} />
    </MemoryRouter>,
  );
  const commits = (await screen.findByRole('heading', { name: 'Commit reviews (1)' })).parentElement;
  const merges = screen.getByRole('heading', { name: 'Merge reviews (1)' }).parentElement;
  expect(within(commits).getByText('Change README')).toBeTruthy();
  expect(within(commits).getByRole('button', { name: 'Approve' })).toBeTruthy();
  expect(within(merges).getByText('Merge feature')).toBeTruthy();

  fireEvent.click(within(merges).getByRole('button', { name: 'Approve' }));
  await waitFor(() => expect(onAccepted).toHaveBeenCalledTimes(1));
  expect(contract.voteForReview).toHaveBeenCalledWith('Demo@feature', 'MergeCID', true);
  expect(localAPI).toHaveBeenCalledWith('accept_change', { name: 'Demo@feature', patch: 'MergeCID' });
});
