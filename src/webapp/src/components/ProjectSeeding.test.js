import "@testing-library/jest-dom/vitest";
import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { vi } from 'vitest';
import ProjectSeeding from './ProjectSeeding';
import { localAPI } from '../utils/localAPI';
vi.mock('../utils/localAPI');
vi.mock('../hooks/useLiveUpdates', () => ({ default: vi.fn() }));
beforeEach(() => vi.resetAllMocks());

test('shows current state and only the appropriate seeding action', async () => {
  let seeded = true;
  localAPI.mockImplementation(async route => {
    if (route === 'unseed_project') seeded = false;
    return { ipfsOnline: true, seededProjects: seeded ? ['Demo'] : [] };
  });
  render(<ProjectSeeding name='demo' />);
  fireEvent.click(await screen.findByRole('button', { name: 'Stop seeding' }));
  await screen.findByRole('button', { name: 'Seed project' });
  expect(screen.queryByRole('button', { name: 'Stop seeding' })).not.toBeInTheDocument();
  expect(localAPI).toHaveBeenCalledWith('unseed_project', { name: 'demo' });
  expect(screen.getByRole('status')).toHaveTextContent('Not seeding');
});
test('keeps the action available when a mutation fails', async () => {
  localAPI.mockImplementation(async route => {
    if (route === 'seed_project') throw new Error('IPFS unavailable');
    return { ipfsOnline: true, seededProjects: [] };
  });
  render(<ProjectSeeding name='demo' />);
  fireEvent.click(await screen.findByRole('button', { name: 'Seed project' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('IPFS unavailable');
  expect(screen.getByRole('status')).toHaveTextContent('Not seeding');
  expect(screen.getByRole('button', { name: 'Seed project' })).toBeEnabled();
});
test('unknown state offers retry instead of an incorrect toggle', async () => {
  localAPI.mockRejectedValueOnce(new Error('API offline')).mockResolvedValue({ ipfsOnline: false, seededProjects: [] });
  render(<ProjectSeeding name='demo' />);
  fireEvent.click(await screen.findByRole('button', { name: 'Retry' }));
  await screen.findByText('IPFS offline');
  expect(screen.getByRole('button', { name: 'Seed project' })).toBeEnabled();
});
