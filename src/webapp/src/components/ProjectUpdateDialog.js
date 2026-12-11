import React, { useState } from 'react';
import PixelDialog from './PixelDialog';
import { PixelButton } from './PixelUI';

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

export default function ProjectUpdateDialog({ open, projectState = {}, onClose, onChooseResolution, onUpdate }) {
  const { state, conflicts, error } = projectState;
  const [saving, setSaving] = useState(false);
  const files = conflicts?.files || {};
  const folders = conflicts?.folders || [];
  const unresolvedCount = [
    ...Object.values(files).flat(),
    ...folders,
  ].filter(conflict => conflict.action === -1).length;
  if (!open) return null;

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
      title={state === 351 ? 'Resolve conflicts' : state === 354 ? 'Project is up to date' : 'Update project'}
      onClose={onClose}
      className='project-update-dialog'
    >
      {state === 351 ? (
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
          {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
          <footer className='project-update-actions'>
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
        <div className='project-update-status'>
          <p>No conflicts. This project is up to date.</p>
          <PixelButton primary type='button' onClick={onClose}>Done</PixelButton>
        </div>
      )}
    </PixelDialog>
  );
}
