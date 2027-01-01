import React, { useCallback, useEffect, useRef, useState } from 'react';
import { localAPI } from '../utils/localAPI';
import useLiveUpdates from '../hooks/useLiveUpdates';
import { PixelButton } from './PixelUI';
import PixelIcon from './PixelIcon';
import './ProjectSeeding.css';

export default function ProjectSeeding({ name }) {
  const [node, setNode] = useState(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const request = useRef(0);
  const refresh = useCallback(async () => {
    const current = ++request.current;
    try {
      const result = await localAPI('getLocalNodeInfo');
      if (current === request.current) { setNode(result); setError(''); }
    } catch (err) {
      if (current === request.current) { setNode(null); setError(err.message); }
    }
  }, []);
  useEffect(() => {
    refresh();
    window.addEventListener('focus', refresh);
    return () => { ++request.current; window.removeEventListener('focus', refresh); };
  }, [refresh]);
  useLiveUpdates(name, null, refresh);
  const seeding = node?.ipfsOnline && node.seededProjects?.some(project => project.toLowerCase() === name.toLowerCase());
  const label = !node ? (error ? 'Status unavailable' : 'Checking seeding…')
    : !node.ipfsOnline ? 'IPFS offline' : seeding ? 'Seeding' : 'Not seeding';
  async function toggle() {
    setBusy(true); setError('');
    ++request.current;
    try {
      await localAPI(seeding ? 'unseed_project' : 'seed_project', { name });
      await refresh();
    } catch (err) { setError(err.message); }
    finally { setBusy(false); }
  }
  return <section className='project-seeding' aria-label='Project seeding' aria-busy={busy}>
    <div className='project-seeding-row'>
      <div className='project-seeding-state'>
        <span className={`seeding-indicator${seeding ? ' is-active' : ''}`} aria-hidden='true' />
        <div><strong role='status'>{busy ? (seeding ? 'Stopping…' : 'Starting seeding…') : label}</strong><small>On this node</small></div>
      </div>
      {node ? <PixelButton disabled={busy} onClick={toggle}>
        {busy ? <span className='project-head-spinner' aria-hidden='true' /> : seeding ? <span className='seeding-stop-icon' aria-hidden='true' /> : <PixelIcon name='sync' size={15} />}
        {seeding ? 'Stop seeding' : 'Seed project'}
      </PixelButton> : error && <PixelButton onClick={refresh}>Retry</PixelButton>}
    </div>
    {error && <p className='project-seeding-error' role='alert'>{error}</p>}
  </section>;
}
