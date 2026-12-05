import { PixelPanel, PixelButton } from './PixelUI';
import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { localAPI } from '../utils/localAPI';
import { historyHash } from '../utils/historyHash';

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
    Promise.all([contract.getOrigin(projectName), contract.getBranches(projectName)])
      .then(([origin, branches]) => {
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
      const transaction = fork
        ? await contract.forkProject(projectName, name)
        : await contract.createBranch(projectName, name);
      await transaction.wait();
      setBranchName('');
      setForkName('');
      const createdName = fork ? name : `${repository.origin.repository}@${name}`;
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
        const prefix = sourceChanges.slice(0, checkpoint.sourceLength.toNumber());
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

  return (
    <PixelPanel className='repository-branches'>
      <div className='worktree-actions'>
        <label htmlFor='repository-branch'>Branch</label>
        <select id='repository-branch' value={selectedBranch} onChange={event => setSelectedBranch(event.target.value)}>
          <option value={origin.repository}>main</option>
          {branches.map(name => (
            <option key={name} value={name}>{name.slice(origin.repository.length + 1)}</option>
          ))}
        </select>
        <PixelButton type='button' disabled={busy || selectedBranch === projectName} onClick={checkoutSelectedBranch}>
          Checkout branch files
        </PixelButton>
        {origin.source && (
          <PixelButton type='button' onClick={() => open(origin.source)}>
            {origin.isFork ? 'Forked from' : 'Branched from'} {origin.source}
          </PixelButton>
        )}
      </div>
      <div className='worktree-actions'>
        <form className='worktree-actions' onSubmit={event => create(event, false)}>
          <input aria-label='New branch name' placeholder='New branch name' value={branchName}
            onChange={event => setBranchName(event.target.value)} maxLength={60} />
          <PixelButton type='submit' disabled={busy || !branchName.trim()}>Create branch</PixelButton>
        </form>
        <form className='worktree-actions' onSubmit={event => create(event, true)}>
          <input aria-label='Fork repository name' placeholder='Fork repository name' value={forkName}
            onChange={event => setForkName(event.target.value)} maxLength={60} />
          <PixelButton type='submit' disabled={busy || !forkName.trim()}>Fork repository</PixelButton>
        </form>
      </div>
      {mergeSources.length > 0 && (
        <form className='worktree-actions' onSubmit={proposeMerge}>
          <select aria-label='Merge direction' value={mergeDirection} onChange={event => setMergeDirection(event.target.value)}>
            <option value='incoming'>Merge into this branch</option>
            <option value='outgoing'>Merge this branch into another</option>
          </select>
          <select aria-label='Other branch' value={mergeSource} onChange={event => setMergeSource(event.target.value)}>
            <option value=''>Choose the other branch</option>
            {mergeSources.map(name => <option key={name} value={name}>{name}</option>)}
          </select>
          <PixelButton primary type='submit' disabled={busy || !mergeSource}>Request merge review</PixelButton>
        </form>
      )}
      {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
    </PixelPanel>
  );
}
