import { PixelPanel, PixelButton } from './PixelUI';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import { localAPI } from '../utils/localAPI';
import { historyHash } from '../utils/historyHash';
import { useWallet } from '../utils/WalletContext';
import RebaseDialog from './RebaseDialog';
import PixelDialog from './PixelDialog';
import PixelIcon from './PixelIcon';
import ChangeTree, { buildTree } from './ChangeTree';
import UnifiedDiff from './UnifiedDiff';

export default function WorktreePanel({ name, refreshKey, contract, onPublish, onUpdate }) {
  const { account } = useWallet();
  const reduceMotion = useReducedMotion();
  const reviewWorkflow = typeof contract?.proposeBranchCommit === 'function';
  const [canPropose, setCanPropose] = useState(false);
  const [worktree, setWorktree] = useState(null);
  const [acceptedChanges, setAcceptedChanges] = useState(null);
  const [message, setMessage] = useState('');
  const [description, setDescription] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [commitDialog, setCommitDialog] = useState(false);
  const [amendCommit, setAmendCommit] = useState(false);
  const [choosing, setChoosing] = useState(false);
  const [backup, setBackup] = useState('');
  const [diffView, setDiffView] = useState(null);

  const refresh = useCallback(async () => {
    try {
      const snapshot = await localAPI('worktree_status', { name });
      setWorktree(snapshot);
      if (snapshot.tracked && contract) {
        setAcceptedChanges(await contract.getChangesOrProposals(name, true));
        if (reviewWorkflow) {
          if (!name.includes('@')) {
            const tokens = await contract.getBalance(account, name);
            setCanPropose(Number(tokens) > 0);
          } else {
            const maintainer = await contract.branchMaintainer(name);
            setCanPropose(maintainer.toLowerCase() === account?.toLowerCase());
          }
        }
      }
    } catch (error) {
      setError(error.message);
    }
  }, [name, contract, account, reviewWorkflow]);

  useEffect(() => {
    refresh();
    window.addEventListener('focus', refresh);
    return () => window.removeEventListener('focus', refresh);
  }, [refresh, refreshKey]);

  const run = async action => {
    setBusy(true);
    setError('');
    try {
      await action();
      await refresh();
      return true;
    } catch (error) {
      setError(error.reason || error.message);
      return false;
    } finally {
      setBusy(false);
    }
  };

  async function publish(commit) {
    const changes = await contract.getChangesOrProposals(name, true);
    const { ipfsCID } = await localAPI('publish_commit', { name, commit_id: commit.id, changes });
    const proposals = await contract.getChangesOrProposals(name, false);
    if (!proposals.includes(ipfsCID) && !changes.includes(ipfsCID)) {
      const transaction = reviewWorkflow
        ? await contract.proposeBranchCommit(name, ipfsCID, historyHash(changes))
        : await contract.uploadChangeProposal(ipfsCID, name);
      await transaction.wait();
    }
    await localAPI('confirm_commit', { name, commit_id: commit.id, patch: ipfsCID });
    await onPublish();
  }

  async function commitStaged(amend = false) {
    await localAPI('commit_changes', { name, commit_message: message, description, amend });
    setMessage('');
    setDescription('');
  }

  async function submitCommit(event) {
    event.preventDefault();
    if (await run(() => commitStaged(amendCommit))) setCommitDialog(false);
  }

  async function showDiff(paths, staged) {
    setBusy(true);
    setError('');
    try {
      const result = await localAPI('worktree_diff', { name, paths, staged });
      setDiffView({ title: staged ? 'Staged diff' : 'Unstaged diff', files: result.files || [] });
    } catch (error) {
      setError(error.message || 'Could not load diff.');
    } finally {
      setBusy(false);
    }
  }

  const status = worktree?.status;
  const staged = useMemo(() => buildTree(status?.staged), [status?.staged]);
  const unstaged = useMemo(() => buildTree(status?.unstaged), [status?.unstaged]);

  function startCommit() {
    setChoosing(false);
    setAmendCommit(false);
    setCommitDialog(true);
  }
  const needsUpdate = status && acceptedChanges && (
    acceptedChanges.length !== status.changes.length ||
    acceptedChanges.some((cid, index) => cid !== status.changes[index])
  );
  const lastCommit = status?.commits.at(-1);
  const nextAlreadyAccepted = status?.commits[0]?.cid && acceptedChanges?.includes(status.commits[0].cid);

  return (
    <PixelPanel>
      <div className='worktree-heading'>
        <h2><PixelIcon name='branch' size={23} /> Working tree</h2>
      </div>
      {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
      {!worktree && !error && <p role='status'>Checking local changes…</p>}
      {worktree && !worktree.tracked && <p className='worktree-compact-status'>Not checked out locally.</p>}
      {status?.rebase && contract && <>
        <p>Rebasing onto {status.rebase.onto} · {status.rebase.step}/{status.rebase.total}</p>
        <RebaseDialog key={name} name={name} branches={[name]} contract={contract} resume onChange={refresh} />
      </>}
      {status && !status.rebase && (
        <motion.div className='worktree-loaded-content'
          initial={reduceMotion ? false : { opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }}
          transition={reduceMotion ? { duration: 0 } : { duration: 0.44, ease: [0.25, 0.1, 0.25, 1] }}>
          <button type='button' className='change-summary' aria-haspopup='dialog' onClick={() => { setDiffView(null); setChoosing(true); }}>
            <span><PixelIcon name='folder' size={18} /> Choose files</span>
            <span className='is-unstaged'>{unstaged.leaves.length} unstaged</span>
            <span className='is-staged'>{staged.leaves.length} staged</span>
            <PixelIcon name='next' size={13} />
          </button>
          <div className='worktree-actions worktree-commit-actions'>
            <PixelButton primary type='button' disabled={busy || !status.staged.length}
              onClick={startCommit}>
              Commit staged ({staged.leaves.length})
            </PixelButton>
            {lastCommit && !lastCommit.cid && (
              <PixelButton type='button' disabled={busy || !status.staged.length}
                onClick={() => { setAmendCommit(true); setMessage(lastCommit.message || ''); setDescription(lastCommit.description || ''); setCommitDialog(true); }}>
                Add to last commit
              </PixelButton>
            )}
          </div>
          {needsUpdate && (
            <div className='worktree-actions'>
              <span>{nextAlreadyAccepted ? 'A local commit was accepted.' : 'There are incoming changes.'}</span>
              <PixelButton type='button' disabled={busy} onClick={() => run(onUpdate)}>Update checkout</PixelButton>
            </div>
          )}
          <section className='worktree-list'>
            <h3 className='panel-subheading'><PixelIcon name='commit' size={18} /> Local commits <small>({status.commits.length})</small></h3>
            {reviewWorkflow && !canPropose && (
              <small className='worktree-permission-note'>{name.includes('@') ? 'Maintainer only' : 'Project token holders only'}</small>
            )}
            <ul className='local-commit-list'>
              {status.commits.map((commit, index) => (
                <li className={`worktree-commit${commit.submitted ? ' is-submitted' : ''}`} key={commit.id}>
                  <div className='worktree-commit-copy'>
                    <strong>{commit.message || 'Untitled commit'}</strong>
                    {commit.description && <small className='worktree-commit-description'>{commit.description}</small>}
                    {commit.cid && <code className='worktree-commit-cid' title={commit.cid}>{commit.cid}</code>}
                  </div>
                  <div className='worktree-commit-action'>
                  {commit.submitted ? <small className='worktree-commit-status'>Awaiting acceptance</small> : contract && (!reviewWorkflow || canPropose) && (
                    <PixelButton type='button' disabled={busy || index !== 0 || needsUpdate}
                      onClick={() => run(() => publish(commit))}>
                      {reviewWorkflow ? 'Request commit review' : 'Propose commit'}
                    </PixelButton>
                  )}
                  </div>
                </li>
              ))}
            </ul>
            {(status.commits.length > 0 || status.staged.length > 0) && (
              <PixelButton type='button' disabled={busy} onClick={() => {
                if (window.confirm('Return local commits and staging to unstaged changes? Your working files and on-chain proposals will be kept.')) {
                  run(() => localAPI('reset_local', { name }));
                }
              }}>Return local changes to unstaged</PixelButton>
            )}
          </section>
        </motion.div>
      )}
      {choosing && status && (
        <PixelDialog portal title={diffView?.title || 'Choose files'} className='change-dialog'
          backdropClassName='change-backdrop'
          onClose={() => diffView ? setDiffView(null) : setChoosing(false)}>
          {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
          {backup && <p role='status'>Recovery copy: <code>{backup}</code></p>}
          <div className='change-columns' hidden={Boolean(diffView)}>
            <ChangeTree
              title='Unstaged' tree={unstaged} action='Stage' busy={busy}
              onDiff={paths => showDiff(paths, false)}
              onDiscard={paths => {
                if (!window.confirm(`Discard unstaged changes for ${paths.join(', ')} and restore the staged version?`)) return;
                run(async () => {
                  const result = await localAPI('restore_worktree', { name, paths });
                  setBackup(result.backup || '');
                });
              }}
              onApply={(paths, all) => run(() => localAPI('stage_changes', { name, paths, all }))}
            />
            <ChangeTree
              title='Staged' tree={staged} action='Unstage' busy={busy} staged
              onDiff={paths => showDiff(paths, true)}
              onApply={(paths, all) => run(() => localAPI('stage_changes', { name, paths, all, unstage: true }))}
            />
          </div>
          {diffView && <div className='change-diff'><UnifiedDiff files={diffView.files} /></div>}
          <footer>
            {diffView ? (
              <PixelButton onClick={() => setDiffView(null)}>Back to files</PixelButton>
            ) : (
              <>
                <PixelButton onClick={() => setChoosing(false)}>Done</PixelButton>
                <PixelButton primary disabled={busy || !staged.leaves.length} onClick={startCommit}>
                  Commit staged ({staged.leaves.length})
                </PixelButton>
              </>
            )}
          </footer>
        </PixelDialog>
      )}
      {commitDialog && (
        <PixelDialog portal backdropClassName='change-backdrop' className='commit-form-dialog'
          title={amendCommit ? 'Add to last commit' : 'Commit staged changes'} onClose={() => setCommitDialog(false)}>
          <form className='pixel-dialog-form' onSubmit={submitCommit}>
            <label>Title
              <input autoFocus required aria-label='Commit title' placeholder='Commit title' value={message}
                onChange={event => setMessage(event.target.value)} maxLength={1024} />
            </label>
            <label>Description <span>(optional)</span>
              <textarea aria-label='Commit description' placeholder='What changed?' value={description}
                onChange={event => setDescription(event.target.value)} maxLength={8192} />
            </label>
            <div className='worktree-actions'>
              <PixelButton type='button' onClick={() => setCommitDialog(false)}>Cancel</PixelButton>
              <PixelButton primary type='submit' disabled={busy || !message.trim()}>
                {amendCommit ? 'Update commit' : 'Create commit'}
              </PixelButton>
            </div>
          </form>
        </PixelDialog>
      )}
    </PixelPanel>
  );
}
