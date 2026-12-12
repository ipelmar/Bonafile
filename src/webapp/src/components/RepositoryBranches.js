import { isPrivateProject, privateLabel, rememberPrivateLabel } from '../utils/privateProjects';
import { PixelPanel, PixelButton } from './PixelUI';
import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { localAPI } from '../utils/localAPI';
import { historyHash } from '../utils/historyHash';
import PixelIcon from './PixelIcon';

const validName = name => /^[a-z0-9_ .-]{1,60}$/i.test(name) && !name.startsWith('.');

export default function RepositoryBranches({ contract, projectName }) {
  const navigate = useNavigate();
  const [repository, setRepository] = useState(null);
  const [selectedBranch, setSelectedBranch] = useState(projectName);
  const [branchName, setBranchName] = useState('');
  const [forkName, setForkName] = useState('');
  const [mergeDirection, setMergeDirection] = useState('incoming');
  const [mergeSource, setMergeSource] = useState('');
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
      .then(async ([origin, branches]) => {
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

  async function create(event, fork) {
    event.preventDefault();
    const name = (fork ? forkName : branchName).trim();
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
      setBranchName('');
      setForkName('');
      const createdName = fork ? label : `${repository.origin.repository}@${label}`;
      if (!fork) {
        const changes = await contract.getChangesOrProposals(createdName, true);
        await localAPI('checkout_branch', { current_name: projectName, name: createdName, changes });
      }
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
      let mergeBase = [];
      if (reviewWorkflow) {
        const checkpoint = await contract.getMergeCheckpoint(target, source);
        const prefix = sourceChanges.slice(0, Number(checkpoint.sourceLength));
        if (changes.includes(checkpoint.mergeCID) && historyHash(prefix) === checkpoint.sourceHash) {
          mergeBase = prefix;
        }
      }
      const { ipfsCID } = await localAPI('create_merge_patch', {
        changes, source_changes: sourceChanges, merge_base: mergeBase,
        source_hash: sourceHash, target_hash: targetHash, source_branch: source,
        commit_message: `Merge ${source} into ${target}`,
        description: `Merge the accepted changes from ${source} into ${target}.`,
      });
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
    <PixelPanel className='repository-branches'>
      <div className='branch-dashboard-heading'>
          <div><PixelIcon name='branch' size={25} /><div><h2>Branches</h2></div></div>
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
      <details className='branch-actions-disclosure'>
        <summary><PixelIcon name='sparkle' size={18} /> Branch actions</summary>
        <div className='branch-action-grid'>
          <form className='branch-action-card' onSubmit={event => create(event, false)}>
            <h3><PixelIcon name='branch' /> New branch</h3>
            <div className='branch-action-controls'>
              <input aria-label='New branch name' placeholder='e.g. feature-search' value={branchName}
                onChange={event => setBranchName(event.target.value)} maxLength={60} />
              <PixelButton type='submit' disabled={busy || !branchName.trim()}>Create</PixelButton>
            </div>
          </form>
          <form className='branch-action-card' onSubmit={event => create(event, true)}>
            <h3><PixelIcon name='fork' /> Fork repository</h3>
            <div className='branch-action-controls'>
              <input aria-label='Fork repository name' placeholder='New repository name' value={forkName}
                onChange={event => setForkName(event.target.value)} maxLength={60} />
              <PixelButton type='submit' disabled={busy || !forkName.trim()}>Fork</PixelButton>
            </div>
          </form>
          {mergeSources.length > 0 && (
            <form className='branch-action-card branch-merge-card' onSubmit={proposeMerge}>
              <h3><PixelIcon name='merge' /> Request a merge</h3>
              <div className='branch-action-controls'>
                <select aria-label='Merge direction' value={mergeDirection} onChange={event => setMergeDirection(event.target.value)}>
                  <option value='incoming'>Merge into this branch</option>
                  <option value='outgoing'>Merge this branch into another</option>
                </select>
                <select aria-label='Other branch' value={mergeSource} onChange={event => setMergeSource(event.target.value)}>
                  <option value=''>Choose a branch</option>
                  {mergeSources.map(name => <option key={name} value={name}>{privateLabel(name)}</option>)}
                </select>
                <PixelButton primary type='submit' disabled={busy || !mergeSource}>Request review</PixelButton>
              </div>
            </form>
          )}
        </div>
      </details>
      {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
    </PixelPanel>
  );
}
