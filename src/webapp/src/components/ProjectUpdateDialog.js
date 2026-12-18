import React, { useState } from 'react';
import PixelDialog from './PixelDialog';
import { PixelButton } from './PixelUI';
import PixelIcon from './PixelIcon';

const resolutions = [
  [1, 'Incoming'],
  [2, 'Delete'],
  [3, 'Keep local'],
];

function ResolutionPicker({ value, onChange }) {
  return (
    <div className='conflict-resolution-picker' role='group' aria-label='Conflict resolution'>
      {resolutions.map(([action, label]) => (
        <button
          key={action}
          type='button'
          aria-pressed={value === action}
          className={value === action ? 'is-selected' : ''}
          onClick={() => onChange(action)}
        >
          {label}
        </button>
      ))}
    </div>
  );
}

export default function ProjectUpdateDialog({ open, projectState = {}, onClose, onChooseResolution, onUpdate, onSync }) {
  const { state, conflicts, error, loading, incomingCount = 0, aheadCount = 0, stagedCount = 0, unstagedCount = 0, syncMessage } = projectState;
  const [saving, setSaving] = useState(false);
  const files = conflicts?.files || {};
  const folders = conflicts?.folders || [];
  const unresolvedCount = [
    ...Object.values(files).flat(),
    ...folders,
  ].filter(conflict => conflict.action === -1).length;
  if (!open) return null;

  async function sync() {
    if (saving) return;
    setSaving(true);
    try { await onSync(); }
    catch (_) { /* The page records and displays the sync error. */ }
    finally { setSaving(false); }
  }

  async function submitUpdate() {
    if (saving || unresolvedCount > 0) return;
    setSaving(true);
    try {
      await onUpdate();
    } finally {
      setSaving(false);
    }
  }

  return (
    <PixelDialog
      title='Sync project'
      onClose={onClose}
      className='project-update-dialog'
    >
      <div className='sync-summary'>
        <div><PixelIcon name='next' size={17} /><strong>{incomingCount}</strong><span>incoming</span></div>
        <div><PixelIcon name='commit' size={17} /><strong>{aheadCount}</strong><span>local commits</span></div>
        <div><PixelIcon name='folder' size={17} /><strong>{stagedCount + unstagedCount}</strong><span>uncommitted files</span></div>
      </div>
      {syncMessage && <div role='status' className='sync-message'>
        <PixelIcon name='check' size={16} />
        <span>{syncMessage}</span>
      </div>}
      {!loading && projectState.tracked === false && <p role='status'>This folder is not checked out locally. Clone or check out the project to sync files.</p>}
      {loading ? <div className='project-update-status' role='status'><span className='project-head-spinner' />Checking project…</div> : state === 351 ? (
        <>
          <div className='conflict-groups'>
            {Object.entries(files).map(([folder, entries]) => (
              <section className='conflict-group' key={folder}>
                <h3>{folder || 'Project root'}</h3>
                {entries.map(({ filename, action }, index) => (
                  <div className='conflict-row' key={`${folder}/${filename}`}>
                    <span title={filename}>{filename}</span>
                    <ResolutionPicker
                      value={action}
                      onChange={choice => onChooseResolution(folder, index, choice)}
                    />
                  </div>
                ))}
              </section>
            ))}
            {folders.map(({ foldername, action }, index) => (
              <div className='conflict-row conflict-folder-row' key={foldername}>
                <span title={`${foldername}/`}>{foldername}/</span>
                <ResolutionPicker
                  value={action}
                  onChange={choice => onChooseResolution(null, index, choice)}
                />
              </div>
            ))}
          </div>
          {unresolvedCount > 0 && <small className='conflict-pending-count'>{unresolvedCount} unresolved</small>}
          {error && <div role='alert' className='sync-message is-error'><PixelIcon name='warning' size={16} /><span>{error}</span></div>}
          <footer className='project-update-actions'>
            {onSync && projectState.tracked !== false && <PixelButton type='button' disabled={saving} onClick={sync}>
              <PixelIcon name='rebase' size={16} />Sync and review
            </PixelButton>}
            <PixelButton type='button' onClick={onClose}>Cancel</PixelButton>
            <PixelButton primary type='button' disabled={saving || unresolvedCount > 0} onClick={submitUpdate}>
              {saving ? 'Updating…' : 'Apply update'}
            </PixelButton>
          </footer>
        </>
      ) : error ? (
        <div className='project-update-status'>
          <p role='alert' className='worktree-unstaged'>{error}</p>
          <PixelButton type='button' onClick={onClose}>Close</PixelButton>
        </div>
      ) : (
        <div className='sync-empty-state' role='status'>
          <span className='sync-empty-icon'><PixelIcon name={state === 354 ? 'check' : 'rebase'} size={22} /></span>
          <div className='sync-empty-copy'>
            <strong>{state === 354 ? 'You’re up to date' : 'Ready to sync'}</strong>
            <span>{state === 354
              ? 'No incoming changes. Your local checkout is current.'
              : 'Check for accepted updates and send your next local commit for review.'}</span>
          </div>
          <div className='sync-empty-actions'>
            {onSync && projectState.tracked !== false && <PixelButton primary type='button' disabled={saving} onClick={sync}>
              <PixelIcon name='rebase' size={16} />{saving ? 'Syncing…' : 'Sync now'}
            </PixelButton>}
            <PixelButton type='button' onClick={onClose}>Close</PixelButton>
          </div>
        </div>
      )}
    </PixelDialog>
  );
}
