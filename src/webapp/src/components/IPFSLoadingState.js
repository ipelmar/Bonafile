import React, { useEffect, useState } from 'react';
import { PixelButton } from './PixelUI';
import { IPFS_WAITING_HINT_DELAY_MS } from '../utils/constants';

export default function IPFSLoadingState({ error, onRetry }) {
  const [waiting, setWaiting] = useState(false);

  useEffect(() => {
    if (error) return undefined;
    const timer = window.setTimeout(() => setWaiting(true), IPFS_WAITING_HINT_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [error]);

  return (
    <div className={`ipfs-loading-state${error ? ' has-error' : ''}`} role={error ? 'alert' : 'status'} aria-live='polite'>
      <div className='ipfs-peer-map' aria-hidden='true'>
        <span className='ipfs-peer-node' />
        <span className='ipfs-peer-link' />
        <span className='ipfs-peer-node' />
        <span className='ipfs-peer-link' />
        <span className='ipfs-peer-node' />
      </div>
      <strong>{error ? 'Project data unavailable' : waiting ? 'Waiting for storage peers' : 'Loading project'}</strong>
      <p>{error
        ? 'Bonafile could not retrieve the project data. If the patches are not cached locally, no connected storage peer may be seeding them yet.'
        : waiting
          ? 'Bonafile is requesting the project patches. If they are not cached here, an storage peer needs to provide them.'
          : 'Retrieving project patches from the network…'}</p>
      {error && <PixelButton primary onClick={onRetry}>Try again</PixelButton>}
    </div>
  );
}
