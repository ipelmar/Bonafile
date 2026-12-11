import { PixelPanel, PixelButton } from './PixelUI';
import React, { useEffect, useState } from 'react';
import { localAPI } from '../utils/localAPI';
import PixelDialog from './PixelDialog';
import PixelIcon from './PixelIcon';

const shortCID = cid => {
  const value = String(cid || '');
  return value.length > 24 ? `${value.slice(0, 12)}…${value.slice(-8)}` : value || '—';
};

export default function CommitHistory({ name, contract, refreshKey = 0 }) {
  const [commits, setCommits] = useState([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    let active = true;
    async function load() {
      setLoading(true);
      setError('');
      try {
        const cids = await contract.getChangesOrProposals(name, true);
        const history = await Promise.all(cids.map(async cid => {
          const [metadata, parents, author] = await Promise.all([
            localAPI('get_patch_info', { patch: cid }).catch(() => ({ info: {} })),
            typeof contract.getCommitParents === 'function'
              ? contract.getCommitParents(name, cid).catch(() => ['', ''])
              : Promise.resolve(['', '']),
            contract.getChangeMaker(name, cid).catch(() => ''),
          ]);
          return { cid, ...metadata.info, author, firstParent: parents[0], mergeParent: parents[1] };
        }));
        if (active) { setCommits(history.reverse()); setError(''); setLoading(false); }
      } catch (loadError) {
        if (active) { setError(loadError.reason || loadError.message); setLoading(false); }
      }
    }
    load();
    return () => { active = false; };
  }, [contract, name, refreshKey]);

  async function copyCID(cid) {
    try {
      await navigator.clipboard.writeText(cid);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1400);
    } catch (_) {
      setCopied(false);
    }
  }

  return (
    <PixelPanel className='commit-history'>
      <div className='worktree-heading'>
        <h2><PixelIcon name='commit' size={23} /> Commit history</h2>
        <small className='commit-history-count'>{commits.length}</small>
      </div>
      {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
      {loading && <p role='status'>Loading commit history…</p>}
      {!loading && !error && commits.length === 0 && <p>No commits yet.</p>}
      <ol>
        {commits.map((commit, index) => (
          <li key={commit.cid}>
            <button className='commit-hash-button' type='button' onClick={() => setSelected(commit)}
              aria-label={`View commit ${shortCID(commit.cid)}`}>
              {shortCID(commit.cid)}
            </button>
            <small>{index === 0 ? 'Branch head' : `Parent: ${shortCID(commits[index - 1].cid)}`}</small>
          </li>
        ))}
      </ol>
      {selected && (
        <PixelDialog title='Commit details' onClose={() => setSelected(null)} className='commit-detail-dialog'>
          <div className='commit-detail-content'>
            <h3>{selected.title || shortCID(selected.cid)}</h3>
            {selected.description && <p className='worktree-description'>{selected.description}</p>}
            {selected.author && <p><strong>Author</strong><br /><code>{selected.author}</code></p>}
            <p><strong>Commit hash</strong><br /><code>{selected.cid}</code></p>
            {selected.firstParent && <p><strong>Parent</strong><br /><code>{selected.firstParent}</code></p>}
            {selected.mergeParent && <p><strong>Merge parent{selected.source_branch ? ` (${selected.source_branch})` : ''}</strong><br /><code>{selected.mergeParent}</code></p>}
            <PixelButton type='button' onClick={() => copyCID(selected.cid)}>{copied ? 'Copied' : 'Copy hash'}</PixelButton>
          </div>
        </PixelDialog>
      )}
    </PixelPanel>
  );
}
