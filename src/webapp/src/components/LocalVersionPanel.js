import { EntranceBox } from './PixelUI';
import React, { useState } from 'react';
import { localAPI } from '../utils/localAPI';
import { PixelButton } from './PixelUI';
import PixelIcon from './PixelIcon';
import ProjectSeeding from './ProjectSeeding';
import './LocalVersionPanel.css';

function shortID(id = '') {
  if (!id) return '';
  return id.length > 24 ? `${id.slice(0, 12)}…${id.slice(-8)}` : id;
}

function sameHistory(left, right) {
  return Array.isArray(left) && Array.isArray(right) &&
    left.length === right.length && left.every((cid, index) => cid === right[index]);
}

export default function LocalVersionPanel({ loading, tracked, repositoryChanges = [], status, projectName, allowClone, onClone }) {
  const [folder, setFolder] = useState('');
  const [seedClone, setSeedClone] = useState(false);
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState('');
  async function act(operation) {
    setBusy(true); setFeedback('');
    try { await operation(); } catch (error) { setFeedback(error.message); }
    finally { setBusy(false); }
  }
  const localChanges = status?.changes;
  const commits = status?.commits || [];
  const latestLocalCommit = commits.at(-1);
  const commitID = latestLocalCommit?.cid || latestLocalCommit?.id || localChanges?.at(-1) || '';
  const commitLabel = latestLocalCommit?.message || (commitID ? 'Checked-out commit' : 'No local commits');
  const clean = !(status?.staged?.length || status?.unstaged?.length || commits.length);
  const inSync = sameHistory(localChanges, repositoryChanges);

  let state = 'checking';
  let stateLabel = 'Checking local version';
  if (!loading && !tracked) {
    state = 'missing';
    stateLabel = 'Not checked out';
  } else if (!loading && status) {
    if (!inSync) {
      state = 'outdated';
      stateLabel = 'Needs update';
    } else if (commits.some(commit => commit.submitted)) {
      state = 'pending';
      stateLabel = 'Awaiting acceptance';
    } else if (!clean) {
      state = 'modified';
      stateLabel = 'Local changes';
    } else {
      state = 'current';
      stateLabel = 'Up to date';
    }
  } else if (!loading && tracked) {
    state = 'unavailable';
    stateLabel = 'Version unavailable';
  }

  return (
    <EntranceBox order={4} className='project-local-version' aria-label='Local version'>
      <header className='project-version-heading'>
        <span className='project-card-kicker'><PixelIcon name='commit' size={18} /> Local version</span>
        <span className={`project-version-state is-${state}`}>{stateLabel}</span>
      </header>
      {commitID ? (
        <div className='project-local-commit'>
          <strong title={commitLabel}>{commitLabel}</strong>
          <code title={commitID}>{shortID(commitID)}</code>
        </div>
      ) : (
        <p className='project-local-empty'>{state === 'missing' ? 'No local checkout.' : 'No local commit found.'}</p>
      )}
      {state === 'missing' && allowClone && repositoryChanges.length > 0 && <form className='local-clone-form' onSubmit={event => {
        event.preventDefault();
        act(async () => {
          await localAPI('download_project', { name: projectName, file_name: projectName, path: folder, changes: repositoryChanges });
          if (seedClone) {
            try { await localAPI('seed_project', { name: projectName }); }
            catch (error) { setFeedback(`Checkout cloned. Seeding could not start: ${error.message}`); }
          }
          await onClone();
        });
      }}>
        <label>Parent folder<input value={folder} onChange={event => setFolder(event.target.value)} placeholder="/home/you/projects" required /></label>
        <button type='button' className='clone-seeding-choice' aria-pressed={seedClone} disabled={busy}
          onClick={() => setSeedClone(value => !value)}>
          <span className='clone-seeding-marker' aria-hidden='true' /><span>Seed after cloning</span><small>{seedClone ? 'On' : 'Off'}</small>
        </button>
        <PixelButton type="submit" disabled={busy || !folder.trim()}>
          {busy && <span className='project-head-spinner' aria-hidden='true' />}{busy ? 'Cloning…' : 'Clone checkout'}
        </PixelButton>
      </form>}
      {tracked && !loading && projectName && <ProjectSeeding key={projectName} name={projectName} />}
      {feedback && <p role="status">{feedback}</p>}
    </EntranceBox>
  );
}
