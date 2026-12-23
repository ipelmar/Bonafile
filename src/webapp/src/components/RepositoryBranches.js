import { isPrivateProject, privateLabel, rememberPrivateLabel } from '../utils/privateProjects';
import { PixelPanel, PixelButton } from './PixelUI';
import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { localAPI } from '../utils/localAPI';
import { historyHash } from '../utils/historyHash';
import MergeFileVersions from './MergeFileVersions';
import PixelDialog from './PixelDialog';
import RebaseDialog from './RebaseDialog';
import PixelIcon from './PixelIcon';

const validName = name => /^[a-z0-9_ .-]{1,60}$/i.test(name) && !name.startsWith('.');

export default function RepositoryBranches({ contract, projectName }) {
  const navigate = useNavigate();
  const [repository, setRepository] = useState(null);
  const [selectedBranch, setSelectedBranch] = useState(projectName);
  const [action, setAction] = useState(null);
  const [newName, setNewName] = useState('');
  const fork = action === 'fork';
  const [mergeDirection, setMergeDirection] = useState('incoming');
  const [mergeSource, setMergeSource] = useState('');
  const [resolution, setResolution] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const supported = typeof contract?.getBranches === 'function';
  useEffect(() => {
    if (!supported) return;
    let active = true;
    setRepository(null);
    setSelectedBranch(projectName);
    setError('');
    const originRequest = typeof contract.getOrigin === 'function'
      ? contract.getOrigin(projectName).catch(() => ({ repository: projectName, source: '', sourceHead: '', isFork: false }))
      : Promise.resolve({ repository: projectName, source: '', sourceHead: '', isFork: false });
    Promise.all([originRequest, contract.getBranches(projectName).catch(() => [])])
      .then(async ([origin, returnedBranches]) => {
        const branches = [...new Set(returnedBranches)].filter(name => name !== origin.repository);
        await Promise.all([origin.repository, origin.source, ...branches].filter(isPrivateProject).map(async name => {
          try {
            const { label } = await localAPI('private_label', { name });
            rememberPrivateLabel(name, label);
          } catch (_) { /* An unavailable label retains its private placeholder. */ }
        }));
        if (active) setRepository({ origin, branches });
      })
      .catch(error => {
        if (active) setError(error.reason || error.message);
      });
    return () => { active = false; };
  }, [contract, projectName, supported]);

  if (!supported) return null;

  const open = name => navigate(`/project/${encodeURIComponent(name)}`);

  function selectAction(next) {
    if (busy) return;
    setError('');
    setNewName('');
    setAction(next);
  }

  async function create(event) {
    event.preventDefault();
    const name = newName.trim();
    if (!validName(name)) {
      setError('Use 1–60 letters, numbers, spaces, dashes, underscores, or dots.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const label = isPrivateProject(projectName)
        ? (await localAPI('create_private_label', { name, repository: fork })).name
        : name;
      const transaction = fork
        ? await contract.forkProject(projectName, label)
        : await contract.createBranch(projectName, label);
      await transaction.wait();
      const createdName = fork ? label : `${repository.origin.repository}@${label}`;
      if (!fork) {
        const changes = await contract.getChangesOrProposals(createdName, true);
        await localAPI('checkout_branch', { current_name: projectName, name: createdName, changes });
      }
      setAction(null);
      open(createdName);
    } catch (error) {
      setError(error.reason || error.message);
    } finally {
      setBusy(false);
    }
  }

  async function proposeMerge(event) {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      const source = mergeDirection === 'incoming' ? mergeSource : projectName;
      const target = mergeDirection === 'incoming' ? projectName : mergeSource;
      const [changes, sourceChanges] = await Promise.all([
        contract.getChangesOrProposals(target, true),
        contract.getChangesOrProposals(source, true),
      ]);
      const reviewWorkflow = typeof contract.proposeMerge === 'function';
      const sourceHash = historyHash(sourceChanges);
      const targetHash = historyHash(changes);
      if (resolution && (resolution.sourceHash !== sourceHash || resolution.targetHash !== targetHash || resolution.target !== target || resolution.source !== source)) {
        setResolution(null);
        throw new Error('A branch changed. Request review again to compare its latest revision.');
      }
      if (resolution && !reviewWorkflow) throw new Error('This contract cannot submit a guarded merge.');
      let mergeBase = [];
      if (reviewWorkflow) {
        const checkpoint = await contract.getMergeCheckpoint(target, source);
        const prefix = sourceChanges.slice(0, Number(checkpoint.sourceLength));
        if (changes.includes(checkpoint.mergeCID) && historyHash(prefix) === checkpoint.sourceHash) {
          mergeBase = prefix;
        }
      }
      const { ipfsCID, conflict_paths: paths, editable_paths: editable } = await localAPI('create_merge_patch', {
        name: target, inspect_conflicts: true, choices: resolution?.choices, edits: resolution?.edits,
        changes, source_changes: sourceChanges, merge_base: mergeBase,
        source_hash: sourceHash, target_hash: targetHash, source_branch: source,
        commit_message: `Merge ${source} into ${target}`,
        description: `Merge the accepted changes from ${source} into ${target}.`,
      });
      if (paths) {
        let common = 0;
        while (common < changes.length && common < sourceChanges.length && changes[common] === sourceChanges[common]) common++;
        const versions = { Base: sourceChanges.slice(0, Math.max(common, mergeBase.length)), Target: changes, Source: sourceChanges };
        setResolution({ source, target, sourceHash, targetHash, versions, paths, editable: editable || [], choices: {}, edits: {} });
        return;
      }
      const proposed = await contract.getChangesOrProposals(target, false);
      if (!proposed.includes(ipfsCID)) {
        const transaction = reviewWorkflow
          ? await contract.proposeMerge({ source, target, cid: ipfsCID, sourceHash, targetHash })
          : await contract.uploadChangeProposal(ipfsCID, target);
        await transaction.wait();
      }
      navigate(`/project/${encodeURIComponent(target)}/development`);
    } catch (error) {
      setError(error.reason || error.message);
    } finally {
      setBusy(false);
    }
  }

  async function checkoutSelectedBranch() {
    if (!selectedBranch || selectedBranch === projectName) return;
    setBusy(true);
    setError('');
    try {
      const changes = await contract.getChangesOrProposals(selectedBranch, true);
      await localAPI('checkout_branch', { current_name: projectName, name: selectedBranch, changes });
      open(selectedBranch);
    } catch (error) {
      setError(error.reason || error.message);
    } finally {
      setBusy(false);
    }
  }

  if (!repository) return error ? <p role='alert' className='worktree-unstaged'>{error}</p> : null;
  const { origin, branches } = repository;
  const mergeSources = [...new Set([origin.repository, ...branches, origin.source])]
    .filter(name => name && name !== projectName);
  const currentBranchLabel = projectName === origin.repository
    ? 'main'
    : isPrivateProject(projectName) ? privateLabel(projectName) : projectName.slice(origin.repository.length + 1);

  return (
    <PixelPanel order={3} className='repository-branches' aria-label='Branches'>
      <div className='branch-dashboard-heading'>
        <h2><PixelIcon name='branch' size={21} /> Branches</h2>
        <span className='branch-current-label'>On <strong>{currentBranchLabel}</strong></span>
      </div>
      <div className='branch-checkout-row'>
        <select id='repository-branch' aria-label='Choose branch' value={selectedBranch} onChange={event => setSelectedBranch(event.target.value)}>
          <option value={origin.repository}>main</option>
          {branches.map(name => (
            <option key={name} value={name}>{isPrivateProject(name) ? privateLabel(name) : name.slice(origin.repository.length + 1)}</option>
          ))}
        </select>
        <PixelButton primary type='button' disabled={busy || selectedBranch === projectName} onClick={checkoutSelectedBranch}>
          Checkout
        </PixelButton>
        {origin.source && (
          <button type='button' className='branch-source-link' onClick={() => open(origin.source)}>
            <PixelIcon name={origin.isFork ? 'fork' : 'branch'} size={16} />
            {origin.isFork ? 'Forked from' : 'Based on'} {privateLabel(origin.source)}
          </button>
        )}
      </div>
      <div className='branch-tools' role='group' aria-label='Branch actions'>
        <PixelButton aria-haspopup='dialog' disabled={busy} onClick={() => selectAction('branch')}>
          <PixelIcon name='branch' size={16} /> New branch
        </PixelButton>
        <PixelButton aria-haspopup='dialog' disabled={busy} onClick={() => selectAction('fork')}>
          <PixelIcon name='fork' size={16} /> Fork
        </PixelButton>
        <RebaseDialog key={projectName} name={projectName} branches={[origin.repository, ...branches]} contract={contract} disabled={busy} />
      </div>
      {action && (
        <PixelDialog portal backdropClassName='change-backdrop' className='commit-form-dialog branch-name-dialog'
          title={fork ? 'Fork repository' : 'New branch'} onClose={() => selectAction(null)}>
          <form className='pixel-dialog-form' onSubmit={create}>
            <div className='branch-origin'>
              <PixelIcon name={fork ? 'fork' : 'branch'} size={18} />
              <span>From</span> <strong>{privateLabel(origin.repository)}</strong> / {currentBranchLabel}
            </div>
            <div className='branch-name-row'>
              <input autoFocus aria-label={fork ? 'Fork repository name' : 'New branch name'}
                placeholder={fork ? 'Repository name' : 'Branch name'} value={newName}
                onChange={event => { setNewName(event.target.value); setError(''); }}
                disabled={busy} maxLength={60} required />
              <PixelButton primary type='submit' disabled={busy || !newName.trim()}>
                {busy ? 'Waiting…' : fork ? 'Fork' : 'Create'}
              </PixelButton>
            </div>
            {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
          </form>
        </PixelDialog>
      )}
      {mergeSources.length > 0 && (
        <details className='branch-actions-disclosure'>
          <summary><PixelIcon name='merge' size={18} /> Request a merge</summary>
          <form className='branch-action-controls' onSubmit={proposeMerge}>
            <select aria-label='Merge direction' value={mergeDirection} disabled={busy} onChange={event => { setMergeDirection(event.target.value); setResolution(null); }}>
              <option value='incoming'>Merge into this branch</option>
              <option value='outgoing'>Merge this branch into another</option>
            </select>
            <select aria-label='Other branch' value={mergeSource} disabled={busy} onChange={event => { setMergeSource(event.target.value); setResolution(null); }}>
              <option value=''>Choose a branch</option>
              {mergeSources.map(name => <option key={name} value={name}>{privateLabel(name)}</option>)}
            </select>
            {resolution?.paths.map(path => <fieldset key={path} disabled={busy}>
              <legend>{path}</legend>
              <MergeFileVersions path={path} versions={resolution.versions} projectName={projectName} />
              <select aria-label={`Resolution for ${path}`} value={resolution.choices[path] || ''} required
                onChange={event => {
                  const choice = event.target.value;
                  setResolution(previous => {
                    const edits = { ...previous.edits };
                    if (choice === 'edit') edits[path] = edits[path] ?? '';
                    else delete edits[path];
                    return { ...previous, choices: { ...previous.choices, [path]: choice }, edits };
                  });
                }}>
                <option value=''>Choose resolution</option>
                <option value='target'>Keep target</option><option value='source'>Use source</option>
                <option value='delete'>Delete</option>{resolution.editable.includes(path) && <option value='edit'>Enter merged text</option>}
              </select>
              {resolution.choices[path] === 'edit' && <textarea aria-label={`Merged text for ${path}`}
                value={resolution.edits[path]} onChange={event => setResolution({ ...resolution, edits: { ...resolution.edits, [path]: event.target.value } })} />}
            </fieldset>)}
            <PixelButton primary type='submit' disabled={busy || !mergeSource}>Request review</PixelButton>
          </form>
        </details>
      )}
      {!action && error && <p role='alert' className='worktree-unstaged'>{error}</p>}
    </PixelPanel>
  );
}
