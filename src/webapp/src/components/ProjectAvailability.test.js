import '@testing-library/jest-dom/vitest';
import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { vi } from 'vitest';
import ProjectAvailability from './ProjectAvailability';
import { localAPI } from '../utils/localAPI';
vi.mock('../utils/localAPI');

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
  fireEvent.click(screen.getByRole('button', { name: 'Find providers' }));
  expect(await screen.findAllByText('0 remote providers · this node also advertised')).toHaveLength(2);
});
