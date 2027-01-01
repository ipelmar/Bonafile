import '@testing-library/jest-dom/vitest';
import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import ProjectAvailability from './ProjectAvailability';
import { localAPI } from '../utils/localAPI';

vi.mock('../utils/localAPI', () => ({ localAPI: vi.fn() }));

beforeEach(() => { localAPI.mockReset(); });

test('reports partial cache, checks remote pins and repairs all history pages', async () => {
  const history = Array.from({ length: 9 }, (_, index) => `cid-${index}`);
  const reload = vi.fn();
  localAPI.mockImplementation(async (route, { changes = [], providers } = {}) => {
    if (route === 'fetch_missing_history') {
      return { objects: changes.map(cid => ({ cid, state: cid === history[0] ? 'fetched' : 'cached' })) };
    }
    return { availability: { objects: changes.map(cid => ({
      cid, pinned: true, localRoot: true, localComplete: false,
      ...(providers && { providers: 2, confirmedCopies: 1 }),
    })) } };
  });
  render(<ProjectAvailability cids={[...history, 'proposal']} history={history} onRepaired={reload} />);
  fireEvent.click(screen.getByRole('button', { name: 'Check availability' }));
  expect((await screen.findAllByText('Missing linked blocks')).length).toBe(8);
  expect(screen.getAllByText('Pinned here')).toHaveLength(8);
  fireEvent.click(screen.getByRole('button', { name: 'Check remote copies' }));
  expect((await screen.findAllByText('1 confirmed remote pin')).length).toBe(8);
  fireEvent.click(screen.getByRole('button', { name: 'Fetch missing history' }));
  await screen.findByText('1 fetched · 8 already cached · 0 failed');
  expect(localAPI).toHaveBeenCalledWith('fetch_missing_history', { changes: history.slice(0, 8) });
  expect(localAPI).toHaveBeenCalledWith('fetch_missing_history', { changes: history.slice(8) });
  await waitFor(() => expect(reload).toHaveBeenCalledOnce());
});

test('two commits on one node are labelled as objects, not two providers', async () => {
  localAPI.mockImplementation(async (_, { changes, providers }) => ({ availability: {
    peerId: 'my-only-node',
    objects: changes.map(cid => ({ cid, pinned: true, localRoot: true,
      ...(providers ? { providers: 0, selfProvider: true } : {}) })),
  } }));
  render(<ProjectAvailability cids={['commit-one', 'commit-two']} />);
  fireEvent.click(screen.getByRole('button', { name: 'Check availability' }));
  await screen.findByText(/2 commit objects pinned here/);
  expect(screen.getByText('This node')).toBeInTheDocument();
  expect(screen.getAllByText('Other nodes: not checked')).toHaveLength(2);
  fireEvent.click(screen.getByRole('button', { name: 'Check remote copies' }));
  expect(await screen.findAllByText('0 remote providers · this node also advertised')).toHaveLength(2);
});
