import React, { lazy, Suspense, useState } from 'react';
import { PixelPanel, PixelButton } from './components/PixelUI';
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion';
import ReactDOM from 'react-dom/client';
import './css/App.css';
import './css/Modal.css';
import './css/ui-refresh.css';
import { WalletProvider, useWallet } from './utils/WalletContext';
import PrivateProjectGate from './components/PrivateProjectGate';
import LandingPage from './pages/LandingPage';

import {
  BrowserRouter,
  HashRouter,
  Routes,
  Route,
  useLocation,
} from "react-router-dom";

const LocalCheckout = lazy(() => import('./pages/LocalCheckout'));
const Home = lazy(() => import('./pages/Home'));
const CreateNewProject = lazy(() => import('./pages/CreateNewProject'));
const ProjectPage = lazy(() => import('./pages/ProjectPage'));
const ProjectDevelopment = lazy(() => import('./pages/ProjectDevelopment'));
const AccountPage = lazy(() => import('./pages/AccountPage'));
const SettingsPage = lazy(() => import('./pages/SettingsPage'));
const HelpPage = lazy(() => import('./pages/HelpPage'));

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
  if (location.pathname === '/settings') return <Suspense fallback={<p role='status'>Loading settings…</p>}><SettingsPage /></Suspense>;
  if (location.pathname === '/help') return <Suspense fallback={<p role='status'>Loading help…</p>}><HelpPage /></Suspense>;
  if (checkingWallet || checkingContract) {
    return <div className="background center wallet-check" role="status" aria-label="Checking wallet"><div id="loader" /></div>;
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
        initial={reduceMotion ? false : { opacity: 0 }}
        animate={{ opacity: 1 }}
        exit={reduceMotion ? undefined : { opacity: 0, transition: { duration: 0.1 } }}
        transition={{ duration: reduceMotion ? 0 : 0.38, ease: 'easeOut' }}
      >
        <Suspense fallback={<div className="background center wallet-check" role="status" aria-label="Loading page"><div id="loader" /></div>}>
          <Routes location={location}>
            <Route path="/" element={<Home />}/>
            <Route path="/createNewProject" element={<CreateNewProject />}/>
            <Route path="/local" element={<LocalCheckout />} />
            <Route path="/local/:projectName" element={<PrivateProjectGate><LocalCheckout /></PrivateProjectGate>} />
            <Route path="/project/:projectName" element={<PrivateProjectGate><ProjectPage /></PrivateProjectGate>}/>
            <Route path="/:accountAddress" element={<AccountPage />}/>
            <Route path="/project/:projectName/changeProposal/:proposalCID" element={<PrivateProjectGate><ProjectPage /></PrivateProjectGate>}/>
            <Route path="/project/:projectName/commit/:commitCID" element={<PrivateProjectGate><ProjectPage /></PrivateProjectGate>}/>
            <Route path="/project/:projectName/development" element={<PrivateProjectGate><ProjectDevelopment /></PrivateProjectGate>}/>
          </Routes>
        </Suspense>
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
