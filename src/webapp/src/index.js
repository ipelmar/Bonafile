import React, { useState } from 'react';
import { PixelPanel, PixelButton } from './components/PixelUI';
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion';
import ReactDOM from 'react-dom/client';
import Home from './pages/Home';
import CreateNewProject from './pages/CreateNewProject';
import './css/App.css';
import './css/Modal.css';
import './css/ui-refresh.css';
import { WalletProvider, useWallet } from './utils/WalletContext';
import PrivateProjectGate from './components/PrivateProjectGate';
import ProjectPage from './pages/ProjectPage';
import ProjectDevelopment from './pages/ProjectDevelopment';
import AccountPage from './pages/AccountPage';
import LandingPage from './pages/LandingPage';
import HelpPage from './pages/HelpPage';

import {
  BrowserRouter,
  HashRouter,
  Routes,
  Route,
  useLocation,
} from "react-router-dom";

const isLocalHost = ['localhost', '127.0.0.1', '::1', '[::1]'].includes(window.location.hostname.toLowerCase());
const AppRouter = isLocalHost ? BrowserRouter : HashRouter;

function AppRoutes() {
  const { checkingWallet, checkingContract, isConnected, networkMismatch, networkName, networkRPC, chainId, expectedChain, switchNetwork } = useWallet();
  const location = useLocation();
  const reduceMotion = useReducedMotion();
  const [networkError, setNetworkError] = useState('');
  async function switchWalletNetwork() {
    setNetworkError('');
    try {
      await switchNetwork();
    } catch (error) {
      setNetworkError(error.message || 'Could not switch wallet network.');
    }
  }
  if (checkingWallet || checkingContract) {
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
    <AnimatePresence mode='wait' initial={!reduceMotion}>
      <motion.div
        key={location.pathname}
        className='route-transition'
        initial={reduceMotion ? false : { opacity: 0, y: 12, scale: 0.995 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        exit={reduceMotion ? undefined : { opacity: 0, y: -3, scale: 0.998 }}
        transition={{ duration: reduceMotion ? 0 : 0.28, ease: [0.2, 0.7, 0.25, 1] }}
      >
      <Routes location={location}>
        <Route path="/" element={<Home />}/>
        <Route path="/createNewProject" element={<CreateNewProject />}/>
        <Route path="/help" element={<HelpPage />}/>
        <Route path="/project/:projectName" element={<PrivateProjectGate><ProjectPage /></PrivateProjectGate>}/>
        <Route path="/:accountAddress" element={<AccountPage />}/>
        <Route path="/project/:projectName/changeProposal/:proposalCID" element={<PrivateProjectGate><ProjectPage /></PrivateProjectGate>}/>
        <Route path="/project/:projectName/commit/:commitCID" element={<PrivateProjectGate><ProjectPage /></PrivateProjectGate>}/>
        <Route path="/project/:projectName/development" element={<PrivateProjectGate><ProjectDevelopment /></PrivateProjectGate>}/>
      </Routes>
      </motion.div>
    </AnimatePresence>
  );
}

const root = ReactDOM.createRoot(document.getElementById('root'));
root.render(
  <WalletProvider>
    <AppRouter>
      <AppRoutes />
    </AppRouter>
  </WalletProvider>
);
