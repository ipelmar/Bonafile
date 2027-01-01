import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import SettingsPage from './SettingsPage';
import { localAPI } from '../utils/localAPI';
vi.mock('../utils/localAPI', () => ({ localAPI: vi.fn() }));
beforeEach(() => { localAPI.mockReset(); });
test('loads the saved setting and saves changes', async () => {
 localAPI.mockResolvedValueOnce({settings:{recoverInterruptedUpdates:false}})
   .mockResolvedValueOnce({settings:{recoverInterruptedUpdates:true}});
 render(<MemoryRouter><SettingsPage /></MemoryRouter>);
 const toggle = screen.getByRole('switch', {name:'Recover interrupted updates'});
 await waitFor(() => expect(toggle.disabled).toBe(false));
 expect(toggle.checked).toBe(false);
 fireEvent.click(toggle);
 await screen.findByText('Setting saved.');
 expect(toggle.checked).toBe(true);
 expect(localAPI).toHaveBeenLastCalledWith('local_settings',{recoverInterruptedUpdates:true});
});
test('failed saves preserve the previous setting', async () => {
 localAPI.mockResolvedValueOnce({settings:{recoverInterruptedUpdates:false}}).mockRejectedValueOnce(new Error('Disk full'));
 render(<MemoryRouter><SettingsPage /></MemoryRouter>);
 const toggle=screen.getByRole('switch');
 await waitFor(() => expect(toggle.disabled).toBe(false));
 fireEvent.click(toggle);
 await screen.findByRole('alert');
 expect(toggle.checked).toBe(false);
 expect(toggle.disabled).toBe(false);
});
