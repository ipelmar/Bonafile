import React, { useRef, useState } from 'react';
import { useReducedMotion } from 'framer-motion';
import PixelIcon from '../components/PixelIcon';
import { PixelButton } from '../components/PixelUI';
import { useWallet } from '../utils/WalletContext';
import PageLearn from './PageLearn';
import '../css/LandingPage.css';

function ProjectNetwork() {
  return (
    <div className='landing-network' aria-hidden='true'>
      <span className='landing-node landing-node-history'><PixelIcon name='commit' size={27} /></span>
      <span className='landing-node landing-node-branch'><PixelIcon name='branch' size={27} /></span>
      <span className='landing-node landing-node-project'><PixelIcon name='project' size={74} /></span>
      <span className='landing-node landing-node-files'><PixelIcon name='file' size={27} /></span>
      <span className='landing-node landing-node-team'><PixelIcon name='team' size={27} /></span>
    </div>
  );
}

export default function LandingPage() {
  const { connectWallet } = useWallet();
  const learnSection = useRef(null);
  const reducedMotion = useReducedMotion();
  const [connecting, setConnecting] = useState(false);
  const [error, setError] = useState('');

  async function connect() {
    setConnecting(true);
    setError('');
    try {
      await connectWallet();
    } catch (error) {
      setError(error.message || 'Could not connect the wallet.');
    } finally {
      setConnecting(false);
    }
  }

  function showHowItWorks() {
    const section = learnSection.current;
    if (!section) return;
    section.focus({ preventScroll: true });
    section.scrollIntoView({ behavior: reducedMotion ? 'instant' : 'smooth' });
  }

  return (
    <main className='wallet-landing'>
      <div className='landing-stage'>
        <div className='landing-container'>
          <header className='landing-topbar'>
            <span className='landing-wordmark'><PixelIcon name='project' size={22} /> Bonafile</span>
            <a className='landing-source-link' href='https://github.com/ipelmar/Bonafile'>Source on GitHub</a>
          </header>

          <section className='landing-hero' aria-labelledby='landing-title'>
            <div className='landing-intro'>
              <h1 id='landing-title'>Peer-to-peer <span>project history.</span></h1>
              <p>Keep a local copy of your work, share changes through IPFS, and decide what gets merged with on-chain votes.</p>
              <div className='landing-actions'>
                <PixelButton primary className='landing-connect' disabled={connecting} onClick={connect}>
                  {connecting && <span className='project-head-spinner' aria-hidden='true' />}
                  {connecting ? 'Connecting…' : 'Connect wallet'}
                  {!connecting && <PixelIcon name='next' size={15} />}
                </PixelButton>
                <button type='button' className='landing-learn-button' onClick={showHowItWorks}>
                  How it works <PixelIcon name='next' size={14} />
                </button>
              </div>
              {error && <p className='landing-wallet-error' role='alert'>{error}</p>}
            </div>
            <ProjectNetwork />
          </section>
        </div>
      </div>

      <PageLearn sectionRef={learnSection} />
    </main>
  );
}
