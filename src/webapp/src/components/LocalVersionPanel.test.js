import '@testing-library/jest-dom/vitest';
import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { vi } from 'vitest';
import LocalVersionPanel from './LocalVersionPanel';
import { localAPI } from '../utils/localAPI';
vi.mock('../utils/localAPI');
vi.mock('./ProjectSeeding', () => ({ default: () => null }));

beforeEach(() => vi.resetAllMocks());
function setup() {
  const onClone = vi.fn();
  localAPI.mockResolvedValue({ message: 352 });
  render(<LocalVersionPanel tracked={false} loading={false} projectName='demo' repositoryChanges={['base']} allowClone onClone={onClone} />);
  fireEvent.change(screen.getByLabelText('Parent folder'), { target: { value: '/tmp/projects' } });
  return onClone;
}
test('clone does not enable seeding by default', async () => {
  const onClone = setup();
  expect(screen.getByRole('button', { name: /Seed after cloning/ })).toHaveAttribute('aria-pressed', 'false');
  fireEvent.click(screen.getByRole('button', { name: 'Clone checkout' }));
  await waitFor(() => expect(onClone).toHaveBeenCalled());
  expect(localAPI).toHaveBeenCalledTimes(1);
  expect(localAPI).toHaveBeenCalledWith('download_project', { name: 'demo', file_name: 'demo', path: '/tmp/projects', changes: ['base'] });
});
test('seeding is opt-in and happens only after cloning succeeds', async () => {
  const onClone = setup();
  fireEvent.click(screen.getByRole('button', { name: /Seed after cloning/ }));
  fireEvent.click(screen.getByRole('button', { name: 'Clone checkout' }));
  await waitFor(() => expect(onClone).toHaveBeenCalled());
  expect(localAPI.mock.calls.map(call => call[0])).toEqual(['download_project', 'seed_project']);
});
test('failed cloning never starts seeding', async () => {
  const onClone = setup();
  localAPI.mockRejectedValue(new Error('Destination exists'));
  fireEvent.click(screen.getByRole('button', { name: /Seed after cloning/ }));
  fireEvent.click(screen.getByRole('button', { name: 'Clone checkout' }));
  await screen.findByText('Destination exists');
  expect(localAPI).toHaveBeenCalledTimes(1);
  expect(onClone).not.toHaveBeenCalled();
});
test('a seeding failure preserves a successful checkout and refreshes its state', async () => {
  const onClone = setup();
  localAPI.mockResolvedValueOnce({}).mockRejectedValueOnce(new Error('IPFS offline'));
  fireEvent.click(screen.getByRole('button', { name: /Seed after cloning/ }));
  fireEvent.click(screen.getByRole('button', { name: 'Clone checkout' }));
  await screen.findByText('Checkout cloned. Seeding could not start: IPFS offline');
  expect(onClone).toHaveBeenCalledTimes(1);
});
