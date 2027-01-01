import React from 'react';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useParams } from 'react-router-dom';
import { localAPI } from '../utils/localAPI';
import { useWallet } from '../utils/WalletContext';
import CreateNewProject from './CreateNewProject';
import { vi } from 'vitest';

vi.mock('../utils/localAPI');
vi.mock('../utils/WalletContext');
vi.mock('framer-motion', () => ({
  AnimatePresence: ({ children }) => children,
  useReducedMotion: () => true,
  motion: {
    section: ({ children, className }) => <section className={className}>{children}</section>,
    button: ({ children, className, onClick, type, disabled }) =>
      <button className={className} onClick={onClick} type={type} disabled={disabled}>{children}</button>,
    div: ({ children, className, onClick }) => <div className={className} onClick={onClick}>{children}</div>,
    img: ({ className, src, alt }) => <img className={className} src={src} alt={alt} />,
  },
}));

function ProjectRoute() {
  const { projectName } = useParams();
  return <h1>{projectName}</h1>;
}

test('opens the new project once the wallet confirms it', async () => {
  let confirm;
  const wait = vi.fn(() => new Promise(resolve => { confirm = resolve; }));
  const createProject = vi.fn().mockResolvedValue({ wait });
  useWallet.mockReturnValue({ contract: { createProject }, checkTransactionAccount: vi.fn().mockResolvedValue() });
  localAPI.mockResolvedValue({ ipfsCID: 'TestCID' });
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { readText: vi.fn().mockResolvedValue('/home/me/project') },
  });

  render(
    <MemoryRouter>
      <Routes>
        <Route path='/' element={<CreateNewProject />} />
        <Route path='/project/:projectName' element={<ProjectRoute />} />
      </Routes>
    </MemoryRouter>,
  );

  fireEvent.change(screen.getByPlaceholderText('Project name'), { target: { value: 'Project #1' } });
  fireEvent.change(screen.getByLabelText('Project storage'), { target: { value: 'stortor' } });
  fireEvent.click(screen.getByRole('button', { name: /continue/i }));
  fireEvent.click(screen.getByRole('button', { name: /paste folder path/i }));
  await screen.findByDisplayValue('/home/me/project');
  fireEvent.click(screen.getByRole('button', { name: /create project/i }));

  await waitFor(() => expect(wait).toHaveBeenCalledTimes(1));
  expect(localAPI).toHaveBeenCalledWith('upload', { path: '/home/me/project', name: 'Project #1', storage_backend: 'stortor' });
  expect(createProject).toHaveBeenCalledWith('TestCID', 'Project #1');
  expect(screen.queryByRole('heading', { name: 'Project #1' })).toBeNull();

  await act(async () => { confirm(); });
  await screen.findByRole('heading', { name: 'Project #1' });
});

test('offers reconnection without uploading or sending from an unauthorized account', async () => {
  const checkTransactionAccount = vi.fn()
    .mockRejectedValueOnce(Object.assign(new Error('Unauthorized'), { code: 4100 }));
  const connectWallet = vi.fn().mockResolvedValue('0x123');
  const createProject = vi.fn();
  useWallet.mockReturnValue({ contract: { createProject }, checkTransactionAccount, connectWallet });
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { readText: vi.fn().mockResolvedValue('/home/me/project') },
  });

  render(<MemoryRouter><CreateNewProject /></MemoryRouter>);
  fireEvent.change(screen.getByPlaceholderText('Project name'), { target: { value: 'Test project' } });
  fireEvent.click(screen.getByRole('button', { name: /continue/i }));
  fireEvent.click(screen.getByRole('button', { name: /paste folder path/i }));
  await screen.findByDisplayValue('/home/me/project');
  fireEvent.click(screen.getByRole('button', { name: /create project/i }));

  const reconnect = await screen.findByRole('button', { name: 'Reconnect wallet' });
  expect(localAPI).not.toHaveBeenCalled();
  expect(createProject).not.toHaveBeenCalled();
  fireEvent.click(reconnect);
  await screen.findByText('Wallet reconnected as 0x123. Try creating the project again.');
  expect(connectWallet).toHaveBeenCalledTimes(1);
  expect(connectWallet).toHaveBeenCalledWith({ reauthorize: true });
  expect(createProject).not.toHaveBeenCalled();
});

test('initializes a local-only checkout without a contract transaction', async () => {
  const checkTransactionAccount = vi.fn();
  useWallet.mockReturnValue({ contract: null, checkTransactionAccount });
  localAPI.mockResolvedValue({ ipfsCID: 'Base' });
  render(<MemoryRouter><Routes>
    <Route path="/" element={<CreateNewProject />} />
    <Route path="/local/:projectName" element={<ProjectRoute />} />
  </Routes></MemoryRouter>);
  fireEvent.change(screen.getByPlaceholderText('Project name'), {target:{value:'Local demo'}});
  fireEvent.click(screen.getByRole('radio', { name: 'Local checkout only' }));
  fireEvent.click(screen.getByRole('button', {name:/continue/i}));
  fireEvent.change(screen.getByLabelText('Local folder path'), {target:{value:'/tmp/demo'}});
  fireEvent.click(screen.getByRole('button', {name:/create project/i}));
  await screen.findByRole('heading',{name:'Local demo'});
  expect(checkTransactionAccount).not.toHaveBeenCalled();
  expect(localAPI).toHaveBeenCalledWith('upload',{name:'Local demo',path:'/tmp/demo',storage_backend:'ipfs'});
});
