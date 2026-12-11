import React, { useEffect, useState } from 'react';
import PixelDialog from './PixelDialog';
import { PixelButton } from './PixelUI';
import PixelIcon from './PixelIcon';
import AddressAvatar from './AddressAvatar';

function shortCID(cid) {
  const value = String(cid || '');
  return value.length > 24 ? `${value.slice(0, 12)}…${value.slice(-8)}` : value;
}

export default function ProjectHistoryDialog({
  open,
  onClose,
  changes = [],
  reviewWorkflow,
  onPreview,
  onVoteRemoval,
  onAcceptRemoval,
  onOpenAuthor,
  onDownload,
}) {
  const commitChanges = Array.isArray(changes) ? changes : [];
  const [selectedCID, setSelectedCID] = useState('');
  const [downloadOpen, setDownloadOpen] = useState(false);
  const [targetPath, setTargetPath] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) {
      setSelectedCID('');
      setDownloadOpen(false);
      setTargetPath('');
      setError('');
    }
  }, [open]);

  if (!open) return null;

  async function run(action) {
    setBusy(true);
    setError('');
    try {
      await action();
    } catch (actionError) {
      setError(actionError.reason || actionError.message || 'The action failed.');
    } finally {
      setBusy(false);
    }
  }

  async function download(event) {
    event.preventDefault();
    if (!targetPath.trim() || busy) return;
    setBusy(true);
    setError('');
    try {
      await onDownload(targetPath.trim());
      onClose();
    } catch (actionError) {
      setError(actionError.reason || actionError.message || 'Could not download the project.');
    } finally {
      setBusy(false);
    }
  }

  return (
    <PixelDialog title='History' onClose={onClose} className='project-history-dialog'>
      <div className='project-history-content'>
        {commitChanges.length === 0 ? (
          <p className='history-empty-state'>No commits yet.</p>
        ) : (
          <ol className='history-commit-list'>
            {commitChanges.map((change, index) => {
              const selected = selectedCID === change.cid;
              const removalPercent = Number(change.votesToRemove) || 0;
              return (
                <li key={change.cid} className={selected ? 'is-expanded' : ''}>
                  <button
                    type='button'
                    className='history-commit-row'
                    aria-expanded={selected}
                    onClick={() => setSelectedCID(selected ? '' : change.cid)}
                  >
                    <PixelIcon name='commit' size={18} />
                    <code>{shortCID(change.cid)}</code>
                    {!reviewWorkflow && <span className='history-removal-meter'>{removalPercent.toFixed(1)}% removal</span>}
                    <PixelIcon name={selected ? 'previous' : 'next'} size={15} className='history-row-chevron' />
                  </button>
                  {selected && (
                    <div className='history-commit-details'>
                      <div className='history-commit-full-hash'>
                        <span>Commit</span><code>{change.cid}</code>
                      </div>
                      {change.changeMaker && (
                        <button type='button' className='history-author' disabled={!onOpenAuthor} onClick={() => onOpenAuthor?.(change.changeMaker)}>
                          <AddressAvatar address={change.changeMaker} size={28} />
                          <span>{change.changeMaker.slice(0, 8)}…{change.changeMaker.slice(-5)}</span>
                        </button>
                      )}
                      <div className='history-row-actions'>
                          <PixelButton type='button' disabled={!onPreview || busy} onClick={() => onPreview?.(index)}>
                          <PixelIcon name='project' size={16} /> Preview
                        </PixelButton>
                        {!reviewWorkflow && (
                          <>
                            <PixelButton type='button' disabled={busy} onClick={() => run(() => onVoteRemoval(change))}>
                              {change.voted ? 'Remove vote' : 'Vote removal'}
                            </PixelButton>
                            {removalPercent > 50 && (
                              <PixelButton type='button' disabled={busy} className='history-accept-action'
                                onClick={() => run(() => onAcceptRemoval(change))}>
                                Accept removal
                              </PixelButton>
                            )}
                          </>
                        )}
                      </div>
                    </div>
                  )}
                </li>
              );
            })}
          </ol>
        )}

        {error && <p className='history-action-error' role='alert'>{error}</p>}

        {downloadOpen && onDownload ? (
          <form className='history-download-form' onSubmit={download}>
            <label htmlFor='history-download-path'>Download folder</label>
            <input id='history-download-path' autoFocus value={targetPath}
              onChange={event => setTargetPath(event.target.value)} placeholder='/home/you/project' />
            <div className='history-row-actions'>
              <PixelButton type='button' disabled={busy} onClick={() => { setDownloadOpen(false); setError(''); }}>Cancel</PixelButton>
              <PixelButton primary type='submit' disabled={busy || !targetPath.trim()}>
                {busy ? 'Downloading…' : 'Download'}
              </PixelButton>
            </div>
          </form>
        ) : onDownload ? (
          <footer className='history-dialog-footer'>
            <PixelButton type='button' onClick={() => { setDownloadOpen(true); setError(''); }}>
              <PixelIcon name='folder' size={16} /> Download project
            </PixelButton>
          </footer>
        ) : null}
      </div>
    </PixelDialog>
  );
}
