import React, { useEffect, useState } from 'react';
import PixelDialog from './PixelDialog';
import PixelIcon from './PixelIcon';
import { PixelButton, PixelPanel } from './PixelUI';
import { localAPI } from '../utils/localAPI';
import './ProjectAvailability.css';

const PAGE_SIZE = 8;

function providerLabel(object) {
  if (object.providers == null) return object.partial ? 'Lookup incomplete' : 'Providers unchecked';
  const count = object.providers;
  const peers = count === 1 ? 'provider' : 'providers';
  return `${count} remote ${peers}${object.partial ? ' (partial)' : ''}${object.selfProvider ? ' + this node' : ''}`;
}

function AvailabilityPage({ changes, onClose, page, lastPage, onPage }) {
  const [lookup, setLookup] = useState({ providers: false });
  const [result, setResult] = useState({});
  const checking = result.lookup !== lookup;

  useEffect(() => {
    let active = true;
    localAPI('ipfs_availability', { changes, providers: lookup.providers })
      .then(({ availability }) => {
        if (active) setResult({ lookup, availability });
      })
      .catch(error => {
        if (active) setResult({ lookup, error: error.message });
      });
    return () => { active = false; };
  }, [changes, lookup]);

  const objects = result.availability?.objects || [];
  const pinCount = objects.filter(object => object.pinned === true).length;
  const missingCount = objects.filter(object => object.localRoot === false).length;
  const unknownCount = objects.filter(object => object.localRoot == null || object.pinned == null).length;

  return (
    <PixelDialog portal title='Storage availability' className='commit-form-dialog availability-dialog'
      backdropClassName='change-backdrop' onClose={onClose}>
      {result.availability && (
        <div className='availability-summary'>
          <span title={result.availability.peerId}>Node <code>{result.availability.peerId}</code></span>
          <span>{pinCount} pinned · {missingCount} missing roots{unknownCount > 0 && ` · ${unknownCount} unknown`} on this page</span>
        </div>
      )}
      {checking && <p role='status'>{lookup.providers ? 'Looking for storage providers…' : 'Checking local storage…'}</p>}
      {!checking && result.error && <p role='alert' className='worktree-unstaged'>{result.error}</p>}
      {objects.length > 0 && (
        <ul className='availability-objects'>
          {objects.map(object => (
            <li key={object.cid}>
              <code>{object.cid}</code>
              <span>
                <span>{object.pinned == null ? 'Pin unknown' : object.pinned ? 'Pinned here' : 'Unpinned'}</span>
                <span className={object.localRoot === false ? 'worktree-unstaged' : ''}>
                  {object.localRoot == null ? 'Local root unknown' : object.localRoot ? 'Root present' : 'Root missing'}
                </span>
                <span>{providerLabel(object)}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
      <p className='availability-note'>Provider records indicate which peers advertise a CID. A download also needs its linked blocks.</p>
      <footer className='availability-actions'>
        <PixelButton disabled={checking} onClick={() => setLookup({ providers: false })}>Recheck local</PixelButton>
        <PixelButton primary disabled={checking} onClick={() => setLookup({ providers: true })}>Find providers</PixelButton>
        {lastPage > 0 && <div className='availability-pages'>
          <PixelButton aria-label='Previous page' disabled={page === 0} onClick={() => onPage(page - 1)}>
            <PixelIcon name='previous' size={15} />
          </PixelButton>
          <span>{page + 1} / {lastPage + 1}</span>
          <PixelButton aria-label='Next page' disabled={page === lastPage} onClick={() => onPage(page + 1)}>
            <PixelIcon name='next' size={15} />
          </PixelButton>
        </div>}
      </footer>
    </PixelDialog>
  );
}

export default function ProjectAvailability({ cids }) {
  const [open, setOpen] = useState(false);
  const [page, setPage] = useState(0);
  const lastPage = Math.max(0, Math.ceil(cids.length / PAGE_SIZE) - 1);
  const visiblePage = Math.min(page, lastPage);
  const changes = cids.slice(visiblePage * PAGE_SIZE, (visiblePage + 1) * PAGE_SIZE);
  // Preserve the current page and its lookup result through unrelated renders.
  const pageKey = changes.join(',');
  const stableChanges = React.useMemo(() => pageKey.split(','), [pageKey]);

  if (!cids.length) return null;
  return (
    <PixelPanel order={5} className='project-availability'>
      <header className='project-version-heading'>
        <span className='project-card-kicker'><PixelIcon name='folder' size={18} /> Storage availability</span>
        <small>{cids.length} objects</small>
      </header>
      <PixelButton aria-haspopup='dialog' onClick={() => { setPage(0); setOpen(true); }}>Check availability</PixelButton>
      {open && <AvailabilityPage key={pageKey} changes={stableChanges} page={visiblePage} lastPage={lastPage}
        onPage={setPage} onClose={() => setOpen(false)} />}
    </PixelPanel>
  );
}
