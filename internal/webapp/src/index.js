import React, { useState } from 'react';
import { PixelPanel, PixelButton } from './components/PixelUI';
import ReactDOM from 'react-dom/client';
import Home from './pages/Home';
import CreateNewProject from './pages/CreateNewProject';
import './css/App.css';
import './css/Modal.css';
import { WalletProvider, useWallet } from './utils/WalletContext';
import ProjectPage from './pages/ProjectPage';
import ProjectDevelopment from './pages/ProjectDevelopment';
import AccountPage from './pages/AccountPage';
import LandingPage from './pages/LandingPage';

import {
  BrowserRouter,
  Routes,
  Route
} from "react-router-dom";

function AppRoutes() {
  const { checkingWallet, isConnected, networkMismatch, networkName, networkRPC, chainId, expectedChain, switchNetwork } = useWallet();
  const [networkError, setNetworkError] = useState('');
  async function switchWalletNetwork() {
    setNetworkError('');
    try {
      await switchNetwork();
    } catch (error) {
      setNetworkError(error.message || 'Could not switch wallet network.');
    }
  }
  if (checkingWallet) {
    return <div className="background center" role="status" aria-label="Checking wallet"><div id="loader" /></div>;
  }
  if (!isConnected) return <LandingPage />;
  if (networkMismatch) {
    return (
      <div className='background center'>
        <PixelPanel className='wallet-network-panel'>
          <h1>Switch wallet network</h1>
          <p>This deployment uses {networkName} (chain ID {expectedChain}).</p>
          <p>{chainId ? `Your wallet reports chain ID ${chainId}.` : 'Your wallet has not reported a chain ID.'}</p>
          {networkRPC && <p>Expected RPC URL <code>{networkRPC}</code></p>}
          <PixelButton primary onClick={switchWalletNetwork}>Switch network</PixelButton>
          {networkError && <p role='alert'>{networkError}</p>}
        </PixelPanel>
      </div>
    );
  }

  return (
      <Routes>
        <Route path="/" element={<Home />}/>
        <Route path="/createNewProject" element={<CreateNewProject />}/>
        <Route path="/project/:projectName" element={<ProjectPage />}/>
        <Route path="/:accountAddress" element={<AccountPage />}/>
        <Route path="/project/:projectName/:changeProposalOrGoBack/:value" element={<ProjectPage />}/>
        <Route path="/project/:projectName/development" element={<ProjectDevelopment />}/>
      </Routes>
  );
}

const root = ReactDOM.createRoot(document.getElementById('root'));
root.render(
  <WalletProvider>
    <BrowserRouter>
      <AppRoutes />
    </BrowserRouter>
  </WalletProvider>
);
