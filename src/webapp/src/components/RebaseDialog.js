import { isPrivateProject, privateLabel } from '../utils/privateProjects';
import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import PixelIcon from './PixelIcon';
import PixelDialog from './PixelDialog';
import { PixelButton } from './PixelUI';
import { localAPI } from '../utils/localAPI';
import { historyHash } from '../utils/historyHash';
import '../css/rebase.css';

function branchLabel(branch) {
  return branch.includes('@') && isPrivateProject(branch) ? privateLabel(branch) : branch.split('@')[1] || 'main';
}

function Reflog({ revisions, busy, onRestore }) {
  if (!revisions?.length) return null;
  return (
    <details className='rebase-reflog'>
      <summary><PixelIcon name='clock' size={16} /> Reflog ({revisions.length})</summary>
      <ul className='rebase-list'>
        {revisions.map((revision, i) => (
          <li key={revision.at}>
            <div>{revision.reason}<time dateTime={revision.at}>{new Date(revision.at).toLocaleString()}</time></div>
            <PixelButton disabled={busy} onClick={() => onRestore(i + 1)}>Restore</PixelButton>
          </li>
        ))}
      </ul>
    </details>
  );
}

export default function RebaseDialog({ name, branches, contract, resume, onChange, disabled }) {
  const [open, setOpen] = useState(false);
  const [onto, setOnto] = useState(branches[0]);
  const [snapshot, setSnapshot] = useState(null);
  const [result, setResult] = useState(null);
  const [choices, setChoices] = useState({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const progress = result?.progress;
  const history = branch => contract.getChangesOrProposals(branch, true);

  async function run(action, params = {}) {
    setBusy(true);
    setError('');
    try {
      if (action === 'preview') {
        if (onto !== name && typeof contract.proposeRebase !== 'function') {
          throw new Error('This deployment only supports rebasing local commits onto the current branch.');
        }
        const changes = await history(name);
        params = { changes, source_branch: onto, source_changes: onto === name ? changes : await history(onto) };
      }
      if (action === 'continue') {
        params = progress.ready ? { changes: await history(name) } : { choices };
      }
      if (action === 'publish' && typeof contract.proposeRebase !== 'function') {
        throw new Error('This deployment does not support rebase reviews.');
      }
      const { result: next } = await localAPI('rebase', { name, rebase_action: action, ...params });
      setSnapshot(action === 'preview' && next.can_start ? params : null);
      setChoices({});
      setResult(action === 'status' ? { ...next, message: '' } : next);
      if (next.proposal) {
        const p = next.proposal;
        const pending = await contract.getChangesOrProposals(name, false);
        if (!pending.includes(p.cid)) {
          const tx = await contract.proposeRebase(p.branch, p.onto, p.cid, p.rewritten,
            historyHash(p.original), historyHash(p.base));
          await tx.wait();
        }
        setResult({ ...next, message: 'Submitted for review. Continue after approval.' });
      }
      if (!['status', 'preview'].includes(action)) onChange?.();
    } catch (err) {
      setError(err.reason || err.message);
    } finally {
      setBusy(false);
    }
  }

  function show() {
    setOpen(true);
    setResult(null);
    setChoices({});
    setSnapshot(null);
    run('status');
  }

  const phase = !result ? 'loading' : progress ? (progress.ready ? 'ready' : 'resolve') : snapshot ? 'preview' : 'choose';
  const showMessage = result?.message && !snapshot && (!progress || result.proposal);

  return <>
    <PixelButton type='button' aria-haspopup='dialog' disabled={disabled} onClick={show}>
      {!resume && <PixelIcon name='rebase' size={16} />}
      {resume ? 'Resume rebase' : 'Rebase'}
    </PixelButton>
    {open && <PixelDialog portal backdropClassName='change-backdrop' className='commit-form-dialog rebase-dialog'
      title='Rebase' onClose={() => !busy && setOpen(false)}>
      <div key={phase} className='pixel-dialog-form rebase-body' aria-busy={busy}>
        <div className='branch-origin'>
          <PixelIcon name='rebase' size={18} />
          <strong>{privateLabel(name.split('@')[0])}</strong> / {branchLabel(name)}
          {progress && <><PixelIcon name='next' size={14} /><strong>{branchLabel(progress.onto)}</strong></>}
        </div>

        {result && !progress && <>
          <div className='rebase-target'>
            <label htmlFor='rebase-target'>Rebase onto</label>
            <div className='branch-name-row'>
              <select id='rebase-target' value={onto} disabled={busy} onChange={event => {
                setOnto(event.target.value);
                setSnapshot(null);
                setResult({ log: result.log });
                setError('');
              }}>
                {branches.map(branch => <option key={branch} value={branch}>
                  {branchLabel(branch)}{branch === name ? ' · latest accepted' : ''}
                </option>)}
              </select>
              <PixelButton primary={!snapshot} disabled={busy} onClick={() => run('preview')}>Preview</PixelButton>
            </div>
          </div>
          {result.preview?.length > 0 && <ol className='rebase-list'>
            {result.preview.map((title, i) => <li key={i}><PixelIcon name='commit' size={16} />{title}</li>)}
          </ol>}
          {snapshot && <div className='rebase-preview-footer'>
            <small>{result.message}</small>
            <PixelButton primary disabled={busy} onClick={() => run('start', snapshot)}>Start rebase</PixelButton>
          </div>}
          <Reflog revisions={result.log} busy={busy} onRestore={revision => run('restore', { revision })} />
        </>}

        {progress && <>
          <div className='rebase-progress'>
            <span>{progress.ready ? 'Ready for review' : 'Resolve conflicts'}</span>
            <span>{progress.step}/{progress.total} replayed</span>
            <progress aria-label='Commits replayed' max={progress.total || 1} value={progress.total ? progress.step : 1} />
          </div>
          {progress.title && <div className='rebase-commit'><PixelIcon name='commit' size={16} />{progress.title}</div>}
          {progress.conflicts?.length > 0 && <ul className='rebase-list'>
            {progress.conflicts.map(path => <li key={path}>
              <label className='rebase-conflict'>
                <span>{path.split('/').map((part, i) => (
                  <React.Fragment key={i}>{i > 0 && <>/<wbr /></>}{part}</React.Fragment>
                ))}</span>
                <select aria-label={path} value={choices[path] || ''} disabled={busy}
                  onChange={event => setChoices({ ...choices, [path]: event.target.value })}>
                  <option value=''>Resolve…</option>
                  <option value='ours'>Keep new base</option>
                  <option value='theirs'>Use replayed file</option>
                  <option value='manual'>Use edited local file</option>
                </select>
              </label>
            </li>)}
          </ul>}
          <div className='worktree-actions'>
            <PixelButton className='rebase-abort' disabled={busy} onClick={() => run('abort')}>Abort locally</PixelButton>
            {progress.ready
              ? <PixelButton disabled={busy} onClick={() => run('publish')}>Request review</PixelButton>
              : <PixelButton disabled={busy} onClick={() => run('skip')}>Skip commit</PixelButton>}
            <PixelButton primary disabled={busy || progress.conflicts?.some(path => !choices[path])}
              onClick={() => run('continue')}>Continue</PixelButton>
          </div>
          {progress.ready && <Link to={'/project/' + encodeURIComponent(name) + '/development'}
            onClick={() => setOpen(false)}>Pending approvals <PixelIcon name='next' size={14} /></Link>}
          <small>Aborting restores your checkout. A submitted review stays on-chain.</small>
        </>}
        {error && <span role='alert' className='worktree-unstaged'>{error}</span>}
        {(busy || showMessage) && <span role='status'>
          {busy ? <><span className='project-head-spinner' /> Working…</> : result.message}
        </span>}
      </div>
    </PixelDialog>}
  </>;
}
