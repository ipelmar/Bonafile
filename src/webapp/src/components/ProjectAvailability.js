import React, { useEffect, useState } from 'react';
import PixelDialog from './PixelDialog';
import PixelIcon from './PixelIcon';
import { PixelButton, PixelPanel } from './PixelUI';
import { localAPI } from '../utils/localAPI';
import './ProjectAvailability.css';

const PAGE_SIZE = 8;

function providerLabel(object) {
  if (object.providers == null) return object.partial ? 'Other nodes: lookup incomplete' : 'Other nodes: not checked';
  const count = object.providers;
  const peers = count === 1 ? 'provider' : 'providers';
  return `${count} remote ${peers}${object.partial ? ' (partial)' : ''}${object.selfProvider ? ' · this node also advertised' : ''}`;
}

function confirmationLabel(object) {
  if (object.confirmedCopies == null) {
    return object.confirmationIncomplete ? 'Remote confirmation incomplete' : null;
  }
  const count = object.confirmedCopies;
  return `${count} confirmed remote ${count === 1 ? 'pin' : 'pins'}${object.confirmationIncomplete ? ' (partial)' : ''}`;
}

function cacheLabel(object) {
  if (object.localComplete === true) return 'Fully cached';
  if (object.localRoot === false) return 'Root missing';
  if (object.localComplete === false) return 'Missing linked blocks';
  return object.localRoot ? 'Root cached · full copy unchecked' : 'Cache status unknown';
}

function AvailabilityPage({ changes, onClose, page, lastPage, onPage, repair, startRepair, canRepair }) {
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
  }, [changes, lookup, repair?.finished]);

  const objects = result.availability?.objects || [];
  const pinCount = objects.filter(object => object.pinned === true).length;
  const missingCount = objects.filter(object => object.localComplete === false).length;
  const unknownCount = objects.filter(object => object.localComplete == null || object.pinned == null).length;

  return (
    <PixelDialog portal title='Storage availability' className='commit-form-dialog availability-dialog'
      backdropClassName='change-backdrop' onClose={onClose}>
      {result.availability && (
        <div className='availability-summary'>
          <span title={result.availability.peerId}>This node <code>{result.availability.peerId}</code></span>
          <span>{pinCount} commit {pinCount === 1 ? 'object' : 'objects'} pinned here · {missingCount} incomplete{unknownCount > 0 && ` · ${unknownCount} unknown`} on this page</span>
        </div>
      )}
      {checking && <p role='status'>{lookup.providers ? 'Looking for providers and checking remote pins…' : 'Checking local storage…'}</p>}
      {!checking && result.error && <p role='alert' className='worktree-unstaged'>{result.error}</p>}
      {objects.length > 0 && (
        <ul className='availability-objects'>
          {objects.map(object => (
            <li key={object.cid}>
              <code>{object.cid}</code>
              <span>
                <span>{object.pinned == null ? 'Pin unknown' : object.pinned ? 'Pinned here' : 'Unpinned'}</span>
                <span className={object.localComplete === false ? 'worktree-unstaged' : ''}>
                  {cacheLabel(object)}
                </span>
                <span>{providerLabel(object)}</span>
                {confirmationLabel(object) && <span>{confirmationLabel(object)}</span>}
              </span>
            </li>
          ))}
        </ul>
      )}
      <p className='availability-note'>Provider records are advertisements. StorTor can also ask advertised nodes to confirm their pinned copies.</p>
      {repair && (
        <div className='availability-note' aria-live='polite'>
          {repair.running ? <p>Checking history {repair.checked} / {repair.total}…</p> :
            <p>{repair.fetched} fetched · {repair.cached} already cached · {repair.failures.length} failed</p>}
          {repair.error && <p role='alert' className='worktree-unstaged'>{repair.error}</p>}
          {repair.failures.length > 0 && <details>
            <summary>Objects that could not be fetched</summary>
            <ul>{repair.failures.map(object => (
              <li key={object.cid}><code>{object.cid}</code> {object.error}</li>
            ))}</ul>
          </details>}
        </div>
      )}
      <footer className='availability-actions'>
        <PixelButton disabled={checking} onClick={() => setLookup({ providers: false })}>Recheck local</PixelButton>
        <PixelButton disabled={checking || repair?.running} onClick={() => setLookup({ providers: true })}>Check remote copies</PixelButton>
        {canRepair && <PixelButton primary disabled={repair?.running} onClick={startRepair}>Fetch missing history</PixelButton>}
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

export default function ProjectAvailability({ cids, history = cids, onRepaired }) {
  const [open, setOpen] = useState(false);
  const [page, setPage] = useState(0);
  const [repair, setRepair] = useState(null);
  const repairing = React.useRef(false);

  async function fetchMissingHistory() {
    if (repairing.current || history.length === 0) return;
    repairing.current = true;
    const identifiers = [...new Set(history)];
    let progress = { running: true, total: identifiers.length, checked: 0, fetched: 0, cached: 0, failures: [] };
    setRepair(progress);
    try {
      for (let offset = 0; offset < identifiers.length; offset += PAGE_SIZE) {
        const { objects } = await localAPI('fetch_missing_history', { changes: identifiers.slice(offset, offset + PAGE_SIZE) });
        progress = {
          ...progress,
          checked: progress.checked + objects.length,
          fetched: progress.fetched + objects.filter(object => object.state === 'fetched').length,
          cached: progress.cached + objects.filter(object => object.state === 'cached').length,
          failures: [...progress.failures, ...objects.filter(object => object.state === 'failed')],
        };
        setRepair(progress);
      }
    } catch (error) {
      progress = { ...progress, error: error.message };
    } finally {
      repairing.current = false;
      setRepair({ ...progress, running: false, finished: {} });
    }
    if (progress.fetched > 0 || (!progress.error && progress.failures.length === 0)) onRepaired?.();
  }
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
        <small>{cids.length} commit {cids.length === 1 ? 'object' : 'objects'}</small>
      </header>
      <PixelButton aria-haspopup='dialog' onClick={() => { setPage(0); setOpen(true); }}>Check availability</PixelButton>
      {open && <AvailabilityPage key={pageKey} changes={stableChanges} page={visiblePage} lastPage={lastPage}
        onPage={setPage} onClose={() => setOpen(false)} repair={repair} startRepair={fetchMissingHistory}
        canRepair={history.length > 0} />}
    </PixelPanel>
  );
}
